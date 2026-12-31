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
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	appfilebox "github.com/newcoze/newcoze/backend/application/filebox"
	crossworkflow "github.com/newcoze/newcoze/backend/crossdomain/workflow"
	"github.com/newcoze/newcoze/backend/domain/filebox/entity"
	"github.com/newcoze/newcoze/backend/domain/filebox/repository"
	"github.com/newcoze/newcoze/backend/domain/filebox/service"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type FileBoxDTO struct {
	ID                   string                               `json:"id"`
	SpaceID              string                               `json:"space_id"`
	Slug                 string                               `json:"slug"`
	Name                 string                               `json:"name"`
	Description          string                               `json:"description"`
	IconURI              string                               `json:"icon_uri"`
	IconURL              string                               `json:"icon_url"`
	QuotaBytes           int64                                `json:"quota_bytes"`
	UsedBytes            int64                                `json:"used_bytes"`
	FileCount            int                                  `json:"file_count"`
	CreatorID            string                               `json:"creator_id"`
	CreatedAt            int64                                `json:"created_at"`
	UpdatedAt            int64                                `json:"updated_at"`
	Entries              []*entity.FileBoxEntry               `json:"entries,omitempty"`
	ReferencingWorkflows []*crossworkflow.ReferencingWorkflow `json:"referencing_workflows,omitempty"`
}

func toFileBoxDTO(ctx context.Context, b *entity.FileBox) FileBoxDTO {
	if b == nil {
		return FileBoxDTO{}
	}
	return FileBoxDTO{
		ID:          strconv.FormatInt(b.ID, 10),
		SpaceID:     strconv.FormatInt(b.SpaceID, 10),
		Slug:        b.Slug,
		Name:        b.Name,
		Description: b.Description,
		IconURI:     b.IconURI,
		IconURL:     signIconURL(ctx, b.IconURI),
		QuotaBytes:  b.QuotaBytes,
		UsedBytes:   b.UsedBytes,
		FileCount:   b.FileCount,
		CreatorID:   strconv.FormatInt(b.CreatorID, 10),
		CreatedAt:   b.CreatedAt,
		UpdatedAt:   b.UpdatedAt,
		Entries:     b.Entries,
	}
}

func writeFileBoxErr(c *app.RequestContext, err error) {
	var inUse *entity.ResourceInUseError
	if errors.As(err, &inUse) {
		c.JSON(http.StatusOK, map[string]any{
			"code": errno.ErrFileBoxInUseCode,
			"msg":  inUse.Error(),
			"data": map[string]any{
				"referencing_workflows": inUse.ReferencingWorkflows,
			},
		})
		return
	}
	errJSON(c, http.StatusBadRequest, err.Error())
}

// CreateFileBox creates a new read-only workspace FileBox resource.
// @router /api/filebox/create [POST]
func CreateFileBox(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID     string `json:"space_id"`
		Slug        string `json:"slug"`
		Name        string `json:"name"`
		Description string `json:"description"`
		IconURI     string `json:"icon_uri"`
		QuotaBytes  int64  `json:"quota_bytes"`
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
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	box, err := appfilebox.SVC.DomainSVC.CreateFileBox(ctx, &service.CreateFileBoxRequest{
		SpaceID:     spaceID,
		Slug:        req.Slug,
		Name:        req.Name,
		Description: req.Description,
		IconURI:     req.IconURI,
		QuotaBytes:  req.QuotaBytes,
		CreatorID:   uid,
	})
	if err != nil {
		writeFileBoxErr(c, err)
		return
	}
	okJSON(c, map[string]any{"filebox": toFileBoxDTO(ctx, box)})
}

