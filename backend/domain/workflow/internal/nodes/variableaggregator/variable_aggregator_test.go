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

package variableaggregator

import (
	"context"
	"io"
	"testing"

	"github.com/cloudwego/eino/compose"
	einoSchema "github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
)

type stubVAState struct {
	sources map[string]*schema.SourceInfo
	results map[vo.NodeKey]map[string]any
}

func (s *stubVAState) GetDynamicStreamType(vo.NodeKey, string) (schema.FieldStreamType, error) {
	return schema.FieldNotStream, nil
}
func (s *stubVAState) GetAllDynamicStreamTypes(vo.NodeKey) (map[string]schema.FieldStreamType, error) {
	return nil, nil
}
func (s *stubVAState) GetSourceForPath(vo.NodeKey, compose.FieldPath) *schema.SourceInfo { return nil }
func (s *stubVAState) GetFullSources(vo.NodeKey) map[string]*schema.SourceInfo {
	return s.sources
}
func (s *stubVAState) GetIntermediateResult(k vo.NodeKey) map[string]any { return s.results[k] }
func (s *stubVAState) SetIntermediateResult(k vo.NodeKey, r map[string]any) {
	if s.results == nil {
		s.results = map[vo.NodeKey]map[string]any{}
	}
	s.results[k] = r
}

func TestVariableAggregator_AdaptBuildAndStreamType(t *testing.T) {
	ctx := context.Background()
	cfg := &Config{}
	n := &vo.Node{
		ID: "va1",
		Data: &vo.Data{
			Meta: &vo.NodeMetaFE{Title: "VA"},
			Inputs: &vo.Inputs{
				VariableAggregator: &vo.VariableAggregator{
					MergeGroups: []*vo.Param{
						{
							Name: "g1",
							Variables: []*vo.BlockInput{
								{Type: vo.VariableTypeString, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: "a"}},
								{Type: vo.VariableTypeString, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: "b"}},
							},
						},
					},
				},
			},
			Outputs: []any{&vo.Variable{Name: "g1", Type: vo.VariableTypeString}},
		},
	}
	ns, err := cfg.Adapt(ctx, n)
	require.NoError(t, err)
	assert.Equal(t, entity.NodeTypeVariableAggregator, ns.Type)
	assert.Equal(t, map[string]int{"g1": 2}, cfg.GroupLen)
	assert.Equal(t, []string{"g1"}, cfg.GroupOrder)

	built, err := cfg.Build(ctx, ns)
	require.NoError(t, err)
	assert.NotNil(t, built.(*VariableAggregator))

	_, err = (&Config{MergeStrategy: 99}).Build(ctx, ns)
	assert.Error(t, err)

	st, err := cfg.FieldStreamType(compose.FieldPath{"g1"}, ns, &schema.WorkflowSchema{})
	require.NoError(t, err)
	assert.Equal(t, schema.FieldNotStream, st)
}

func TestVariableAggregator_InvokeTransformAndCallbacks(t *testing.T) {
	ctx := context.Background()

	t.Run("Invoke picks first non-nil and records choice", func(t *testing.T) {
		state := &stubVAState{}
		va := &VariableAggregator{
			groupLen:   map[string]int{"g1": 3, "g2": 2},
			groupOrder: []string{"g1", "g2"},
			nodeKey:    "va1",
		}
		g := compose.NewGraph[map[string]any, map[string]any](
			compose.WithGenLocalState(func(context.Context) nodes.IntermediateResultStore { return state }),
		)
		require.NoError(t, g.AddLambdaNode("va1", compose.InvokableLambda(va.Invoke)))
		require.NoError(t, g.AddEdge(compose.START, "va1"))
		require.NoError(t, g.AddEdge("va1", compose.END))
		r, err := g.Compile(ctx)
		require.NoError(t, err)

		c := ctxcache.Init(ctx)
		out, err := r.Invoke(c, map[string]any{
			"g1": map[string]any{"0": nil, "1": "picked", "2": "later"},
			"g2": map[string]any{"0": nil, "1": nil},
		})
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"g1": "picked"}, out)
		assert.Equal(t, 1, state.results["va1"]["g1"])
		assert.Equal(t, int64(-1), state.results["va1"]["g2"])
	})

	t.Run("Transform handles all skipped and stream pick", func(t *testing.T) {
		va := &VariableAggregator{
			groupLen:   map[string]int{"g1": 2},
			groupOrder: []string{"g1"},
			nodeKey:    "va1",
		}
		sources := map[string]*schema.SourceInfo{
			"g1": {
				SubSources: map[string]*schema.SourceInfo{
					"0": {FieldType: schema.FieldSkipped},
					"1": {FieldType: schema.FieldIsStream},
				},
			},
		}
		state := &stubVAState{sources: sources}
		g := compose.NewGraph[map[string]any, map[string]any](
			compose.WithGenLocalState(func(context.Context) *stubVAState { return state }),
		)
		require.NoError(t, g.AddLambdaNode("va1", compose.TransformableLambda(va.Transform)))
		require.NoError(t, g.AddEdge(compose.START, "va1"))
		require.NoError(t, g.AddEdge("va1", compose.END))
		r, err := g.Compile(ctx)
		require.NoError(t, err)

		c := ctxcache.Init(ctx)
		sr, err := r.Transform(c, einoSchema.StreamReaderFromArray([]map[string]any{
			{"g1": map[string]any{"1": "chunk1"}},
			{"g1": map[string]any{"1": "chunk2"}},
		}))
		require.NoError(t, err)
		defer sr.Close()

		var chunks []string
		for {
			ch, err := sr.Recv()
			if err == io.EOF {
				break
			}
			require.NoError(t, err)
			chunks = append(chunks, ch["g1"].(string))
		}
		assert.Equal(t, []string{"chunk1", "chunk2"}, chunks)

		cbOut, err := va.ToCallbackOutput(c, map[string]any{"g1": "chunk1"})
		require.NoError(t, err)
		assert.Equal(t, streamMarker, cbOut.Output["g1"])
		assert.Equal(t, []any{int64(1)}, cbOut.Extra["variable_select"])
	})

	t.Run("concatVACallbackInputs and concatStreamMarkers", func(t *testing.T) {
		m, err := concatStreamMarkers([]streamMarkerType{streamMarker, streamMarker})
		require.NoError(t, err)
		assert.Equal(t, streamMarker, m)

		res, err := concatVACallbackInputs([][]vaCallbackInput{
			{{Name: "g1", Variables: []any{streamMarker, nil}}},
			{{Name: "g1", Variables: []any{streamMarker, "val" + nodes.KeyIsFinished}}, {Name: "g0", Variables: []any{"x"}}},
		})
		require.NoError(t, err)
		require.Len(t, res, 2)
		assert.Equal(t, "g0", res[0].Name)
		assert.Equal(t, "g1", res[1].Name)
		assert.Equal(t, streamMarker, res[1].Variables[0])
	})

	t.Run("inputConverter rejects bad inputs", func(t *testing.T) {
		_, err := inputConverter(map[string]any{"g1": "not-map"})
		assert.Error(t, err)
		_, err = inputConverter(map[string]any{"g1": map[string]any{"bad": 1}})
		assert.Error(t, err)
	})
}
