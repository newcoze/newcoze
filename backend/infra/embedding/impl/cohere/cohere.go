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

package cohere

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	opt "github.com/cloudwego/eino/components/embedding"

	"github.com/newcoze/newcoze/backend/infra/embedding"
	"github.com/newcoze/newcoze/backend/pkg/lang/slices"
)

const defaultBaseURL = "https://api.cohere.com/v2"

// Config configures a Cohere-compatible embedding client (/v2/embed and /v1/embed responses).
type Config struct {
	BaseURL        string
	APIKey         string
	Model          string
	Dimensions     int64
	BatchSize      int
	SendDimensions bool
	InputType      string // Optional explicit override; empty = auto by embedding.PurposeFromContext
	HTTPClient     *http.Client
}

type embedder struct {
	cli            *http.Client
	endpoint       string
	apiKey         string
	model          string
	dim            int64
	batchSize      int
	sendDimensions bool
	inputType      string
}

// NewEmbedder constructs a Cohere-compatible dense embedder.
func NewEmbedder(cfg *Config) (embedding.Embedder, error) {
	if cfg == nil {
		return nil, fmt.Errorf("cohere embedding config is nil")
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		return nil, fmt.Errorf("cohere embedding model is required")
	}
	apiKey := strings.TrimSpace(cfg.APIKey)
	if apiKey == "" {
		return nil, fmt.Errorf("cohere embedding api_key is required")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	endpoint := baseURL
	if !strings.HasSuffix(endpoint, "/embed") {
		endpoint = endpoint + "/embed"
	}
	batchSize := cfg.BatchSize
	if batchSize <= 0 {
		batchSize = 96
	}
	cli := cfg.HTTPClient
	if cli == nil {
		cli = &http.Client{Timeout: 60 * time.Second}
	}
	return &embedder{
		cli:            cli,
		endpoint:       endpoint,
		apiKey:         apiKey,
		model:          model,
		dim:            cfg.Dimensions,
		batchSize:      batchSize,
		sendDimensions: cfg.SendDimensions,
		inputType:      strings.TrimSpace(cfg.InputType),
	}, nil
}

type embedRequest struct {
	Model           string   `json:"model"`
	Texts           []string `json:"texts"`
	InputType       string   `json:"input_type"`
	EmbeddingTypes  []string `json:"embedding_types"`
	OutputDimension *int64   `json:"output_dimension,omitempty"`
}

func (e *embedder) resolveInputType(ctx context.Context) string {
	if e.inputType != "" {
		return e.inputType
	}
	if embedding.PurposeFromContext(ctx) == embedding.PurposeQuery {
		return "search_query"
	}
	return "search_document"
}

func (e *embedder) EmbedStrings(ctx context.Context, texts []string, _ ...opt.Option) ([][]float64, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	out := make([][]float64, 0, len(texts))
	inputType := e.resolveInputType(ctx)
	for _, part := range slices.Chunks(texts, e.batchSize) {
		payload := &embedRequest{
			Model:          e.model,
			Texts:          part,
			InputType:      inputType,
			EmbeddingTypes: []string{"float"},
		}
		if e.sendDimensions && e.dim > 0 {
			d := e.dim
			payload.OutputDimension = &d
		}
		rb, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.endpoint, bytes.NewReader(rb))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		req.Header.Set("Authorization", "Bearer "+e.apiKey)
		vecs, err := e.do(req)
		if err != nil {
			return nil, err
		}
		if len(vecs) != len(part) {
			return nil, fmt.Errorf("cohere embedding count mismatch: got %d, want %d", len(vecs), len(part))
		}
		out = append(out, vecs...)
	}
	return out, nil
}

func (e *embedder) do(req *http.Request) ([][]float64, error) {
	resp, err := e.cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 400 {
			msg = msg[:400]
		}
		return nil, fmt.Errorf("cohere embed http %d: %s", resp.StatusCode, msg)
	}
	var raw struct {
		Embeddings json.RawMessage `json:"embeddings"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("cohere embed decode response failed: %w", err)
	}
	if len(raw.Embeddings) == 0 {
		return nil, fmt.Errorf("cohere embed returned empty embeddings")
	}
	// Support both v2 ({"embeddings": {"float": [[...]]}}) and v1 ({"embeddings": [[...]]}).
	trimmed := bytes.TrimSpace(raw.Embeddings)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var v1 [][]float64
		if err := json.Unmarshal(trimmed, &v1); err != nil {
			return nil, fmt.Errorf("cohere v1 embeddings decode failed: %w", err)
		}
		return v1, nil
	}
	var v2 struct {
		Float [][]float64 `json:"float"`
	}
	if err := json.Unmarshal(trimmed, &v2); err != nil {
		return nil, fmt.Errorf("cohere v2 embeddings decode failed: %w", err)
	}
	return v2.Float, nil
}

func (e *embedder) EmbedStringsHybrid(_ context.Context, _ []string, _ ...opt.Option) ([][]float64, []map[int]float64, error) {
	return nil, nil, fmt.Errorf("[cohereEmbedder] EmbedStringsHybrid not supported")
}

func (e *embedder) Dimensions() int64 {
	if e.dim <= 0 {
		vecs, err := e.EmbedStrings(context.Background(), []string{"test"})
		if err != nil || len(vecs) == 0 {
			return 0
		}
		e.dim = int64(len(vecs[0]))
	}
	return e.dim
}

func (e *embedder) SupportStatus() embedding.SupportStatus {
	return embedding.SupportDense
}