// ListFileBoxes lists FileBoxes in a workspace (used by Agent node pickers & resource views).
// @router /api/filebox/list [POST]
func ListFileBoxes(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID  string `json:"space_id"`
		Keyword  string `json:"keyword"`
		Page     int    `json:"page"`
		PageSize int    `json:"page_size"`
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
		errJSON(c, http.StatusForbidden, "无权访问该工作空间")
		return
	}
	boxes, total, err := appfilebox.SVC.DomainSVC.ListFileBoxes(ctx, repository.ListFilter{
		SpaceID:  spaceID,
		Keyword:  req.Keyword,
		Page:     req.Page,
		PageSize: req.PageSize,
	})
	if err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	dtos := make([]FileBoxDTO, 0, len(boxes))
	for _, b := range boxes {
		dtos = append(dtos, toFileBoxDTO(ctx, b))
	}
	okJSON(c, map[string]any{"list": dtos, "boxes": dtos, "total": total})
}

// GetFileBoxDetail returns FileBox metadata, file entries, and referencing workflows.
// @router /api/filebox/detail [POST]
func GetFileBoxDetail(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		BoxID   string `json:"box_id"`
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
	boxID, err := parseIDParam(req.BoxID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid box_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionRead); err != nil {
		errJSON(c, http.StatusForbidden, "无权访问该工作空间")
		return
	}
	box, err := appfilebox.SVC.DomainSVC.GetFileBoxDetail(ctx, spaceID, boxID)
	if err != nil {
		writeFileBoxErr(c, err)
		return
	}
	dto := toFileBoxDTO(ctx, box)
	if wfSVC := crossworkflow.DefaultSVC(); wfSVC != nil {
		if refs, rErr := wfSVC.ListReferencingWorkflows(ctx, crossworkflow.ResourceRefFileBox, box.ID); rErr == nil {
			dto.ReferencingWorkflows = refs
		}
	}
	okJSON(c, map[string]any{"filebox": dto})
}

