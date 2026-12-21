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

package validate

import (
	"context"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	mockvar "github.com/newcoze/newcoze/backend/domain/workflow/variable/varmock"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
)

func makeEntryNode(id string) *vo.Node {
	return &vo.Node{
		ID:   id,
		Type: entity.NodeTypeEntry.IDStr(),
		Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "Start"}},
	}
}

func makeExitNode(id string, plan vo.TerminatePlan) *vo.Node {
	return &vo.Node{
		ID:   id,
		Type: entity.NodeTypeExit.IDStr(),
		Data: &vo.Data{
			Meta: &vo.NodeMetaFE{Title: "End"},
			Inputs: &vo.Inputs{
				Exit: &vo.Exit{
					TerminatePlan: ptr.Of(plan),
				},
			},
		},
	}
}

func simpleCanvas() *vo.Canvas {
	return &vo.Canvas{
		Nodes: []*vo.Node{
			makeEntryNode("100001"),
			makeExitNode("900001", vo.ReturnVariables),
		},
		Edges: []*vo.Edge{
			{SourceNodeID: "100001", TargetNodeID: "900001"},
		},
	}
}

func TestNewCanvasValidator(t *testing.T) {
	ctx := context.Background()

	_, err := NewCanvasValidator(ctx, nil)
	assert.ErrorContains(t, err, "config is required")

	_, err = NewCanvasValidator(ctx, &Config{})
	assert.ErrorContains(t, err, "canvas is required")

	_, err = NewCanvasValidator(ctx, &Config{
		Canvas: &vo.Canvas{Nodes: []*vo.Node{makeExitNode("900001", vo.ReturnVariables)}},
	})
	assert.ErrorContains(t, err, "start node not found")

	_, err = NewCanvasValidator(ctx, &Config{
		Canvas: &vo.Canvas{Nodes: []*vo.Node{makeEntryNode("100001")}},
	})
	assert.ErrorContains(t, err, "end node not found")

	_, err = NewCanvasValidator(ctx, &Config{
		Canvas: &vo.Canvas{
			Nodes: []*vo.Node{makeEntryNode("100001"), makeExitNode("900001", vo.ReturnVariables)},
			Edges: []*vo.Edge{{SourceNodeID: "100001", TargetNodeID: "missing"}},
		},
	})
	assert.ErrorContains(t, err, "node not found")

	v, err := NewCanvasValidator(ctx, &Config{Canvas: simpleCanvas()})
	require.NoError(t, err)
	assert.NotNil(t, v)
}

func TestCanvasValidator_DetectCycles(t *testing.T) {
	ctx := context.Background()

	t.Run("no cycles", func(t *testing.T) {
		v, err := NewCanvasValidator(ctx, &Config{Canvas: simpleCanvas()})
		require.NoError(t, err)
		issues, err := v.DetectCycles(ctx)
		require.NoError(t, err)
		assert.Empty(t, issues)
	})

	t.Run("cycle detected", func(t *testing.T) {
		c := &vo.Canvas{
			Nodes: []*vo.Node{
				makeEntryNode("100001"),
				{ID: "a", Type: entity.NodeTypeLLM.IDStr(), Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "A"}}},
				{ID: "b", Type: entity.NodeTypeLLM.IDStr(), Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "B"}}},
				makeExitNode("900001", vo.ReturnVariables),
			},
			Edges: []*vo.Edge{
				{SourceNodeID: "100001", TargetNodeID: "a"},
				{SourceNodeID: "a", TargetNodeID: "b"},
				{SourceNodeID: "b", TargetNodeID: "a"},
				{SourceNodeID: "b", TargetNodeID: "900001"},
			},
		}
		v, err := NewCanvasValidator(ctx, &Config{Canvas: c})
		require.NoError(t, err)
		issues, err := v.DetectCycles(ctx)
		require.NoError(t, err)
		assert.NotEmpty(t, issues)
		assert.NotNil(t, issues[0].PathErr)
	})
}

type testBranchAdaptor struct{ ports []string }

func (t *testBranchAdaptor) ExpectPorts(_ context.Context, _ *vo.Node) []string {
	return t.ports
}

