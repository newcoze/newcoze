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
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	einoParser "github.com/cloudwego/eino/components/document/parser"
	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/knowledge/entity"
	"github.com/newcoze/newcoze/backend/domain/knowledge/internal/convert"
	"github.com/newcoze/newcoze/backend/infra/document"
	"github.com/newcoze/newcoze/backend/infra/document/parser"
	"github.com/newcoze/newcoze/backend/infra/embedding"
	"github.com/newcoze/newcoze/backend/infra/eventbus"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type chunk struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Type string `json:"type"`
}

type chunkResult struct {
	Chunks []*chunk `json:"chunks"`
}

var deterministicOutboxErrCodes = map[int32]bool{
	errno.ErrKnowledgeInvalidParamCode:    true, // 105000000
	errno.ErrKnowledgeDocOversizeCode:     true, // 105000017
	errno.ErrKnowledgeParserParseFailCode: true, // 105000030
}

// HandleMessage 消费 knowledge topic：支持新 KnowledgeOutboxEvent（event_type 非空）与旧文档预览 Review 事件。
func (k *knowledgeSVC) HandleMessage(ctx context.Context, msg *eventbus.Message) error {
	if msg == nil || len(msg.Body) == 0 {
		return nil
	}
	var probe struct {
		EventType string `json:"event_type"`
	}
	_ = sonic.Unmarshal(msg.Body, &probe)
	if probe.EventType == "" {
		// 兼容旧预览事件（entity.Event.Type 字段名大写或小写均可被 encoding/json 匹配）。
		var legacy entity.Event
		if err := sonic.Unmarshal(msg.Body, &legacy); err == nil && legacy.Type == entity.EventTypeDocumentReview {
			return k.documentReviewEventHandler(ctx, &legacy)
		}
		logs.CtxInfof(ctx, "[knowledge-outbox] skip legacy/unknown message id=%d", msg.ID)
		return nil
	}

	var ev KnowledgeOutboxEvent
	if err := sonic.Unmarshal(msg.Body, &ev); err != nil || ev.KnowledgeID <= 0 {
		logs.CtxErrorf(ctx, "[knowledge-outbox] invalid payload id=%d err=%v, skip", msg.ID, err)
		return nil
	}
	// KB 已删除或不存在：直接 ack 跳过，避免同 sharding_key 毒丸阻塞。
	var kbCnt int64
	if err := k.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM knowledge WHERE id = ? AND deleted_at IS NULL", ev.KnowledgeID).Scan(&kbCnt).Error; err != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	if kbCnt == 0 {
		return nil
	}

	var err error
	switch ev.EventType {
	case OutboxEventIndexDocument:
		err = k.handleIndexDocument(ctx, &ev)
	case OutboxEventEmbedSlices:
		err = k.handleEmbedSlices(ctx, &ev)
	case OutboxEventReembedKB:
		err = k.handleReembedKB(ctx, &ev)
	default:
		logs.CtxErrorf(ctx, "[knowledge-outbox] unknown event_type=%s id=%d, skip", ev.EventType, msg.ID)
		return nil
	}
	if err == nil {
		return nil
	}
	if k.classifyAndMaybeMarkFailed(ctx, &ev, err) {
		return nil
	}
	if msg.MaxRetries > 0 && msg.RetryCount+1 >= msg.MaxRetries {
		k.markDocsFailed(ctx, &ev, err)
	}
	return err
}

func (k *knowledgeSVC) classifyAndMaybeMarkFailed(ctx context.Context, ev *KnowledgeOutboxEvent, err error) bool {
	var se errorx.StatusError
	if errors.As(err, &se) && deterministicOutboxErrCodes[int32(se.Code())] {
		logs.CtxErrorf(ctx, "[knowledge-outbox] deterministic failure kb=%d doc=%d code=%d err=%v", ev.KnowledgeID, ev.DocumentID, se.Code(), err)
		k.markDocsFailed(ctx, ev, err)
		return true
	}
	return false
}

