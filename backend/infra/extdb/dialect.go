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
	"unicode"
	"unicode/utf8"
)

// DBType enumerates supported external relational database engines.
type DBType string

const (
	DBTypePostgres  DBType = "postgres"
	DBTypeMySQL     DBType = "mysql"
	DBTypeSQLServer DBType = "sqlserver"
	DBTypeOracle    DBType = "oracle"
)

const (
	DefaultMaxOpenConns = 5
	DefaultMaxIdleConns = 2
	DefaultMaxRows      = 1000
	DefaultMaxBytes     = 4 * 1024 * 1024 // 4 MiB
	MaxIdentRunes       = 128
)

// ParseDBType normalizes and validates a database engine identifier.
func ParseDBType(s string) (DBType, error) {
	switch DBType(strings.ToLower(strings.TrimSpace(s))) {
	case DBTypePostgres:
		return DBTypePostgres, nil
	case DBTypeMySQL:
		return DBTypeMySQL, nil
	case DBTypeSQLServer:
		return DBTypeSQLServer, nil
	case DBTypeOracle:
		return DBTypeOracle, nil
	default:
		return "", fmt.Errorf("unsupported db_type %q (supported: postgres, mysql, sqlserver, oracle)", s)
	}
}

// DefaultPort returns the conventional TCP port for each supported engine.
func DefaultPort(t DBType) int {
	switch t {
	case DBTypePostgres:
		return 5432
	case DBTypeMySQL:
		return 3306
	case DBTypeSQLServer:
		return 1433
	case DBTypeOracle:
		return 1521
	default:
		return 0
	}
}

// ConnOptions holds optional connection tuning parameters stored as JSONB.
type ConnOptions struct {
	SSLMode       string `json:"ssl_mode,omitempty"`
	DefaultSchema string `json:"default_schema,omitempty"`
	MaxOpenConns  int    `json:"max_open_conns,omitempty"`
	MaxRows       int    `json:"max_rows,omitempty"`
	MaxBytes      int    `json:"max_bytes,omitempty"`
}

func (o ConnOptions) EffectiveMaxOpenConns() int {
	if o.MaxOpenConns > 0 && o.MaxOpenConns <= 50 {
		return o.MaxOpenConns
	}
	return DefaultMaxOpenConns
}

func (o ConnOptions) EffectiveMaxRows() int {
	if o.MaxRows > 0 && o.MaxRows <= 10000 {
		return o.MaxRows
	}
	return DefaultMaxRows
}

func (o ConnOptions) EffectiveMaxBytes() int {
	if o.MaxBytes > 0 && o.MaxBytes <= 32*1024*1024 {
		return o.MaxBytes
	}
	return DefaultMaxBytes
}

// ConnConfig contains decrypted connection settings used by Dialect.OpenDB.
type ConnConfig struct {
	ID       int64
	Version  int64 // updated_at timestamp used to invalidate stale pools
	DBType   DBType
	Host     string
	Port     int
	Database string // Service Name for Oracle
	Username string
	Password string
	Options  ConnOptions
}

func (c ConnConfig) secrets() []string {
	if c.Password == "" {
		return nil
	}
	return []string{c.Password}
}

// TableRef identifies a table or view in an external database.
type TableRef struct {
	Schema string `json:"schema_name"`
	Name   string `json:"table_name"`
}

// TableInfo represents a table/view returned by real-time browsing.
type TableInfo struct {
	Schema    string `json:"schema_name"`
	Name      string `json:"table_name"`
	TableType string `json:"table_type"` // TABLE | VIEW
	Comment   string `json:"comment,omitempty"`
}

// ColumnInfo represents a column returned by real-time introspection (never persisted).
type ColumnInfo struct {
	Name           string `json:"name"`
	RawType        string `json:"raw_type"`
	NormalizedType string `json:"normalized_type"` // string | integer | number | boolean | time | object | array
	Nullable       bool   `json:"nullable"`
	IsPrimaryKey   bool   `json:"is_primary_key"`
	Comment        string `json:"comment,omitempty"`
}

// Operator represents a structured filter operator.
type Operator string

const (
	OpEqual          Operator = "EQUAL"
	OpNotEqual       Operator = "NOT_EQUAL"
	OpGreater        Operator = "GREATER_THAN"
	OpLess           Operator = "LESS_THAN"
	OpGreaterOrEqual Operator = "GREATER_EQUAL"
	OpLessOrEqual    Operator = "LESS_EQUAL"
	OpIn             Operator = "IN"
	OpNotIn          Operator = "NOT_IN"
	OpIsNull         Operator = "IS_NULL"
	OpIsNotNull      Operator = "IS_NOT_NULL"
	OpLike           Operator = "LIKE"
	OpNotLike        Operator = "NOT_LIKE"
)

