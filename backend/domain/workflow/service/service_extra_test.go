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

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/newcoze/newcoze/backend/api/model/workflow"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/validate"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func TestServiceUtils(t *testing.T) {
	t.Run("parseVersion and isIncremental", func(t *testing.T) {
		v1, err := parseVersion("v1.2.3")
		require.NoError(t, err)
		assert.Equal(t, version{Major: 1, Minor: 2, Patch: 3}, v1)

		v2, err := parseVersion("v1.2.4")
		require.NoError(t, err)
		v3, err := parseVersion("v1.3.0")
		require.NoError(t, err)
		v4, err := parseVersion("v2.0.0")
		require.NoError(t, err)

		assert.True(t, isIncremental(v1, v2))
		assert.True(t, isIncremental(v1, v3))
		assert.True(t, isIncremental(v1, v4))
		assert.False(t, isIncremental(v2, v1))
		assert.False(t, isIncremental(v3, v1))
		assert.False(t, isIncremental(v4, v1))
		assert.False(t, isIncremental(v1, v1))

		for _, bad := range []string{"1.2.3", "v1.2", "va.2.3", "v1.b.3", "v1.2.c"} {
			_, err := parseVersion(bad)
			assert.Error(t, err)
		}
	})

	t.Run("validation issue converters", func(t *testing.T) {
		issues := []*validate.Issue{
			{NodeErr: &validate.NodeErr{NodeID: "n1"}, Message: "node err"},
			{PathErr: &validate.PathErr{StartNode: "a", EndNode: "b"}, Message: "path err"},
		}
		errData := toValidateErrorData(issues)
		require.Len(t, errData, 2)
		assert.Equal(t, workflow.ValidateErrorType_BotValidateNodeErr, errData[0].Type)
		assert.Equal(t, "n1", errData[0].NodeError.NodeID)
		assert.Equal(t, workflow.ValidateErrorType_BotValidatePathErr, errData[1].Type)
		assert.Equal(t, "a", errData[1].PathError.Start)

		vi := toValidateIssue(42, "my_wf", issues)
		assert.Equal(t, int64(42), vi.WorkflowID)
		assert.Equal(t, "my_wf", vi.WorkflowName)
		assert.Equal(t, []string{"node err", "path err"}, vi.IssueMessages)
	})
}

func TestAsToolImpl(t *testing.T) {
	ctx := context.Background()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockRepo := mockWorkflow.NewMockRepository(ctrl)
	a := &asToolImpl{repo: mockRepo}

	opt, sr, done := a.WithMessagePipe()
	assert.NotNil(t, opt)
	assert.NotNil(t, sr)
	sr.Close()
	done()

	assert.NotNil(t, a.WithExecuteConfig(workflowModel.ExecuteConfig{ID: 1}))
	assert.NotNil(t, a.WithResumeToolWorkflow(
		&entity.ToolInterruptEvent{ExecuteID: 10, InterruptEvent: &entity.InterruptEvent{ID: 20}},
		"resume",
		map[string]*entity.ToolInterruptEvent{"c1": {ExecuteID: 10}},
	))

	mockRepo.EXPECT().WorkflowAsTool(ctx, vo.GetPolicy{ID: 7}, vo.WorkflowToolConfig{}).Return(nil, nil)
	tools, err := a.WorkflowAsModelTool(ctx, []*vo.GetPolicy{{ID: 7}})
	require.NoError(t, err)
	assert.Len(t, tools, 1)
}

func TestWorkflowCannotEmbedChatFlow_SavePublishUpdateMeta(t *testing.T) {
	ctx := context.Background()
	canvasWithSubChatFlow := `{"nodes":[{"id":"100001","type":"1","data":{"nodeMeta":{"title":"Start"}}},{"id":"100002","type":"9","data":{"nodeMeta":{"title":"SubCF"},"inputs":{"workflowId":"200"}}}],"edges":[]}`

	t.Run("Save rejects chatflow embedded in ordinary workflow", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		svc := &impl{repo: mockRepo}

		mockRepo.EXPECT().GetMeta(ctx, int64(100)).Return(&vo.Meta{Mode: workflow.WorkflowMode_Workflow}, nil)
		mockRepo.EXPECT().GetMeta(ctx, int64(200)).Return(&vo.Meta{Name: "my_chatflow", Mode: workflow.WorkflowMode_ChatFlow}, nil)

		err := svc.Save(ctx, 100, canvasWithSubChatFlow)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "my_chatflow")
	})

	t.Run("Publish rejects chatflow embedded in ordinary workflow", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		svc := &impl{repo: mockRepo}

		mockRepo.EXPECT().GetMeta(ctx, int64(100)).Return(&vo.Meta{Mode: workflow.WorkflowMode_Workflow}, nil)
		mockRepo.EXPECT().DraftV2(ctx, int64(100), "c1").Return(&vo.DraftInfo{
			DraftMeta: &vo.DraftMeta{TestRunSuccess: true},
			Canvas:    canvasWithSubChatFlow,
			CommitID:  "c1",
		}, nil)
		mockRepo.EXPECT().GetMeta(ctx, int64(200)).Return(&vo.Meta{Name: "my_chatflow", Mode: workflow.WorkflowMode_ChatFlow}, nil)

		err := svc.Publish(ctx, &vo.PublishPolicy{ID: 100, Version: "v0.0.1", CommitID: "c1"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "my_chatflow")
	})

	t.Run("UpdateMeta blocks Workflow->ChatFlow if referenced by ordinary Workflow", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		svc := &impl{repo: mockRepo}

		mockRepo.EXPECT().GetMeta(ctx, int64(200)).Return(&vo.Meta{Name: "sub_wf", Mode: workflow.WorkflowMode_Workflow}, nil)
		mockRepo.EXPECT().MGetReferences(ctx, gomock.Any()).Return([]*entity.WorkflowReference{
			{WorkflowReferenceKey: entity.WorkflowReferenceKey{ReferredID: 200, ReferringID: 100}},
		}, nil)
		mockRepo.EXPECT().MGetMetas(ctx, gomock.Any()).Return(map[int64]*vo.Meta{
			100: {Name: "parent_wf", Mode: workflow.WorkflowMode_Workflow},
		}, int64(1), nil)

		err := svc.UpdateMeta(ctx, 200, &vo.MetaUpdate{WorkflowMode: ptr.Of(workflow.WorkflowMode_ChatFlow)})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "parent_wf")
	})

	t.Run("UpdateMeta blocks ChatFlow->Workflow if draft embeds a ChatFlow", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		svc := &impl{repo: mockRepo}

		mockRepo.EXPECT().GetMeta(ctx, int64(100)).Return(&vo.Meta{Name: "parent_cf", Mode: workflow.WorkflowMode_ChatFlow}, nil)
		mockRepo.EXPECT().DraftV2(ctx, int64(100), "").Return(&vo.DraftInfo{Canvas: canvasWithSubChatFlow}, nil)
		mockRepo.EXPECT().GetMeta(ctx, int64(200)).Return(&vo.Meta{Name: "child_cf", Mode: workflow.WorkflowMode_ChatFlow}, nil)

		err := svc.UpdateMeta(ctx, 100, &vo.MetaUpdate{WorkflowMode: ptr.Of(workflow.WorkflowMode_Workflow)})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "child_cf")
	})
}