func TestCanvasValidator_ValidateConnections(t *testing.T) {
	ctx := context.Background()

	t.Run("valid simple canvas", func(t *testing.T) {
		v, err := NewCanvasValidator(ctx, &Config{Canvas: simpleCanvas()})
		require.NoError(t, err)
		issues, err := v.ValidateConnections(ctx)
		require.NoError(t, err)
		assert.Empty(t, issues)
	})

	t.Run("unconnected start and middle node", func(t *testing.T) {
		c := &vo.Canvas{
			Nodes: []*vo.Node{
				makeEntryNode("100001"),
				{ID: "mid", Type: entity.NodeTypeLLM.IDStr(), Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "Mid"}}},
				makeExitNode("900001", vo.ReturnVariables),
			},
			Edges: []*vo.Edge{},
		}
		v, err := NewCanvasValidator(ctx, &Config{Canvas: c})
		require.NoError(t, err)
		issues, err := v.ValidateConnections(ctx)
		require.NoError(t, err)
		assert.Len(t, issues, 2)
	})

	t.Run("exception branch missing ports", func(t *testing.T) {
		c := &vo.Canvas{
			Nodes: []*vo.Node{
				makeEntryNode("100001"),
				{
					ID:   "mid",
					Type: entity.NodeTypeLLM.IDStr(),
					Data: &vo.Data{
						Meta: &vo.NodeMetaFE{Title: "Mid"},
						Inputs: &vo.Inputs{
							SettingOnError: &vo.SettingOnError{
								ProcessType: ptr.Of(vo.ErrorProcessTypeExceptionBranch),
							},
						},
					},
				},
				makeExitNode("900001", vo.ReturnVariables),
			},
			Edges: []*vo.Edge{
				{SourceNodeID: "100001", TargetNodeID: "mid"},
				{SourceNodeID: "mid", SourcePortID: schema.PortDefault, TargetNodeID: "900001"},
			},
		}
		v, err := NewCanvasValidator(ctx, &Config{Canvas: c})
		require.NoError(t, err)
		issues, err := v.ValidateConnections(ctx)
		require.NoError(t, err)
		require.Len(t, issues, 1)
		assert.Contains(t, issues[0].Message, schema.PortBranchError)
	})

	t.Run("branch adaptor missing port and break continue skipped", func(t *testing.T) {
		nodes.RegisterBranchAdaptor(entity.NodeTypeSelector, func() nodes.BranchAdaptor {
			return &testBranchAdaptor{ports: []string{"true", "false"}}
		})
		c := &vo.Canvas{
			Nodes: []*vo.Node{
				makeEntryNode("100001"),
				{ID: "sel", Type: entity.NodeTypeSelector.IDStr(), Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "Sel"}}},
				{ID: "brk", Type: entity.NodeTypeBreak.IDStr(), Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "Brk"}}},
				{ID: "cnt", Type: entity.NodeTypeContinue.IDStr(), Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "Cnt"}}},
				makeExitNode("900001", vo.ReturnVariables),
			},
			Edges: []*vo.Edge{
				{SourceNodeID: "100001", TargetNodeID: "sel"},
				{SourceNodeID: "sel", SourcePortID: "true", TargetNodeID: "900001"},
			},
		}
		v, err := NewCanvasValidator(ctx, &Config{Canvas: c})
		require.NoError(t, err)
		issues, err := v.ValidateConnections(ctx)
		require.NoError(t, err)
		require.Len(t, issues, 1)
		assert.Contains(t, issues[0].Message, `"false"`)
	})
}

func TestCanvasValidator_CheckRefVariable(t *testing.T) {
	ctx := context.Background()

	t.Run("valid global empty blockID missing ref and bad name", func(t *testing.T) {
		c := &vo.Canvas{
			Nodes: []*vo.Node{
				makeEntryNode("100001"),
				{
					ID:   "n1",
					Type: entity.NodeTypeLLM.IDStr(),
					Data: &vo.Data{
						Meta: &vo.NodeMetaFE{Title: "N1"},
						Inputs: &vo.Inputs{
							InputParameters: []*vo.Param{
								{
									Name: "1bad",
									Input: &vo.BlockInput{
										Value: &vo.BlockInputValue{
											Type: vo.BlockInputValueTypeRef,
											Content: map[string]any{
												"source":  string(vo.RefSourceTypeBlockOutput),
												"blockID": "100001",
												"name":    "x",
											},
										},
									},
								},
								{
									Name: "globalOk",
									Input: &vo.BlockInput{
										Value: &vo.BlockInputValue{
											Type: vo.BlockInputValueTypeRef,
											Content: map[string]any{
												"source": string(vo.RefSourceTypeGlobalApp),
												"path":   []string{"k"},
											},
										},
									},
								},
								{
									Name: "emptyBlock",
									Input: &vo.BlockInput{
										Value: &vo.BlockInputValue{
											Type: vo.BlockInputValueTypeRef,
											Content: map[string]any{
												"source":  string(vo.RefSourceTypeBlockOutput),
												"blockID": "",
											},
										},
									},
								},
								{
									Name: "missingRef",
									Left: &vo.BlockInput{
										Value: &vo.BlockInputValue{
											Type: vo.BlockInputValueTypeRef,
											Content: map[string]any{
												"source":  string(vo.RefSourceTypeBlockOutput),
												"blockID": "nonexistent",
											},
										},
									},
								},
							},
						},
					},
				},
				makeExitNode("900001", vo.ReturnVariables),
			},
			Edges: []*vo.Edge{
				{SourceNodeID: "100001", TargetNodeID: "n1"},
				{SourceNodeID: "n1", TargetNodeID: "900001"},
			},
		}
		v, err := NewCanvasValidator(ctx, &Config{Canvas: c})
		require.NoError(t, err)
		issues, err := v.CheckRefVariable(ctx)
		require.NoError(t, err)
		assert.Len(t, issues, 3)
	})
}

