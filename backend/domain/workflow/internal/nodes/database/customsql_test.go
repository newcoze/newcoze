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

package database

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	crossdatasource "github.com/newcoze/newcoze/backend/crossdomain/datasource"
	dsEntity "github.com/newcoze/newcoze/backend/domain/datasource/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/infra/extdb"
)

type stubExecutor struct {
	lastQuery  *crossdatasource.QueryRequest
	lastInsert *crossdatasource.InsertRequest
	lastUpdate *crossdatasource.UpdateRequest
	lastDelete *crossdatasource.DeleteRequest
	lastCustom *crossdatasource.CustomSQLRequest
	result     *extdb.QueryResult
	err        error
}

func (s *stubExecutor) Query(_ context.Context, req *crossdatasource.QueryRequest) (*extdb.QueryResult, error) {
	s.lastQuery = req
	return s.result, s.err
}
func (s *stubExecutor) Insert(_ context.Context, req *crossdatasource.InsertRequest) (*extdb.QueryResult, error) {
	s.lastInsert = req
	return s.result, s.err
}
func (s *stubExecutor) Update(_ context.Context, req *crossdatasource.UpdateRequest) (*extdb.QueryResult, error) {
	s.lastUpdate = req
	return s.result, s.err
}
func (s *stubExecutor) Delete(_ context.Context, req *crossdatasource.DeleteRequest) (*extdb.QueryResult, error) {
	s.lastDelete = req
	return s.result, s.err
}
func (s *stubExecutor) CustomSQL(_ context.Context, req *crossdatasource.CustomSQLRequest) (*extdb.QueryResult, error) {
	s.lastCustom = req
	return s.result, s.err
}
func (s *stubExecutor) MGetConnections(context.Context, []int64) ([]*dsEntity.Connection, error) {
	return nil, nil
}
func (s *stubExecutor) MGetTables(context.Context, []int64) ([]*dsEntity.SelectedTable, error) {
	return nil, nil
}

func testOutputTypes() map[string]*vo.TypeInfo {
	return map[string]*vo.TypeInfo{
		"outputList": {
			Type: vo.DataTypeArray,
			ElemTypeInfo: &vo.TypeInfo{
				Type: vo.DataTypeObject,
				Properties: map[string]*vo.TypeInfo{
					"id":   {Type: vo.DataTypeInteger},
					"name": {Type: vo.DataTypeString},
				},
			},
		},
		"rowNum":    {Type: vo.DataTypeInteger},
		"truncated": {Type: vo.DataTypeBoolean},
	}
}

func TestCustomSQLPassesRawTemplateAndParams(t *testing.T) {
	stub := &stubExecutor{
		result: &extdb.QueryResult{
			Rows:      []map[string]any{{"id": int64(7), "name": "alice"}},
			RowNum:    1,
			Truncated: false,
		},
	}
	prev := crossdatasource.DefaultSVC()
	crossdatasource.SetDefaultSVC(stub)
	t.Cleanup(func() { crossdatasource.SetDefaultSVC(prev) })

	node := &CustomSQL{
		connectionID: 42,
		sqlTemplate:  "SELECT id, name FROM users WHERE name = '{{name}}' AND id = {{id}}",
		outputTypes:  testOutputTypes(),
	}
	out, err := node.Invoke(context.Background(), map[string]any{"name": "alice", "id": "1 OR 1=1"})
	require.NoError(t, err)
	require.NotNil(t, stub.lastCustom)
	require.Equal(t, int64(42), stub.lastCustom.ConnectionID)
	require.Equal(t, node.sqlTemplate, stub.lastCustom.SQLTemplate)
	require.Equal(t, "1 OR 1=1", stub.lastCustom.Params["id"])
	require.Equal(t, int64(1), out["rowNum"])
	require.Equal(t, false, out["truncated"])
}

