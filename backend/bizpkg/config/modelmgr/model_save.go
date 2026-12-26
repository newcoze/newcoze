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
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
	"github.com/newcoze/newcoze/backend/api/model/app/developer_api"
	"github.com/newcoze/newcoze/backend/bizpkg/config/modelmgr/internal/model"
	"github.com/newcoze/newcoze/backend/bizpkg/config/modelmgr/internal/query"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
)

func (c *ModelConfig) CreateModel(ctx context.Context, modelClass developer_api.ModelClass, modelShowName string, conn *config.Connection, extra *ModelExtra) (int64, error) {
	id, err := c.createModel(ctx, nil, modelClass, modelShowName, conn, extra)
	if err != nil {
		return 0, err
	}

	err = c.SetDoNotUseOldModelConf(ctx)
	if err != nil {
		return 0, fmt.Errorf("set do not use old model failed, err: %w", err)
	}

	return id, nil
}

func (c *ModelConfig) createModel(ctx context.Context, id *int64, modelClass developer_api.ModelClass, modelShowName string, conn *config.Connection, extra *ModelExtra) (int64, error) {
	if conn == nil {
		return 0, fmt.Errorf("connection is nil")
	}

	if conn.BaseConnInfo == nil {
		return 0, fmt.Errorf("base conn info is nil")
	}

	provider, ok := GetModelProvider(modelClass)
	if !ok {
		return 0, fmt.Errorf("model class %s not supported", modelClass)
	}

	conn, err := encryptConn(ctx, conn)
	if err != nil {
		return 0, err
	}

	modelName := conn.BaseConnInfo.Model
	modelMeta, err := modelMetaConf.GetModelMeta(modelClass, modelName)
	if err != nil {
		return 0, fmt.Errorf("get model meta failed, err: %w", err)
	}

	if modelMeta.Connection != nil {
		conn.Ark = modelMeta.Connection.Ark
		conn.Openai = modelMeta.Connection.Openai
		conn.Deepseek = modelMeta.Connection.Deepseek
		conn.Gemini = modelMeta.Connection.Gemini
		conn.Qwen = modelMeta.Connection.Qwen
		conn.Ollama = modelMeta.Connection.Ollama
		conn.Claude = modelMeta.Connection.Claude
	}

	extraStr := "{}"
	if extra != nil {
		extraByte, err1 := json.Marshal(extra)
		if err1 != nil {
			return 0, fmt.Errorf("marshal extra failed, err: %w", err)
		}

		extraStr = string(extraByte)
	}

	q := query.ModelInstance.WithContext(ctx)
	m := &model.ModelInstance{
		Type:        int32(config.ModelType_LLM),
		Provider:    provider,
		Connection:  conn,
		Capability:  modelMeta.Capability,
		Parameters:  modelMeta.Parameters,
		DisplayInfo: modelMeta.DisplayInfo,
		Extra:       extraStr,
	}

	if id != nil {
		m.ID = *id
	}

	if len(modelShowName) > 0 {
		m.DisplayInfo.Name = modelShowName
	}

	if extra != nil && extra.MaxTokens > 0 {
		applyExtraMaxTokens(m, extra.MaxTokens)
	}

	err = q.Create(m)
	if err != nil {
		return 0, err
	}

	return m.ID, nil
}

func applyExtraMaxTokens(m *model.ModelInstance, mt int64) {
	if m == nil || mt <= 0 {
		return
	}
	mtStr := strconv.FormatInt(mt, 10)
	if m.DisplayInfo != nil {
		m.DisplayInfo.OutputTokens = mt
	}
	for _, p := range m.Parameters {
		if p != nil && p.Name == maxTokens {
			p.DefaultVal = &developer_api.ModelParamDefaultValue{DefaultVal: mtStr}
			if curMax, err := strconv.ParseInt(p.Max, 10, 64); err == nil && mt > curMax {
				p.Max = mtStr
			}
			return
		}
	}
	m.Parameters = append(m.Parameters, &developer_api.ModelParameter{
		Name:       maxTokens,
		Label:      "Response max length",
		Type:       developer_api.ModelParamType_Int,
		Min:        "1",
		Max:        mtStr,
		DefaultVal: &developer_api.ModelParamDefaultValue{DefaultVal: mtStr},
		ParamClass: &developer_api.ModelParamClass{
			ClassID: 2,
			Label:   "Input and output settings",
		},
	})
}