func TestCanvasValidator_ValidateNestedFlows(t *testing.T) {
	ctx := context.Background()

	inner := &vo.Node{
		ID:   "inner_loop",
		Type: entity.NodeTypeLoop.IDStr(),
		Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "InnerLoop"}},
		Blocks: []*vo.Node{
			{ID: "leaf", Type: entity.NodeTypeLLM.IDStr(), Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "Leaf"}}},
		},
		Edges: []*vo.Edge{
			{SourceNodeID: "inner_loop", TargetNodeID: "leaf"},
			{SourceNodeID: "leaf", TargetNodeID: "inner_loop"},
		},
	}
	outer := &vo.Node{
		ID:     "outer_loop",
		Type:   entity.NodeTypeLoop.IDStr(),
		Data:   &vo.Data{Meta: &vo.NodeMetaFE{Title: "OuterLoop"}},
		Blocks: []*vo.Node{inner},
		Edges: []*vo.Edge{
			{SourceNodeID: "outer_loop", TargetNodeID: "inner_loop"},
			{SourceNodeID: "inner_loop", TargetNodeID: "outer_loop"},
		},
	}
	c := &vo.Canvas{
		Nodes: []*vo.Node{makeEntryNode("100001"), outer, makeExitNode("900001", vo.ReturnVariables)},
		Edges: []*vo.Edge{
			{SourceNodeID: "100001", TargetNodeID: "outer_loop"},
			{SourceNodeID: "outer_loop", TargetNodeID: "900001"},
		},
	}
	v, err := NewCanvasValidator(ctx, &Config{Canvas: c})
	require.NoError(t, err)
	issues, err := v.ValidateNestedFlows(ctx)
	require.NoError(t, err)
	require.Len(t, issues, 1)
	assert.Contains(t, issues[0].Message, "cannot be nested")
}

func TestCanvasValidator_CheckGlobalVariables(t *testing.T) {
	ctx := context.Background()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockGetter := mockvar.NewMockVariablesMetaGetter(ctrl)
	c := &vo.Canvas{
		Nodes: []*vo.Node{
			makeEntryNode("100001"),
			{ID: "cmt", Type: entity.NodeTypeComment.IDStr(), Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "Comment"}}},
			{
				ID:   "va",
				Type: entity.NodeTypeVariableAssigner.IDStr(),
				Data: &vo.Data{
					Meta: &vo.NodeMetaFE{Title: "VA"},
					Inputs: &vo.Inputs{
						InputParameters: []*vo.Param{
							{Name: "gStr", Left: &vo.BlockInput{Type: vo.VariableTypeString}},
							{Name: "gArr", Left: &vo.BlockInput{Type: vo.VariableTypeList, Schema: map[string]any{"type": "string"}}},
						},
					},
				},
			},
			makeExitNode("900001", vo.ReturnVariables),
		},
		Edges: []*vo.Edge{
			{SourceNodeID: "100001", TargetNodeID: "va"},
			{SourceNodeID: "va", TargetNodeID: "900001"},
		},
	}

	t.Run("skipped when no app or agent id", func(t *testing.T) {
		v, err := NewCanvasValidator(ctx, &Config{Canvas: c, VariablesMetaGetter: mockGetter})
		require.NoError(t, err)
		issues, err := v.CheckGlobalVariables(ctx)
		require.NoError(t, err)
		assert.Empty(t, issues)
	})

	t.Run("app id type and array elem mismatch", func(t *testing.T) {
		mockGetter.EXPECT().GetAppVariablesMeta(ctx, "10", "").Return(map[string]*vo.TypeInfo{
			"gStr": {Type: vo.DataTypeInteger},
			"gArr": {Type: vo.DataTypeArray, ElemTypeInfo: &vo.TypeInfo{Type: vo.DataTypeInteger}},
		}, nil)
		v, err := NewCanvasValidator(ctx, &Config{Canvas: c, AppID: ptr.Of(int64(10)), VariablesMetaGetter: mockGetter})
		require.NoError(t, err)
		issues, err := v.CheckGlobalVariables(ctx)
		require.NoError(t, err)
		assert.Len(t, issues, 2)
	})

	t.Run("agent id matching types", func(t *testing.T) {
		mockGetter.EXPECT().GetAgentVariablesMeta(ctx, int64(20), "").Return(map[string]*vo.TypeInfo{
			"gStr": {Type: vo.DataTypeString},
			"gArr": {Type: vo.DataTypeArray, ElemTypeInfo: &vo.TypeInfo{Type: vo.DataTypeString}},
		}, nil)
		v, err := NewCanvasValidator(ctx, &Config{Canvas: c, AgentID: ptr.Of(int64(20)), VariablesMetaGetter: mockGetter})
		require.NoError(t, err)
		issues, err := v.CheckGlobalVariables(ctx)
		require.NoError(t, err)
		assert.Empty(t, issues)
	})
}