// ClauseRelation joins conditions with AND or OR.
type ClauseRelation string

const (
	RelationAND ClauseRelation = "AND"
	RelationOR  ClauseRelation = "OR"
)

// Condition is a single filter predicate.
type Condition struct {
	Field    string
	Operator Operator
	Value    any
}

// ConditionGroup combines conditions under a single boolean relation.
type ConditionGroup struct {
	Relation   ClauseRelation
	Conditions []Condition
}

// OrderBy describes a single ORDER BY clause.
type OrderBy struct {
	Field string
	IsAsc bool
}

// SelectSpec describes a structured SELECT query.
type SelectSpec struct {
	Table      TableRef
	Fields     []string
	Distinct   []string
	Conditions *ConditionGroup
	OrderBy    []OrderBy
	Limit      int
	Offset     int
}

// InsertSpec describes a structured INSERT statement.
type InsertSpec struct {
	Table  TableRef
	Fields map[string]any
}

// UpdateSpec describes a structured UPDATE statement.
type UpdateSpec struct {
	Table      TableRef
	Fields     map[string]any
	Conditions *ConditionGroup
}

// DeleteSpec describes a structured DELETE statement.
type DeleteSpec struct {
	Table      TableRef
	Conditions *ConditionGroup
}

// QueryResult is the unified output of any external database execution.
type QueryResult struct {
	Rows      []map[string]any `json:"output_list"`
	RowNum    int64            `json:"row_num"`
	Truncated bool             `json:"truncated"`
}

// Dialect abstracts engine-specific SQL generation, dialing, timeouts, introspection, and errors.
type Dialect interface {
	Type() DBType
	QuoteIdent(name string) string
	Placeholder(idx int) string // 1-based parameter index
	PingSQL() string
	OpenDB(cfg ConnConfig) (*sql.DB, error)
	IsObjectNotFoundErr(err error) bool

	BuildSelect(spec SelectSpec) (string, []any, error)
	BuildInsert(spec InsertSpec) (string, []any, error)
	BuildUpdate(spec UpdateSpec) (string, []any, error)
	BuildDelete(spec DeleteSpec) (string, []any, error)

	BrowseTables(ctx context.Context, db *sql.DB, schema string) ([]TableInfo, error)
	DescribeTable(ctx context.Context, db *sql.DB, schema, table string) ([]ColumnInfo, error)

	// ApplyTimeout optionally configures per-statement timeout inside a short execution.
	ApplyTimeout(ctx context.Context, tx *sql.Tx) error
	RequiresTxForTimeout() bool
}

// GetDialect returns the Dialect implementation for t.
func GetDialect(t DBType) (Dialect, error) {
	switch t {
	case DBTypePostgres:
		return postgresDialect{}, nil
	case DBTypeMySQL:
		return mysqlDialect{}, nil
	case DBTypeSQLServer:
		return sqlserverDialect{}, nil
	case DBTypeOracle:
		return oracleDialect{}, nil
	default:
		return nil, fmt.Errorf("unsupported database type: %q", t)
	}
}

// ValidateIdentifier ensures a schema, table, or column identifier is safe to quote.
func ValidateIdentifier(name string) error {
	if name == "" {
		return fmt.Errorf("identifier must not be empty")
	}
	if utf8.RuneCountInString(name) > MaxIdentRunes {
		return fmt.Errorf("identifier exceeds max length %d", MaxIdentRunes)
	}
	for _, r := range name {
		if r == 0 || unicode.IsControl(r) {
			return fmt.Errorf("identifier contains invalid control character")
		}
	}
	return nil
}

// QuoteTableRef formats an optionally schema-qualified table reference.
func QuoteTableRef(d Dialect, ref TableRef) (string, error) {
	if err := ValidateIdentifier(ref.Name); err != nil {
		return "", fmt.Errorf("invalid table name: %w", err)
	}
	if ref.Schema != "" {
		if err := ValidateIdentifier(ref.Schema); err != nil {
			return "", fmt.Errorf("invalid schema name: %w", err)
		}
		return d.QuoteIdent(ref.Schema) + "." + d.QuoteIdent(ref.Name), nil
	}
	return d.QuoteIdent(ref.Name), nil
}

