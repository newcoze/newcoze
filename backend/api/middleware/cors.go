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
	"slices"
	"sync/atomic"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/hertz-contrib/cors"

	bizconf "github.com/newcoze/newcoze/backend/bizpkg/config"
	"github.com/newcoze/newcoze/backend/bizpkg/config/system"
)

type compiledCORS struct {
	raw     string
	handler app.HandlerFunc
}

var defaultCORSHeaders = []string{
	"Authorization",
	"Origin",
	"Content-Length",
	"Content-Type",
	"Accept",
	"Accept-Language",
	"X-Requested-With",
	"Cache-Control",
	"MCP-Protocol-Version",
	"Mcp-Session-Id",
	"Last-Event-ID",
	"*",
}

func buildCORSHandler(raw string) app.HandlerFunc {
	cfg := cors.DefaultConfig()
	origins := system.SplitCORSOrigins(raw)
	switch {
	case len(origins) == 0:
		// Same-origin by default: do not emit permissive wildcard CORS headers.
		return func(ctx context.Context, c *app.RequestContext) {
			c.Next(ctx)
		}
	case slices.Contains(origins, "*"):
		cfg.AllowAllOrigins = true
	default:
		cfg.AllowOrigins = origins
		cfg.AllowCredentials = true
	}
	cfg.AllowHeaders = defaultCORSHeaders
	cfg.ExposeHeaders = []string{"X-Log-ID"}
	return cors.New(cfg)
}

// DynamicCORSMW applies CORS policy loaded from hot-reloadable security settings.
func DynamicCORSMW() app.HandlerFunc {
	var cache atomic.Pointer[compiledCORS]
	initHandler := buildCORSHandler("")
	cache.Store(&compiledCORS{raw: "", handler: initHandler})

	return func(ctx context.Context, c *app.RequestContext) {
		raw := ""
		if sys := bizconf.System(); sys != nil {
			raw = sys.GetCachedSecuritySettings().CORSAllowOrigins
		}
		cur := cache.Load()
		if cur == nil || cur.raw != raw {
			next := &compiledCORS{
				raw:     raw,
				handler: buildCORSHandler(raw),
			}
			cache.Store(next)
			cur = next
		}
		cur.handler(ctx, c)
	}
}
