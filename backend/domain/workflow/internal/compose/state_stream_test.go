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

package compose

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/compose"
	einoSchema "github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes/entry"
	schema2 "github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
)

func TestStateMethods(t *testing.T) {
	s := &State{
		NodeExeContexts:      map[vo.NodeKey]*execute.Context{},
		ExecutedNodes:        map[vo.NodeKey]bool{"n1": true},
		SourceInfos:          map[vo.NodeKey]map[string]*schema2.SourceInfo{},
		NestedWorkflowStates: map[vo.NodeKey]*nodes.NestedWorkflowState{},
		ResumeData:           map[vo.NodeKey]string{"qa1": "hello"},
		IntermediateResult:   map[vo.NodeKey]map[string]any{},
	}

	// NodeCtx
	_, ok, err := s.GetNodeCtx("n1")
	require.NoError(t, err)
	assert.False(t, ok)
	ec := &execute.Context{NodeCtx: &execute.NodeCtx{NodeKey: "n1"}}
	require.NoError(t, s.SetNodeCtx("n1", ec))
	gotEC, ok, err := s.GetNodeCtx("n1")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, ec, gotEC)

	// WorkflowCtx
	_, ok, err = s.GetWorkflowCtx()
	require.NoError(t, err)
	assert.False(t, ok)
	require.NoError(t, s.SetWorkflowCtx(ec))
	gotWC, ok, err := s.GetWorkflowCtx()
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, ec, gotWC)

	// NestedWorkflowState
	_, ok, err = s.GetNestedWorkflowState("loop1")
	require.NoError(t, err)
	assert.False(t, ok)
	nws := &nodes.NestedWorkflowState{}
	require.NoError(t, s.SaveNestedWorkflowState("loop1", nws))
	gotNWS, ok, err := s.GetNestedWorkflowState("loop1")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, nws, gotNWS)

	// NodeExecuted & ResumeData
	assert.True(t, s.NodeExecuted(compose.START))
	assert.True(t, s.NodeExecuted("n1"))
	assert.False(t, s.NodeExecuted("missing"))
	rd, ok := s.GetAndClearResumeData("qa1")
	assert.True(t, ok)
	assert.Equal(t, "hello", rd)
	_, ok = s.GetAndClearResumeData("qa1")
	assert.False(t, ok)

	// Source infos when empty
	assert.Nil(t, s.GetSourceForPath("n1", compose.FieldPath{"a"}))
	assert.Nil(t, s.GetFullSources("n1"))

	s.SourceInfos["va1"] = map[string]*schema2.SourceInfo{
		"g1": {
			FieldType: schema2.FieldMaybeStream,
			SubSources: map[string]*schema2.SourceInfo{
				"0": {FieldType: schema2.FieldIsStream},
				"1": {FieldType: schema2.FieldMaybeStream, FromNodeKey: "va0", FromPath: compose.FieldPath{"g0"}},
			},
		},
		"g2": {FieldType: schema2.FieldNotStream},
	}
	s.SourceInfos["va0"] = map[string]*schema2.SourceInfo{
		"g0": {
			FieldType: schema2.FieldMaybeStream,
			SubSources: map[string]*schema2.SourceInfo{
				"0": {FieldType: schema2.FieldNotStream},
			},
		},
	}
	assert.Nil(t, s.GetSourceForPath("missing", compose.FieldPath{"g1"}))
	assert.Nil(t, s.GetSourceForPath("va1", compose.FieldPath{"missing"}))
	assert.NotNil(t, s.GetSourceForPath("va1", compose.FieldPath{"g1"}))
	assert.Len(t, s.GetFullSources("va1"), 2)

	// Intermediate result + Dynamic stream types
	_, err = s.GetDynamicStreamType("va1", "g1")
	assert.Error(t, err)
	allEmpty, err := s.GetAllDynamicStreamTypes("va1")
	require.NoError(t, err)
	assert.Empty(t, allEmpty)

	s.SetIntermediateResult("va0", map[string]any{"g0": int64(0)})
	s.SetIntermediateResult("va1", map[string]any{"g1": int64(0), "gNone": int64(-1)})
	assert.Equal(t, int64(0), s.GetIntermediateResult("va1")["g1"])

	st, err := s.GetDynamicStreamType("va1", "g1")
	require.NoError(t, err)
	assert.Equal(t, schema2.FieldIsStream, st)

	st, err = s.GetDynamicStreamType("va1", "gNone")
	require.NoError(t, err)
	assert.Equal(t, schema2.FieldNotStream, st)

	// Recursive maybe stream
	s.SetIntermediateResult("va1", map[string]any{"g1": int64(1)})
	st, err = s.GetDynamicStreamType("va1", "g1")
	require.NoError(t, err)
	assert.Equal(t, schema2.FieldNotStream, st)

	// Missing group / missing subsource / missing SubSources
	_, err = s.GetDynamicStreamType("va1", "absent")
	assert.Error(t, err)
	s.SetIntermediateResult("va1", map[string]any{"g2": int64(0)})
	_, err = s.GetDynamicStreamType("va1", "g2")
	assert.Error(t, err)
	s.SetIntermediateResult("va1", map[string]any{"g1": int64(9)})
	_, err = s.GetDynamicStreamType("va1", "g1")
	assert.Error(t, err)
	_, err = s.GetAllDynamicStreamTypes("va1")
	assert.Error(t, err)

	s.SetIntermediateResult("va1", map[string]any{"g1": int64(0)})
	all, err := s.GetAllDynamicStreamTypes("va1")
	require.NoError(t, err)
	assert.Equal(t, map[string]schema2.FieldStreamType{"g1": schema2.FieldIsStream}, all)
}

