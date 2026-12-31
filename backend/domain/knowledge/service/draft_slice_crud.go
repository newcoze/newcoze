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
	"sort"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/knowledge/entity"
	"github.com/newcoze/newcoze/backend/infra/document/parser"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type lockedDocInfo struct {
	KBID          int64
	KBStatus      int32
	KBDraftRev    int64
	ProfileID     int64
	DocStatus     int32
	DocDraftRev   int64
	DocIndexedRev int64
	SpaceID       int64
	CreatorID     int64
}

// lockKBAndDocumentTx 严格按「先 knowledge FOR UPDATE，后 knowledge_document FOR UPDATE」顺序加行锁。
func lockKBAndDocumentTx(tx *gorm.DB, docID int64) (*lockedDocInfo, error) {
	// 先无锁读 knowledge_id 定位 KB，再在事务内先锁 KB 后锁 document（严格统一锁顺序）。
	var kbID int64
	r := tx.Raw("SELECT knowledge_id FROM knowledge_document WHERE id = ? AND deleted_at IS NULL", docID).Scan(&kbID)
	if r.Error != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", r.Error.Error()))
	}
	if r.RowsAffected == 0 || kbID <= 0 {
		return nil, errorx.New(errno.ErrKnowledgeDocumentNotExistCode, errorx.KV("msg", "document not found"))
	}
	out := &lockedDocInfo{KBID: kbID}
	var kbRow struct {
		Status             int32 `gorm:"column:status"`
		DraftRev           int64 `gorm:"column:draft_rev"`
		EmbeddingProfileID int64 `gorm:"column:embedding_profile_id"`
	}
	kbRes := tx.Raw("SELECT status, draft_rev, embedding_profile_id FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR UPDATE", kbID).Scan(&kbRow)
	if kbRes.Error != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", kbRes.Error.Error()))
	}
	if kbRes.RowsAffected == 0 {
		return nil, errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "knowledge not found"))
	}
	out.KBStatus, out.KBDraftRev, out.ProfileID = kbRow.Status, kbRow.DraftRev, kbRow.EmbeddingProfileID

	var docRow struct {
		Status          int32 `gorm:"column:status"`
		DraftRev        int64 `gorm:"column:draft_rev"`
		IndexedDraftRev int64 `gorm:"column:indexed_draft_rev"`
		SpaceID         int64 `gorm:"column:space_id"`
		CreatorID       int64 `gorm:"column:creator_id"`
	}
	dr := tx.Raw("SELECT status, draft_rev, indexed_draft_rev, space_id, creator_id FROM knowledge_document WHERE id = ? AND deleted_at IS NULL FOR UPDATE", docID).Scan(&docRow)
	if dr.Error != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", dr.Error.Error()))
	}
	if dr.RowsAffected == 0 {
		return nil, errorx.New(errno.ErrKnowledgeDocumentNotExistCode, errorx.KV("msg", "document not found"))
	}
	out.DocStatus, out.DocDraftRev, out.DocIndexedRev = docRow.Status, docRow.DraftRev, docRow.IndexedDraftRev
	out.SpaceID, out.CreatorID = docRow.SpaceID, docRow.CreatorID
	return out, nil
}

type orderedSlice struct {
	ID             int64  `gorm:"column:id"`
	Content        string `gorm:"column:content"`
	ContextContent string `gorm:"column:context_content"`
	IndexText      string `gorm:"column:index_text"`
	ContentHash    string `gorm:"column:content_hash"`
	BlockType      string `gorm:"column:block_type"`
}

func loadOrderedSlicesTx(tx *gorm.DB, docID int64) ([]orderedSlice, error) {
	rows := make([]orderedSlice, 0)
	err := tx.Raw(`SELECT id, content, context_content, index_text, content_hash,
		COALESCE(metadata->>'block_type', 'text') AS block_type
		FROM knowledge_draft_slice WHERE document_id = ? ORDER BY sequence ASC, id ASC`, docID).Scan(&rows).Error
	return rows, err
}

