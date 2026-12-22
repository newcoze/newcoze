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

package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/newcoze/newcoze/backend/api/model/workflow"
	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	"github.com/newcoze/newcoze/backend/bizpkg/debugutil"
	crossconversation "github.com/newcoze/newcoze/backend/crossdomain/conversation"
	"github.com/newcoze/newcoze/backend/crossdomain/conversation/conversationmock"
	convmodel "github.com/newcoze/newcoze/backend/crossdomain/conversation/model"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	conventity "github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	authEntity "github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	wfEntity "github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	mockStorage "github.com/newcoze/newcoze/backend/internal/mock/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func TestOpenAPIChatFlowV1Validation(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("OpenAPIChatFlowRunV1 validation errors", t, func() {
		svc := &ApplicationService{}

		mockey.Mock(ctxutil.GetApiAuthFromCtx).Return(nil).Build()
		_, err := svc.OpenAPIChatFlowRunV1(ctx, &OpenAPIChatRequest{
			WorkflowID: "10",
			Message:    &OpenAPIChatMessage{Content: "hi"},
		})
		assert.Error(t, err)
	})

	mockey.PatchConvey("OpenAPIChatFlowRunV1 requires message and chatflow mode", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockWF := mockWorkflow.NewMockService(ctrl)
		mockey.Mock(GetWorkflowDomainSVC).Return(mockWF).Build()
		mockey.Mock(ctxutil.GetApiAuthFromCtx).Return(&authEntity.ApiKey{ID: 77, SpaceID: 1}).Build()

		svc := &ApplicationService{}
		_, err := svc.OpenAPIChatFlowRunV1(ctx, &OpenAPIChatRequest{WorkflowID: "10"})
		assert.ErrorContains(t, err, "message is required")

		// Reject calling ordinary workflow via /v1/workflows/chat
		mockWF.EXPECT().Get(ctx, &vo.GetPolicy{ID: 10, MetaOnly: true}).Return(&wfEntity.Workflow{
			ID:   10,
			Meta: &vo.Meta{SpaceID: 1, Mode: workflow.WorkflowMode_Workflow},
		}, nil)
		_, err = svc.OpenAPIChatFlowRunV1(ctx, &OpenAPIChatRequest{
			WorkflowID: "10",
			Message:    &OpenAPIChatMessage{Content: "hi"},
		})
		assert.ErrorContains(t, err, "not a chatflow")
	})
}

func TestOpenAPIClearChatFlowContextV1(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("OpenAPIClearChatFlowContextV1 resets section_id", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockConv := conversationmock.NewMockConversation(ctrl)
		mockey.Mock(crossconversation.DefaultSVC).Return(mockConv).Build()
		mockey.Mock(ctxutil.GetApiAuthFromCtx).Return(&authEntity.ApiKey{ID: 77, SpaceID: 1}).Build()

		mockConv.EXPECT().GetByID(ctx, int64(500)).Return(&conventity.Conversation{
			ID: 500, SpaceID: 1, WorkflowID: 100, SectionID: 10, Status: convmodel.ConversationStatusNormal,
		}, nil)
		mockConv.EXPECT().ClearConversationHistory(ctx, &crossconversation.ClearConversationHistoryReq{ConversationID: 500}).
			Return(&conventity.NewConversationCtxResponse{SectionID: 999}, nil)

		svc := &ApplicationService{}
		resp, err := svc.OpenAPIClearChatFlowContextV1(ctx, &OpenAPIClearChatContextRequest{
			ConversationID: "500",
			WorkflowID:     "100",
		})
		require.NoError(t, err)
		assert.Equal(t, int64(0), resp.Code)
		assert.Equal(t, "999", resp.Data.ID)
		assert.Equal(t, "500", resp.Data.ConversationID)
		assert.Equal(t, "100", resp.Data.WorkflowID)
	})
}

