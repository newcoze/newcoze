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
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

func TestAllDialectsSQLBuildersAndQuoting(t *testing.T) {
	spec := SelectSpec{
		Table:  TableRef{Schema: "app", Name: "users"},
		Fields: []string{"id", "full_name"},
		Conditions: &ConditionGroup{
			Relation: RelationAND,
			Conditions: []Condition{
				{Field: "status", Operator: OpEqual, Value: "active"},
				{Field: "role", Operator: OpIn, Value: []string{"admin", "editor"}},
				{Field: "deleted_at", Operator: OpIsNull},
			},
		},
		Limit:  20,
		Offset: 40,
	}

	pg, _ := GetDialect(DBTypePostgres)
	sqlStr, args, err := pg.BuildSelect(spec)
	require.NoError(t, err)
	require.Equal(t, `SELECT "id", "full_name" FROM "app"."users" WHERE "status" = $1 AND "role" IN ($2, $3) AND "deleted_at" IS NULL LIMIT $4 OFFSET $5`, sqlStr)
	require.Equal(t, []any{"active", "admin", "editor", 20, 40}, args)
	require.Equal(t, `"a""b"`, pg.QuoteIdent(`a"b`))

	my, _ := GetDialect(DBTypeMySQL)
	sqlStr, args, err = my.BuildSelect(spec)
	require.NoError(t, err)
	require.Equal(t, "SELECT `id`, `full_name` FROM `app`.`users` WHERE `status` = ? AND `role` IN (?, ?) AND `deleted_at` IS NULL LIMIT ? OFFSET ?", sqlStr)
	require.Equal(t, []any{"active", "admin", "editor", 20, 40}, args)
	require.Equal(t, "`a``b`", my.QuoteIdent("a`b"))

	ms, _ := GetDialect(DBTypeSQLServer)
	sqlStr, args, err = ms.BuildSelect(spec)
	require.NoError(t, err)
	require.Equal(t, `SELECT [id], [full_name] FROM [app].[users] WHERE [status] = @p1 AND [role] IN (@p2, @p3) AND [deleted_at] IS NULL ORDER BY (SELECT NULL) OFFSET @p4 ROWS FETCH NEXT @p5 ROWS ONLY`, sqlStr)
	require.Equal(t, []any{"active", "admin", "editor", 40, 20}, args)
	require.Equal(t, "[a]]b]", ms.QuoteIdent("a]b"))

	ora, _ := GetDialect(DBTypeOracle)
	sqlStr, args, err = ora.BuildSelect(spec)
	require.NoError(t, err)
	require.Equal(t, `SELECT "id", "full_name" FROM "app"."users" WHERE "status" = :1 AND "role" IN (:2, :3) AND "deleted_at" IS NULL OFFSET :4 ROWS FETCH NEXT :5 ROWS ONLY`, sqlStr)
	require.Equal(t, []any{"active", "admin", "editor", 40, 20}, args)
}

func TestCustomSQLFullParameterizationPreventsInjection(t *testing.T) {
	pg, _ := GetDialect(DBTypePostgres)
	my, _ := GetDialect(DBTypeMySQL)
	ms, _ := GetDialect(DBTypeSQLServer)
	ora, _ := GetDialect(DBTypeOracle)

	tpl := "SELECT * FROM users WHERE id = {{id}} AND name = '{{name}}' AND tag = `{{meta.tag}}` AND item = {{items[0]}}"
	params := map[string]any{
		"id":    "1 OR 1=1",
		"name":  "'; DROP TABLE users;--",
		"meta":  map[string]any{"tag": "vip"},
		"items": []any{"first"},
	}

	s, args, err := RenderCustomSQL(pg, tpl, params)
	require.NoError(t, err)
	require.Equal(t, "SELECT * FROM users WHERE id = $1 AND name = $2 AND tag = $3 AND item = $4", s)
	require.Equal(t, []any{"1 OR 1=1", "'; DROP TABLE users;--", "vip", "first"}, args)

	s, _, err = RenderCustomSQL(my, tpl, params)
	require.NoError(t, err)
	require.Equal(t, "SELECT * FROM users WHERE id = ? AND name = ? AND tag = ? AND item = ?", s)

	s, _, err = RenderCustomSQL(ms, tpl, params)
	require.NoError(t, err)
	require.Equal(t, "SELECT * FROM users WHERE id = @p1 AND name = @p2 AND tag = @p3 AND item = @p4", s)

	s, _, err = RenderCustomSQL(ora, tpl, params)
	require.NoError(t, err)
	require.Equal(t, "SELECT * FROM users WHERE id = :1 AND name = :2 AND tag = :3 AND item = :4", s)
}

