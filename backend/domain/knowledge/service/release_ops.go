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
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
	semv "github.com/newcoze/newcoze/backend/pkg/semver"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type releaseRowViewScan struct {
	ID                 int64  `gorm:"column:id"`
	KnowledgeID        int64  `gorm:"column:knowledge_id"`
	Version            string `gorm:"column:version"`
	Status             int32  `gorm:"column:status"`
	Stage              int32  `gorm:"column:stage"`
	ManifestHash       string `gorm:"column:manifest_hash"`
	DocCount           int32  `gorm:"column:doc_count"`
	SliceCount         int32  `gorm:"column:slice_count"`
	SourceDraftRev     int64  `gorm:"column:source_draft_rev"`
	BaselineReleaseID  int64  `gorm:"column:baseline_release_id"`
	EmbeddingProfileID int64  `gorm:"column:embedding_profile_id"`
	EmbeddingDim       int32  `gorm:"column:embedding_dim"`
	DataCopied         bool   `gorm:"column:data_copied"`
	IndexesReady       bool   `gorm:"column:indexes_ready"`
	GateText           string `gorm:"column:gate_text"`
	ForceGate          bool   `gorm:"column:force_gate"`
	ForceReason        string `gorm:"column:force_reason"`
	LastError          string `gorm:"column:last_error"`
	CreatorID          int64  `gorm:"column:creator_id"`
	CreatedAt          int64  `gorm:"column:created_at"`
	PublishedAt        int64  `gorm:"column:published_at"`
	RevokedAt          int64  `gorm:"column:revoked_at"`
	RevokedReason      string `gorm:"column:revoked_reason"`
	PurgedAt           int64  `gorm:"column:purged_at"`
	IsLatest           bool   `gorm:"column:is_latest"`
}

const releaseViewSelectSQL = `r.id, r.knowledge_id, r.version, r.status, r.stage, r.manifest_hash,
	r.doc_count, r.slice_count, r.source_draft_rev, r.baseline_release_id, r.embedding_profile_id, r.embedding_dim,
	r.data_copied, r.indexes_ready,
	CASE WHEN r.gate_result IS NULL THEN '' ELSE r.gate_result::text END AS gate_text,
	r.force_gate, r.force_reason, r.last_error, r.creator_id, r.created_at,
	COALESCE(r.published_at, 0) AS published_at, COALESCE(r.revoked_at, 0) AS revoked_at, r.revoked_reason,
	COALESCE(r.purged_at, 0) AS purged_at,
	(k.latest_release_id = r.id AND r.status = 2) AS is_latest
	FROM knowledge_release r JOIN knowledge k ON k.id = r.knowledge_id`

func toReleaseView(r *releaseRowViewScan, inUseCount int64) *ReleaseView {
	v := &ReleaseView{
		ReleaseID:          r.ID,
		DatasetID:          r.KnowledgeID,
		Version:            r.Version,
		Status:             r.Status,
		Stage:              r.Stage,
		ManifestHash:       r.ManifestHash,
		DocCount:           r.DocCount,
		SliceCount:         r.SliceCount,
		SourceDraftRev:     r.SourceDraftRev,
		BaselineReleaseID:  r.BaselineReleaseID,
		EmbeddingProfileID: r.EmbeddingProfileID,
		EmbeddingDim:       r.EmbeddingDim,
		DataCopied:         r.DataCopied,
		IndexesReady:       r.IndexesReady,
		ForceGate:          r.ForceGate,
		ForceReason:        r.ForceReason,
		LastError:          r.LastError,
		CreatorID:          r.CreatorID,
		CreatedAt:          r.CreatedAt,
		PublishedAt:        r.PublishedAt,
		RevokedAt:          r.RevokedAt,
		RevokedReason:      r.RevokedReason,
		PurgedAt:           r.PurgedAt,
		IsLatest:           r.IsLatest,
		InUseCount:         inUseCount,
	}
	if strings.TrimSpace(r.GateText) != "" {
		var gv GateResultView
		if err := json.Unmarshal([]byte(r.GateText), &gv); err == nil {
			v.GateResult = &gv
		}
	}
	return v
}

func (k *knowledgeSVC) TriggerRelease(ctx context.Context, releaseID int64, explicit bool) error {
	return k.builder.Trigger(ctx, releaseID, explicit)
}