// UpdateFileBox updates FileBox metadata (name, slug, description, quota).
// @router /api/filebox/update [POST]
func UpdateFileBox(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID     string  `json:"space_id"`
		BoxID       string  `json:"box_id"`
		Slug        *string `json:"slug"`
		Name        *string `json:"name"`
		Description *string `json:"description"`
		IconURI     *string `json:"icon_uri"`
		QuotaBytes  *int64  `json:"quota_bytes"`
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
	boxID, err := parseIDParam(req.BoxID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid box_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	box, err := appfilebox.SVC.DomainSVC.UpdateFileBox(ctx, &service.UpdateFileBoxRequest{
		ID:          boxID,
		SpaceID:     spaceID,
		Slug:        req.Slug,
		Name:        req.Name,
		Description: req.Description,
		IconURI:     req.IconURI,
		QuotaBytes:  req.QuotaBytes,
	})
	if err != nil {
		writeFileBoxErr(c, err)
		return
	}
	okJSON(c, map[string]any{"filebox": toFileBoxDTO(ctx, box)})
}

// DeleteFileBox deletes a FileBox if not referenced by any workflow.
// @router /api/filebox/delete [POST]
func DeleteFileBox(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		BoxID   string `json:"box_id"`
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
	boxID, err := parseIDParam(req.BoxID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid box_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	if err := appfilebox.SVC.DomainSVC.DeleteFileBox(ctx, spaceID, boxID); err != nil {
		writeFileBoxErr(c, err)
		return
	}
	okJSON(c, map[string]any{})
}

// UploadFileBoxFiles handles multipart file uploads into a FileBox directory.
// @router /api/filebox/files/upload [POST]
func UploadFileBoxFiles(ctx context.Context, c *app.RequestContext) {
	spaceID, err := parseIDParam(string(c.FormValue("space_id")))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	boxID, err := parseIDParam(string(c.FormValue("box_id")))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid box_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	dirPrefix := strings.Trim(strings.TrimSpace(string(c.FormValue("dir"))), "/")
	form, err := c.MultipartForm()
	if err != nil {
		errJSON(c, http.StatusBadRequest, "无效的上传表单: "+err.Error())
		return
	}
	files := form.File["files"]
	if len(files) == 0 {
		files = form.File["file"]
	}
	if len(files) == 0 {
		errJSON(c, http.StatusBadRequest, "请选择要上传的文件")
		return
	}
	customPaths := form.Value["paths"]

	items := make([]service.UploadFileItem, 0, len(files))
	for i, fh := range files {
		if fh.Size > entity.MaxSingleFileSize {
			errJSON(c, http.StatusBadRequest, fmt.Sprintf("文件 %s 超过单文件上限 (100 MB)", fh.Filename))
			return
		}
		f, oErr := fh.Open()
		if oErr != nil {
			errJSON(c, http.StatusBadRequest, oErr.Error())
			return
		}
		data, rErr := io.ReadAll(io.LimitReader(f, entity.MaxSingleFileSize+1))
		_ = f.Close()
		if rErr != nil {
			errJSON(c, http.StatusBadRequest, rErr.Error())
			return
		}
		targetPath := fh.Filename
		if i < len(customPaths) && strings.TrimSpace(customPaths[i]) != "" {
			targetPath = strings.TrimSpace(customPaths[i])
		} else if dirPrefix != "" {
			targetPath = dirPrefix + "/" + path.Base(fh.Filename)
		}
		items = append(items, service.UploadFileItem{
			Path:    targetPath,
			Content: data,
		})
	}
	entries, err := appfilebox.SVC.DomainSVC.UploadFiles(ctx, spaceID, boxID, uid, items)
	if err != nil {
		writeFileBoxErr(c, err)
		return
	}
	okJSON(c, map[string]any{"entries": entries})
}

// ImportFileBoxZip extracts a safe ZIP archive into a FileBox.
// @router /api/filebox/files/import_zip [POST]
func ImportFileBoxZip(ctx context.Context, c *app.RequestContext) {
	spaceID, err := parseIDParam(string(c.FormValue("space_id")))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	boxID, err := parseIDParam(string(c.FormValue("box_id")))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid box_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	dirPrefix := strings.TrimSpace(string(c.FormValue("dir")))
	fh, err := c.FormFile("file")
	if err != nil {
		errJSON(c, http.StatusBadRequest, "请选择 ZIP 压缩包")
		return
	}
	f, err := fh.Open()
	if err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	zipBytes, rErr := io.ReadAll(f)
	_ = f.Close()
	if rErr != nil {
		errJSON(c, http.StatusBadRequest, rErr.Error())
		return
	}
	entries, err := appfilebox.SVC.DomainSVC.ImportZip(ctx, spaceID, boxID, uid, dirPrefix, zipBytes)
	if err != nil {
		writeFileBoxErr(c, err)
		return
	}
	okJSON(c, map[string]any{"entries": entries, "count": len(entries)})
}

// UpsertFileBoxText creates or updates a text file inline.
// @router /api/filebox/files/upsert_text [POST]
func UpsertFileBoxText(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		BoxID   string `json:"box_id"`
		Path    string `json:"path"`
		Content string `json:"content"`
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
	boxID, err := parseIDParam(req.BoxID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid box_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	entries, err := appfilebox.SVC.DomainSVC.UploadFiles(ctx, spaceID, boxID, uid, []service.UploadFileItem{
		{Path: req.Path, Content: []byte(req.Content)},
	})
	if err != nil {
		writeFileBoxErr(c, err)
		return
	}
	var entry *entity.FileBoxEntry
	if len(entries) > 0 {
		entry = entries[0]
	}
	okJSON(c, map[string]any{"entry": entry})
}

// GetFileBoxFileContent returns text content or base64 preview for a file.
// @router /api/filebox/files/content [POST]
func GetFileBoxFileContent(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		BoxID   string `json:"box_id"`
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
	boxID, err := parseIDParam(req.BoxID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid box_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionRead); err != nil {
		errJSON(c, http.StatusForbidden, "无权访问该工作空间")
		return
	}
	entry, data, err := appfilebox.SVC.DomainSVC.ReadFileBytes(ctx, spaceID, boxID, req.Path)
	if err != nil {
		writeFileBoxErr(c, err)
		return
	}
	resp := map[string]any{
		"entry": entry,
	}
	if entry.IsText {
		if len(data) > 2*1024*1024 {
			resp["content"] = string(data[:2*1024*1024])
			resp["truncated"] = true
		} else {
			resp["content"] = string(data)
		}
	} else {
		resp["content_base64"] = base64.StdEncoding.EncodeToString(data)
	}
	okJSON(c, resp)
}

// DownloadFileBoxFile downloads a single file as attachment.
// @router /api/filebox/files/download [GET]
func DownloadFileBoxFile(ctx context.Context, c *app.RequestContext) {
	spaceID, err := parseIDParam(c.Query("space_id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	boxID, err := parseIDParam(c.Query("box_id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid box_id")
		return
	}
	filePath := c.Query("path")
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionRead); err != nil {
		errJSON(c, http.StatusForbidden, "无权访问该工作空间")
		return
	}
	entry, data, err := appfilebox.SVC.DomainSVC.ReadFileBytes(ctx, spaceID, boxID, filePath)
	if err != nil {
		writeFileBoxErr(c, err)
		return
	}
	c.Header("Content-Type", entry.ContentType)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "sandbox")
	fname := path.Base(entry.Path)
	// RFC 5987 / RFC 6266：提供 ASCII 安全回退 filename 与 UTF-8 百分号编码 filename*，避免中文名在 Latin-1 客户端乱码。
	var fb strings.Builder
	for _, r := range fname {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_':
			fb.WriteRune(r)
		default:
			fb.WriteByte('_')
		}
	}
	asciiName := strings.TrimLeft(fb.String(), ".")
	if asciiName == "" || strings.Trim(asciiName, "_") == "" {
		asciiName = "download"
	}
	escapedName := strings.ReplaceAll(url.PathEscape(fname), "+", "%2B")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"; filename*=UTF-8''%s", asciiName, escapedName))
	c.Data(http.StatusOK, entry.ContentType, data)
}

