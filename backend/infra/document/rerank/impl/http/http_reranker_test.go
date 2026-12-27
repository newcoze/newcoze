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
	"context"
	"encoding/json"
	"io"
	stdhttp "net/http"
	"net/http/httptest"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/infra/document/rerank"
)

func makeDocs(contents ...string) [][]*rerank.Data {
	items := make([]*rerank.Data, 0, len(contents))
	for i, c := range contents {
		items = append(items, &rerank.Data{
			Document: &schema.Document{
				ID:      string(rune('a' + i)),
				Content: c,
			},
		})
	}
	return [][]*rerank.Data{items}
}

func TestResolveEndpoint(t *testing.T) {
	require.Equal(t, "https://api.cohere.com/v2/rerank", ResolveEndpoint(ProviderCohere, "https://api.cohere.com/v2"))
	require.Equal(t, "https://api.cohere.com/v2/rerank", ResolveEndpoint(ProviderCohere, "https://api.cohere.com/v2/rerank"))
	require.Equal(t, "https://dashscope.aliyuncs.com/compatible-api/v1/reranks", ResolveEndpoint(ProviderCohere, "https://dashscope.aliyuncs.com/compatible-api/v1/reranks"))
	require.Equal(t, defaultDashScopeEndpoint, ResolveEndpoint(ProviderDashScope, ""))
	require.Equal(t, defaultDashScopeEndpoint, ResolveEndpoint(ProviderDashScope, "https://dashscope.aliyuncs.com/api/v1"))
	require.Equal(t, defaultDashScopeEndpoint, ResolveEndpoint(ProviderDashScope, defaultDashScopeEndpoint))
	require.Equal(t, "https://api.voyageai.com/v1/rerank", ResolveEndpoint(ProviderVoyage, ""))
	require.Equal(t, "http://tei:8080/rerank", ResolveEndpoint(ProviderTEI, "http://tei:8080"))
	require.Equal(t, "http://tei:8080/rerank", ResolveEndpoint(ProviderTEI, "http://tei:8080/rerank"))
}

func TestCohereProtocol(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"index":1,"relevance_score":0.95},{"index":0,"relevance_score":0.12}]}`))
	}))
	defer srv.Close()

	rr, err := NewCrossEncoderRerankerWithConfig(CrossEncoderConfig{
		Provider:   ProviderCohere,
		BaseURL:    srv.URL + "/v2",
		Model:      "rerank-v3.5",
		APIKey:     "secret-key",
		HTTPClient: srv.Client(),
	})
	require.NoError(t, err)
	topN := int64(2)
	resp, err := rr.Rerank(context.Background(), &rerank.Request{
		Query: "capital of France",
		Data:  makeDocs("ocean", "Paris"),
		TopN:  &topN,
	})
	require.NoError(t, err)
	require.Equal(t, "/v2/rerank", gotPath)
	require.Equal(t, "Bearer secret-key", gotAuth)
	require.Equal(t, "rerank-v3.5", gotBody["model"])
	require.Equal(t, float64(2), gotBody["top_n"])
	require.Len(t, resp.SortedData, 2)
	require.Equal(t, "b", resp.SortedData[0].Document.ID)
	require.InDelta(t, 0.95, resp.SortedData[0].Score, 1e-9)
}

func TestCohereProtocolParsesDashScopeCompatibleOutput(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"output":{"results":[{"index":1,"relevance_score":0.88},{"index":0,"relevance_score":0.11}]}}`))
	}))
	defer srv.Close()

	rr, err := NewCrossEncoderRerankerWithConfig(CrossEncoderConfig{
		Provider:   ProviderCohere,
		BaseURL:    srv.URL + "/compatible-api/v1/reranks",
		Model:      "qwen3-rerank",
		HTTPClient: srv.Client(),
	})
	require.NoError(t, err)
	resp, err := rr.Rerank(context.Background(), &rerank.Request{
		Query: "q",
		Data:  makeDocs("d0", "d1"),
	})
	require.NoError(t, err)
	require.Equal(t, "/compatible-api/v1/reranks", gotPath)
	require.Equal(t, "b", resp.SortedData[0].Document.ID)
}

