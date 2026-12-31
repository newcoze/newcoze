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
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/types/errno"
)

const (
	ReleaseStatusBuilding = 1
	ReleaseStatusActive   = 2
	ReleaseStatusRevoked  = 3
	ReleaseStatusPurged   = 4

	DefaultMaxNonPurgedReleasesPerKnowledge = 50
)

var (
	errReleaseGone = errors.New("release no longer building")
	errTCAbort     = errors.New("tc aborted")
	errTCDisabled  = errors.New("knowledge disabled at tc")
)

type ReleaseBuilder struct {
	svc *knowledgeSVC
	sf  singleflight.Group
}

func NewReleaseBuilder(svc *knowledgeSVC) *ReleaseBuilder {
	return &ReleaseBuilder{svc: svc}
}

// StartScanner 每 30s 扫描一次 status=1 且所属 KB Enable 的 building Release（跳过门禁 failed 停放的非显式触发）。
func (b *ReleaseBuilder) StartScanner(ctx context.Context) {
	scan := func() {
		rows := make([]struct {
			ID int64 `gorm:"column:id"`
		}, 0, 50)
		if err := b.svc.db.WithContext(ctx).Raw(`SELECT r.id FROM knowledge_release r
			JOIN knowledge k ON k.id = r.knowledge_id
			WHERE r.status = 1 AND k.status = 1 AND k.deleted_at IS NULL
			ORDER BY r.id ASC LIMIT 50`).Scan(&rows).Error; err != nil {
			logs.CtxWarnf(ctx, "[release-scanner] query building releases failed: %v", err)
			return
		}
		for _, r := range rows {
			id := r.ID
			go func(relID int64) {
				rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Minute)
				defer cancel()
				if err := b.Trigger(rctx, relID, false); err != nil {
					logs.CtxWarnf(rctx, "[release-scanner] auto trigger release=%d failed: %v", relID, err)
				}
			}(id)
		}
	}
	scan()
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			scan()
		}
	}
}

// Trigger 在 singleflight 内同步执行一次完整断点续跑；explicit=false 时跳过门禁失败停放（parked）的 Release。
func (b *ReleaseBuilder) Trigger(ctx context.Context, releaseID int64, explicit bool) error {
	if releaseID <= 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "release_id is required"))
	}
	_, err, _ := b.sf.Do(strconv.FormatInt(releaseID, 10), func() (any, error) {
		return nil, b.run(ctx, releaseID, explicit)
	})
	return err
}

type releaseBuildRow struct {
	ID                 int64  `gorm:"column:id"`
	KnowledgeID        int64  `gorm:"column:knowledge_id"`
	SpaceID            int64  `gorm:"column:space_id"`
	Version            string `gorm:"column:version"`
	Status             int32  `gorm:"column:status"`
	Stage              int32  `gorm:"column:stage"`
	EmbeddingProfileID int64  `gorm:"column:embedding_profile_id"`
	EmbeddingDim       int32  `gorm:"column:embedding_dim"`
	SourceDraftRev     int64  `gorm:"column:source_draft_rev"`
	BaselineReleaseID  int64  `gorm:"column:baseline_release_id"`
	ManifestHash       string `gorm:"column:manifest_hash"`
	DataCopied         bool   `gorm:"column:data_copied"`
	IndexesReady       bool   `gorm:"column:indexes_ready"`
	GateResultRaw      []byte `gorm:"column:gate_result_raw"`
	ForceGate          bool   `gorm:"column:force_gate"`
	ForceReason        string `gorm:"column:force_reason"`
}

func (b *ReleaseBuilder) loadRow(ctx context.Context, releaseID int64) (*releaseBuildRow, error) {
	var r releaseBuildRow
	res := b.svc.db.WithContext(ctx).Raw(`SELECT id, knowledge_id, space_id, version, status, stage,
		embedding_profile_id, embedding_dim, source_draft_rev, baseline_release_id, manifest_hash,
		data_copied, indexes_ready, COALESCE(gate_result, '{}'::jsonb)::text AS gate_result_raw, force_gate, force_reason
		FROM knowledge_release WHERE id = ?`, releaseID).Scan(&r)
	if res.Error != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", res.Error.Error()))
	}
	if res.RowsAffected == 0 {
		return nil, nil
	}
	return &r, nil
}