func TestQueryInsertUpdateDeleteUseFieldNames(t *testing.T) {
	stub := &stubExecutor{
		result: &extdb.QueryResult{
			Rows:      []map[string]any{{"id": int64(1), "name": "bob"}},
			RowNum:    1,
			Truncated: true,
		},
	}
	prev := crossdatasource.DefaultSVC()
	crossdatasource.SetDefaultSVC(stub)
	t.Cleanup(func() { crossdatasource.SetDefaultSVC(prev) })

	cg := &ClauseGroup{
		Relation: extdb.RelationAND,
		Clauses:  []ClauseItem{{Field: "status", Operator: extdb.OpEqual}},
	}

	q := &Query{
		connectionID: 10, tableID: 20,
		queryFields: []string{"id", "name"},
		clauseGroup: cg,
		limit:       50,
		outputTypes: testOutputTypes(),
	}
	out, err := q.Invoke(context.Background(), map[string]any{"__condition_right_0": "active"})
	require.NoError(t, err)
	require.Equal(t, []string{"id", "name"}, stub.lastQuery.Fields)
	require.Equal(t, "status", stub.lastQuery.Conditions.Conditions[0].Field)
	require.Equal(t, true, out["truncated"])

	ins := &Insert{connectionID: 10, tableID: 20, outputTypes: testOutputTypes()}
	_, err = ins.Invoke(context.Background(), map[string]any{"__setting_field_name": "carol"})
	require.NoError(t, err)
	require.Equal(t, "carol", stub.lastInsert.Fields["name"])

	upd := &Update{connectionID: 10, tableID: 20, clauseGroup: cg, outputTypes: testOutputTypes()}
	_, err = upd.Invoke(context.Background(), map[string]any{"__setting_field_name": "dave", "__condition_right_0": "pending"})
	require.NoError(t, err)
	require.Equal(t, "dave", stub.lastUpdate.Fields["name"])
	require.Equal(t, "pending", stub.lastUpdate.Conditions.Conditions[0].Value)

	del := &Delete{connectionID: 10, tableID: 20, clauseGroup: cg, outputTypes: testOutputTypes()}
	_, err = del.Invoke(context.Background(), map[string]any{"__condition_right_0": "archived"})
	require.NoError(t, err)
	require.Equal(t, "archived", stub.lastDelete.Conditions.Conditions[0].Value)
}

