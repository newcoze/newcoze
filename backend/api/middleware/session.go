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

package middleware

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/api/internal/httputil"
	"github.com/newcoze/newcoze/backend/application/user"
	"github.com/newcoze/newcoze/backend/domain/user/entity"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/types/consts"
)

// SessionAuthMW enforces a valid Redis-backed web session cookie.
// Attach directly to authenticated WebAPI route groups (fail-closed by default).
func SessionAuthMW() app.HandlerFunc {
	return func(c context.Context, ctx *app.RequestContext) {
		s := ctx.Cookie(entity.SessionKey)
		if len(s) == 0 {
			httputil.Unauthorized(ctx, "missing session key")
			return
		}

		session, err := user.UserApplicationSVC.ValidateSession(c, string(s))
		if err != nil {
			logs.CtxWarnf(c, "[SessionAuthMW] validate session failed: %v", err)
			httputil.Unauthorized(ctx, "invalid or expired session")
			return
		}
		if session == nil {
			httputil.Unauthorized(ctx, "session not found")
			return
		}

		ctxcache.Store(c, consts.SessionDataKeyInCtx, session)
		ctx.Next(c)
	}
}

// AdminAuthMW enforces that the authenticated user currently has is_admin = true in DB.
// Must run after SessionAuthMW.
func AdminAuthMW() app.HandlerFunc {
	return func(c context.Context, ctx *app.RequestContext) {
		session, ok := ctxcache.Get[*entity.Session](c, consts.SessionDataKeyInCtx)
		if !ok || session == nil {
			httputil.Unauthorized(ctx, "authentication required")
			return
		}
		if !session.IsAdmin {
			httputil.Forbidden(ctx, "administrator permission required")
			return
		}
		ctx.Next(c)
	}
}