func gateResultStatus(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var g struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		return ""
	}
	return g.Status
}

func (b *ReleaseBuilder) run(ctx context.Context, releaseID int64, explicit bool) error {
	rel, err := b.loadRow(ctx, releaseID)
	if err != nil {
		return err
	}
	if rel == nil || rel.Status != ReleaseStatusBuilding {
		return nil
	}
	if !explicit && rel.DataCopied && rel.IndexesReady && rel.Stage == 3 &&
		gateResultStatus(rel.GateResultRaw) == "failed" && !rel.ForceGate {
		return nil
	}
	failWithLastErr := func(e error) error {
		if e == nil || errors.Is(e, errReleaseGone) {
			return nil
		}
		// 门禁失败已由 evaluateGateJSON 写入干净、精确的指标摘要到 last_error，避免被带 code/stack 的 error.Error() 覆盖。
		var se errorx.StatusError
		if errors.As(e, &se) && se.Code() == errno.ErrKnowledgeGateFailedCode {
			return e
		}
		msg := sanitizePublicErrorMessage(e)
		if len([]rune(msg)) > 480 {
			msg = string([]rune(msg)[:480])
		}
		_ = b.svc.db.WithContext(context.WithoutCancel(ctx)).Exec(
			"UPDATE knowledge_release SET last_error = ?, updated_at = ? WHERE id = ? AND status = 1",
			msg, time.Now().UnixMilli(), releaseID).Error
		return e
	}

	if !rel.DataCopied {
		if rel.Stage == 0 {
			if err := b.runStageReembed(ctx, rel); err != nil {
				return failWithLastErr(err)
			}
			rel, err = b.loadRow(ctx, releaseID)
			if err != nil || rel == nil || rel.Status != ReleaseStatusBuilding {
				return nil
			}
		}
		if err := b.runTA(ctx, rel); err != nil {
			return failWithLastErr(err)
		}
		rel, err = b.loadRow(ctx, releaseID)
		if err != nil || rel == nil || rel.Status != ReleaseStatusBuilding {
			return nil
		}
	}
	if !rel.IndexesReady {
		if err := b.runStageIndex(ctx, rel); err != nil {
			return failWithLastErr(err)
		}
		rel, err = b.loadRow(ctx, releaseID)
		if err != nil || rel == nil || rel.Status != ReleaseStatusBuilding {
			return nil
		}
	}
	gateJSON, err := b.svc.evaluateGateJSON(ctx, rel)
	if err != nil {
		return failWithLastErr(err)
	}
	if err := b.runTC(ctx, rel, gateJSON); err != nil {
		return err
	}
	return nil
}