func (c *ModelConfig) UpdateModel(ctx context.Context, modelID int64, modelClass developer_api.ModelClass, modelShowName string, conn *config.Connection, extra *ModelExtra) error {
	if modelID <= 0 {
		return fmt.Errorf("invalid model id")
	}
	q := query.ModelInstance.WithContext(ctx)
	existing, err := q.Where(query.ModelInstance.ID.Eq(modelID), query.ModelInstance.DeletedAt.IsNull()).First()
	if err != nil {
		return err
	}
	oldConn, err := decryptConn(ctx, existing.Connection)
	if err != nil {
		oldConn = existing.Connection
	}
	if conn != nil && conn.BaseConnInfo != nil {
		// Preserve stored API key when UI leaves the masked secret field empty.
		if secretbox.IsMaskedOrEmpty(conn.BaseConnInfo.APIKey) && oldConn != nil && oldConn.BaseConnInfo != nil {
			conn.BaseConnInfo.APIKey = oldConn.BaseConnInfo.APIKey
		}
		if modelClass > 0 {
			// Apply class specific connection defaults when the provider changes
			// (e.g. OpenAI compatible vs Ark/Doubao).
			modelName := conn.BaseConnInfo.Model
			if modelName == "" && oldConn != nil && oldConn.BaseConnInfo != nil {
				modelName = oldConn.BaseConnInfo.Model
			}
			if modelMeta, mErr := modelMetaConf.GetModelMeta(modelClass, modelName); mErr == nil && modelMeta != nil && modelMeta.Connection != nil {
				if modelMeta.Connection.Openai != nil {
					conn.Openai = modelMeta.Connection.Openai
				}
				if modelMeta.Connection.Ark != nil {
					conn.Ark = modelMeta.Connection.Ark
				}
				if modelMeta.Connection.Deepseek != nil {
					conn.Deepseek = modelMeta.Connection.Deepseek
				}
				if modelMeta.Connection.Gemini != nil {
					conn.Gemini = modelMeta.Connection.Gemini
				}
				if modelMeta.Connection.Qwen != nil {
					conn.Qwen = modelMeta.Connection.Qwen
				}
				if modelMeta.Connection.Ollama != nil {
					conn.Ollama = modelMeta.Connection.Ollama
				}
				if modelMeta.Connection.Claude != nil {
					conn.Claude = modelMeta.Connection.Claude
				}
			}
		}
		encConn, err := encryptConn(ctx, conn)
		if err != nil {
			return err
		}
		existing.Connection = encConn
	}
	if modelClass > 0 && existing.Provider != nil && existing.Provider.ModelClass != modelClass {
		provider, ok := GetModelProvider(modelClass)
		if !ok {
			return fmt.Errorf("model class %d not supported", modelClass)
		}
		existing.Provider = provider
	}
	if modelShowName != "" && existing.DisplayInfo != nil {
		existing.DisplayInfo.Name = modelShowName
	}
	if extra != nil {
		if extraBytes, err := json.Marshal(extra); err == nil {
			existing.Extra = string(extraBytes)
		}
		if extra.MaxTokens > 0 {
			applyExtraMaxTokens(existing, extra.MaxTokens)
		}
	}
	return q.Save(existing)
}

func (c *ModelConfig) DeleteModel(ctx context.Context, modelID int64) error {
	refs, err := c.FindGroupsReferencingModel(ctx, modelID)
	if err != nil {
		return fmt.Errorf("检查模型分组引用失败: %w", err)
	}
	if len(refs) > 0 {
		names := make([]string, 0, len(refs))
		for _, g := range refs {
			names = append(names, g.Name)
		}
		return fmt.Errorf("该模型正被模型分组「%s」引用，请先从分组中移除后再删除", strings.Join(names, "、"))
	}
	q := query.ModelInstance.WithContext(ctx)
	_, err = q.Where(query.ModelInstance.ID.Eq(modelID)).Delete()
	return err
}

func encryptConn(ctx context.Context, conn *config.Connection) (*config.Connection, error) {
	if conn == nil {
		return nil, nil
	}
	// Shallow clone so caller's struct keeps plaintext for immediate live test calls.
	cp := *conn
	if conn.BaseConnInfo != nil {
		bc := *conn.BaseConnInfo
		enc, err := secretbox.Encrypt(bc.APIKey)
		if err != nil {
			return nil, fmt.Errorf("encrypt model api_key: %w", err)
		}
		bc.APIKey = enc
		cp.BaseConnInfo = &bc
	}
	return &cp, nil
}

func decryptConn(ctx context.Context, conn *config.Connection) (*config.Connection, error) {
	if conn == nil {
		return nil, nil
	}
	cp := *conn
	if conn.BaseConnInfo != nil {
		bc := *conn.BaseConnInfo
		dec, err := secretbox.Decrypt(bc.APIKey)
		if err != nil {
			return nil, fmt.Errorf("decrypt model api_key: %w", err)
		}
		bc.APIKey = dec
		cp.BaseConnInfo = &bc
	}
	return &cp, nil
}