func (k *knowledgeSVC) markDocsFailed(ctx context.Context, ev *KnowledgeOutboxEvent, cause error) {
	errText := "unknown error"
	if cause != nil {
		errText = cause.Error()
	}
	if len([]rune(errText)) > 480 {
		errText = string([]rune(errText)[:480])
	}
	now := time.Now().UnixMilli()
	execErr := k.db.WithContext(ctx).Exec(`UPDATE knowledge_document
		SET status = 9, fail_reason = ?, updated_at = ?
		WHERE knowledge_id = ? AND deleted_at IS NULL AND status = 4 AND (? = 0 OR id = ?)`,
		errText, now, ev.KnowledgeID, ev.DocumentID, ev.DocumentID).Error
	if execErr != nil {
		logs.CtxErrorf(ctx, "[knowledge-outbox] markDocsFailed failed kb=%d doc=%d err=%v", ev.KnowledgeID, ev.DocumentID, execErr)
	}
}

// convergeDocumentStatusTx 5.4.2 与 10.3.3 共用的唯一文档状态收敛 SQL（单语句原子执行）。
func (k *knowledgeSVC) convergeDocumentStatusTx(ctx context.Context, tx *gorm.DB, docID, doneRev, profileID int64) error {
	now := time.Now().UnixMilli()
	return tx.WithContext(ctx).Exec(`UPDATE knowledge_document d
		SET indexed_draft_rev = CASE WHEN v.all_ready AND d.draft_rev <= ? THEN GREATEST(d.indexed_draft_rev, ?) ELSE d.indexed_draft_rev END,
		    slice_count = v.cnt,
		    char_count = v.chars,
		    status = CASE WHEN v.all_ready AND d.draft_rev <= ? THEN 1 ELSE 4 END,
		    fail_reason = CASE WHEN v.all_ready AND d.draft_rev <= ? THEN NULL ELSE d.fail_reason END,
		    updated_at = ?
		FROM (
		    SELECT s.document_id,
		           COUNT(*)::bigint AS cnt,
		           COALESCE(SUM(s.char_count), 0)::bigint AS chars,
		           BOOL_AND(s.embedding IS NOT NULL AND s.embedding_profile_id = ?) AS all_ready
		    FROM knowledge_draft_slice s WHERE s.document_id = ? GROUP BY s.document_id
		) v
		WHERE d.id = ? AND d.deleted_at IS NULL AND v.cnt > 0`,
		doneRev, doneRev, doneRev, doneRev, now, profileID, docID, docID).Error
}

type draftEmbedTarget struct {
	ID          int64  `gorm:"column:id"`
	DocumentID  int64  `gorm:"column:document_id"`
	IndexText   string `gorm:"column:index_text"`
	ContentHash string `gorm:"column:content_hash"`
}

func formatVectorLiteral(vec []float64) string {
	parts := make([]string, len(vec))
	for i, v := range vec {
		parts[i] = strconv.FormatFloat(v, 'g', 7, 64)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func (k *knowledgeSVC) embedTargets(ctx context.Context, kbID, profileID int64, targets []draftEmbedTarget) (map[int64]bool, error) {
	touched := make(map[int64]bool)
	if len(targets) == 0 {
		return touched, nil
	}
	pe, err := k.getProfileEmbedder(ctx, profileID)
	if err != nil {
		return nil, err
	}
	batchSize := pe.maxBatch
	if batchSize <= 0 {
		batchSize = 100
	}
	now := time.Now().UnixMilli()
	for start := 0; start < len(targets); start += batchSize {
		end := start + batchSize
		if end > len(targets) {
			end = len(targets)
		}
		batch := targets[start:end]
		texts := make([]string, len(batch))
		for i, t := range batch {
			texts[i] = t.IndexText
		}
		vecs, eerr := pe.emb.EmbedStrings(embedding.WithPurpose(ctx, embedding.PurposeDocument), texts)
		if eerr != nil {
			return touched, errorx.New(errno.ErrKnowledgeEmbeddingCode, errorx.KV("msg", eerr.Error()))
		}
		if len(vecs) != len(texts) {
			return touched, errorx.New(errno.ErrKnowledgeEmbeddingDimMismatchCode, errorx.KV("msg", fmt.Sprintf("expected %d vectors, got %d", len(texts), len(vecs))))
		}
		err = k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			for i, t := range batch {
				v := vecs[i]
				if len(v) != int(pe.dim) {
					return errorx.New(errno.ErrKnowledgeEmbeddingDimMismatchCode, errorx.KV("msg", fmt.Sprintf("slice %d vector dim %d != profile dim %d", t.ID, len(v), pe.dim)))
				}
				lit := formatVectorLiteral(v)
				if err := tx.Exec(`UPDATE knowledge_draft_slice
					SET embedding = CAST(? AS halfvec), embedding_profile_id = ?, updated_at = ?
					WHERE id = ? AND knowledge_id = ? AND content_hash = ?`,
					lit, profileID, now, t.ID, kbID, t.ContentHash).Error; err != nil {
					return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
				}
				touched[t.DocumentID] = true
			}
			return nil
		})
		if err != nil {
			return touched, err
		}
	}
	return touched, nil
}

