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

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/newcoze/newcoze/backend/api/model/workflow"
	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	"github.com/newcoze/newcoze/backend/bizpkg/debugutil"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	authEntity "github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	wfEntity "github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	mockStorage "github.com/newcoze/newcoze/backend/internal/mock/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func TestOpenAPIChatFlowValidation(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("OpenAPIChatFlowRun validation errors", t, func() {
		svc := &ApplicationService{}

		_, err := svc.OpenAPIChatFlowRun(ctx, &workflow.ChatFlowRunRequest{})
		assert.ErrorContains(t, err, "additional_messages")

		_, err = svc.OpenAPIChatFlowRun(ctx, &workflow.ChatFlowRunRequest{
			AdditionalMessages: []*workflow.EnterMessage{{Role: "assistant", Content: "hi"}},
		})
		assert.ErrorContains(t, err, "must be user")

		_, err = svc.OpenAPIChatFlowRun(ctx, &workflow.ChatFlowRunRequest{
			WorkflowID:         "10",
			Parameters:         ptr.Of("{invalid"),
			AdditionalMessages: []*workflow.EnterMessage{{Role: "user", Content: "hi"}},
		})
		assert.Error(t, err)

		mockey.Mock(ctxutil.GetApiAuthFromCtx).Return(nil).Build()
		_, err = svc.OpenAPIChatFlowRun(ctx, &workflow.ChatFlowRunRequest{
			WorkflowID:         "10",
			AdditionalMessages: []*workflow.EnterMessage{{Role: "user", Content: "hi"}},
		})
		assert.Error(t, err)
	})
}

func TestOpenAPIRunAndStreamRunVersion(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("OpenAPIStreamRun and OpenAPIRun honor version field", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockWF := mockWorkflow.NewMockService(ctrl)
		mockey.Mock(GetWorkflowDomainSVC).Return(mockWF).Build()
		mockey.Mock(debugutil.GetWorkflowDebugURL).Return("https://example.com/debug").Build()
		mockey.Mock(ctxutil.GetApiAuthFromCtx).Return(&authEntity.ApiKey{
			ID:      77,
			SpaceID: 1,
		}).Build()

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
			reqVersion  *string
			wantLocator workflowModel.Locator
			wantVersion string
		}{
			{
				name:        "explicit version",
				reqVersion:  ptr.Of(" v1.0.0 "),
				wantLocator: workflowModel.FromSpecificVersion,
				wantVersion: "v1.0.0",
			},
			{
				name:        "omitted version falls back to latest",
				reqVersion:  nil,
				wantLocator: workflowModel.FromLatestVersion,
				wantVersion: "v2.0.0",
			},
			{
				name:        "blank version falls back to latest",
				reqVersion:  ptr.Of("  "),
				wantLocator: workflowModel.FromLatestVersion,
				wantVersion: "v2.0.0",
			},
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
			sr, err := svc.OpenAPIStreamRun(ctx, &workflow.OpenAPIRunFlowRequest{
				WorkflowID: "100",
				Version:    tc.reqVersion,
			})
			require.NoError(t, err, tc.name)
			sr.Close()

			mockWF.EXPECT().Get(ctx, &vo.GetPolicy{ID: 100, MetaOnly: true}).Return(meta, nil)
			mockWF.EXPECT().SyncExecute(ctx, gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, cfg workflowModel.ExecuteConfig, _ map[string]any) (*wfEntity.WorkflowExecution, vo.TerminatePlan, error) {
					assert.Equal(t, tc.wantLocator, cfg.From, tc.name)
					assert.Equal(t, tc.wantVersion, cfg.Version, tc.name)
					return &wfEntity.WorkflowExecution{ID: 1, Status: wfEntity.WorkflowSuccess, TokenInfo: &wfEntity.TokenUsage{}}, vo.ReturnVariables, nil
				},
			)
			resp, err := svc.OpenAPIRun(ctx, &workflow.OpenAPIRunFlowRequest{
				WorkflowID: "100",
				Version:    tc.reqVersion,
			})
			require.NoError(t, err, tc.name)
			require.NotNil(t, resp)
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
