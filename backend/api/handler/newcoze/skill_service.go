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

package newcoze

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	appskill "github.com/newcoze/newcoze/backend/application/skill"
	crossworkflow "github.com/newcoze/newcoze/backend/crossdomain/workflow"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/domain/skill/entity"
	"github.com/newcoze/newcoze/backend/domain/skill/repository"
	"github.com/newcoze/newcoze/backend/domain/skill/service"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type SkillDTO struct {
	ID                   string                               `json:"id"`
	SpaceID              string                               `json:"space_id"`
	Slug                 string                               `json:"slug"`
	Name                 string                               `json:"name"`
	Description          string                               `json:"description"`
	IconURI              string                               `json:"icon_uri"`
	IconURL              string                               `json:"icon_url"`
	Frontmatter          *entity.Frontmatter                  `json:"frontmatter,omitempty"`
	Status               int16                                `json:"status"`
	LatestVersion        string                               `json:"latest_version"`
	PublishedAt          int64                                `json:"published_at"`
	FileCount            int                                  `json:"file_count"`
	CreatorID            string                               `json:"creator_id"`
	CreatedAt            int64                                `json:"created_at"`
	UpdatedAt            int64                                `json:"updated_at"`
	Files                []*entity.SkillFile                  `json:"files,omitempty"`
	Versions             []*entity.SkillVersion               `json:"versions,omitempty"`
	ReferencingWorkflows []*crossworkflow.ReferencingWorkflow `json:"referencing_workflows,omitempty"`
}

func toSkillDTO(ctx context.Context, s *entity.Skill) SkillDTO {
	if s == nil {
		return SkillDTO{}
	}
	return SkillDTO{
		ID:            strconv.FormatInt(s.ID, 10),
		SpaceID:       strconv.FormatInt(s.SpaceID, 10),
		Slug:          s.Slug,
		Name:          s.Name,
		Description:   s.Description,
		IconURI:       s.IconURI,
		IconURL:       signIconURL(ctx, s.IconURI),
		Frontmatter:   s.Frontmatter,
		Status:        s.Status,
		LatestVersion: s.LatestVersion,
		PublishedAt:   s.PublishedAt,
		FileCount:     s.FileCount,
		CreatorID:     strconv.FormatInt(s.CreatorID, 10),
		CreatedAt:     s.CreatedAt,
		UpdatedAt:     s.UpdatedAt,
		Files:         s.Files,
		Versions:      s.Versions,
	}
}

func writeSkillErr(c *app.RequestContext, err error) {
	var inUse *entity.ResourceInUseError
	if errors.As(err, &inUse) {
		c.JSON(http.StatusOK, map[string]any{
			"code": errno.ErrSkillInUseCode,
			"msg":  inUse.Error(),
			"data": map[string]any{
				"referencing_workflows": inUse.ReferencingWorkflows,
			},
		})
		return
	}
	errJSON(c, http.StatusBadRequest, err.Error())
}

