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

package intentdetector

import (
	"context"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/bizpkg/llm/modelbuilder"
	crossmessage "github.com/newcoze/newcoze/backend/crossdomain/message"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	schema2 "github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/internal/testutil"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func TestIntentDetector_ParseBranchPortsAndInvoke(t *testing.T) {
	ctx := context.Background()

	t.Run("parseToNodeOut fast and standard mode", func(t *testing.T) {
		fast := &IntentDetector{isFastMode: true}
		out, err := fast.parseToNodeOut("2")
		require.NoError(t, err)
		assert.Equal(t, int64(2), out[classificationID])
		_, err = fast.parseToNodeOut("")
		assert.Error(t, err)
		_, err = fast.parseToNodeOut("not-num")
		assert.Error(t, err)

		std := &IntentDetector{}
		out, err = std.parseToNodeOut("prefix {\"classificationId\":1,\"reason\":\"ok\"} suffix")
		require.NoError(t, err)
		assert.Equal(t, int64(1), out[classificationID])
		_, err = std.parseToNodeOut("no braces")
		assert.Error(t, err)
	})

	t.Run("BuildBranch ExpectPorts ChatHistory helpers", func(t *testing.T) {
		cfg := &Config{
			Intents:            []string{"sales", "support"},
			ChatHistorySetting: &vo.ChatHistorySetting{EnableChatHistory: true, ChatHistoryRound: 3},
		}
		assert.True(t, cfg.ChatHistoryEnabled())
		assert.Equal(t, int64(3), cfg.ChatHistoryRounds())

		n := &vo.Node{Data: &vo.Data{Inputs: &vo.Inputs{IntentDetector: &vo.IntentDetector{Intents: []*vo.Intent{{Name: "a"}, {Name: "b"}}}}}}
		assert.Equal(t, []string{schema2.PortDefault, "branch_0", "branch_1"}, cfg.ExpectPorts(ctx, n))

		bf, has := cfg.BuildBranch(ctx)
		assert.True(t, has)
		idx, isDef, err := bf(ctx, map[string]any{classificationID: int64(0)})
		require.NoError(t, err)
		assert.Equal(t, int64(-1), idx)
		assert.True(t, isDef)

		idx, isDef, err = bf(ctx, map[string]any{classificationID: int64(2)})
		require.NoError(t, err)
		assert.Equal(t, int64(1), idx)
		assert.False(t, isDef)

		_, _, err = bf(ctx, map[string]any{classificationID: "wrong"})
		assert.Error(t, err)
	})

	t.Run("Build Invoke and ToCallbackInput", func(t *testing.T) {
		mockey.PatchConvey("build and invoke intent detector", t, func() {
			_, err := (&Config{}).Build(ctx, &schema2.NodeSchema{})
			assert.ErrorContains(t, err, "chat model is required")
			_, err = (&Config{LLMParams: &vo.LLMParams{ModelType: 1}}).Build(ctx, &schema2.NodeSchema{})
			assert.ErrorContains(t, err, "intents is required")

			mockey.Mock(modelbuilder.BuildModelByID).Return(&testutil.UTChatModel{
				InvokeResultProvider: func(_ int, _ []*schema.Message) (*schema.Message, error) {
					return &schema.Message{Content: "1"}, nil
				},
			}, nil, nil).Build()

			cfg := &Config{
				IsFastMode:         true,
				Intents:            []string{"greet"},
				LLMParams:          &vo.LLMParams{ModelType: 1},
				ChatHistorySetting: &vo.ChatHistorySetting{EnableChatHistory: true, ChatHistoryRound: 2},
			}
			built, err := cfg.Build(ctx, &schema2.NodeSchema{})
			require.NoError(t, err)
			id := built.(*IntentDetector)

			mockey.Mock(execute.GetExeCtx).Return(&execute.Context{
				RootCtx: execute.RootCtx{
					ExeCfg: workflowModel.ExecuteConfig{
						SectionID: ptr.Of(int64(1)),
						ConversationHistory: []*crossmessage.WfMessage{
							{Role: schema.User, Text: ptr.Of("hi"), SectionID: 1},
						},
						ConversationHistorySchemaMessages: []*schema.Message{schema.UserMessage("hi")},
					},
				},
			}).Build()

			c := ctxcache.Init(ctx)
			cb, err := id.ToCallbackInput(c, map[string]any{"query": "hello"})
			require.NoError(t, err)
			assert.Len(t, cb.Input["chatHistory"], 1)

			out, err := id.Invoke(c, map[string]any{"query": "hello"})
			require.NoError(t, err)
			assert.Equal(t, int64(1), out[classificationID])

			_, err = id.Invoke(c, map[string]any{})
			assert.Error(t, err)
		})
	})
}