func (k *knowledgeSVC) handleIndexDocument(ctx context.Context, ev *KnowledgeOutboxEvent) error {
	if ev.DocumentID <= 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "index_document missing document_id"))
	}
	var docRow struct {
		ID            int64  `gorm:"column:id"`
		KnowledgeID   int64  `gorm:"column:knowledge_id"`
		Name          string `gorm:"column:name"`
		URI           string `gorm:"column:uri"`
		FileExtension string `gorm:"column:file_extension"`
		CreatorID     int64  `gorm:"column:creator_id"`
		DraftRev      int64  `gorm:"column:draft_rev"`
		Status        int32  `gorm:"column:status"`
		ParseRule     []byte `gorm:"column:parse_rule"`
	}
	qr := k.db.WithContext(ctx).Raw(`SELECT id, knowledge_id, name, uri, file_extension, creator_id, draft_rev, status, parse_rule
		FROM knowledge_document WHERE id = ? AND knowledge_id = ? AND deleted_at IS NULL`, ev.DocumentID, ev.KnowledgeID).Scan(&docRow)
	if qr.Error != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", qr.Error.Error()))
	}
	if qr.RowsAffected == 0 {
		return nil
	}
	docRev := docRow.DraftRev

	var kbRow struct {
		EmbeddingProfileID int64 `gorm:"column:embedding_profile_id"`
	}
	kr := k.db.WithContext(ctx).Raw("SELECT embedding_profile_id FROM knowledge WHERE id = ? AND deleted_at IS NULL", ev.KnowledgeID).Scan(&kbRow)
	if kr.Error != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", kr.Error.Error()))
	}
	profileID := kbRow.EmbeddingProfileID
	if profileID <= 0 {
		return errorx.New(errno.ErrKnowledgeEmbeddingProfileNotFoundCode, errorx.KV("msg", "knowledge has no embedding profile"))
	}

	bodyBytes, err := k.storage.GetObject(ctx, docRow.URI)
	if err != nil {
		return errorx.New(errno.ErrKnowledgeGetObjectFailCode, errorx.KV("msg", err.Error()))
	}
	var ps *entity.ParsingStrategy
	var cs *entity.ChunkingStrategy
	if len(docRow.ParseRule) > 0 {
		var rule struct {
			ParsingStrategy  *entity.ParsingStrategy  `json:"parsing_strategy"`
			ChunkingStrategy *entity.ChunkingStrategy `json:"chunking_strategy"`
		}
		if uerr := sonic.Unmarshal(docRow.ParseRule, &rule); uerr == nil {
			ps, cs = rule.ParsingStrategy, rule.ChunkingStrategy
		}
	}
	ncs, nerr := normalizeKnowledgeChunking(cs)
	if nerr != nil {
		return nerr
	}
	docEntity := &entity.Document{
		KnowledgeID:      ev.KnowledgeID,
		URI:              docRow.URI,
		FileExtension:    parser.FileExtension(normalizeKnowledgeExt(docRow.FileExtension)),
		ParsingStrategy:  ps,
		ChunkingStrategy: ncs,
	}
	docEntity.ID = docRow.ID
	docEntity.CreatorID = docRow.CreatorID
	docEntity.Name = docRow.Name
	cfg := convert.DocumentToParseConfig(docEntity)
	docParser, err := k.parseManager.GetParser(cfg)
	if err != nil {
		// GetParser 对不支持扩展名/chunk_type 返回 105000000；其余按可重试错误抛出。
		return err
	}
	parseResult, err := docParser.Parse(ctx, bytes.NewReader(bodyBytes), einoParser.WithExtraMeta(map[string]any{
		document.MetaDataKeyCreatorID: docRow.CreatorID,
		"knowledge_id":                ev.KnowledgeID,
	}))
	if err != nil {
		var se errorx.StatusError
		if errors.As(err, &se) {
			// parser 已返回结构化错误码（如 105000000/105000017/105000021/105000030），保留原码供确定性分类。
			return err
		}
		return errorx.New(errno.ErrKnowledgeParserParseFailCode, errorx.KV("msg", err.Error()))
	}
	rows, err := buildDraftSliceFields(parseResult)
	if err != nil {
		return err
	}
	ids, err := k.genMultiIDs(ctx, len(rows))
	if err != nil {
		return errorx.New(errno.ErrKnowledgeIDGenCode, errorx.KV("msg", err.Error()))
	}

	var sliceIDs []int64
	now := time.Now().UnixMilli()
	txErr := k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 锁 KB 行后再锁 doc 行（统一锁顺序），并做 draft_rev CAS：若解析期间发生 Resegment 等推进 draft_rev 的变更，放弃旧结果直接 ack。
		var lockedKB int64
		rk := tx.Raw("SELECT id FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR UPDATE", ev.KnowledgeID).Scan(&lockedKB)
		if rk.Error != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", rk.Error.Error()))
		}
		type casRow struct {
			DraftRev  int64 `gorm:"column:draft_rev"`
			DelFlag   bool  `gorm:"column:del_flag"`
			KBProfile int64 `gorm:"column:kb_profile"`
		}
		var curRev int64
		var delFlag bool
		var kbProfile int64
		var cr casRow
		rc2 := tx.Raw(`SELECT d.draft_rev, (d.deleted_at IS NOT NULL) AS del_flag, k.embedding_profile_id AS kb_profile
			FROM knowledge_document d JOIN knowledge k ON k.id = d.knowledge_id
			WHERE d.id = ? FOR UPDATE`, docRow.ID).Scan(&cr)
		if rc2.Error != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", rc2.Error.Error()))
		}
		curRev, delFlag, kbProfile = cr.DraftRev, cr.DelFlag, cr.KBProfile
		if delFlag || curRev != docRev {
			logs.CtxInfof(ctx, "[handleIndexDocument] stale parse result dropped doc=%d readRev=%d curRev=%d", docRow.ID, docRev, curRev)
			return nil
		}
		if kbProfile != profileID {
			profileID = kbProfile
		}
		if err := tx.Exec("DELETE FROM knowledge_draft_slice WHERE document_id = ?", docRow.ID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		sliceIDs = make([]int64, len(rows))
		var totalChars int64
		for i, r := range rows {
			sid := ids[i]
			sliceIDs[i] = sid
			totalChars += r.CharCount
			if err := tx.Exec(`INSERT INTO knowledge_draft_slice
				(id, knowledge_id, document_id, space_id, sequence, content, context_content, index_text, content_hash,
				 metadata, embedding, embedding_profile_id, char_count, token_count, creator_id, created_at, updated_at)
				VALUES (?, ?, ?, (SELECT space_id FROM knowledge WHERE id = ?), ?, ?, ?, ?, ?, CAST(? AS jsonb), NULL, 0, ?, ?, ?, ?, ?)`,
				sid, ev.KnowledgeID, docRow.ID, ev.KnowledgeID, i+1, r.Content, r.Context, r.IndexText, r.ContentHash,
				r.MetadataJSON, r.CharCount, r.TokenCount, docRow.CreatorID, now, now).Error; err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
		}
		if err := tx.Exec(`UPDATE knowledge_document SET slice_count = ?, char_count = ?, status = 4, updated_at = ?
			WHERE id = ?`, len(rows), totalChars, now, docRow.ID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		return nil
	})
	if txErr != nil {
		return txErr
	}
	if len(sliceIDs) == 0 {
		return nil // CAS 已放弃（draft_rev 变化或已删），由更新事件收尾
	}
	// 重读最新未就绪切片并嵌入，最后执行统一收敛 SQL。
	return k.embedPendingForDoc(ctx, ev.KnowledgeID, docRow.ID, profileID, sliceIDs, docRev)
}

