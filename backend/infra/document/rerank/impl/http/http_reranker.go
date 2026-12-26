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
	"encoding/json"
	"fmt"
	"io"
	stdhttp "net/http"
	"sort"
	"strings"
	"time"

	"github.com/newcoze/newcoze/backend/infra/document/rerank"
	"github.com/newcoze/newcoze/backend/pkg/ssrf"
)

// CrossEncoderReranker 通用 HTTP cross-encoder 客户端，兼容 TEI（数组响应、score 字段）与 vLLM/Xinference（results 包装、relevance_score 字段）。
type CrossEncoderReranker struct {
	endpoint string
	model    string
	apiKey   string
	client   *stdhttp.Client
}

// NewCrossEncoderReranker baseURL 若以 /rerank 结尾则原样使用，否则自动追加 /rerank。
func NewCrossEncoderReranker(baseURL, model, apiKey string) rerank.Reranker {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if !strings.HasSuffix(b, "/rerank") {
		b = b + "/rerank"
	}
	if strings.TrimSpace(model) == "" {
		model = "bge-reranker-v2-m3"
	}
	return &CrossEncoderReranker{
		endpoint: b,
		model:    model,
		apiKey:   apiKey,
		client:   ssrf.NewSafeHTTPClient(10 * time.Second),
	}
}

type ceRequest struct {
	Model     string   `json:"model"`
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
}

type ceScoreItem struct {
	Index          int      `json:"index"`
	RelevanceScore *float64 `json:"relevance_score"`
	Score          *float64 `json:"score"`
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
	bodyBytes, err := json.Marshal(&ceRequest{Model: c.model, Query: req.Query, Documents: docs})
	if err != nil {
		return nil, err
	}
	httpReq, err := stdhttp.NewRequestWithContext(ctx, stdhttp.MethodPost, c.endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(c.apiKey) != "" {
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
	if resp.StatusCode != stdhttp.StatusOK {
		return nil, fmt.Errorf("cross-encoder http status %d: %s", resp.StatusCode, string(raw[:min(len(raw), 512)]))
	}
	items, err := parseCEScores(raw)
	if err != nil {
		return nil, err
	}
	sorted := make([]*rerank.Data, 0, len(items))
	seenIdx := make(map[int]bool, len(items))
	for _, it := range items {
		if it.Index < 0 || it.Index >= len(flat) {
			return nil, fmt.Errorf("cross-encoder returned out-of-range index %d (pool=%d)", it.Index, len(flat))
		}
		if seenIdx[it.Index] {
			return nil, fmt.Errorf("cross-encoder returned duplicate index %d", it.Index)
		}
		seenIdx[it.Index] = true
		score := 0.0
		if it.RelevanceScore != nil {
			score = *it.RelevanceScore
		} else if it.Score != nil {
			score = *it.Score
		} else {
			return nil, fmt.Errorf("cross-encoder item %d missing relevance_score/score", it.Index)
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

func parseCEScores(raw []byte) ([]ceScoreItem, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("empty cross-encoder response")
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
	}
	if err := json.Unmarshal(trimmed, &wrap); err != nil {
		return nil, err
	}
	return wrap.Results, nil
}
