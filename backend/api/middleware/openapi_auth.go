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
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/api/internal/httputil"
	"github.com/newcoze/newcoze/backend/application/openauth"
	openapiauthentity "github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/types/consts"
)

const HeaderAuthorizationKey = "Authorization"

func parseBearerAuthToken(authHeader string) string {
	trimmed := strings.TrimSpace(authHeader)
	if len(trimmed) < len("Bearer ") || !strings.EqualFold(trimmed[:len("Bearer ")], "Bearer ") {
		return ""
	}
	return strings.TrimSpace(trimmed[len("Bearer "):])
}

// RejectWebImpersonationTokenMW rejects internal Web temporary tokens (nczweb_) on endpoints
// intended exclusively for long-lived API keys (e.g. /mcp). Attach before OpenapiAuthMW.
func RejectWebImpersonationTokenMW() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		token := parseBearerAuthToken(c.Request.Header.Get(HeaderAuthorizationKey))
		if strings.HasPrefix(token, "nczweb_") {
			httputil.Unauthorized(c, "web impersonation tokens (nczweb_) are not allowed on /mcp; use an sk- API key")
			return
		}
		c.Next(ctx)
	}
}

// OpenapiAuthMW enforces a valid active, unexpired space-bound API key (Authorization: Bearer sk-...).
// Attach directly to the /v1 route group (fail-closed, zero path allowlists).
func OpenapiAuthMW() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		authHeader := c.Request.Header.Get(HeaderAuthorizationKey)
		token := parseBearerAuthToken(authHeader)
		if token == "" {
			httputil.Unauthorized(c, "missing or invalid Authorization Bearer API key")
			return
		}

		apiKeyInfo, err := openauth.OpenAuthApplication.AuthenticateToken(ctx, token)
		if err != nil {
			logs.CtxErrorf(ctx, "[OpenapiAuthMW] authenticate token error: %v", err)
			httputil.Unauthorized(c, "authentication failed")
			return
		}
		if apiKeyInfo == nil || !apiKeyInfo.HasValidSpaceBinding() {
			httputil.Unauthorized(c, "invalid, disabled, or expired API key")
			return
		}

		ctxcache.Store(ctx, consts.OpenapiAuthKeyInCtx, apiKeyInfo)
		if !strings.HasPrefix(token, "nczweb_") {
			if err := openauth.OpenAuthApplication.TouchLastUsed(ctx, apiKeyInfo.ID); err != nil {
				logs.CtxWarnf(ctx, "[OpenapiAuthMW] update last_used_at failed: %v", err)
			}
		}
		c.Next(ctx)
	}
}

// RequireOpenAPIScope enforces that the authenticated API key (or web impersonation token)
// holds the required scope for the target OpenAPI v1 endpoint.
func RequireOpenAPIScope(scope string) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		apiKeyInfo, ok := ctxcache.Get[*openapiauthentity.ApiKey](ctx, consts.OpenapiAuthKeyInCtx)
		if !ok || apiKeyInfo == nil {
			httputil.Unauthorized(c, "missing API key context")
			return
		}
		if !apiKeyInfo.HasScope(scope) {
			httputil.Forbidden(c, "insufficient API key scope: "+scope)
			return
		}
		c.Next(ctx)
	}
}
