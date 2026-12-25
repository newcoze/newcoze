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
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
	bizconf "github.com/newcoze/newcoze/backend/bizpkg/config"
	"github.com/newcoze/newcoze/backend/infra/embedding"
	embeddingimpl "github.com/newcoze/newcoze/backend/infra/embedding/impl"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type embeddingProfileConfigJSON struct {
	BaseURL      string `json:"base_url"`
	MaxBatchSize int    `json:"max_batch_size"`
	ByAzure      bool   `json:"by_azure"`
	APIVersion   string `json:"api_version"`
	APIType      string `json:"api_type"`
	Backend      int32  `json:"backend"`
	Project      string `json:"project"`
	Location     string `json:"location"`
	Address      string `json:"address"`
}

func providerToEmbeddingType(provider string) (config.EmbeddingType, bool) {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "openai":
		return config.EmbeddingType_OpenAI, true
	case "ark":
		return config.EmbeddingType_Ark, true
	case "ollama":
		return config.EmbeddingType_Ollama, true
	case "gemini":
		return config.EmbeddingType_Gemini, true
	case "http":
		return config.EmbeddingType_HTTP, true
	}
	return 0, false
}

func invalidProfileErr(msg string) error {
	return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", msg))
}

// parseProfileConfigJSON 解析并归一化 config_json（DisallowUnknownFields + 拒绝尾随第二个 JSON 值）。
func parseProfileConfigJSON(raw string) (*embeddingProfileConfigJSON, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = "{}"
	}
	c := &embeddingProfileConfigJSON{}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(c); err != nil {
		return nil, invalidProfileErr("invalid config_json: " + err.Error())
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, invalidProfileErr("invalid config_json: trailing characters or extra JSON value")
	}
	if c.MaxBatchSize == 0 {
		c.MaxBatchSize = 100
	}
	if c.MaxBatchSize < 1 || c.MaxBatchSize > 2048 {
		return nil, invalidProfileErr("config_json.max_batch_size must be in 1..2048")
	}
	if c.APIType == "" {
		c.APIType = "text_api"
	}
	if c.APIType != "text_api" && c.APIType != "multimodal" {
		return nil, invalidProfileErr("config_json.api_type must be text_api or multimodal")
	}
	if c.Backend == 0 {
		c.Backend = 1
	}
	return c, nil
}

// validateProfileConfigForProvider 校验 provider 专属字段：http 必须传 address，非 http 不允许传非空 address。
// 其他 provider 专属字段（by_azure/api_version/api_type/backend/project/location）仅对对应 provider 分支生效，其他 provider 忽略其值不报错。
func validateProfileConfigForProvider(provider string, c *embeddingProfileConfigJSON) error {
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == "http" {
		if strings.TrimSpace(c.Address) == "" {
			return invalidProfileErr("config_json.address is required for http provider")
		}
	} else if strings.TrimSpace(c.Address) != "" {
		return invalidProfileErr("config_json.address is only valid for http provider")
	}
	return nil
}

// ComputeProfileHash 计算向量空间配置哈希（固定字段顺序结构体 JSON 序列化后 SHA-256 hex，不含 api_key）。
func ComputeProfileHash(provider string, model string, dim int32, cfg *embeddingProfileConfigJSON) string {
	if cfg == nil {
		cfg = &embeddingProfileConfigJSON{}
	}
	cfgRaw, _ := json.Marshal(cfg)
	payload, _ := json.Marshal(struct {
		Provider   string          `json:"provider"`
		Model      string          `json:"model"`
		Dim        int32           `json:"dim"`
		ConfigJSON json.RawMessage `json:"config_json"`
	}{
		Provider:   strings.ToLower(strings.TrimSpace(provider)),
		Model:      strings.TrimSpace(model),
		Dim:        dim,
		ConfigJSON: json.RawMessage(cfgRaw),
	})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// buildEmbeddingConfig 把 DB profile 行（含解密后的明文 apiKey）转为 GetEmbedding 可直接消费的结构。
func buildEmbeddingConfig(provider, model string, dim int32, cfgJSON *embeddingProfileConfigJSON, apiKey string) (*config.EmbeddingConfig, error) {
	if cfgJSON == nil {
		cfgJSON = &embeddingProfileConfigJSON{MaxBatchSize: 100, APIType: "text_api", Backend: 1}
	}
	if err := validateProfileConfigForProvider(provider, cfgJSON); err != nil {
		return nil, err
	}
	embType, ok := providerToEmbeddingType(provider)
	if !ok {
		return nil, invalidProfileErr("unsupported embedding provider: " + provider)
	}
	return &config.EmbeddingConfig{
		Type:         embType,
		MaxBatchSize: int32(cfgJSON.MaxBatchSize),
		Connection: &config.EmbeddingConnection{
			BaseConnInfo: &config.BaseConnectionInfo{
				BaseURL: cfgJSON.BaseURL,
				APIKey:  apiKey,
				Model:   model,
			},
			EmbeddingInfo: &config.EmbeddingInfo{Dims: dim},
			Ark:           &config.ArkConnInfo{APIType: cfgJSON.APIType},
			Openai:        &config.OpenAIConnInfo{ByAzure: cfgJSON.ByAzure, APIVersion: cfgJSON.APIVersion},
			Ollama:        &config.OllamaConnInfo{},
			Gemini: &config.GeminiConnInfo{
				Backend: cfgJSON.Backend, Project: cfgJSON.Project, Location: cfgJSON.Location,
			},
			HTTP: &config.HttpConnection{Address: cfgJSON.Address},
		},
	}, nil
}

// applyGlobalEmbeddingInheritance 当 profile 的 provider 与全局 EmbeddingConfig.Type 相同时继承缺省 api_key/base_url/model。
func applyGlobalEmbeddingInheritance(ctx context.Context, provider string, model string, cfg *embeddingProfileConfigJSON, apiKey string) (string, string, string, error) {
	embType, ok := providerToEmbeddingType(provider)
	if !ok {
		return model, cfg.BaseURL, apiKey, invalidProfileErr("unsupported embedding provider: " + provider)
	}
	globalConf, gErr := bizconf.Knowledge().GetKnowledgeConfig(ctx)
	if gErr == nil && globalConf != nil && globalConf.EmbeddingConfig != nil && globalConf.EmbeddingConfig.Type == embType {
		conn := globalConf.EmbeddingConfig.Connection
		if conn != nil && conn.BaseConnInfo != nil {
			if apiKey == "" {
				apiKey = conn.BaseConnInfo.APIKey
			}
			if strings.TrimSpace(cfg.BaseURL) == "" {
				cfg.BaseURL = conn.BaseConnInfo.BaseURL
			}
			if strings.TrimSpace(model) == "" {
				model = conn.BaseConnInfo.Model
			}
		}
	}
	p := strings.ToLower(strings.TrimSpace(provider))
	model = strings.TrimSpace(model)
	if p != "http" && model == "" {
		return "", "", "", invalidProfileErr("model is required")
	}
	if p == "openai" || p == "ark" || p == "gemini" {
		if strings.TrimSpace(apiKey) == "" {
			return "", "", "", invalidProfileErr("api_key is required for " + p)
		}
	}
	return model, cfg.BaseURL, apiKey, nil
}

type embedderCacheEntry struct {
	key    string
	emb    embedding.Embedder
	maxBsz int
}

type embedderLRU struct {
	mu    sync.Mutex
	cap   int
	ll    *list.List
	items map[string]*list.Element
}

func newEmbedderLRU(capacity int) *embedderLRU {
	if capacity <= 0 {
		capacity = 64
	}
	return &embedderLRU{
		cap:   capacity,
		ll:    list.New(),
		items: make(map[string]*list.Element, capacity),
	}
}

func (c *embedderLRU) get(key string) (*embedderCacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		return nil, false
	}
	c.ll.MoveToFront(el)
	return el.Value.(*embedderCacheEntry), true
}