func (k *knowledgeSVC) embedPendingForDoc(ctx context.Context, kbID, docID, profileID int64, sliceIDs []int64, doneRev int64) error {
	var profileIDNow int64
	if err := k.db.WithContext(ctx).Raw("SELECT embedding_profile_id FROM knowledge WHERE id = ?", kbID).Scan(&profileIDNow).Error; err == nil && profileIDNow > 0 {
		profileID = profileIDNow
	}
	conds := "knowledge_id = ? AND (embedding IS NULL OR embedding_profile_id <> ?)"
	args := []any{kbID, profileID}
	if len(sliceIDs) > 0 {
		conds += " AND id IN ?"
		args = append(args, sliceIDs)
	} else if docID > 0 {
		conds += " AND document_id = ?"
		args = append(args, docID)
	}
	targets := make([]draftEmbedTarget, 0)
	if err := k.db.WithContext(ctx).Raw(`SELECT id, document_id, index_text, content_hash FROM knowledge_draft_slice WHERE `+conds+` ORDER BY id ASC`, args...).Scan(&targets).Error; err != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	if _, err := k.embedTargets(ctx, kbID, profileID, targets); err != nil {
		return err
	}
	if docID > 0 {
		return k.convergeDocumentStatusTx(ctx, k.db, docID, doneRev, profileID)
	}
	return nil
}