// runStageReembed 阶段 0：发布新版本时若全局默认向量模型与原知识库绑定模型不一致，先按目标模型全量重建草稿切片向量（可断点续跑）。
func (b *ReleaseBuilder) runStageReembed(ctx context.Context, rel *releaseBuildRow) error {
	targetProfile := rel.EmbeddingProfileID
	if targetProfile <= 0 {
		return errorx.New(errno.ErrKnowledgeEmbeddingProfileNotFoundCode, errorx.KV("msg", "release target embedding profile is invalid"))
	}
	for round := 0; round < 3; round++ {
		lastID := int64(0)
		for {
			// 每批前检查发布是否已被用户取消，避免浪费上游向量调用。
			var curStatus int32
			_ = b.svc.db.WithContext(ctx).Raw("SELECT status FROM knowledge_release WHERE id = ?", rel.ID).Scan(&curStatus).Error
			if curStatus != ReleaseStatusBuilding {
				return errReleaseGone
			}
			targets := make([]draftEmbedTarget, 0, 500)
			err := b.svc.db.WithContext(ctx).Raw(`SELECT id, document_id, index_text, content_hash
				FROM knowledge_draft_slice
				WHERE knowledge_id = ? AND id > ? AND (embedding IS NULL OR embedding_profile_id <> ?)
				ORDER BY id ASC LIMIT 500`, rel.KnowledgeID, lastID, targetProfile).Scan(&targets).Error
			if err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
			if len(targets) == 0 {
				break
			}
			if _, err := b.svc.embedTargets(ctx, rel.KnowledgeID, targetProfile, targets); err != nil {
				return err
			}
			lastID = targets[len(targets)-1].ID
			if len(targets) < 500 {
				break
			}
		}
		var remain int64
		if err := b.svc.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM knowledge_draft_slice
			WHERE knowledge_id = ? AND (embedding IS NULL OR embedding_profile_id <> ?)`, rel.KnowledgeID, targetProfile).Scan(&remain).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if remain == 0 {
			break
		}
	}
	var docIDs []int64
	if err := b.svc.db.WithContext(ctx).Raw("SELECT id FROM knowledge_document WHERE knowledge_id = ? AND deleted_at IS NULL ORDER BY id ASC", rel.KnowledgeID).Scan(&docIDs).Error; err != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	var kbDraftRev int64
	_ = b.svc.db.WithContext(ctx).Raw("SELECT draft_rev FROM knowledge WHERE id = ?", rel.KnowledgeID).Scan(&kbDraftRev).Error
	for _, docID := range docIDs {
		if err := b.svc.convergeDocumentStatusTx(ctx, b.svc.db, docID, kbDraftRev, targetProfile); err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
	}
	var remain int64
	_ = b.svc.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM knowledge_draft_slice
		WHERE knowledge_id = ? AND (embedding IS NULL OR embedding_profile_id <> ?)`, rel.KnowledgeID, targetProfile).Scan(&remain).Error
	if remain > 0 {
		return errorx.New(errno.ErrKnowledgeEmbeddingCode, errorx.KV("msg", fmt.Sprintf("reembed still has %d unembedded slices", remain)))
	}
	if err := b.svc.db.WithContext(ctx).Exec(
		"UPDATE knowledge_release SET stage = 1, last_error = '', updated_at = ? WHERE id = ? AND status = 1 AND stage = 0",
		time.Now().UnixMilli(), rel.ID).Error; err != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	return nil
}

