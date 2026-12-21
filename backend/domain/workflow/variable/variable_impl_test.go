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

package variable

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/compose"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/api/model/data/variable/kvmemory"
	"github.com/newcoze/newcoze/backend/api/model/data/variable/project_memory"
	crossvariables "github.com/newcoze/newcoze/backend/crossdomain/variables"
	variablesModel "github.com/newcoze/newcoze/backend/crossdomain/variables/model"
	"github.com/newcoze/newcoze/backend/domain/memory/variables/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

type fakeVariablesSVC struct {
	getChannelFn func(ctx context.Context, e *variablesModel.UserVariableMeta, keywords []string, varChannel *project_memory.VariableChannel) ([]*kvmemory.KVItem, error)
	setFn        func(ctx context.Context, e *variablesModel.UserVariableMeta, items []*kvmemory.KVItem) ([]string, error)
	getProjFn    func(ctx context.Context, projectID, version string) (*entity.VariablesMeta, error)
	getAgentFn   func(ctx context.Context, agentID int64, version string) (*entity.VariablesMeta, error)
}

func (f *fakeVariablesSVC) GetVariableInstance(context.Context, *variablesModel.UserVariableMeta, []string) ([]*kvmemory.KVItem, error) {
	return nil, nil
}
func (f *fakeVariablesSVC) SetVariableInstance(ctx context.Context, e *variablesModel.UserVariableMeta, items []*kvmemory.KVItem) ([]string, error) {
	return f.setFn(ctx, e, items)
}
func (f *fakeVariablesSVC) DecryptSysUUIDKey(context.Context, string) *variablesModel.UserVariableMeta {
	return nil
}
func (f *fakeVariablesSVC) GetVariableChannelInstance(ctx context.Context, e *variablesModel.UserVariableMeta, keywords []string, varChannel *project_memory.VariableChannel) ([]*kvmemory.KVItem, error) {
	return f.getChannelFn(ctx, e, keywords, varChannel)
}
func (f *fakeVariablesSVC) GetProjectVariablesMeta(ctx context.Context, projectID, version string) (*entity.VariablesMeta, error) {
	return f.getProjFn(ctx, projectID, version)
}
func (f *fakeVariablesSVC) GetAgentVariableMeta(ctx context.Context, agentID int64, version string) (*entity.VariablesMeta, error) {
	return f.getAgentFn(ctx, agentID, version)
}