func (c *embedderLRU) put(e *embedderCacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[e.key]; ok {
		c.ll.MoveToFront(el)
		el.Value = e
		return
	}
	el := c.ll.PushFront(e)
	c.items[e.key] = el
	if c.ll.Len() > c.cap {
		oldest := c.ll.Back()
		if oldest != nil {
			c.ll.Remove(oldest)
			delete(c.items, oldest.Value.(*embedderCacheEntry).key)
		}
	}
}

type profileEmbedder struct {
	emb       embedding.Embedder
	dim       int32
	maxBatch  int
	profileID int64
}

func (k *knowledgeSVC) getProfileEmbedder(ctx context.Context, profileID int64) (*profileEmbedder, error) {
	var row struct {
		ID               int64  `gorm:"column:id"`
		Provider         string `gorm:"column:provider"`
		Model            string `gorm:"column:model"`
		Dim              int32  `gorm:"column:dim"`
		ConfigJSON       []byte `gorm:"column:config"`
		APIKeyCiphertext string `gorm:"column:api_key_ciphertext"`
		CredentialRev    int64  `gorm:"column:credential_rev"`
	}
	res := k.db.WithContext(ctx).Raw(
		`SELECT id, provider, model, dim, config, api_key_ciphertext, credential_rev
		 FROM knowledge_embedding_profile WHERE id = ?`, profileID).Scan(&row)
	if res.Error != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", res.Error.Error()))
	}
	if res.RowsAffected == 0 {
		return nil, errorx.New(errno.ErrKnowledgeEmbeddingProfileNotFoundCode, errorx.KV("msg", fmt.Sprintf("profile_id=%d", profileID)))
	}
	cacheKey := fmt.Sprintf("%d:%d", row.ID, row.CredentialRev)
	if hit, ok := k.embCache.get(cacheKey); ok {
		return &profileEmbedder{emb: hit.emb, dim: row.Dim, maxBatch: hit.maxBsz, profileID: row.ID}, nil
	}
	apiKey := ""
	if row.APIKeyCiphertext != "" {
		plain, err := secretbox.Decrypt(row.APIKeyCiphertext)
		if err != nil {
			return nil, errorx.New(errno.ErrKnowledgeSystemCode, errorx.KV("msg", "decrypt profile api key failed"))
		}
		apiKey = plain
	}
	cfgJSON, err := parseProfileConfigJSON(string(row.ConfigJSON))
	if err != nil {
		return nil, err
	}
	cfg, err := buildEmbeddingConfig(row.Provider, row.Model, row.Dim, cfgJSON, apiKey)
	if err != nil {
		return nil, err
	}
	emb, err := embeddingimpl.GetEmbedding(ctx, cfg)
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeEmbeddingCode, errorx.KV("msg", err.Error()))
	}
	k.embCache.put(&embedderCacheEntry{key: cacheKey, emb: emb, maxBsz: cfgJSON.MaxBatchSize})
	return &profileEmbedder{emb: emb, dim: row.Dim, maxBatch: cfgJSON.MaxBatchSize, profileID: row.ID}, nil
}
