/*
 * Copyright 2025 coze-dev Authors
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

package modelmgr

import (
	config "github.com/newcoze/newcoze/backend/api/model/admin/config"
	"github.com/newcoze/newcoze/backend/api/model/app/developer_api"
)

func getModelProviderList() []*config.ModelProvider {
	return []*config.ModelProvider{
		{
			Name: &config.I18nText{
				ZhCn: "OpenAI 兼容",
				EnUs: "OpenAI Compatible",
			},
			IconURI: "default_icon/openai_v2.png",
			Description: &config.I18nText{
				ZhCn: "OpenAI Chat Completions 兼容协议（支持 OpenAI、Azure、DeepSeek、通义千问、火山方舟、OpenRouter、vLLM 等）",
				EnUs: "OpenAI Chat Completions compatible protocol",
			},
			ModelClass: developer_api.ModelClass_GPT,
		},
		{
			Name: &config.I18nText{
				ZhCn: "Anthropic (Claude)",
				EnUs: "Anthropic (Claude)",
			},
			IconURI: "default_icon/claude_v2.png",
			Description: &config.I18nText{
				ZhCn: "Anthropic Messages 协议（Claude 系列及兼容中转服务）",
				EnUs: "Anthropic Messages protocol",
			},
			ModelClass: developer_api.ModelClass_Claude,
		},
		{
			Name: &config.I18nText{
				ZhCn: "Google Gemini",
				EnUs: "Google Gemini",
			},
			IconURI: "default_icon/gemini_v2.png",
			Description: &config.I18nText{
				ZhCn: "Google Gemini 原生协议（支持 Google AI Studio 与 Vertex AI）",
				EnUs: "Google Gemini native protocol",
			},
			ModelClass: developer_api.ModelClass_Gemini,
		},
	}
}

func SupportProtocol(class developer_api.ModelClass) bool {
	_, ok := GetModelProvider(class)

	return ok
}

func GetModelProvider(class developer_api.ModelClass) (*config.ModelProvider, bool) {
	modelProviders := getModelProviderList()
	for _, modelProvider := range modelProviders {
		if modelProvider.ModelClass == class {
			return modelProvider, true
		}
	}

	return nil, false
}
