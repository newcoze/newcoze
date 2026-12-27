/*
 * Copyright 2025 coze-dev Authors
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

package wrap

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino-ext/components/embedding/gemini"
	einoemb "github.com/cloudwego/eino/components/embedding"

	contract "github.com/newcoze/newcoze/backend/infra/embedding"
	"github.com/newcoze/newcoze/backend/pkg/lang/slices"
)

func NewGeminiEmbedder(ctx context.Context, config *gemini.EmbeddingConfig, dimensions int64, batchSize int) (contract.Embedder, error) {
	emb, err := gemini.NewEmbedder(ctx, config)
	if err != nil {
		return nil, err
	}
	return &denseOnlyWrap{dims: dimensions, batchSize: batchSize, Embedder: emb}, nil
}

// NewPurposeAwareGeminiEmbedder builds paired RETRIEVAL_DOCUMENT and RETRIEVAL_QUERY
// embedders over the same genai.Client and dispatches based on embedding.PurposeFromContext(ctx).
func NewPurposeAwareGeminiEmbedder(ctx context.Context, base *gemini.EmbeddingConfig, dimensions int64, batchSize int) (contract.Embedder, error) {
	docCfg := *base
	docCfg.TaskType = "RETRIEVAL_DOCUMENT"
	docEmb, err := gemini.NewEmbedder(ctx, &docCfg)
	if err != nil {
		return nil, err
	}
	queryCfg := *base
	queryCfg.TaskType = "RETRIEVAL_QUERY"
	queryEmb, err := gemini.NewEmbedder(ctx, &queryCfg)
	if err != nil {
		return nil, err
	}
	if batchSize <= 0 {
		batchSize = 100
	}
	return &purposeGeminiWrap{
		dims:      dimensions,
		batchSize: batchSize,
		docEmb:    docEmb,
		queryEmb:  queryEmb,
	}, nil
}

type purposeGeminiWrap struct {
	dims      int64
	batchSize int
	docEmb    einoemb.Embedder
	queryEmb  einoemb.Embedder
}

func (g *purposeGeminiWrap) EmbedStrings(ctx context.Context, texts []string, opts ...einoemb.Option) ([][]float64, error) {
	target := g.docEmb
	if contract.PurposeFromContext(ctx) == contract.PurposeQuery {
		target = g.queryEmb
	}
	resp := make([][]float64, 0, len(texts))
	for _, part := range slices.Chunks(texts, g.batchSize) {
		partResult, err := target.EmbedStrings(ctx, part, opts...)
		if err != nil {
			return nil, err
		}
		resp = append(resp, partResult...)
	}
	return resp, nil
}

func (g *purposeGeminiWrap) EmbedStringsHybrid(_ context.Context, _ []string, _ ...einoemb.Option) ([][]float64, []map[int]float64, error) {
	return nil, nil, fmt.Errorf("[purposeGeminiWrap] EmbedStringsHybrid not support")
}

func (g *purposeGeminiWrap) Dimensions() int64 {
	if g.dims <= 0 {
		embeddings, err := g.docEmb.EmbedStrings(context.Background(), []string{"test"})
		if err != nil || len(embeddings) == 0 {
			return 0
		}
		g.dims = int64(len(embeddings[0]))
	}
	return g.dims
}

func (g *purposeGeminiWrap) SupportStatus() contract.SupportStatus {
	return contract.SupportDense
}
