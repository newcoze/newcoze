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
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveRetrievalURL(t *testing.T) {
	assert.Equal(t, "https://rag.example.com/api/retrieval", ResolveRetrievalURL("https://rag.example.com/api"))
	assert.Equal(t, "https://rag.example.com/api/retrieval", ResolveRetrievalURL("https://rag.example.com/api/"))
	assert.Equal(t, "https://rag.example.com/api/retrieval", ResolveRetrievalURL("https://rag.example.com/api/retrieval"))
	assert.Equal(t, "https://rag.example.com/api/retrieval", ResolveRetrievalURL("https://rag.example.com/api/retrieval/"))
}

func TestNormalizeAndValidate(t *testing.T) {
	cfg := &ExternalConfig{
		Endpoint:            "https://rag.example.com/api",
		ExternalKnowledgeID: "kb-123",
	}
	require.NoError(t, NormalizeAndValidate(cfg, false))
	assert.Equal(t, ProtocolDifyExternalV1, cfg.Protocol)
	assert.Equal(t, DefaultTimeoutMs, cfg.TimeoutMs)

	err := NormalizeAndValidate(&ExternalConfig{
		Protocol:            "unknown",
		Endpoint:            "https://rag.example.com",
		ExternalKnowledgeID: "kb-1",
	}, false)
	require.Error(t, err)
}

func TestClientRetrieveSuccess(t *testing.T) {
	var gotAuth, gotPath string
	var gotReq difyRetrieveRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		require.NoError(t, json.NewDecoder(r.Body).Decode(&gotReq))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"records": []map[string]any{
				{
					"content":  "Newcoze supports external knowledge bases.",
					"score":    0.92,
					"title":    "architecture.md",
					"metadata": map[string]any{"source": "wiki"},
				},
			},
		})
	}))
	defer srv.Close()

	client := NewClientWithHTTPClient(srv.Client(), true)
	minScore := 0.5
	records, latency, err := client.Retrieve(context.Background(), &ExternalConfig{
		Endpoint:            srv.URL + "/v1",
		ExternalKnowledgeID: "ext-kb-42",
		TimeoutMs:           5000,
	}, "secret-token", RetrieveParams{
		Query:          "external knowledge",
		TopK:           3,
		ScoreThreshold: &minScore,
	})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, latency.Nanoseconds(), int64(0))
	assert.Equal(t, "Bearer secret-token", gotAuth)
	assert.Equal(t, "/v1/retrieval", gotPath)
	assert.Equal(t, "ext-kb-42", gotReq.KnowledgeID)
	assert.Equal(t, "external knowledge", gotReq.Query)
	assert.Equal(t, 3, gotReq.RetrievalSetting.TopK)
	assert.InDelta(t, 0.5, gotReq.RetrievalSetting.ScoreThreshold, 1e-6)
	require.Len(t, records, 1)
	assert.Equal(t, "architecture.md", records[0].Title)
	assert.Equal(t, "Newcoze supports external knowledge bases.", records[0].Content)
	assert.InDelta(t, 0.92, records[0].Score, 1e-6)
}

func TestClientRetrieveHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error_code": 1002,
			"error_msg":  "invalid api key",
		})
	}))
	defer srv.Close()

	client := NewClientWithHTTPClient(srv.Client(), true)
	_, _, err := client.Retrieve(context.Background(), &ExternalConfig{
		Endpoint:            srv.URL,
		ExternalKnowledgeID: "ext-kb-42",
	}, "bad-key", RetrieveParams{Query: "hello", TopK: 5})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "401")
	assert.Contains(t, err.Error(), "invalid api key")
}