func TestDashScopeNativeProtocol(t *testing.T) {
	var gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		gotPath = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = w.Write([]byte(`{"output":{"results":[{"index":1,"relevance_score":0.91},{"index":0,"relevance_score":0.22}]}}`))
	}))
	defer srv.Close()

	rr, err := NewCrossEncoderRerankerWithConfig(CrossEncoderConfig{
		Provider:   ProviderDashScope,
		BaseURL:    srv.URL + "/api/v1",
		Model:      "gte-rerank-v2",
		APIKey:     "sk-dash",
		HTTPClient: srv.Client(),
	})
	require.NoError(t, err)
	topN := int64(1)
	resp, err := rr.Rerank(context.Background(), &rerank.Request{
		Query: "hello",
		Data:  makeDocs("first", "second"),
		TopN:  &topN,
	})
	require.NoError(t, err)
	require.Equal(t, "/api/v1/services/rerank/text-rerank/text-rerank", gotPath)
	inputMap, ok := gotBody["input"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "hello", inputMap["query"])
	paramsMap, ok := gotBody["parameters"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, false, paramsMap["return_documents"])
	require.Equal(t, float64(1), paramsMap["top_n"])
	require.Len(t, resp.SortedData, 1)
	require.Equal(t, "b", resp.SortedData[0].Document.ID)
}

func TestVoyageProtocol(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = w.Write([]byte(`{"object":"list","data":[{"index":1,"relevance_score":0.97},{"index":0,"relevance_score":0.05}]}`))
	}))
	defer srv.Close()

	rr, err := NewCrossEncoderRerankerWithConfig(CrossEncoderConfig{
		Provider:   ProviderVoyage,
		BaseURL:    srv.URL + "/v1",
		Model:      "rerank-2.5",
		APIKey:     "pa-voyage",
		HTTPClient: srv.Client(),
	})
	require.NoError(t, err)
	topN := int64(2)
	resp, err := rr.Rerank(context.Background(), &rerank.Request{
		Query: "capital",
		Data:  makeDocs("ocean", "paris"),
		TopN:  &topN,
	})
	require.NoError(t, err)
	require.Equal(t, float64(2), gotBody["top_k"])
	require.Equal(t, false, gotBody["return_documents"])
	require.Equal(t, "b", resp.SortedData[0].Document.ID)
	require.InDelta(t, 0.97, resp.SortedData[0].Score, 1e-9)
}

func TestTEIProtocol(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = w.Write([]byte(`[{"index":1,"score":0.89},{"index":0,"score":0.04}]`))
	}))
	defer srv.Close()

	rr, err := NewCrossEncoderRerankerWithConfig(CrossEncoderConfig{
		Provider:   ProviderTEI,
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
	})
	require.NoError(t, err)
	resp, err := rr.Rerank(context.Background(), &rerank.Request{
		Query: "what is TEI",
		Data:  makeDocs("unrelated", "text embeddings inference"),
	})
	require.NoError(t, err)
	require.Contains(t, gotBody, "texts")
	require.NotContains(t, gotBody, "documents")
	require.Equal(t, true, gotBody["truncate"])
	require.Equal(t, "b", resp.SortedData[0].Document.ID)
	require.InDelta(t, 0.89, resp.SortedData[0].Score, 1e-9)
}

func TestValidationAndErrorCases(t *testing.T) {
	require.Error(t, ValidateConfig(CrossEncoderConfig{Provider: "unknown", BaseURL: "https://a.com", Model: "m"}))
	require.Error(t, ValidateConfig(CrossEncoderConfig{Provider: ProviderCohere, BaseURL: "not-a-url", Model: "m"}))
	require.Error(t, ValidateConfig(CrossEncoderConfig{Provider: ProviderCohere, BaseURL: "https://a.com", Model: ""}))
	require.NoError(t, ValidateConfig(CrossEncoderConfig{Provider: ProviderTEI, BaseURL: "http://tei:8080", Model: ""}))
	require.NoError(t, ValidateConfig(CrossEncoderConfig{Provider: ProviderDashScope, BaseURL: "", Model: "gte-rerank-v2"}))
	require.Equal(t, DefaultTimeoutSeconds, NormalizeTimeoutSeconds(0))
	require.Equal(t, MinTimeoutSeconds, NormalizeTimeoutSeconds(1))
	require.Equal(t, MaxTimeoutSeconds, NormalizeTimeoutSeconds(999))
}
