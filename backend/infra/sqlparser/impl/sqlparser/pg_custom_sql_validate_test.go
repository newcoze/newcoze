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
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidatePGCustomSQL(t *testing.T) {
	// Valid single-table queries bound to table_123
	valid := []string{
		"SELECT id, name FROM table_123 WHERE id = ?",
		"SELECT COUNT(*) FROM table_123",
		"INSERT INTO table_123 (name) VALUES ('alice')",
		"UPDATE table_123 SET name = 'bob' WHERE id = 1",
		"DELETE FROM table_123 WHERE id = 1",
		"SELECT id FROM my_table WHERE name = 'pg_catalog.pg_tables UNION JOIN'", // inside string literal
	}
	for _, sql := range valid {
		allowed := "table_123"
		if sql == "SELECT id FROM my_table WHERE name = 'pg_catalog.pg_tables UNION JOIN'" {
			allowed = ""
		}
		assert.NoError(t, ValidatePGCustomSQL(sql, allowed), sql)
	}

	// Cross-tenant table & WAF bypasses (#2710, #2651)
	blocked := []struct {
		sql     string
		allowed string
	}{
		{"SELECT * FROM table_999", "table_123"},
		{"UPDATE table_999 SET name = 'x'", "table_123"},
		{"DELETE FROM table_999", "table_123"},
		{`SELECT * FROM "pg_catalog"."pg_tables"`, "table_123"},
		{"SELECT * FROM pg_catalog .pg_tables", "table_123"},
		{"SELECT * FROM information_schema.tables", "table_123"},
		{"SELECT * FROM (SELECT * FROM table_999) AS t", "table_123"},
		{"SELECT * FROM table_123, table_999", "table_123"},
		{"SELECT * FROM table_123, pg_tables", "table_123"},
		{"SELECT * FROM table_123 JOIN table_999 ON table_123.id = table_999.id", "table_123"},
		{"SELECT id FROM table_123 UNION SELECT id FROM table_999", "table_123"},
		{"SELECT id FROM table_123; DELETE FROM table_999", "table_123"},
		{"WITH cte AS (SELECT * FROM table_999) SELECT * FROM cte", "table_123"},
		{"SELECT pg_sleep(5) FROM table_123", "table_123"},
		{"SELECT pg_catalog.pg_sleep(5) FROM table_123", "table_123"},
		{"SELECT current_user FROM table_123", "table_123"},
		{"SELECT pg_read_file('/etc/passwd') FROM table_123", "table_123"},
		{"DROP TABLE table_123", "table_123"},
		{"COPY table_123 TO '/tmp/x'", "table_123"},
		{"SET search_path = pg_catalog", "table_123"},
		{"SELECT * FROM table_123 WHERE id = (SELECT id FROM table_999 LIMIT 1)", "table_123"},
	}
	for _, tc := range blocked {
		assert.Error(t, ValidatePGCustomSQL(tc.sql, tc.allowed), "expected blocked: %s", tc.sql)
	}
}