// refreshNeighborContextsTx 仅更新普通文本块的 context_content（原子块 context_content 保持原值不动），绝不修改邻居向量与 content_hash。
func refreshNeighborContextsTx(tx *gorm.DB, docID int64, rows []orderedSlice, now int64) error {
	contents := make([]string, len(rows))
	for i := range rows {
		contents[i] = rows[i].Content
	}
	for i, r := range rows {
		if r.BlockType != "text" {
			continue
		}
		prev, next := "", ""
		if i > 0 {
			prev = contents[i-1]
		}
		if i+1 < len(contents) {
			next = contents[i+1]
		}
		nc := neighborContext(prev, r.Content, next)
		if nc != r.ContextContent {
			if err := tx.Exec("UPDATE knowledge_draft_slice SET context_content = ?, updated_at = ? WHERE id = ?", nc, now, r.ID).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// compactRenumberSequencesTx 用单语句 ROW_NUMBER() 将文档切片 sequence 重排为紧凑 1..M（唯一约束 DEFERRABLE，提交时校验）。
func compactRenumberSequencesTx(tx *gorm.DB, docID int64, now int64) error {
	return tx.Exec(`UPDATE knowledge_draft_slice s SET sequence = tmp.rn, updated_at = $2
		FROM (SELECT id, ROW_NUMBER() OVER (ORDER BY sequence ASC, id ASC) AS rn
		      FROM knowledge_draft_slice WHERE document_id = $1) tmp
		WHERE s.id = tmp.id`, docID, now).Error
}

func updateDocSliceStatsTx(tx *gorm.DB, docID int64, now int64) (int64, error) {
	var agg struct {
		Cnt   int64 `gorm:"column:cnt"`
		Chars int64 `gorm:"column:chars"`
	}
	err := tx.Raw("SELECT COUNT(*) AS cnt, COALESCE(SUM(char_count), 0) AS chars FROM knowledge_draft_slice WHERE document_id = ? GROUP BY document_id", docID).Scan(&agg).Error
	if err != nil {
		return 0, err
	}
	return agg.Cnt, tx.Exec("UPDATE knowledge_document SET slice_count = ?, char_count = ?, updated_at = ? WHERE id = ?", agg.Cnt, agg.Chars, now, docID).Error
}

func (k *knowledgeSVC) CreateSlice(ctx context.Context, request *CreateSliceRequest) (*CreateSliceResponse, error) {
	if request == nil || request.DocumentID <= 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "document_id is required"))
	}
	text := extractSingleText(request.RawContent)
	if text == "" {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "raw_text must not be empty after trim"))
	}
	var newID int64
	err := k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		info, err := lockKBAndDocumentTx(tx, request.DocumentID)
		if err != nil {
			return err
		}
		if info.DocStatus != int32(entity.DocumentStatusEnable) {
			return errorx.New(errno.ErrKnowledgeDocNotReadyCode, errorx.KV("msg", "文档正在更新向量索引，请稍后 2~5 秒重试该操作"))
		}
		var curCnt int64
		if err := tx.Raw("SELECT COUNT(*) FROM knowledge_draft_slice WHERE document_id = ?", request.DocumentID).Scan(&curCnt).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		pos := request.Position
		if pos <= 0 || pos > curCnt+1 {
			pos = curCnt + 1
		}
		now := time.Now().UnixMilli()
		if err := tx.Exec("UPDATE knowledge_draft_slice SET sequence = sequence + 1 WHERE document_id = ? AND sequence >= ?", request.DocumentID, pos).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		id, err := k.idgen.GenID(ctx)
		if err != nil {
			return errorx.New(errno.ErrKnowledgeIDGenCode, errorx.KV("msg", err.Error()))
		}
		newID = id
		chars := int64(utf8.RuneCountInString(text))
		tokens := int64(utf8.RuneCountInString(stripHTMLImgTags(text))) / 2
		if err := tx.Exec(`INSERT INTO knowledge_draft_slice
			(id, knowledge_id, document_id, space_id, sequence, content, context_content, index_text, content_hash,
			 metadata, embedding, embedding_profile_id, char_count, token_count, creator_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, CAST(? AS jsonb), NULL, 0, ?, ?, ?, ?, ?)`,
			id, info.KBID, request.DocumentID, info.SpaceID, pos, text, text, stripHTMLImgTags(text), sha256Hex(text+"\n"+stripHTMLImgTags(text)),
			`{"block_type":"text"}`, chars, tokens, request.CreatorID, now, now).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if err := compactRenumberSequencesTx(tx, request.DocumentID, now); err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		rows, err := loadOrderedSlicesTx(tx, request.DocumentID)
		if err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if err := refreshNeighborContextsTx(tx, request.DocumentID, rows, now); err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if _, err := updateDocSliceStatsTx(tx, request.DocumentID, now); err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		newRev := info.KBDraftRev + 1
		if err := tx.Exec("UPDATE knowledge SET draft_rev = ?, updated_at = ? WHERE id = ?", newRev, now, info.KBID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		// 仅插入新切片向量置空重嵌；邻居向量保持有效。文档 draft_rev 推进、indexed_draft_rev 不推进。
		if err := tx.Exec("UPDATE knowledge_document SET status = 4, draft_rev = ?, updated_at = ? WHERE id = ?", newRev, now, request.DocumentID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		return k.sendKnowledgeEventTx(ctx, tx, &KnowledgeOutboxEvent{
			EventType:       OutboxEventEmbedSlices,
			KnowledgeID:     info.KBID,
			DocumentID:      request.DocumentID,
			TargetDraftRev:  newRev,
			TargetProfileID: info.ProfileID,
			SliceIDs:        []int64{id},
			OperatorID:      request.CreatorID,
		})
	})
	if err != nil {
		return nil, err
	}
	return &CreateSliceResponse{SliceID: newID}, nil
}

