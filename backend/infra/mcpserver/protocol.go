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

// Package mcpserver implements a lightweight, stateless Streamable HTTP MCP server
// (JSON-RPC 2.0 over POST /mcp). Tool implementations are registered by callers so
// this package never depends on application services.
package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	openapiauthentity "github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/types/consts"
)

const (
	ProtocolVersionLatest = "2025-06-18"
	ProtocolVersionLegacy = "2025-03-26"
	ServerName            = "newcoze-mcp"
	ServerVersion         = "1.0.0"
)

var SupportedProtocolVersions = []string{ProtocolVersionLatest, ProtocolVersionLegacy}

const (
	CodeParseError     = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
)

// ToolHandler executes one tool call with strictly-typed arguments and returns a JSON-serializable payload.
// Handlers must return *InvalidParamsError (or wrap it) for argument validation failures and
// *ToolError for expected business/execution failures that carry a structured payload.
type ToolHandler func(ctx context.Context, arguments map[string]any) (any, error)

// Tool describes one registered MCP tool.
type Tool struct {
	Name          string
	Description   string
	Category      string
	RequiredScope string
	InputSchema   map[string]any
	Handler       ToolHandler
}

// ToolInfo is the metadata exposed to the admin console.
type ToolInfo struct {
	Name          string         `json:"name"`
	Category      string         `json:"category"`
	Description   string         `json:"description"`
	RequiredScope string         `json:"required_scope"`
	InputSchema   map[string]any `json:"input_schema"`
}

// ToolError represents a tool execution failure whose structured payload is returned to the MCP client.
type ToolError struct {
	Payload any
	Message string
}

func (e *ToolError) Error() string {
	if e != nil && e.Message != "" {
		return e.Message
	}
	return "tool execution failed"
}

type TextContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type CallToolResult struct {
	Content []TextContent `json:"content"`
	IsError bool          `json:"isError"`
}

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

// Dispatcher routes JSON-RPC requests to built-in MCP tools. Safe for concurrent use.
type Dispatcher struct {
	tools  []Tool
	byName map[string]Tool
}

func NewDispatcher(tools []Tool) *Dispatcher {
	copied := make([]Tool, 0, len(tools))
	byName := make(map[string]Tool, len(tools))
	for _, t := range tools {
		if t.Name == "" || t.Handler == nil {
			continue
		}
		if t.InputSchema == nil {
			t.InputSchema = map[string]any{"type": "object"}
		}
		copied = append(copied, t)
		byName[t.Name] = t
	}
	return &Dispatcher{tools: copied, byName: byName}
}

// AllTools returns all registered tools regardless of caller scope (admin metadata display).
func (d *Dispatcher) AllTools() []ToolInfo {
	out := make([]ToolInfo, 0, len(d.tools))
	for _, t := range d.tools {
		out = append(out, ToolInfo{
			Name:          t.Name,
			Category:      t.Category,
			Description:   t.Description,
			RequiredScope: t.RequiredScope,
			InputSchema:   t.InputSchema,
		})
	}
	return out
}

// VisibleTools returns tools whose required scope is held by the API key in ctx.
func (d *Dispatcher) VisibleTools(ctx context.Context) []Tool {
	apiKey, _ := ctxcache.Get[*openapiauthentity.ApiKey](ctx, consts.OpenapiAuthKeyInCtx)
	out := make([]Tool, 0, len(d.tools))
	for _, t := range d.tools {
		if apiKey != nil && apiKey.HasScope(t.RequiredScope) {
			out = append(out, t)
		}
	}
	return out
}

func IsSupportedProtocolVersion(v string) bool {
	for _, supported := range SupportedProtocolVersions {
		if v == supported {
			return true
		}
	}
	return false
}