func TestGetFullSourcesAndDependencyMerge(t *testing.T) {
	startNS := &schema2.NodeSchema{
		Key:     entity.EntryNodeKey,
		Type:    entity.NodeTypeEntry,
		Configs: &entry.Config{},
		OutputTypes: map[string]*vo.TypeInfo{
			"in": {Type: vo.DataTypeString},
		},
	}
	targetNS := &schema2.NodeSchema{
		Key:  "t1",
		Type: entity.NodeTypeLambda,
		InputTypes: map[string]*vo.TypeInfo{
			"static": {Type: vo.DataTypeString},
			"var":    {Type: vo.DataTypeString},
			"nested": {
				Type:       vo.DataTypeObject,
				Properties: map[string]*vo.TypeInfo{"a": {Type: vo.DataTypeString}},
			},
			"nd": {Type: vo.DataTypeString},
		},
	}
	sc := &schema2.WorkflowSchema{Nodes: []*schema2.NodeSchema{startNS, targetNS}}
	sc.Init()

	dep := &dependencyInfo{
		inputs: map[vo.NodeKey][]*compose.FieldMapping{
			compose.START: {compose.MapFieldPaths(compose.FieldPath{"in"}, compose.FieldPath{"nested", "a"})},
		},
		inputsNoDirectDependency: map[vo.NodeKey][]*compose.FieldMapping{
			entity.EntryNodeKey: {compose.MapFieldPaths(compose.FieldPath{"in"}, compose.FieldPath{"nd"})},
		},
		staticValues: []*staticValue{
			{path: compose.FieldPath{"static"}, val: "hi"},
		},
		variableInfos: []*variableInfo{
			{toPath: compose.FieldPath{"var"}, varType: vo.GlobalUser, fromPath: compose.FieldPath{"root", "k"}},
		},
	}

	full, err := GetFullSources(targetNS, sc, dep)
	require.NoError(t, err)
	assert.Equal(t, schema2.FieldNotStream, full["static"].FieldType)
	assert.Equal(t, schema2.FieldNotStream, full["var"].FieldType)
	assert.True(t, full["nested"].IsIntermediate)
	assert.Equal(t, vo.NodeKey(compose.START), full["nested"].SubSources["a"].FromNodeKey)
	assert.Equal(t, vo.NodeKey(entity.EntryNodeKey), full["nd"].FromNodeKey)

	// Missing source node error
	badDep := &dependencyInfo{
		inputs: map[vo.NodeKey][]*compose.FieldMapping{
			"missing": {compose.MapFieldPaths(compose.FieldPath{"x"}, compose.FieldPath{"y"})},
		},
	}
	_, err = GetFullSources(targetNS, sc, badDep)
	assert.ErrorContains(t, err, "not found")

	// Conflict between leaf and intermediate path
	conflictDep := &dependencyInfo{
		staticValues: []*staticValue{
			{path: compose.FieldPath{"nested"}, val: "leaf"},
			{path: compose.FieldPath{"nested", "a"}, val: "child"},
		},
	}
	_, err = GetFullSources(targetNS, sc, conflictDep)
	assert.ErrorContains(t, err, "conflict")

	// dependencyInfo.merge
	d := &dependencyInfo{
		inputs:                       map[vo.NodeKey][]*compose.FieldMapping{"a": {compose.MapFieldPaths(compose.FieldPath{"x"}, compose.FieldPath{"y"})}},
		inputsFull:                   map[vo.NodeKey]struct{}{"full": {}},
		inputsNoDirectDependency:     map[vo.NodeKey][]*compose.FieldMapping{"b": {compose.MapFieldPaths(compose.FieldPath{"x"}, compose.FieldPath{"y"})}},
		inputsNoDirectDependencyFull: map[vo.NodeKey]struct{}{"ndfull": {}},
	}
	require.NoError(t, d.merge(map[vo.NodeKey][]*compose.FieldMapping{
		"a": {
			compose.MapFieldPaths(compose.FieldPath{"x"}, compose.FieldPath{"y"}), // duplicate skipped
			compose.MapFieldPaths(compose.FieldPath{"z"}, compose.FieldPath{"w"}),
		},
		"b": {compose.MapFieldPaths(compose.FieldPath{"z"}, compose.FieldPath{"w"})},
		"c": {compose.MapFieldPaths(compose.FieldPath{"m"}, compose.FieldPath{"n"})},
	}))
	assert.Len(t, d.inputs["a"], 2)
	assert.Len(t, d.inputsNoDirectDependency["b"], 2)
	assert.Len(t, d.inputsNoDirectDependency["c"], 1)
	assert.Error(t, d.merge(map[vo.NodeKey][]*compose.FieldMapping{"full": {}}))
	assert.Error(t, d.merge(map[vo.NodeKey][]*compose.FieldMapping{"ndfull": {}}))
}

