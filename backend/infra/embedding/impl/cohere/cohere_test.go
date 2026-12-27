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
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/infra/embedding"
)

func TestCohereEmbedder_V2AndPurpose(t *testing.T) {
	var seenInputTypes []string
	var seenOutputDim *int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v2/embed", r.URL.Path)
		require.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))
		var req embedRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		seenInputTypes = append(seenInputTypes, req.InputType)
		seenOutputDim = req.OutputDimension
		_ = json.NewEncoder(w).Encode(map[string]any{
			"embeddings": map[string]any{
				"float": [][]float64{{0.1, 0.2, 0.3}},
			},
		})
	}))
	defer srv.Close()

	emb, err := NewEmbedder(&Config{
		BaseURL:        srv.URL + "/v2",
		APIKey:         "test-key",
		Model:          "embed-v4.0",
		Dimensions:     3,
		BatchSize:      10,
		SendDimensions: true,
	})
	require.NoError(t, err)

	vecs, err := emb.EmbedStrings(embedding.WithPurpose(context.Background(), embedding.PurposeDocument), []string{"doc"})
	require.NoError(t, err)
	require.Len(t, vecs, 1)
	require.Len(t, vecs[0], 3)

	_, err = emb.EmbedStrings(embedding.WithPurpose(context.Background(), embedding.PurposeQuery), []string{"q"})
	require.NoError(t, err)

	require.Equal(t, []string{"search_document", "search_query"}, seenInputTypes)
	require.NotNil(t, seenOutputDim)
	require.Equal(t, int64(3), *seenOutputDim)
}

func TestCohereEmbedder_V1Response(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"embeddings": [][]float64{{1, 2}},
		})
	}))
	defer srv.Close()

	emb, err := NewEmbedder(&Config{
		BaseURL: srv.URL + "/v1",
		APIKey:  "k",
		Model:   "embed-multilingual-v3.0",
	})
	require.NoError(t, err)
	vecs, err := emb.EmbedStrings(context.Background(), []string{"hello"})
	require.NoError(t, err)
	require.Equal(t, [][]float64{{1, 2}}, vecs)
}