func TestOpenAPIListAndGetWorkflowInfoV1(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("OpenAPIListWorkflows and OpenAPIGetWorkflowInfoV1", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockWF := mockWorkflow.NewMockService(ctrl)
		mockey.Mock(GetWorkflowDomainSVC).Return(mockWF).Build()
		mockey.Mock(ctxutil.GetApiAuthFromCtx).Return(&authEntity.ApiKey{ID: 77, SpaceID: 1}).Build()

		now := time.Unix(1752060786, 0)
		mockWF.EXPECT().MGet(ctx, gomock.Any()).Return([]*wfEntity.Workflow{
			{
				ID: 100,
				Meta: &vo.Meta{
					SpaceID:                1,
					Name:                   "weather",
					Desc:                   "desc",
					Mode:                   workflow.WorkflowMode_Workflow,
					LatestPublishedVersion: ptr.Of("v0.0.1"),
					CreatedAt:              now,
				},
			},
		}, int64(1), nil)

		svc := &ApplicationService{}
		listResp, err := svc.OpenAPIListWorkflows(ctx, &OpenAPIListWorkflowsRequest{
			WorkflowMode: "workflow",
		})
		require.NoError(t, err)
		require.Len(t, listResp.Data.Items, 1)
		assert.Equal(t, "100", listResp.Data.Items[0].WorkflowID)
		assert.Equal(t, "workflow", listResp.Data.Items[0].WorkflowMode)
		assert.False(t, listResp.Data.HasMore)

		// GetWorkflowInfo with include_input_output=true
		mockWF.EXPECT().Get(ctx, &vo.GetPolicy{ID: 100, MetaOnly: true}).Return(&wfEntity.Workflow{
			ID:   100,
			Meta: &vo.Meta{SpaceID: 1, Name: "weather", Mode: workflow.WorkflowMode_Workflow, LatestPublishedVersion: ptr.Of("v0.0.1"), CreatedAt: now},
		}, nil)
		mockWF.EXPECT().Get(ctx, &vo.GetPolicy{ID: 100, QType: workflowModel.FromLatestVersion}).Return(&wfEntity.Workflow{
			ID:   100,
			Meta: &vo.Meta{SpaceID: 1, Name: "weather", Mode: workflow.WorkflowMode_Workflow, LatestPublishedVersion: ptr.Of("v0.0.1"), CreatedAt: now},
			CanvasInfo: &vo.CanvasInfo{
				InputParams:  []*vo.NamedTypeInfo{{Name: "city", Type: vo.DataTypeString, Required: true}},
				OutputParams: []*vo.NamedTypeInfo{{Name: "result", Type: vo.DataTypeString}},
			},
		}, nil)

		infoResp, err := svc.OpenAPIGetWorkflowInfoV1(ctx, &OpenAPIGetWorkflowInfoV1Request{
			WorkflowID:         "100",
			IncludeInputOutput: true,
		})
		require.NoError(t, err)
		require.NotNil(t, infoResp.Data.Input)
		assert.Equal(t, "string", infoResp.Data.Input.Parameters["city"].Type)
		assert.True(t, infoResp.Data.Input.Parameters["city"].Required)
		assert.Equal(t, "return_variables", infoResp.Data.Output.TerminatePlan)
	})
}