// LogIDFromContext extracts the request log ID propagated by the global log middleware.
func LogIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(consts.CtxLogIDKey).(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// MarshalCompact serializes v as single-line compact JSON without HTML-escaping UTF-8 text.
func MarshalCompact(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// ServeHTTP handles a single stateless Streamable HTTP request (POST /mcp).
func (d *Dispatcher) ServeHTTP(ctx context.Context, c *app.RequestContext) {
	if logID := logIDForResponse(ctx, c); logID != "" {
		c.Response.Header.Set("X-Log-ID", logID)
	}

	if ver := strings.TrimSpace(c.Request.Header.Get("MCP-Protocol-Version")); ver != "" && !IsSupportedProtocolVersion(ver) {
		writeJSONRPCError(c, http.StatusBadRequest, nil, CodeInvalidRequest, "unsupported MCP-Protocol-Version: "+ver)
		return
	}

	body := bytes.TrimSpace(c.Request.Body())
	if len(body) == 0 {
		writeJSONRPCError(c, http.StatusOK, nil, CodeParseError, "Parse error")
		return
	}
	if body[0] == '[' {
		writeJSONRPCError(c, http.StatusOK, nil, CodeInvalidRequest, "Invalid Request: JSON-RPC batch is not supported")
		return
	}

	var req jsonRPCRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSONRPCError(c, http.StatusOK, nil, CodeParseError, "Parse error")
		return
	}

	isNotification := len(req.ID) == 0
	if req.JSONRPC != "2.0" || req.Method == "" {
		if isNotification {
			writeNotificationAccepted(c)
			return
		}
		writeJSONRPCError(c, http.StatusOK, req.ID, CodeInvalidRequest, "Invalid Request")
		return
	}
	if isNotification {
		writeNotificationAccepted(c)
		return
	}

	switch req.Method {
	case "initialize":
		protocolVersion := ProtocolVersionLatest
		var initParams struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 && json.Unmarshal(req.Params, &initParams) == nil {
			if IsSupportedProtocolVersion(initParams.ProtocolVersion) {
				protocolVersion = initParams.ProtocolVersion
			}
		}
		writeJSONRPCResult(c, req.ID, map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities": map[string]any{
				"tools": map[string]any{"listChanged": false},
			},
			"serverInfo": map[string]any{
				"name":    ServerName,
				"version": ServerVersion,
			},
		})
	case "ping":
		writeJSONRPCResult(c, req.ID, map[string]any{})
	case "tools/list":
		visible := d.VisibleTools(ctx)
		type listedTool struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"inputSchema"`
		}
		items := make([]listedTool, 0, len(visible))
		for _, t := range visible {
			items = append(items, listedTool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema})
		}
		writeJSONRPCResult(c, req.ID, map[string]any{"tools": items})
	case "tools/call":
		d.handleToolCall(ctx, c, req.ID, req.Params)
	default:
		writeJSONRPCError(c, http.StatusOK, req.ID, CodeMethodNotFound, "Method not found: "+req.Method)
	}
}

func (d *Dispatcher) handleToolCall(ctx context.Context, c *app.RequestContext, id json.RawMessage, rawParams json.RawMessage) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if len(rawParams) == 0 || json.Unmarshal(rawParams, &params) != nil || strings.TrimSpace(params.Name) == "" {
		writeJSONRPCError(c, http.StatusOK, id, CodeInvalidParams, "Invalid params: tool name is required")
		return
	}

	tool, ok := d.byName[params.Name]
	if !ok {
		writeJSONRPCResult(c, id, errorTextResult("unknown tool: "+params.Name))
		return
	}
	apiKey, _ := ctxcache.Get[*openapiauthentity.ApiKey](ctx, consts.OpenapiAuthKeyInCtx)
	if apiKey == nil || !apiKey.HasScope(tool.RequiredScope) {
		writeJSONRPCResult(c, id, errorTextResult("insufficient API key scope: "+tool.RequiredScope))
		return
	}

	args, err := parseToolArguments(params.Arguments)
	if err != nil {
		writeToolErrorResult(c, id, err)
		return
	}
	out, err := tool.Handler(ctx, args)
	if err != nil {
		writeToolErrorResult(c, id, err)
		return
	}
	data, mErr := MarshalCompact(out)
	if mErr != nil {
		writeJSONRPCResult(c, id, errorTextResult("failed to encode tool result: "+mErr.Error()))
		return
	}
	writeJSONRPCResult(c, id, CallToolResult{
		Content: []TextContent{{Type: "text", Text: string(data)}},
		IsError: false,
	})
}

func writeToolErrorResult(c *app.RequestContext, id json.RawMessage, err error) {
	var invalidErr *InvalidParamsError
	if errors.As(err, &invalidErr) {
		payload := map[string]any{
			"error_code": "INVALID_PARAMS",
			"error_msg":  invalidErr.Message(),
		}
		if data, mErr := MarshalCompact(payload); mErr == nil {
			writeJSONRPCResult(c, id, CallToolResult{Content: []TextContent{{Type: "text", Text: string(data)}}, IsError: true})
			return
		}
	}
	var toolErr *ToolError
	if errors.As(err, &toolErr) && toolErr.Payload != nil {
		if data, mErr := MarshalCompact(toolErr.Payload); mErr == nil {
			writeJSONRPCResult(c, id, CallToolResult{Content: []TextContent{{Type: "text", Text: string(data)}}, IsError: true})
			return
		}
	}
	writeJSONRPCResult(c, id, errorTextResult(err.Error()))
}

func errorTextResult(msg string) CallToolResult {
	return CallToolResult{Content: []TextContent{{Type: "text", Text: msg}}, IsError: true}
}

func parseToolArguments(raw json.RawMessage) (map[string]any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return map[string]any{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var args map[string]any
	if err := dec.Decode(&args); err != nil || args == nil {
		return nil, NewInvalidParamsError("arguments must be a JSON object")
	}
	return args, nil
}

func logIDForResponse(ctx context.Context, c *app.RequestContext) string {
	if logID := LogIDFromContext(ctx); logID != "" {
		return logID
	}
	if c != nil {
		return strings.TrimSpace(string(c.Response.Header.Peek("X-Log-ID")))
	}
	return ""
}

func writeNotificationAccepted(c *app.RequestContext) {
	c.Header("Content-Type", "application/json")
	c.Status(http.StatusAccepted)
}

func writeJSONRPCResult(c *app.RequestContext, id json.RawMessage, result any) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	data, err := MarshalCompact(jsonRPCResponse{JSONRPC: "2.0", ID: id, Result: result})
	if err != nil {
		writeJSONRPCError(c, http.StatusInternalServerError, id, CodeInvalidRequest, "internal encoding error")
		return
	}
	c.Data(http.StatusOK, "application/json", data)
}

func writeJSONRPCError(c *app.RequestContext, httpStatus int, id json.RawMessage, code int, message string) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	data, _ := MarshalCompact(jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &jsonRPCError{Code: code, Message: message},
	})
	c.Data(httpStatus, "application/json", data)
}
