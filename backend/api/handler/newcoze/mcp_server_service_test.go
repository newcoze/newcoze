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
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/api/middleware"
)

func TestMCPHandlerMethodSemantics(t *testing.T) {
	h := server.New()
	h.POST("/mcp", HandleMCPServer)
	h.GET("/mcp", HandleMCPServerGet)
	h.DELETE("/mcp", HandleMCPServerDelete)

	w := ut.PerformRequest(h.Engine, http.MethodGet, "/mcp", nil)
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	assert.Equal(t, "POST, DELETE", string(w.Header().Peek("Allow")))

	w = ut.PerformRequest(h.Engine, http.MethodDelete, "/mcp", nil)
	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Empty(t, w.Body.String())

	// Direct POST without OpenapiAuthMW in this harness: anonymous ctx sees empty tools list.
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
	w = ut.PerformRequest(h.Engine, http.MethodPost, "/mcp", &ut.Body{Body: strings.NewReader(body), Len: len(body)},
		ut.Header{Key: "Content-Type", Value: "application/json"})
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"tools":[]`)
}

func TestAdminTestMCPServerSelfCheck(t *testing.T) {
	h := server.New()
	h.POST("/api/admin/mcp_server/test", middleware.ContextCacheMW(), AdminTestMCPServer)

	w := ut.PerformRequest(h.Engine, http.MethodPost, "/api/admin/mcp_server/test", nil)
	require.Equal(t, http.StatusOK, w.Code)
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Healthy     bool   `json:"healthy"`
			Scope       string `json:"scope"`
			ProtocolVer string `json:"protocol_version"`
			ToolCount   int    `json:"tool_count"`
			Error       string `json:"error"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 0, resp.Code)
	assert.True(t, resp.Data.Healthy, resp.Data.Error)
	assert.Equal(t, "in_process_protocol", resp.Data.Scope)
	assert.Equal(t, "2025-06-18", resp.Data.ProtocolVer)
	assert.Equal(t, 8, resp.Data.ToolCount)
}

func TestNormalizeMCPServerHost(t *testing.T) {
	host, ok := normalizeMCPServerHost("")
	assert.False(t, ok)
	assert.Equal(t, "", host)

	host, ok = normalizeMCPServerHost(" https://newcoze.example.com/ ")
	assert.True(t, ok)
	assert.Equal(t, "https://newcoze.example.com", host)

	host, ok = normalizeMCPServerHost("newcoze.example.com/")
	assert.True(t, ok)
	assert.Equal(t, "http://newcoze.example.com", host)
}
