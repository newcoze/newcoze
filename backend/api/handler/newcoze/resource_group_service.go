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
)

const maxGroupNameLen = 10

type ResourceGroupDTO struct {
	GroupID     string `json:"group_id"`
	SpaceID     string `json:"space_id"`
	Name        string `json:"name"`
	CreatorID   string `json:"creator_id"`
	CreatorName string `json:"creator_name"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
	// ResourceCount is the number of resources of the queried type in this group.
	ResourceCount int64 `json:"resource_count"`
}

func groupRepo() (*group.Repo, error) {
	repo := group.Default()
	if repo == nil {
		return nil, errJSONMsg("group repository not initialized")
	}
	return repo, nil
}

// errJSONMsg is a tiny helper for returning an error payload with a message.
func errJSONMsg(msg string) error {
	return &groupError{msg: msg}
}

type groupError struct {
	msg string
}

func (e *groupError) Error() string { return e.msg }

func writeGroupError(c *app.RequestContext, status int, err error) {
	msg := err.Error()
	if idx := strings.Index(msg, "\nstack="); idx >= 0 {
		msg = msg[:idx]
	}
	errJSON(c, status, msg)
}

func trimGroupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", &groupError{msg: "分组名称不能为空"}
	}
	if len([]rune(name)) > maxGroupNameLen {
		return "", &groupError{msg: fmt.Sprintf("分组名称不能超过 %d 个字符", maxGroupNameLen)}
	}
	return name, nil
}

// enrichGroupCreators fills creator display names for the given groups.
func enrichGroupCreators(ctx context.Context, groups []*ResourceGroupDTO) {
	deps := appinfra.ActiveDeps()
	if deps == nil || deps.DB == nil || len(groups) == 0 {
		return
	}
	idSet := make(map[int64]struct{})
	for _, g := range groups {
		if id, err := strconv.ParseInt(g.CreatorID, 10, 64); err == nil && id > 0 {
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
		ID   int64  `gorm:"column:id"`
		Name string `gorm:"column:name"`
	}
	var rows []userRow
	_ = deps.DB.WithContext(ctx).Raw(`SELECT id, name FROM "user" WHERE id IN ?`, ids).Scan(&rows).Error
	byID := make(map[int64]string, len(rows))
	for _, r := range rows {
		byID[r.ID] = r.Name
	}
	for _, g := range groups {
		if id, err := strconv.ParseInt(g.CreatorID, 10, 64); err == nil {
			if name, ok := byID[id]; ok {
				g.CreatorName = name
			}
		}
	}
}

// ListResourceGroups returns the custom groups of a space together with the
// number of resources of the given type each group holds.
// @router /api/resource/groups [POST]
func ListResourceGroups(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		ResType int16  `json:"res_type"`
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
	if !group.IsValidResType(req.ResType) {
		errJSON(c, http.StatusBadRequest, "invalid res_type")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionRead); err != nil {
		errJSON(c, http.StatusForbidden, "no access to this space")
		return
	}
	repo, err := groupRepo()
	if err != nil {
		writeGroupError(c, http.StatusInternalServerError, err)
		return
	}
	groups, err := repo.List(ctx, spaceID, req.ResType)
	if err != nil {
		writeGroupError(c, http.StatusInternalServerError, err)
		return
	}
	counts, err := repo.CountsByGroup(ctx, spaceID, req.ResType)
	if err != nil {
		writeGroupError(c, http.StatusInternalServerError, err)
		return
	}
	list := make([]*ResourceGroupDTO, 0, len(groups))
	for _, g := range groups {
		list = append(list, &ResourceGroupDTO{
			GroupID:       strconv.FormatInt(g.ID, 10),
			SpaceID:       strconv.FormatInt(g.SpaceID, 10),
			Name:          g.Name,
			CreatorID:     strconv.FormatInt(g.CreatorID, 10),
			CreatedAt:     g.CreatedAt,
			UpdatedAt:     g.UpdatedAt,
			ResourceCount: counts[g.ID],
		})
	}
	enrichGroupCreators(ctx, list)
	okJSON(c, map[string]any{
		"list":  list,
		"total": int64(len(list)),
		"max":   group.MaxGroupsPerScope,
	})
}

// CreateResourceGroup creates a new custom group inside a space.
// @router /api/resource/group/create [POST]
func CreateResourceGroup(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		ResType int16  `json:"res_type"`
		Name    string `json:"name"`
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
	if !group.IsValidResType(req.ResType) {
		errJSON(c, http.StatusBadRequest, "invalid res_type")
		return
	}
	name, err := trimGroupName(req.Name)
	if err != nil {
		writeGroupError(c, http.StatusBadRequest, err)
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required to manage groups")
		return
	}
	repo, err := groupRepo()
	if err != nil {
		writeGroupError(c, http.StatusInternalServerError, err)
		return
	}
	// Reject duplicate names before hitting the unique index.
	existing, err := repo.List(ctx, spaceID, req.ResType)
	if err != nil {
		writeGroupError(c, http.StatusInternalServerError, err)
		return
	}
	for _, g := range existing {
		if g.Name == name {
			writeGroupError(c, http.StatusBadRequest, &groupError{msg: "分组名称已存在"})
			return
		}
	}
	grp, err := repo.Create(ctx, spaceID, req.ResType, name, uid)
	if err != nil {
		writeGroupError(c, http.StatusBadRequest, err)
		return
	}
	okJSON(c, map[string]any{
		"group_id":   strconv.FormatInt(grp.ID, 10),
		"space_id":   strconv.FormatInt(grp.SpaceID, 10),
		"name":       grp.Name,
		"creator_id": strconv.FormatInt(grp.CreatorID, 10),
		"created_at": grp.CreatedAt,
		"updated_at": grp.UpdatedAt,
	})
}

// UpdateResourceGroup renames an existing group.
// @router /api/resource/group/update [POST]
func UpdateResourceGroup(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		ResType int16  `json:"res_type"`
		GroupID string `json:"group_id"`
		Name    string `json:"name"`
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
	groupID, err := parseIDParam(req.GroupID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid group_id")
		return
	}
	if !group.IsValidResType(req.ResType) {
		errJSON(c, http.StatusBadRequest, "invalid res_type")
		return
	}
	name, err := trimGroupName(req.Name)
	if err != nil {
		writeGroupError(c, http.StatusBadRequest, err)
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required to manage groups")
		return
	}
	repo, err := groupRepo()
	if err != nil {
		writeGroupError(c, http.StatusInternalServerError, err)
		return
	}
	exists, err := repo.Exists(ctx, spaceID, groupID, req.ResType)
	if err != nil {
		writeGroupError(c, http.StatusInternalServerError, err)
		return
	}
	if !exists {
		writeGroupError(c, http.StatusNotFound, &groupError{msg: "分组不存在"})
		return
	}
	existing, err := repo.List(ctx, spaceID, req.ResType)
	if err != nil {
		writeGroupError(c, http.StatusInternalServerError, err)
		return
	}
	for _, g := range existing {
		if g.ID != groupID && g.Name == name {
			writeGroupError(c, http.StatusBadRequest, &groupError{msg: "分组名称已存在"})
			return
		}
	}
	if err := repo.Rename(ctx, spaceID, groupID, req.ResType, name); err != nil {
		writeGroupError(c, http.StatusInternalServerError, err)
		return
	}
	okJSON(c, map[string]any{"group_id": strconv.FormatInt(groupID, 10), "name": name})
}

// DeleteResourceGroup removes a group and releases the resources it held.
// @router /api/resource/group/delete [POST]
func DeleteResourceGroup(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		ResType int16  `json:"res_type"`
		GroupID string `json:"group_id"`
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
	groupID, err := parseIDParam(req.GroupID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid group_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required to manage groups")
		return
	}
	repo, err := groupRepo()
	if err != nil {
		writeGroupError(c, http.StatusInternalServerError, err)
		return
	}
	exists, err := repo.Exists(ctx, spaceID, groupID, req.ResType)
	if err != nil {
		writeGroupError(c, http.StatusInternalServerError, err)
		return
	}
	if !exists {
		writeGroupError(c, http.StatusNotFound, &groupError{msg: "分组不存在"})
		return
	}
	if err := repo.Delete(ctx, spaceID, groupID); err != nil {
		writeGroupError(c, http.StatusInternalServerError, err)
		return
	}
	okJSON(c, map[string]any{"group_id": strconv.FormatInt(groupID, 10)})
}

// AssignResourceGroup puts a resource into a group. Passing group_id=0 removes
// the resource from its current group, which is the only way to ungroup it.
// @router /api/resource/group/assign [POST]
func AssignResourceGroup(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID string `json:"space_id"`
		ResType int16  `json:"res_type"`
		ResID   string `json:"res_id"`
		GroupID string `json:"group_id"`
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
	if !group.IsValidResType(req.ResType) {
		errJSON(c, http.StatusBadRequest, "invalid res_type")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission required to manage groups")
		return
	}
	repo, err := groupRepo()
	if err != nil {
		writeGroupError(c, http.StatusInternalServerError, err)
		return
	}
	// Verify target resource belongs to spaceID before assigning or unassigning.
	if err := repo.AssertResourceExistsInSpace(ctx, spaceID, req.ResType, resID); err != nil {
		writeGroupError(c, http.StatusNotFound, err)
		return
	}
	// group_id "0" (or empty) means "remove from group".
	groupID := int64(0)
	if raw := strings.TrimSpace(req.GroupID); raw != "" && raw != "0" {
		groupID, err = parseIDParam(raw)
		if err != nil {
			errJSON(c, http.StatusBadRequest, "invalid group_id")
			return
		}
	}
	if groupID == 0 {
		if err := repo.Unassign(ctx, spaceID, req.ResType, resID); err != nil {
			writeGroupError(c, http.StatusInternalServerError, err)
			return
		}
		okJSON(c, map[string]any{"res_id": strconv.FormatInt(resID, 10), "group_id": "0"})
		return
	}
	if err := repo.Assign(ctx, spaceID, groupID, req.ResType, resID); err != nil {
		writeGroupError(c, http.StatusBadRequest, err)
		return
	}
	okJSON(c, map[string]any{"res_id": strconv.FormatInt(resID, 10), "group_id": strconv.FormatInt(groupID, 10)})
}