// CreateSkill creates a new Skill asset in a workspace.
// @router /api/skill/create [POST]
func CreateSkill(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID     string `json:"space_id"`
		Slug        string `json:"slug"`
		Name        string `json:"name"`
		Description string `json:"description"`
		IconURI     string `json:"icon_uri"`
		SkillMD     string `json:"skill_md"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required")
		return
	}
	sk, err := appskill.SkillApplicationSVC.DomainSVC.CreateSkill(ctx, &service.CreateSkillRequest{
		SpaceID:     spaceID,
		Slug:        req.Slug,
		Name:        req.Name,
		Description: req.Description,
		IconURI:     req.IconURI,
		SkillMD:     req.SkillMD,
		CreatorID:   uid,
	})
	if err != nil {
		writeSkillErr(c, err)
		return
	}
	okJSON(c, map[string]any{"skill": toSkillDTO(ctx, sk), "skill_id": strconv.FormatInt(sk.ID, 10)})
}

// ImportSkill imports an Agent Skills standard .zip archive or raw SKILL.md.
// Supports both multipart/form-data (field "file", "space_id", optional "slug") and JSON ("space_id", "zip_base64" or "skill_md").
// @router /api/skill/import [POST]
func ImportSkill(ctx context.Context, c *app.RequestContext) {
	ct := string(c.GetHeader("Content-Type"))
	var (
		spaceIDStr string
		slug       string
		iconURI    string
		zipBytes   []byte
		skillMD    string
	)
	if strings.HasPrefix(strings.ToLower(ct), "multipart/form-data") {
		spaceIDStr = string(c.FormValue("space_id"))
		slug = string(c.FormValue("slug"))
		iconURI = string(c.FormValue("icon_uri"))
		skillMD = string(c.FormValue("skill_md"))
		if fh, err := c.FormFile("file"); err == nil && fh != nil {
			f, openErr := fh.Open()
			if openErr != nil {
				errJSON(c, http.StatusBadRequest, openErr.Error())
				return
			}
			data, readErr := io.ReadAll(io.LimitReader(f, service.MaxArchiveBytes+1))
			_ = f.Close()
			if readErr != nil {
				errJSON(c, http.StatusBadRequest, readErr.Error())
				return
			}
			if strings.HasSuffix(strings.ToLower(fh.Filename), ".md") {
				skillMD = string(data)
			} else {
				zipBytes = data
			}
		}
	} else {
		var req struct {
			SpaceID   string `json:"space_id"`
			Slug      string `json:"slug"`
			IconURI   string `json:"icon_uri"`
			ZipBase64 string `json:"zip_base64"`
			SkillMD   string `json:"skill_md"`
		}
		if err := c.BindJSON(&req); err != nil {
			errJSON(c, http.StatusBadRequest, err.Error())
			return
		}
		spaceIDStr = req.SpaceID
		slug = req.Slug
		iconURI = req.IconURI
		skillMD = req.SkillMD
		if strings.TrimSpace(req.ZipBase64) != "" {
			decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.ZipBase64))
			if err != nil {
				errJSON(c, http.StatusBadRequest, "invalid zip_base64: "+err.Error())
				return
			}
			zipBytes = decoded
		}
	}

	spaceID, err := parseIDParam(spaceIDStr)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required")
		return
	}
	sk, err := appskill.SkillApplicationSVC.DomainSVC.ImportSkill(ctx, &service.ImportSkillRequest{
		SpaceID:   spaceID,
		Slug:      slug,
		IconURI:   iconURI,
		ZipBytes:  zipBytes,
		SkillMD:   skillMD,
		CreatorID: uid,
	})
	if err != nil {
		writeSkillErr(c, err)
		return
	}
	okJSON(c, map[string]any{"skill": toSkillDTO(ctx, sk)})
}

// ExportSkill exports a Skill (draft or specific published version) as an Agent Skills standard .zip archive.
// @router /api/skill/export [GET]
func ExportSkill(ctx context.Context, c *app.RequestContext) {
	spaceID, err := parseIDParam(c.Query("space_id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	skillID, err := parseIDParam(c.Query("skill_id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid skill_id")
		return
	}
	version := c.Query("version")
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionRead); err != nil {
		errJSON(c, http.StatusForbidden, "no access to this space")
		return
	}
	filename, zipBytes, err := appskill.SkillApplicationSVC.DomainSVC.ExportSkillZip(ctx, spaceID, skillID, version)
	if err != nil {
		writeSkillErr(c, err)
		return
	}
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Data(http.StatusOK, "application/zip", zipBytes)
}

// ListSkills lists skills in a space (also used by the Agent Node Skill Picker).
// @router /api/skill/list [POST]
func ListSkills(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID       string `json:"space_id"`
		Keyword       string `json:"keyword"`
		Status        int16  `json:"status"`
		PublishedOnly bool   `json:"published_only"`
		Page          int    `json:"page"`
		PageSize      int    `json:"page_size"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionRead); err != nil {
		errJSON(c, http.StatusForbidden, "no access to this space")
		return
	}
	skills, total, err := appskill.SkillApplicationSVC.DomainSVC.ListSkills(ctx, repository.ListSkillsFilter{
		SpaceID:       spaceID,
		Keyword:       req.Keyword,
		Status:        req.Status,
		PublishedOnly: req.PublishedOnly,
		Page:          req.Page,
		PageSize:      req.PageSize,
	})
	if err != nil {
		writeSkillErr(c, err)
		return
	}
	dtos := make([]SkillDTO, 0, len(skills))
	for _, sk := range skills {
		dto := toSkillDTO(ctx, sk)
		if vers, verr := appskill.SkillApplicationSVC.DomainSVC.ListVersions(ctx, spaceID, sk.ID); verr == nil {
			dto.Versions = vers
		}
		dtos = append(dtos, dto)
	}
	okJSON(c, map[string]any{
		"list":  dtos,
		"total": total,
	})
}

