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

package service

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/infra/document/rerank"
	"github.com/newcoze/newcoze/backend/infra/storage"
)

type packFakeStorage struct {
	storage.Storage
}

func (packFakeStorage) GetObjectUrl(_ context.Context, key string, _ ...storage.GetOptFn) (string, error) {
	return "https://oss.example.com/" + key + "?signed=1", nil
}

func TestPackResultsFieldsAndOrder(t *testing.T) {
	k := &knowledgeSVC{storage: packFakeStorage{}}
	docs := []*rerank.Data{
		{Document: &schema.Document{ID: "2002", Content: "idx2", MetaData: map[string]any{
			"slice_id": int64(2002), "knowledge_id": int64(11), "document_id": int64(101), "document_name": "b.txt",
			"content": "正文二", "context_content": "上下文二", "content_hash": "abc2", "char_count": int64(3), "sequence": int64(2),
			"block_type": "text", "release_id": int64(77), "version": "v1.0.0", "manifest_hash": "mh77",
		}}, Score: 0.88},
		{Document: &schema.Document{ID: "1001", Content: "idx1", MetaData: map[string]any{
			"slice_id": int64(1001), "knowledge_id": int64(11), "document_id": int64(102), "document_name": "a.txt",
			"content": `图 <img src="" data-tos-key="BIZ_KNOWLEDGE/x.png">`, "context_content": "", "content_hash": "abc1", "char_count": int64(10), "sequence": int64(1),
			"block_type": "text", "release_id": int64(77), "version": "v1.0.0", "manifest_hash": "mh77",
		}}, Score: 0.66},
	}
	out := k.packResults(context.Background(), docs)
	require.Len(t, out, 2)
	// 顺序严格保持输入顺序（不在 packResults 内部重排）
	require.EqualValues(t, 2002, out[0].Slice.ID)
	require.Equal(t, "正文二", out[0].Content)
	require.Equal(t, "上下文二", out[0].ContextContent)
	require.EqualValues(t, 77, out[0].Slice.ReleaseID)
	require.Equal(t, "v1.0.0", out[0].Slice.ReleaseVersion)
	require.Equal(t, "mh77", out[0].Slice.ManifestHash)
	require.Equal(t, "abc2", out[0].Slice.ContentHash)
	require.EqualValues(t, 0.88, out[0].Score)
	require.Equal(t, "text", out[0].Slice.Extra["block_type"])
	// 第二项 context_content 为空回退 content，且图片 src 已替换为预签名 URL 并保留 data-tos-key
	require.NotEmpty(t, out[1].ContextContent)
	require.Contains(t, out[1].Content, `src="https://oss.example.com/BIZ_KNOWLEDGE/x.png?signed=1"`)
	require.Contains(t, out[1].Content, `data-tos-key="BIZ_KNOWLEDGE/x.png"`)
	require.Equal(t, "v1.0.0", out[1].Slice.ReleaseVersion)
	require.NotNil(t, out[1].Slice.RawContent[0].Text)
}

func TestGateCaseHitStats(t *testing.T) {
	expected := map[int64]bool{10: true, 20: true}
	h, r, rc := caseHitStats([]int64{30, 20, 10}, expected)
	require.EqualValues(t, 1, h)
	require.InDelta(t, 0.5, r, 1e-9)
	require.InDelta(t, 1.0, rc, 1e-9)

	h, r, rc = caseHitStats([]int64{30, 20, 40}, expected)
	require.EqualValues(t, 1, h)
	require.InDelta(t, 0.5, r, 1e-9)
	require.InDelta(t, 0.5, rc, 1e-9)

	h, r, rc = caseHitStats([]int64{30, 40}, expected)
	require.EqualValues(t, 0, h)
	require.EqualValues(t, 0, r)
	require.EqualValues(t, 0, rc)
}
