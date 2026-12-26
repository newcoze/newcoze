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

package extknowledge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/newcoze/newcoze/backend/pkg/ssrf"
)

const (
	// ProtocolDifyExternalV1 is the de facto standard External Knowledge API protocol
	// (POST {endpoint}/retrieval with Bearer token authentication).
	ProtocolDifyExternalV1 = "dify_external_v1"

	DefaultTimeoutMs = 15000
	MinTimeoutMs     = 1000
	MaxTimeoutMs     = 60000

	maxResponseBytes = 8 << 20 // 8 MiB
)

// ExternalConfig holds non-secret configuration for an external knowledge base.
type ExternalConfig struct {
	Protocol            string            `json:"protocol"`
	Endpoint            string            `json:"endpoint"`
	ExternalKnowledgeID string            `json:"external_knowledge_id"`
	TimeoutMs           int               `json:"timeout_ms,omitempty"`
	ScoreThreshold      *float64          `json:"score_threshold,omitempty"`
	Headers             map[string]string `json:"headers,omitempty"`
}

// RetrieveParams controls a single retrieval request against an external knowledge base.
type RetrieveParams struct {
	Query          string
	TopK           int
	ScoreThreshold *float64
}

// RetrieveRecord represents one returned chunk from a Dify External Knowledge API endpoint.
type RetrieveRecord struct {
	Content  string         `json:"content"`
	Score    float64        `json:"score"`
	Title    string         `json:"title"`
	Metadata map[string]any `json:"metadata"`
}

// NormalizeAndValidate normalizes defaults and validates ExternalConfig.
func NormalizeAndValidate(cfg *ExternalConfig, checkSSRF bool) error {
	if cfg == nil {
		return fmt.Errorf("external_config is required")
	}
	cfg.Protocol = strings.TrimSpace(cfg.Protocol)
	if cfg.Protocol == "" {
		cfg.Protocol = ProtocolDifyExternalV1
	}
	if cfg.Protocol != ProtocolDifyExternalV1 {
		return fmt.Errorf("unsupported external knowledge protocol: %s", cfg.Protocol)
	}
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	if cfg.Endpoint == "" {
		return fmt.Errorf("endpoint is required")
	}
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("endpoint must be a valid http(s) URL")
	}
	if checkSSRF {
		if err := ssrf.ValidateURL(cfg.Endpoint); err != nil {
			return fmt.Errorf("endpoint blocked by SSRF policy: %w", err)
		}
	}
	cfg.ExternalKnowledgeID = strings.TrimSpace(cfg.ExternalKnowledgeID)
	if cfg.ExternalKnowledgeID == "" {
		return fmt.Errorf("external_knowledge_id is required")
	}
	if len([]rune(cfg.ExternalKnowledgeID)) > 256 {
		return fmt.Errorf("external_knowledge_id length must be <= 256")
	}
	if cfg.TimeoutMs == 0 {
		cfg.TimeoutMs = DefaultTimeoutMs
	}
	if cfg.TimeoutMs < MinTimeoutMs || cfg.TimeoutMs > MaxTimeoutMs {
		return fmt.Errorf("timeout_ms must be in %d..%d", MinTimeoutMs, MaxTimeoutMs)
	}
	if cfg.ScoreThreshold != nil && (*cfg.ScoreThreshold < 0 || *cfg.ScoreThreshold > 1) {
		return fmt.Errorf("score_threshold must be in 0..1")
	}
	return nil
}

// ResolveRetrievalURL builds the final POST URL for Dify External Knowledge API.
// If the configured endpoint already ends with "/retrieval", it is used as-is;
// otherwise "/retrieval" is appended.
func ResolveRetrievalURL(endpoint string) string {
	base := strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if strings.HasSuffix(strings.ToLower(base), "/retrieval") {
		return base
	}
	return base + "/retrieval"
}

// Client invokes external knowledge base retrieval endpoints.
type Client struct {
	httpClient *http.Client
	skipSSRF   bool
}

// NewClient creates a production Client guarded by SSRF protection.
func NewClient() *Client {
	return &Client{}
}

// NewClientWithHTTPClient creates a Client with a custom http.Client (for unit tests).
func NewClientWithHTTPClient(hc *http.Client, skipSSRF bool) *Client {
	return &Client{httpClient: hc, skipSSRF: skipSSRF}
}

