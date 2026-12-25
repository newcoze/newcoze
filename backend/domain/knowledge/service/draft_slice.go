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
	"crypto/sha256"
	"encoding/hex"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/bytedance/sonic"
	"github.com/cloudwego/eino/schema"

	knowledgeModel "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	"github.com/newcoze/newcoze/backend/domain/knowledge/entity"
	"github.com/newcoze/newcoze/backend/infra/document/parser"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

const (
	MaxSlicesPerDocument       = 20000
	MaxTotalRunesPerDocument   = 20000000
	maxContextRunes            = 4000
	defaultManualSlicePageSize = 20
	maxManualSlicePageSize     = 100
)

var htmlImgTagRe = regexp.MustCompile(`<img[^>]*>`)

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func stripHTMLImgTags(s string) string {
	return strings.TrimSpace(htmlImgTagRe.ReplaceAllString(s, ""))
}

// neighborContext 按 7.3 定稿计算普通文本块邻窗上下文：TrimSpace(prev + "\n" + cur + "\n" + next)，超 4000 rune 退化为自身。
func neighborContext(prev, cur, next string) string {
	parts := make([]string, 0, 3)
	if prev != "" {
		parts = append(parts, prev)
	}
	parts = append(parts, cur)
	if next != "" {
		parts = append(parts, next)
	}
	ctx := strings.TrimSpace(strings.Join(parts, "\n"))
	if utf8.RuneCountInString(ctx) > maxContextRunes {
		return strings.TrimSpace(cur)
	}
	return ctx
}

type draftSliceInput struct {
	Content      string
	Context      string
	IndexText    string
	ContentHash  string
	MetadataJSON string
	BlockType    string
	CharCount    int64
	TokenCount   int64
}

func metaStr(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return s
	}
	return ""
}

// buildDraftSliceFields 计算解析结果落库字段（纯函数，不调用外部模型/存储）。
// content_hash = sha256Hex(content + "\n" + index_text)，不含 context_content，保证邻居 context_content 变化不失效邻居向量。
func buildDraftSliceFields(docs []*schema.Document) ([]draftSliceInput, error) {
	filtered := make([]*schema.Document, 0, len(docs))
	for _, d := range docs {
		if d == nil || strings.TrimSpace(d.Content) == "" {
			continue
		}
		filtered = append(filtered, d)
	}
	if len(filtered) == 0 {
		return nil, errorx.New(errno.ErrKnowledgeParserParseFailCode, errorx.KV("msg", "parse produced zero non-empty slices"))
	}
	if len(filtered) > MaxSlicesPerDocument {
		return nil, errorx.New(errno.ErrKnowledgeDocOversizeCode, errorx.KV("msg", "document slices exceed 20000 limit"))
	}
	totalRunes := 0
	for _, d := range filtered {
		totalRunes += utf8.RuneCountInString(d.Content)
	}
	if totalRunes > MaxTotalRunesPerDocument {
		return nil, errorx.New(errno.ErrKnowledgeDocOversizeCode, errorx.KV("msg", "document total characters exceed 20000000 limit"))
	}

	out := make([]draftSliceInput, len(filtered))
	contents := make([]string, len(filtered))
	blockTypes := make([]string, len(filtered))
	contexts := make([]string, len(filtered))
	for i, d := range filtered {
		m := make(map[string]any, len(d.MetaData))
		for k, v := range d.MetaData {
			m[k] = v
		}
		bt := metaStr(m, "block_type")
		if bt == "" {
			bt = "text"
		}
		ctxText := metaStr(m, "context_text")
		plainText := metaStr(m, "plain_text")
		delete(m, "context_text")
		delete(m, "plain_text")
		delete(m, "is_atomic_block")
		titlePath := metaStr(m, "title_path")
		titlePrefix := ""
		if titlePath != "" {
			titlePrefix = "【" + titlePath + "】\n"
		}
		metaJSON, err := sonic.Marshal(m)
		if err != nil {
			return nil, errorx.New(errno.ErrKnowledgeParseJSONCode, errorx.KV("msg", err.Error()))
		}
		ct := d.Content
		var indexText string
		switch bt {
		case "table":
			if plainText == "" {
				plainText = ct
			}
			indexText = titlePrefix + strings.TrimSpace(plainText)
			if ctxText == "" {
				ctxText = ct
			}
			contexts[i] = ctxText
		case "image":
			if ctxText == "" {
				ctxText = "[image]"
			}
			indexText = titlePrefix + ctxText
			contexts[i] = ctxText
		default:
			bt = "text"
			indexText = titlePrefix + stripHTMLImgTags(ct)
			if strings.TrimSpace(indexText) == "" {
				indexText = titlePrefix + strings.TrimSpace(ct)
			}
		}
		chars := int64(utf8.RuneCountInString(ct))
		contents[i] = ct
		blockTypes[i] = bt
		out[i] = draftSliceInput{
			Content:      ct,
			IndexText:    strings.TrimSpace(indexText),
			ContentHash:  sha256Hex(ct + "\n" + strings.TrimSpace(indexText)),
			MetadataJSON: string(metaJSON),
			BlockType:    bt,
			CharCount:    chars,
			TokenCount:   int64(math.Ceil(float64(utf8.RuneCountInString(indexText)) / 2.0)),
		}
	}
	for i := range out {
		if blockTypes[i] != "text" {
			out[i].Context = contexts[i]
			continue
		}
		prev, next := "", ""
		if i > 0 {
			prev = contents[i-1]
		}
		if i+1 < len(contents) {
			next = contents[i+1]
		}
		out[i].Context = neighborContext(prev, out[i].Content, next)
	}
	return out, nil
}