func (k *knowledgeSVC) handleEmbedSlices(ctx context.Context, ev *KnowledgeOutboxEvent) error {
	if ev.DocumentID <= 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "embed_slices missing document_id"))
	}
	var docRow struct {
		ProfileID  int64 `gorm:"column:profile_id"`
		DraftRev   int64 `gorm:"column:draft_rev"`
		IndexedRev int64 `gorm:"column:indexed_rev"`
	}
	r := k.db.WithContext(ctx).Raw(`SELECT k.embedding_profile_id AS profile_id, d.draft_rev, d.indexed_draft_rev AS indexed_rev
		FROM knowledge_document d JOIN knowledge k ON k.id = d.knowledge_id
		WHERE d.id = ? AND d.knowledge_id = ? AND d.deleted_at IS NULL`, ev.DocumentID, ev.KnowledgeID).Scan(&docRow)
	if r.Error != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", r.Error.Error()))
	}
	if r.RowsAffected == 0 || docRow.ProfileID <= 0 {
		return nil
	}
	doneRev := docRow.DraftRev
	if doneRev < ev.TargetDraftRev && docRow.IndexedRev < ev.TargetDraftRev {
		// ev.TargetDraftRev 大于文档当前 rev 属异常事件，保守以文档当前 rev 作为上限，避免虚高推进 indexed_draft_rev。
		doneRev = docRow.DraftRev
	}
	return k.embedPendingForDoc(ctx, ev.KnowledgeID, ev.DocumentID, docRow.ProfileID, ev.SliceIDs, doneRev)
}

func (k *knowledgeSVC) handleReembedKB(ctx context.Context, ev *KnowledgeOutboxEvent) error {
	targetProfile := ev.TargetProfileID
	if targetProfile <= 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "reembed_kb missing target_profile_id"))
	}
	var curProfile, kbDraftRev int64
	_ = k.db.WithContext(ctx).Raw("SELECT embedding_profile_id, draft_rev FROM knowledge WHERE id = ? AND deleted_at IS NULL", ev.KnowledgeID).Row().Scan(&curProfile, &kbDraftRev)
	if curProfile == 0 || curProfile != targetProfile {
		return nil // 过期切换事件直接跳过
	}
	for round := 0; round < 3; round++ {
		lastID := int64(0)
		for {
			targets := make([]draftEmbedTarget, 0, 500)
			err := k.db.WithContext(ctx).Raw(`SELECT id, document_id, index_text, content_hash
				FROM knowledge_draft_slice
				WHERE knowledge_id = ? AND id > ? AND (embedding IS NULL OR embedding_profile_id <> ?)
				ORDER BY id ASC LIMIT 500`, ev.KnowledgeID, lastID, targetProfile).Scan(&targets).Error
			if err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
			if len(targets) == 0 {
				break
			}
			if _, err := k.embedTargets(ctx, ev.KnowledgeID, targetProfile, targets); err != nil {
				return err
			}
			lastID = targets[len(targets)-1].ID
			if len(targets) < 500 {
				break
			}
		}
		var remain int64
		if err := k.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM knowledge_draft_slice
			WHERE knowledge_id = ? AND (embedding IS NULL OR embedding_profile_id <> ?)`, ev.KnowledgeID, targetProfile).Scan(&remain).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if remain == 0 {
			break
		}
	}
	// 收敛该 KB 所有未删除文档（doneRev 取当前 kb.draft_rev，仅当全切片就绪才推进 status=1 与 indexed_draft_rev）。
	var docIDs []int64
	if err := k.db.WithContext(ctx).Raw("SELECT id FROM knowledge_document WHERE knowledge_id = ? AND deleted_at IS NULL ORDER BY id ASC", ev.KnowledgeID).Scan(&docIDs).Error; err != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	_ = k.db.WithContext(ctx).Raw("SELECT draft_rev FROM knowledge WHERE id = ?", ev.KnowledgeID).Scan(&kbDraftRev).Error
	for _, docID := range docIDs {
		if err := k.convergeDocumentStatusTx(ctx, k.db, docID, kbDraftRev, targetProfile); err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
	}
	var remain int64
	_ = k.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM knowledge_draft_slice
		WHERE knowledge_id = ? AND (embedding IS NULL OR embedding_profile_id <> ?)`, ev.KnowledgeID, targetProfile).Scan(&remain).Error
	if remain > 0 {
		return errorx.New(errno.ErrKnowledgeEmbeddingCode, errorx.KV("msg", fmt.Sprintf("reembed_kb still has %d unembedded slices", remain)))
	}
	return nil
}

