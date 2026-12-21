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

package selector

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
)

func TestSelector_AdaptBuildBranchPortsInvokeAndCallback(t *testing.T) {
	ctx := context.Background()

	n := &vo.Node{
		ID: "sel1",
		Data: &vo.Data{
			Meta: &vo.NodeMetaFE{Title: "Selector"},
			Inputs: &vo.Inputs{
				Selector: func() *vo.Selector {
					s := &vo.Selector{
						Branches: make([]*struct {
							Condition struct {
								Logic      vo.LogicType    `json:"logic"`
								Conditions []*vo.Condition `json:"conditions"`
							} `json:"condition"`
						}, 2),
					}
					s.Branches[0] = &struct {
						Condition struct {
							Logic      vo.LogicType    `json:"logic"`
							Conditions []*vo.Condition `json:"conditions"`
						} `json:"condition"`
					}{}
					s.Branches[0].Condition.Logic = vo.AND
					s.Branches[0].Condition.Conditions = []*vo.Condition{
						{
							Operator: vo.Equal,
							Left:     &vo.Param{Input: &vo.BlockInput{Type: vo.VariableTypeInteger, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: int64(1)}}},
							Right:    &vo.Param{Input: &vo.BlockInput{Type: vo.VariableTypeInteger, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: int64(1)}}},
						},
					}
					s.Branches[1] = &struct {
						Condition struct {
							Logic      vo.LogicType    `json:"logic"`
							Conditions []*vo.Condition `json:"conditions"`
						} `json:"condition"`
					}{}
					s.Branches[1].Condition.Logic = vo.OR
					s.Branches[1].Condition.Conditions = []*vo.Condition{
						{
							Operator: vo.Equal,
							Left:     &vo.Param{Input: &vo.BlockInput{Type: vo.VariableTypeString, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: "a"}}},
							Right:    &vo.Param{Input: &vo.BlockInput{Type: vo.VariableTypeString, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: "b"}}},
						},
						{
							Operator: vo.True,
							Left:     &vo.Param{Input: &vo.BlockInput{Type: vo.VariableTypeBoolean, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: true}}},
						},
					}
					return s
				}(),
			},
		},
	}

	cfg := &Config{}
	ns, err := cfg.Adapt(ctx, n)
	require.NoError(t, err)
	assert.Equal(t, entity.NodeTypeSelector, ns.Type)
	assert.Len(t, cfg.Clauses, 2)
	assert.Equal(t, []string{"false", "true", "true_1"}, cfg.ExpectPorts(ctx, n))
	assert.Equal(t, vo.AND, ClauseRelationAND.ToVOLogicType())
	assert.Equal(t, vo.OR, ClauseRelationOR.ToVOLogicType())

	// Build validations
	_, err = cfg.Build(ctx, ns)
	assert.ErrorContains(t, err, "workflow schema is required")
	_, err = (&Config{}).Build(ctx, ns, schema.WithWorkflowSchema(&schema.WorkflowSchema{}))
	assert.ErrorContains(t, err, "empty")
	_, err = (&Config{Clauses: []*OneClauseSchema{{}}}).Build(ctx, ns, schema.WithWorkflowSchema(&schema.WorkflowSchema{}))
	assert.Error(t, err)

	built, err := cfg.Build(ctx, ns, schema.WithWorkflowSchema(&schema.WorkflowSchema{}))
	require.NoError(t, err)
	s := built.(*Selector)

	// Match branch 0
	out, err := s.Invoke(ctx, map[string]any{
		"0": map[string]any{"left": int64(1), "right": int64(1)},
		"1": map[string]any{"0": map[string]any{"left": "a", "right": "b"}, "1": map[string]any{"left": false}},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(0), out[SelectKey])

	// Match branch 1 (OR)
	out, err = s.Invoke(ctx, map[string]any{
		"0": map[string]any{"left": int64(1), "right": int64(2)},
		"1": map[string]any{"0": map[string]any{"left": "a", "right": "b"}, "1": map[string]any{"left": true}},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), out[SelectKey])

	// Else branch
	out, err = s.Invoke(ctx, map[string]any{
		"0": map[string]any{"left": int64(1), "right": int64(2)},
		"1": map[string]any{"0": map[string]any{"left": "a", "right": "b"}, "1": map[string]any{"left": false}},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(2), out[SelectKey])

	// BuildBranch
	bf, has := cfg.BuildBranch(ctx)
	assert.True(t, has)
	idx, isDef, err := bf(ctx, map[string]any{SelectKey: int64(2)})
	require.NoError(t, err)
	assert.Equal(t, int64(-1), idx)
	assert.True(t, isDef)

	idx, isDef, err = bf(ctx, map[string]any{SelectKey: int64(1)})
	require.NoError(t, err)
	assert.Equal(t, int64(1), idx)
	assert.False(t, isDef)

	_, _, err = bf(ctx, map[string]any{SelectKey: int64(99)})
	assert.Error(t, err)

	// ToCallbackOutput
	cb, err := s.ToCallbackOutput(ctx, map[string]any{SelectKey: int64(0)})
	require.NoError(t, err)
	assert.Equal(t, "pass to condition 1 branch", cb.Output["result"])

	cb, err = s.ToCallbackOutput(ctx, map[string]any{SelectKey: int64(2)})
	require.NoError(t, err)
	assert.Equal(t, "pass to else branch", cb.Output["result"])

	_, err = s.ToCallbackOutput(ctx, map[string]any{SelectKey: int64(99)})
	assert.Error(t, err)
}