func TestProtectPanicRecoveryAndSanitization(t *testing.T) {
	pg, _ := GetDialect(DBTypePostgres)
	_, err := Protect(context.Background(), pg, []string{"super-secret-pwd"}, func(context.Context) (int, error) {
		panic("boom super-secret-pwd postgres://admin:super-secret-pwd@10.0.0.1:5432/db")
	})
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrDBExecFailed))
	require.NotContains(t, err.Error(), "super-secret-pwd")
	require.Contains(t, err.Error(), "***")
}

func TestCircuitBreakerTransitions(t *testing.T) {
	cb := newCircuitBreaker()
	now := time.Now()
	cb.now = func() time.Time { return now }

	require.True(t, cb.Allow())
	cb.RecordUnavailableFailure()
	cb.RecordUnavailableFailure()
	require.True(t, cb.Allow())
	cb.RecordUnavailableFailure()
	require.False(t, cb.Allow(), "breaker must open after 3 failures")

	now = now.Add(31 * time.Second)
	require.True(t, cb.Allow(), "breaker allows single half-open probe")
	require.False(t, cb.Allow(), "breaker rejects concurrent probes while half-open")

	cb.RecordUnavailableFailure()
	require.False(t, cb.Allow(), "failed probe reopens breaker")

	now = now.Add(31 * time.Second)
	require.True(t, cb.Allow())
	cb.RecordSuccess()
	require.True(t, cb.Allow())
	require.True(t, cb.Allow())
}

func TestScanRowsTruncationAndNormalization(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	defer db.Close()

	_, err = db.Exec("CREATE TABLE items (id INTEGER, name TEXT, score REAL)")
	require.NoError(t, err)
	for i := 1; i <= 10; i++ {
		_, err = db.Exec("INSERT INTO items (id, name, score) VALUES (?, ?, ?)", i, "row-payload-value", float64(i)*1.5)
		require.NoError(t, err)
	}

	rows, err := db.Query("SELECT id, name, score FROM items ORDER BY id")
	require.NoError(t, err)
	defer rows.Close()

	res, err := ScanRows(rows, 3, DefaultMaxBytes)
	require.NoError(t, err)
	require.True(t, res.Truncated)
	require.Equal(t, int64(3), res.RowNum)
	require.Equal(t, int64(1), res.Rows[0]["id"])
	require.Equal(t, float64(1.5), res.Rows[0]["score"])
}

func TestExecAnySQLReturnsRowsAffectedForDML(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	defer db.Close()

	_, err = db.Exec("CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT)")
	require.NoError(t, err)

	ctx := context.Background()
	res, err := execAnySQL(ctx, db.QueryContext, db.ExecContext, "INSERT INTO notes (id, body) VALUES (?, ?), (?, ?)", []any{1, "a", 2, "b"}, 100, DefaultMaxBytes)
	require.NoError(t, err)
	require.Equal(t, int64(2), res.RowNum)
	require.Empty(t, res.Rows)

	res, err = execAnySQL(ctx, db.QueryContext, db.ExecContext, "/* update */ UPDATE notes SET body = ? WHERE id = ?", []any{"updated", 1}, 100, DefaultMaxBytes)
	require.NoError(t, err)
	require.Equal(t, int64(1), res.RowNum)

	res, err = execAnySQL(ctx, db.QueryContext, db.ExecContext, "-- select\nSELECT id, body FROM notes ORDER BY id", nil, 100, DefaultMaxBytes)
	require.NoError(t, err)
	require.Equal(t, int64(2), res.RowNum)
	require.Equal(t, "updated", res.Rows[0]["body"])
}