// buildWhereClause constructs a parameterized WHERE clause for any dialect.
func buildWhereClause(d Dialect, cg *ConditionGroup, args []any) (string, []any, error) {
	if cg == nil || len(cg.Conditions) == 0 {
		return "", args, nil
	}
	rel := "AND"
	if strings.EqualFold(string(cg.Relation), string(RelationOR)) {
		rel = "OR"
	}
	parts := make([]string, 0, len(cg.Conditions))
	for _, c := range cg.Conditions {
		if err := ValidateIdentifier(c.Field); err != nil {
			return "", nil, fmt.Errorf("invalid condition field: %w", err)
		}
		col := d.QuoteIdent(c.Field)
		switch c.Operator {
		case OpEqual:
			args = append(args, c.Value)
			parts = append(parts, fmt.Sprintf("%s = %s", col, d.Placeholder(len(args))))
		case OpNotEqual:
			args = append(args, c.Value)
			parts = append(parts, fmt.Sprintf("%s <> %s", col, d.Placeholder(len(args))))
		case OpGreater:
			args = append(args, c.Value)
			parts = append(parts, fmt.Sprintf("%s > %s", col, d.Placeholder(len(args))))
		case OpLess:
			args = append(args, c.Value)
			parts = append(parts, fmt.Sprintf("%s < %s", col, d.Placeholder(len(args))))
		case OpGreaterOrEqual:
			args = append(args, c.Value)
			parts = append(parts, fmt.Sprintf("%s >= %s", col, d.Placeholder(len(args))))
		case OpLessOrEqual:
			args = append(args, c.Value)
			parts = append(parts, fmt.Sprintf("%s <= %s", col, d.Placeholder(len(args))))
		case OpLike:
			args = append(args, c.Value)
			parts = append(parts, fmt.Sprintf("%s LIKE %s", col, d.Placeholder(len(args))))
		case OpNotLike:
			args = append(args, c.Value)
			parts = append(parts, fmt.Sprintf("%s NOT LIKE %s", col, d.Placeholder(len(args))))
		case OpIsNull:
			parts = append(parts, fmt.Sprintf("%s IS NULL", col))
		case OpIsNotNull:
			parts = append(parts, fmt.Sprintf("%s IS NOT NULL", col))
		case OpIn, OpNotIn:
			vals := toSlice(c.Value)
			if len(vals) == 0 {
				if c.Operator == OpIn {
					parts = append(parts, "1 = 0")
				} else {
					parts = append(parts, "1 = 1")
				}
				continue
			}
			phs := make([]string, 0, len(vals))
			for _, v := range vals {
				args = append(args, v)
				phs = append(phs, d.Placeholder(len(args)))
			}
			op := "IN"
			if c.Operator == OpNotIn {
				op = "NOT IN"
			}
			parts = append(parts, fmt.Sprintf("%s %s (%s)", col, op, strings.Join(phs, ", ")))
		default:
			return "", nil, fmt.Errorf("unsupported operator: %q", c.Operator)
		}
	}
	return " WHERE " + strings.Join(parts, " "+rel+" "), args, nil
}

func toSlice(v any) []any {
	if v == nil {
		return nil
	}
	switch s := v.(type) {
	case []any:
		return s
	case []string:
		out := make([]any, len(s))
		for i, x := range s {
			out[i] = x
		}
		return out
	case []int:
		out := make([]any, len(s))
		for i, x := range s {
			out[i] = x
		}
		return out
	case []int64:
		out := make([]any, len(s))
		for i, x := range s {
			out[i] = x
		}
		return out
	case []float64:
		out := make([]any, len(s))
		for i, x := range s {
			out[i] = x
		}
		return out
	default:
		return []any{v}
	}
}

func buildSelectCols(d Dialect, fields []string, distinct []string) (string, error) {
	if len(fields) == 0 {
		return "*", nil
	}
	distinctSet := make(map[string]bool, len(distinct))
	for _, df := range distinct {
		distinctSet[df] = true
	}
	quoted := make([]string, 0, len(fields))
	for _, f := range fields {
		if err := ValidateIdentifier(f); err != nil {
			return "", fmt.Errorf("invalid select field: %w", err)
		}
		if distinctSet[f] && len(fields) == 1 {
			quoted = append(quoted, "DISTINCT "+d.QuoteIdent(f))
		} else {
			quoted = append(quoted, d.QuoteIdent(f))
		}
	}
	return strings.Join(quoted, ", "), nil
}