func TestOpenAPIRunAndStreamRunVersionV1(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("OpenAPIStreamRunV1 and OpenAPIRunV1 honor workflow_version and return usage", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockWF := mockWorkflow.NewMockService(ctrl)
		mockey.Mock(GetWorkflowDomainSVC).Return(mockWF).Build()
		mockey.Mock(debugutil.GetWorkflowDebugURL).Return("https://example.com/debug").Build()
		mockey.Mock(ctxutil.GetApiAuthFromCtx).Return(&authEntity.ApiKey{ID: 77, SpaceID: 1}).Build()

		meta := &wfEntity.Workflow{
			ID: 100,
			Meta: &vo.Meta{
				SpaceID:                1,
				LatestPublishedVersion: ptr.Of("v2.0.0"),
			},
		}

		svc := &ApplicationService{}
		cases := []struct {
			name        string
			reqVersion  string
			wantLocator workflowModel.Locator
			wantVersion string
		}{
			{"explicit version", " v1.0.0 ", workflowModel.FromSpecificVersion, "v1.0.0"},
			{"omitted version", "", workflowModel.FromLatestVersion, "v2.0.0"},
		}

		for _, tc := range cases {
			mockWF.EXPECT().Get(ctx, &vo.GetPolicy{ID: 100, MetaOnly: true}).Return(meta, nil)
			mockWF.EXPECT().StreamExecute(ctx, gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, cfg workflowModel.ExecuteConfig, _ map[string]any) (*schema.StreamReader[*wfEntity.Message], error) {
					assert.Equal(t, tc.wantLocator, cfg.From, tc.name)
					assert.Equal(t, tc.wantVersion, cfg.Version, tc.name)
					return schema.StreamReaderFromArray([]*wfEntity.Message{}), nil
				},
			)
			sr, err := svc.OpenAPIStreamRunV1(ctx, &OpenAPIRunRequest{
				WorkflowID:      "100",
				WorkflowVersion: tc.reqVersion,
			})
			require.NoError(t, err, tc.name)
			sr.Close()

			mockWF.EXPECT().Get(ctx, &vo.GetPolicy{ID: 100, MetaOnly: true}).Return(meta, nil)
			mockWF.EXPECT().SyncExecute(ctx, gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, cfg workflowModel.ExecuteConfig, _ map[string]any) (*wfEntity.WorkflowExecution, vo.TerminatePlan, error) {
					assert.Equal(t, tc.wantLocator, cfg.From, tc.name)
					assert.Equal(t, tc.wantVersion, cfg.Version, tc.name)
					return &wfEntity.WorkflowExecution{
						ID:         1,
						WorkflowID: 100,
						SpaceID:    1,
						Status:     wfEntity.WorkflowSuccess,
						Output:     ptr.Of(`{"ok":true}`),
						TokenInfo:  &wfEntity.TokenUsage{InputTokens: 10, OutputTokens: 20},
					}, vo.ReturnVariables, nil
				},
			)
			resp, err := svc.OpenAPIRunV1(ctx, &OpenAPIRunRequest{
				WorkflowID:      "100",
				WorkflowVersion: tc.reqVersion,
			})
			require.NoError(t, err, tc.name)
			require.NotNil(t, resp.Usage)
			assert.Equal(t, int64(30), resp.Usage.TokenCount)
		}
	})
}

func TestRefreshNodeIconURLCache_LocalDefaultIcons(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("default_icon uses local public route without calling storage", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockWF := mockWorkflow.NewMockService(ctrl)
		mockOSS := mockStorage.NewMockStorage(ctrl)
		mockey.Mock(GetWorkflowDomainSVC).Return(mockWF).Build()

		mockWF.EXPECT().ListNodeMeta(ctx, nil).Return(map[string][]*wfEntity.NodeTypeMeta{
			"basic": {
				{ID: 1, Name: "Start", IconURI: "default_icon/workflow_icon/icon-start.jpg"},
				{ID: 3, Name: "LLM", IconURI: "custom/my-llm.png"},
			},
		}, nil, nil)
		mockOSS.EXPECT().GetObjectUrl(gomock.Any(), "custom/my-llm.png", gomock.Any()).Return("https://signed/my-llm.png", nil)

		appSvc := &ApplicationService{TosClient: mockOSS}
		require.NoError(t, appSvc.refreshNodeIconURLCache(ctx))

		nodeIconURLCacheMu.Lock()
		defer nodeIconURLCacheMu.Unlock()
		assert.Equal(t, "/api/default_icon/workflow_icon/icon-start.jpg", nodeIconURLCache[string(wfEntity.NodeTypeEntry)])
		assert.Equal(t, "https://signed/my-llm.png", nodeIconURLCache[string(wfEntity.NodeTypeLLM)])
	})
}
