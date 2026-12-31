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
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type WorkflowVersionListReq struct {
	SpaceID    string `json:"space_id"`
	WorkflowID string `json:"workflow_id"`
}

type WorkflowVersionRefReq struct {
	SpaceID    string `json:"space_id"`
	WorkflowID string `json:"workflow_id"`
	Version    string `json:"version"`
}

type WorkflowVersionUnpublishReq struct {
	SpaceID    string `json:"space_id"`
	WorkflowID string `json:"workflow_id"`
	Version    string `json:"version"`
}

type WorkflowVersionItemDTO struct {
	Version            string `json:"version"`
	VersionDescription string `json:"version_description"`
	CreatedAt          int64  `json:"created_at"`
	CreatorID          string `json:"creator_id"`
	Status             int16  `json:"status"`
	UnpublishedAt      int64  `json:"unpublished_at"`
}

type WorkflowVersionRefDTO struct {
	WorkflowID         string `json:"workflow_id"`
	WorkflowName       string `json:"workflow_name"`
	WorkflowMode       int32  `json:"workflow_mode"`
	ReferencingVersion string `json:"referencing_version"`
	IsDraft            bool   `json:"is_draft"`
}

func (w *ApplicationService) ListWorkflowVersions(ctx context.Context, req *WorkflowVersionListReq) ([]*WorkflowVersionItemDTO, error) {
	userID := ctxutil.MustGetUIDFromCtx(ctx)
	spaceID, err := parseRequiredID("space_id", req.SpaceID)
	if err != nil {
		return nil, err
	}
	wfID, err := parseRequiredID("workflow_id", req.WorkflowID)
	if err != nil {
		return nil, err
	}
	if err := requireWorkflowAccess(ctx, userID, spaceID, wfID, permission.ActionRead); err != nil {
		return nil, err
	}
	items, err := GetWorkflowDomainSVC().ListVersions(ctx, wfID)
	if err != nil {
		return nil, err
	}
	out := make([]*WorkflowVersionItemDTO, 0, len(items))
	for _, it := range items {
		out = append(out, &WorkflowVersionItemDTO{
			Version:            it.Version,
			VersionDescription: it.VersionDescription,
			CreatedAt:          it.CreatedAt,
			CreatorID:          strconv.FormatInt(it.CreatorID, 10),
			Status:             it.Status,
			UnpublishedAt:      it.UnpublishedAt,
		})
	}
	return out, nil
}

func (w *ApplicationService) GetWorkflowVersionReferences(ctx context.Context, req *WorkflowVersionRefReq) ([]*WorkflowVersionRefDTO, error) {
	userID := ctxutil.MustGetUIDFromCtx(ctx)
	spaceID, err := parseRequiredID("space_id", req.SpaceID)
	if err != nil {
		return nil, err
	}
	wfID, err := parseRequiredID("workflow_id", req.WorkflowID)
	if err != nil {
		return nil, err
	}
	ver := strings.TrimSpace(req.Version)
	if ver == "" {
		return nil, vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("version 参数不能为空 (version is required)"))
	}
	if err := requireWorkflowAccess(ctx, userID, spaceID, wfID, permission.ActionRead); err != nil {
		return nil, err
	}
	refs, err := GetWorkflowDomainSVC().ListVersionReferences(ctx, wfID, ver)
	if err != nil {
		return nil, err
	}
	out := make([]*WorkflowVersionRefDTO, 0, len(refs))
	for _, r := range refs {
		out = append(out, &WorkflowVersionRefDTO{
			WorkflowID:         strconv.FormatInt(r.WorkflowID, 10),
			WorkflowName:       r.WorkflowName,
			WorkflowMode:       r.WorkflowMode,
			ReferencingVersion: r.ReferencingVersion,
			IsDraft:            r.IsDraft,
		})
	}
	return out, nil
}

func (w *ApplicationService) UnpublishWorkflowVersion(ctx context.Context, req *WorkflowVersionUnpublishReq) error {
	userID := ctxutil.MustGetUIDFromCtx(ctx)
	spaceID, err := parseRequiredID("space_id", req.SpaceID)
	if err != nil {
		return err
	}
	wfID, err := parseRequiredID("workflow_id", req.WorkflowID)
	if err != nil {
		return err
	}
	ver := strings.TrimSpace(req.Version)
	if ver == "" {
		return vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("version 参数不能为空 (version is required)"))
	}
	if err := requireWorkflowAccess(ctx, userID, spaceID, wfID, permission.ActionWrite); err != nil {
		return err
	}
	return GetWorkflowDomainSVC().UnpublishVersion(ctx, wfID, ver)
}

// Keep vo import used for status constants if needed.
var _ = vo.WorkflowVersionStatusActive