func buildOrderByClause(d Dialect, orderBy []OrderBy) (string, error) {
	if len(orderBy) == 0 {
		return "", nil
	}
	parts := make([]string, 0, len(orderBy))
	for _, o := range orderBy {
		if err := ValidateIdentifier(o.Field); err != nil {
			return "", fmt.Errorf("invalid order_by field: %w", err)
		}
		dir := "DESC"
		if o.IsAsc {
			dir = "ASC"
		}
		parts = append(parts, d.QuoteIdent(o.Field)+" "+dir)
	}
	return " ORDER BY " + strings.Join(parts, ", "), nil
}

// buildStandardInsert builds a portable INSERT statement with sorted column names.
func buildStandardInsert(d Dialect, spec InsertSpec, sortedKeys []string) (string, []any, error) {
	if len(sortedKeys) == 0 {
		return "", nil, fmt.Errorf("insert fields must not be empty")
	}
	tbl, err := QuoteTableRef(d, spec.Table)
	if err != nil {
		return "", nil, err
	}
	cols := make([]string, 0, len(sortedKeys))
	phs := make([]string, 0, len(sortedKeys))
	args := make([]any, 0, len(sortedKeys))
	for _, k := range sortedKeys {
		if err := ValidateIdentifier(k); err != nil {
			return "", nil, fmt.Errorf("invalid insert field: %w", err)
		}
		cols = append(cols, d.QuoteIdent(k))
		args = append(args, spec.Fields[k])
		phs = append(phs, d.Placeholder(len(args)))
	}
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", tbl, strings.Join(cols, ", "), strings.Join(phs, ", ")), args, nil
}

// buildStandardUpdate builds a portable UPDATE statement with sorted column names.
func buildStandardUpdate(d Dialect, spec UpdateSpec, sortedKeys []string) (string, []any, error) {
	if len(sortedKeys) == 0 {
		return "", nil, fmt.Errorf("update fields must not be empty")
	}
	tbl, err := QuoteTableRef(d, spec.Table)
	if err != nil {
		return "", nil, err
	}
	sets := make([]string, 0, len(sortedKeys))
	args := make([]any, 0, len(sortedKeys))
	for _, k := range sortedKeys {
		if err := ValidateIdentifier(k); err != nil {
			return "", nil, fmt.Errorf("invalid update field: %w", err)
		}
		args = append(args, spec.Fields[k])
		sets = append(sets, fmt.Sprintf("%s = %s", d.QuoteIdent(k), d.Placeholder(len(args))))
	}
	whereSQL, args, err := buildWhereClause(d, spec.Conditions, args)
	if err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("UPDATE %s SET %s%s", tbl, strings.Join(sets, ", "), whereSQL), args, nil
}

// buildStandardDelete builds a portable DELETE statement.
func buildStandardDelete(d Dialect, spec DeleteSpec) (string, []any, error) {
	tbl, err := QuoteTableRef(d, spec.Table)
	if err != nil {
		return "", nil, err
	}
	whereSQL, args, err := buildWhereClause(d, spec.Conditions, nil)
	if err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("DELETE FROM %s%s", tbl, whereSQL), args, nil
}

// NormalizeColumnType maps raw database type names to Newcoze workflow types.
func NormalizeColumnType(rawType string) string {
	t := strings.ToLower(strings.TrimSpace(rawType))
	if idx := strings.IndexByte(t, '('); idx >= 0 {
		t = strings.TrimSpace(t[:idx])
	}
	switch {
	case strings.Contains(t, "bool"), t == "bit":
		return "boolean"
	case strings.Contains(t, "tinyint"), strings.Contains(t, "smallint"),
		strings.Contains(t, "mediumint"), strings.Contains(t, "bigint"),
		t == "int", t == "int2", t == "int4", t == "int8",
		t == "integer", strings.Contains(t, "serial"):
		return "integer"
	case strings.Contains(t, "float"), strings.Contains(t, "double"),
		strings.Contains(t, "real"), strings.Contains(t, "decimal"),
		strings.Contains(t, "numeric"), strings.Contains(t, "money"),
		t == "number", t == "binary_float", t == "binary_double":
		return "number"
	case strings.Contains(t, "date"), strings.Contains(t, "time"), strings.Contains(t, "year"):
		return "time"
	case strings.Contains(t, "json"):
		return "object"
	default:
		return "string"
	}
}
