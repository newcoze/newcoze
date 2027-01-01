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
	"net/http"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	appinfra "github.com/newcoze/newcoze/backend/application/base/appinfra"
	appmcpserver "github.com/newcoze/newcoze/backend/application/mcpserver"
	bizconf "github.com/newcoze/newcoze/backend/bizpkg/config"
	openapiauthentity "github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	mcpserverinfra "github.com/newcoze/newcoze/backend/infra/mcpserver"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	typesconsts "github.com/newcoze/newcoze/backend/types/consts"
)

var mcpServerDispatcher = mcpserverinfra.NewDispatcher(appmcpserver.BuiltInTools())

// HandleMCPServer handles stateless Streamable HTTP JSON-RPC requests on POST /mcp.
func HandleMCPServer(ctx context.Context, c *app.RequestContext) {
	rawHeaders := make(map[string]string)
	c.Request.Header.VisitAll(func(key, value []byte) {
		rawHeaders[string(key)] = string(value)
	})
	ctx = appmcpserver.WithRawRequestHeaders(ctx, rawHeaders)
	mcpServerDispatcher.ServeHTTP(ctx, c)
}

// HandleMCPServerGet explicitly declines server-initiated SSE streams (stateless mode).
func HandleMCPServerGet(ctx context.Context, c *app.RequestContext) {
	c.Header("Allow", "POST, DELETE")
	c.JSON(http.StatusMethodNotAllowed, map[string]any{
		"code": http.StatusMethodNotAllowed,
		"msg":  "method not allowed: /mcp is stateless and accepts POST JSON-RPC requests only",
	})
}

// HandleMCPServerDelete acknowledges client session teardown requests (no session state to clean).
func HandleMCPServerDelete(ctx context.Context, c *app.RequestContext) {
	c.Status(http.StatusNoContent)
}

func normalizeMCPServerHost(raw string) (string, bool) {
	host := strings.TrimSpace(raw)
	if host == "" {
		return "", false
	}
	lower := strings.ToLower(host)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		host = "http://" + host
	}
	host = strings.TrimRight(host, "/")
	if host == "" || host == "http:" || host == "https:" {
		return "", false
	}
	return host, true
}

// AdminGetMCPServerStatus returns MCP runtime status, endpoint info and all built-in tools.
func AdminGetMCPServerStatus(ctx context.Context, c *app.RequestContext) {
	healthCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	healthErr := appinfra.CheckHealth(healthCtx)
	statusText := "running"
	if healthErr != nil {
		statusText = "degraded"
	}

	serverHost := ""
	serverHostConfigured := false
	if sysStore := bizconf.System(); sysStore != nil {
		st, err := sysStore.GetSettings(ctx)
		if err != nil {
			errJSON(c, http.StatusInternalServerError, err.Error())
			return
		}
		if st != nil {
			serverHost, serverHostConfigured = normalizeMCPServerHost(st.ServerHost)
		}
	}

	tools := mcpServerDispatcher.AllTools()
	okJSON(c, map[string]any{
		"status":                      statusText,
		"server_name":                 mcpserverinfra.ServerName,
		"server_version":              mcpserverinfra.ServerVersion,
		"transport":                   "streamable_http",
		"protocol_version":            mcpserverinfra.ProtocolVersionLatest,
		"supported_protocol_versions": mcpserverinfra.SupportedProtocolVersions,
		"endpoint_path":               "/mcp",
		"server_host":                 serverHost,
		"server_host_configured":      serverHostConfigured,
		"auth_type":                   "bearer",
		"tool_count":                  len(tools),
		"tools":                       tools,
	})
}

func runInProcessRPC(ctx context.Context, body string) (int, map[string]any) {
	var rc app.RequestContext
	rc.Request.Header.SetMethod(http.MethodPost)
	rc.Request.Header.Set("Content-Type", "application/json")
	rc.Request.SetBodyString(body)
	mcpServerDispatcher.ServeHTTP(ctx, &rc)

	resp := map[string]any{}
	_ = json.Unmarshal(rc.Response.Body(), &resp)
	return rc.Response.StatusCode(), resp
}

func rpcResultMap(resp map[string]any) map[string]any {
	if resp == nil {
		return nil
	}
	r, _ := resp["result"].(map[string]any)
	return r
}

// AdminTestMCPServer performs an in-process protocol handshake and tool registration self-check.
// It never executes business tools and uses an isolated ctxcache context.
func AdminTestMCPServer(ctx context.Context, c *app.RequestContext) {
	start := time.Now()
	checkCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	checkCtx = ctxcache.Init(checkCtx)
	if logID, ok := ctx.Value(typesconsts.CtxLogIDKey).(string); ok && logID != "" {
		checkCtx = context.WithValue(checkCtx, typesconsts.CtxLogIDKey, logID)
	}
	ctxcache.Store(checkCtx, typesconsts.OpenapiAuthKeyInCtx, &openapiauthentity.ApiKey{
		AllSpaces: true,
		Scopes:    []string{openapiauthentity.DefaultAPIKeyScope},
		Status:    openapiauthentity.ApiKeyStatusActive,
	})

	var (
		okInit  bool
		okPing  bool
		okTools bool
		errMsg  string
	)
	protocolVersion := mcpserverinfra.ProtocolVersionLatest
	toolCount := 0

	statusInit, respInit := runInProcessRPC(checkCtx, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	if initRes := rpcResultMap(respInit); statusInit == http.StatusOK && initRes != nil {
		okInit = true
		if pv, ok := initRes["protocolVersion"].(string); ok && pv != "" {
			protocolVersion = pv
		}
	} else {
		errMsg = "initialize handshake failed"
	}

	if okInit {
		statusPing, respPing := runInProcessRPC(checkCtx, `{"jsonrpc":"2.0","id":2,"method":"ping","params":{}}`)
		okPing = statusPing == http.StatusOK && rpcResultMap(respPing) != nil && respPing["error"] == nil
		if !okPing && errMsg == "" {
			errMsg = "ping failed"
		}
	}

	if okInit && okPing {
		statusList, respList := runInProcessRPC(checkCtx, `{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{}}`)
		if listRes := rpcResultMap(respList); statusList == http.StatusOK && listRes != nil {
			if arr, ok := listRes["tools"].([]any); ok {
				toolCount = len(arr)
				okTools = toolCount == len(mcpServerDispatcher.AllTools())
			}
		}
		if !okTools && errMsg == "" {
			errMsg = "tools/list registration mismatch"
		}
	}

	healthy := okInit && okPing && okTools
	out := map[string]any{
		"healthy":          healthy,
		"scope":            "in_process_protocol",
		"protocol_version": protocolVersion,
		"tool_count":       toolCount,
		"latency_ms":       time.Since(start).Milliseconds(),
	}
	if !healthy {
		out["error"] = errMsg
	}
	okJSON(c, out)
}