func TestCanvasValidator_CheckSubWorkFlowTerminatePlanType(t *testing.T) {
	ctx := context.Background()

	subCanvasJSON := func(plan vo.TerminatePlan) string {
		b, err := sonic.MarshalString(map[string]any{
			"nodes": []*vo.Node{makeEntryNode("100001"), makeExitNode("900001", plan)},
			"edges": []*vo.Edge{{SourceNodeID: "100001", TargetNodeID: "900001"}},
		})
		require.NoError(t, err)
		return b
	}

	mockey.PatchConvey("subworkflow terminate plan checks", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		mockey.Mock(workflow.GetRepository).Return(mockRepo).Build()

		c := &vo.Canvas{
			Nodes: []*vo.Node{
				makeEntryNode("100001"),
				{
					ID:   "sub1",
					Type: entity.NodeTypeSubWorkflow.IDStr(),
					Data: &vo.Data{
						Meta:   &vo.NodeMetaFE{Title: "SubDraft"},
						Inputs: &vo.Inputs{
							SubWorkflow: &vo.SubWorkflow{WorkflowID: "11", TerminationType: 0},
						},
					},
				},
				{
					ID:   "sub2",
					Type: entity.NodeTypeSubWorkflow.IDStr(),
					Data: &vo.Data{
						Meta:   &vo.NodeMetaFE{Title: "SubVer"},
						Inputs: &vo.Inputs{
							SubWorkflow: &vo.SubWorkflow{WorkflowID: "22", WorkflowVersion: "v1.0.0", TerminationType: 1},
						},
					},
				},
				makeExitNode("900001", vo.ReturnVariables),
			},
			Edges: []*vo.Edge{
				{SourceNodeID: "100001", TargetNodeID: "sub1"},
				{SourceNodeID: "sub1", TargetNodeID: "sub2"},
				{SourceNodeID: "sub2", TargetNodeID: "900001"},
			},
		}

		mockRepo.EXPECT().MGetDrafts(ctx, gomock.Any()).Return([]*entity.Workflow{
			{ID: 11, CanvasInfo: &vo.CanvasInfo{Canvas: subCanvasJSON(vo.ReturnVariables)}},
		}, int64(1), nil)
		mockRepo.EXPECT().GetVersion(ctx, int64(22), "v1.0.0").Return(&vo.VersionInfo{
			CanvasInfo: vo.CanvasInfo{Canvas: subCanvasJSON(vo.ReturnVariables)},
		}, true, nil)

		v, err := NewCanvasValidator(ctx, &Config{Canvas: c})
		require.NoError(t, err)
		issues, err := v.CheckSubWorkFlowTerminatePlanType(ctx)
		require.NoError(t, err)
		require.Len(t, issues, 1)
		assert.Equal(t, "sub2", issues[0].NodeErr.NodeID)
	})
}

func TestValidateHelpers(t *testing.T) {
	assert.Equal(t, "returnVariables", toTerminatePlan(0))
	assert.Equal(t, "useAnswerContent", toTerminatePlan(1))
	assert.Equal(t, "", toTerminatePlan(99))

	assert.True(t, validateInputParameterName("abc_123"))
	assert.True(t, validateInputParameterName("_x"))
	assert.False(t, validateInputParameterName("1abc"))
	assert.False(t, validateInputParameterName("a-b"))

	_, err := parseBlockInputRef("not-a-map")
	assert.Error(t, err)
}
