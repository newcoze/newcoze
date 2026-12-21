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
	"context"
	"fmt"
	"os"
	"strings"

	config "github.com/newcoze/newcoze/backend/api/model/admin/config"
	"github.com/newcoze/newcoze/backend/api/model/app/developer_api"
	"github.com/newcoze/newcoze/backend/pkg/envkey"
)

func (c *ModelConfig) GetBuiltinChatModelConfig(ctx context.Context, builtinModelID int64) (*Model, error) {
	if builtinModelID > 0 {
		return c.GetModelByID(ctx, builtinModelID)
	}

	oldKnowledgeModel := getOldKnowledgeBuiltinChatModelConfig()
	if oldKnowledgeModel == nil {
		return nil, fmt.Errorf("old knowledge model conf is nil")
	}

	return oldKnowledgeModel, nil
}

func (c *ModelConfig) GetModelByEnvPrefix(_ context.Context, envPrefix string) (*Model, error) {
	if envPrefix == "" {
		return nil, fmt.Errorf("env prefix is empty")
	}
	m := getBuiltinChatModelConfigByPrefix(envPrefix)
	if m == nil {
		return nil, fmt.Errorf("builtin model conf for prefix %s is nil", envPrefix)
	}
	return m, nil
}

func getOldKnowledgeBuiltinChatModelConfig() *Model {
	return getBuiltinChatModelConfigByPrefix("")
}

func getBuiltinChatModelConfigByPrefix(envPrefix string) *Model {
	typeEnv := envPrefix + "BUILTIN_CM_TYPE"
	typeStr := strings.ToUpper(strings.TrimSpace(os.Getenv(typeEnv)))
	if typeStr == "" {
		return nil
	}

	modelClass, ok := getKnowledgeBuiltinModelClass(typeStr)
	if !ok {
		return nil
	}
	provider, ok := GetModelProvider(modelClass)
	if !ok {
		return nil
	}

	baseURLKey := fmt.Sprintf("%sBUILTIN_CM_%s_BASE_URL", envPrefix, typeStr)
	apiKeyKey := fmt.Sprintf("%sBUILTIN_CM_%s_API_KEY", envPrefix, typeStr)
	modelKey := fmt.Sprintf("%sBUILTIN_CM_%s_MODEL", envPrefix, typeStr)

	return &Model{
		Model: &config.Model{
			Provider:      provider,
			MaxTokens:     int64(envkey.GetIntD(envPrefix+"BUILTIN_CM_MAX_TOKENS", 0)),
			SkipTLSVerify: envkey.GetBoolD(envPrefix+"BUILTIN_CM_SKIP_TLS_VERIFY", false),
			Connection: &config.Connection{
				BaseConnInfo: &config.BaseConnectionInfo{
					BaseURL: envkey.GetString(baseURLKey),
					Model:   envkey.GetString(modelKey),
					APIKey:  envkey.GetString(apiKeyKey),
				},
				Gemini: &config.GeminiConnInfo{
					Backend:  envkey.GetI32D(envPrefix+"BUILTIN_CM_GEMINI_BACKEND", 1),
					Project:  envkey.GetString(envPrefix + "BUILTIN_CM_GEMINI_PROJECT"),
					Location: envkey.GetString(envPrefix + "BUILTIN_CM_GEMINI_LOCATION"),
				},
				Openai: &config.OpenAIConnInfo{
					ByAzure: envkey.GetBoolD(envPrefix+"BUILTIN_CM_OPENAI_BY_AZURE", false),
				},
			},
		},
	}
}

func getKnowledgeBuiltinModelClass(rawType string) (developer_api.ModelClass, bool) {
	switch strings.ToLower(strings.TrimSpace(rawType)) {
	case "openai":
		return developer_api.ModelClass_GPT, true
	case "ark":
		return developer_api.ModelClass_SEED, true
	case "deepseek":
		return developer_api.ModelClass_DeekSeek, true
	case "ollama":
		return developer_api.ModelClass_Llama, true
	case "qwen":
		return developer_api.ModelClass_QWen, true
	case "gemini":
		return developer_api.ModelClass_Gemini, true
	default:
		return developer_api.ModelClass_SEED, false
	}
}
