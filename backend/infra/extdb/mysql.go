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
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/newcoze/newcoze/backend/pkg/ssrf"
)

const mysqlDialerName = "extdb-tcp"

var mysqlDialerOnce sync.Once

func ensureMySQLDialerRegistered() {
	mysqlDialerOnce.Do(func() {
		mysql.RegisterDialContext(mysqlDialerName, func(ctx context.Context, addr string) (net.Conn, error) {
			return ssrf.SafeDialExtDBContext(ctx, "tcp", addr)
		})
	})
}

type mysqlDialect struct{}

func (mysqlDialect) Type() DBType { return DBTypeMySQL }

func (mysqlDialect) QuoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func (mysqlDialect) Placeholder(_ int) string { return "?" }

func (mysqlDialect) PingSQL() string { return "SELECT 1" }

func (mysqlDialect) RequiresTxForTimeout() bool { return false }

func (mysqlDialect) ApplyTimeout(_ context.Context, _ *sql.Tx) error { return nil }

func (mysqlDialect) OpenDB(cfg ConnConfig) (*sql.DB, error) {
	ensureMySQLDialerRegistered()

	mCfg := mysql.NewConfig()
	mCfg.User = cfg.Username
	mCfg.Passwd = cfg.Password
	mCfg.Net = mysqlDialerName
	mCfg.Addr = fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	mCfg.DBName = cfg.Database
	mCfg.Timeout = 5 * time.Second
	mCfg.ReadTimeout = 60 * time.Second
	mCfg.WriteTimeout = 30 * time.Second
	mCfg.ParseTime = true
	mCfg.MultiStatements = false

	switch strings.ToLower(strings.TrimSpace(cfg.Options.SSLMode)) {
	case "require", "true", "verify-ca":
		mCfg.TLSConfig = "true"
	case "skip-verify":
		mCfg.TLSConfig = "skip-verify"
	case "preferred":
		mCfg.TLSConfig = "preferred"
	default:
		mCfg.TLSConfig = "false"
	}

	connector, err := mysql.NewConnector(mCfg)
	if err != nil {
		return nil, NewClassifiedError(ErrKindUnavailable, "invalid mysql config: "+err.Error(), cfg.Password)
	}
	return sql.OpenDB(connector), nil
}

func (mysqlDialect) IsObjectNotFoundErr(err error) bool {
	var myErr *mysql.MySQLError
	if errors.As(err, &myErr) {
		return myErr.Number == 1146 || myErr.Number == 1054
	}
	msg := err.Error()
	return strings.Contains(msg, "Error 1146") || strings.Contains(msg, "Error 1054")
}

func (d mysqlDialect) BuildSelect(spec SelectSpec) (string, []any, error) {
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
		sb += " LIMIT ?"
		if spec.Offset > 0 {
			args = append(args, spec.Offset)
			sb += " OFFSET ?"
		}
	}
	return sb, args, nil
}

func (d mysqlDialect) BuildInsert(spec InsertSpec) (string, []any, error) {
	return buildStandardInsert(d, spec, sortedMapKeys(spec.Fields))
}

func (d mysqlDialect) BuildUpdate(spec UpdateSpec) (string, []any, error) {
	return buildStandardUpdate(d, spec, sortedMapKeys(spec.Fields))
}

func (d mysqlDialect) BuildDelete(spec DeleteSpec) (string, []any, error) {
	return buildStandardDelete(d, spec)
}

func (mysqlDialect) BrowseTables(ctx context.Context, db *sql.DB, schema string) ([]TableInfo, error) {
	var rows *sql.Rows
	var err error
	if strings.TrimSpace(schema) == "" {
		rows, err = db.QueryContext(ctx, `
			SELECT TABLE_SCHEMA, TABLE_NAME, TABLE_TYPE, COALESCE(TABLE_COMMENT, '')
			FROM information_schema.tables
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE IN ('BASE TABLE', 'VIEW')
			ORDER BY TABLE_NAME ASC`)
	} else {
		rows, err = db.QueryContext(ctx, `
			SELECT TABLE_SCHEMA, TABLE_NAME, TABLE_TYPE, COALESCE(TABLE_COMMENT, '')
			FROM information_schema.tables
			WHERE TABLE_SCHEMA = ? AND TABLE_TYPE IN ('BASE TABLE', 'VIEW')
			ORDER BY TABLE_NAME ASC`, schema)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TableInfo
	for rows.Next() {
		var t TableInfo
		var rawType string
		if err := rows.Scan(&t.Schema, &t.Name, &rawType, &t.Comment); err != nil {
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

func (mysqlDialect) DescribeTable(ctx context.Context, db *sql.DB, schema, table string) ([]ColumnInfo, error) {
	var rows *sql.Rows
	var err error
	if strings.TrimSpace(schema) == "" {
		rows, err = db.QueryContext(ctx, `
			SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COLUMN_KEY, COALESCE(COLUMN_COMMENT, '')
			FROM information_schema.columns
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?
			ORDER BY ORDINAL_POSITION ASC`, table)
	} else {
		rows, err = db.QueryContext(ctx, `
			SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COLUMN_KEY, COALESCE(COLUMN_COMMENT, '')
			FROM information_schema.columns
			WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
			ORDER BY ORDINAL_POSITION ASC`, schema, table)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cols []ColumnInfo
	for rows.Next() {
		var col ColumnInfo
		var nullable, colKey string
		if err := rows.Scan(&col.Name, &col.RawType, &nullable, &colKey, &col.Comment); err != nil {
			return nil, err
		}
		col.Nullable = strings.EqualFold(nullable, "YES")
		col.IsPrimaryKey = strings.EqualFold(colKey, "PRI")
		col.NormalizedType = NormalizeColumnType(col.RawType)
		cols = append(cols, col)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(cols) == 0 {
		return nil, NewClassifiedError(ErrKindObjectNotFound, "table not found: "+table)
	}
	return cols, nil
}
