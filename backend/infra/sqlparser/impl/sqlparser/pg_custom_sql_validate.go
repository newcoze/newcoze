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

package sqlparser

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/cockroachdb/cockroachdb-parser/pkg/sql/sem/tree"
)

var blockedSystemSchemas = map[string]bool{
	"pg_catalog":         true,
	"pg_toast":           true,
	"information_schema": true,
	"performance_schema": true,
	"mysql":              true,
	"sys":                true,
}

var blockedCustomSQLFuncs = map[string]bool{
	"pg_sleep":             true,
	"pg_sleep_for":         true,
	"pg_sleep_until":       true,
	"pg_read_file":         true,
	"pg_read_binary_file":  true,
	"pg_ls_dir":            true,
	"pg_stat_file":         true,
	"lo_import":            true,
	"lo_export":            true,
	"lo_get":               true,
	"lo_put":               true,
	"dblink":               true,
	"dblink_exec":          true,
	"dblink_connect":       true,
	"query_to_xml":         true,
	"pg_terminate_backend": true,
	"pg_cancel_backend":    true,
	"pg_reload_conf":       true,
	"pg_rotate_logfile":    true,
	"set_config":           true,
	"current_setting":      true,
	"inet_server_addr":     true,
	"inet_client_addr":     true,
	"current_user":         true,
	"session_user":         true,
	"system_user":          true,
	"current_role":         true,
	"user":                 true,
	"load_file":            true,
	"benchmark":            true,
	"sleep":                true,
	"version":              true,
}

// ValidatePGCustomSQL enforces AST-level safety rules for workflow custom SQL
// executed on PostgreSQL. It rejects multi-statement SQL, non-DML statements,
// CTEs, UNION/INTERSECT/EXCEPT, JOINs, schema/catalog qualifiers (including
// quoted or whitespace-separated forms), dangerous functions, and (when
// allowedTable is non-empty) any table reference other than allowedTable.
func ValidatePGCustomSQL(sql string, allowedTable string) error {
	if strings.TrimSpace(sql) == "" {
		return fmt.Errorf("SQL is empty")
	}

	stmt, err := pgParseOne(sql)
	if err != nil {
		return fmt.Errorf("invalid SQL syntax: %w", err)
	}

	switch s := stmt.AST.(type) {
	case *tree.Select:
		if s.With != nil {
			return fmt.Errorf("CTE (WITH) queries are not allowed")
		}
		if _, isUnion := s.Select.(*tree.UnionClause); isUnion {
			return fmt.Errorf("UNION/INTERSECT/EXCEPT queries are not allowed")
		}
	case *tree.Insert:
		if s.With != nil {
			return fmt.Errorf("CTE (WITH) queries are not allowed")
		}
	case *tree.Update:
		if s.With != nil {
			return fmt.Errorf("CTE (WITH) queries are not allowed")
		}
	case *tree.Delete:
		if s.With != nil {
			return fmt.Errorf("CTE (WITH) queries are not allowed")
		}
	default:
		return fmt.Errorf("unsupported SQL statement type: %T", stmt.AST)
	}

	var validationErr error
	setErr := func(format string, args ...any) {
		if validationErr == nil {
			validationErr = fmt.Errorf(format, args...)
		}
	}

	seen := make(map[uintptr]bool)
	walkPGTree(reflect.ValueOf(stmt.AST), func(v reflect.Value) {
		if validationErr != nil {
			return
		}
		switch n := v.Interface().(type) {
		case *tree.UnionClause:
			setErr("UNION/INTERSECT/EXCEPT queries are not allowed")
		case *tree.JoinTableExpr:
			setErr("JOIN queries are not allowed")
		case *tree.With:
			if n != nil {
				setErr("CTE (WITH) queries are not allowed")
			}
		case *tree.TableName:
			if n.ExplicitCatalog || n.ExplicitSchema {
				setErr("schema- or catalog-qualified table %q is not allowed", n.String())
				return
			}
			tbl := string(n.ObjectName)
			if blockedSystemSchemas[strings.ToLower(tbl)] {
				setErr("access to system table %q is not allowed", tbl)
				return
			}
			if allowedTable != "" && !strings.EqualFold(tbl, allowedTable) {
				setErr("invalid table name: %s, only %s is allowed", tbl, allowedTable)
				return
			}
		case *tree.SelectClause:
			if n.From.Tables != nil && len(n.From.Tables) > 1 {
				setErr("multiple tables in FROM clause are not allowed")
				return
			}
		case *tree.FuncExpr:
			fnRaw := strings.ToLower(strings.TrimSpace(n.Func.String()))
			// Reject schema-qualified functions (e.g. pg_catalog.pg_sleep).
			if strings.Contains(fnRaw, ".") {
				setErr("schema-qualified function %q is not allowed", fnRaw)
				return
			}
			fnRaw = strings.Trim(fnRaw, `"`)
			if blockedCustomSQLFuncs[fnRaw] {
				setErr("dangerous function %s is not allowed", fnRaw)
				return
			}
		case *tree.UnresolvedName:
			if n.NumParts >= 2 {
				for i := 1; i < n.NumParts; i++ {
					part := strings.ToLower(n.Parts[i])
					if blockedSystemSchemas[part] {
						setErr("access to system schema %q is not allowed", n.Parts[i])
						return
					}
				}
			}
		}
	}, seen)

	return validationErr
}
