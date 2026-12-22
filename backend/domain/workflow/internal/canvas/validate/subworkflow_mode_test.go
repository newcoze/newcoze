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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	cloudworkflow "github.com/newcoze/newcoze/backend/api/model/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
)

func TestCheckSubWorkflowMode(t *testing.T) {
	ctx := context.Background()

	t.Run("direct SubWorkflow chatflow rejected for ordinary workflow", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		mockRepo.EXPECT().GetMeta(ctx, int64(200)).Return(&vo.Meta{Name: "cf_child", Mode: cloudworkflow.WorkflowMode_ChatFlow}, nil)

		c := &vo.Canvas{
			Nodes: []*vo.Node{
				{ID: "100001", Type: entity.NodeTypeEntry.IDStr(), Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "Start"}}},
				{ID: "sub1", Type: entity.NodeTypeSubWorkflow.IDStr(), Data: &vo.Data{
					Meta:   &vo.NodeMetaFE{Title: "SubChatFlow"},
					Inputs: &vo.Inputs{SubWorkflow: &vo.SubWorkflow{WorkflowID: "200"}},
				}},
				{ID: "900001", Type: entity.NodeTypeExit.IDStr(), Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "End"}}},
			},
		}
		v, err := NewCanvasValidator(ctx, &Config{Canvas: c, WorkflowMode: cloudworkflow.WorkflowMode_Workflow, Repo: mockRepo})
		require.NoError(t, err)
		issues, err := v.CheckSubWorkflowMode(ctx)
		require.NoError(t, err)
		require.Len(t, issues, 1)
		assert.Equal(t, "sub1", issues[0].NodeErr.NodeID)
		assert.Contains(t, issues[0].Message, "cf_child")
	})

	t.Run("chatflow allowed to embed another chatflow", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockRepo := mockWorkflow.NewMockRepository(ctrl)

		c := &vo.Canvas{
			Nodes: []*vo.Node{
				{ID: "100001", Type: entity.NodeTypeEntry.IDStr(), Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "Start"}}},
				{ID: "sub1", Type: entity.NodeTypeSubWorkflow.IDStr(), Data: &vo.Data{
					Meta:   &vo.NodeMetaFE{Title: "SubChatFlow"},
					Inputs: &vo.Inputs{SubWorkflow: &vo.SubWorkflow{WorkflowID: "200"}},
				}},
				{ID: "900001", Type: entity.NodeTypeExit.IDStr(), Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "End"}}},
			},
		}
		v, err := NewCanvasValidator(ctx, &Config{Canvas: c, WorkflowMode: cloudworkflow.WorkflowMode_ChatFlow, Repo: mockRepo})
		require.NoError(t, err)
		issues, err := v.CheckSubWorkflowMode(ctx)
		require.NoError(t, err)
		assert.Empty(t, issues)
	})

	t.Run("LLM WorkflowFCParam chatflow rejected for ordinary workflow", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		mockRepo.EXPECT().GetMeta(ctx, int64(300)).Return(&vo.Meta{Name: "cf_tool", Mode: cloudworkflow.WorkflowMode_ChatFlow}, nil)

		rawCanvas := `{"nodes":[{"id":"llm1","type":"3","data":{"nodeMeta":{"title":"LLM"},"inputs":{"fcParam":{"workflowFCParam":{"workflowList":[{"workflow_id":"300"}]}}}}}],"edges":[]}`
		var c vo.Canvas
		require.NoError(t, sonic.UnmarshalString(rawCanvas, &c))
		issues, err := CheckCanvasNoChatFlow(ctx, mockRepo, &c)
		require.NoError(t, err)
		require.Len(t, issues, 1)
		assert.Equal(t, "llm1", issues[0].NodeErr.NodeID)
	})

	t.Run("nested loop block & transitive A->B->ChatFlow rejected", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockRepo := mockWorkflow.NewMockRepository(ctrl)

		// B (id 400) is an ordinary workflow whose canvas references ChatFlow C (id 500)
		bCanvas := `{"nodes":[{"id":"inner","type":"9","data":{"nodeMeta":{"title":"C"},"inputs":{"workflowId":"500"}}}],"edges":[]}`
		mockRepo.EXPECT().GetMeta(ctx, int64(400)).Return(&vo.Meta{Name: "wf_b", Mode: cloudworkflow.WorkflowMode_Workflow}, nil)
		mockRepo.EXPECT().GetEntity(ctx, gomock.Any()).Return(&entity.Workflow{ID: 400, CanvasInfo: &vo.CanvasInfo{Canvas: bCanvas}}, nil)
		mockRepo.EXPECT().GetMeta(ctx, int64(500)).Return(&vo.Meta{Name: "cf_c", Mode: cloudworkflow.WorkflowMode_ChatFlow}, nil)

		c := &vo.Canvas{
			Nodes: []*vo.Node{
				{
					ID:   "loop1",
					Type: entity.NodeTypeLoop.IDStr(),
					Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "Loop"}},
					Blocks: []*vo.Node{
						{ID: "sub_in_loop", Type: entity.NodeTypeSubWorkflow.IDStr(), Data: &vo.Data{
							Meta:   &vo.NodeMetaFE{Title: "CallB"},
							Inputs: &vo.Inputs{SubWorkflow: &vo.SubWorkflow{WorkflowID: "400"}},
						}},
					},
				},
			},
		}
		issues, err := CheckCanvasNoChatFlow(ctx, mockRepo, c)
		require.NoError(t, err)
		require.Len(t, issues, 1)
		assert.Equal(t, "sub_in_loop", issues[0].NodeErr.NodeID)
		assert.Contains(t, issues[0].Message, "cf_c")
	})
}