func TestVarStore_Get(t *testing.T) {
	ctx := context.Background()
	h := NewVariableHandler()
	h.UserVarStore.Init(ctx)

	mockey.PatchConvey("Get validates required store info and path", t, func() {
		_, err := h.UserVarStore.Get(ctx, compose.FieldPath{"k"})
		assert.ErrorContains(t, err, "App ID or Agent ID")

		_, err = h.UserVarStore.Get(ctx, compose.FieldPath{}, WithStoreInfo(StoreInfo{AppID: ptr.Of(int64(1))}))
		assert.ErrorContains(t, err, "field path is required")
	})

	mockey.PatchConvey("Get decodes all types and nested object path", t, func() {
		cases := []struct {
			name     string
			schema   string
			val      string
			path     compose.FieldPath
			expected any
			wantErr  bool
		}{
			{
				name:     "string",
				schema:   `{"type":"string"}`,
				val:      "hello",
				path:     compose.FieldPath{"s"},
				expected: "hello",
			},
			{
				name:     "integer empty and value",
				schema:   `{"type":"integer"}`,
				val:      "",
				path:     compose.FieldPath{"i0"},
				expected: int64(0),
			},
			{
				name:     "integer value",
				schema:   `{"type":"integer"}`,
				val:      "42",
				path:     compose.FieldPath{"i"},
				expected: int64(42),
			},
			{
				name:     "integer empty",
				schema:   `{"type":"integer"}`,
				val:      "",
				path:     compose.FieldPath{"i0"},
				expected: int64(0),
			},
			{
				name:     "number value (schema type float)",
				schema:   `{"type":"float"}`,
				val:      "3.5",
				path:     compose.FieldPath{"n"},
				expected: 3.5,
			},
			{
				name:     "number empty",
				schema:   `{"type":"float"}`,
				val:      "",
				path:     compose.FieldPath{"n0"},
				expected: float64(0),
			},
			{
				name:     "boolean empty and value",
				schema:   `{"type":"boolean"}`,
				val:      "",
				path:     compose.FieldPath{"b0"},
				expected: false,
			},
			{
				name:     "boolean true",
				schema:   `{"type":"boolean"}`,
				val:      "true",
				path:     compose.FieldPath{"b"},
				expected: true,
			},
			{
				name:     "array empty",
				schema:   `{"type":"list","schema":{"type":"string"}}`,
				val:      "",
				path:     compose.FieldPath{"a0"},
				expected: nil,
			},
			{
				name:     "array value",
				schema:   `{"type":"list","schema":{"type":"string"}}`,
				val:      `["x","y"]`,
				path:     compose.FieldPath{"a"},
				expected: []any{"x", "y"},
			},
			{
				name:     "object full",
				schema:   `{"type":"object","schema":[]}`,
				val:      `{"nested":{"k":"v"}}`,
				path:     compose.FieldPath{"o"},
				expected: map[string]any{"nested": map[string]any{"k": "v"}},
			},
			{
				name:     "object nested path",
				schema:   `{"type":"object","schema":[]}`,
				val:      `{"nested":{"k":"v"}}`,
				path:     compose.FieldPath{"o", "nested", "k"},
				expected: "v",
			},
			{
				name:     "object nested path missing",
				schema:   `{"type":"object","schema":[]}`,
				val:      `{"nested":{}}`,
				path:     compose.FieldPath{"o", "nested", "missing"},
				expected: nil,
			},
			{
				name:    "invalid bool",
				schema:  `{"type":"boolean"}`,
				val:     "notbool",
				path:    compose.FieldPath{"bad"},
				wantErr: true,
			},
		}

		var curSVC *fakeVariablesSVC
		mockey.Mock(crossvariables.DefaultSVC).To(func() crossvariables.Variables {
			return curSVC
		}).Build()

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				curSVC = &fakeVariablesSVC{
					getChannelFn: func(_ context.Context, _ *variablesModel.UserVariableMeta, _ []string, _ *project_memory.VariableChannel) ([]*kvmemory.KVItem, error) {
						return []*kvmemory.KVItem{{Value: tc.val, Schema: tc.schema}}, nil
					},
				}
				got, err := h.AppVarStore.Get(ctx, tc.path, WithStoreInfo(StoreInfo{AppID: ptr.Of(int64(10))}))
				if tc.wantErr {
					assert.Error(t, err)
					return
				}
				require.NoError(t, err)
				assert.Equal(t, tc.expected, got)
			})
		}

		// not exists & error
		curSVC = &fakeVariablesSVC{
			getChannelFn: func(_ context.Context, meta *variablesModel.UserVariableMeta, _ []string, _ *project_memory.VariableChannel) ([]*kvmemory.KVItem, error) {
				assert.Equal(t, project_memory.VariableConnector_Bot, meta.BizType)
				return nil, nil
			},
		}
		_, err := h.UserVarStore.Get(ctx, compose.FieldPath{"missing"}, WithStoreInfo(StoreInfo{AgentID: ptr.Of(int64(20))}))
		assert.ErrorContains(t, err, "not exists")

		curSVC = &fakeVariablesSVC{
			getChannelFn: func(_ context.Context, _ *variablesModel.UserVariableMeta, _ []string, _ *project_memory.VariableChannel) ([]*kvmemory.KVItem, error) {
				return nil, errors.New("rpc fail")
			},
		}
		_, err = h.UserVarStore.Get(ctx, compose.FieldPath{"k"}, WithStoreInfo(StoreInfo{AgentID: ptr.Of(int64(20))}))
		assert.ErrorContains(t, err, "rpc fail")
	})
}

