/*
 * Copyright 2025 coze-dev Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 *  Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * This file has been modified by newcoze Authors ("newcoze Modifications").
 * All newcoze Modifications are Copyright 2026 newcoze Authors.
 */
package modelbuilder

import (
	"context"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/cloudwego/eino-ext/components/model/claude"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

const (
	defaultClaudeMaxTokens       = 4096
	minClaudeThinkingBudget      = 1024
	maxDefaultClaudeThinkBudget  = 16384
)

type claudeModelBuilder struct {
	cfg *config.Model
}

func newClaudeModelBuilder(cfg *config.Model) Service {
	return &claudeModelBuilder{
		cfg: cfg,
	}
}

func (c *claudeModelBuilder) getDefaultClaudeConfig() *claude.Config {
	return &claude.Config{
		MaxTokens: defaultClaudeMaxTokens,
	}
}

func claudeEnabledThinkingConfig(conf *claude.Config) *anthropic.ThinkingConfigParamUnion {
	if conf.MaxTokens <= minClaudeThinkingBudget {
		conf.MaxTokens = defaultClaudeMaxTokens
	}
	budget := conf.MaxTokens / 2
	if budget < minClaudeThinkingBudget {
		budget = minClaudeThinkingBudget
	}
	if budget > maxDefaultClaudeThinkBudget {
		budget = maxDefaultClaudeThinkBudget
	}
	if budget >= conf.MaxTokens {
		budget = conf.MaxTokens - 1
	}
	// Anthropic API rejects custom temperature/top_k when extended thinking is enabled.
	conf.Temperature = nil
	conf.TopK = nil
	tc := anthropic.ThinkingConfigParamOfEnabled(int64(budget))
	return &tc
}

func (c *claudeModelBuilder) applyParamsToChatModelConfig(conf *claude.Config, params *LLMParams) {
	if params == nil {
		return
	}

	conf.TopP = params.TopP
	conf.TopK = params.TopK

	if params.Temperature != nil {
		conf.Temperature = ptr.Of(*params.Temperature)
	}

	if params.MaxTokens != 0 {
		conf.MaxTokens = params.MaxTokens
	}

	if params.EnableThinking != nil {
		if *params.EnableThinking {
			conf.ThinkingConfig = claudeEnabledThinkingConfig(conf)
		} else {
			conf.ThinkingConfig = nil
		}
	}
}

func (c *claudeModelBuilder) Build(ctx context.Context, params *LLMParams) (ToolCallingChatModel, error) {
	base := c.cfg.Connection.BaseConnInfo

	conf := c.getDefaultClaudeConfig()
	conf.APIKey = base.APIKey
	conf.Model = base.Model
	if base.BaseURL != "" {
		conf.BaseURL = &base.BaseURL
	}

	conf.HTTPClient = newModelHTTPClient(c.cfg)
	c.applyParamsToChatModelConfig(conf, applyModelDefaultMaxTokens(c.cfg, params))

	// Apply model-level thinking policy only when request params did not explicitly override it.
	if params == nil || params.EnableThinking == nil {
		switch base.ThinkingType {
		case config.ThinkingType_Enable:
			conf.ThinkingConfig = claudeEnabledThinkingConfig(conf)
		case config.ThinkingType_Disable:
			disabled := anthropic.NewThinkingConfigDisabledParam()
			conf.ThinkingConfig = &anthropic.ThinkingConfigParamUnion{
				OfDisabled: &disabled,
			}
		case config.ThinkingType_Auto:
			adaptive := anthropic.ThinkingConfigAdaptiveParam{}
			conf.ThinkingConfig = &anthropic.ThinkingConfigParamUnion{
				OfAdaptive: &adaptive,
			}
		}
	}

	return claude.NewChatModel(ctx, conf)
}
