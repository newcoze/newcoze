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

package http

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	stdhttp "net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/newcoze/newcoze/backend/infra/document/rerank"
	"github.com/newcoze/newcoze/backend/pkg/ssrf"
)

const (
	// ProviderCohere covers Cohere v2/v1, Jina AI, SiliconFlow, Baidu Qianfan v2,
	// DashScope OpenAI-compatible (/compatible-api/v1/reranks), vLLM, Xinference,
	// OneAPI/NewAPI/LiteLLM and other standard /rerank services.
	ProviderCohere = "cohere"
	// ProviderDashScope covers Alibaba Cloud DashScope native text-rerank API
	// (nested input/parameters request and output.results response).
	ProviderDashScope = "dashscope"
	// ProviderVoyage covers Voyage AI native /v1/rerank API (top_k request and data response).
	ProviderVoyage = "voyage"
	// ProviderTEI covers HuggingFace Text Embeddings Inference native /rerank API
	// (query + texts request and top-level array score response).
	ProviderTEI = "tei"

	DefaultTimeoutSeconds = 15
	MinTimeoutSeconds     = 3
	MaxTimeoutSeconds     = 120

	defaultDashScopeEndpoint = "https://dashscope.aliyuncs.com/api/v1/services/rerank/text-rerank/text-rerank"
	defaultVoyageBaseURL     = "https://api.voyageai.com/v1"
)

// CrossEncoderConfig configures a multi-protocol HTTP cross-encoder reranker.
type CrossEncoderConfig struct {
	Provider       string
	BaseURL        string
	Model          string
	APIKey         string
	TimeoutSeconds int
	SkipTLSVerify  bool
	HTTPClient     *stdhttp.Client // optional override for testing
}

// CrossEncoderReranker implements rerank.Reranker over HTTP across common providers
// (Cohere-compatible, Alibaba DashScope native, Voyage AI, HuggingFace TEI).
type CrossEncoderReranker struct {
	provider string
	endpoint string
	model    string
	apiKey   string
	timeout  time.Duration
	client   *stdhttp.Client
}

// NormalizeProvider validates and normalizes a rerank protocol identifier.
// Empty string defaults to ProviderCohere for backward compatibility.
func NormalizeProvider(raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	if p == "" {
		return ProviderCohere, nil
	}
	switch p {
	case ProviderCohere, ProviderDashScope, ProviderVoyage, ProviderTEI:
		return p, nil
	default:
		return "", fmt.Errorf("unsupported rerank provider %q (supported: cohere, dashscope, voyage, tei)", raw)
	}
}

// NormalizeTimeoutSeconds clamps timeout into [MinTimeoutSeconds, MaxTimeoutSeconds],
// returning DefaultTimeoutSeconds when <= 0.
func NormalizeTimeoutSeconds(sec int) int {
	if sec <= 0 {
		return DefaultTimeoutSeconds
	}
	if sec < MinTimeoutSeconds {
		return MinTimeoutSeconds
	}
	if sec > MaxTimeoutSeconds {
		return MaxTimeoutSeconds
	}
	return sec
}

// DefaultBaseURLForProvider returns a sensible default endpoint for cloud-fixed protocols.
func DefaultBaseURLForProvider(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case ProviderDashScope:
		return defaultDashScopeEndpoint
	case ProviderVoyage:
		return defaultVoyageBaseURL
	default:
		return ""
	}
}

// ResolveEndpoint computes the final POST URL for a given provider and base URL.
func ResolveEndpoint(provider, baseURL string) string {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if b == "" {
		b = DefaultBaseURLForProvider(provider)
	}
	if b == "" {
		return ""
	}
	lower := strings.ToLower(b)
	switch provider {
	case ProviderDashScope:
		if strings.HasSuffix(lower, "/text-rerank") || strings.HasSuffix(lower, "/rerank") || strings.HasSuffix(lower, "/reranks") {
			return b
		}
		if strings.HasSuffix(lower, "/api/v1") {
			return b + "/services/rerank/text-rerank/text-rerank"
		}
		return b + "/api/v1/services/rerank/text-rerank/text-rerank"
	case ProviderTEI:
		if strings.HasSuffix(lower, "/rerank") || strings.HasSuffix(lower, "/score") {
			return b
		}
		return b + "/rerank"
	default: // cohere, voyage
		if strings.HasSuffix(lower, "/rerank") || strings.HasSuffix(lower, "/reranks") || strings.HasSuffix(lower, "/score") {
			return b
		}
		return b + "/rerank"
	}
}

