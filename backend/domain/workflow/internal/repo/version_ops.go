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

package repo

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/repo/dal/model"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/repo/dal/query"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
	"github.com/newcoze/newcoze/backend/types/errno"
)

func (r *RepositoryImpl) ListVersions(ctx context.Context, workflowID int64) ([]*vo.VersionListItem, error) {
	rows, err := r.query.WorkflowVersion.WithContext(ctx).
		Where(r.query.WorkflowVersion.WorkflowID.Eq(workflowID)).
		Order(r.query.WorkflowVersion.CreatedAt.Desc()).
		Find()
	if err != nil {
		return nil, vo.WrapError(errno.ErrDatabaseError, fmt.Errorf("list workflow versions for %d: %w", workflowID, err))
	}
	items := make([]*vo.VersionListItem, 0, len(rows))
	for _, row := range rows {
		status := row.Status
		if status == 0 {
			status = vo.WorkflowVersionStatusActive
		}
		items = append(items, &vo.VersionListItem{
			Version:            row.Version,
			VersionDescription: row.VersionDescription,
			CreatedAt:          row.CreatedAt,
			CreatorID:          row.CreatorID,
			Status:             status,
			UnpublishedAt:      row.UnpublishedAt,
		})
	}
	return items, nil
}

func (r *RepositoryImpl) GetMaxVersion(ctx context.Context, workflowID int64) (string, error) {
	row, err := r.query.WorkflowVersion.WithContext(ctx).
		Where(r.query.WorkflowVersion.WorkflowID.Eq(workflowID)).
		Order(r.query.WorkflowVersion.CreatedAt.Desc()).
		First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil
		}
		return "", vo.WrapError(errno.ErrDatabaseError, fmt.Errorf("get max workflow version for %d: %w", workflowID, err))
	}
	return row.Version, nil
}

// canvasReferencesWorkflowVersion checks whether canvasJSON references targetID at targetVersion.
// If matchUnpinned is true, references to targetID with an empty workflowVersion also match.
func canvasReferencesWorkflowVersion(canvasJSON string, targetID int64, targetVersion string, matchUnpinned bool) bool {
	if strings.TrimSpace(canvasJSON) == "" {
		return false
	}
	var parsed struct {
		Nodes []map[string]any `json:"nodes"`
	}
	if err := sonic.UnmarshalString(canvasJSON, &parsed); err != nil {
		return false
	}
	found := false
	var walk func(nodes []map[string]any)
	walk = func(nodes []map[string]any) {
		for _, n := range nodes {
			if found || n == nil {
				continue
			}
			nTypeStr, _ := n["type"].(string)
			nType := entity.IDStrToNodeType(nTypeStr)
			data, _ := n["data"].(map[string]any)
			inputs, _ := data["inputs"].(map[string]any)

			if inputs != nil {
				if nType == entity.NodeTypeSubWorkflow {
					wfID := parseAnyInt64(inputs["workflowId"])
					if wfID == 0 {
						wfID = parseAnyInt64(inputs["workflowID"])
					}
					if wfID == targetID {
						ver, _ := inputs["workflowVersion"].(string)
						if ver == "" {
							ver, _ = inputs["workflow_version"].(string)
						}
						ver = strings.TrimSpace(ver)
						if ver == targetVersion || (ver == "" && matchUnpinned) {
							found = true
							return
						}
					}
				}
				if fcParam, ok := inputs["fcParam"].(map[string]any); ok {
					if wfFC, ok := fcParam["workflowFCParam"].(map[string]any); ok {
						if list, ok := wfFC["workflowList"].([]any); ok {
							for _, item := range list {
								m, ok := item.(map[string]any)
								if !ok {
									continue
								}
								wfID := parseAnyInt64(m["workflow_id"])
								if wfID == 0 {
									wfID = parseAnyInt64(m["workflowId"])
								}
								if wfID == targetID {
									ver, _ := m["workflow_version"].(string)
									if ver == "" {
										ver, _ = m["workflowVersion"].(string)
									}
									ver = strings.TrimSpace(ver)
									if ver == targetVersion || (ver == "" && matchUnpinned) {
										found = true
										return
									}
								}
							}
						}
					}
				}
			}

			if blocks, ok := n["blocks"].([]any); ok && len(blocks) > 0 {
				subNodes := make([]map[string]any, 0, len(blocks))
				for _, b := range blocks {
					if bm, ok := b.(map[string]any); ok {
						subNodes = append(subNodes, bm)
					}
				}
				walk(subNodes)
			}
		}
	}
	walk(parsed.Nodes)
	return found
}

