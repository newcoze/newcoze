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
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync"

	"github.com/newcoze/newcoze/backend/infra/embedding"
	embeddingimpl "github.com/newcoze/newcoze/backend/infra/embedding/impl"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
	"github.com/newcoze/newcoze/backend/types/errno"
)

// EmbeddingProfileConfig holds the non-secret protocol parameters persisted as JSONB in
// knowledge_embedding_profile.config across all 6 standard embedding protocols.
type EmbeddingProfileConfig struct {
	BaseURL        string `json:"base_url"`
	MaxBatchSize   int    `json:"max_batch_size"`
	SendDimensions bool   `json:"send_dimensions"`
	SkipTLSVerify  bool   `json:"skip_tls_verify"`
	ByAzure        bool   `json:"by_azure"`
	APIVersion     string `json:"api_version"`
	InputType      string `json:"input_type"` // cohere optional override; empty = auto by Purpose
	Backend        int32  `json:"backend"`    // gemini: 1=AI Studio, 2=Vertex AI
	Project        string `json:"project"`    // gemini vertex
	Location       string `json:"location"`   // gemini vertex
	APIType        string `json:"api_type"`   // ark: text_api | multimodal
}

// SupportedEmbeddingProviders lists the 6 standard protocols ordered by generality.
var SupportedEmbeddingProviders = []string{"openai", "ollama", "cohere", "gemini", "ark", "http"}

func isSupportedEmbeddingProvider(provider string) bool {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "openai", "ollama", "cohere", "gemini", "ark", "http":
		return true
	default:
		return false
	}
}

func invalidProfileErr(msg string) error {
	return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", msg))
}

func parseProfileConfigJSON(raw string) (*EmbeddingProfileConfig, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = "{}"
	}
	c := &EmbeddingProfileConfig{}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(c); err != nil {
		return nil, invalidProfileErr("invalid config_json: " + err.Error())
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, invalidProfileErr("invalid config_json: trailing characters or extra JSON value")
	}
	return normalizeProfileConfigDefaults(c), nil
}

func normalizeProfileConfigDefaults(in *EmbeddingProfileConfig) *EmbeddingProfileConfig {
	c := &EmbeddingProfileConfig{}
	if in != nil {
		*c = *in
	}
	c.BaseURL = strings.TrimSpace(c.BaseURL)
	c.APIVersion = strings.TrimSpace(c.APIVersion)
	c.InputType = strings.TrimSpace(c.InputType)
	c.Project = strings.TrimSpace(c.Project)
	c.Location = strings.TrimSpace(c.Location)
	c.APIType = strings.TrimSpace(c.APIType)
	if c.MaxBatchSize == 0 {
		c.MaxBatchSize = 100
	}
	if c.APIType == "" {
		c.APIType = "text_api"
	}
	if c.Backend == 0 {
		c.Backend = 1
	}
	return c
}

func isValidHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https")
}

// normalizeAndValidateProfileInput validates and normalizes fields across all 6 protocols.
// When allowZeroDim is true (e.g. connectivity test / dim auto-detect), dim=0 is allowed.
func normalizeAndValidateProfileInput(provider, model string, dim int32, cfgIn *EmbeddingProfileConfig, apiKey string, allowZeroDim bool) (string, string, *EmbeddingProfileConfig, error) {
	p := strings.ToLower(strings.TrimSpace(provider))
	if !isSupportedEmbeddingProvider(p) {
		return "", "", nil, invalidProfileErr("unsupported embedding provider: " + provider)
	}
	m := strings.TrimSpace(model)
	if allowZeroDim {
		if dim < 0 || dim > 4000 {
			return "", "", nil, invalidProfileErr("dim must be in 0..4000")
		}
	} else if dim < 1 || dim > 4000 {
		return "", "", nil, invalidProfileErr("dim must be in 1..4000")
	}
	cfg := normalizeProfileConfigDefaults(cfgIn)
	if cfg.MaxBatchSize < 1 || cfg.MaxBatchSize > 2048 {
		return "", "", nil, invalidProfileErr("max_batch_size must be in 1..2048")
	}
	if p != "http" && m == "" {
		return "", "", nil, invalidProfileErr("model is required")
	}
	key := strings.TrimSpace(apiKey)

	switch p {
	case "openai":
		if cfg.BaseURL != "" && !isValidHTTPURL(cfg.BaseURL) {
			return "", "", nil, invalidProfileErr("base_url must be a valid http(s) URL")
		}
		if cfg.ByAzure {
			if cfg.BaseURL == "" {
				return "", "", nil, invalidProfileErr("base_url is required for Azure OpenAI")
			}
			if cfg.APIVersion == "" {
				return "", "", nil, invalidProfileErr("api_version is required for Azure OpenAI")
			}
		}
		// Allow keyless private OpenAI-compatible services when custom base_url is provided.
		if key == "" {
			if cfg.BaseURL == "" {
				return "", "", nil, invalidProfileErr("api_key is required for official OpenAI API")
			}
			if u, err := url.Parse(cfg.BaseURL); err == nil && strings.EqualFold(u.Hostname(), "api.openai.com") {
				return "", "", nil, invalidProfileErr("api_key is required for official OpenAI API")
			}
		}
	case "ollama":
		if cfg.BaseURL == "" {
			cfg.BaseURL = "http://localhost:11434"
		}
		if !isValidHTTPURL(cfg.BaseURL) {
			return "", "", nil, invalidProfileErr("base_url must be a valid http(s) URL for ollama")
		}
	case "cohere":
		if cfg.BaseURL == "" {
			cfg.BaseURL = "https://api.cohere.com/v2"
		}
		if !isValidHTTPURL(cfg.BaseURL) {
			return "", "", nil, invalidProfileErr("base_url must be a valid http(s) URL for cohere")
		}
		if key == "" {
			return "", "", nil, invalidProfileErr("api_key is required for cohere")
		}
		if cfg.InputType != "" {
			switch cfg.InputType {
			case "search_document", "search_query", "classification", "clustering":
			default:
				return "", "", nil, invalidProfileErr("invalid cohere input_type: " + cfg.InputType)
			}
		}
	case "gemini":
		if key == "" {
			return "", "", nil, invalidProfileErr("api_key is required for gemini")
		}
		if cfg.BaseURL != "" && !isValidHTTPURL(cfg.BaseURL) {
			return "", "", nil, invalidProfileErr("base_url must be a valid http(s) URL")
		}
		if cfg.Backend != 1 && cfg.Backend != 2 {
			return "", "", nil, invalidProfileErr("gemini backend must be 1 (AI Studio) or 2 (Vertex AI)")
		}
		if cfg.Backend == 2 && (cfg.Project == "" || cfg.Location == "") {
			return "", "", nil, invalidProfileErr("project and location are required for Gemini Vertex AI")
		}
	case "ark":
		if cfg.BaseURL == "" {
			cfg.BaseURL = "https://ark.cn-beijing.volces.com/api/v3"
		}
		if !isValidHTTPURL(cfg.BaseURL) {
			return "", "", nil, invalidProfileErr("base_url must be a valid http(s) URL for ark")
		}
		if key == "" {
			return "", "", nil, invalidProfileErr("api_key is required for ark")
		}
		if cfg.APIType != "text_api" && cfg.APIType != "multimodal" {
			return "", "", nil, invalidProfileErr("api_type must be text_api or multimodal")
		}
	case "http":
		if cfg.BaseURL == "" || !isValidHTTPURL(cfg.BaseURL) {
			return "", "", nil, invalidProfileErr("base_url must be a valid http(s) URL for http provider")
		}
	}
	return p, m, cfg, nil
}