func (k *knowledgeSVC) UpdateSlice(ctx context.Context, request *UpdateSliceRequest) error {
	if request == nil || request.SliceID <= 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "slice_id is required"))
	}
	text := extractSingleText(request.RawContent)
	if text == "" {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "raw_text must not be empty after trim"))
	}
	docID := request.DocumentID
	if docID <= 0 {
		g, err := k.GetSlice(ctx, &GetSliceRequest{SliceID: request.SliceID})
		if err != nil {
			return err
		}
		docID = g.Slice.DocumentID
	}
	return k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		info, err := lockKBAndDocumentTx(tx, docID)
		if err != nil {
			return err
		}
		if info.DocStatus != int32(entity.DocumentStatusEnable) {
			return errorx.New(errno.ErrKnowledgeDocNotReadyCode, errorx.KV("msg", "文档正在更新向量索引，请稍后 2~5 秒重试该操作"))
		}
		rows, err := loadOrderedSlicesTx(tx, docID)
		if err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		foundIdx := -1
		for i := range rows {
			if rows[i].ID == request.SliceID {
				foundIdx = i
				break
			}
		}
		if foundIdx < 0 {
			return errorx.New(errno.ErrKnowledgeSliceNotExistCode, errorx.KV("msg", "slice does not belong to this document"))
		}
		now := time.Now().UnixMilli()
		newIndex := stripHTMLImgTags(text)
		if newIndex == "" {
			newIndex = text
		}
		contentChanged := rows[foundIdx].Content != text || rows[foundIdx].IndexText != newIndex
		if contentChanged {
			chars := int64(utf8.RuneCountInString(text))
			tokens := int64((utf8.RuneCountInString(newIndex) + 1) / 2)
			if err := tx.Exec(`UPDATE knowledge_draft_slice
				SET content = ?, index_text = ?, content_hash = ?, metadata = CAST('{"block_type":"text"}' AS jsonb),
				    embedding = NULL, embedding_profile_id = 0, char_count = ?, token_count = ?, updated_at = ?
				WHERE id = ?`, text, newIndex, sha256Hex(text+"\n"+newIndex), chars, tokens, now, request.SliceID).Error; err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
		}
		rows, err = loadOrderedSlicesTx(tx, docID)
		if err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if err := refreshNeighborContextsTx(tx, docID, rows, now); err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if _, err := updateDocSliceStatsTx(tx, docID, now); err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if !contentChanged {
			return nil
		}
		newRev := info.KBDraftRev + 1
		if err := tx.Exec("UPDATE knowledge SET draft_rev = ?, updated_at = ? WHERE id = ?", newRev, now, info.KBID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if err := tx.Exec("UPDATE knowledge_document SET status = 4, draft_rev = ?, updated_at = ? WHERE id = ?", newRev, now, docID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		return k.sendKnowledgeEventTx(ctx, tx, &KnowledgeOutboxEvent{
			EventType:       OutboxEventEmbedSlices,
			KnowledgeID:     info.KBID,
			DocumentID:      docID,
			TargetDraftRev:  newRev,
			TargetProfileID: info.ProfileID,
			SliceIDs:        []int64{request.SliceID},
			OperatorID:      request.CreatorID,
		})
	})
}

