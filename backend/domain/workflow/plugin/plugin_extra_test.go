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

package plugin

import (
	"context"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/compose"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/newcoze/newcoze/backend/api/model/app/bot_common"
	"github.com/newcoze/newcoze/backend/api/model/plugin_develop/common"
	workflow3 "github.com/newcoze/newcoze/backend/api/model/workflow"
	crossplugin "github.com/newcoze/newcoze/backend/crossdomain/plugin"
	"github.com/newcoze/newcoze/backend/crossdomain/plugin/consts"
	"github.com/newcoze/newcoze/backend/crossdomain/plugin/model"
	"github.com/newcoze/newcoze/backend/crossdomain/plugin/pluginmock"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	pluginEntity "github.com/newcoze/newcoze/backend/domain/plugin/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	mockStorage "github.com/newcoze/newcoze/backend/internal/mock/infra/storage"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func testToolInfo(id, pluginID int64) *pluginEntity.ToolInfo {
	return &pluginEntity.ToolInfo{
		ID:       id,
		PluginID: pluginID,
		Operation: model.NewOpenapi3Operation(&openapi3.Operation{
			OperationID: "op_test",
			Summary:     "summary",
			Parameters: openapi3.Parameters{
				{
					Value: &openapi3.Parameter{
						Name:     "q",
						In:       openapi3.ParameterInQuery,
						Required: true,
						Schema:   openapi3.NewSchemaRef("", openapi3.NewStringSchema()),
					},
				},
			},
			Responses: openapi3.NewResponses(openapi3.WithStatus(200, &openapi3.ResponseRef{
				Value: openapi3.NewResponse().
					WithDescription("ok").
					WithJSONSchema(openapi3.NewObjectSchema().WithProperty("res", openapi3.NewStringSchema())),
			})),
		}),
	}
}

func TestToPluginCommonAPIParameter(t *testing.T) {
	assert.Nil(t, toPluginCommonAPIParameter(nil))

	subType := workflow3.ParameterType_String
	defSrc := workflow3.DefaultParamSource_Input
	assist := workflow3.AssistParameterType_DEFAULT
	out := toPluginCommonAPIParameter(&workflow3.APIParameter{
		Name:               "arr",
		Type:               workflow3.ParameterType_Array,
		SubType:            &subType,
		DefaultParamSource: &defSrc,
		AssistType:         &assist,
		SubParameters: []*workflow3.APIParameter{
			{Name: "item", Type: workflow3.ParameterType_String},
		},
	})
	require.NotNil(t, out)
	assert.Equal(t, common.ParameterType_Array, out.Type)
	assert.Equal(t, common.ParameterType_String, *out.SubType)
	assert.Equal(t, common.DefaultParamSource_Input, *out.DefaultParamSource)
	assert.Equal(t, common.AssistParameterType_DEFAULT, *out.AssistType)
	require.Len(t, out.SubParameters, 1)
	assert.Equal(t, "item", out.SubParameters[0].Name)
}