// runTA 阶段 1（事务 TA）：先咨询锁 -> knowledge FOR UPDATE -> release FOR UPDATE，复核就绪后拷贝草稿快照并算 manifest_hash。
func (b *ReleaseBuilder) runTA(ctx context.Context, rel *releaseBuildRow) error {
	return b.svc.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "newcoze_kb_release:"+strconv.FormatInt(rel.KnowledgeID, 10)).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		var kb struct {
			DraftRev           int64 `gorm:"column:draft_rev"`
			Status             int32 `gorm:"column:status"`
			EmbeddingProfileID int64 `gorm:"column:embedding_profile_id"`
		}
		kr := tx.Raw("SELECT draft_rev, status, embedding_profile_id FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR UPDATE", rel.KnowledgeID).Scan(&kb)
		if kr.Error != nil {
			return kr.Error
		}
		if kr.RowsAffected == 0 {
			return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "knowledge not found"))
		}
		if kb.Status != KnowledgeStatusEnabled {
			return errorx.New(errno.ErrKnowledgeDisabledCode)
		}
		var locked struct {
			Status     int32 `gorm:"column:status"`
			DataCopied bool  `gorm:"column:data_copied"`
		}
		lr := tx.Raw("SELECT status, data_copied FROM knowledge_release WHERE id = ? AND knowledge_id = ? FOR UPDATE", rel.ID, rel.KnowledgeID).Scan(&locked)
		if lr.Error != nil {
			return lr.Error
		}
		if lr.RowsAffected == 0 || locked.Status != ReleaseStatusBuilding {
			return errReleaseGone
		}
		if locked.DataCopied {
			return nil
		}
		if kb.EmbeddingProfileID != rel.EmbeddingProfileID {
			return errorx.New(errno.ErrKnowledgeEmbeddingProfileNotFoundCode, errorx.KV("msg", "knowledge embedding profile changed during release build"))
		}
		// 锁内复核全部文档就绪（status=1 且 draft_rev<=indexed_draft_rev）且存在文档。
		var docStats struct {
			Total  int64 `gorm:"column:total_cnt"`
			NotRdy int64 `gorm:"column:not_ready_cnt"`
		}
		if err := tx.Raw(`SELECT
			COUNT(*)::bigint AS total_cnt,
			COUNT(*) FILTER (WHERE status <> 1 OR draft_rev > indexed_draft_rev)::bigint AS not_ready_cnt
			FROM knowledge_document WHERE knowledge_id = ? AND deleted_at IS NULL`, rel.KnowledgeID).Scan(&docStats).Error; err != nil {
			return err
		}
		if docStats.Total == 0 || docStats.NotRdy > 0 {
			return errorx.New(errno.ErrKnowledgeDocNotReadyCode, errorx.KV("msg", "draft documents are not all ready for release"))
		}
		var draftSlices struct {
			Total int64 `gorm:"column:total_cnt"`
			Ready int64 `gorm:"column:ready_cnt"`
		}
		if err := tx.Raw(`SELECT
			COUNT(*)::bigint AS total_cnt,
			COUNT(*) FILTER (WHERE s.embedding IS NOT NULL AND s.embedding_profile_id = ?)::bigint AS ready_cnt
			FROM knowledge_draft_slice s
			JOIN knowledge_document d ON d.id = s.document_id AND d.deleted_at IS NULL AND d.status = 1 AND d.draft_rev <= d.indexed_draft_rev
			WHERE s.knowledge_id = ?`, rel.EmbeddingProfileID, rel.KnowledgeID).Scan(&draftSlices).Error; err != nil {
			return err
		}
		if draftSlices.Total == 0 || draftSlices.Ready != draftSlices.Total {
			return errorx.New(errno.ErrKnowledgeDocNotReadyCode, errorx.KV("msg", "draft slices are still being embedded"))
		}
		part, err := PartitionName(rel.ID)
		if err != nil {
			return err
		}
		ddls, err := buildPartitionDDL(part, int(rel.EmbeddingDim))
		if err != nil {
			return err
		}
		if err := tx.Exec(ddls[0]).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		copySQL := fmt.Sprintf(`INSERT INTO %s
  (release_id, slice_id, knowledge_id, document_id, sequence, document_name,
   content, context_content, index_text, content_hash, metadata,
   embedding, embedding_profile_id, char_count)
SELECT ?, s.id, s.knowledge_id, s.document_id, s.sequence, d.name,
       s.content, s.context_content, s.index_text, s.content_hash, s.metadata,
       s.embedding, s.embedding_profile_id, s.char_count
FROM knowledge_draft_slice s
JOIN knowledge_document d ON d.id = s.document_id AND d.knowledge_id = ? AND d.deleted_at IS NULL
   AND d.status = 1 AND d.draft_rev <= d.indexed_draft_rev
WHERE s.knowledge_id = ?
  AND s.embedding IS NOT NULL AND s.embedding_profile_id = ?
ORDER BY s.id ASC`, part)
		cr := tx.Exec(copySQL, rel.ID, rel.KnowledgeID, rel.KnowledgeID, rel.EmbeddingProfileID)
		if cr.Error != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", cr.Error.Error()))
		}
		if cr.RowsAffected != draftSlices.Total || cr.RowsAffected <= 0 {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", fmt.Sprintf("copied slices %d != draft slices %d", cr.RowsAffected, draftSlices.Total)))
		}
		// 锁内复核通过后原子采用当前 kb.draft_rev 作为快照基准修订号。
		var stats struct {
			Docs   int `gorm:"column:dc"`
			Slices int `gorm:"column:sc"`
		}
		if err := tx.Raw(fmt.Sprintf("SELECT COUNT(DISTINCT document_id)::int AS dc, COUNT(*)::int AS sc FROM %s", part)).Scan(&stats).Error; err != nil {
			return err
		}
		mrows := make([]struct {
			SliceID      int64  `gorm:"column:slice_id"`
			ContentHash  string `gorm:"column:content_hash"`
			ContextText  string `gorm:"column:context_content"`
			DocName      string `gorm:"column:document_name"`
			Sequence     int64  `gorm:"column:sequence"`
			ProfileID    int64  `gorm:"column:embedding_profile_id"`
			MetadataText string `gorm:"column:metadata_text"`
		}, 0)
		if err := tx.Raw(fmt.Sprintf(`SELECT slice_id, content_hash, context_content, document_name, sequence,
			embedding_profile_id, COALESCE(metadata, '{}'::jsonb)::text AS metadata_text FROM %s`, part)).Scan(&mrows).Error; err != nil {
			return err
		}
		inputs := make([]SliceContentHash, 0, len(mrows))
		for _, mr := range mrows {
			canon := canonicalJSONString(mr.MetadataText)
			rowHash := sha256Hex(fmt.Sprintf("%s\n%s\n%s\n%d\n%d\n%s", mr.ContentHash, mr.ContextText, mr.DocName, mr.Sequence, mr.ProfileID, canon))
			inputs = append(inputs, SliceContentHash{SliceID: mr.SliceID, ContentHash: rowHash})
		}
		mh, err := ComputeManifestHash(inputs)
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		return tx.Exec(`UPDATE knowledge_release
			SET data_copied = TRUE, manifest_hash = ?, doc_count = ?, slice_count = ?, source_draft_rev = ?,
			    stage = 2, last_error = '', updated_at = ?
			WHERE id = ?`, mh, stats.Docs, stats.Slices, kb.DraftRev, now, rel.ID).Error
	})
}

