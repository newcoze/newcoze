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
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	knowledgeapp "github.com/newcoze/newcoze/backend/application/knowledge"
	knowledgesvc "github.com/newcoze/newcoze/backend/domain/knowledge/service"
)

func writeEmbeddingProfileError(c *app.RequestContext, err error) {
	var conflict *knowledgesvc.EmbeddingProfileConflictError
	if errors.As(err, &conflict) {
		c.JSON(http.StatusConflict, map[string]any{
			"code":            http.StatusConflict,
			"msg":             conflict.Message,
			"conflict":        true,
			"reason":          conflict.Reason,
			"summary":         conflict.Summary,
			"is_default":      conflict.IsDefault,
			"is_last_profile": conflict.IsLastProfile,
		})
		return
	}
	errJSON(c, http.StatusBadRequest, err.Error())
}

// AdminListEmbeddingProfiles lists all global embedding profiles with reference counts.
// @router /api/admin/config/embedding_profiles [GET]
func AdminListEmbeddingProfiles(ctx context.Context, c *app.RequestContext) {
	profiles, err := knowledgeapp.KnowledgeSVC.AdminListEmbeddingProfiles(ctx)
	if err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	okJSON(c, map[string]any{"profiles": profiles})
}

// AdminCreateEmbeddingProfile creates a new global embedding profile (with connectivity & dim check by default).
// @router /api/admin/config/embedding_profiles [POST]
func AdminCreateEmbeddingProfile(ctx context.Context, c *app.RequestContext) {
	var req struct {
		Name      string                               `json:"name"`
		Provider  string                               `json:"provider"`
		Model     string                               `json:"model"`
		Dim       int32                                `json:"dim"`
		Config    *knowledgesvc.EmbeddingProfileConfig `json:"config"`
		APIKey    string                               `json:"api_key"`
		IsDefault bool                                 `json:"is_default"`
		SkipTest  bool                                 `json:"skip_test"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	var uid int64
	if u := ctxutil.GetUIDFromCtx(ctx); u != nil {
		uid = *u
	}
	profile, err := knowledgeapp.KnowledgeSVC.AdminCreateEmbeddingProfile(ctx, &knowledgesvc.CreateEmbeddingProfileRequest{
		Name:      req.Name,
		Provider:  req.Provider,
		Model:     req.Model,
		Dim:       req.Dim,
		Config:    req.Config,
		APIKey:    req.APIKey,
		IsDefault: req.IsDefault,
		SkipTest:  req.SkipTest,
		CreatorID: uid,
	})
	if err != nil {
		writeEmbeddingProfileError(c, err)
		return
	}
	okJSON(c, map[string]any{"profile": profile})
}

// AdminUpdateEmbeddingProfile updates an existing embedding profile in-place.
// @router /api/admin/config/embedding_profiles/:id [PUT]
func AdminUpdateEmbeddingProfile(ctx context.Context, c *app.RequestContext) {
	profileID, err := parseIDParam(c.Param("id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid profile id")
		return
	}
	var req struct {
		Name        string                               `json:"name"`
		Provider    string                               `json:"provider"`
		Model       string                               `json:"model"`
		Dim         int32                                `json:"dim"`
		Config      *knowledgesvc.EmbeddingProfileConfig `json:"config"`
		APIKey      string                               `json:"api_key"`
		ClearAPIKey bool                                 `json:"clear_api_key"`
		IsDefault   bool                                 `json:"is_default"`
		Force       bool                                 `json:"force"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	profile, err := knowledgeapp.KnowledgeSVC.AdminUpdateEmbeddingProfile(ctx, &knowledgesvc.UpdateEmbeddingProfileRequest{
		ProfileID:   profileID,
		Name:        req.Name,
		Provider:    req.Provider,
		Model:       req.Model,
		Dim:         req.Dim,
		Config:      req.Config,
		APIKey:      req.APIKey,
		ClearAPIKey: req.ClearAPIKey,
		IsDefault:   req.IsDefault,
		Force:       req.Force,
	})
	if err != nil {
		writeEmbeddingProfileError(c, err)
		return
	}
	okJSON(c, map[string]any{"profile": profile})
}

// AdminSetDefaultEmbeddingProfile promotes a profile to the sole global default.
// @router /api/admin/config/embedding_profiles/:id/set_default [POST]
func AdminSetDefaultEmbeddingProfile(ctx context.Context, c *app.RequestContext) {
	profileID, err := parseIDParam(c.Param("id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid profile id")
		return
	}
	if err := knowledgeapp.KnowledgeSVC.AdminSetDefaultEmbeddingProfile(ctx, profileID); err != nil {
		writeEmbeddingProfileError(c, err)
		return
	}
	okJSON(c, map[string]any{})
}

// AdminDeleteEmbeddingProfile deletes a profile (requires force=true when referenced; next_default_id when deleting default).
// @router /api/admin/config/embedding_profiles/:id [DELETE]
func AdminDeleteEmbeddingProfile(ctx context.Context, c *app.RequestContext) {
	profileID, err := parseIDParam(c.Param("id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid profile id")
		return
	}
	force := strings.EqualFold(strings.TrimSpace(c.Query("force")), "true") || strings.TrimSpace(c.Query("force")) == "1"
	var nextDefaultID int64
	if rawNext := strings.TrimSpace(c.Query("next_default_id")); rawNext != "" {
		if parsed, pErr := strconv.ParseInt(rawNext, 10, 64); pErr == nil && parsed > 0 {
			nextDefaultID = parsed
		}
	}
	if len(c.Request.Body()) > 0 {
		var body struct {
			Force         *bool           `json:"force"`
			NextDefaultID json.RawMessage `json:"next_default_id"`
		}
		if json.Unmarshal(c.Request.Body(), &body) == nil {
			if body.Force != nil {
				force = *body.Force
			}
			if len(body.NextDefaultID) > 0 {
				if parsed, pErr := parseFlexInt64(body.NextDefaultID); pErr == nil && parsed > 0 {
					nextDefaultID = parsed
				}
			}
		}
	}
	if err := knowledgeapp.KnowledgeSVC.AdminDeleteEmbeddingProfile(ctx, &knowledgesvc.DeleteEmbeddingProfileRequest{
		ProfileID:     profileID,
		Force:         force,
		NextDefaultID: nextDefaultID,
	}); err != nil {
		writeEmbeddingProfileError(c, err)
		return
	}
	okJSON(c, map[string]any{})
}

// AdminTestEmbeddingProfile tests connectivity and returns the actual vector dimension & latency.
// @router /api/admin/config/embedding_profiles/test [POST]
func AdminTestEmbeddingProfile(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ProfileID json.RawMessage                      `json:"profile_id"`
		Provider  string                               `json:"provider"`
		Model     string                               `json:"model"`
		Dim       int32                                `json:"dim"`
		Config    *knowledgesvc.EmbeddingProfileConfig `json:"config"`
		APIKey    string                               `json:"api_key"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	var profileID int64
	if len(req.ProfileID) > 0 {
		if parsed, pErr := parseFlexInt64(req.ProfileID); pErr == nil && parsed > 0 {
			profileID = parsed
		}
	}
	res, err := knowledgeapp.KnowledgeSVC.AdminTestEmbeddingProfile(ctx, &knowledgesvc.TestEmbeddingProfileRequest{
		ProfileID: profileID,
		Provider:  req.Provider,
		Model:     req.Model,
		Dim:       req.Dim,
		Config:    req.Config,
		APIKey:    req.APIKey,
	})
	if err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	okJSON(c, res)
}

// AdminGetEmbeddingProfileReferences returns referencing knowledge bases and releases for a profile.
// @router /api/admin/config/embedding_profiles/:id/references [GET]
func AdminGetEmbeddingProfileReferences(ctx context.Context, c *app.RequestContext) {
	profileID, err := parseIDParam(c.Param("id"))
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid profile id")
		return
	}
	res, err := knowledgeapp.KnowledgeSVC.AdminGetEmbeddingProfileReferences(ctx, profileID)
	if err != nil {
		writeEmbeddingProfileError(c, err)
		return
	}
	okJSON(c, res)
}
