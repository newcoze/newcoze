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

package loop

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
	_break "github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes/loop/break"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
)

type stubLoopState struct {
	states map[vo.NodeKey]*nodes.NestedWorkflowState
}

func (s *stubLoopState) SaveNestedWorkflowState(key vo.NodeKey, st *nodes.NestedWorkflowState) error {
	if s.states == nil {
		s.states = map[vo.NodeKey]*nodes.NestedWorkflowState{}
	}
	s.states[key] = st
	return nil
}

func (s *stubLoopState) GetNestedWorkflowState(key vo.NodeKey) (*nodes.NestedWorkflowState, bool, error) {
	if s.states == nil {
		return nil, false, nil
	}
	st, ok := s.states[key]
	return st, ok, nil
}

func makeInner(t *testing.T, fn func(context.Context, map[string]any) (map[string]any, error)) compose.Runnable[map[string]any, map[string]any] {
	t.Helper()
	g := compose.NewGraph[map[string]any, map[string]any]()
	require.NoError(t, g.AddLambdaNode("inner", compose.InvokableLambda(fn)))
	require.NoError(t, g.AddEdge(compose.START, "inner"))
	require.NoError(t, g.AddEdge("inner", compose.END))
	r, err := g.Compile(context.Background())
	require.NoError(t, err)
	return r
}

func TestLoop_AdaptAndBuild(t *testing.T) {
	ctx := context.Background()

	t.Run("rejects parent and unsupported loop type", func(t *testing.T) {
		n := &vo.Node{ID: "l1"}
		n.SetParent(&vo.Node{ID: "p"})
		_, err := (&Config{}).Adapt(ctx, n)
		assert.ErrorContains(t, err, "cannot have parent")

		_, err = toLoopType("bad")
		assert.Error(t, err)
	})

	t.Run("adapts and builds loop by count with intermediate variable", func(t *testing.T) {
		n := &vo.Node{
			ID: "l1",
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "Loop"},
				Inputs: &vo.Inputs{
					Loop: &vo.Loop{
						LoopType:  vo.LoopTypeCount,
						LoopCount: &vo.BlockInput{Type: vo.VariableTypeInteger, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: int64(3)}},
						VariableParameters: []*vo.Param{
							{Name: "acc", Input: &vo.BlockInput{Type: vo.VariableTypeInteger, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: int64(0)}}},
						},
					},
				},
				Outputs: []any{
					&vo.Param{
						Name: "total",
						Input: &vo.BlockInput{
							Type: vo.VariableTypeInteger,
							Value: &vo.BlockInputValue{
								Type:    vo.BlockInputValueTypeRef,
								Content: map[string]any{"source": string(vo.RefSourceTypeBlockOutput), "blockID": "l1", "name": "acc"},
							},
						},
					},
				},
			},
		}
		cfg := &Config{}
		ns, err := cfg.Adapt(ctx, n)
		require.NoError(t, err)
		assert.Equal(t, entity.NodeTypeLoop, ns.Type)
		assert.Equal(t, ByIteration, cfg.LoopType)

		// Build validations
		_, err = (&Config{LoopType: ByArray}).Build(ctx, ns)
		assert.ErrorContains(t, err, "input arrays is empty")

		_, err = cfg.Build(ctx, ns)
		assert.ErrorContains(t, err, "inner workflow is required")

		inner := makeInner(t, func(ctx context.Context, _ map[string]any) (map[string]any, error) {
			return map[string]any{}, nil
		})
		built, err := cfg.Build(ctx, ns, schema.WithInnerWorkflow(inner))
		require.NoError(t, err)
		assert.Equal(t, "acc", built.(*Loop).outputVars["total"])
	})
}

func TestLoop_InvokeModes(t *testing.T) {
	ctx := context.Background()
	store := &nodes.ParentIntermediateStore{}

	run := func(l *Loop, in map[string]any) (map[string]any, error) {
		st := &stubLoopState{}
		g := compose.NewGraph[map[string]any, map[string]any](
			compose.WithGenLocalState(func(context.Context) *stubLoopState { return st }),
		)
		require.NoError(t, g.AddLambdaNode("l1", compose.InvokableLambdaWithOption(l.Invoke)))
		require.NoError(t, g.AddEdge(compose.START, "l1"))
		require.NoError(t, g.AddEdge("l1", compose.END))
		r, err := g.Compile(ctx)
		require.NoError(t, err)
		return r.Invoke(ctx, in)
	}

	t.Run("ByIteration updates intermediate var and breaks", func(t *testing.T) {
		l := &Loop{
			nodeKey:          "l1",
			loopType:         ByIteration,
			intermediateVars: map[string]*vo.TypeInfo{"acc": {Type: vo.DataTypeInteger}},
			outputVars:       map[string]string{"total": "acc"},
			outputs:          map[string]*vo.FieldSource{},
			inner: makeInner(t, func(ctx context.Context, in map[string]any) (map[string]any, error) {
				cur, err := store.Get(ctx, compose.FieldPath{"acc"})
				if err != nil {
					return nil, err
				}
				next := cur.(int64) + in["l1#index"].(int64) + 1
				if err := store.Set(ctx, compose.FieldPath{"acc"}, next); err != nil {
					return nil, err
				}
				if in["l1#index"].(int64) == 1 {
					_ = store.Set(ctx, compose.FieldPath{_break.BreakKey}, true)
				}
				return map[string]any{}, nil
			}),
		}
		out, err := run(l, map[string]any{Count: int64(5), "acc": int64(0)})
		require.NoError(t, err)
		assert.Equal(t, int64(3), out["total"])
	})

	t.Run("ByArray collects element outputs", func(t *testing.T) {
		l := &Loop{
			nodeKey:          "l1",
			loopType:         ByArray,
			inputArrays:      []string{"arr"},
			intermediateVars: map[string]*vo.TypeInfo{},
			outputVars:       map[string]string{},
			outputs: map[string]*vo.FieldSource{
				"res": {Ref: &vo.Reference{FromNodeKey: "c", FromPath: compose.FieldPath{"v"}}},
			},
			inner: makeInner(t, func(_ context.Context, in map[string]any) (map[string]any, error) {
				return map[string]any{"c": map[string]any{"v": in["l1#arr"].(string) + "!"}}, nil
			}),
		}
		out, err := run(l, map[string]any{"arr": []any{"x", "y"}})
		require.NoError(t, err)
		assert.Equal(t, []any{"x!", "y!"}, out["res"])

		cb, err := l.ToCallbackInput(ctx, map[string]any{"arr": []any{"x"}, "other": 1})
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"arr": []any{"x"}}, cb.Input)
	})

	t.Run("error cases", func(t *testing.T) {
		l := &Loop{
			nodeKey:  "l1",
			loopType: ByIteration,
			inner:    makeInner(t, func(context.Context, map[string]any) (map[string]any, error) { return nil, errors.New("fail") }),
		}
		_, err := run(l, map[string]any{})
		assert.ErrorContains(t, err, "LoopCount")

		_, err = run(l, map[string]any{Count: int64(1)})
		assert.ErrorContains(t, err, "fail")

		lBad := &Loop{loopType: "unknown"}
		_, err = lBad.getMaxIter(map[string]any{})
		assert.Error(t, err)
	})
}