func (k *knowledgeSVC) DeleteSlice(ctx context.Context, request *DeleteSliceRequest) error {
	if request == nil || request.SliceID <= 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "slice_id is required"))
	}
	var docID int64
	r0 := k.db.WithContext(ctx).Raw(`SELECT document_id FROM knowledge_draft_slice WHERE id = ?`, request.SliceID).Scan(&docID)
	if r0.Error != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", r0.Error.Error()))
	}
	if r0.RowsAffected == 0 || docID <= 0 {
		return errorx.New(errno.ErrKnowledgeSliceNotExistCode, errorx.KV("msg", "slice not found"))
	}
	return k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		info, err := lockKBAndDocumentTx(tx, docID)
		if err != nil {
			return err
		}
		if info.DocStatus != int32(entity.DocumentStatusEnable) {
			return errorx.New(errno.ErrKnowledgeDocNotReadyCode, errorx.KV("msg", "文档正在更新向量索引，请稍后 2~5 秒重试该操作"))
		}
		now := time.Now().UnixMilli()
		del := tx.Exec("DELETE FROM knowledge_draft_slice WHERE id = ? AND document_id = ?", request.SliceID, docID)
		if del.Error != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", del.Error.Error()))
		}
		if del.RowsAffected == 0 {
			return errorx.New(errno.ErrKnowledgeSliceNotExistCode, errorx.KV("msg", "slice not found"))
		}
		if err := tx.Exec("DELETE FROM knowledge_slice_hit_stat WHERE release_id = 0 AND knowledge_id = ? AND slice_id = ?", info.KBID, request.SliceID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if err := compactRenumberSequencesTx(tx, docID, now); err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		rows, err := loadOrderedSlicesTx(tx, docID)
		if err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if err := refreshNeighborContextsTx(tx, docID, rows, now); err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		cnt, err := updateDocSliceStatsTx(tx, docID, now)
		if err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		newRev := info.KBDraftRev + 1
		if err := tx.Exec("UPDATE knowledge SET draft_rev = ?, updated_at = ? WHERE id = ?", newRev, now, info.KBID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if cnt == 0 {
			// 0 切片不判就绪，保持 status=4 且 indexed_draft_rev 不推进，由发布门禁拦截。
			return tx.Exec("UPDATE knowledge_document SET status = 4, draft_rev = ?, updated_at = ? WHERE id = ?", newRev, now, docID).Error
		}
		// 纯删除不使任何邻居向量失效（content_hash/index_text 不变），直接收敛为就绪，不发 embed 事件。
		return tx.Exec("UPDATE knowledge_document SET status = 1, draft_rev = ?, indexed_draft_rev = GREATEST(indexed_draft_rev, ?), fail_reason = NULL, updated_at = ? WHERE id = ?",
			newRev, newRev, now, docID).Error
	})
}

