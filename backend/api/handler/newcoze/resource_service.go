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
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/application/base/appinfra"
	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	"github.com/newcoze/newcoze/backend/domain/group"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/domain/star"
)

type ResourceListItemDTO struct {
	ResID         string `json:"res_id"`
	ResType       int16  `json:"res_type"`
	ResSubType    int32  `json:"res_sub_type"`
	SpaceID       string `json:"space_id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	IconURI       string `json:"icon_uri"`
	IconURL       string `json:"icon_url"`
	PublishStatus int32  `json:"publish_status"` // 1: unpublished, 2: published
	BizStatus     int32  `json:"biz_status"`
	CreatorID     string `json:"creator_id"`
	CreatorName   string `json:"creator_name"`
	CreatorAvatar string `json:"creator_avatar"`
	IsStarred     bool   `json:"is_starred"`
	StarredAtMs   int64  `json:"starred_at_ms"`
	StarredBy     string `json:"starred_by"`
	GroupID       string `json:"group_id"`
	GroupName     string `json:"group_name"`
	DBType        string `json:"db_type,omitempty"`
	Host          string `json:"host,omitempty"`
	Port          int    `json:"port,omitempty"`
	DatabaseName  string `json:"database_name,omitempty"`
	TableCount    int64  `json:"table_count,omitempty"`
	Endpoint      string `json:"endpoint,omitempty"`
	Transport     string `json:"transport,omitempty"`
	ToolCount     int64  `json:"tool_count,omitempty"`
	Slug          string `json:"slug,omitempty"`
	LatestVersion string `json:"latest_version,omitempty"`
	FileCount     int    `json:"file_count,omitempty"`
	UsedBytes     int64  `json:"used_bytes,omitempty"`
	QuotaBytes    int64  `json:"quota_bytes,omitempty"`
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`
}

func signIconURL(ctx context.Context, uri string) string {
	if uri == "" {
		return ""
	}
	deps := appinfra.ActiveDeps()
	if deps == nil || deps.OSS == nil {
		return ""
	}
	u, err := deps.OSS.GetObjectUrl(ctx, uri)
	if err != nil {
		return ""
	}
	return u
}

