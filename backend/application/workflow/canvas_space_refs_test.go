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

package workflow

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCollectCanvasSpaceRefIDsNarrowsDatasetParam(t *testing.T) {
	nodes := []map[string]any{
		{
			"data": map[string]any{
				"inputs": map[string]any{
					"datasetParam": []any{
						map[string]any{
							"name": "datasetList",
							"input": map[string]any{
								"value": map[string]any{
									"content": []any{"1001", map[string]any{"id": "1002", "version": "draft"}},
								},
							},
						},
						map[string]any{
							"name": "topKConfig",
							"input": map[string]any{
								"value": map[string]any{
									"content": map[string]any{"id": "999999"},
								},
							},
						},
					},
					"workflow_id": "3003",
				},
			},
		},
	}
	_, dsIDs, _, _, _, _, _ := collectCanvasSpaceRefIDs(nodes)
	require.Contains(t, dsIDs, int64(1001))
	require.Contains(t, dsIDs, int64(1002))
	// datasetParam 子树中非列表参数的 "id" 不应被误收集为知识库 ID
	require.NotContains(t, dsIDs, int64(999999))
}
