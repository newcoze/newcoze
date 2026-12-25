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
	"net"
	"net/url"
	"strings"

	mssql "github.com/microsoft/go-mssqldb"

	"github.com/newcoze/newcoze/backend/pkg/ssrf"
)

type extdbNetDialer struct{}

func (extdbNetDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return ssrf.SafeDialExtDBContext(ctx, network, addr)
}

type sqlserverDialect struct{}

func (sqlserverDialect) Type() DBType { return DBTypeSQLServer }

func (sqlserverDialect) QuoteIdent(name string) string {
	return "[" + strings.ReplaceAll(name, "]", "]]") + "]"
}

func (sqlserverDialect) Placeholder(idx int) string {
	return fmt.Sprintf("@p%d", idx)
}

func (sqlserverDialect) PingSQL() string { return "SELECT 1" }

func (sqlserverDialect) RequiresTxForTimeout() bool { return false }

func (sqlserverDialect) ApplyTimeout(_ context.Context, _ *sql.Tx) error { return nil }

func (sqlserverDialect) OpenDB(cfg ConnConfig) (*sql.DB, error) {
	u := &url.URL{
		Scheme: "sqlserver",
		User:   url.UserPassword(cfg.Username, cfg.Password),
		Host:   fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
	}
	q := u.Query()
	q.Set("database", cfg.Database)
	q.Set("connection timeout", "5")
	switch strings.ToLower(strings.TrimSpace(cfg.Options.SSLMode)) {
	case "disable", "false":
		q.Set("encrypt", "disable")
	case "require", "true":
		q.Set("encrypt", "true")
	default:
		q.Set("encrypt", "true")
		q.Set("TrustServerCertificate", "true")
	}
	u.RawQuery = q.Encode()

	connector, err := mssql.NewConnector(u.String())
	if err != nil {
		return nil, NewClassifiedError(ErrKindUnavailable, "invalid sqlserver config: "+err.Error(), cfg.Password)
	}
	connector.Dialer = extdbNetDialer{}
	return sql.OpenDB(connector), nil
}

func (sqlserverDialect) IsObjectNotFoundErr(err error) bool {
	var msErr mssql.Error
	if errors.As(err, &msErr) {
		return msErr.Number == 208 || msErr.Number == 207
	}
	msg := err.Error()
	return strings.Contains(msg, "Invalid object name") || strings.Contains(msg, "Invalid column name")
}

func (d sqlserverDialect) BuildSelect(spec SelectSpec) (string, []any, error) {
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
	sb := fmt.Sprintf("SELECT %s FROM %s%s", cols, tbl, whereSQL)
	if spec.Limit > 0 || spec.Offset > 0 {
		// SQL Server 2012+ requires ORDER BY before OFFSET ... FETCH.
		if orderSQL == "" {
			orderSQL = " ORDER BY (SELECT NULL)"
		}
		sb += orderSQL
		args = append(args, spec.Offset)
		sb += fmt.Sprintf(" OFFSET %s ROWS", d.Placeholder(len(args)))
		if spec.Limit > 0 {
			args = append(args, spec.Limit)
			sb += fmt.Sprintf(" FETCH NEXT %s ROWS ONLY", d.Placeholder(len(args)))
		}
	} else {
		sb += orderSQL
	}
	return sb, args, nil
}

func (d sqlserverDialect) BuildInsert(spec InsertSpec) (string, []any, error) {
	return buildStandardInsert(d, spec, sortedMapKeys(spec.Fields))
}

func (d sqlserverDialect) BuildUpdate(spec UpdateSpec) (string, []any, error) {
	return buildStandardUpdate(d, spec, sortedMapKeys(spec.Fields))
}

func (d sqlserverDialect) BuildDelete(spec DeleteSpec) (string, []any, error) {
	return buildStandardDelete(d, spec)
}

func (sqlserverDialect) BrowseTables(ctx context.Context, db *sql.DB, schema string) ([]TableInfo, error) {
	if strings.TrimSpace(schema) == "" {
		schema = "dbo"
	}
	rows, err := db.QueryContext(ctx, `
		SELECT TABLE_SCHEMA, TABLE_NAME, TABLE_TYPE
		FROM INFORMATION_SCHEMA.TABLES
		WHERE TABLE_SCHEMA = @p1 AND TABLE_TYPE IN ('BASE TABLE', 'VIEW')
		ORDER BY TABLE_NAME ASC`, schema)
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

func (sqlserverDialect) DescribeTable(ctx context.Context, db *sql.DB, schema, table string) ([]ColumnInfo, error) {
	if strings.TrimSpace(schema) == "" {
		schema = "dbo"
	}
	rows, err := db.QueryContext(ctx, `
		SELECT
			c.COLUMN_NAME,
			c.DATA_TYPE,
			c.IS_NULLABLE,
			CASE WHEN EXISTS (
				SELECT 1
				FROM INFORMATION_SCHEMA.TABLE_CONSTRAINTS tc
				JOIN INFORMATION_SCHEMA.KEY_COLUMN_USAGE kcu
					ON tc.CONSTRAINT_NAME = kcu.CONSTRAINT_NAME
					AND tc.TABLE_SCHEMA = kcu.TABLE_SCHEMA
				WHERE tc.TABLE_SCHEMA = c.TABLE_SCHEMA
					AND tc.TABLE_NAME = c.TABLE_NAME
					AND tc.CONSTRAINT_TYPE = 'PRIMARY KEY'
					AND kcu.COLUMN_NAME = c.COLUMN_NAME
			) THEN 1 ELSE 0 END AS is_pk
		FROM INFORMATION_SCHEMA.COLUMNS c
		WHERE c.TABLE_SCHEMA = @p1 AND c.TABLE_NAME = @p2
		ORDER BY c.ORDINAL_POSITION ASC`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cols []ColumnInfo
	for rows.Next() {
		var col ColumnInfo
		var nullable string
		var isPK int
		if err := rows.Scan(&col.Name, &col.RawType, &nullable, &isPK); err != nil {
			return nil, err
		}
		col.Nullable = strings.EqualFold(nullable, "YES")
		col.IsPrimaryKey = isPK == 1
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