func enrichCreators(ctx context.Context, items []ResourceListItemDTO) {
	deps := appinfra.ActiveDeps()
	if deps == nil || deps.DB == nil || len(items) == 0 {
		return
	}
	idSet := make(map[int64]struct{})
	for _, it := range items {
		if id, err := strconv.ParseInt(it.CreatorID, 10, 64); err == nil && id > 0 {
			idSet[id] = struct{}{}
		}
	}
	if len(idSet) == 0 {
		return
	}
	ids := make([]int64, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	type userRow struct {
		ID      int64  `gorm:"column:id"`
		Name    string `gorm:"column:name"`
		IconURI string `gorm:"column:icon_uri"`
	}
	var rows []userRow
	_ = deps.DB.WithContext(ctx).Raw(`SELECT id, name, icon_uri FROM "user" WHERE id IN ?`, ids).Scan(&rows).Error
	byID := make(map[int64]userRow, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	for i := range items {
		if id, err := strconv.ParseInt(items[i].CreatorID, 10, 64); err == nil {
			if r, ok := byID[id]; ok {
				items[i].CreatorName = r.Name
				items[i].CreatorAvatar = signIconURL(ctx, r.IconURI)
			}
		}
	}
}

// StarResource toggles the space-shared star for a resource. Only space editors (role=1) are allowed.
// @router /api/resource/star [POST]
func StarResource(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID   string `json:"space_id"`
		ResType   int16  `json:"res_type"`
		ResID     string `json:"res_id"`
		IsStarred bool   `json:"is_starred"`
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
	resID, err := parseIDParam(req.ResID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid res_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required to star resources")
		return
	}
	if grpRepo := group.Default(); grpRepo != nil {
		if err := grpRepo.AssertResourceExistsInSpace(ctx, spaceID, req.ResType, resID); err != nil {
			errJSON(c, http.StatusNotFound, err.Error())
			return
		}
	}
	repo := star.Default()
	if repo == nil {
		errJSON(c, http.StatusInternalServerError, "star repository not initialized")
		return
	}
	rec, err := repo.Toggle(ctx, spaceID, req.ResType, resID, uid, req.IsStarred)
	if err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	if rec == nil {
		okJSON(c, map[string]any{"is_starred": false, "starred_at_ms": 0, "starred_by": "0"})
		return
	}
	okJSON(c, map[string]any{
		"is_starred":    true,
		"starred_at_ms": rec.StarredAtMs,
		"starred_by":    strconv.FormatInt(rec.StarredBy, 10),
	})
}

// ListSpaceResources queries primary PostgreSQL tables directly with LEFT JOIN space_resource_star
// (zero denormalized search table, 0ms consistency lag, deterministic page/page_size pagination).
// @router /api/resources/list [POST]
func ListSpaceResources(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID       string `json:"space_id"`
		Kind          string `json:"kind"` // workflows | chatflows | knowledge | mcp | databases | skills
		Keyword       string `json:"keyword"`
		PublishStatus int32  `json:"publish_status"` // 0=all, 1=unpublished, 2=published
		SubType       *int32 `json:"sub_type"`       // knowledge sub_type: 0=built-in (internal), 1=external
		CreatorID     string `json:"creator_id"`
		StarredOnly   bool   `json:"starred_only"`
		GroupID       string `json:"group_id"` // 0/empty = all, "ungrouped" = resources without a group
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
	page, pageSize := req.Page, req.PageSize
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize
	kw := strings.TrimSpace(req.Keyword)
	var creatorFilter int64
	if strings.TrimSpace(req.CreatorID) != "" {
		creatorFilter, _ = strconv.ParseInt(strings.TrimSpace(req.CreatorID), 10, 64)
	}

	deps := appinfra.ActiveDeps()
	if deps == nil || deps.DB == nil {
		errJSON(c, http.StatusInternalServerError, "database not initialized")
		return
	}

	type rawRow struct {
		ID            int64  `gorm:"column:id"`
		Name          string `gorm:"column:name"`
		Description   string `gorm:"column:description"`
		IconURI       string `gorm:"column:icon_uri"`
		SubType       int32  `gorm:"column:sub_type"`
		PublishStatus int32  `gorm:"column:publish_status"`
		BizStatus     int32  `gorm:"column:biz_status"`
		CreatorID     int64  `gorm:"column:creator_id"`
		CreatedAt     int64  `gorm:"column:created_at"`
		UpdatedAt     int64  `gorm:"column:updated_at"`
		IsStarred     bool   `gorm:"column:is_starred"`
		StarredAtMs   int64  `gorm:"column:starred_at_ms"`
		StarredBy     int64  `gorm:"column:starred_by"`
		GroupID       int64  `gorm:"column:group_id"`
		GroupName     string `gorm:"column:group_name"`
		DBType        string `gorm:"column:db_type"`
		Host          string `gorm:"column:host"`
		Port          int    `gorm:"column:port"`
		DatabaseName  string `gorm:"column:database_name"`
		Endpoint      string `gorm:"column:endpoint"`
		Transport     string `gorm:"column:transport"`
		ToolCount     int64  `gorm:"column:tool_count"`
		Slug          string `gorm:"column:slug"`
		LatestVersion string `gorm:"column:latest_version"`
		FileCount     int    `gorm:"column:file_count"`
		UsedBytes     int64  `gorm:"column:used_bytes"`
		QuotaBytes    int64  `gorm:"column:quota_bytes"`
	}

	var (
		resType    int16
		fromClause string
		selCols    string
		where      []string
		args       []any
		updatedCol string
	)

	switch req.Kind {
	case "workflows", "chatflows":
		resType = star.ResTypeWorkflow
		mode := int32(0)
		if req.Kind == "chatflows" {
			mode = 3
		}
		updatedCol = "t.updated_at"
		fromClause = fmt.Sprintf(`workflow_meta t LEFT JOIN space_resource_star s ON s.space_id = t.space_id AND s.res_type = %d AND s.res_id = t.id`, resType)
		selCols = `t.id, t.name, t.description, t.icon_uri, t.mode AS sub_type, CASE WHEN COALESCE(t.latest_version, '') <> '' THEN 2 ELSE 1 END AS publish_status, t.status AS biz_status, t.creator_id, t.created_at, t.updated_at, (s.res_id IS NOT NULL) AS is_starred, COALESCE(s.starred_at_ms, 0) AS starred_at_ms, COALESCE(s.starred_by, 0) AS starred_by`
		where = append(where, "t.space_id = ?", "t.mode = ?", "t.deleted_at IS NULL")
		args = append(args, spaceID, mode)
		if kw != "" {
			where = append(where, "t.name ILIKE ?")
			args = append(args, "%"+kw+"%")
		}
		if req.PublishStatus == 2 {
			where = append(where, "COALESCE(t.latest_version, '') <> ''")
		} else if req.PublishStatus == 1 {
			where = append(where, "COALESCE(t.latest_version, '') = ''")
		}
		if creatorFilter > 0 {
			where = append(where, "t.creator_id = ?")
			args = append(args, creatorFilter)
		}
	case "knowledge":
		resType = star.ResTypeKnowledge
		updatedCol = "t.updated_at"
		fromClause = fmt.Sprintf(`knowledge t LEFT JOIN space_resource_star s ON s.space_id = t.space_id AND s.res_type = %d AND s.res_id = t.id`, resType)
		// sub_type: 0 = built-in (internal), 1 = external knowledge base.
		// External knowledge bases are always ready (publish_status=2).
		selCols = `t.id, t.name, COALESCE(t.description, '') AS description, COALESCE(t.icon_uri, '') AS icon_uri, COALESCE(t.source_type, 0) AS sub_type, CASE WHEN COALESCE(t.source_type, 0) = 1 OR COALESCE(t.latest_release_id, 0) > 0 THEN 2 ELSE 1 END AS publish_status, t.status AS biz_status, t.creator_id, t.created_at, t.updated_at, (s.res_id IS NOT NULL) AS is_starred, COALESCE(s.starred_at_ms, 0) AS starred_at_ms, COALESCE(s.starred_by, 0) AS starred_by`
		where = append(where, "t.space_id = ?", "t.deleted_at IS NULL")
		args = append(args, spaceID)
		if kw != "" {
			where = append(where, "t.name ILIKE ?")
			args = append(args, "%"+kw+"%")
		}
		if req.PublishStatus == 2 {
			where = append(where, "(COALESCE(t.source_type, 0) = 1 OR COALESCE(t.latest_release_id, 0) > 0)")
		} else if req.PublishStatus == 1 {
			where = append(where, "COALESCE(t.source_type, 0) = 0 AND COALESCE(t.latest_release_id, 0) = 0")
		}
		if req.SubType != nil {
			where = append(where, "COALESCE(t.source_type, 0) = ?")
			args = append(args, *req.SubType)
		}
		if creatorFilter > 0 {
			where = append(where, "t.creator_id = ?")
			args = append(args, creatorFilter)
		}
	case "mcp":
		resType = star.ResTypeMCP
		updatedCol = "t.updated_at"
		fromClause = fmt.Sprintf(`mcp_server t LEFT JOIN space_resource_star s ON s.space_id = t.space_id AND s.res_type = %d AND s.res_id = t.id`, resType)
		selCols = `t.id, t.name, COALESCE(t.description, '') AS description, COALESCE(t.icon_uri, '') AS icon_uri, CASE t.transport WHEN 'sse' THEN 1 ELSE 0 END AS sub_type, 2 AS publish_status, t.status AS biz_status, t.creator_id, t.created_at, t.updated_at, (s.res_id IS NOT NULL) AS is_starred, COALESCE(s.starred_at_ms, 0) AS starred_at_ms, COALESCE(s.starred_by, 0) AS starred_by, t.endpoint, t.transport, (SELECT COUNT(*)::bigint FROM mcp_tool mt WHERE mt.server_id = t.id AND mt.deleted_at IS NULL) AS tool_count`
		where = append(where, "t.space_id = ?", "t.deleted_at IS NULL")
		args = append(args, spaceID)
		if kw != "" {
			where = append(where, "t.name ILIKE ?")
			args = append(args, "%"+kw+"%")
		}
		if creatorFilter > 0 {
			where = append(where, "t.creator_id = ?")
			args = append(args, creatorFilter)
		}
	case "databases":
		resType = star.ResTypeDatabase
		updatedCol = "t.updated_at"
		fromClause = fmt.Sprintf(`datasource_connection t LEFT JOIN space_resource_star s ON s.space_id = t.space_id AND s.res_type = %d AND s.res_id = t.id`, resType)
		selCols = `t.id, t.name, COALESCE(t.description, '') AS description, t.icon_uri, CASE t.db_type WHEN 'postgres' THEN 1 WHEN 'mysql' THEN 2 WHEN 'sqlserver' THEN 3 WHEN 'oracle' THEN 4 ELSE 0 END AS sub_type, 2 AS publish_status, (SELECT COUNT(*)::int FROM datasource_table dt WHERE dt.connection_id = t.id AND dt.deleted_at IS NULL) AS biz_status, t.creator_id, t.created_at, t.updated_at, (s.res_id IS NOT NULL) AS is_starred, COALESCE(s.starred_at_ms, 0) AS starred_at_ms, COALESCE(s.starred_by, 0) AS starred_by, t.db_type, t.host, t.port, t.database_name`
		where = append(where, "t.space_id = ?", "t.deleted_at IS NULL")
		args = append(args, spaceID)
		if kw != "" {
			where = append(where, "t.name ILIKE ?")
			args = append(args, "%"+kw+"%")
		}
		if creatorFilter > 0 {
			where = append(where, "t.creator_id = ?")
			args = append(args, creatorFilter)
		}
	case "skills":
		resType = star.ResTypeSkill
		updatedCol = "t.updated_at"
		fromClause = fmt.Sprintf(`skill t LEFT JOIN space_resource_star s ON s.space_id = t.space_id AND s.res_type = %d AND s.res_id = t.id`, resType)
		selCols = `t.id, t.name, COALESCE(t.description, '') AS description, COALESCE(t.icon_uri, '') AS icon_uri, 0 AS sub_type, CASE WHEN t.status = 2 AND COALESCE(t.latest_version, '') <> '' THEN 2 ELSE 1 END AS publish_status, t.status AS biz_status, t.creator_id, t.created_at, t.updated_at, (s.res_id IS NOT NULL) AS is_starred, COALESCE(s.starred_at_ms, 0) AS starred_at_ms, COALESCE(s.starred_by, 0) AS starred_by, t.slug, t.latest_version, t.file_count`
		where = append(where, "t.space_id = ?", "t.deleted_at IS NULL")
		args = append(args, spaceID)
		if kw != "" {
			where = append(where, "(t.name ILIKE ? OR t.slug ILIKE ?)")
			args = append(args, "%"+kw+"%", "%"+kw+"%")
		}
		if req.PublishStatus == 2 {
			where = append(where, "t.status = 2 AND COALESCE(t.latest_version, '') <> ''")
		} else if req.PublishStatus == 1 {
			where = append(where, "(t.status <> 2 OR COALESCE(t.latest_version, '') = '')")
		}
		if creatorFilter > 0 {
			where = append(where, "t.creator_id = ?")
			args = append(args, creatorFilter)
		}
	case "files":
		resType = star.ResTypeFileBox
		updatedCol = "t.updated_at"
		fromClause = fmt.Sprintf(`file_box t LEFT JOIN space_resource_star s ON s.space_id = t.space_id AND s.res_type = %d AND s.res_id = t.id`, resType)
		selCols = `t.id, t.name, COALESCE(t.description, '') AS description, COALESCE(t.icon_uri, '') AS icon_uri, 0 AS sub_type, 2 AS publish_status, 1 AS biz_status, t.creator_id, t.created_at, t.updated_at, (s.res_id IS NOT NULL) AS is_starred, COALESCE(s.starred_at_ms, 0) AS starred_at_ms, COALESCE(s.starred_by, 0) AS starred_by, t.slug, t.file_count, t.used_bytes, t.quota_bytes`
		where = append(where, "t.space_id = ?", "t.deleted_at IS NULL")
		args = append(args, spaceID)
		if kw != "" {
			where = append(where, "(t.name ILIKE ? OR t.slug ILIKE ?)")
			args = append(args, "%"+kw+"%", "%"+kw+"%")
		}
		if creatorFilter > 0 {
			where = append(where, "t.creator_id = ?")
			args = append(args, creatorFilter)
		}
	default:
		errJSON(c, http.StatusBadRequest, "invalid kind (expected workflows|chatflows|knowledge|mcp|databases|skills|files)")
		return
	}

	// LEFT JOIN the group membership so every row knows which group it
	// belongs to, and so a group filter can be applied to the same query.
	fromClause = fromClause + fmt.Sprintf(
		` LEFT JOIN space_resource_group_item gi ON gi.space_id = t.space_id AND gi.res_type = %d AND gi.res_id = t.id LEFT JOIN space_resource_group gr ON gr.id = gi.group_id`,
		resType,
	)
	selCols = selCols + `, COALESCE(gi.group_id, 0) AS group_id, COALESCE(gr.name, '') AS group_name`

	if req.StarredOnly {
		where = append(where, "s.res_id IS NOT NULL")
	}

	// Group filter: "" or "0" means no filtering, "ungrouped" selects the
	// resources that do not belong to any group, "grouped" selects the ones
	// that belong to at least one group, a numeric id selects the members of
	// that group.
	switch strings.TrimSpace(req.GroupID) {
	case "", "0":
		// no group filter
	case "ungrouped":
		where = append(where, "gi.group_id IS NULL")
	case "grouped":
		where = append(where, "gi.group_id IS NOT NULL")
	default:
		groupFilter, convErr := strconv.ParseInt(strings.TrimSpace(req.GroupID), 10, 64)
		if convErr != nil || groupFilter <= 0 {
			errJSON(c, http.StatusBadRequest, "invalid group_id")
			return
		}
		where = append(where, "gi.group_id = ?")
		args = append(args, groupFilter)
	}

	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := deps.DB.WithContext(ctx).Raw(fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s", fromClause, whereSQL), args...).Scan(&total).Error; err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}

	querySQL := fmt.Sprintf(
		"SELECT %s FROM %s WHERE %s ORDER BY (s.res_id IS NOT NULL) DESC, COALESCE(s.starred_at_ms, 0) DESC, %s DESC, t.id DESC LIMIT ? OFFSET ?",
		selCols, fromClause, whereSQL, updatedCol,
	)
	queryArgs := append(append([]any{}, args...), pageSize, offset)

	var rows []rawRow
	if err := deps.DB.WithContext(ctx).Raw(querySQL, queryArgs...).Scan(&rows).Error; err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}

	items := make([]ResourceListItemDTO, 0, len(rows))
	for _, r := range rows {
		items = append(items, ResourceListItemDTO{
			ResID:         strconv.FormatInt(r.ID, 10),
			ResType:       resType,
			ResSubType:    r.SubType,
			SpaceID:       strconv.FormatInt(spaceID, 10),
			Name:          r.Name,
			Description:   r.Description,
			IconURI:       r.IconURI,
			IconURL:       signIconURL(ctx, r.IconURI),
			PublishStatus: r.PublishStatus,
			BizStatus:     r.BizStatus,
			CreatorID:     strconv.FormatInt(r.CreatorID, 10),
			IsStarred:     r.IsStarred,
			StarredAtMs:   r.StarredAtMs,
			StarredBy:     strconv.FormatInt(r.StarredBy, 10),
			GroupID:       strconv.FormatInt(r.GroupID, 10),
			GroupName:     r.GroupName,
			DBType:        r.DBType,
			Host:          r.Host,
			Port:          r.Port,
			DatabaseName:  r.DatabaseName,
			TableCount:    int64(r.BizStatus),
			Endpoint:      r.Endpoint,
			Transport:     r.Transport,
			ToolCount:     r.ToolCount,
			Slug:          r.Slug,
			LatestVersion: r.LatestVersion,
			FileCount:     r.FileCount,
			UsedBytes:     r.UsedBytes,
			QuotaBytes:    r.QuotaBytes,
			CreatedAt:     r.CreatedAt,
			UpdatedAt:     r.UpdatedAt,
		})
	}
	enrichCreators(ctx, items)

	okJSON(c, map[string]any{
		"list":      items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}