type difyRetrieveRequest struct {
	KnowledgeID      string                `json:"knowledge_id"`
	Query            string                `json:"query"`
	RetrievalSetting difyRetrievalSetting  `json:"retrieval_setting"`
}

type difyRetrievalSetting struct {
	TopK           int     `json:"top_k"`
	ScoreThreshold float64 `json:"score_threshold"`
}

type difyRetrieveResponse struct {
	Records   []RetrieveRecord `json:"records"`
	ErrorCode int              `json:"error_code,omitempty"`
	ErrorMsg  string           `json:"error_msg,omitempty"`
}

// Retrieve executes a retrieval request against the external knowledge base.
func (c *Client) Retrieve(ctx context.Context, cfg *ExternalConfig, apiKey string, params RetrieveParams) ([]RetrieveRecord, time.Duration, error) {
	if cfg == nil {
		return nil, 0, fmt.Errorf("external_config is required")
	}
	cfgCopy := *cfg
	if err := NormalizeAndValidate(&cfgCopy, !c.skipSSRF); err != nil {
		return nil, 0, err
	}
	topK := params.TopK
	if topK <= 0 {
		topK = 5
	}
	scoreThreshold := 0.0
	if params.ScoreThreshold != nil && *params.ScoreThreshold > 0 {
		scoreThreshold = *params.ScoreThreshold
	} else if cfgCopy.ScoreThreshold != nil && *cfgCopy.ScoreThreshold > 0 {
		scoreThreshold = *cfgCopy.ScoreThreshold
	}

	targetURL := ResolveRetrievalURL(cfgCopy.Endpoint)
	if !c.skipSSRF {
		if err := ssrf.ValidateURL(targetURL); err != nil {
			return nil, 0, fmt.Errorf("endpoint blocked by SSRF policy: %w", err)
		}
	}

	payload := difyRetrieveRequest{
		KnowledgeID: cfgCopy.ExternalKnowledgeID,
		Query:       params.Query,
		RetrievalSetting: difyRetrievalSetting{
			TopK:           topK,
			ScoreThreshold: scoreThreshold,
		},
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, fmt.Errorf("marshal external retrieve request: %w", err)
	}

	timeout := time.Duration(cfgCopy.TimeoutMs) * time.Millisecond
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, targetURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, 0, fmt.Errorf("build external retrieve request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	if trimmedKey := strings.TrimSpace(apiKey); trimmedKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+trimmedKey)
	}
	for k, v := range cfgCopy.Headers {
		kl := strings.ToLower(strings.TrimSpace(k))
		if kl == "" || kl == "authorization" || kl == "host" || kl == "content-type" {
			continue
		}
		httpReq.Header.Set(strings.TrimSpace(k), v)
	}

	hc := c.httpClient
	if hc == nil {
		hc = ssrf.NewSafeHTTPClient(timeout)
	}

	start := time.Now()
	resp, err := hc.Do(httpReq)
	latency := time.Since(start)
	if err != nil {
		return nil, latency, fmt.Errorf("external knowledge request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, latency, fmt.Errorf("read external knowledge response: %w", err)
	}

	var parsed difyRetrieveResponse
	unmarshalErr := json.Unmarshal(respBytes, &parsed)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errMsg := ""
		if unmarshalErr == nil && parsed.ErrorMsg != "" {
			errMsg = fmt.Sprintf("code=%d msg=%s", parsed.ErrorCode, parsed.ErrorMsg)
		} else {
			errMsg = strings.TrimSpace(string(respBytes))
		}
		if len(errMsg) > 512 {
			errMsg = errMsg[:512] + "..."
		}
		return nil, latency, fmt.Errorf("external knowledge HTTP %d: %s", resp.StatusCode, errMsg)
	}
	if unmarshalErr != nil {
		return nil, latency, fmt.Errorf("invalid JSON response from external knowledge endpoint: %w", unmarshalErr)
	}
	if parsed.ErrorCode != 0 && parsed.ErrorMsg != "" {
		return nil, latency, fmt.Errorf("external knowledge error %d: %s", parsed.ErrorCode, parsed.ErrorMsg)
	}
	return parsed.Records, latency, nil
}