func canonicalJSONString(raw string) string {
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil || v == nil {
		return "{}"
	}
	b, err := json.Marshal(v) // encoding/json 对 map key 字典序排序，保证跨调用 canonical
	if err != nil {
		return "{}"
	}
	return string(b)
}

// runStageIndex 阶段 2：专用连接 session 级 advisory lock + 单事务 DROP 无效索引 + CREATE 3 个索引，再 ANALYZE。
func (b *ReleaseBuilder) runStageIndex(ctx context.Context, rel *releaseBuildRow) error {
	part, err := PartitionName(rel.ID)
	if err != nil {
		return err
	}
	ddls, err := buildPartitionDDL(part, int(rel.EmbeddingDim))
	if err != nil {
		return err
	}
	sqlDB, err := b.svc.db.DB()
	if err != nil {
		return err
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	lockKey := "newcoze_kb_release_stage2:" + strconv.FormatInt(rel.ID, 10)
	if _, err := conn.ExecContext(ctx, "SET lock_timeout = '0'"); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock(hashtextextended($1, 0))", lockKey); err != nil {
		return err
	}
	defer func() {
		uctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(uctx, "SELECT pg_advisory_unlock(hashtextextended($1, 0))", lockKey)
	}()

	// 复核 3 个索引是否均已有效存在，避免半成品跳步。
	needRebuild := true
	names := []string{part + "_bm25", part + "_hnsw", part + "_doc_idx"}
	validRows := make([]struct {
		RelName    string `gorm:"column:relname"`
		IndIsValid bool   `gorm:"column:indisvalid"`
	}, 0)
	if err := b.svc.db.WithContext(ctx).Raw(`SELECT c.relname, i.indisvalid
		FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
		WHERE c.relname IN ? AND c.relkind = 'i'`, names).Scan(&validRows).Error; err != nil {
		return err
	}
	validMap := make(map[string]bool, len(validRows))
	for _, vr := range validRows {
		validMap[vr.RelName] = vr.IndIsValid
	}
	if validMap[part+"_bm25"] && validMap[part+"_hnsw"] && validMap[part+"_doc_idx"] {
		needRebuild = false
	}
	if needRebuild {
		err = b.svc.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec("SET LOCAL lock_timeout = '0'").Error; err != nil {
				return err
			}
			if err := tx.Exec("SET LOCAL statement_timeout = '1800000'").Error; err != nil {
				return err
			}
			bad := make([]string, 0)
			if err := tx.Raw(`SELECT c.relname FROM pg_class c
				JOIN pg_index i ON i.indexrelid = c.oid
				JOIN pg_class t ON t.oid = i.indrelid
				WHERE t.relname = ? AND (NOT i.indisvalid OR NOT i.indisready)`, part).Scan(&bad).Error; err != nil {
				return err
			}
			for _, idxName := range bad {
				if !indexNameRe.MatchString(idxName) {
					return fmt.Errorf("unexpected index name %q on partition %s", idxName, part)
				}
				if err := tx.Exec("DROP INDEX IF EXISTS " + idxName).Error; err != nil {
					return err
				}
			}
			for _, idxDDL := range ddls[1:] {
				if err := tx.Exec(idxDDL).Error; err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
	}
	if _, err := conn.ExecContext(ctx, "ANALYZE "+part); err != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	now := time.Now().UnixMilli()
	res := b.svc.db.WithContext(ctx).Exec(`UPDATE knowledge_release
		SET indexes_ready = TRUE, stage = 3, updated_at = ?
		WHERE id = ? AND status = 1 AND data_copied = TRUE`, now, rel.ID)
	if res.Error != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", res.Error.Error()))
	}
	if res.RowsAffected == 0 {
		return errReleaseGone
	}
	return nil
}