func (k *knowledgeSVC) CreateRelease(ctx context.Context, request *CreateReleaseDomainRequest) (*CreateReleaseDomainResponse, error) {
	if request == nil || request.KnowledgeID <= 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "dataset_id is required"))
	}
	if request.ForceGate {
		fr := strings.TrimSpace(request.ForceReason)
		runes := utf8.RuneCountInString(fr)
		if runes < 6 || runes > 500 {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "force_reason length must be 6..500 chars when force_gate is true"))
		}
	}
	kbID := request.KnowledgeID
	var out *CreateReleaseDomainResponse
	err := k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "newcoze_kb_release:"+strconv.FormatInt(kbID, 10)).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		var kb struct {
			ID                 int64  `gorm:"column:id"`
			Status             int32  `gorm:"column:status"`
			DraftRev           int64  `gorm:"column:draft_rev"`
			EmbeddingProfileID int64  `gorm:"column:embedding_profile_id"`
			LatestReleaseID    int64  `gorm:"column:latest_release_id"`
			LastReleaseVersion string `gorm:"column:last_release_version"`
		}
		kr := tx.Raw(`SELECT id, status, draft_rev, embedding_profile_id, latest_release_id, last_release_version
			FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR UPDATE`, kbID).Scan(&kb)
		if kr.Error != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", kr.Error.Error()))
		}
		if kr.RowsAffected == 0 {
			return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "knowledge not found"))
		}
		if kb.Status != KnowledgeStatusEnabled {
			return errorx.New(errno.ErrKnowledgeDisabledCode)
		}
		if kb.EmbeddingProfileID <= 0 {
			return errorx.New(errno.ErrKnowledgeEmbeddingProfileNotFoundCode, errorx.KV("msg", "knowledge embedding_profile_id is 0"))
		}
		var prof struct {
			ID  int64 `gorm:"column:id"`
			Dim int32 `gorm:"column:dim"`
		}
		pr := tx.Raw("SELECT id, dim FROM knowledge_embedding_profile WHERE id = ?", kb.EmbeddingProfileID).Scan(&prof)
		if pr.RowsAffected == 0 {
			return errorx.New(errno.ErrKnowledgeEmbeddingProfileNotFoundCode, errorx.KV("msg", "knowledge embedding profile does not exist"))
		}

		// 草稿就绪检查（5.3.1 第 3 步全部条件）。
		var readyStats struct {
			DocCount      int64 `gorm:"column:doc_cnt"`
			UnreadyDocs   int64 `gorm:"column:unready_doc_cnt"`
			SliceCount    int64 `gorm:"column:slice_cnt"`
			UnreadySlices int64 `gorm:"column:unready_slice_cnt"`
		}
		if err := tx.Raw(`SELECT
			(SELECT COUNT(*) FROM knowledge_document WHERE knowledge_id = ? AND deleted_at IS NULL) AS doc_cnt,
			(SELECT COUNT(*) FROM knowledge_document WHERE knowledge_id = ? AND deleted_at IS NULL AND (status <> 1 OR draft_rev > indexed_draft_rev)) AS unready_doc_cnt,
			(SELECT COUNT(*) FROM knowledge_draft_slice WHERE knowledge_id = ?) AS slice_cnt,
			(SELECT COUNT(*) FROM knowledge_draft_slice WHERE knowledge_id = ? AND (embedding IS NULL OR embedding_profile_id <> ?)) AS unready_slice_cnt`,
			kbID, kbID, kbID, kbID, kb.EmbeddingProfileID).Scan(&readyStats).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if readyStats.DocCount == 0 || readyStats.UnreadyDocs > 0 || readyStats.SliceCount == 0 || readyStats.UnreadySlices > 0 {
			return errorx.New(errno.ErrKnowledgeDocNotReadyCode, errorx.KV("msg", "draft has unready documents or unembedded slices; wait until all documents are status=1"))
		}

		version := strings.TrimSpace(request.Version)
		if version == "" {
			version = semv.NextPatch(kb.LastReleaseVersion)
			if version == "" {
				return errorx.New(errno.ErrKnowledgeSystemCode, errorx.KV("msg", "failed to compute next version"))
			}
		} else {
			if _, _, _, perr := semv.Parse(version); perr != nil {
				return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "version must be strict vX.Y.Z"))
			}
			if kb.LastReleaseVersion != "" {
				cmp, cerr := semv.Compare(version, kb.LastReleaseVersion)
				if cerr != nil || cmp <= 0 {
					return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "version must be strictly greater than last_release_version "+kb.LastReleaseVersion))
				}
			}
		}
		var nonPurged, buildingCnt int64
		if err := tx.Raw("SELECT COUNT(*) FROM knowledge_release WHERE knowledge_id = ? AND status <> 4", kbID).Scan(&nonPurged).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if nonPurged >= DefaultMaxNonPurgedReleasesPerKnowledge {
			return errorx.New(errno.ErrKnowledgeReleaseLimitExceededCode, errorx.KV("msg", "non-purged release count reached 50; purge old revoked releases first"))
		}
		_ = tx.Raw("SELECT COUNT(*) FROM knowledge_release WHERE knowledge_id = ? AND status = 1", kbID).Scan(&buildingCnt).Error
		if buildingCnt > 0 {
			return errorx.New(errno.ErrKnowledgeReleaseInProgressCode, errorx.KV("msg", "knowledge already has a building release"))
		}
		releaseID, err := k.idgen.GenID(ctx)
		if err != nil {
			return errorx.New(errno.ErrKnowledgeIDGenCode, errorx.KV("msg", err.Error()))
		}
		now := time.Now().UnixMilli()
		if err := tx.Exec("UPDATE knowledge SET last_release_version = ?, updated_at = ? WHERE id = ?", version, now, kbID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		ins := tx.Exec(`INSERT INTO knowledge_release
			(id, knowledge_id, space_id, version, status, stage, embedding_profile_id, embedding_dim,
			 source_draft_rev, baseline_release_id, creator_id, created_at, updated_at, force_gate, force_reason)
			VALUES (?, ?, (SELECT space_id FROM knowledge WHERE id = ?), ?, 1, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			releaseID, kbID, kbID, version, kb.EmbeddingProfileID, prof.Dim, kb.DraftRev, kb.LatestReleaseID,
			request.CreatorID, now, now, request.ForceGate, strings.TrimSpace(request.ForceReason))
		if ins.Error != nil {
			if isUniqueViolationErr(ins.Error) {
				return errorx.New(errno.ErrKnowledgeReleaseInProgressCode, errorx.KV("msg", "another building release exists or version duplicated"))
			}
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", ins.Error.Error()))
		}
		out = &CreateReleaseDomainResponse{ReleaseID: releaseID, Version: version, Status: ReleaseStatusBuilding}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// 提交 T0 后立即异步触发构建（断连不取消，后台 scanner 每 30s 兜底接管）。
	relID := out.ReleaseID
	go func(id int64) {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Minute)
		defer cancel()
		if err := k.builder.Trigger(rctx, id, true); err != nil {
			logs.CtxInfof(rctx, "[CreateRelease] async initial trigger release=%d finished with err=%v", id, err)
		}
	}(relID)
	return out, nil
}

func (k *knowledgeSVC) triggerReleaseAsync(ctx context.Context, releaseID int64) {
	go func(id int64) {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Minute)
		defer cancel()
		if err := k.builder.Trigger(rctx, id, true); err != nil {
			logs.CtxWarnf(rctx, "[ReleaseTriggerAsync] release=%d trigger failed: %v", id, err)
		}
	}(releaseID)
}

func (k *knowledgeSVC) RetryRelease(ctx context.Context, knowledgeID, releaseID int64) error {
	var status int32
	r := k.db.WithContext(ctx).Raw("SELECT status FROM knowledge_release WHERE id = ? AND knowledge_id = ?", releaseID, knowledgeID).Scan(&status)
	if r.Error != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", r.Error.Error()))
	}
	if r.RowsAffected == 0 || status != ReleaseStatusBuilding {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "only building release can be retried"))
	}
	_ = k.db.WithContext(ctx).Exec("UPDATE knowledge_release SET last_error = '', updated_at = ? WHERE id = ?", time.Now().UnixMilli(), releaseID).Error
	k.triggerReleaseAsync(ctx, releaseID)
	return nil
}

func (k *knowledgeSVC) ForcePassRelease(ctx context.Context, knowledgeID, releaseID int64, forceReason string) error {
	fr := strings.TrimSpace(forceReason)
	runes := utf8.RuneCountInString(fr)
	if runes < 6 || runes > 500 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "force_reason length must be 6..500 chars"))
	}
	now := time.Now().UnixMilli()
	u := k.db.WithContext(ctx).Exec(`UPDATE knowledge_release
		SET force_gate = TRUE, force_reason = ?, last_error = '', updated_at = ?
		WHERE id = ? AND knowledge_id = ? AND status = 1`, fr, now, releaseID, knowledgeID)
	if u.Error != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", u.Error.Error()))
	}
	if u.RowsAffected == 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "only building release can be force-passed"))
	}
	k.triggerReleaseAsync(ctx, releaseID)
	return nil
}

func (k *knowledgeSVC) CancelRelease(ctx context.Context, knowledgeID, releaseID int64) error {
	return k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var kbID int64
		kr := tx.Raw("SELECT id FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR UPDATE", knowledgeID).Scan(&kbID)
		if kr.Error != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", kr.Error.Error()))
		}
		var status int32
		rr := tx.Raw("SELECT status FROM knowledge_release WHERE id = ? AND knowledge_id = ? FOR UPDATE", releaseID, knowledgeID).Scan(&status)
		if rr.Error != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", rr.Error.Error()))
		}
		if rr.RowsAffected == 0 {
			// The release does not exist: it was never created, it has already been
			// cancelled, or it belongs to another knowledge base. Returning an error
			// keeps this endpoint consistent with revoke / purge / detail and avoids
			// silently reporting a successful cancellation for a release that was
			// never cancelled.
			return errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "release not found"))
		}
		if status != ReleaseStatusBuilding {
			return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "only building release can be canceled"))
		}
		part, err := PartitionName(releaseID)
		if err != nil {
			return err
		}
		if err := tx.Exec("DROP TABLE IF EXISTS " + part).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if err := tx.Exec("DELETE FROM knowledge_slice_hit_stat WHERE release_id = ?", releaseID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		return tx.Exec("DELETE FROM knowledge_release WHERE id = ? AND status = 1", releaseID).Error
	})
}

func normalizePage(page, size int32) (int32, int32) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	return page, size
}

func (k *knowledgeSVC) ListRelease(ctx context.Context, knowledgeID int64, status, page, size int32) ([]*ReleaseView, int64, error) {
	page, size = normalizePage(page, size)
	cond := "r.knowledge_id = ?"
	args := []any{knowledgeID}
	if status != 0 {
		if status < 1 || status > 4 {
			return nil, 0, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "status filter must be 1..4"))
		}
		cond += " AND r.status = ?"
		args = append(args, status)
	}
	var total int64
	if err := k.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM knowledge_release r WHERE `+cond, args...).Scan(&total).Error; err != nil {
		return nil, 0, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	qArgs := append(append([]any{}, args...), size, (page-1)*size)
	rows := make([]releaseRowViewScan, 0)
	err := k.db.WithContext(ctx).Raw(`SELECT `+releaseViewSelectSQL+` WHERE `+cond+` ORDER BY r.created_at DESC, r.id DESC LIMIT ? OFFSET ?`, qArgs...).Scan(&rows).Error
	if err != nil {
		return nil, 0, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	out := make([]*ReleaseView, 0, len(rows))
	for i := range rows {
		out = append(out, toReleaseView(&rows[i], 0))
	}
	return out, total, nil
}

func (k *knowledgeSVC) GetReleaseDetail(ctx context.Context, knowledgeID, releaseID int64) (*ReleaseView, error) {
	rows := make([]releaseRowViewScan, 0, 1)
	err := k.db.WithContext(ctx).Raw(`SELECT `+releaseViewSelectSQL+` WHERE r.knowledge_id = ? AND r.id = ?`, knowledgeID, releaseID).Scan(&rows).Error
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	if len(rows) == 0 {
		return nil, errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "release not found"))
	}
	var inUse int64
	_ = k.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM workflow_version_dependency
		WHERE resource_type = 1 AND release_id = ? AND deleted_at IS NULL`, releaseID).Scan(&inUse).Error
	return toReleaseView(&rows[0], inUse), nil
}

func (k *knowledgeSVC) RevokeRelease(ctx context.Context, knowledgeID, releaseID int64, reason string) error {
	if utf8.RuneCountInString(reason) > 500 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "reason length must be <= 500 chars"))
	}
	return k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var kb struct {
			ID              int64 `gorm:"column:id"`
			LatestReleaseID int64 `gorm:"column:latest_release_id"`
		}
		kr := tx.Raw("SELECT id, latest_release_id FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR UPDATE", knowledgeID).Scan(&kb)
		if kr.Error != nil {
			return kr.Error
		}
		if kr.RowsAffected == 0 {
			return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "knowledge not found"))
		}
		var st int32
		rr := tx.Raw("SELECT status FROM knowledge_release WHERE id = ? AND knowledge_id = ? FOR UPDATE", releaseID, knowledgeID).Scan(&st)
		if rr.RowsAffected == 0 {
			return errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "release not found"))
		}
		if st == ReleaseStatusRevoked || st == ReleaseStatusPurged {
			return nil
		}
		if st == ReleaseStatusBuilding {
			return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "building release cannot be revoked; use cancel"))
		}
		now := time.Now().UnixMilli()
		if err := tx.Exec("UPDATE knowledge_release SET status = 3, revoked_at = ?, revoked_reason = ?, updated_at = ? WHERE id = ?",
			now, reason, now, releaseID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if kb.LatestReleaseID == releaseID {
			var nextID int64
			rn := tx.Raw(`SELECT id FROM knowledge_release
				WHERE knowledge_id = ? AND status = 2 AND id <> ?
				ORDER BY published_at DESC, id DESC LIMIT 1`, knowledgeID, releaseID).Scan(&nextID)
			if rn.Error != nil {
				return rn.Error
			}
			return tx.Exec("UPDATE knowledge SET latest_release_id = ?, updated_at = ? WHERE id = ?", nextID, now, knowledgeID).Error
		}
		return nil
	})
}

func (k *knowledgeSVC) PurgeRelease(ctx context.Context, knowledgeID, releaseID int64, confirmInUse bool) error {
	return k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var kbID int64
		_ = tx.Raw("SELECT id FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR UPDATE", knowledgeID).Scan(&kbID)
		if kbID == 0 {
			return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "knowledge not found"))
		}
		var st int32
		rr := tx.Raw("SELECT status FROM knowledge_release WHERE id = ? AND knowledge_id = ? FOR UPDATE", releaseID, knowledgeID).Scan(&st)
		if rr.RowsAffected == 0 {
			return errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "release not found"))
		}
		if st == ReleaseStatusPurged {
			return nil
		}
		if st != ReleaseStatusRevoked {
			return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "only revoked release can be purged"))
		}
		var refCnt int64
		if err := tx.Raw(`SELECT COUNT(*) FROM workflow_version_dependency
			WHERE resource_type = 1 AND release_id = ? AND deleted_at IS NULL`, releaseID).Scan(&refCnt).Error; err != nil {
			return err
		}
		if refCnt > 0 && !confirmInUse {
			return errorx.New(errno.ErrKnowledgeInUseCode, errorx.KV("msg", fmt.Sprintf("release is referenced by %d workflow versions; pass confirm_in_use=true to confirm", refCnt)))
		}
		part, err := PartitionName(releaseID)
		if err != nil {
			return err
		}
		if err := tx.Exec("DROP TABLE IF EXISTS " + part).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if err := tx.Exec("DELETE FROM knowledge_slice_hit_stat WHERE release_id = ?", releaseID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		now := time.Now().UnixMilli()
		return tx.Exec("UPDATE knowledge_release SET status = 4, purged_at = ?, updated_at = ? WHERE id = ?", now, now, releaseID).Error
	})
}

func (k *knowledgeSVC) SetLatestRelease(ctx context.Context, knowledgeID, releaseID int64) error {
	return k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 先拿 KB FOR UPDATE，与 revoke 的锁顺序完全一致，随后条件 UPDATE 判定 r.status=2，线性一致杜绝把已 revoke ID 写回 latest。
		var kbID int64
		_ = tx.Raw("SELECT id FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR UPDATE", knowledgeID).Scan(&kbID)
		if kbID == 0 {
			return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "knowledge not found"))
		}
		now := time.Now().UnixMilli()
		u := tx.Exec(`UPDATE knowledge k SET latest_release_id = $1, updated_at = $2
			FROM knowledge_release r
			WHERE k.id = $3 AND k.deleted_at IS NULL
			  AND r.id = $1 AND r.knowledge_id = $3 AND r.status = 2`, releaseID, now, knowledgeID)
		if u.Error != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", u.Error.Error()))
		}
		if u.RowsAffected != 1 {
			return errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "target release is not active"))
		}
		return nil
	})
}

type diffSideRow struct {
	SliceID      int64  `gorm:"column:slice_id"`
	DocumentID   int64  `gorm:"column:document_id"`
	DocumentName string `gorm:"column:document_name"`
	Content      string `gorm:"column:content"`
}

func (k *knowledgeSVC) loadDiffSide(releaseID, knowledgeID int64) ([]diffSideRow, error) {
	rows := make([]diffSideRow, 0)
	if releaseID == 0 {
		err := k.db.Raw(`SELECT s.id AS slice_id, s.document_id, COALESCE(d.name,'') AS document_name, s.content
			FROM knowledge_draft_slice s JOIN knowledge_document d ON d.id = s.document_id AND d.deleted_at IS NULL
			WHERE s.knowledge_id = ? ORDER BY s.id ASC`, knowledgeID).Scan(&rows).Error
		return rows, err
	}
	var st int32
	r := k.db.Raw("SELECT status FROM knowledge_release WHERE id = ? AND knowledge_id = ?", releaseID, knowledgeID).Scan(&st)
	if r.RowsAffected == 0 {
		return nil, errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "release not found for diff"))
	}
	if st == ReleaseStatusBuilding {
		return nil, errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "building release cannot be diffed until active"))
	}
	if st == ReleaseStatusPurged {
		return nil, errorx.New(errno.ErrKnowledgeReleaseRevokedCode, errorx.KV("msg", "purged release partition has been dropped"))
	}
	if st != ReleaseStatusActive && st != ReleaseStatusRevoked {
		return nil, errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "release cannot be diffed in current status"))
	}
	part, err := PartitionName(releaseID)
	if err != nil {
		return nil, err
	}
	err = k.db.Raw(fmt.Sprintf(`SELECT slice_id, document_id, document_name, content FROM %s ORDER BY slice_id ASC`, part)).Scan(&rows).Error
	return rows, err
}

func (k *knowledgeSVC) DiffRelease(ctx context.Context, req *DiffReleaseDomainRequest) (*DiffReleaseDomainResponse, error) {
	if req == nil || req.KnowledgeID <= 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "dataset_id is required"))
	}
	if req.BaseReleaseID == 0 && req.TargetReleaseID == 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "base_release_id and target_release_id cannot both be 0"))
	}
	if req.ChangeType != 0 && req.ChangeType != 1 && req.ChangeType != 2 && req.ChangeType != 3 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "change_type must be 0/1/2/3"))
	}
	if req.BaseReleaseID != 0 && req.BaseReleaseID == req.TargetReleaseID {
		// 同一 release 对比自身结果为空，合法返回空 diff（不报错）。
	}
	baseRows, err := k.loadDiffSide(req.BaseReleaseID, req.KnowledgeID)
	if err != nil {
		return nil, err
	}
	targetRows, err := k.loadDiffSide(req.TargetReleaseID, req.KnowledgeID)
	if err != nil {
		return nil, err
	}
	baseDocSet := make(map[int64]bool)
	targetDocSet := make(map[int64]bool)
	for _, r := range baseRows {
		baseDocSet[r.DocumentID] = true
	}
	for _, r := range targetRows {
		targetDocSet[r.DocumentID] = true
	}
	summary := DiffSummaryView{}
	allDiffs := make([]*SliceDiffView, 0)
	i, j := 0, 0
	push := func(ct int32, sid int64, docID int64, docName, oldC, newC string) {
		switch ct {
		case 1:
			summary.AddedCount++
		case 2:
			summary.DeletedCount++
		case 3:
			summary.ModifiedCount++
		}
		allDiffs = append(allDiffs, &SliceDiffView{
			SliceID: sid, DocumentID: docID, DocumentName: docName, ChangeType: ct, OldContent: oldC, NewContent: newC,
		})
	}
	for i < len(baseRows) || j < len(targetRows) {
		if i < len(baseRows) && (j >= len(targetRows) || baseRows[i].SliceID < targetRows[j].SliceID) {
			r := baseRows[i]
			push(2, r.SliceID, r.DocumentID, r.DocumentName, r.Content, "")
			i++
		} else if j < len(targetRows) && (i >= len(baseRows) || targetRows[j].SliceID < baseRows[i].SliceID) {
			r := targetRows[j]
			push(1, r.SliceID, r.DocumentID, r.DocumentName, "", r.Content)
			j++
		} else {
			b, t := baseRows[i], targetRows[j]
			if b.Content != t.Content || b.DocumentName != t.DocumentName {
				push(3, t.SliceID, t.DocumentID, t.DocumentName, b.Content, t.Content)
			}
			i++
			j++
		}
	}
	for docID := range targetDocSet {
		if !baseDocSet[docID] {
			summary.DocAddedCount++
		}
	}
	for docID := range baseDocSet {
		if !targetDocSet[docID] {
			summary.DocDeletedCount++
		}
	}
	filtered := make([]*SliceDiffView, 0)
	for _, d := range allDiffs {
		if req.ChangeType == 0 || int32(d.ChangeType) == req.ChangeType {
			filtered = append(filtered, d)
		}
	}
	page, size := normalizePage(req.Page, req.Size)
	total := int64(len(filtered))
	start := int((page - 1) * size)
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + int(size)
	if end > len(filtered) {
		end = len(filtered)
	}
	return &DiffReleaseDomainResponse{Summary: summary, Changes: filtered[start:end], Total: total}, nil
}

func (k *knowledgeSVC) ListReleaseSlices(ctx context.Context, req *ListReleaseSlicesDomainRequest) ([]*ReleaseSliceView, int64, error) {
	if req == nil || req.KnowledgeID <= 0 || req.ReleaseID <= 0 {
		return nil, 0, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "dataset_id and release_id are required"))
	}
	var st int32
	r := k.db.WithContext(ctx).Raw("SELECT status FROM knowledge_release WHERE id = ? AND knowledge_id = ?", req.ReleaseID, req.KnowledgeID).Scan(&st)
	if r.RowsAffected == 0 {
		return nil, 0, errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "release not found"))
	}
	if st == ReleaseStatusBuilding {
		return nil, 0, errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "release is still building"))
	}
	if st == ReleaseStatusPurged {
		return nil, 0, errorx.New(errno.ErrKnowledgeReleaseRevokedCode, errorx.KV("msg", "release is purged"))
	}
	if st != ReleaseStatusActive && st != ReleaseStatusRevoked {
		return nil, 0, errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "release is not readable"))
	}
	part, err := PartitionName(req.ReleaseID)
	if err != nil {
		return nil, 0, err
	}
	conds := []string{"1=1"}
	args := make([]any, 0)
	if req.DocumentID > 0 {
		conds = append(conds, "document_id = ?")
		args = append(args, req.DocumentID)
	}
	if strings.TrimSpace(req.Keyword) != "" {
		conds = append(conds, "position(lower(?) in lower(content)) > 0")
		args = append(args, strings.TrimSpace(req.Keyword))
	}
	where := strings.Join(conds, " AND ")
	var total int64
	if err := k.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM `+part+` WHERE `+where, args...).Scan(&total).Error; err != nil {
		return nil, 0, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	page, size := normalizePage(req.Page, req.Size)
	qArgs := append(append([]any{}, args...), size, (page-1)*size)
	rows := make([]ReleaseSliceView, 0)
	err = k.db.WithContext(ctx).Raw(fmt.Sprintf(`SELECT slice_id, document_id, document_name, content, context_content, char_count,
		COALESCE(metadata->>'block_type', 'text') AS block_type
		FROM %s WHERE `+where+` ORDER BY sequence ASC, slice_id ASC LIMIT ? OFFSET ?`, part), qArgs...).Scan(&rows).Error
	if err != nil {
		return nil, 0, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	out := make([]*ReleaseSliceView, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, total, nil
}

func (k *knowledgeSVC) ListKnowledgeDependents(ctx context.Context, req *ListDependentsDomainRequest) ([]*DependentView, int64, error) {
	if req == nil || req.KnowledgeID <= 0 {
		return nil, 0, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "dataset_id is required"))
	}
	cond := "d.resource_type = 1 AND d.resource_id = ? AND d.deleted_at IS NULL"
	args := []any{req.KnowledgeID}
	if req.ReleaseID > 0 {
		cond += " AND d.release_id = ?"
		args = append(args, req.ReleaseID)
	}
	var total int64
	if err := k.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM workflow_version_dependency d WHERE `+cond, args...).Scan(&total).Error; err != nil {
		return nil, 0, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	page, size := normalizePage(req.Page, req.Size)
	qArgs := append(append([]any{}, args...), size, (page-1)*size)
	rows := make([]struct {
		WorkflowID      int64  `gorm:"column:workflow_id"`
		WorkflowVersion string `gorm:"column:workflow_version"`
		WorkflowName    string `gorm:"column:workflow_name"`
		ResourceVersion string `gorm:"column:resource_version"`
		ReleaseID       int64  `gorm:"column:release_id"`
		ManifestHash    string `gorm:"column:manifest_hash"`
	}, 0)
	err := k.db.WithContext(ctx).Raw(`SELECT d.workflow_id, d.version AS workflow_version, COALESCE(w.name, '') AS workflow_name,
		d.resource_version, d.release_id, d.manifest_hash
		FROM workflow_version_dependency d
		LEFT JOIN workflow_meta w ON w.id = d.workflow_id AND w.deleted_at IS NULL
		WHERE `+cond+` ORDER BY d.workflow_id ASC, d.version ASC LIMIT ? OFFSET ?`, qArgs...).Scan(&rows).Error
	if err != nil {
		return nil, 0, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	out := make([]*DependentView, 0, len(rows))
	for _, r := range rows {
		out = append(out, &DependentView{
			WorkflowID: r.WorkflowID, WorkflowVersion: r.WorkflowVersion, WorkflowName: r.WorkflowName,
			ResourceVersion: r.ResourceVersion, ReleaseID: r.ReleaseID, ManifestHash: r.ManifestHash,
		})
	}
	return out, total, nil
}

// ---------------- Embedding Profile 域实现 ----------------

func maskProfileAPIKey(ct string) (string, bool) {
	if ct == "" {
		return "", false
	}
	plain, err := secretbox.Decrypt(ct)
	if err != nil {
		return "****", true
	}
	if len(plain) >= 4 {
		return "****" + plain[len(plain)-4:], true
	}
	return "****", true
}

func (k *knowledgeSVC) loadProfileViewByID(ctx context.Context, id int64) (*EmbeddingProfileView, error) {
	var r struct {
		ID               int64  `gorm:"column:id"`
		Provider         string `gorm:"column:provider"`
		Model            string `gorm:"column:model"`
		Dim              int32  `gorm:"column:dim"`
		CfgText          string `gorm:"column:cfg_text"`
		APIKeyCiphertext string `gorm:"column:api_key_ciphertext"`
		IsDefault        bool   `gorm:"column:is_default"`
		CreatedAt        int64  `gorm:"column:created_at"`
	}
	res := k.db.WithContext(ctx).Raw(`SELECT id, provider, model, dim, config::text AS cfg_text,
		api_key_ciphertext, is_default, created_at FROM knowledge_embedding_profile WHERE id = ?`, id).Scan(&r)
	if res.RowsAffected == 0 {
		return nil, errorx.New(errno.ErrKnowledgeEmbeddingProfileNotFoundCode, errorx.KV("msg", "profile not found"))
	}
	masked, has := maskProfileAPIKey(r.APIKeyCiphertext)
	return &EmbeddingProfileView{
		ProfileID: r.ID, Provider: r.Provider, Model: r.Model, Dim: r.Dim,
		ConfigJSON: r.CfgText, APIKeyMasked: masked, HasAPIKey: has, IsDefault: r.IsDefault, CreatedAt: r.CreatedAt,
	}, nil
}

func (k *knowledgeSVC) ListEmbeddingProfiles(ctx context.Context) ([]*EmbeddingProfileView, error) {
	rows := make([]struct {
		ID               int64  `gorm:"column:id"`
		Provider         string `gorm:"column:provider"`
		Model            string `gorm:"column:model"`
		Dim              int32  `gorm:"column:dim"`
		CfgText          string `gorm:"column:cfg_text"`
		APIKeyCiphertext string `gorm:"column:api_key_ciphertext"`
		IsDefault        bool   `gorm:"column:is_default"`
		CreatedAt        int64  `gorm:"column:created_at"`
	}, 0)
	if err := k.db.WithContext(ctx).Raw(`SELECT id, provider, model, dim, config::text AS cfg_text,
		api_key_ciphertext, is_default, created_at FROM knowledge_embedding_profile ORDER BY is_default DESC, id ASC`).Scan(&rows).Error; err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	out := make([]*EmbeddingProfileView, 0, len(rows))
	for _, r := range rows {
		masked, has := maskProfileAPIKey(r.APIKeyCiphertext)
		out = append(out, &EmbeddingProfileView{
			ProfileID: r.ID, Provider: r.Provider, Model: r.Model, Dim: r.Dim,
			ConfigJSON: r.CfgText, APIKeyMasked: masked, HasAPIKey: has, IsDefault: r.IsDefault, CreatedAt: r.CreatedAt,
		})
	}
	return out, nil
}

func (k *knowledgeSVC) SaveEmbeddingProfile(ctx context.Context, req *SaveEmbeddingProfileDomainRequest) (*EmbeddingProfileView, error) {
	if req == nil {
		return nil, invalidProfileErr("request is nil")
	}
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	if _, ok := providerToEmbeddingType(provider); !ok {
		return nil, invalidProfileErr("unsupported embedding provider: " + req.Provider)
	}
	if req.Dim < 1 || req.Dim > 4000 {
		return nil, invalidProfileErr("dim must be in 1..4000")
	}
	cfg, err := parseProfileConfigJSON(req.ConfigJSON)
	if err != nil {
		return nil, err
	}
	if err := validateProfileConfigForProvider(provider, cfg); err != nil {
		return nil, err
	}
	rawReqAPIKey := strings.TrimSpace(req.APIKey)
	apiKey := rawReqAPIKey
	model, _, apiKeyAfterInherit, err := applyGlobalEmbeddingInheritance(ctx, provider, req.Model, cfg, apiKey)
	if err != nil {
		return nil, err
	}
	apiKey = apiKeyAfterInherit
	cfgBytes, _ := json.Marshal(cfg)
	cfgStr := string(cfgBytes)
	cfgHash := ComputeProfileHash(provider, model, req.Dim, cfg)

	var savedID int64
	err = k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// advisory lock 串行化全局 is_default 切换与首行播种，保证唯一部分索引不冲突。
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended('newcoze_kb_default_profile', 0))").Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		var totalProf int64
		_ = tx.Raw("SELECT COUNT(*) FROM knowledge_embedding_profile").Scan(&totalProf).Error
		var existing struct {
			ID               int64  `gorm:"column:id"`
			APIKeyCiphertext string `gorm:"column:api_key_ciphertext"`
			IsDefault        bool   `gorm:"column:is_default"`
		}
		er := tx.Raw(`SELECT id, api_key_ciphertext, is_default FROM knowledge_embedding_profile WHERE config_hash = ? FOR UPDATE`, cfgHash).Scan(&existing)
		now := time.Now().UnixMilli()
		isDefault := req.IsDefault || totalProf == 0

		if er.RowsAffected > 0 {
			savedID = existing.ID
			// 相同 config_hash 命中已有 profile：向量空间参数完全一致；仅当用户本次显式填写非空 api_key 时轮换，留空保留原密钥（不被全局继承 key 覆盖）。
			if rawReqAPIKey != "" {
				ct, encErr := secretbox.Encrypt(apiKey)
				if encErr != nil {
					return errorx.New(errno.ErrKnowledgeSystemCode, errorx.KV("msg", "encrypt api_key failed"))
				}
				// 若与旧明文相同则不递增 credential_rev（避免无意义缓存击穿）。
				sameKey := false
				if oldPlain, derr := secretbox.Decrypt(existing.APIKeyCiphertext); derr == nil && oldPlain == apiKey && existing.APIKeyCiphertext != "" {
					sameKey = true
				}
				if !sameKey {
					if err := tx.Exec("UPDATE knowledge_embedding_profile SET api_key_ciphertext = ?, credential_rev = credential_rev + 1, updated_at = ? WHERE id = ?",
						ct, now, savedID).Error; err != nil {
						return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
					}
				}
			}
		} else {
			id, gErr := k.idgen.GenID(ctx)
			if gErr != nil {
				return errorx.New(errno.ErrKnowledgeIDGenCode, errorx.KV("msg", gErr.Error()))
			}
			savedID = id
			ct := ""
			if apiKey != "" {
				enc, encErr := secretbox.Encrypt(apiKey)
				if encErr != nil {
					return errorx.New(errno.ErrKnowledgeSystemCode, errorx.KV("msg", "encrypt api_key failed"))
				}
				ct = enc
			}
			if err := tx.Exec(`INSERT INTO knowledge_embedding_profile
				(id, provider, model, dim, config, api_key_ciphertext, config_hash, is_default, creator_id, created_at, updated_at, credential_rev)
				VALUES (?, ?, ?, ?, CAST(? AS jsonb), ?, ?, FALSE, ?, ?, ?, 1)`,
				id, provider, model, req.Dim, cfgStr, ct, cfgHash, req.CreatorID, now, now).Error; err != nil {
				if isUniqueViolationErr(err) {
					return errorx.New(errno.ErrKnowledgeDuplicateCode, errorx.KV("msg", "duplicate profile config_hash, retry"))
				}
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
		}
		if isDefault {
			if err := tx.Exec("UPDATE knowledge_embedding_profile SET is_default = FALSE, updated_at = ? WHERE is_default = TRUE AND id <> ?", now, savedID).Error; err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
			if err := tx.Exec("UPDATE knowledge_embedding_profile SET is_default = TRUE, updated_at = ? WHERE id = ?", now, savedID).Error; err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return k.loadProfileViewByID(ctx, savedID)
}

func (k *knowledgeSVC) SwitchKnowledgeEmbeddingProfile(ctx context.Context, knowledgeID, profileID int64) error {
	return k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var kb struct {
			ID                 int64 `gorm:"column:id"`
			EmbeddingProfileID int64 `gorm:"column:embedding_profile_id"`
			DraftRev           int64 `gorm:"column:draft_rev"`
		}
		kr := tx.Raw("SELECT id, embedding_profile_id, draft_rev FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR UPDATE", knowledgeID).Scan(&kb)
		if kr.RowsAffected == 0 {
			return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "knowledge not found"))
		}
		if kb.EmbeddingProfileID == profileID {
			return nil
		}
		var profDim int32
		pr := tx.Raw("SELECT dim FROM knowledge_embedding_profile WHERE id = ?", profileID).Scan(&profDim)
		if pr.RowsAffected == 0 {
			return errorx.New(errno.ErrKnowledgeEmbeddingProfileNotFoundCode, errorx.KV("msg", "target embedding profile not found"))
		}
		var buildingCnt int64
		_ = tx.Raw("SELECT COUNT(*) FROM knowledge_release WHERE knowledge_id = ? AND status = 1", knowledgeID).Scan(&buildingCnt).Error
		if buildingCnt > 0 {
			return errorx.New(errno.ErrKnowledgeReleaseInProgressCode, errorx.KV("msg", "knowledge has a building release; finish or cancel it before switching profile"))
		}
		now := time.Now().UnixMilli()
		newRev := kb.DraftRev + 1
		if err := tx.Exec("UPDATE knowledge SET embedding_profile_id = ?, draft_rev = ?, updated_at = ? WHERE id = ?", profileID, newRev, now, knowledgeID).Error; err != nil {
			return err
		}
		if err := tx.Exec("UPDATE knowledge_draft_slice SET embedding = NULL, embedding_profile_id = 0, updated_at = ? WHERE knowledge_id = ?", now, knowledgeID).Error; err != nil {
			return err
		}
		if err := tx.Exec("UPDATE knowledge_document SET status = 4, draft_rev = ?, fail_reason = NULL, updated_at = ? WHERE knowledge_id = ? AND deleted_at IS NULL",
			newRev, now, knowledgeID).Error; err != nil {
			return err
		}
		return k.sendKnowledgeEventTx(ctx, tx, &KnowledgeOutboxEvent{
			EventType:       OutboxEventReembedKB,
			KnowledgeID:     knowledgeID,
			DocumentID:      0,
			TargetDraftRev:  newRev,
			TargetProfileID: profileID,
		})
	})
}

// ---------------- Golden 评测集域实现 ----------------

func validateEvalCaseFields(query string, expected []string) (string, []string, error) {
	q := strings.TrimSpace(query)
	ql := utf8.RuneCountInString(q)
	if ql < 1 || ql > 2048 {
		return "", nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "eval query length must be in 1..2048 runes"))
	}
	if len(expected) < 1 || len(expected) > 100 {
		return "", nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "expected_document_ids count must be in 1..100"))
	}
	seen := make(map[string]bool)
	norm := make([]string, 0, len(expected))
	for _, s := range expected {
		st := strings.TrimSpace(s)
		id, err := strconv.ParseInt(st, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != st {
			return "", nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "expected_document_ids must be positive integer strings: "+s))
		}
		if !seen[st] {
			seen[st] = true
			norm = append(norm, st)
		}
	}
	sort.Strings(norm) // 固定排序保证写入 JSON 稳定
	return q, norm, nil
}

func (k *knowledgeSVC) ListEvalCases(ctx context.Context, knowledgeID int64, page, size int32) ([]*EvalCaseView, int64, error) {
	page, size = normalizePage(page, size)
	var total int64
	if err := k.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM knowledge_release_eval_case
		WHERE knowledge_id = ? AND deleted_at IS NULL`, knowledgeID).Scan(&total).Error; err != nil {
		return nil, 0, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	rows := make([]struct {
		ID           int64  `gorm:"column:id"`
		KnowledgeID  int64  `gorm:"column:knowledge_id"`
		Query        string `gorm:"column:query"`
		ExpectedText string `gorm:"column:expected_text"`
		Enabled      bool   `gorm:"column:enabled"`
		UpdatedAt    int64  `gorm:"column:updated_at"`
	}, 0)
	err := k.db.WithContext(ctx).Raw(`SELECT id, knowledge_id, query, expected_document_ids::text AS expected_text, enabled, updated_at
		FROM knowledge_release_eval_case
		WHERE knowledge_id = ? AND deleted_at IS NULL
		ORDER BY updated_at DESC, id DESC LIMIT ? OFFSET ?`, knowledgeID, size, (page-1)*size).Scan(&rows).Error
	if err != nil {
		return nil, 0, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	out := make([]*EvalCaseView, 0, len(rows))
	for _, r := range rows {
		var ids []string
		_ = json.Unmarshal([]byte(r.ExpectedText), &ids)
		if ids == nil {
			ids = []string{}
		}
		out = append(out, &EvalCaseView{
			CaseID: r.ID, KnowledgeID: r.KnowledgeID, Query: r.Query, ExpectedDocumentIDs: ids, Enabled: r.Enabled, UpdatedAt: r.UpdatedAt,
		})
	}
	return out, total, nil
}

func (k *knowledgeSVC) CreateEvalCase(ctx context.Context, req *EvalCaseDomainInput) (int64, error) {
	if req == nil || req.KnowledgeID <= 0 {
		return 0, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "dataset_id is required"))
	}
	q, normIDs, err := validateEvalCaseFields(req.Query, req.ExpectedDocumentIDs)
	if err != nil {
		return 0, err
	}
	id, err := k.idgen.GenID(ctx)
	if err != nil {
		return 0, errorx.New(errno.ErrKnowledgeIDGenCode, errorx.KV("msg", err.Error()))
	}
	idsJSON, _ := json.Marshal(normIDs)
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	now := time.Now().UnixMilli()
	if err := k.db.WithContext(ctx).Exec(`INSERT INTO knowledge_release_eval_case
		(id, knowledge_id, query, expected_document_ids, enabled, creator_id, created_at, updated_at)
		VALUES (?, ?, ?, CAST(? AS jsonb), ?, ?, ?, ?)`,
		id, req.KnowledgeID, q, string(idsJSON), enabled, req.CreatorID, now, now).Error; err != nil {
		return 0, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	return id, nil
}