// normalizeKnowledgeChunking 归一化分段策略：仅允许 Default(0)/Custom(1)，Overlap 为百分比 0..99，返回规范副本。
func normalizeKnowledgeChunking(cs *entity.ChunkingStrategy) (*entity.ChunkingStrategy, error) {
	res := getDefaultChunkStrategy()
	if cs != nil {
		res = &entity.ChunkingStrategy{
			ChunkType:       cs.ChunkType,
			ChunkSize:       cs.ChunkSize,
			Separator:       cs.Separator,
			Overlap:         cs.Overlap,
			TrimSpace:       cs.TrimSpace,
			TrimURLAndEmail: cs.TrimURLAndEmail,
			MaxDepth:        cs.MaxDepth,
			SaveTitle:       cs.SaveTitle,
		}
	}
	if res.ChunkType != parser.ChunkTypeDefault && res.ChunkType != parser.ChunkTypeCustom {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "chunk_type must be 0 (default) or 1 (custom)"))
	}
	if res.ChunkSize <= 0 {
		res.ChunkSize = 800
	}
	if res.ChunkSize > 100000 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "max_tokens must be <= 100000"))
	}
	if res.Separator == "" {
		res.Separator = "\n"
	}
	if res.Overlap < 0 || res.Overlap >= 100 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "overlap must be percentage in 0..99"))
	}
	return res, nil
}

func extractSingleText(raw []*knowledgeModel.SliceContent) string {
	if len(raw) == 0 || raw[0] == nil || raw[0].Text == nil {
		return ""
	}
	return strings.TrimSpace(*raw[0].Text)
}

type draftSliceRow struct {
	ID             int64  `gorm:"column:id"`
	KnowledgeID    int64  `gorm:"column:knowledge_id"`
	DocumentID     int64  `gorm:"column:document_id"`
	SpaceID        int64  `gorm:"column:space_id"`
	Sequence       int64  `gorm:"column:sequence"`
	Content        string `gorm:"column:content"`
	ContextContent string `gorm:"column:context_content"`
	IndexText      string `gorm:"column:index_text"`
	ContentHash    string `gorm:"column:content_hash"`
	CharCount      int64  `gorm:"column:char_count"`
	CreatorID      int64  `gorm:"column:creator_id"`
	CreatedAt      int64  `gorm:"column:created_at"`
	UpdatedAt      int64  `gorm:"column:updated_at"`
	EmbeddingReady bool   `gorm:"column:embedding_ready"`
	BlockType      string `gorm:"column:block_type"`
	Hit            int64  `gorm:"column:hit"`
}

const draftSliceSelectCols = `s.id, s.knowledge_id, s.document_id, s.space_id, s.sequence, s.content, s.context_content,
	s.index_text, s.content_hash, s.char_count, s.creator_id, s.created_at, s.updated_at,
	(s.embedding IS NOT NULL AND s.embedding_profile_id = COALESCE(k.embedding_profile_id, 0)) AS embedding_ready,
	COALESCE(s.metadata->>'block_type', 'text') AS block_type,
	COALESCE(h.hit, 0) AS hit`

const draftSliceJoinKB = ` FROM knowledge_draft_slice s
	LEFT JOIN knowledge k ON k.id = s.knowledge_id
	LEFT JOIN knowledge_slice_hit_stat h ON h.release_id = 0 AND h.slice_id = s.id `

