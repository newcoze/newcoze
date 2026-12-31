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

package service

import (
	"context"
	"strings"

	"github.com/bytedance/sonic"

	"github.com/newcoze/newcoze/backend/infra/extknowledge"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
	"github.com/newcoze/newcoze/backend/types/errno"
)

func (k *knowledgeSVC) TestExternalKnowledge(ctx context.Context, req *TestExternalKnowledgeRequest) (*TestExternalKnowledgeResponse, error) {
	if req == nil {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "request is required"))
	}
	var cfg extknowledge.ExternalConfig
	apiKey := strings.TrimSpace(req.ExternalAPIKey)

	if req.ExternalConfig != nil {
		cfg = *req.ExternalConfig
	}

	// If testing an existing knowledge base, load stored config for merging omitted/masked fields and headers.
	if req.KnowledgeID > 0 {
		var row struct {
			ExternalConfig           string `gorm:"column:external_config"`
			ExternalAPIKeyCiphertext string `gorm:"column:external_api_key_ciphertext"`
		}
		res := k.db.WithContext(ctx).Raw(
			`SELECT COALESCE(external_config, '{}'::jsonb)::text AS external_config,
			        COALESCE(external_api_key_ciphertext, '') AS external_api_key_ciphertext
			 FROM knowledge WHERE id = ? AND deleted_at IS NULL`,
			req.KnowledgeID,
		).Scan(&row)
		if res.Error != nil {
			return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", res.Error.Error()))
		}
		if res.RowsAffected == 0 {
			return nil, errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "knowledge not found"))
		}
		var storedCfg extknowledge.ExternalConfig
		if row.ExternalConfig != "" {
			_ = sonic.UnmarshalString(row.ExternalConfig, &storedCfg)
		}
		if req.ExternalConfig == nil {
			cfg = storedCfg
		} else {
			if strings.TrimSpace(cfg.Protocol) == "" {
				cfg.Protocol = storedCfg.Protocol
			}
			if strings.TrimSpace(cfg.Endpoint) == "" {
				cfg.Endpoint = storedCfg.Endpoint
			}
			if strings.TrimSpace(cfg.ExternalKnowledgeID) == "" {
				cfg.ExternalKnowledgeID = storedCfg.ExternalKnowledgeID
			}
			// detail 返回的掩码 headers 回填真实原值，保证前端直接拿 detail 配置测试仍能鉴权通过。
			mergedHeaders := make(map[string]string)
			for k, v := range storedCfg.Headers {
				mergedHeaders[k] = v
			}
			for k, v := range cfg.Headers {
				if v == "" || strings.HasPrefix(strings.TrimSpace(v), "****") {
					if old, ok := storedCfg.Headers[k]; ok {
						mergedHeaders[k] = old
					} else {
						mergedHeaders[k] = ""
					}
				} else {
					mergedHeaders[k] = v
				}
			}
			if len(mergedHeaders) > 0 {
				cfg.Headers = mergedHeaders
			}
		}
		if secretbox.IsMaskedOrEmpty(apiKey) && row.ExternalAPIKeyCiphertext != "" {
			dec, err := secretbox.Decrypt(row.ExternalAPIKeyCiphertext)
			if err != nil {
				return nil, errorx.New(errno.ErrKnowledgeSystemCode, errorx.KV("msg", "decrypt external api key failed"))
			}
			apiKey = dec
		}
	}

	query := strings.TrimSpace(req.Query)
	if query == "" {
		query = "test"
	}
	topK := req.TopK
	if topK <= 0 {
		topK = 3
	}
	if topK > 20 {
		topK = 20
	}

	client := k.extClient
	if client == nil {
		client = extknowledge.NewClient()
	}
	records, latency, err := client.Retrieve(ctx, &cfg, apiKey, extknowledge.RetrieveParams{
		Query:          query,
		TopK:           topK,
		ScoreThreshold: req.ScoreThreshold,
	})
	if err != nil {
		return &TestExternalKnowledgeResponse{
			OK:        false,
			LatencyMs: latency.Milliseconds(),
			Records:   []extknowledge.RetrieveRecord{},
			Error:     sanitizePublicErrorMessage(err),
		}, nil
	}
	if records == nil {
		records = []extknowledge.RetrieveRecord{}
	}
	return &TestExternalKnowledgeResponse{
		OK:          true,
		LatencyMs:   latency.Milliseconds(),
		RecordCount: len(records),
		Records:     records,
	}, nil
}
