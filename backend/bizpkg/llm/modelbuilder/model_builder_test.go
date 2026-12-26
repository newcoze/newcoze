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

package modelbuilder

import (
	"testing"

	"github.com/cloudwego/eino-ext/components/model/claude"
	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
	"github.com/newcoze/newcoze/backend/api/model/app/developer_api"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func TestSupportProtocol_OnlyThreeStandardProtocols(t *testing.T) {
	assert.True(t, SupportProtocol(developer_api.ModelClass_GPT))
	assert.True(t, SupportProtocol(developer_api.ModelClass_Claude))
	assert.True(t, SupportProtocol(developer_api.ModelClass_Gemini))

	for _, removed := range []developer_api.ModelClass{
		developer_api.ModelClass_SEED,
		developer_api.ModelClass_DeekSeek,
		developer_api.ModelClass_QWen,
		developer_api.ModelClass_Llama,
	} {
		assert.False(t, SupportProtocol(removed), "legacy model class %v should not be supported", removed)
		_, err := NewModelBuilder(removed, &config.Model{
			Connection: &config.Connection{
				BaseConnInfo: &config.BaseConnectionInfo{Model: "test"},
			},
		})
		assert.Error(t, err, "legacy model class %v should fail NewModelBuilder", removed)
	}
}

func TestOpenAIBuilder_ThinkingAndParams(t *testing.T) {
	b := &openaiModelBuilder{cfg: &config.Model{}}
	conf := b.getDefaultConfig()

	b.applyParamsToOpenaiConfig(conf, &LLMParams{
		EnableThinking: ptr.Of(true),
		MaxTokens:      8192,
	})
	assert.Equal(t, openai.ReasoningEffortLevelMedium, conf.ReasoningEffort)
	require.NotNil(t, conf.MaxCompletionTokens)
	assert.Equal(t, 8192, *conf.MaxCompletionTokens)

	b.applyParamsToOpenaiConfig(conf, &LLMParams{
		EnableThinking: ptr.Of(false),
	})
	assert.Equal(t, openai.ReasoningEffortLevel(""), conf.ReasoningEffort)
}

func TestClaudeBuilder_ThinkingBudgetAndTemperatureConstraint(t *testing.T) {
	b := &claudeModelBuilder{cfg: &config.Model{}}
	conf := b.getDefaultClaudeConfig()
	assert.Equal(t, defaultClaudeMaxTokens, conf.MaxTokens)

	temp := float32(0.7)
	topK := int32(40)
	b.applyParamsToChatModelConfig(conf, &LLMParams{
		Temperature:    &temp,
		TopK:           &topK,
		MaxTokens:      8192,
		EnableThinking: ptr.Of(true),
	})
	require.NotNil(t, conf.ThinkingConfig)
	require.NotNil(t, conf.ThinkingConfig.OfEnabled)
	assert.Equal(t, int64(4096), conf.ThinkingConfig.OfEnabled.BudgetTokens)
	assert.Nil(t, conf.Temperature, "Anthropic rejects temperature when extended thinking is enabled")
	assert.Nil(t, conf.TopK, "Anthropic rejects top_k when extended thinking is enabled")

	// Small max_tokens is bumped safely above minimum thinking budget.
	smallConf := &claude.Config{MaxTokens: 512}
	tc := claudeEnabledThinkingConfig(smallConf)
	require.NotNil(t, tc.OfEnabled)
	assert.Greater(t, smallConf.MaxTokens, int(tc.OfEnabled.BudgetTokens))
	assert.GreaterOrEqual(t, tc.OfEnabled.BudgetTokens, int64(minClaudeThinkingBudget))
}
