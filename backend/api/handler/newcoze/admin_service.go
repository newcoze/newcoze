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
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/application/base/appinfra"
	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	"github.com/newcoze/newcoze/backend/application/openauth"
	"github.com/newcoze/newcoze/backend/application/user"
	"github.com/newcoze/newcoze/backend/bizpkg/config"
	"github.com/newcoze/newcoze/backend/bizpkg/config/knowledge"
	"github.com/newcoze/newcoze/backend/bizpkg/config/system"
	"github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	userentity "github.com/newcoze/newcoze/backend/domain/user/entity"
	usersvc "github.com/newcoze/newcoze/backend/domain/user/service"
	"github.com/newcoze/newcoze/backend/infra/document/rerank"
	rerankhttp "github.com/newcoze/newcoze/backend/infra/document/rerank/impl/http"
	storageimpl "github.com/newcoze/newcoze/backend/infra/storage/impl"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
)

func okJSON(c *app.RequestContext, data any) {
	c.JSON(http.StatusOK, map[string]any{"code": 0, "msg": "ok", "data": data})
}

func errJSON(c *app.RequestContext, status int, msg string) {
	if idx := strings.Index(msg, "\nstack="); idx >= 0 {
		msg = msg[:idx]
	}
	if idx := strings.Index(msg, "\nstack:"); idx >= 0 {
		msg = msg[:idx]
	}
	c.JSON(status, map[string]any{"code": status, "msg": msg})
}

var adminEmailRegexp = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}$`)

func parsePageParams(c *app.RequestContext) (int, int) {
	page, _ := strconv.Atoi(c.Query("page"))
	pageSize, _ := strconv.Atoi(c.Query("page_size"))
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	return page, pageSize
}

func parseIDParam(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

// GetPublicConfig returns anonymous frontend bootstrap config (docs_url, default_locale).
// @router /api/config/public [GET]
func GetPublicConfig(ctx context.Context, c *app.RequestContext) {
	st := system.DefaultSettings()
	if sys := config.System(); sys != nil {
		if loaded, err := sys.GetSettings(ctx); err == nil && loaded != nil {
			st = loaded
		}
	}

	okJSON(c, map[string]any{
		"docs_url":       st.DocsURL,
		"default_locale": st.DefaultLocale,
	})
}

// ---------------- Users (Admin Only) ----------------

type adminUserDTO struct {
	UserID      string              `json:"user_id"`
	Name        string              `json:"name"`
	UniqueName  string              `json:"unique_name"`
	Email       string              `json:"email"`
	Description string              `json:"description"`
	AvatarURL   string              `json:"avatar_url"`
	Locale      string              `json:"locale"`
	IsAdmin     bool                `json:"is_admin"`
	Status      int16               `json:"status"`
	CreatedAt   int64               `json:"created_at"`
	UpdatedAt   int64               `json:"updated_at"`
	Spaces      []adminUserSpaceDTO `json:"spaces"`
}

type adminUserSpaceDTO struct {
	SpaceID  string `json:"space_id"`
	Name     string `json:"name"`
	RoleType int16  `json:"role_type"`
}

func AdminListUsers(ctx context.Context, c *app.RequestContext) {
	page, pageSize := parsePageParams(c)
	users, total, err := user.UserApplicationSVC.DomainSVC.ListUsers(ctx, c.Query("keyword"), page, pageSize)
	if err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	ids := make([]int64, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.UserID)
	}
	spaceMap, _ := user.UserApplicationSVC.DomainSVC.GetUserSpaceRolesMap(ctx, ids)
	items := make([]adminUserDTO, 0, len(users))
	for _, u := range users {
		spaces := make([]adminUserSpaceDTO, 0)
		for _, sp := range spaceMap[u.UserID] {
			spaces = append(spaces, adminUserSpaceDTO{
				SpaceID:  strconv.FormatInt(sp.ID, 10),
				Name:     sp.Name,
				RoleType: int16(sp.RoleType),
			})
		}
		items = append(items, adminUserDTO{
			UserID:      strconv.FormatInt(u.UserID, 10),
			Name:        u.Name,
			UniqueName:  u.UniqueName,
			Email:       u.Email,
			Description: u.Description,
			AvatarURL:   u.IconURL,
			Locale:      u.Locale,
			IsAdmin:     u.IsAdmin,
			Status:      u.Status,
			CreatedAt:   u.CreatedAt,
			UpdatedAt:   u.UpdatedAt,
			Spaces:      spaces,
		})
	}
	okJSON(c, map[string]any{"list": items, "total": total, "page": page, "page_size": pageSize})
}

func AdminCreateUser(ctx context.Context, c *app.RequestContext) {
	var req struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		Name        string `json:"name"`
		UniqueName  string `json:"unique_name"`
		Description string `json:"description"`
		Locale      string `json:"locale"`
		IsAdmin     bool   `json:"is_admin"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Email) == "" || !adminEmailRegexp.MatchString(strings.TrimSpace(req.Email)) {
		errJSON(c, http.StatusBadRequest, "valid email is required")
		return
	}
	if len(req.Password) < 8 {
		errJSON(c, http.StatusBadRequest, "valid email and password (min 8 chars) are required")
		return
	}
	u, err := user.UserApplicationSVC.DomainSVC.Create(ctx, &usersvc.CreateUserRequest{
		Email:       req.Email,
		Password:    req.Password,
		Name:        req.Name,
		UniqueName:  req.UniqueName,
		Description: req.Description,
		Locale:      req.Locale,
		IsAdmin:     req.IsAdmin,
	})
	if err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	okJSON(c, map[string]any{
		"user_id": strconv.FormatInt(u.UserID, 10),
		"email":   u.Email,
		"name":    u.Name,
	})
}