// runTC 切流短事务：KB 行锁内复核 KB.status==1 与 release.status==1，成功后原子置 active 并推进 latest 指针。
func (b *ReleaseBuilder) runTC(ctx context.Context, rel *releaseBuildRow, gateJSON []byte) error {
	err := b.svc.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "newcoze_kb_release:"+strconv.FormatInt(rel.KnowledgeID, 10)).Error; err != nil {
			return err
		}
		var kbStatus int32
		kr := tx.Raw("SELECT status FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR UPDATE", rel.KnowledgeID).Scan(&kbStatus)
		if kr.Error != nil {
			return kr.Error
		}
		if kr.RowsAffected == 0 {
			return errTCAbort
		}
		var relStatus int32
		rr := tx.Raw("SELECT status FROM knowledge_release WHERE id = ? AND knowledge_id = ? FOR UPDATE", rel.ID, rel.KnowledgeID).Scan(&relStatus)
		if rr.Error != nil {
			return rr.Error
		}
		if rr.RowsAffected == 0 || relStatus != ReleaseStatusBuilding {
			return errTCAbort
		}
		if kbStatus != KnowledgeStatusEnabled {
			return errTCDisabled
		}
		now := time.Now().UnixMilli()
		if err := tx.Exec(`UPDATE knowledge_release
			SET status = 2, gate_result = CAST(? AS jsonb), published_at = ?, updated_at = ?, last_error = ''
			WHERE id = ?`, string(gateJSON), now, now, rel.ID).Error; err != nil {
			return err
		}
		return tx.Exec("UPDATE knowledge SET latest_release_id = ?, updated_at = ? WHERE id = ?", rel.ID, now, rel.KnowledgeID).Error
	})
	if errors.Is(err, errTCAbort) {
		return nil
	}
	if errors.Is(err, errTCDisabled) {
		// 单独短语句落 last_error='knowledge disabled'，保留 building 状态放弃切流。
		_ = b.svc.db.WithContext(context.WithoutCancel(ctx)).Exec(
			"UPDATE knowledge_release SET last_error = 'knowledge disabled', updated_at = ? WHERE id = ? AND status = 1",
			time.Now().UnixMilli(), rel.ID).Error
		return errorx.New(errno.ErrKnowledgeDisabledCode)
	}
	if err != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	return nil
}