func (k *knowledgeSVC) documentReviewEventHandler(ctx context.Context, event *entity.Event) (err error) {
	review := event.DocumentReview
	if review == nil {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "review not provided"))
	}
	if review.ReviewID == nil {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "review.id not set"))
	}
	reviewModel, err := k.reviewRepo.GetByID(ctx, *review.ReviewID)
	if err != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", fmt.Sprintf("get review failed, err: %v", err)))
	}
	if reviewModel.Status == int32(entity.ReviewStatus_Enable) {
		return nil
	}
	byteData, err := k.storage.GetObject(ctx, review.Uri)
	if err != nil {
		return errorx.New(errno.ErrKnowledgeGetObjectFailCode, errorx.KV("msg", fmt.Sprintf("get object failed, err: %v", err)))
	}
	p, err := k.parseManager.GetParser(convert.DocumentToParseConfig(event.Document))
	if err != nil {
		return errorx.New(errno.ErrKnowledgeGetParserFailCode, errorx.KV("msg", fmt.Sprintf("get parser failed, err: %v", err)))
	}
	result, err := p.Parse(ctx, bytes.NewReader(byteData))
	if err != nil {
		return errorx.New(errno.ErrKnowledgeParserParseFailCode, errorx.KV("msg", fmt.Sprintf("parse document failed, err: %v", err)))
	}
	ids, err := k.genMultiIDs(ctx, len(result))
	if err != nil {
		return errorx.New(errno.ErrKnowledgeIDGenCode, errorx.KV("msg", fmt.Sprintf("GenMultiIDs failed, err: %v", err)))
	}
	chunks := make([]*chunk, 0, len(result))
	for i, d := range result {
		if d == nil {
			continue
		}
		chunks = append(chunks, &chunk{
			ID:   strconv.FormatInt(ids[i], 10),
			Text: d.Content,
			Type: "text",
		})
	}
	chunksData, err := sonic.Marshal(&chunkResult{Chunks: chunks})
	if err != nil {
		return errorx.New(errno.ErrKnowledgeParseJSONCode, errorx.KV("msg", fmt.Sprintf("marshal chunk failed, err: %v", err)))
	}
	tosUri := fmt.Sprintf("DocReview/%d_%d_%d.txt", reviewModel.CreatorID, time.Now().UnixMilli(), *review.ReviewID)
	err = k.storage.PutObject(ctx, tosUri, chunksData, storage.WithContentType("text/plain; charset=utf-8"))
	if err != nil {
		return errorx.New(errno.ErrKnowledgePutObjectFailCode, errorx.KV("msg", fmt.Sprintf("put object failed, err: %v", err)))
	}
	return k.reviewRepo.UpdateReview(ctx, reviewModel.ID, map[string]interface{}{
		"status":         int32(entity.ReviewStatus_Enable),
		"chunk_resp_uri": tosUri,
	})
}