// GetSkillDetail returns skill metadata, file listing, version history, and referencing workflows.
// @router /api/skill/detail [POST]
func GetSkillDetail(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		SkillID string `json:"skill_id"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	skillID, err := parseIDParam(req.SkillID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid skill_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionRead); err != nil {
		errJSON(c, http.StatusForbidden, "no access to this space")
		return
	}
	sk, err := appskill.SkillApplicationSVC.DomainSVC.GetSkillDetail(ctx, spaceID, skillID)
	if err != nil {
		writeSkillErr(c, err)
		return
	}
	dto := toSkillDTO(ctx, sk)
	if wfSVC := crossworkflow.DefaultSVC(); wfSVC != nil {
		if refs, rerr := wfSVC.ListReferencingWorkflows(ctx, crossworkflow.ResourceRefSkill, skillID); rerr == nil {
			dto.ReferencingWorkflows = refs
		}
	}
	okJSON(c, map[string]any{
		"skill":          dto,
		"skill_id":       dto.ID,
		"status":         sk.Status,
		"latest_version": sk.LatestVersion,
		"versions":       dto.Versions,
	})
}

// UpdateSkill updates skill metadata (and syncs name/description back to SKILL.md frontmatter).
// @router /api/skill/update [POST]
func UpdateSkill(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID     string  `json:"space_id"`
		SkillID     string  `json:"skill_id"`
		Slug        *string `json:"slug"`
		Name        *string `json:"name"`
		Description *string `json:"description"`
		IconURI     *string `json:"icon_uri"`
		SkillMD     string  `json:"skill_md"`
		ReleaseNote string  `json:"release_note"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	skillID, err := parseIDParam(req.SkillID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid skill_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required")
		return
	}
	sk, err := appskill.SkillApplicationSVC.DomainSVC.UpdateSkill(ctx, &service.UpdateSkillRequest{
		ID:          skillID,
		SpaceID:     spaceID,
		Slug:        req.Slug,
		Name:        req.Name,
		Description: req.Description,
		IconURI:     req.IconURI,
		SkillMD:     req.SkillMD,
		ReleaseNote: req.ReleaseNote,
	})
	if err != nil {
		writeSkillErr(c, err)
		return
	}
	dto := toSkillDTO(ctx, sk)
	okJSON(c, map[string]any{"skill": dto, "skill_id": dto.ID})
}

// DeleteSkill soft-deletes a Skill if not referenced by any workflow.
// @router /api/skill/delete [POST]
func DeleteSkill(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		SkillID string `json:"skill_id"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	skillID, err := parseIDParam(req.SkillID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid skill_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required")
		return
	}
	if err := appskill.SkillApplicationSVC.DomainSVC.DeleteSkill(ctx, spaceID, skillID); err != nil {
		writeSkillErr(c, err)
		return
	}
	okJSON(c, map[string]any{"deleted": true})
}

// GetSkillFile retrieves a file's content from draft or a specific published version.
// @router /api/skill/file/get [POST]
func GetSkillFile(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		SkillID string `json:"skill_id"`
		Path    string `json:"path"`
		Version string `json:"version"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	skillID, err := parseIDParam(req.SkillID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid skill_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionRead); err != nil {
		errJSON(c, http.StatusForbidden, "no access to this space")
		return
	}
	f, data, err := appskill.SkillApplicationSVC.DomainSVC.GetFile(ctx, spaceID, skillID, req.Path, req.Version)
	if err != nil {
		writeSkillErr(c, err)
		return
	}
	resp := map[string]any{
		"file": f,
	}
	if f.IsBinary {
		resp["content_base64"] = base64.StdEncoding.EncodeToString(data)
	} else {
		resp["content"] = string(data)
	}
	okJSON(c, resp)
}

// ListSkillFiles lists all files in a skill (draft or a specific version).
// @router /api/skill/file/list [POST]
func ListSkillFiles(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		SkillID string `json:"skill_id"`
		Version string `json:"version"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	skillID, err := parseIDParam(req.SkillID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid skill_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionRead); err != nil {
		errJSON(c, http.StatusForbidden, "no access to this space")
		return
	}
	files, err := appskill.SkillApplicationSVC.DomainSVC.ListFiles(ctx, spaceID, skillID, req.Version)
	if err != nil {
		writeSkillErr(c, err)
		return
	}
	okJSON(c, map[string]any{"files": files})
}

// UpsertSkillFile creates or updates a file in the skill draft directory.
// @router /api/skill/file/upsert [POST]
func UpsertSkillFile(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID       string `json:"space_id"`
		SkillID       string `json:"skill_id"`
		Path          string `json:"path"`
		Content       string `json:"content"`
		ContentBase64 string `json:"content_base64"`
		IsBinary      bool   `json:"is_binary"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	skillID, err := parseIDParam(req.SkillID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid skill_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required")
		return
	}
	var payload []byte
	if req.ContentBase64 != "" {
		decoded, decErr := base64.StdEncoding.DecodeString(req.ContentBase64)
		if decErr != nil {
			errJSON(c, http.StatusBadRequest, "invalid content_base64: "+decErr.Error())
			return
		}
		payload = decoded
	} else {
		payload = []byte(req.Content)
	}
	f, err := appskill.SkillApplicationSVC.DomainSVC.UpsertFile(ctx, &service.UpsertFileRequest{
		SkillID:  skillID,
		SpaceID:  spaceID,
		Path:     req.Path,
		Content:  payload,
		IsBinary: req.IsBinary,
	})
	if err != nil {
		writeSkillErr(c, err)
		return
	}
	okJSON(c, map[string]any{"file": f})
}

