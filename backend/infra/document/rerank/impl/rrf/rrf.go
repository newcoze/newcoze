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

package rrf

import (
	"context"
	"fmt"
	"sort"

	"github.com/newcoze/newcoze/backend/infra/document/rerank"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func NewRRFReranker(k int64) rerank.Reranker {
	if k == 0 {
		k = 60
	}
	return &rrfReranker{k}
}

type rrfReranker struct {
	k int64
}

func (r *rrfReranker) Rerank(ctx context.Context, req *rerank.Request) (*rerank.Response, error) {
	if req == nil || req.Data == nil || len(req.Data) == 0 {
		return nil, fmt.Errorf("invalid request: no data provided")
	}
	id2Score := make(map[string]float64)
	id2Data := make(map[string]*rerank.Data)
	for _, resultList := range req.Data {
		for rank, result := range resultList {
			if result == nil || result.Document == nil || result.Document.ID == "" {
				continue
			}
			contrib := 1.0 / (float64(rank+1) + float64(r.k))
			id := result.Document.ID
			id2Score[id] += contrib
			if _, ok := id2Data[id]; !ok {
				cp := *result
				id2Data[id] = &cp
			}
		}
	}
	sorted := make([]*rerank.Data, 0, len(id2Data))
	for id, data := range id2Data {
		data.Score = id2Score[id]
		sorted = append(sorted, data)
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Score != sorted[j].Score {
			return sorted[i].Score > sorted[j].Score
		}
		return sorted[i].Document.ID < sorted[j].Document.ID
	})
	topN := int64(len(sorted))
	if req.TopN != nil && ptr.From(req.TopN) != 0 && ptr.From(req.TopN) < topN {
		topN = ptr.From(req.TopN)
	}
	return &rerank.Response{SortedData: sorted[:topN]}, nil
}
