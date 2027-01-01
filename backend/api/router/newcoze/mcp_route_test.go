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
	"net/http"
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/api/middleware"
)

func TestMCPServerRouteMounting(t *testing.T) {
	h := server.New()
	h.Use(middleware.ContextCacheMW())
	Register(h)

	for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodDelete} {
		// RejectWebImpersonationTokenMW runs before OpenapiAuthMW.
		w := ut.PerformRequest(h.Engine, method, "/mcp", nil,
			ut.Header{Key: "Authorization", Value: "Bearer nczweb_synthetic"})
		require.Equal(t, http.StatusUnauthorized, w.Code, method)
		assert.Contains(t, w.Body.String(), "nczweb_")

		// Missing bearer token rejected by OpenapiAuthMW with 401 (never SPA HTML).
		w = ut.PerformRequest(h.Engine, method, "/mcp", nil)
		assert.Equal(t, http.StatusUnauthorized, w.Code, method)
	}

	// Admin MCP endpoints are mounted behind session auth (no cookie -> 401).
	w := ut.PerformRequest(h.Engine, http.MethodGet, "/api/admin/mcp_server/status", nil)
	assert.Contains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, w.Code)
	w = ut.PerformRequest(h.Engine, http.MethodPost, "/api/admin/mcp_server/test", nil)
	assert.Contains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, w.Code)
}