func AdminUpdateUser(ctx context.Context, c *app.RequestContext) {
	uid, err := parseIDParam(c.Param("id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid user id")
		return
	}
	var req struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Locale      *string `json:"locale"`
		IsAdmin     *bool   `json:"is_admin"`
		Status      *int16  `json:"status"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := user.UserApplicationSVC.DomainSVC.AdminUpdateUser(ctx, uid, req.Name, req.Description, req.Locale, req.IsAdmin, req.Status); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	okJSON(c, map[string]any{})
}

func AdminResetUserPassword(ctx context.Context, c *app.RequestContext) {
	uid, err := parseIDParam(c.Param("id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid user id")
		return
	}
	if _, ok := c.GetQuery("password"); ok {
		errJSON(c, http.StatusBadRequest, "密码参数必须通过请求体提交，不支持 URL 参数传递")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := user.UserApplicationSVC.DomainSVC.ResetPasswordByID(ctx, uid, req.Password); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	okJSON(c, map[string]any{})
}

func AdminSetUserStatus(ctx context.Context, c *app.RequestContext) {
	uid, err := parseIDParam(c.Param("id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid user id")
		return
	}
	var req struct {
		Status int16 `json:"status"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := user.UserApplicationSVC.DomainSVC.AdminUpdateUser(ctx, uid, nil, nil, nil, nil, &req.Status); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	okJSON(c, map[string]any{})
}

// ---------------- Spaces & Members (Admin Only) ----------------

func AdminListSpaces(ctx context.Context, c *app.RequestContext) {
	page, pageSize := parsePageParams(c)
	list, total, err := user.UserApplicationSVC.DomainSVC.ListAllSpaces(ctx, c.Query("keyword"), page, pageSize)
	if err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, s := range list {
		items = append(items, map[string]any{
			"id":           strconv.FormatInt(s.Space.ID, 10),
			"name":         s.Space.Name,
			"description":  s.Space.Description,
			"icon_url":     s.Space.IconURL,
			"member_count": s.MemberCount,
			"created_by":   strconv.FormatInt(s.Space.CreatedBy, 10),
			"created_at":   s.Space.CreatedAt,
			"updated_at":   s.Space.UpdatedAt,
		})
	}
	okJSON(c, map[string]any{"list": items, "total": total, "page": page, "page_size": pageSize})
}