func TestGetPluginToolsInfo_AndInvokable(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("draft, online, version, saas, and invokable tool paths", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockPlugin := pluginmock.NewMockPluginService(ctrl)
		mockOSS := mockStorage.NewMockStorage(ctrl)
		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		mockey.Mock(crossplugin.DefaultSVC).Return(mockPlugin).Build()
		mockey.Mock(workflow.GetRepository).Return(mockRepo).Build()

		prevOSS := oss
		SetOSS(mockOSS)
		defer SetOSS(prevOSS)

		pInfo := &model.PluginInfo{
			ID:      10,
			SpaceID: 1,
			Version: ptr.Of("v1"),
			IconURI: ptr.Of("icon.png"),
			IconURL: ptr.Of("https://cdn/icon.png"),
			Manifest: &model.PluginManifest{
				NameForHuman:        "MyPlugin",
				DescriptionForHuman: "desc",
			},
		}
		tlInfo := testToolInfo(20, 10)

		// Draft path
		mockPlugin.EXPECT().MGetDraftPlugins(ctx, []int64{10}).Return([]*model.PluginInfo{pInfo}, nil)
		mockPlugin.EXPECT().MGetDraftTools(ctx, []int64{20}).Return([]*pluginEntity.ToolInfo{tlInfo}, nil)
		mockOSS.EXPECT().GetObjectUrl(ctx, "icon.png").Return("https://signed/icon.png", nil)

		resp, err := GetPluginToolsInfo(ctx, &ToolsInfoRequest{
			PluginEntity: vo.PluginEntity{PluginID: 10},
			ToolIDs:      []int64{20},
			IsDraft:      true,
		})
		require.NoError(t, err)
		assert.Equal(t, "https://signed/icon.png", resp.IconURL)
		assert.Equal(t, "op_test", resp.ToolInfoList[20].ToolName)

		// Online path when OSS is nil fails
		SetOSS(nil)
		mockPlugin.EXPECT().MGetOnlinePlugins(ctx, []int64{10}).Return([]*model.PluginInfo{pInfo}, nil)
		mockPlugin.EXPECT().MGetOnlineTools(ctx, []int64{20}).Return([]*pluginEntity.ToolInfo{tlInfo}, nil)
		_, err = GetPluginToolsInfo(ctx, &ToolsInfoRequest{
			PluginEntity: vo.PluginEntity{PluginID: 10},
			ToolIDs:      []int64{20},
		})
		assert.Error(t, err)
		SetOSS(mockOSS)

		// Version path with latest version lookup
		mockPlugin.EXPECT().MGetVersionPlugins(ctx, gomock.Any()).Return([]*model.PluginInfo{pInfo}, nil)
		mockPlugin.EXPECT().MGetOnlinePlugins(ctx, []int64{10}).Return([]*model.PluginInfo{{ID: 10, Version: ptr.Of("v2")}}, nil)
		mockPlugin.EXPECT().MGetVersionTools(ctx, gomock.Any()).Return([]*pluginEntity.ToolInfo{tlInfo}, nil)
		mockOSS.EXPECT().GetObjectUrl(ctx, "icon.png").Return("https://signed/icon.png", nil)
		resp, err = GetPluginToolsInfo(ctx, &ToolsInfoRequest{
			PluginEntity: vo.PluginEntity{PluginID: 10, PluginVersion: ptr.Of("v1")},
			ToolIDs:      []int64{20},
		})
		require.NoError(t, err)
		require.NotNil(t, resp.LatestVersion)
		assert.Equal(t, "v2", *resp.LatestVersion)

		// Plugin not found
		mockPlugin.EXPECT().MGetDraftPlugins(ctx, []int64{99}).Return(nil, nil)
		_, err = GetPluginToolsInfo(ctx, &ToolsInfoRequest{
			PluginEntity: vo.PluginEntity{PluginID: 99},
			ToolIDs:      []int64{20},
			IsDraft:      true,
		})
		assert.Error(t, err)

		// SaaS plugin path (empty tools error + success)
		mockPlugin.EXPECT().BatchGetSaasPluginToolsInfo(ctx, []int64{10}).Return(nil, nil, nil)
		_, err = GetPluginToolsInfo(ctx, &ToolsInfoRequest{
			PluginEntity: vo.PluginEntity{PluginID: 10, PluginFrom: ptr.Of(bot_common.PluginFrom_FromSaas)},
			ToolIDs:      []int64{20},
		})
		assert.Error(t, err)

		mockPlugin.EXPECT().BatchGetSaasPluginToolsInfo(ctx, []int64{10}).Return(
			map[int64][]*pluginEntity.ToolInfo{10: {tlInfo}},
			map[int64]*model.PluginInfo{10: pInfo},
			nil,
		)
		resp, err = GetPluginToolsInfo(ctx, &ToolsInfoRequest{
			PluginEntity: vo.PluginEntity{PluginID: 10, PluginFrom: ptr.Of(bot_common.PluginFrom_FromSaas)},
			ToolIDs:      []int64{20},
		})
		require.NoError(t, err)
		assert.Equal(t, "https://cdn/icon.png", resp.IconURL)

		// GetPluginInvokableTools + Info + PluginInvoke
		mockPlugin.EXPECT().MGetDraftPlugins(ctx, []int64{10}).Return([]*model.PluginInfo{pInfo}, nil)
		mockPlugin.EXPECT().MGetDraftTools(ctx, []int64{20}).Return([]*pluginEntity.ToolInfo{tlInfo}, nil)
		tools, err := GetPluginInvokableTools(ctx, &ToolsInvokableRequest{
			PluginEntity:       vo.PluginEntity{PluginID: 10},
			IsDraft:            true,
			ToolsInvokableInfo: map[int64]*ToolsInvokableInfo{20: {}},
		})
		require.NoError(t, err)
		require.Contains(t, tools, int64(20))

		info, err := tools[20].Info(ctx)
		require.NoError(t, err)
		assert.Equal(t, "op_test", info.Name)

		// Normal invoke
		mockPlugin.EXPECT().ExecuteTool(ctx, gomock.Any(), gomock.Any()).Return(&model.ExecuteToolResponse{TrimmedResp: `{"res":1}`}, nil)
		out, err := tools[20].PluginInvoke(ctx, `{"q":"hi"}`, workflowModel.ExecuteConfig{Operator: 7})
		require.NoError(t, err)
		assert.Equal(t, `{"res":1}`, out)

		// OAuth interrupt converted to ErrAuthorizationRequired
		mockPlugin.EXPECT().ExecuteTool(ctx, gomock.Any(), gomock.Any()).Return(nil, compose.NewInterruptAndRerunErr(&model.ToolInterruptEvent{
			Event:                  consts.InterruptEventTypeOfToolNeedOAuth,
			ToolNeedOAuth:          &model.ToolNeedOAuthInterruptEvent{Message: "https://oauth"},
		}))
		mockRepo.EXPECT().GenID(ctx).Return(int64(500), nil)
		_, err = tools[20].PluginInvoke(ctx, `{"q":"hi"}`, workflowModel.ExecuteConfig{Operator: 7})
		assert.ErrorContains(t, err, "https://oauth")

		// Unsupported interrupt event
		mockPlugin.EXPECT().ExecuteTool(ctx, gomock.Any(), gomock.Any()).Return(nil, compose.NewInterruptAndRerunErr(&model.ToolInterruptEvent{
			Event: "unknown",
		}))
		_, err = tools[20].PluginInvoke(ctx, `{"q":"hi"}`, workflowModel.ExecuteConfig{Operator: 7})
		assert.ErrorContains(t, err, "unsupported interrupt event")

		// Unexpected interrupt extra type
		mockPlugin.EXPECT().ExecuteTool(ctx, gomock.Any(), gomock.Any()).Return(nil, compose.NewInterruptAndRerunErr("weird"))
		_, err = tools[20].PluginInvoke(ctx, `{"q":"hi"}`, workflowModel.ExecuteConfig{Operator: 7})
		assert.ErrorContains(t, err, "expects ToolInterruptEvent")
	})
}