// ValidateConfig checks required fields before persisting or testing a rerank configuration.
func ValidateConfig(cfg CrossEncoderConfig) error {
	provider, err := NormalizeProvider(cfg.Provider)
	if err != nil {
		return err
	}
	endpoint := ResolveEndpoint(provider, cfg.BaseURL)
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("base_url must be a valid http(s) URL")
	}
	if provider != ProviderTEI && strings.TrimSpace(cfg.Model) == "" {
		return fmt.Errorf("model is required for %s rerank provider", provider)
	}
	return nil
}

func newRerankHTTPClient(timeout time.Duration, skipTLSVerify bool) *stdhttp.Client {
	tr := ssrf.NewSafeTransport(nil)
	if skipTLSVerify {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // explicit admin opt-in for intranet self-signed certs
	}
	return &stdhttp.Client{
		Timeout:       timeout,
		Transport:     tr,
		CheckRedirect: ssrf.CheckRedirect,
	}
}

// NewCrossEncoderRerankerWithConfig builds a multi-protocol HTTP reranker.
func NewCrossEncoderRerankerWithConfig(cfg CrossEncoderConfig) (*CrossEncoderReranker, error) {
	provider, err := NormalizeProvider(cfg.Provider)
	if err != nil {
		return nil, err
	}
	endpoint := ResolveEndpoint(provider, cfg.BaseURL)
	if endpoint == "" {
		return nil, fmt.Errorf("rerank base_url is required")
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" && provider == ProviderCohere {
		model = "bge-reranker-v2-m3"
	}
	timeout := time.Duration(NormalizeTimeoutSeconds(cfg.TimeoutSeconds)) * time.Second
	cli := cfg.HTTPClient
	if cli == nil {
		cli = newRerankHTTPClient(timeout, cfg.SkipTLSVerify)
	}
	return &CrossEncoderReranker{
		provider: provider,
		endpoint: endpoint,
		model:    model,
		apiKey:   strings.TrimSpace(cfg.APIKey),
		timeout:  timeout,
		client:   cli,
	}, nil
}

// NewCrossEncoderReranker preserves the legacy 3-arg constructor (defaults to Cohere-compatible protocol).
func NewCrossEncoderReranker(baseURL, model, apiKey string) rerank.Reranker {
	r, err := NewCrossEncoderRerankerWithConfig(CrossEncoderConfig{
		Provider: ProviderCohere,
		BaseURL:  baseURL,
		Model:    model,
		APIKey:   apiKey,
	})
	if err != nil {
		return &CrossEncoderReranker{
			provider: ProviderCohere,
			endpoint: ResolveEndpoint(ProviderCohere, baseURL),
			model:    strings.TrimSpace(model),
			apiKey:   strings.TrimSpace(apiKey),
			timeout:  DefaultTimeoutSeconds * time.Second,
			client:   newRerankHTTPClient(DefaultTimeoutSeconds*time.Second, false),
		}
	}
	return r
}

// Timeout returns the effective timeout configured on this reranker.
func (c *CrossEncoderReranker) Timeout() time.Duration {
	if c == nil || c.timeout <= 0 {
		return DefaultTimeoutSeconds * time.Second
	}
	return c.timeout
}

type cohereRequest struct {
	Model     string   `json:"model,omitempty"`
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
	TopN      *int64   `json:"top_n,omitempty"`
}

type dashScopeRequest struct {
	Model      string              `json:"model"`
	Input      dashScopeInput      `json:"input"`
	Parameters dashScopeParameters `json:"parameters"`
}

type dashScopeInput struct {
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
}

type dashScopeParameters struct {
	ReturnDocuments bool   `json:"return_documents"`
	TopN            *int64 `json:"top_n,omitempty"`
}

type voyageRequest struct {
	Model           string   `json:"model"`
	Query           string   `json:"query"`
	Documents       []string `json:"documents"`
	TopK            *int64   `json:"top_k,omitempty"`
	ReturnDocuments bool     `json:"return_documents"`
}

type teiRequest struct {
	Query      string   `json:"query"`
	Texts      []string `json:"texts"`
	ReturnText bool     `json:"return_text"`
	Truncate   bool     `json:"truncate"`
}

type ceScoreItem struct {
	Index          int      `json:"index"`
	RelevanceScore *float64 `json:"relevance_score"`
	Score          *float64 `json:"score"`
}

