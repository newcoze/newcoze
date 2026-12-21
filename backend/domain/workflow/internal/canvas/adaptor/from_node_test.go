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

package adaptor

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
)

func TestWorkflowSchemaFromNode(t *testing.T) {
	ctx := context.Background()

	canvas := &vo.Canvas{
		Nodes: []*vo.Node{
			{
				ID:   "tp1",
				Type: entity.NodeTypeTextProcessor.IDStr(),
				Data: &vo.Data{
					Meta: &vo.NodeMetaFE{Title: "Concat"},
					Inputs: &vo.Inputs{
						TextProcessor: &vo.TextProcessor{
							Method:       vo.Concat,
							ConcatParams: []*vo.Param{{Name: "arrayItemConcatChar", Input: &vo.BlockInput{Type: vo.VariableTypeString, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: ","}}}},
						},
						InputParameters: []*vo.Param{
							{
								Name: "a",
								Input: &vo.BlockInput{
									Type: vo.VariableTypeString,
									Value: &vo.BlockInputValue{
										Type: vo.BlockInputValueTypeRef,
										Content: &vo.BlockInputReference{
											Source:  vo.RefSourceTypeBlockOutput,
											BlockID: "100001",
											Name:    "x",
										},
									},
								},
							},
						},
					},
					Outputs: []any{&vo.Variable{Name: "output", Type: vo.VariableTypeString}},
				},
			},
		},
	}

	_, err := WorkflowSchemaFromNode(ctx, canvas, "missing")
	assert.ErrorContains(t, err, "not found")

	sc, err := WorkflowSchemaFromNode(ctx, canvas, "tp1")
	require.NoError(t, err)
	require.NotNil(t, sc)
	assert.NotNil(t, sc.GetNode("tp1"))
	filler := sc.GetNode("input_filler")
	require.NotNil(t, filler)
	assert.Equal(t, entity.NodeTypeLambda, filler.Type)

	// Input ref should be rewritten to come from input_filler
	tpNS := sc.GetNode("tp1")
	require.Len(t, tpNS.InputSources, 1)
	assert.Equal(t, vo.NodeKey("input_filler"), tpNS.InputSources[0].Source.Ref.FromNodeKey)
}
