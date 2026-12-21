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
	"net/http"
	"strconv"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	"github.com/newcoze/newcoze/backend/application/openauth"
	"github.com/newcoze/newcoze/backend/domain/permission"
)

// ImpersonateNewcozeUser issues a short-lived, space-bound token used by the
// built-in web chat/chatflow UI so it can call the same internal OpenAPI routes.
// @router /api/permission_api/newcoze_web_app/impersonate_newcoze_user [POST]
func ImpersonateNewcozeUser(ctx context.Context, c *app.RequestContext) {
	uid := ctxutil.GetUIDFromCtx(ctx)
	if uid == nil || *uid <= 0 {
		errJSON(c, http.StatusUnauthorized, "session required")
		return
	}

	var req struct {
		SpaceID         string `json:"space_id"`
		DurationSeconds int64  `json:"duration_seconds"`
	}
	if len(c.Request.Body()) > 0 {
		if err := c.BindJSON(&req); err != nil {
			// Tolerate empty or non-JSON bodies; frontend sends {}.
			req = struct {
				SpaceID         string `json:"space_id"`
				DurationSeconds int64  `json:"duration_seconds"`
			}{}
		}
	}

	spaceID, err := parseUploadSpaceID(c)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	if spaceID <= 0 && strings.TrimSpace(req.SpaceID) != "" {
		parsed, perr := strconv.ParseInt(strings.TrimSpace(req.SpaceID), 10, 64)
		if perr != nil || parsed <= 0 {
			errJSON(c, http.StatusBadRequest, "invalid space_id")
			return
		}
		spaceID = parsed
	}
	if spaceID <= 0 {
		if raw := strings.TrimSpace(string(c.GetHeader("X-Space-Id"))); raw != "" {
			if parsed, perr := strconv.ParseInt(raw, 10, 64); perr == nil && parsed > 0 {
				spaceID = parsed
			}
		}
	}
	if spaceID <= 0 {
		spaceID = resolveUploadSpaceID(ctx, *uid)
	}
	if spaceID <= 0 {
		errJSON(c, http.StatusBadRequest, "no accessible space for impersonation")
		return
	}
	if err := permission.RequireSpaceRole(ctx, spaceID, *uid, permission.ActionRead); err != nil {
		errJSON(c, http.StatusForbidden, "no access to this space")
		return
	}

	token, expiresIn, err := openauth.OpenAuthApplication.CreateWebImpersonationToken(*uid, spaceID, req.DurationSeconds)
	if err != nil {
		errJSON(c, http.StatusInternalServerError, "create impersonation token failed")
		return
	}
	c.JSON(http.StatusOK, map[string]any{
		"code": 0,
		"msg":  "",
		"data": map[string]any{
			"access_token": token,
			"expires_in":   expiresIn,
			"token_type":   "Bearer",
		},
	})
}