// isVectorSpaceBreakingChange reports whether editing a profile alters any parameter
// that defines its vector space (and therefore may break existing releases/drafts).
// Changing only name, api_key, max_batch_size, skip_tls_verify, or is_default is safe.
func isVectorSpaceBreakingChange(
	oldProvider, oldModel string, oldDim int32, oldCfg *EmbeddingProfileConfig,
	newProvider, newModel string, newDim int32, newCfg *EmbeddingProfileConfig,
) bool {
	oc := normalizeProfileConfigDefaults(oldCfg)
	nc := normalizeProfileConfigDefaults(newCfg)
	if !strings.EqualFold(strings.TrimSpace(oldProvider), strings.TrimSpace(newProvider)) {
		return true
	}
	if strings.TrimSpace(oldModel) != strings.TrimSpace(newModel) {
		return true
	}
	if oldDim != newDim {
		return true
	}
	if oc.BaseURL != nc.BaseURL ||
		oc.SendDimensions != nc.SendDimensions ||
		oc.ByAzure != nc.ByAzure ||
		oc.APIVersion != nc.APIVersion ||
		oc.InputType != nc.InputType ||
		oc.Backend != nc.Backend ||
		oc.Project != nc.Project ||
		oc.Location != nc.Location ||
		oc.APIType != nc.APIType {
		return true
	}
	return false
}

func buildProfileSpec(provider, model string, dim int32, cfg *EmbeddingProfileConfig, apiKey string) *embeddingimpl.ProfileSpec {
	c := normalizeProfileConfigDefaults(cfg)
	return &embeddingimpl.ProfileSpec{
		Provider:       strings.ToLower(strings.TrimSpace(provider)),
		Model:          strings.TrimSpace(model),
		Dim:            dim,
		BaseURL:        c.BaseURL,
		APIKey:         strings.TrimSpace(apiKey),
		MaxBatchSize:   c.MaxBatchSize,
		SendDimensions: c.SendDimensions,
		SkipTLSVerify:  c.SkipTLSVerify,
		ByAzure:        c.ByAzure,
		APIVersion:     c.APIVersion,
		InputType:      c.InputType,
		Backend:        c.Backend,
		Project:        c.Project,
		Location:       c.Location,
		APIType:        c.APIType,
	}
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
		ConfigRev        int64  `gorm:"column:config_rev"`
	}
	res := k.db.WithContext(ctx).Raw(
		`SELECT id, provider, model, dim, config, api_key_ciphertext, config_rev
		 FROM knowledge_embedding_profile WHERE id = ?`, profileID).Scan(&row)
	if res.Error != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", res.Error.Error()))
	}
	if res.RowsAffected == 0 {
		return nil, errorx.New(
			errno.ErrKnowledgeEmbeddingProfileNotFoundCode,
			errorx.KV("msg", fmt.Sprintf("该知识库或历史版本绑定的向量模型 (id=%d) 已被管理员移除，请发布新版本或切换至其他有效版本", profileID)),
		)
	}
	cacheKey := fmt.Sprintf("%d:%d", row.ID, row.ConfigRev)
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
	spec := buildProfileSpec(row.Provider, row.Model, row.Dim, cfgJSON, apiKey)
	emb, err := embeddingimpl.GetEmbeddingByProfile(ctx, spec)
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeEmbeddingCode, errorx.KV("msg", err.Error()))
	}
	k.embCache.put(&embedderCacheEntry{key: cacheKey, emb: emb, maxBsz: cfgJSON.MaxBatchSize})
	return &profileEmbedder{emb: emb, dim: row.Dim, maxBatch: cfgJSON.MaxBatchSize, profileID: row.ID}, nil
}