func TestNodeRunner_CollectAndTransformRetry(t *testing.T) {
	ctx := context.Background()

	t.Run("collect retries maxRetry times without panicking", func(t *testing.T) {
		attempts := 0
		nc := &nodeRunConfig[any]{
			nodeKey:  "c1",
			nodeName: "collector",
			maxRetry: 2,
			c: func(_ context.Context, in *einoSchema.StreamReader[map[string]any], _ ...any) (map[string]any, error) {
				defer in.Close()
				attempts++
				if attempts <= 2 {
					return nil, assert.AnError
				}
				return map[string]any{"ok": true}, nil
			},
		}
		_, r := newNodeRunner(ctx, nc)
		out, err := r.collect(ctx, einoSchema.StreamReaderFromArray([]map[string]any{{"a": 1}}))
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"ok": true}, out)
		assert.Equal(t, 3, attempts)
	})

	t.Run("transform retries maxRetry times without panicking", func(t *testing.T) {
		attempts := 0
		nc := &nodeRunConfig[any]{
			nodeKey:  "t1",
			nodeName: "transformer",
			maxRetry: 2,
			t: func(_ context.Context, in *einoSchema.StreamReader[map[string]any], _ ...any) (*einoSchema.StreamReader[map[string]any], error) {
				defer in.Close()
				attempts++
				if attempts <= 2 {
					return nil, assert.AnError
				}
				return einoSchema.StreamReaderFromArray([]map[string]any{{"ok": true}}), nil
			},
		}
		_, r := newNodeRunner(ctx, nc)
		sr, err := r.transform(ctx, einoSchema.StreamReaderFromArray([]map[string]any{{"a": 1}}))
		require.NoError(t, err)
		defer sr.Close()
		ch, err := sr.Recv()
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"ok": true}, ch)
		assert.Equal(t, 3, attempts)
	})
}