func (r *RepositoryImpl) ListVersionReferences(ctx context.Context, workflowID int64, version string) ([]*vo.WorkflowVersionReference, error) {
	// Determine if target version is the latest active version (so unpinned refs would also break).
	latestActive, _ := r.GetLatestVersion(ctx, workflowID)
	matchUnpinned := latestActive != nil && latestActive.Version == version

	idToken := strconv.FormatInt(workflowID, 10)
	likePattern := "%" + idToken + "%"

	type versionCandidate struct {
		WorkflowID   int64  `gorm:"column:workflow_id"`
		WorkflowName string `gorm:"column:workflow_name"`
		WorkflowMode int32  `gorm:"column:workflow_mode"`
		Version      string `gorm:"column:version"`
		Canvas       string `gorm:"column:canvas"`
	}
	var verCandidates []versionCandidate
	if err := r.db.WithContext(ctx).Raw(`
		SELECT v.workflow_id, COALESCE(w.name, '') AS workflow_name, w.mode AS workflow_mode, v.version, v.canvas
		FROM workflow_version v
		INNER JOIN workflow_meta w ON w.id = v.workflow_id AND w.deleted_at IS NULL
		WHERE v.deleted_at IS NULL
		  AND v.status = ?
		  AND v.workflow_id != ?
		  AND v.canvas LIKE ?
		ORDER BY v.workflow_id ASC, v.created_at DESC`,
		vo.WorkflowVersionStatusActive, workflowID, likePattern).Scan(&verCandidates).Error; err != nil {
		return nil, vo.WrapError(errno.ErrDatabaseError, fmt.Errorf("query version references: %w", err))
	}

	out := make([]*vo.WorkflowVersionReference, 0)
	for _, c := range verCandidates {
		if canvasReferencesWorkflowVersion(c.Canvas, workflowID, version, matchUnpinned) {
			out = append(out, &vo.WorkflowVersionReference{
				WorkflowID:         c.WorkflowID,
				WorkflowName:       c.WorkflowName,
				WorkflowMode:       c.WorkflowMode,
				ReferencingVersion: c.Version,
				IsDraft:            false,
			})
		}
	}

	type draftCandidate struct {
		WorkflowID   int64  `gorm:"column:workflow_id"`
		WorkflowName string `gorm:"column:workflow_name"`
		WorkflowMode int32  `gorm:"column:workflow_mode"`
		Canvas       string `gorm:"column:canvas"`
	}
	var draftCandidates []draftCandidate
	if err := r.db.WithContext(ctx).Raw(`
		SELECT d.id AS workflow_id, COALESCE(w.name, '') AS workflow_name, w.mode AS workflow_mode, d.canvas
		FROM workflow_draft d
		INNER JOIN workflow_meta w ON w.id = d.id AND w.deleted_at IS NULL
		WHERE d.deleted_at IS NULL
		  AND d.id != ?
		  AND d.canvas LIKE ?
		ORDER BY d.id ASC`,
		workflowID, likePattern).Scan(&draftCandidates).Error; err != nil {
		return nil, vo.WrapError(errno.ErrDatabaseError, fmt.Errorf("query draft references: %w", err))
	}

	for _, c := range draftCandidates {
		if canvasReferencesWorkflowVersion(c.Canvas, workflowID, version, matchUnpinned) {
			out = append(out, &vo.WorkflowVersionReference{
				WorkflowID:         c.WorkflowID,
				WorkflowName:       c.WorkflowName,
				WorkflowMode:       c.WorkflowMode,
				ReferencingVersion: "",
				IsDraft:            true,
			})
		}
	}

	return out, nil
}

