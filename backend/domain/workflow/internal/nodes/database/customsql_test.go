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
