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
	"errors"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/newcoze/newcoze/backend/api/model/resource/common"
	"github.com/newcoze/newcoze/backend/api/model/workflow"
	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	"github.com/newcoze/newcoze/backend/bizpkg/debugutil"
	"github.com/newcoze/newcoze/backend/crossdomain/permission/permissionmock"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	authEntity "github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	"github.com/newcoze/newcoze/backend/domain/permission"
	search "github.com/newcoze/newcoze/backend/domain/search/entity"
	wfEntity "github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	mockStorage "github.com/newcoze/newcoze/backend/internal/mock/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

type fakeResourceEventBus struct {
	events []*search.ResourceDomainEvent
	err    error
}

func (f *fakeResourceEventBus) PublishResources(_ context.Context, event *search.ResourceDomainEvent) error {
	f.events = append(f.events, event)
	return f.err
}

func TestPublishWorkflowResource(t *testing.T) {
	ctx := context.Background()
	bus := &fakeResourceEventBus{}
	prev := eventBus
	setEventBus(bus)
	defer setEventBus(prev)

	mode := int32(1)
	require.NoError(t, PublishWorkflowResource(ctx, 42, &mode, search.Created, nil))
	require.Len(t, bus.events, 1)
	assert.Equal(t, common.ResType_Workflow, bus.events[0].Resource.ResType)
	assert.Equal(t, int64(42), bus.events[0].Resource.ResID)
	assert.Equal(t, &mode, bus.events[0].Resource.ResSubType)

	doc := &search.ResourceDocument{UpdateTimeMS: ptr.Of(int64(1234))}
	require.NoError(t, PublishWorkflowResource(ctx, 43, nil, search.Updated, doc))
	assert.Equal(t, int64(1234), *bus.events[1].Resource.UpdateTimeMS)

	bus.err = errors.New("publish err")
	assert.ErrorContains(t, PublishWorkflowResource(ctx, 44, nil, search.Deleted, doc), "publish err")
}

func TestCheckPermissionAndOpenAPIChatFlowValidation(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("checkPermission allow deny and err", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockPerm := permissionmock.NewMockPermission(ctrl)
		mockey.Mock(permission.DefaultSVC).Return(mockPerm).Build()

		mockPerm.EXPECT().CheckAuthz(ctx, gomock.Any()).Return(&permission.CheckAuthzResult{Decision: permission.Allow}, nil)
		require.NoError(t, checkPermission(ctx, 1, 10, ptr.Of(int64(20)), ptr.Of(int64(30))))

		mockPerm.EXPECT().CheckAuthz(ctx, gomock.Any()).Return(&permission.CheckAuthzResult{Decision: permission.Deny}, nil)
		assert.Error(t, checkPermission(ctx, 1, 10, nil, nil))

		mockPerm.EXPECT().CheckAuthz(ctx, gomock.Any()).Return(nil, errors.New("authz down"))
		assert.ErrorContains(t, checkPermission(ctx, 1, 10, nil, nil), "authz down")
	})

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
		mockey.Mock(checkUserSpace).Return(nil).Build()
		mockey.Mock(debugutil.GetWorkflowDebugURL).Return("https://example.com/debug").Build()
		mockey.Mock(ctxutil.GetApiAuthFromCtx).Return(&authEntity.ApiKey{
			UserID:      9,
			ConnectorID: 1024,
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