func (k *knowledgeSVC) UpdateEvalCase(ctx context.Context, caseID int64, req *UpdateEvalCaseDomainInput) error {
	if req == nil || caseID <= 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "case_id is required"))
	}
	var cur struct {
		Query        string `gorm:"column:query"`
		ExpectedText string `gorm:"column:expected_text"`
		Enabled      bool   `gorm:"column:enabled"`
	}
	r := k.db.WithContext(ctx).Raw(`SELECT query, expected_document_ids::text AS expected_text, enabled
		FROM knowledge_release_eval_case WHERE id = ? AND deleted_at IS NULL`, caseID).Scan(&cur)
	if r.RowsAffected == 0 {
		return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "eval case not found"))
	}
	newQuery := cur.Query
	if req.Query != nil {
		newQuery = *req.Query
	}
	var expected []string
	_ = json.Unmarshal([]byte(cur.ExpectedText), &expected)
	if req.ExpectedDocumentIDs != nil {
		expected = *req.ExpectedDocumentIDs
	}
	q, normIDs, err := validateEvalCaseFields(newQuery, expected)
	if err != nil {
		return err
	}
	enabled := cur.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	idsJSON, _ := json.Marshal(normIDs)
	if err := k.db.WithContext(ctx).Exec(`UPDATE knowledge_release_eval_case
		SET query = ?, expected_document_ids = CAST(? AS jsonb), enabled = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL`, q, string(idsJSON), enabled, time.Now().UnixMilli(), caseID).Error; err != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	return nil
}

func (k *knowledgeSVC) DeleteEvalCase(ctx context.Context, caseID int64) error {
	now := time.Now().UnixMilli()
	u := k.db.WithContext(ctx).Exec("UPDATE knowledge_release_eval_case SET deleted_at = NOW(), updated_at = ? WHERE id = ? AND deleted_at IS NULL", now, caseID)
	if u.Error != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", u.Error.Error()))
	}
	if u.RowsAffected == 0 {
		return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "eval case not found"))
	}
	return nil
}
