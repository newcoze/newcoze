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
	"net/http"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRejectWebImpersonationTokenMW(t *testing.T) {
	h := server.New()
	g := h.Group("/mcp", RejectWebImpersonationTokenMW())
	g.GET("", func(ctx context.Context, c *app.RequestContext) { c.String(http.StatusOK, "ok") })
	g.POST("", func(ctx context.Context, c *app.RequestContext) { c.String(http.StatusOK, "ok") })
	g.DELETE("", func(ctx context.Context, c *app.RequestContext) { c.Status(http.StatusNoContent) })

	for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodDelete} {
		w := ut.PerformRequest(h.Engine, method, "/mcp", nil, ut.Header{Key: "Authorization", Value: "Bearer nczweb_token123"})
		require.Equal(t, http.StatusUnauthorized, w.Code, method)
		assert.Contains(t, w.Body.String(), "nczweb_")
	}

	// Non-web tokens pass through to the next middleware.
	w := ut.PerformRequest(h.Engine, http.MethodGet, "/mcp", nil, ut.Header{Key: "Authorization", Value: "Bearer sk-valid"})
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "ok", w.Body.String())
}
