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
	"fmt"
	"strings"

	go_ora "github.com/sijms/go-ora/v2"
)

type oracleDialect struct{}

func (oracleDialect) Type() DBType { return DBTypeOracle }

func (oracleDialect) QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (oracleDialect) Placeholder(idx int) string {
	return fmt.Sprintf(":%d", idx)
}

func (oracleDialect) PingSQL() string { return "SELECT 1 FROM DUAL" }

func (oracleDialect) RequiresTxForTimeout() bool { return false }

func (oracleDialect) ApplyTimeout(_ context.Context, _ *sql.Tx) error { return nil }

func (oracleDialect) OpenDB(cfg ConnConfig) (*sql.DB, error) {
	urlOpts := map[string]string{
		"CONNECTION TIMEOUT": "5",
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Options.SSLMode)) {
	case "require", "true":
		urlOpts["SSL"] = "true"
		urlOpts["SSL VERIFY"] = "true"
	case "skip-verify":
		urlOpts["SSL"] = "true"
		urlOpts["SSL VERIFY"] = "false"
	}
	dsn := go_ora.BuildUrl(cfg.Host, cfg.Port, cfg.Database, cfg.Username, cfg.Password, urlOpts)
	connector := go_ora.NewConnector(dsn)
	if oc, ok := connector.(*go_ora.OracleConnector); ok {
		oc.Dialer(extdbNetDialer{})
	}
	return sql.OpenDB(connector), nil
}

func (oracleDialect) IsObjectNotFoundErr(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "ORA-00942") || strings.Contains(msg, "ORA-00904")
}

func (d oracleDialect) BuildSelect(spec SelectSpec) (string, []any, error) {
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
	if spec.Offset > 0 {
		args = append(args, spec.Offset)
		sb += fmt.Sprintf(" OFFSET %s ROWS", d.Placeholder(len(args)))
	}
	if spec.Limit > 0 {
		args = append(args, spec.Limit)
		sb += fmt.Sprintf(" FETCH NEXT %s ROWS ONLY", d.Placeholder(len(args)))
	}
	return sb, args, nil
}

func (d oracleDialect) BuildInsert(spec InsertSpec) (string, []any, error) {
	return buildStandardInsert(d, spec, sortedMapKeys(spec.Fields))
}

func (d oracleDialect) BuildUpdate(spec UpdateSpec) (string, []any, error) {
	return buildStandardUpdate(d, spec, sortedMapKeys(spec.Fields))
}

func (d oracleDialect) BuildDelete(spec DeleteSpec) (string, []any, error) {
	return buildStandardDelete(d, spec)
}

func (oracleDialect) BrowseTables(ctx context.Context, db *sql.DB, schema string) ([]TableInfo, error) {
	owner := strings.ToUpper(strings.TrimSpace(schema))
	var rows *sql.Rows
	var err error
	if owner == "" {
		rows, err = db.QueryContext(ctx, `
			SELECT OWNER, TABLE_NAME, 'TABLE' AS TTYPE FROM ALL_TABLES WHERE OWNER = USER
			UNION ALL
			SELECT OWNER, VIEW_NAME, 'VIEW' AS TTYPE FROM ALL_VIEWS WHERE OWNER = USER
			ORDER BY 2 ASC`)
	} else {
		rows, err = db.QueryContext(ctx, `
			SELECT OWNER, TABLE_NAME, 'TABLE' AS TTYPE FROM ALL_TABLES WHERE OWNER = :1
			UNION ALL
			SELECT OWNER, VIEW_NAME, 'VIEW' AS TTYPE FROM ALL_VIEWS WHERE OWNER = :2
			ORDER BY 2 ASC`, owner, owner)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TableInfo
	for rows.Next() {
		var t TableInfo
		if err := rows.Scan(&t.Schema, &t.Name, &t.TableType); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (oracleDialect) DescribeTable(ctx context.Context, db *sql.DB, schema, table string) ([]ColumnInfo, error) {
	owner := strings.ToUpper(strings.TrimSpace(schema))
	var rows *sql.Rows
	var err error
	if owner == "" {
		rows, err = db.QueryContext(ctx, `
			SELECT
				c.COLUMN_NAME,
				c.DATA_TYPE,
				c.NULLABLE,
				CASE WHEN EXISTS (
					SELECT 1
					FROM ALL_CONSTRAINTS cons
					JOIN ALL_CONS_COLUMNS cc
						ON cons.OWNER = cc.OWNER AND cons.CONSTRAINT_NAME = cc.CONSTRAINT_NAME
					WHERE cons.OWNER = c.OWNER
						AND cons.TABLE_NAME = c.TABLE_NAME
						AND cons.CONSTRAINT_TYPE = 'P'
						AND cc.COLUMN_NAME = c.COLUMN_NAME
				) THEN 1 ELSE 0 END AS IS_PK
			FROM ALL_TAB_COLUMNS c
			WHERE c.OWNER = USER AND c.TABLE_NAME = :1
			ORDER BY c.COLUMN_ID ASC`, table)
	} else {
		rows, err = db.QueryContext(ctx, `
			SELECT
				c.COLUMN_NAME,
				c.DATA_TYPE,
				c.NULLABLE,
				CASE WHEN EXISTS (
					SELECT 1
					FROM ALL_CONSTRAINTS cons
					JOIN ALL_CONS_COLUMNS cc
						ON cons.OWNER = cc.OWNER AND cons.CONSTRAINT_NAME = cc.CONSTRAINT_NAME
					WHERE cons.OWNER = c.OWNER
						AND cons.TABLE_NAME = c.TABLE_NAME
						AND cons.CONSTRAINT_TYPE = 'P'
						AND cc.COLUMN_NAME = c.COLUMN_NAME
				) THEN 1 ELSE 0 END AS IS_PK
			FROM ALL_TAB_COLUMNS c
			WHERE c.OWNER = :1 AND c.TABLE_NAME = :2
			ORDER BY c.COLUMN_ID ASC`, owner, table)
	}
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
		col.Nullable = strings.EqualFold(nullable, "Y")
		col.IsPrimaryKey = isPK == 1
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