func (r *RepositoryImpl) UnpublishVersion(ctx context.Context, workflowID int64, version string) error {
	now := time.Now().UnixMilli()
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txQuery := query.Use(tx)

		// 1. Mark target version as unpublished (status = 2).
		res, err := txQuery.WorkflowVersion.WithContext(ctx).
			Where(
				txQuery.WorkflowVersion.WorkflowID.Eq(workflowID),
				txQuery.WorkflowVersion.Version.Eq(version),
				txQuery.WorkflowVersion.Status.Eq(vo.WorkflowVersionStatusActive),
			).
			UpdateColumnSimple(
				txQuery.WorkflowVersion.Status.Value(vo.WorkflowVersionStatusUnpublished),
				txQuery.WorkflowVersion.UnpublishedAt.Value(now),
			)
		if err != nil {
			return vo.WrapError(errno.ErrDatabaseError, fmt.Errorf("unpublish workflow version %s: %w", version, err))
		}
		if res.RowsAffected == 0 {
			return vo.WrapError(errno.ErrWorkflowNotFound,
				fmt.Errorf("active workflow version %s not found for workflow %d", version, workflowID),
				errorx.KV("id", strconv.FormatInt(workflowID, 10)))
		}

		// 2. Soft-delete knowledge dependencies for this version so referenced KBs can be safely deleted/unpublished.
		if err := tx.Exec(
			"UPDATE workflow_version_dependency SET deleted_at = NOW() WHERE workflow_id = ? AND version = ? AND deleted_at IS NULL",
			workflowID, version,
		).Error; err != nil {
			return vo.WrapError(errno.ErrDatabaseError, fmt.Errorf("cleanup workflow_version_dependency: %w", err))
		}

		// 3. Find remaining active versions.
		remaining, err := txQuery.WorkflowVersion.WithContext(ctx).
			Where(
				txQuery.WorkflowVersion.WorkflowID.Eq(workflowID),
				txQuery.WorkflowVersion.Status.Eq(vo.WorkflowVersionStatusActive),
			).
			Order(txQuery.WorkflowVersion.CreatedAt.Desc()).
			Find()
		if err != nil {
			return vo.WrapError(errno.ErrDatabaseError, fmt.Errorf("query remaining active versions: %w", err))
		}

		// 4. Update workflow_meta status & latest_version.
		if len(remaining) > 0 {
			latest := remaining[0]
			if _, err := txQuery.WorkflowMeta.WithContext(ctx).
				Where(txQuery.WorkflowMeta.ID.Eq(workflowID)).
				UpdateColumnSimple(
					txQuery.WorkflowMeta.Status.Value(1),
					txQuery.WorkflowMeta.LatestVersion.Value(latest.Version),
					txQuery.WorkflowMeta.LatestVersionTs.Value(latest.CreatedAt),
				); err != nil {
				return vo.WrapError(errno.ErrDatabaseError, fmt.Errorf("update workflow_meta latest version: %w", err))
			}
		} else {
			if _, err := txQuery.WorkflowMeta.WithContext(ctx).
				Where(txQuery.WorkflowMeta.ID.Eq(workflowID)).
				UpdateColumnSimple(
					txQuery.WorkflowMeta.Status.Value(0),
					txQuery.WorkflowMeta.LatestVersion.Value(""),
					txQuery.WorkflowMeta.LatestVersionTs.Value(0),
				); err != nil {
				return vo.WrapError(errno.ErrDatabaseError, fmt.Errorf("reset workflow_meta publish status: %w", err))
			}
		}

		// 5. Re-sync workflow_resource_ref (published stage) from the union of remaining active versions.
		mergedRefsMap := make(map[refKey]ResourceRefItem)
		for _, v := range remaining {
			for _, item := range ExtractWorkflowResourceRefs(v.Canvas) {
				k := refKey{resType: item.ResourceType, resID: item.ResourceID}
				if existing, ok := mergedRefsMap[k]; ok {
					if existing.ParentID == 0 && item.ParentID > 0 {
						existing.ParentID = item.ParentID
						mergedRefsMap[k] = existing
					}
					continue
				}
				mergedRefsMap[k] = item
			}
		}
		mergedRefs := make([]ResourceRefItem, 0, len(mergedRefsMap))
		for _, item := range mergedRefsMap {
			mergedRefs = append(mergedRefs, item)
		}
		if err := syncWorkflowResourceRefs(ctx, tx, r.IDGenerator, workflowID, vo.ResourceRefStagePublished, mergedRefs); err != nil {
			return vo.WrapError(errno.ErrDatabaseError, fmt.Errorf("resync published workflow_resource_ref: %w", err))
		}

		// 6. Re-sync workflow_reference where referring_id = workflowID.
		if _, err := txQuery.WorkflowReference.WithContext(ctx).
			Where(txQuery.WorkflowReference.ReferringID.Eq(workflowID)).
			Delete(); err != nil {
			return vo.WrapError(errno.ErrDatabaseError, fmt.Errorf("clear workflow_reference: %w", err))
		}
		if len(remaining) > 0 {
			seenSubWf := make(map[int64]struct{})
			for _, item := range mergedRefs {
				if item.ResourceType == vo.ResourceRefSubWorkflow {
					if _, dup := seenSubWf[item.ResourceID]; dup {
						continue
					}
					seenSubWf[item.ResourceID] = struct{}{}
					refID, idErr := r.IDGenerator.GenID(ctx)
					if idErr != nil {
						return idErr
					}
					if err := txQuery.WorkflowReference.WithContext(ctx).Create(&model.WorkflowReference{
						ID:               refID,
						ReferredID:       item.ResourceID,
						ReferringID:      workflowID,
						ReferType:        int32(vo.ReferTypeSubWorkflow),
						ReferringBizType: int32(vo.ReferringBizTypeWorkflow),
						Status:           1,
					}); err != nil {
						return vo.WrapError(errno.ErrDatabaseError, fmt.Errorf("recreate workflow_reference: %w", err))
					}
				}
			}
		}

		return nil
	})
}