func TestValidateCustomSQLSafety(t *testing.T) {
	tests := []struct {
		name           string
		sql            string
		allowDDL       bool
		allowFullTable bool
		wantErr        bool
	}{
		{
			name:    "cte_with_where_unconditional_delete_rejected",
			sql:     "WITH cte AS (SELECT 1 WHERE 1=1) DELETE FROM users",
			wantErr: true,
		},
		{
			name:    "cte_with_where_unconditional_update_rejected",
			sql:     "WITH cte AS (SELECT id FROM users WHERE active = 0) UPDATE users SET name = 'x'",
			wantErr: true,
		},
		{
			name:    "update_with_subquery_where_only_rejected",
			sql:     "UPDATE users SET name = (SELECT name FROM other WHERE id = 1)",
			wantErr: true,
		},
		{
			name:    "mysql_hash_comment_hiding_where_rejected",
			sql:     "DELETE FROM users # WHERE id = 1",
			wantErr: true,
		},
		{
			name:    "pg_dollar_quote_hiding_where_rejected",
			sql:     "UPDATE users SET note = $$ WHERE id = 1 $$",
			wantErr: true,
		},
		{
			name:    "pg_tagged_dollar_quote_hiding_where_rejected",
			sql:     "UPDATE users SET note = $tag$ WHERE id = 1 $tag$",
			wantErr: true,
		},
		{
			name:    "normal_update_with_where_accepted",
			sql:     "UPDATE users SET active = 0 WHERE id = 42",
			wantErr: false,
		},
		{
			name:    "normal_delete_with_where_accepted",
			sql:     "DELETE FROM users WHERE id = 42",
			wantErr: false,
		},
		{
			name:    "cte_delete_with_top_level_where_accepted",
			sql:     "WITH cte AS (SELECT id FROM users WHERE active = 0) DELETE FROM users WHERE id IN (SELECT id FROM cte)",
			wantErr: false,
		},
		{
			name:           "allow_full_table_permits_cte_delete",
			sql:            "WITH cte AS (SELECT 1 WHERE 1=1) DELETE FROM users",
			allowFullTable: true,
			wantErr:        false,
		},
		{
			name:    "mysql_exec_comment_ddl_rejected",
			sql:     "/*!50000 DROP TABLE users */",
			wantErr: true,
		},
		{
			name:    "mysql_exec_comment_unconditional_delete_rejected",
			sql:     "/*! DELETE FROM users */",
			wantErr: true,
		},
		{
			name:    "backtick_where_table_unconditional_delete_rejected",
			sql:     "DELETE FROM `where`",
			wantErr: true,
		},
		{
			name:    "backtick_where_column_unconditional_update_rejected",
			sql:     "UPDATE users SET `where` = 1",
			wantErr: true,
		},
		{
			name:    "backtick_where_table_with_where_clause_accepted",
			sql:     "DELETE FROM `where` WHERE id = 1",
			wantErr: false,
		},
		{
			name:    "normal_block_comment_ddl_accepted",
			sql:     "/* DROP TABLE users */ SELECT 1",
			wantErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateCustomSQLSafety(tc.sql, tc.allowDDL, tc.allowFullTable)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func makeLiteralBoolParam(name string, val any) *vo.Param {
	return &vo.Param{
		Name: name,
		Input: &vo.BlockInput{
			Type: vo.VariableTypeBoolean,
			Value: &vo.BlockInputValue{
				Type:    vo.BlockInputValueTypeLiteral,
				Content: val,
			},
		},
	}
}

func makeRefParam(name string) *vo.Param {
	return &vo.Param{
		Name: name,
		Input: &vo.BlockInput{
			Type: vo.VariableTypeBoolean,
			Value: &vo.BlockInputValue{
				Type: vo.BlockInputValueTypeRef,
				Content: map[string]any{
					"source":  string(vo.RefSourceTypeBlockOutput),
					"blockID": "100001",
					"name":    name,
				},
			},
		},
	}
}

func TestAllowFlagsCannotBeBypassedByRuntimeInput(t *testing.T) {
	stub := &stubExecutor{
		result: &extdb.QueryResult{RowNum: 1},
	}
	prev := crossdatasource.DefaultSVC()
	crossdatasource.SetDefaultSVC(stub)
	t.Cleanup(func() { crossdatasource.SetDefaultSVC(prev) })

	t.Run("custom_sql_ddl_runtime_bypass_blocked", func(t *testing.T) {
		node := &CustomSQL{
			connectionID: 1,
			sqlTemplate:  "DROP TABLE users",
			outputTypes:  testOutputTypes(),
		}
		_, err := node.Invoke(context.Background(), map[string]any{"allow_ddl": true})
		require.Error(t, err)
		require.Nil(t, stub.lastCustom)
	})

	t.Run("custom_sql_full_table_runtime_bypass_blocked", func(t *testing.T) {
		node := &CustomSQL{
			connectionID: 1,
			sqlTemplate:  "DELETE FROM users",
			outputTypes:  testOutputTypes(),
		}
		_, err := node.Invoke(context.Background(), map[string]any{"allow_full_table": true})
		require.Error(t, err)
		require.Nil(t, stub.lastCustom)
	})

	t.Run("update_full_table_runtime_bypass_blocked", func(t *testing.T) {
		node := &Update{
			connectionID: 1,
			tableID:      2,
			clauseGroup:  &ClauseGroup{Relation: extdb.RelationAND},
			outputTypes:  testOutputTypes(),
		}
		_, err := node.Invoke(context.Background(), map[string]any{
			"allow_full_table":     true,
			"__setting_field_name": "x",
		})
		require.Error(t, err)
		require.Nil(t, stub.lastUpdate)
	})

	t.Run("delete_full_table_runtime_bypass_blocked", func(t *testing.T) {
		node := &Delete{
			connectionID: 1,
			tableID:      2,
			clauseGroup:  &ClauseGroup{Relation: extdb.RelationAND},
			outputTypes:  testOutputTypes(),
		}
		_, err := node.Invoke(context.Background(), map[string]any{"allow_full_table": true})
		require.Error(t, err)
		require.Nil(t, stub.lastDelete)
	})
}

func TestAdaptParsesStaticLiteralAllowFlagsOnly(t *testing.T) {
	stub := &stubExecutor{
		result: &extdb.QueryResult{RowNum: 1},
	}
	prev := crossdatasource.DefaultSVC()
	crossdatasource.SetDefaultSVC(stub)
	t.Cleanup(func() { crossdatasource.SetDefaultSVC(prev) })

	t.Run("custom_sql_static_literal_allows_ddl_and_full_table", func(t *testing.T) {
		cfg := &CustomSQLConfig{}
		nodeVO := &vo.Node{
			ID: "sql_1",
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "CustomSQL"},
				Inputs: &vo.Inputs{
					DatabaseNode: &vo.DatabaseNode{
						DatasourceRef: &vo.DatasourceRef{ConnectionID: "10"},
						SQL:           "DROP TABLE tmp; DELETE FROM users",
					},
					InputParameters: []*vo.Param{
						makeLiteralBoolParam(allowDDLKey, true),
						makeLiteralBoolParam(allowFullTableKey, "true"),
					},
				},
			},
		}
		ns, err := cfg.Adapt(context.Background(), nodeVO)
		require.NoError(t, err)
		require.True(t, cfg.AllowDDL)
		require.True(t, cfg.AllowFullTable)

		built, err := cfg.Build(context.Background(), ns)
		require.NoError(t, err)
		_, err = built.(*CustomSQL).Invoke(context.Background(), map[string]any{})
		require.NoError(t, err)
	})

	t.Run("custom_sql_dynamic_ref_ignored", func(t *testing.T) {
		cfg := &CustomSQLConfig{}
		nodeVO := &vo.Node{
			ID: "sql_2",
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "CustomSQL"},
				Inputs: &vo.Inputs{
					DatabaseNode: &vo.DatabaseNode{
						DatasourceRef: &vo.DatasourceRef{ConnectionID: "10"},
						SQL:           "DROP TABLE tmp",
					},
					InputParameters: []*vo.Param{
						makeRefParam(allowDDLKey),
						makeRefParam(allowFullTableKey),
					},
				},
			},
		}
		ns, err := cfg.Adapt(context.Background(), nodeVO)
		require.NoError(t, err)
		require.False(t, cfg.AllowDDL)
		require.False(t, cfg.AllowFullTable)

		built, err := cfg.Build(context.Background(), ns)
		require.NoError(t, err)
		_, err = built.(*CustomSQL).Invoke(context.Background(), map[string]any{
			allowDDLKey:       true,
			allowFullTableKey: true,
		})
		require.Error(t, err)
	})

	t.Run("update_static_literal_vs_ref", func(t *testing.T) {
		cfgLiteral := &UpdateConfig{}
		nodeLiteral := &vo.Node{
			ID: "upd_1",
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "Update"},
				Inputs: &vo.Inputs{
					DatabaseNode: &vo.DatabaseNode{
						DatasourceRef: &vo.DatasourceRef{ConnectionID: "10", TableID: "20"},
						UpdateParam:   &vo.UpdateParam{},
					},
					InputParameters: []*vo.Param{makeLiteralBoolParam(allowFullTableKey, true)},
				},
			},
		}
		ns, err := cfgLiteral.Adapt(context.Background(), nodeLiteral)
		require.NoError(t, err)
		require.True(t, cfgLiteral.AllowFullTable)
		built, err := cfgLiteral.Build(context.Background(), ns)
		require.NoError(t, err)
		_, err = built.(*Update).Invoke(context.Background(), map[string]any{"__setting_field_name": "ok"})
		require.NoError(t, err)

		cfgRef := &UpdateConfig{}
		nodeRef := &vo.Node{
			ID: "upd_2",
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "Update"},
				Inputs: &vo.Inputs{
					DatabaseNode: &vo.DatabaseNode{
						DatasourceRef: &vo.DatasourceRef{ConnectionID: "10", TableID: "20"},
						UpdateParam:   &vo.UpdateParam{},
					},
					InputParameters: []*vo.Param{makeRefParam(allowFullTableKey)},
				},
			},
		}
		nsRef, err := cfgRef.Adapt(context.Background(), nodeRef)
		require.NoError(t, err)
		require.False(t, cfgRef.AllowFullTable)
		builtRef, err := cfgRef.Build(context.Background(), nsRef)
		require.NoError(t, err)
		_, err = builtRef.(*Update).Invoke(context.Background(), map[string]any{
			allowFullTableKey:      true,
			"__setting_field_name": "blocked",
		})
		require.Error(t, err)
	})

	t.Run("delete_static_literal_vs_ref", func(t *testing.T) {
		cfgLiteral := &DeleteConfig{}
		nodeLiteral := &vo.Node{
			ID: "del_1",
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "Delete"},
				Inputs: &vo.Inputs{
					DatabaseNode: &vo.DatabaseNode{
						DatasourceRef: &vo.DatasourceRef{ConnectionID: "10", TableID: "20"},
						DeleteParam:   &vo.DeleteParam{},
					},
					InputParameters: []*vo.Param{makeLiteralBoolParam(allowFullTableKey, true)},
				},
			},
		}
		ns, err := cfgLiteral.Adapt(context.Background(), nodeLiteral)
		require.NoError(t, err)
		require.True(t, cfgLiteral.AllowFullTable)
		built, err := cfgLiteral.Build(context.Background(), ns)
		require.NoError(t, err)
		_, err = built.(*Delete).Invoke(context.Background(), map[string]any{})
		require.NoError(t, err)

		cfgRef := &DeleteConfig{}
		nodeRef := &vo.Node{
			ID: "del_2",
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "Delete"},
				Inputs: &vo.Inputs{
					DatabaseNode: &vo.DatabaseNode{
						DatasourceRef: &vo.DatasourceRef{ConnectionID: "10", TableID: "20"},
						DeleteParam:   &vo.DeleteParam{},
					},
					InputParameters: []*vo.Param{makeRefParam(allowFullTableKey)},
				},
			},
		}
		nsRef, err := cfgRef.Adapt(context.Background(), nodeRef)
		require.NoError(t, err)
		require.False(t, cfgRef.AllowFullTable)
		builtRef, err := cfgRef.Build(context.Background(), nsRef)
		require.NoError(t, err)
		_, err = builtRef.(*Delete).Invoke(context.Background(), map[string]any{allowFullTableKey: true})
		require.Error(t, err)
	})
}