func (k *knowledgeSVC) toEntitySlice(r *draftSliceRow) *entity.Slice {
	ct := r.Content
	status := knowledgeModel.SliceStatusInit
	if r.EmbeddingReady {
		status = knowledgeModel.SliceStatusFinishStore
	}
	if !r.EmbeddingReady {
		// 文档已失败时前端显示失败状态（仅按向量是否就绪做基础区分即可）。
		status = knowledgeModel.SliceStatusInit
	}
	return &entity.Slice{
		Info: knowledgeModel.Info{
			ID:          r.ID,
			SpaceID:     r.SpaceID,
			CreatorID:   r.CreatorID,
			CreatedAtMs: r.CreatedAt,
			UpdatedAtMs: r.UpdatedAt,
		},
		KnowledgeID:    r.KnowledgeID,
		DocumentID:     r.DocumentID,
		Sequence:       r.Sequence,
		CharCount:      r.CharCount,
		SliceStatus:    status,
		Hit:            r.Hit,
		ContextContent: r.ContextContent,
		ContentHash:    r.ContentHash,
		EmbeddingReady: r.EmbeddingReady,
		RawContent: []*knowledgeModel.SliceContent{{
			Type: knowledgeModel.SliceContentTypeText,
			Text: &ct,
		}},
		Extra: map[string]string{
			"content_hash": r.ContentHash,
			"block_type":   r.BlockType,
		},
	}
}

func (k *knowledgeSVC) GetSlice(ctx context.Context, request *GetSliceRequest) (*GetSliceResponse, error) {
	if request == nil || request.SliceID <= 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "slice_id is required"))
	}
	rows := make([]*draftSliceRow, 0, 1)
	err := k.db.WithContext(ctx).Raw(`SELECT `+draftSliceSelectCols+draftSliceJoinKB+` WHERE s.id = ?`, request.SliceID).Scan(&rows).Error
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	if len(rows) == 0 {
		return nil, errorx.New(errno.ErrKnowledgeSliceNotExistCode, errorx.KV("msg", "slice not found in draft"))
	}
	return &GetSliceResponse{Slice: k.toEntitySlice(rows[0])}, nil
}

func (k *knowledgeSVC) MGetSlice(ctx context.Context, request *MGetSliceRequest) (*MGetSliceResponse, error) {
	if request == nil || len(request.SliceIDs) == 0 {
		return &MGetSliceResponse{Slices: []*entity.Slice{}}, nil
	}
	rows := make([]*draftSliceRow, 0, len(request.SliceIDs))
	err := k.db.WithContext(ctx).Raw(`SELECT `+draftSliceSelectCols+draftSliceJoinKB+` WHERE s.id IN ?`, request.SliceIDs).Scan(&rows).Error
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	out := make([]*entity.Slice, 0, len(rows))
	for _, r := range rows {
		out = append(out, k.toEntitySlice(r))
	}
	return &MGetSliceResponse{Slices: out}, nil
}

func (k *knowledgeSVC) ListSlice(ctx context.Context, request *ListSliceRequest) (*ListSliceResponse, error) {
	if request == nil || ((request.KnowledgeID == nil || *request.KnowledgeID <= 0) && (request.DocumentID == nil || *request.DocumentID <= 0)) {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "knowledge_id or document_id is required"))
	}
	offset := request.Offset
	if offset <= 0 {
		offset = request.Sequence
	}
	if offset < 0 {
		offset = 0
	}
	limit := request.Limit
	if limit <= 0 {
		limit = defaultManualSlicePageSize
	}
	if limit > maxManualSlicePageSize {
		limit = maxManualSlicePageSize
	}
	conds := []string{"1 = 1"}
	countArgs := make([]any, 0, 2)
	if request.DocumentID != nil && *request.DocumentID > 0 {
		conds = append(conds, "s.document_id = ?")
		countArgs = append(countArgs, *request.DocumentID)
	} else {
		conds = append(conds, "s.knowledge_id = ?")
		countArgs = append(countArgs, *request.KnowledgeID)
	}
	if request.Keyword != nil && strings.TrimSpace(*request.Keyword) != "" {
		kw := strings.TrimSpace(*request.Keyword)
		conds = append(conds, "position(lower(?) in lower(s.content)) > 0")
		countArgs = append(countArgs, kw)
	}
	whereClause := strings.Join(conds, " AND ")
	var total int64
	if err := k.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM knowledge_draft_slice s WHERE `+whereClause, countArgs...).Scan(&total).Error; err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	queryArgs := append(append([]any{}, countArgs...), limit, offset)
	rows := make([]*draftSliceRow, 0)
	err := k.db.WithContext(ctx).Raw(`SELECT `+draftSliceSelectCols+draftSliceJoinKB+
		` WHERE `+whereClause+` ORDER BY s.sequence ASC, s.id ASC LIMIT ? OFFSET ?`, queryArgs...).Scan(&rows).Error
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	slicesOut := make([]*entity.Slice, 0, len(rows))
	for _, r := range rows {
		slicesOut = append(slicesOut, k.toEntitySlice(r))
	}
	return &ListSliceResponse{
		Total:   int(total),
		Slices:  slicesOut,
		HasMore: int64(offset)+int64(len(rows)) < total,
	}, nil
}