// DeleteSlices 批量切片删除：先统一预校验所有目标切片与所属文档状态（任一不满足立即整体返回、0 切片删除），
// 再在单个数据库事务中完成全部删除与计数/序号/上下文收敛，保证跨文档删除的原子性（全删或全不删）。
func (k *knowledgeSVC) DeleteSlices(ctx context.Context, sliceIDs []int64) error {
	uniq := make(map[int64]struct{}, len(sliceIDs))
	ids := make([]int64, 0, len(sliceIDs))
	for _, id := range sliceIDs {
		if id <= 0 {
			return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "slice_id is invalid"))
		}
		if _, ok := uniq[id]; !ok {
			uniq[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "slice_ids must not be empty"))
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	type sliceRow struct {
		ID         int64 `gorm:"column:id"`
		DocumentID int64 `gorm:"column:document_id"`
	}
	srows := make([]sliceRow, 0, len(ids))
	if err := k.db.WithContext(ctx).Raw("SELECT id, document_id FROM knowledge_draft_slice WHERE id IN ?", ids).Scan(&srows).Error; err != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	if len(srows) != len(ids) {
		return errorx.New(errno.ErrKnowledgeSliceNotExistCode, errorx.KV("msg", "部分切片不存在或已被删除，本次未删除任何切片"))
	}

	docSet := make(map[int64][]int64)
	docIDs := make([]int64, 0)
	for _, r := range srows {
		if r.DocumentID <= 0 {
			return errorx.New(errno.ErrKnowledgeSliceNotExistCode, errorx.KV("msg", "切片所属文档非法，本次未删除任何切片"))
		}
		if _, ok := docSet[r.DocumentID]; !ok {
			docIDs = append(docIDs, r.DocumentID)
		}
		docSet[r.DocumentID] = append(docSet[r.DocumentID], r.ID)
	}
	sort.Slice(docIDs, func(i, j int) bool { return docIDs[i] < docIDs[j] })

	type docRow struct {
		ID          int64 `gorm:"column:id"`
		KnowledgeID int64 `gorm:"column:knowledge_id"`
		Status      int32 `gorm:"column:status"`
	}
	drows := make([]docRow, 0, len(docIDs))
	if err := k.db.WithContext(ctx).Raw("SELECT id, knowledge_id, status FROM knowledge_document WHERE id IN ? AND deleted_at IS NULL", docIDs).Scan(&drows).Error; err != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	if len(drows) != len(docIDs) {
		return errorx.New(errno.ErrKnowledgeDocumentNotExistCode, errorx.KV("msg", "部分所属文档不存在，本次未删除任何切片"))
	}
	docKB := make(map[int64]int64, len(drows))
	kbSet := make(map[int64]bool)
	kbIDs := make([]int64, 0)
	for _, d := range drows {
		if d.Status != int32(entity.DocumentStatusEnable) {
			return errorx.New(errno.ErrKnowledgeDocNotReadyCode, errorx.KV("msg", "文档正在更新向量索引，请稍后 2~5 秒重试该操作"))
		}
		docKB[d.ID] = d.KnowledgeID
		if !kbSet[d.KnowledgeID] {
			kbSet[d.KnowledgeID] = true
			kbIDs = append(kbIDs, d.KnowledgeID)
		}
	}
	sort.Slice(kbIDs, func(i, j int) bool { return kbIDs[i] < kbIDs[j] })

	return k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UnixMilli()
		kbDraftRev := make(map[int64]int64, len(kbIDs))
		for _, kbID := range kbIDs {
			var rev int64
			kr := tx.Raw("SELECT draft_rev FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR UPDATE", kbID).Scan(&rev)
			if kr.Error != nil || kr.RowsAffected == 0 {
				return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "知识库不存在"))
			}
			kbDraftRev[kbID] = rev
		}
		for _, docID := range docIDs {
			var curStatus int32
			dr := tx.Raw("SELECT status FROM knowledge_document WHERE id = ? AND deleted_at IS NULL FOR UPDATE", docID).Scan(&curStatus)
			if dr.Error != nil || dr.RowsAffected == 0 {
				return errorx.New(errno.ErrKnowledgeDocumentNotExistCode, errorx.KV("msg", "文档不存在，本次未删除任何切片"))
			}
			if curStatus != int32(entity.DocumentStatusEnable) {
				return errorx.New(errno.ErrKnowledgeDocNotReadyCode, errorx.KV("msg", "文档正在更新向量索引，请稍后 2~5 秒重试该操作"))
			}
		}
		for _, docID := range docIDs {
			kbID := docKB[docID]
			docSliceIDs := docSet[docID]
			del := tx.Exec("DELETE FROM knowledge_draft_slice WHERE document_id = ? AND id IN ?", docID, docSliceIDs)
			if del.Error != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", del.Error.Error()))
			}
			if del.RowsAffected != int64(len(docSliceIDs)) {
				return errorx.New(errno.ErrKnowledgeSliceNotExistCode, errorx.KV("msg", "切片已被并发删除，本次事务已回滚，未删除任何切片"))
			}
			if err := tx.Exec("DELETE FROM knowledge_slice_hit_stat WHERE release_id = 0 AND knowledge_id = ? AND slice_id IN ?", kbID, docSliceIDs).Error; err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
			if err := compactRenumberSequencesTx(tx, docID, now); err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
			rows, err := loadOrderedSlicesTx(tx, docID)
			if err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
			if err := refreshNeighborContextsTx(tx, docID, rows, now); err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
			cnt, err := updateDocSliceStatsTx(tx, docID, now)
			if err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
			newRev := kbDraftRev[kbID] + 1
			kbDraftRev[kbID] = newRev
			if cnt == 0 {
				if err := tx.Exec("UPDATE knowledge_document SET status = 4, draft_rev = ?, updated_at = ? WHERE id = ?", newRev, now, docID).Error; err != nil {
					return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
				}
			} else {
				if err := tx.Exec("UPDATE knowledge_document SET status = 1, draft_rev = ?, indexed_draft_rev = GREATEST(indexed_draft_rev, ?), fail_reason = NULL, updated_at = ? WHERE id = ?",
					newRev, newRev, now, docID).Error; err != nil {
					return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
				}
			}
		}
		for _, kbID := range kbIDs {
			if err := tx.Exec("UPDATE knowledge SET draft_rev = ?, updated_at = ? WHERE id = ?", kbDraftRev[kbID], now, kbID).Error; err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
		}
		return nil
	})
}