func AdminCreateSpace(ctx context.Context, c *app.RequestContext) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	creatorID := ctxutil.MustGetUIDFromCtx(ctx)
	sp, err := user.UserApplicationSVC.DomainSVC.CreateSpace(ctx, creatorID, req.Name, req.Description)
	if err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	okJSON(c, map[string]any{
		"id":          strconv.FormatInt(sp.ID, 10),
		"name":        sp.Name,
		"description": sp.Description,
		"icon_url":    sp.IconURL,
	})
}

func AdminUpdateSpace(ctx context.Context, c *app.RequestContext) {
	sid, err := parseIDParam(c.Param("id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space id")
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := user.UserApplicationSVC.DomainSVC.UpdateSpace(ctx, sid, req.Name, req.Description); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	okJSON(c, map[string]any{})
}

func AdminDeleteSpace(ctx context.Context, c *app.RequestContext) {
	sid, err := parseIDParam(c.Param("id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space id")
		return
	}
	if err := user.UserApplicationSVC.DomainSVC.DeleteSpace(ctx, sid); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	okJSON(c, map[string]any{})
}

func AdminListSpaceMembers(ctx context.Context, c *app.RequestContext) {
	sid, err := parseIDParam(c.Param("id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space id")
		return
	}
	members, err := user.UserApplicationSVC.DomainSVC.ListSpaceMembers(ctx, sid)
	if err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	items := make([]map[string]any, 0, len(members))
	for _, m := range members {
		items = append(items, map[string]any{
			"user_id":    strconv.FormatInt(m.UserID, 10),
			"name":       m.Name,
			"email":      m.Email,
			"avatar_url": m.IconURL,
			"status":     m.Status,
			"role_type":  int16(m.RoleType),
		})
	}
	okJSON(c, map[string]any{"list": items})
}

func AdminReplaceSpaceMembers(ctx context.Context, c *app.RequestContext) {
	sid, err := parseIDParam(c.Param("id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space id")
		return
	}
	var req struct {
		Members []struct {
			UserID   string `json:"user_id"`
			RoleType int16  `json:"role_type"`
		} `json:"members"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	inputs := make([]usersvc.SpaceMemberInput, 0, len(req.Members))
	for _, m := range req.Members {
		uid, err := parseIDParam(m.UserID)
		if err != nil {
			errJSON(c, http.StatusBadRequest, "invalid member user_id")
			return
		}
		inputs = append(inputs, usersvc.SpaceMemberInput{
			UserID:   uid,
			RoleType: userentity.SpaceRole(m.RoleType),
		})
	}
	if err := user.UserApplicationSVC.DomainSVC.ReplaceSpaceMembers(ctx, sid, inputs); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	okJSON(c, map[string]any{})
}

// ---------------- Space-bound API Keys (Admin Only) ----------------

type adminAPIKeyDTO struct {
	ID            int64                   `json:"id,string"`
	SpaceID       int64                   `json:"space_id,string"`
	AllSpaces     bool                    `json:"all_spaces"`
	SpaceIDs      entity.Int64StringSlice `json:"space_ids"`
	Name          string                  `json:"name"`
	KeyPrefix     string                  `json:"key_prefix"`
	PlainKey      string                  `json:"api_key,omitempty"`
	Scopes        []string                `json:"scopes"`
	Status        int16                   `json:"status"`
	ExpiredAtMs   int64                   `json:"expired_at_ms"`
	LastUsedAtMs  int64                   `json:"last_used_at_ms"`
	CreatedBy     int64                   `json:"created_by,string"`
	CreatedAtMs   int64                   `json:"created_at_ms"`
	UpdatedAtMs   int64                   `json:"updated_at_ms"`
	Expired       bool                    `json:"expired"`
	DisplayStatus string                  `json:"display_status"`
}

func newAdminAPIKeyDTO(k *entity.ApiKey, nowMs int64) adminAPIKeyDTO {
	expired := k.ExpiredAtMs > 0 && nowMs > k.ExpiredAtMs
	displayStatus := "disabled"
	if expired {
		displayStatus = "expired"
	} else if k.Status == entity.ApiKeyStatusActive {
		displayStatus = "enabled"
	}
	return adminAPIKeyDTO{
		ID:            k.ID,
		SpaceID:       k.SpaceID,
		AllSpaces:     k.AllSpaces,
		SpaceIDs:      k.SpaceIDs,
		Name:          k.Name,
		KeyPrefix:     k.KeyPrefix,
		PlainKey:      k.PlainKey,
		Scopes:        k.Scopes,
		Status:        k.Status,
		ExpiredAtMs:   k.ExpiredAtMs,
		LastUsedAtMs:  k.LastUsedAtMs,
		CreatedBy:     k.CreatedBy,
		CreatedAtMs:   k.CreatedAtMs,
		UpdatedAtMs:   k.UpdatedAtMs,
		Expired:       expired,
		DisplayStatus: displayStatus,
	}
}

func AdminListAPIKeys(ctx context.Context, c *app.RequestContext) {
	page, pageSize := parsePageParams(c)
	var spaceID int64
	if raw := strings.TrimSpace(c.Query("space_id")); raw != "" {
		var err error
		spaceID, err = parseIDParam(raw)
		if err != nil {
			errJSON(c, http.StatusBadRequest, "invalid space_id")
			return
		}
	}
	resp, err := openauth.OpenAuthApplication.ListSpaceAPIKeys(ctx, &entity.ListApiKey{
		SpaceID:  spaceID,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	nowMs := time.Now().UnixMilli()
	list := make([]adminAPIKeyDTO, 0, len(resp.ApiKeys))
	for _, k := range resp.ApiKeys {
		if k == nil {
			continue
		}
		list = append(list, newAdminAPIKeyDTO(k, nowMs))
	}
	okJSON(c, map[string]any{"list": list, "total": resp.Total, "page": page, "page_size": pageSize})
}

func AdminCreateAPIKey(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID     string   `json:"space_id"`
		AllSpaces   bool     `json:"all_spaces"`
		SpaceIDs    []string `json:"space_ids"`
		Name        string   `json:"name"`
		Scopes      []string `json:"scopes"`
		ExpiredAtMs int64    `json:"expired_at_ms"`
		ExpiredDays int64    `json:"expired_days"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	if req.ExpiredDays < 0 {
		errJSON(c, http.StatusBadRequest, "expired_days 必须为正整数，0 表示未指定")
		return
	}
	expiredAtMs := req.ExpiredAtMs
	if req.ExpiredDays > 0 && expiredAtMs == 0 {
		const dayMs int64 = 24 * 3600 * 1000
		nowMs := time.Now().UnixMilli()
		if req.ExpiredDays > 365000 {
			errJSON(c, http.StatusBadRequest, "expired_days 超出有效范围，必须为正整数且不超过 365000")
			return
		}
		expiredAtMs = nowMs + req.ExpiredDays*dayMs
	}
	var (
		sid      int64
		spaceIDs []int64
	)
	if !req.AllSpaces {
		for _, raw := range req.SpaceIDs {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			parsed, err := parseIDParam(raw)
			if err != nil {
				errJSON(c, http.StatusBadRequest, "invalid space_id in space_ids")
				return
			}
			spaceIDs = append(spaceIDs, parsed)
		}
		if len(spaceIDs) == 0 && strings.TrimSpace(req.SpaceID) != "" {
			parsed, err := parseIDParam(req.SpaceID)
			if err != nil {
				errJSON(c, http.StatusBadRequest, "valid space_id is required")
				return
			}
			sid = parsed
			spaceIDs = []int64{parsed}
		}
		if len(spaceIDs) == 0 {
			errJSON(c, http.StatusBadRequest, "at least one space_id or all_spaces is required")
			return
		}
		sid = spaceIDs[0]
	}
	if strings.TrimSpace(req.Name) == "" {
		errJSON(c, http.StatusBadRequest, "name is required")
		return
	}
	creatorID := ctxutil.MustGetUIDFromCtx(ctx)
	created, err := openauth.OpenAuthApplication.CreateSpaceAPIKey(ctx, &entity.CreateApiKey{
		SpaceID:     sid,
		AllSpaces:   req.AllSpaces,
		SpaceIDs:    spaceIDs,
		Name:        strings.TrimSpace(req.Name),
		Scopes:      req.Scopes,
		ExpiredAtMs: expiredAtMs,
		CreatedBy:   creatorID,
	})
	if err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	okJSON(c, newAdminAPIKeyDTO(created, time.Now().UnixMilli()))
}

func AdminUpdateAPIKeySpaces(ctx context.Context, c *app.RequestContext) {
	id, err := parseIDParam(c.Param("id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid api key id")
		return
	}
	var req struct {
		AllSpaces bool     `json:"all_spaces"`
		SpaceIDs  []string `json:"space_ids"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	var spaceIDs []int64
	if !req.AllSpaces {
		for _, raw := range req.SpaceIDs {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			parsed, err := parseIDParam(raw)
			if err != nil {
				errJSON(c, http.StatusBadRequest, "invalid space_id in space_ids")
				return
			}
			spaceIDs = append(spaceIDs, parsed)
		}
		if len(spaceIDs) == 0 {
			errJSON(c, http.StatusBadRequest, "at least one space_id or all_spaces is required")
			return
		}
	}
	if err := openauth.OpenAuthApplication.UpdateAPIKeySpaces(ctx, id, req.AllSpaces, spaceIDs); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	okJSON(c, map[string]any{})
}

func AdminSetAPIKeyStatus(ctx context.Context, c *app.RequestContext) {
	id, err := parseIDParam(c.Param("id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid api key id")
		return
	}
	var req struct {
		Status int16 `json:"status"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	if req.Status != entity.ApiKeyStatusActive && req.Status != entity.ApiKeyStatusDisabled && req.Status != entity.ApiKeyStatusRevoked {
		errJSON(c, http.StatusBadRequest, "invalid status")
		return
	}
	if err := openauth.OpenAuthApplication.SetAPIKeyStatus(ctx, id, req.Status); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	okJSON(c, map[string]any{})
}

func AdminDeleteAPIKey(ctx context.Context, c *app.RequestContext) {
	id, err := parseIDParam(c.Param("id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid api key id")
		return
	}
	if err := openauth.OpenAuthApplication.RevokeAPIKey(ctx, id); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	okJSON(c, map[string]any{})
}

// ---------------- Storage Config (Admin Only, Hot-Reloadable) ----------------

type storageConfigReqDTO struct {
	Type              string  `json:"type"`
	UploadHTTPScheme  string  `json:"upload_http_scheme"`
	LocalFSRoot       string  `json:"localfs_root"`
	LocalFSURLBase    string  `json:"localfs_url_base"`
	LocalFSURLSecret  *string `json:"localfs_url_secret,omitempty"`
	S3Endpoint        string  `json:"s3_endpoint"`
	S3Region          string  `json:"s3_region"`
	S3Bucket          string  `json:"s3_bucket"`
	S3AccessKey       string  `json:"s3_access_key"`
	S3SecretKey       *string `json:"s3_secret_key,omitempty"`
	S3ForcePathStyle  bool    `json:"s3_force_path_style"`
	S3SkipBucketCheck bool    `json:"s3_skip_bucket_check"`
}

func AdminGetStorageConfig(ctx context.Context, c *app.RequestContext) {
	cfg, err := config.System().GetStorageConfig(ctx)
	if err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	okJSON(c, map[string]any{
		"type":                 cfg.Type,
		"upload_http_scheme":   cfg.UploadHTTPScheme,
		"localfs_root":         cfg.LocalFSRoot,
		"localfs_url_base":     cfg.LocalFSURLBase,
		"has_localfs_secret":   cfg.LocalFSURLSecret != "",
		"s3_endpoint":          cfg.S3Endpoint,
		"s3_region":            cfg.S3Region,
		"s3_bucket":            cfg.S3Bucket,
		"s3_access_key":        cfg.S3AccessKey,
		"has_s3_secret":        cfg.S3SecretKey != "",
		"s3_force_path_style":  cfg.S3ForcePathStyle,
		"s3_skip_bucket_check": cfg.S3SkipBucketCheck,
	})
}

func mergeStorageReq(ctx context.Context, req storageConfigReqDTO) (storageimpl.BackendConfig, error) {
	existing, err := config.System().GetStorageConfig(ctx)
	if err != nil {
		return storageimpl.BackendConfig{}, err
	}
	cfg := storageimpl.BackendConfig{
		Type:              req.Type,
		UploadHTTPScheme:  req.UploadHTTPScheme,
		LocalFSRoot:       req.LocalFSRoot,
		LocalFSURLBase:    req.LocalFSURLBase,
		LocalFSURLSecret:  existing.LocalFSURLSecret,
		S3Endpoint:        req.S3Endpoint,
		S3Region:          req.S3Region,
		S3Bucket:          req.S3Bucket,
		S3AccessKey:       req.S3AccessKey,
		S3SecretKey:       existing.S3SecretKey,
		S3ForcePathStyle:  req.S3ForcePathStyle,
		S3SkipBucketCheck: req.S3SkipBucketCheck,
	}
	if req.LocalFSURLSecret != nil && *req.LocalFSURLSecret != "" {
		cfg.LocalFSURLSecret = *req.LocalFSURLSecret
	}
	if req.S3SecretKey != nil && *req.S3SecretKey != "" {
		cfg.S3SecretKey = *req.S3SecretKey
	}
	return cfg, nil
}

func AdminTestStorageConfig(ctx context.Context, c *app.RequestContext) {
	var req storageConfigReqDTO
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	cfg, err := mergeStorageReq(ctx, req)
	if err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	if err := storageimpl.TestBackend(ctx, cfg); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	okJSON(c, map[string]any{"status": "connected"})
}

func AdminSaveStorageConfig(ctx context.Context, c *app.RequestContext) {
	var req storageConfigReqDTO
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	cfg, err := mergeStorageReq(ctx, req)
	if err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	// Verify connectivity before persisting & hot-swapping.
	if err := storageimpl.TestBackend(ctx, cfg); err != nil {
		errJSON(c, http.StatusBadRequest, "storage connectivity check failed: "+err.Error())
		return
	}
	if err := config.System().SaveStorageConfig(ctx, cfg, req.LocalFSURLSecret, req.S3SecretKey); err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	appinfra.NotifyConfigReload(ctx)
	okJSON(c, map[string]any{"reloaded": true})
}

// ---------------- System Settings (Admin Only) ----------------

func AdminGetSystemSettings(ctx context.Context, c *app.RequestContext) {
	st, err := config.System().GetSettings(ctx)
	if err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	okJSON(c, map[string]any{
		"server_host":    st.ServerHost,
		"docs_url":       st.DocsURL,
		"default_locale": st.DefaultLocale,
	})
}

func AdminSaveSystemSettings(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ServerHost    string `json:"server_host"`
		DocsURL       string `json:"docs_url"`
		DefaultLocale string `json:"default_locale"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	in := &system.Settings{
		ServerHost:    req.ServerHost,
		DocsURL:       req.DocsURL,
		DefaultLocale: req.DefaultLocale,
	}
	if err := config.System().SaveSettings(ctx, in); err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	appinfra.NotifyConfigReload(ctx)
	okJSON(c, map[string]any{"reloaded": true})
}

// ---------------- Security Settings (Admin Only) ----------------

func AdminGetSecuritySettings(ctx context.Context, c *app.RequestContext) {
	st, err := config.System().GetSecuritySettings(ctx)
	if err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	okJSON(c, map[string]any{
		"session_ttl_days":             st.SessionTTLDays,
		"cors_allow_origins":           st.CORSAllowOrigins,
		"cookie_samesite":              st.CookieSameSite,
		"cookie_secure":                st.CookieSecure,
		"ssrf_allow_private_network":   st.SSRFAllowPrivateNetwork,
		"ssrf_allow_hosts":             st.SSRFAllowHosts,
		"ssrf_allow_cidrs":             st.SSRFAllowCIDRs,
		"ext_db_allow_private_network": st.ExtDBAllowPrivateNetwork,
		"ext_db_allow_hosts":           st.ExtDBAllowHosts,
		"ext_db_allow_cidrs":           st.ExtDBAllowCIDRs,
	})
}

func AdminSaveSecuritySettings(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SessionTTLDays           int    `json:"session_ttl_days"`
		CORSAllowOrigins         string `json:"cors_allow_origins"`
		CookieSameSite           string `json:"cookie_samesite"`
		CookieSecure             string `json:"cookie_secure"`
		SSRFAllowPrivateNetwork  bool   `json:"ssrf_allow_private_network"`
		SSRFAllowHosts           string `json:"ssrf_allow_hosts"`
		SSRFAllowCIDRs           string `json:"ssrf_allow_cidrs"`
		ExtDBAllowPrivateNetwork bool   `json:"ext_db_allow_private_network"`
		ExtDBAllowHosts          string `json:"ext_db_allow_hosts"`
		ExtDBAllowCIDRs          string `json:"ext_db_allow_cidrs"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	in, err := system.NormalizeAndValidateSecuritySettings(&system.SecuritySettings{
		SessionTTLDays:           req.SessionTTLDays,
		CORSAllowOrigins:         req.CORSAllowOrigins,
		CookieSameSite:           req.CookieSameSite,
		CookieSecure:             req.CookieSecure,
		SSRFAllowPrivateNetwork:  req.SSRFAllowPrivateNetwork,
		SSRFAllowHosts:           req.SSRFAllowHosts,
		SSRFAllowCIDRs:           req.SSRFAllowCIDRs,
		ExtDBAllowPrivateNetwork: req.ExtDBAllowPrivateNetwork,
		ExtDBAllowHosts:          req.ExtDBAllowHosts,
		ExtDBAllowCIDRs:          req.ExtDBAllowCIDRs,
	})
	if err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := config.System().SaveSecuritySettings(ctx, in); err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	appinfra.NotifyConfigReload(ctx)
	okJSON(c, map[string]any{"reloaded": true})
}

// ---------------- Cross-Encoder Rerank Config (Admin Only) ----------------

type adminRerankConfigReq struct {
	Enabled        bool   `json:"enabled"`
	Provider       string `json:"provider"`
	BaseURL        string `json:"base_url"`
	Model          string `json:"model"`
	APIKey         string `json:"api_key"`
	ClearAPIKey    bool   `json:"clear_api_key"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	SkipTLSVerify  bool   `json:"skip_tls_verify"`
}

func AdminGetRerankConfig(ctx context.Context, c *app.RequestContext) {
	cfg, err := config.Knowledge().GetCrossEncoderRerankConfig(ctx)
	if err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	okJSON(c, map[string]any{
		"enabled":         cfg.Enabled,
		"provider":        cfg.Provider,
		"base_url":        cfg.BaseURL,
		"model":           cfg.Model,
		"has_api_key":     cfg.APIKey != "",
		"api_key_masked":  secretbox.MaskSecret(cfg.APIKey),
		"timeout_seconds": rerankhttp.NormalizeTimeoutSeconds(cfg.TimeoutSeconds),
		"skip_tls_verify": cfg.SkipTLSVerify,
	})
}

func AdminSaveRerankConfig(ctx context.Context, c *app.RequestContext) {
	var req adminRerankConfigReq
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	provider, err := rerankhttp.NormalizeProvider(req.Provider)
	if err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	baseURL := strings.TrimSpace(req.BaseURL)
	if baseURL == "" {
		baseURL = rerankhttp.DefaultBaseURLForProvider(provider)
	}
	model := strings.TrimSpace(req.Model)
	timeoutSec := rerankhttp.NormalizeTimeoutSeconds(req.TimeoutSeconds)
	if req.Enabled {
		if vErr := rerankhttp.ValidateConfig(rerankhttp.CrossEncoderConfig{
			Provider:       provider,
			BaseURL:        baseURL,
			Model:          model,
			TimeoutSeconds: timeoutSec,
			SkipTLSVerify:  req.SkipTLSVerify,
		}); vErr != nil {
			errJSON(c, http.StatusBadRequest, vErr.Error())
			return
		}
	}
	in := &knowledge.CrossEncoderRerankConfig{
		Enabled:        req.Enabled,
		Provider:       provider,
		BaseURL:        baseURL,
		Model:          model,
		APIKey:         strings.TrimSpace(req.APIKey),
		TimeoutSeconds: timeoutSec,
		SkipTLSVerify:  req.SkipTLSVerify,
	}
	if err := config.Knowledge().SaveCrossEncoderRerankConfig(ctx, in, req.ClearAPIKey); err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := config.System().BumpVersion(ctx); err == nil {
		appinfra.NotifyConfigReload(ctx)
	}
	okJSON(c, map[string]any{"reloaded": true})
}

// AdminTestRerankConfig probes the configured rerank endpoint with a small 2-document test.
// @router /api/admin/config/rerank/test [POST]
func AdminTestRerankConfig(ctx context.Context, c *app.RequestContext) {
	var req adminRerankConfigReq
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	provider, err := rerankhttp.NormalizeProvider(req.Provider)
	if err != nil {
		okJSON(c, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	baseURL := strings.TrimSpace(req.BaseURL)
	if baseURL == "" {
		baseURL = rerankhttp.DefaultBaseURLForProvider(provider)
	}
	model := strings.TrimSpace(req.Model)
	timeoutSec := rerankhttp.NormalizeTimeoutSeconds(req.TimeoutSeconds)
	apiKey := strings.TrimSpace(req.APIKey)
	if !req.ClearAPIKey && secretbox.IsMaskedOrEmpty(apiKey) {
		if existing, gErr := config.Knowledge().GetCrossEncoderRerankConfig(ctx); gErr == nil && existing != nil {
			apiKey = existing.APIKey
		}
	}
	ceCfg := rerankhttp.CrossEncoderConfig{
		Provider:       provider,
		BaseURL:        baseURL,
		Model:          model,
		APIKey:         apiKey,
		TimeoutSeconds: timeoutSec,
		SkipTLSVerify:  req.SkipTLSVerify,
	}
	if vErr := rerankhttp.ValidateConfig(ceCfg); vErr != nil {
		okJSON(c, map[string]any{"ok": false, "error": vErr.Error()})
		return
	}
	rr, err := rerankhttp.NewCrossEncoderRerankerWithConfig(ceCfg)
	if err != nil {
		okJSON(c, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	start := time.Now()
	tctx, cancel := context.WithTimeout(ctx, rr.Timeout())
	defer cancel()
	topN := int64(2)
	resp, err := rr.Rerank(tctx, &rerank.Request{
		Query: "What is the capital of France?",
		Data: [][]*rerank.Data{{
			{Document: &schema.Document{ID: "doc-1", Content: "The Pacific Ocean is the largest ocean on Earth."}},
			{Document: &schema.Document{ID: "doc-2", Content: "Paris is the capital and largest city of France."}},
		}},
		TopN: &topN,
	})
	latency := time.Since(start).Milliseconds()
	if err != nil {
		okJSON(c, map[string]any{
			"ok":         false,
			"latency_ms": latency,
			"error":      err.Error(),
		})
		return
	}
	topScore := 0.0
	topDocID := ""
	if resp != nil && len(resp.SortedData) > 0 {
		topScore = resp.SortedData[0].Score
		if resp.SortedData[0].Document != nil {
			topDocID = resp.SortedData[0].Document.ID
		}
	}
	count := 0
	if resp != nil {
		count = len(resp.SortedData)
	}
	okJSON(c, map[string]any{
		"ok":         true,
		"latency_ms": latency,
		"top_score":  topScore,
		"top_match":  topDocID == "doc-2",
		"count":      count,
	})
}