func TestVarStore_Set(t *testing.T) {
	ctx := context.Background()
	h := NewVariableHandler()

	mockey.PatchConvey("Set handles string, json marshal, system flag, and errors", t, func() {
		err := h.UserVarStore.Set(ctx, compose.FieldPath{"k"}, "v")
		assert.ErrorContains(t, err, "App ID or Agent ID")

		err = h.UserVarStore.Set(ctx, compose.FieldPath{}, "v", WithStoreInfo(StoreInfo{AppID: ptr.Of(int64(1))}))
		assert.ErrorContains(t, err, "field path is required")

		var gotItems []*kvmemory.KVItem
		svc := &fakeVariablesSVC{
			setFn: func(_ context.Context, _ *variablesModel.UserVariableMeta, items []*kvmemory.KVItem) ([]string, error) {
				gotItems = items
				return []string{"ok"}, nil
			},
		}
		mockey.Mock(crossvariables.DefaultSVC).Return(svc).Build()

		require.NoError(t, h.UserVarStore.Set(ctx, compose.FieldPath{"s"}, "plain", WithStoreInfo(StoreInfo{AppID: ptr.Of(int64(1))})))
		require.Len(t, gotItems, 1)
		assert.Equal(t, "plain", gotItems[0].Value)
		assert.False(t, gotItems[0].IsSystem)

		require.NoError(t, h.SystemVarStore.Set(ctx, compose.FieldPath{"obj"}, map[string]int{"a": 1}, WithStoreInfo(StoreInfo{AgentID: ptr.Of(int64(2))})))
		require.Len(t, gotItems, 1)
		assert.JSONEq(t, `{"a":1}`, gotItems[0].Value)
		assert.True(t, gotItems[0].IsSystem)
	})
}

func TestVariablesMetaGetter(t *testing.T) {
	ctx := context.Background()
	getter := NewVariablesMetaGetter()

	mockey.PatchConvey("GetAppVariablesMeta and GetAgentVariablesMeta", t, func() {
		meta := &entity.VariablesMeta{
			Variables: []*entity.VariableMeta{
				{Keyword: "b", Schema: `{"type":"boolean"}`},
				{Keyword: "s", Schema: `{"type":"string"}`},
				{Keyword: "n", Schema: `{"type":"float"}`},
				{Keyword: "i", Schema: `{"type":"integer"}`},
				{Keyword: "arr", Schema: `{"type":"list","schema":{"type":"string"}}`},
				{Keyword: "obj", Schema: `{"type":"object","schema":[{"name":"k","type":"integer"}]}`},
			},
		}
		svc := &fakeVariablesSVC{
			getProjFn: func(_ context.Context, id, version string) (*entity.VariablesMeta, error) {
				assert.Equal(t, "10", id)
				assert.Equal(t, "v1", version)
				return meta, nil
			},
			getAgentFn: func(_ context.Context, id int64, version string) (*entity.VariablesMeta, error) {
				assert.Equal(t, int64(20), id)
				return &entity.VariablesMeta{
					Variables: []*entity.VariableMeta{
						{Keyword: "badArr", Schema: `{"type":"list"}`},
					},
				}, nil
			},
		}
		mockey.Mock(crossvariables.DefaultSVC).Return(svc).Build()

		got, err := getter.GetAppVariablesMeta(ctx, "10", "v1")
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeBoolean, got["b"].Type)
		assert.Equal(t, vo.DataTypeString, got["s"].Type)
		assert.Equal(t, vo.DataTypeNumber, got["n"].Type)
		assert.Equal(t, vo.DataTypeInteger, got["i"].Type)
		assert.Equal(t, vo.DataTypeArray, got["arr"].Type)
		assert.Equal(t, vo.DataTypeString, got["arr"].ElemTypeInfo.Type)
		assert.Equal(t, vo.DataTypeObject, got["obj"].Type)
		assert.Equal(t, vo.DataTypeInteger, got["obj"].Properties["k"].Type)

		_, err = getter.GetAgentVariablesMeta(ctx, 20, "")
		assert.Error(t, err)

		// verify varMeta2TypeInfo rejects unknown type
		_, err = varMeta2TypeInfo(&entity.VariableMetaSchema{Type: "weird", Schema: json.RawMessage(`{}`)})
		assert.Error(t, err)
	})
}