func (k *knowledgeSVC) ResegmentDocument(ctx context.Context, request *ResegmentDocumentRequest) (*ResegmentDocumentResponse, error) {
	if request == nil || request.DocumentID <= 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "document_id is required"))
	}
	var outDoc *entity.Document
	err := k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		info, err := lockKBAndDocumentTx(tx, request.DocumentID)
		if err != nil {
			return err
		}
		if info.DocStatus != int32(entity.DocumentStatusEnable) && info.DocStatus != int32(entity.DocumentStatusFailed) {
			return errorx.New(errno.ErrKnowledgeDocNotReadyCode, errorx.KV("msg", "only documents with status in (1, 9) allow resegment"))
		}
		var docModelRow struct {
			ID            int64  `gorm:"column:id"`
			Name          string `gorm:"column:name"`
			URI           string `gorm:"column:uri"`
			FileExtension string `gorm:"column:file_extension"`
			CreatorID     int64  `gorm:"column:creator_id"`
			ParseRule     []byte `gorm:"column:parse_rule"`
		}
		qr := tx.Raw("SELECT id, name, uri, file_extension, creator_id, parse_rule FROM knowledge_document WHERE id = ? AND deleted_at IS NULL FOR UPDATE", request.DocumentID).Scan(&docModelRow)
		if qr.Error != nil || qr.RowsAffected == 0 {
			return errorx.New(errno.ErrKnowledgeDocumentNotExistCode, errorx.KV("msg", "document not found"))
		}
		ps := request.ParsingStrategy
		cs := request.ChunkingStrategy
		if ps == nil || cs == nil {
			var oldRule struct {
				ParsingStrategy  *entity.ParsingStrategy  `json:"parsing_strategy"`
				ChunkingStrategy *entity.ChunkingStrategy `json:"chunking_strategy"`
			}
			if len(docModelRow.ParseRule) > 0 {
				_ = sonic.Unmarshal(docModelRow.ParseRule, &oldRule)
			}
			if ps == nil {
				ps = oldRule.ParsingStrategy
			}
			if cs == nil {
				cs = oldRule.ChunkingStrategy
			}
		}
		if ps == nil {
			ps = &entity.ParsingStrategy{ExtractTable: true, HeaderLine: 0, DataStartLine: 1}
		}
		ncs, err := normalizeKnowledgeChunking(cs)
		if err != nil {
			return err
		}
		ruleBytes, err := sonic.Marshal(map[string]any{
			"parsing_strategy":  ps,
			"chunking_strategy": ncs,
		})
		if err != nil {
			return errorx.New(errno.ErrKnowledgeParseJSONCode, errorx.KV("msg", err.Error()))
		}
		now := time.Now().UnixMilli()
		newRev := info.KBDraftRev + 1
		if err := tx.Exec("UPDATE knowledge SET draft_rev = ?, updated_at = ? WHERE id = ?", newRev, now, info.KBID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		// Resegment 不立即删旧切片：旧切片保持可读，由 handleIndexDocument 落库短事务按 draft_rev CAS 原子换切片。
		if err := tx.Exec("UPDATE knowledge_document SET status = 4, draft_rev = ?, fail_reason = NULL, parse_rule = CAST(? AS jsonb), updated_at = ? WHERE id = ?",
			newRev, string(ruleBytes), now, request.DocumentID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if err := k.sendKnowledgeEventTx(ctx, tx, &KnowledgeOutboxEvent{
			EventType:       OutboxEventIndexDocument,
			KnowledgeID:     info.KBID,
			DocumentID:      request.DocumentID,
			TargetDraftRev:  newRev,
			TargetProfileID: info.ProfileID,
			OperatorID:      docModelRow.CreatorID,
		}); err != nil {
			return err
		}
		ext := parser.FileExtension(docModelRow.FileExtension)
		outDoc = &entity.Document{
			KnowledgeID:      info.KBID,
			FileExtension:    ext,
			URI:              docModelRow.URI,
			Status:           entity.DocumentStatusChunking,
			ParsingStrategy:  ps,
			ChunkingStrategy: ncs,
			DraftRev:         newRev,
			IndexedDraftRev:  info.DocIndexedRev,
		}
		outDoc.ID = request.DocumentID
		outDoc.Name = docModelRow.Name
		outDoc.CreatorID = docModelRow.CreatorID
		outDoc.SpaceID = info.SpaceID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &ResegmentDocumentResponse{Document: outDoc}, nil
}
