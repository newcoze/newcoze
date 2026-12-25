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
	"errors"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/knowledge/entity"
	"github.com/newcoze/newcoze/backend/infra/document/parser"
	"github.com/newcoze/newcoze/backend/infra/document/rerank"
	"github.com/newcoze/newcoze/backend/infra/document/rerank/impl/rrf"
	semv "github.com/newcoze/newcoze/backend/pkg/semver"
	"github.com/newcoze/newcoze/backend/types/errno"
)

func TestComputeManifestHashGolden(t *testing.T) {
	mh, err := ComputeManifestHash(nil)
	require.NoError(t, err)
	require.Equal(t, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", mh)
	mh2, err := ComputeManifestHash([]SliceContentHash{
		{SliceID: 1002, ContentHash: strings.Repeat("02", 32)},
		{SliceID: 1001, ContentHash: strings.Repeat("01", 32)},
	})
	require.NoError(t, err)
	require.Equal(t, "16e6cecb7c5fa87a127c400b2116a5c0bbf5b3e34c77ac0e0cc8e89245bc61c6", mh2)
	// 非法 hash 长度报错
	_, err = ComputeManifestHash([]SliceContentHash{{SliceID: 1, ContentHash: "abcd"}})
	require.Error(t, err)
}

func TestNeighborContextAndBoundary(t *testing.T) {
	require.Equal(t, "a\nb\nc", neighborContext("a", "b", "c"))
	require.Equal(t, "x", neighborContext("", "x", ""))
	long := strings.Repeat("长", 1500)
	ctx := neighborContext(long, long, long) // 4503 runes > 4000
	require.Equal(t, long, ctx)
}

func TestBuildDraftSliceFieldsHashIndependentOfContext(t *testing.T) {
	docs := []*schema.Document{
		{Content: "第一段正文", MetaData: map[string]any{"title_path": "第1章"}},
		{Content: "<img src=\"\" data-tos-key=\"BIZ_KNOWLEDGE/a.png\">说明", MetaData: map[string]any{"title_path": "第2章"}},
		{Content: "| 列1 | 列2 |\n|---|---|\n| a | b |", MetaData: map[string]any{
			"block_type": "table", "is_atomic_block": true, "context_text": "表格上下文", "plain_text": "列1 列2 a b",
		}},
	}
	rows, err := buildDraftSliceFields(docs)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	require.Equal(t, sha256Hex(rows[0].Content+"\n"+rows[0].IndexText), rows[0].ContentHash)
	require.Contains(t, rows[0].IndexText, "【第1章】")
	require.NotContains(t, rows[1].IndexText, "<img")
	require.Equal(t, "表格上下文", rows[2].Context)
	require.Equal(t, "列1 列2 a b", rows[2].IndexText)
	require.NotContains(t, rows[2].MetadataJSON, "plain_text")
	require.NotContains(t, rows[2].MetadataJSON, "context_text")
	require.NotContains(t, rows[2].MetadataJSON, "is_atomic_block")

	// 邻居内容不同导致 context_content 不同，但本块 content_hash 不变（邻居不失效）
	solo, err := buildDraftSliceFields([]*schema.Document{{Content: "第一段正文", MetaData: map[string]any{"title_path": "第1章"}}})
	require.NoError(t, err)
	duo, err := buildDraftSliceFields([]*schema.Document{
		{Content: "前置邻居不同"},
		{Content: "第一段正文", MetaData: map[string]any{"title_path": "第1章"}},
	})
	require.NoError(t, err)
	require.NotEqual(t, solo[0].Context, duo[1].Context)
	require.Equal(t, solo[0].ContentHash, duo[1].ContentHash)
	require.NotEqual(t, solo[0].Context, duo[0].ContentHash)
}

func TestNormalizeKnowledgeChunkingAndSemver(t *testing.T) {
	cs, err := normalizeKnowledgeChunking(nil)
	require.NoError(t, err)
	require.EqualValues(t, 800, cs.ChunkSize)
	require.Equal(t, "\n", cs.Separator)
	_, err = normalizeKnowledgeChunking(&entity.ChunkingStrategy{ChunkType: parser.ChunkTypeLeveled})
	require.Error(t, err)

	_, _, _, err = semv.Parse("v1.02.0")
	require.Error(t, err)
	require.Equal(t, "v1.0.0", semv.NextPatch(""))
	require.Equal(t, "v1.2.4", semv.NextPatch("v1.2.3"))
}

func TestParseProfileConfigJSONAndHash(t *testing.T) {
	c1, err := parseProfileConfigJSON("{}")
	require.NoError(t, err)
	h1 := ComputeProfileHash("ark", "m1", 1024, c1)
	// 显式写默认值的 config_json 产生相同 config_hash
	c2, err := parseProfileConfigJSON(`{"base_url":"","max_batch_size":100,"by_azure":false,"api_version":"","api_type":"text_api","backend":1,"project":"","location":"","address":""}`)
	require.NoError(t, err)
	h2 := ComputeProfileHash("ark", "m1", 1024, c2)
	require.Equal(t, h1, h2)
	// 未知字段拒绝
	_, err = parseProfileConfigJSON(`{"baseUrl":"x"}`)
	require.Error(t, err)
	// 尾随 JSON 拒绝
	_, err = parseProfileConfigJSON(`{} {}`)
	require.Error(t, err)
	// 非 http 传非空 address 报错；http 空 address 报错
	err = validateProfileConfigForProvider("ark", c1)
	require.NoError(t, err)
	badAddr := &embeddingProfileConfigJSON{Address: "http://x"}
	require.Error(t, validateProfileConfigForProvider("ark", badAddr))
	httpCfg := &embeddingProfileConfigJSON{}
	require.Error(t, validateProfileConfigForProvider("http", httpCfg))
	httpCfg.Address = "http://emb:8080/embed"
	require.NoError(t, validateProfileConfigForProvider("http", httpCfg))
}

func TestReplaceImageKeysWithSignerKeepsTosKey(t *testing.T) {
	src := `前 <img src="" data-tos-key="BIZ_KNOWLEDGE/a.png"> 后 <img src="" data-tos-key="BIZ_KNOWLEDGE/a.png">`
	calls := 0
	out := replaceImageKeysWithSigner(context.Background(), src, func(_ context.Context, key string) (string, error) {
		calls++
		return "https://cdn.example.com/signed?expire=3600", nil
	})
	require.Equal(t, 1, calls) // 相同 key 只签名一次
	require.Equal(t, 2, strings.Count(out, `data-tos-key="BIZ_KNOWLEDGE/a.png"`))
	require.Contains(t, out, `src="https://cdn.example.com/signed?expire=3600"`)

	// 签名失败保留原标签不报错
	keep := replaceImageKeysWithSigner(context.Background(), src, func(_ context.Context, _ string) (string, error) {
		return "", errors.New("sign fail")
	})
	require.Equal(t, src, keep)
}

func TestRRF1BasedSumScoreWritebackDeterministic(t *testing.T) {
	d1 := func(id string) *rerank.Data {
		return &rerank.Data{Document: &schema.Document{ID: id}}
	}
	ch1 := []*rerank.Data{d1("a"), d1("b"), d1("c")}
	ch2 := []*rerank.Data{d1("b"), d1("d")}
	resp, err := rrf.NewRRFReranker(60).Rerank(context.Background(), &rerank.Request{Data: [][]*rerank.Data{ch1, ch2}})
	require.NoError(t, err)
	// b 在第1通道第2名 1/62 + 第2通道第1名 1/61 ≈ 0.03253，应排第1
	require.Equal(t, "b", resp.SortedData[0].Document.ID)
	require.InDelta(t, 1.0/62.0+1.0/61.0, resp.SortedData[0].Score, 1e-12)
	// 调用方原始 Data.Score 未被改写
	require.EqualValues(t, 0, ch1[0].Score)
	// 非法输入报错
	_, err = rrf.NewRRFReranker(60).Rerank(context.Background(), &rerank.Request{})
	require.Error(t, err)
}

func TestDeterministicOutboxErrSet(t *testing.T) {
	require.True(t, deterministicOutboxErrCodes[errno.ErrKnowledgeInvalidParamCode])
	require.True(t, deterministicOutboxErrCodes[errno.ErrKnowledgeDocOversizeCode])
	require.True(t, deterministicOutboxErrCodes[errno.ErrKnowledgeParserParseFailCode])
	require.False(t, deterministicOutboxErrCodes[errno.ErrKnowledgePutObjectFailCode]) // 105000021 可重试
}
