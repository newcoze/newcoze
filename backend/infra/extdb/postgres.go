/*
 * Copyright 2026 newcoze Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package extdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/newcoze/newcoze/backend/pkg/ssrf"
)

type postgresDialect struct{}

func (postgresDialect) Type() DBType { return DBTypePostgres }

func (postgresDialect) QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (postgresDialect) Placeholder(idx int) string {
	return fmt.Sprintf("$%d", idx)
}

func (postgresDialect) PingSQL() string { return "SELECT 1" }

func (postgresDialect) RequiresTxForTimeout() bool { return true }

func (postgresDialect) ApplyTimeout(ctx context.Context, tx *sql.Tx) error {
	deadline, ok := ctx.Deadline()
	if !ok {
		return nil
	}
	ms := int64(time.Until(deadline) / time.Millisecond)
	if ms < 100 {
		ms = 100
	}
	_, err := tx.ExecContext(ctx, fmt.Sprintf("SET LOCAL statement_timeout = %d", ms))
	return err
}

func (postgresDialect) OpenDB(cfg ConnConfig) (*sql.DB, error) {
	sslMode := strings.ToLower(strings.TrimSpace(cfg.Options.SSLMode))
	switch sslMode {
	case "":
		sslMode = "disable"
	case "preferred":
		sslMode = "prefer"
	case "skip-verify":
		sslMode = "require"
	}
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(cfg.Username, cfg.Password),
		Host:   fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Path:   "/" + cfg.Database,
	}
	q := u.Query()
	q.Set("sslmode", sslMode)
	if s := strings.TrimSpace(cfg.Options.DefaultSchema); s != "" {
		q.Set("search_path", s)
	}
	u.RawQuery = q.Encode()

	pgCfg, err := pgx.ParseConfig(u.String())
	if err != nil {
		return nil, NewClassifiedError(ErrKindUnavailable, "invalid postgres config: "+err.Error(), cfg.Password)
	}
	pgCfg.ConnectTimeout = 5 * time.Second
	pgCfg.DialFunc = ssrf.SafeDialExtDBContext
	return stdlib.OpenDB(*pgCfg), nil
}

func (postgresDialect) IsObjectNotFoundErr(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "42P01" || pgErr.Code == "42703"
	}
	msg := err.Error()
	return strings.Contains(msg, "SQLSTATE 42P01") || strings.Contains(msg, "SQLSTATE 42703")
}

func (d postgresDialect) BuildSelect(spec SelectSpec) (string, []any, error) {
	tbl, err := QuoteTableRef(d, spec.Table)
	if err != nil {
		return "", nil, err
	}
	cols, err := buildSelectCols(d, spec.Fields, spec.Distinct)
	if err != nil {
		return "", nil, err
	}
	var args []any
	whereSQL, args, err := buildWhereClause(d, spec.Conditions, args)
	if err != nil {
		return "", nil, err
	}
	orderSQL, err := buildOrderByClause(d, spec.OrderBy)
	if err != nil {
		return "", nil, err
	}
	sb := fmt.Sprintf("SELECT %s FROM %s%s%s", cols, tbl, whereSQL, orderSQL)
	if spec.Limit > 0 {
		args = append(args, spec.Limit)
		sb += " LIMIT " + d.Placeholder(len(args))
	}
	if spec.Offset > 0 {
		args = append(args, spec.Offset)
		sb += " OFFSET " + d.Placeholder(len(args))
	}
	return sb, args, nil
}

func (d postgresDialect) BuildInsert(spec InsertSpec) (string, []any, error) {
	return buildStandardInsert(d, spec, sortedMapKeys(spec.Fields))
}

func (d postgresDialect) BuildUpdate(spec UpdateSpec) (string, []any, error) {
	return buildStandardUpdate(d, spec, sortedMapKeys(spec.Fields))
}

func (d postgresDialect) BuildDelete(spec DeleteSpec) (string, []any, error) {
	return buildStandardDelete(d, spec)
}

func (postgresDialect) BrowseTables(ctx context.Context, db *sql.DB, schema string) ([]TableInfo, error) {
	if strings.TrimSpace(schema) == "" {
		schema = "public"
	}
	rows, err := db.QueryContext(ctx, `
		SELECT table_schema, table_name, table_type
		FROM information_schema.tables
		WHERE table_schema = $1 AND table_type IN ('BASE TABLE', 'VIEW')
		ORDER BY table_name ASC`, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TableInfo
	for rows.Next() {
		var t TableInfo
		var rawType string
		if err := rows.Scan(&t.Schema, &t.Name, &rawType); err != nil {
			return nil, err
		}
		if rawType == "VIEW" {
			t.TableType = "VIEW"
		} else {
			t.TableType = "TABLE"
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (postgresDialect) DescribeTable(ctx context.Context, db *sql.DB, schema, table string) ([]ColumnInfo, error) {
	if strings.TrimSpace(schema) == "" {
		schema = "public"
	}
	rows, err := db.QueryContext(ctx, `
		SELECT
			c.column_name,
			c.data_type,
			c.is_nullable,
			EXISTS (
				SELECT 1
				FROM information_schema.table_constraints tc
				JOIN information_schema.key_column_usage kcu
					ON tc.constraint_name = kcu.constraint_name
					AND tc.table_schema = kcu.table_schema
				WHERE tc.table_schema = c.table_schema
					AND tc.table_name = c.table_name
					AND tc.constraint_type = 'PRIMARY KEY'
					AND kcu.column_name = c.column_name
			) AS is_pk,
			COALESCE(col_description(format('%I.%I', c.table_schema, c.table_name)::regclass, c.ordinal_position), '') AS comment
		FROM information_schema.columns c
		WHERE c.table_schema = $1 AND c.table_name = $2
		ORDER BY c.ordinal_position ASC`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cols []ColumnInfo
	for rows.Next() {
		var col ColumnInfo
		var nullable string
		if err := rows.Scan(&col.Name, &col.RawType, &nullable, &col.IsPrimaryKey, &col.Comment); err != nil {
			return nil, err
		}
		col.Nullable = strings.EqualFold(nullable, "YES")
		col.NormalizedType = NormalizeColumnType(col.RawType)
		cols = append(cols, col)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(cols) == 0 {
		return nil, NewClassifiedError(ErrKindObjectNotFound, "table not found: "+schema+"."+table)
	}
	return cols, nil
}

func sortedMapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Helper for integer parsing if needed by dialects.
var _ = strconv.Itoa