func (c *CrossEncoderReranker) buildPayload(query string, docs []string, topN *int64) ([]byte, error) {
	var validTopN *int64
	if topN != nil && *topN > 0 {
		v := *topN
		if int(v) > len(docs) {
			v = int64(len(docs))
		}
		validTopN = &v
	}
	switch c.provider {
	case ProviderDashScope:
		return json.Marshal(&dashScopeRequest{
			Model: c.model,
			Input: dashScopeInput{
				Query:     query,
				Documents: docs,
			},
			Parameters: dashScopeParameters{
				ReturnDocuments: false,
				TopN:            validTopN,
			},
		})
	case ProviderVoyage:
		return json.Marshal(&voyageRequest{
			Model:           c.model,
			Query:           query,
			Documents:       docs,
			TopK:            validTopN,
			ReturnDocuments: false,
		})
	case ProviderTEI:
		return json.Marshal(&teiRequest{
			Query:      query,
			Texts:      docs,
			ReturnText: false,
			Truncate:   true,
		})
	default: // ProviderCohere
		return json.Marshal(&cohereRequest{
			Model:     c.model,
			Query:     query,
			Documents: docs,
			TopN:      validTopN,
		})
	}
}

func (c *CrossEncoderReranker) Rerank(ctx context.Context, req *rerank.Request) (*rerank.Response, error) {
	if req == nil || len(req.Data) == 0 {
		return &rerank.Response{SortedData: []*rerank.Data{}}, nil
	}
	seen := make(map[string]bool)
	flat := make([]*rerank.Data, 0)
	docs := make([]string, 0)
	for _, ch := range req.Data {
		for _, item := range ch {
			if item == nil || item.Document == nil {
				continue
			}
			if item.Document.ID != "" {
				if seen[item.Document.ID] {
					continue
				}
				seen[item.Document.ID] = true
			}
			flat = append(flat, item)
			docs = append(docs, item.Document.Content)
		}
	}
	if len(flat) == 0 {
		return &rerank.Response{SortedData: []*rerank.Data{}}, nil
	}
	bodyBytes, err := c.buildPayload(req.Query, docs, req.TopN)
	if err != nil {
		return nil, err
	}
	httpReq, err := stdhttp.NewRequestWithContext(ctx, stdhttp.MethodPost, c.endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("rerank(%s) http status %d: %s", c.provider, resp.StatusCode, strings.TrimSpace(string(raw[:min(len(raw), 512)])))
	}
	items, err := parseCEScores(raw)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("rerank(%s) returned empty results", c.provider)
	}
	sorted := make([]*rerank.Data, 0, len(items))
	seenIdx := make(map[int]bool, len(items))
	for _, it := range items {
		if it.Index < 0 || it.Index >= len(flat) {
			return nil, fmt.Errorf("rerank(%s) returned out-of-range index %d (pool=%d)", c.provider, it.Index, len(flat))
		}
		if seenIdx[it.Index] {
			return nil, fmt.Errorf("rerank(%s) returned duplicate index %d", c.provider, it.Index)
		}
		seenIdx[it.Index] = true
		score := 0.0
		if it.RelevanceScore != nil {
			score = *it.RelevanceScore
		} else if it.Score != nil {
			score = *it.Score
		} else {
			return nil, fmt.Errorf("rerank(%s) item %d missing relevance_score/score", c.provider, it.Index)
		}
		sorted = append(sorted, &rerank.Data{Document: flat[it.Index].Document, Score: score})
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Score != sorted[j].Score {
			return sorted[i].Score > sorted[j].Score
		}
		return sorted[i].Document.ID < sorted[j].Document.ID
	})
	if req.TopN != nil && *req.TopN > 0 && int(*req.TopN) < len(sorted) {
		sorted = sorted[:int(*req.TopN)]
	}
	return &rerank.Response{SortedData: sorted}, nil
}

// parseCEScores parses common rerank response envelopes:
//   - Top-level array: [{"index": 0, "score": 0.9}] (TEI)
//   - Cohere/Jina/SiliconFlow/vLLM/Xinference/Qianfan: {"results": [...]}
//   - Voyage AI / OpenAI-style proxy: {"data": [...]}
//   - Alibaba DashScope (native & compatible-api): {"output": {"results": [...]}}
func parseCEScores(raw []byte) ([]ceScoreItem, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("empty rerank response")
	}
	if trimmed[0] == '[' {
		var arr []ceScoreItem
		if err := json.Unmarshal(trimmed, &arr); err != nil {
			return nil, err
		}
		return arr, nil
	}
	var wrap struct {
		Results []ceScoreItem `json:"results"`
		Data    []ceScoreItem `json:"data"`
		Output  *struct {
			Results []ceScoreItem `json:"results"`
		} `json:"output"`
		Code    any    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(trimmed, &wrap); err != nil {
		return nil, err
	}
	if len(wrap.Results) > 0 {
		return wrap.Results, nil
	}
	if len(wrap.Data) > 0 {
		return wrap.Data, nil
	}
	if wrap.Output != nil && len(wrap.Output.Results) > 0 {
		return wrap.Output.Results, nil
	}
	if wrap.Message != "" {
		return nil, fmt.Errorf("rerank provider error: %s", wrap.Message)
	}
	return nil, nil
}