// RenameFileBoxFile renames or moves a file or folder prefix.
// @router /api/filebox/files/rename [POST]
func RenameFileBoxFile(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID  string `json:"space_id"`
		BoxID    string `json:"box_id"`
		OldPath  string `json:"old_path"`
		NewPath  string `json:"new_path"`
		IsFolder bool   `json:"is_folder"`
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
	boxID, err := parseIDParam(req.BoxID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid box_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	if err := appfilebox.SVC.DomainSVC.RenamePath(ctx, spaceID, boxID, req.OldPath, req.NewPath, req.IsFolder); err != nil {
		writeFileBoxErr(c, err)
		return
	}
	okJSON(c, map[string]any{})
}

// DeleteFileBoxFile deletes a file or folder prefix.
// @router /api/filebox/files/delete [POST]
func DeleteFileBoxFile(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID  string `json:"space_id"`
		BoxID    string `json:"box_id"`
		Path     string `json:"path"`
		IsFolder bool   `json:"is_folder"`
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
	boxID, err := parseIDParam(req.BoxID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid box_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	if err := appfilebox.SVC.DomainSVC.DeletePath(ctx, spaceID, boxID, req.Path, req.IsFolder); err != nil {
		writeFileBoxErr(c, err)
		return
	}
	okJSON(c, map[string]any{})
}

// ServeSandboxBlob serves an immutable read-only workspace blob strictly authenticated
// by a short-lived HMAC-SHA256 signature (used by stateless newcoze-sandbox nodes).
// @router /api/internal/sandbox/blob/:sha256 [GET]
func ServeSandboxBlob(ctx context.Context, c *app.RequestContext) {
	shaHex := strings.ToLower(strings.TrimSpace(c.Param("sha256")))
	expStr := strings.TrimSpace(c.Query("exp"))
	sig := strings.TrimSpace(c.Query("sig"))
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || !service.VerifySandboxBlobSignature(shaHex, exp, sig) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	data, err := appfilebox.SVC.DomainSVC.ReadBlobBySHA256(ctx, shaHex)
	if err != nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "private, immutable, max-age=3600")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "application/octet-stream", data)
}
