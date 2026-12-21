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

package impl

import (
	"context"
	"errors"
	"testing"

	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func TestCrossdomainWorkflowImpl(t *testing.T) {
	ctx := context.Background()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockSvc := mockWorkflow.NewMockService(ctrl)
	svc := InitDomainService(mockSvc)
	require.NotNil(t, svc)
	assert.Equal(t, svc, defaultSVC)

	t.Run("WorkflowAsModelTool", func(t *testing.T) {
		policies := []*vo.GetPolicy{{ID: 1}}
		mockSvc.EXPECT().WorkflowAsModelTool(ctx, policies).Return([]workflow.ToolFromWorkflow{}, nil)
		got, err := svc.WorkflowAsModelTool(ctx, policies)
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("ReleaseApplicationWorkflows", func(t *testing.T) {
		cfg := &vo.ReleaseWorkflowConfig{Version: "v1.0.0"}
		expected := []*vo.ValidateIssue{{WorkflowID: 1}}
		mockSvc.EXPECT().ReleaseApplicationWorkflows(ctx, int64(10), cfg).Return(expected, nil)
		got, err := svc.ReleaseApplicationWorkflows(ctx, 10, cfg)
		require.NoError(t, err)
		assert.Equal(t, expected, got)
	})

	t.Run("WithResumeToolWorkflow", func(t *testing.T) {
		ev := &entity.ToolInterruptEvent{ExecuteID: 1}
		all := map[string]*entity.ToolInterruptEvent{"c1": ev}
		opt := compose.Option{}
		mockSvc.EXPECT().WithResumeToolWorkflow(ev, "resume", all).Return(opt)
		assert.Equal(t, opt, svc.WithResumeToolWorkflow(ev, "resume", all))
	})

	t.Run("SyncExecuteWorkflow", func(t *testing.T) {
		cfg := workflowModel.ExecuteConfig{ID: 7}
		in := map[string]any{"k": "v"}
		exec := &entity.WorkflowExecution{ID: 99}
		mockSvc.EXPECT().SyncExecute(ctx, cfg, in).Return(exec, vo.ReturnVariables, nil)
		got, plan, err := svc.SyncExecuteWorkflow(ctx, cfg, in)
		require.NoError(t, err)
		assert.Equal(t, exec, got)
		assert.Equal(t, vo.ReturnVariables, plan)
	})

	t.Run("WithExecuteConfig", func(t *testing.T) {
		cfg := workflowModel.ExecuteConfig{ID: 7}
		opt := compose.Option{}
		mockSvc.EXPECT().WithExecuteConfig(cfg).Return(opt)
		assert.Equal(t, opt, svc.WithExecuteConfig(cfg))
	})

	t.Run("StreamResume", func(t *testing.T) {
		req := &entity.ResumeRequest{ExecuteID: 1, EventID: 2, ResumeData: "ok"}
		cfg := workflowModel.ExecuteConfig{ID: 7}
		sr := schema.StreamReaderFromArray([]*entity.Message{{}})
		mockSvc.EXPECT().StreamResume(ctx, req, cfg).Return(sr, nil)
		got, err := svc.StreamResume(ctx, req, cfg)
		require.NoError(t, err)
		assert.Equal(t, sr, got)
	})

	t.Run("StreamExecute", func(t *testing.T) {
		cfg := workflowModel.ExecuteConfig{ID: 7}
		in := map[string]any{"x": 1}
		sr := schema.StreamReaderFromArray([]*entity.Message{{}})
		mockSvc.EXPECT().StreamExecute(ctx, cfg, in).Return(sr, nil)
		got, err := svc.StreamExecute(ctx, cfg, in)
		require.NoError(t, err)
		assert.Equal(t, sr, got)
	})

	t.Run("InitApplicationDefaultConversationTemplate", func(t *testing.T) {
		mockSvc.EXPECT().InitApplicationDefaultConversationTemplate(ctx, int64(1), int64(2), int64(3)).Return(nil)
		assert.NoError(t, svc.InitApplicationDefaultConversationTemplate(ctx, 1, 2, 3))
	})

	t.Run("WithMessagePipe", func(t *testing.T) {
		opt := compose.Option{}
		sr := schema.StreamReaderFromArray([]*entity.Message{})
		called := false
		closeFn := func() { called = true }
		mockSvc.EXPECT().WithMessagePipe().Return(opt, sr, closeFn)
		gotOpt, gotSR, gotClose := svc.WithMessagePipe()
		assert.Equal(t, opt, gotOpt)
		assert.Equal(t, sr, gotSR)
		gotClose()
		assert.True(t, called)
	})

	t.Run("GetWorkflowIDsByAppID success and error", func(t *testing.T) {
		expectedPolicy := &vo.MGetPolicy{
			MetaQuery: vo.MetaQuery{AppID: ptr.Of(int64(55))},
			MetaOnly:  true,
		}
		mockSvc.EXPECT().MGet(ctx, expectedPolicy).Return([]*entity.Workflow{{ID: 101}, {ID: 102}}, int64(2), nil)
		ids, err := svc.GetWorkflowIDsByAppID(ctx, 55)
		require.NoError(t, err)
		assert.Equal(t, []int64{101, 102}, ids)

		mockSvc.EXPECT().MGet(ctx, expectedPolicy).Return(nil, int64(0), errors.New("db err"))
		ids, err = svc.GetWorkflowIDsByAppID(ctx, 55)
		assert.Error(t, err)
		assert.Nil(t, ids)
	})

	t.Run("MGet", func(t *testing.T) {
		policy := &vo.MGetPolicy{MetaOnly: true}
		wfs := []*entity.Workflow{{ID: 1}}
		mockSvc.EXPECT().MGet(ctx, policy).Return(wfs, int64(1), nil)
		got, total, err := svc.MGet(ctx, policy)
		require.NoError(t, err)
		assert.Equal(t, wfs, got)
		assert.Equal(t, int64(1), total)
	})
}
