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

package llm

import (
	"context"
	"fmt"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
	"github.com/newcoze/newcoze/backend/types/errno"
)

func TestLLMConfig_AdaptAndHelpers(t *testing.T) {
	ctx := context.Background()

	// nil LLMParam rejected
	_, err := (&Config{}).Adapt(ctx, &vo.Node{
		ID:   "llm0",
		Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "LLM"}, Inputs: &vo.Inputs{}},
	})
	assert.NoError(t, err) // HEAD llm.go explicitly allows a fresh node with nil llmParam

	makeLLMParam := func(respFmt string) vo.LLMParam {
		return vo.LLMParam{
			{Name: "temperature", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "0.7"}}},
			{Name: "maxTokens", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "512"}}},
			{Name: "topP", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "0.9"}}},
			{Name: "responseFormat", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: respFmt}}},
			{Name: "modleName", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "gpt-test"}}},
			{Name: "modelType", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "1"}}},
			{Name: "prompt", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "hello {{q}}"}}},
			{Name: "systemPrompt", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "sys"}}},
			{Name: "enableChatHistory", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: true}}},
			{Name: "chatHistoryRound", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "3"}}},
			{Name: "generationDiversity", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "balance"}}},
			{Name: "unknownParam", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "x"}}},
		}
	}

	backupJSON, err := sonic.MarshalString(vo.SimpleLLMParam{
		ModelName:      "backup",
		ModelType:      2,
		Temperature:    0.2,
		MaxTokens:      128,
		TopP:           0.8,
		ResponseFormat: vo.ResponseFormatText,
		SystemPrompt:   "bsys",
	})
	require.NoError(t, err)

	cfg := &Config{}
	ns, err := cfg.Adapt(ctx, &vo.Node{
		ID: "llm1",
		Data: &vo.Data{
			Meta: &vo.NodeMetaFE{Title: "LLM1"},
			Inputs: &vo.Inputs{
				LLMParam: makeLLMParam("2"), // JSON
				LLM: &vo.LLM{
					FCParam: &vo.FCParam{},
				},
				SettingOnError: &vo.SettingOnError{
					Ext: &struct {
						BackupLLMParam string `json:"backupLLMParam,omitempty"`
					}{BackupLLMParam: backupJSON},
				},
				InputParameters: []*vo.Param{
					{
						Name: "q",
						Input: &vo.BlockInput{
							Type: vo.VariableTypeString,
							Value: &vo.BlockInputValue{
								Type: vo.BlockInputValueTypeRef,
								Content: &vo.BlockInputReference{
									Source:  vo.RefSourceTypeBlockOutput,
									BlockID: entity.EntryNodeKey,
									Name:    vo.UserInputKey,
								},
							},
						},
					},
				},
			},
			Outputs: []any{
				&vo.Variable{Name: "out", Type: vo.VariableTypeString},
				&vo.Variable{Name: "cnt", Type: vo.VariableTypeInteger},
			},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, entity.NodeTypeLLM, ns.Type)
	assert.Equal(t, FormatJSON, cfg.OutputFormat)
	assert.False(t, ns.StreamConfigs.CanGeneratesStream)
	require.NotNil(t, cfg.BackupLLMParams)
	assert.Equal(t, "backup", cfg.BackupLLMParams.ModelName)
	assert.Contains(t, cfg.AssociateStartNodeUserInputFields, "q")
	require.NotNil(t, cfg.ChatHistorySetting)
	assert.Equal(t, int64(3), cfg.ChatHistorySetting.ChatHistoryRound)

	// Text and Markdown formats allow streaming
	for _, rf := range []string{"0", "1"} {
		c2 := &Config{}
		ns2, err := c2.Adapt(ctx, &vo.Node{
			ID: "llm2",
			Data: &vo.Data{
				Meta:   &vo.NodeMetaFE{Title: "LLM2"},
				Inputs: &vo.Inputs{LLMParam: makeLLMParam(rf)},
			},
		})
		require.NoError(t, err)
		assert.True(t, ns2.StreamConfigs.CanGeneratesStream)
	}

	// Invalid response format rejected
	_, err = (&Config{}).Adapt(ctx, &vo.Node{
		ID: "llm3",
		Data: &vo.Data{
			Meta:   &vo.NodeMetaFE{Title: "LLM3"},
			Inputs: &vo.Inputs{LLMParam: makeLLMParam("99")},
		},
	})
	assert.ErrorContains(t, err, "unsupported response format")

	// llmParamsToLLMParam parse errors
	for _, name := range []string{"temperature", "maxTokens", "responseFormat", "modelType", "chatHistoryRound", "topP"} {
		_, err := llmParamsToLLMParam(vo.LLMParam{{Name: name, Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "bad"}}}})
		assert.Error(t, err, "param=%s", name)
	}
}

func TestLLM_ToCallbackOutput(t *testing.T) {
	ctx := context.Background()
	l := &LLM{outputKey: "output"}

	// nil exeCtx
	out, err := l.ToCallbackOutput(ctx, map[string]any{"output": "hello"})
	require.NoError(t, err)
	assert.Equal(t, "hello", *out.RawOutput)

	mockey.PatchConvey("with exeCtx rawOutput warning and reasoning", t, func() {
		mockey.Mock(execute.GetExeCtx).Return(&execute.Context{
			NodeCtx: &execute.NodeCtx{NodeKey: "llm1"},
		}).Build()

		c := ctxcache.Init(ctx)
		// without cached rawOutput
		res, err := l.ToCallbackOutput(c, map[string]any{"output": "direct"})
		require.NoError(t, err)
		assert.Equal(t, "direct", *res.RawOutput)

		// with cached rawOutput only
		ctxcache.Store(c, fmt.Sprintf(rawOutputKey, "llm1"), "raw-val")
		res, err = l.ToCallbackOutput(c, map[string]any{"output": "parsed"})
		require.NoError(t, err)
		assert.Equal(t, "raw-val", *res.RawOutput)
		assert.Nil(t, res.Error)

		// with cached warning and reasoning
		ctxcache.Store(c, fmt.Sprintf(warningKey, "llm1"), vo.NewWarn(errno.ErrNodeOutputParseFail))
		res, err = l.ToCallbackOutput(c, map[string]any{"output": "parsed", ReasoningOutputKey: "think"})
		require.NoError(t, err)
		assert.Equal(t, "raw-val", *res.RawOutput)
		assert.NotNil(t, res.Error)
		assert.Equal(t, "think", res.Extra[ReasoningOutputKey])
	})
}
