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

package batch

import (
	"context"
	"errors"
	"testing"

	"github.com/cloudwego/eino/compose"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
)

type stubNestedState struct {
	states map[vo.NodeKey]*nodes.NestedWorkflowState
}

func (s *stubNestedState) SaveNestedWorkflowState(key vo.NodeKey, st *nodes.NestedWorkflowState) error {
	if s.states == nil {
		s.states = map[vo.NodeKey]*nodes.NestedWorkflowState{}
	}
	s.states[key] = st
	return nil
}

func (s *stubNestedState) GetNestedWorkflowState(key vo.NodeKey) (*nodes.NestedWorkflowState, bool, error) {
	if s.states == nil {
		return nil, false, nil
	}
	st, ok := s.states[key]
	return st, ok, nil
}

func makeInnerRunnable(t *testing.T, fn func(context.Context, map[string]any) (map[string]any, error)) compose.Runnable[map[string]any, map[string]any] {
	t.Helper()
	g := compose.NewGraph[map[string]any, map[string]any]()
	require.NoError(t, g.AddLambdaNode("inner", compose.InvokableLambda(fn)))
	require.NoError(t, g.AddEdge(compose.START, "inner"))
	require.NoError(t, g.AddEdge("inner", compose.END))
	r, err := g.Compile(context.Background())
	require.NoError(t, err)
	return r
}

func TestBatch_AdaptAndBuild(t *testing.T) {
	ctx := context.Background()

	t.Run("rejects parent node", func(t *testing.T) {
		n := &vo.Node{ID: "b1"}
		n.SetParent(&vo.Node{ID: "p"})
		_, err := (&Config{}).Adapt(ctx, n)
		assert.ErrorContains(t, err, "cannot have parent")
	})

	t.Run("adapts valid batch node", func(t *testing.T) {
		n := &vo.Node{
			ID: "b1",
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "Batch"},
				Inputs: &vo.Inputs{
					Batch: &vo.Batch{
						BatchSize:      &vo.BlockInput{Type: vo.VariableTypeInteger, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: int64(5)}},
						ConcurrentSize: &vo.BlockInput{Type: vo.VariableTypeInteger, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: int64(2)}},
					},
					InputParameters: []*vo.Param{
						{
							Name: "items",
							Input: &vo.BlockInput{
								Type:   vo.VariableTypeList,
								Schema: map[string]any{"type": "string"},
								Value:  &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: `["a","b"]`},
							},
						},
					},
				},
				Outputs: []any{
					&vo.Param{
						Name: "res",
						Input: &vo.BlockInput{
							Type:   vo.VariableTypeList,
							Schema: map[string]any{"type": "string"},
							Value: &vo.BlockInputValue{
								Type: vo.BlockInputValueTypeRef,
								Content: map[string]any{
									"source":  string(vo.RefSourceTypeBlockOutput),
									"blockID": "child",
									"name":    "out",
								},
							},
						},
					},
				},
			},
		}
		ns, err := (&Config{}).Adapt(ctx, n)
		require.NoError(t, err)
		assert.Equal(t, entity.NodeTypeBatch, ns.Type)

		// Build error cases
		_, err = (&Config{}).Build(ctx, &schema.NodeSchema{Key: "b1"})
		assert.ErrorContains(t, err, "incoming array")

		_, err = (&Config{}).Build(ctx, &schema.NodeSchema{
			Key:        "b1",
			InputTypes: map[string]*vo.TypeInfo{"items": {Type: vo.DataTypeArray}},
		})
		assert.ErrorContains(t, err, "output variable")

		_, err = (&Config{}).Build(ctx, ns)
		assert.ErrorContains(t, err, "inner workflow")

		inner := makeInnerRunnable(t, func(_ context.Context, in map[string]any) (map[string]any, error) {
			return map[string]any{"child": map[string]any{"out": in["b1#items"]}}, nil
		})
		built, err := (&Config{}).Build(ctx, ns, schema.WithInnerWorkflow(inner))
		require.NoError(t, err)
		assert.NotNil(t, built.(*Batch))
	})
}

func TestBatch_InvokeAndCallbackInput(t *testing.T) {
	ctx := context.Background()

	runInGraph := func(b *Batch, in map[string]any) (map[string]any, error) {
		st := &stubNestedState{}
		g := compose.NewGraph[map[string]any, map[string]any](
			compose.WithGenLocalState(func(context.Context) *stubNestedState { return st }),
		)
		require.NoError(t, g.AddLambdaNode("b1", compose.InvokableLambdaWithOption(b.Invoke)))
		require.NoError(t, g.AddEdge(compose.START, "b1"))
		require.NoError(t, g.AddEdge("b1", compose.END))
		r, err := g.Compile(ctx)
		require.NoError(t, err)
		return r.Invoke(ctx, in)
	}

	inner := makeInnerRunnable(t, func(_ context.Context, in map[string]any) (map[string]any, error) {
		item := in["b1#items"].(map[string]any)
		return map[string]any{
			"child": map[string]any{
				"out": in["b1#items#name"].(string) + ":" + item["name"].(string),
			},
		}, nil
	})

	b := &Batch{
		key:           "b1",
		inputArrays:   []string{"items"},
		innerWorkflow: inner,
		outputs: map[string]*vo.FieldSource{
			"res": {Ref: &vo.Reference{FromNodeKey: "child", FromPath: compose.FieldPath{"out"}}},
		},
	}

	t.Run("runs items with max batch size limit and default concurrency", func(t *testing.T) {
		out, err := runInGraph(b, map[string]any{
			MaxBatchSizeKey:   int64(2),
			ConcurrentSizeKey: int64(0),
			"items": []any{
				map[string]any{"name": "a"},
				map[string]any{"name": "b"},
				map[string]any{"name": "c"},
			},
		})
		require.NoError(t, err)
		assert.Equal(t, []any{"a:a", "b:b"}, out["res"])
	})

	t.Run("empty array returns empty output", func(t *testing.T) {
		out, err := runInGraph(b, map[string]any{
			MaxBatchSizeKey:   int64(0),
			ConcurrentSizeKey: int64(2),
			"items":           []any{},
		})
		require.NoError(t, err)
		assert.Equal(t, []any{}, out["res"])
	})

	t.Run("validation and inner error", func(t *testing.T) {
		_, err := runInGraph(b, map[string]any{MaxBatchSizeKey: int64(1), ConcurrentSizeKey: int64(1)})
		assert.ErrorContains(t, err, "incoming array not present")

		_, err = runInGraph(b, map[string]any{MaxBatchSizeKey: int64(1), ConcurrentSizeKey: int64(1), "items": "bad"})
		assert.ErrorContains(t, err, "not a slice")

		errBatch := &Batch{
			key:           "b1",
			inputArrays:   []string{"items"},
			innerWorkflow: makeInnerRunnable(t, func(context.Context, map[string]any) (map[string]any, error) { return nil, errors.New("boom") }),
			outputs:       b.outputs,
		}
		_, err = runInGraph(errBatch, map[string]any{MaxBatchSizeKey: int64(1), ConcurrentSizeKey: int64(1), "items": []any{map[string]any{"name": "a"}}})
		assert.ErrorContains(t, err, "boom")
	})

	t.Run("ToCallbackInput trims non-array inputs", func(t *testing.T) {
		cb, err := b.ToCallbackInput(ctx, map[string]any{"items": []any{1}, MaxBatchSizeKey: int64(10)})
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"items": []any{1}}, cb.Input)
	})
}
