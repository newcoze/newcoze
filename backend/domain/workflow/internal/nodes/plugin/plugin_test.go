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
	"errors"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/compose"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	crossplugin "github.com/newcoze/newcoze/backend/crossdomain/plugin"
	"github.com/newcoze/newcoze/backend/crossdomain/plugin/consts"
	"github.com/newcoze/newcoze/backend/crossdomain/plugin/model"
	"github.com/newcoze/newcoze/backend/crossdomain/plugin/pluginmock"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func TestPlugin_AdaptBuildAndInvoke(t *testing.T) {
	ctx := context.Background()

	cfg := &Config{}
	n := &vo.Node{
		ID: "pl1",
		Data: &vo.Data{
			Meta: &vo.NodeMetaFE{Title: "Plugin"},
			Inputs: &vo.Inputs{
				PluginAPIParam: &vo.PluginAPIParam{
					APIParams: []*vo.Param{
						{Name: "pluginID", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "10"}}},
						{Name: "apiID", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "20"}}},
						{Name: "pluginVersion", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "v1"}}},
					},
				},
			},
			Outputs: []any{&vo.Variable{Name: "out", Type: vo.VariableTypeString}},
		},
	}
	ns, err := cfg.Adapt(ctx, n)
	require.NoError(t, err)
	assert.Equal(t, entity.NodeTypePlugin, ns.Type)
	assert.Equal(t, int64(10), cfg.PluginID)
	assert.Equal(t, int64(20), cfg.ToolID)
	assert.Equal(t, "v1", cfg.PluginVersion)

	built, err := cfg.Build(ctx, ns)
	require.NoError(t, err)
	p := built.(*Plugin)

	// Missing params and invalid pluginID errors
	nNil := &vo.Node{ID: "pl0", Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "Nil"}, Inputs: &vo.Inputs{}}}
	_, err = (&Config{}).Adapt(ctx, nNil)
	assert.Error(t, err)

	nBad := &vo.Node{ID: "pl2", Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "Bad"}, Inputs: &vo.Inputs{PluginAPIParam: &vo.PluginAPIParam{}}}}
	_, err = (&Config{}).Adapt(ctx, nBad)
	assert.Error(t, err)

	nBadID := &vo.Node{
		ID: "pl3",
		Data: &vo.Data{
			Meta: &vo.NodeMetaFE{Title: "BadID"},
			Inputs: &vo.Inputs{
				PluginAPIParam: &vo.PluginAPIParam{
					APIParams: []*vo.Param{
						{Name: "pluginID", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "not-a-number"}}},
						{Name: "apiID", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "20"}}},
						{Name: "pluginVersion", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "v1"}}},
					},
				},
			},
		},
	}
	_, err = (&Config{}).Adapt(ctx, nBadID)
	assert.Error(t, err)

	mockey.PatchConvey("Plugin Invoke and ExecutePlugin paths", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockPlugin := pluginmock.NewMockPluginService(ctrl)
		mockey.Mock(crossplugin.DefaultSVC).Return(mockPlugin).Build()
		mockey.Mock(execute.GetExeCtx).Return(&execute.Context{
			RootCtx: execute.RootCtx{
				ExeCfg: workflowModel.ExecuteConfig{
					Operator:       7,
					AppID:          ptr.Of(int64(99)),
					ConversationID: ptr.Of(int64(88)),
					ConnectorID:    5,
				},
			},
		}).Build()

		mockPlugin.EXPECT().ExecuteTool(ctx, gomock.Any(), gomock.Any()).Return(&model.ExecuteToolResponse{
			TrimmedResp: `{"out":"hello"}`,
		}, nil)
		res, err := p.Invoke(ctx, map[string]any{"q": "hi"})
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"out": "hello"}, res)

		// OAuth interrupt mapped to ErrAuthorizationRequired
		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		mockey.Mock(workflow.GetRepository).Return(mockRepo).Build()
		mockRepo.EXPECT().GenID(ctx).Return(int64(555), nil)
		mockPlugin.EXPECT().ExecuteTool(ctx, gomock.Any(), gomock.Any()).Return(nil,
			compose.NewInterruptAndRerunErr(&model.ToolInterruptEvent{
				Event:         consts.InterruptEventTypeOfToolNeedOAuth,
				ToolNeedOAuth: &model.ToolNeedOAuthInterruptEvent{Message: "need auth"},
			}),
		)
		_, err = ExecutePlugin(ctx, map[string]any{}, &vo.PluginEntity{PluginID: 10}, 20, workflowModel.ExecuteConfig{
			ConnectorUID: "u1",
			AgentID:      ptr.Of(int64(12)),
		})
		assert.ErrorContains(t, err, "need auth")

		// Non-interrupt error passthrough
		mockPlugin.EXPECT().ExecuteTool(ctx, gomock.Any(), gomock.Any()).Return(nil, errors.New("tool err"))
		_, err = ExecutePlugin(ctx, map[string]any{}, &vo.PluginEntity{PluginID: 10}, 20, workflowModel.ExecuteConfig{})
		assert.ErrorContains(t, err, "tool err")
	})
}