// DeleteSkillFile removes a file from the skill draft directory (SKILL.md cannot be deleted).
// @router /api/skill/file/delete [POST]
func DeleteSkillFile(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		SkillID string `json:"skill_id"`
		Path    string `json:"path"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	skillID, err := parseIDParam(req.SkillID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid skill_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required")
		return
	}
	if err := appskill.SkillApplicationSVC.DomainSVC.DeleteFile(ctx, spaceID, skillID, req.Path); err != nil {
		writeSkillErr(c, err)
		return
	}
	okJSON(c, map[string]any{"deleted": true})
}

// RenameSkillFile renames/moves a file within the skill draft directory.
// @router /api/skill/file/rename [POST]
func RenameSkillFile(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		SkillID string `json:"skill_id"`
		OldPath string `json:"old_path"`
		NewPath string `json:"new_path"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	skillID, err := parseIDParam(req.SkillID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid skill_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required")
		return
	}
	if err := appskill.SkillApplicationSVC.DomainSVC.RenameFile(ctx, spaceID, skillID, req.OldPath, req.NewPath); err != nil {
		writeSkillErr(c, err)
		return
	}
	okJSON(c, map[string]any{"renamed": true})
}

// PublishSkill publishes an immutable snapshot version of a Skill.
// @router /api/skill/publish [POST]
func PublishSkill(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID     string `json:"space_id"`
		SkillID     string `json:"skill_id"`
		Version     string `json:"version"`
		ReleaseNote string `json:"release_note"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	skillID, err := parseIDParam(req.SkillID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid skill_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required")
		return
	}
	ver, err := appskill.SkillApplicationSVC.DomainSVC.PublishSkill(ctx, &service.PublishSkillRequest{
		SkillID:     skillID,
		SpaceID:     spaceID,
		Version:     req.Version,
		ReleaseNote: req.ReleaseNote,
		PublisherID: uid,
	})
	if err != nil {
		writeSkillErr(c, err)
		return
	}
	okJSON(c, map[string]any{"version": ver})
}

// UnpublishSkill takes a Skill offline/off-shelf.
// @router /api/skill/unpublish [POST]
func UnpublishSkill(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		SkillID string `json:"skill_id"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	skillID, err := parseIDParam(req.SkillID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid skill_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required")
		return
	}
	sk, err := appskill.SkillApplicationSVC.DomainSVC.UnpublishSkill(ctx, spaceID, skillID)
	if err != nil {
		writeSkillErr(c, err)
		return
	}
	okJSON(c, map[string]any{"skill": toSkillDTO(ctx, sk), "skill_id": strconv.FormatInt(sk.ID, 10)})
}

// ListSkillVersions lists all published versions of a Skill.
// @router /api/skill/versions [POST]
func ListSkillVersions(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		SkillID string `json:"skill_id"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	skillID, err := parseIDParam(req.SkillID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid skill_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionRead); err != nil {
		errJSON(c, http.StatusForbidden, "no access to this space")
		return
	}
	versions, err := appskill.SkillApplicationSVC.DomainSVC.ListVersions(ctx, spaceID, skillID)
	if err != nil {
		writeSkillErr(c, err)
		return
	}
	okJSON(c, map[string]any{"versions": versions})
}

// RestoreSkillVersion copies a published version's files back into the editable draft.
// @router /api/skill/version/restore [POST]
func RestoreSkillVersion(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		SkillID string `json:"skill_id"`
		Version string `json:"version"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	skillID, err := parseIDParam(req.SkillID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid skill_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required")
		return
	}
	sk, err := appskill.SkillApplicationSVC.DomainSVC.RestoreVersion(ctx, spaceID, skillID, req.Version)
	if err != nil {
		writeSkillErr(c, err)
		return
	}
	okJSON(c, map[string]any{"skill": toSkillDTO(ctx, sk)})
}
