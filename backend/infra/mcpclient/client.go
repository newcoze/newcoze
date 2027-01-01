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

package mcpclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/newcoze/newcoze/backend/pkg/ssrf"
)

const (
	TransportStreamableHTTP = "streamable_http"
	TransportSSE            = "sse"

	AuthTypeNone    = "none"
	AuthTypeBearer  = "bearer"
	AuthTypeHeaders = "headers"

	DefaultTimeoutMs = 30000
	MinTimeoutMs     = 1000
	MaxTimeoutMs     = 120000

	ProtocolVersion = "2025-06-18"
	ClientName      = "newcoze"
	ClientVersion   = "1.0.0"

	maxResponseBytes = 16 << 20 // 16 MiB
	maxToolPages     = 50
)

type passthroughHeadersCtxKey struct{}

// WithPassthroughHeaders attaches runtime caller headers (e.g. end-user identity) to ctx
// so downstream MCP tool calls can forward allowlisted headers to remote MCP servers.
func WithPassthroughHeaders(ctx context.Context, headers map[string]string) context.Context {
	if len(headers) == 0 {
		return ctx
	}
	copied := make(map[string]string, len(headers))
	for k, v := range headers {
		copied[k] = v
	}
	return context.WithValue(ctx, passthroughHeadersCtxKey{}, copied)
}

var passthroughHeaderBlocklist = map[string]struct{}{
	"authorization":       {},
	"cookie":              {},
	"host":                {},
	"content-length":      {},
	"content-type":        {},
	"connection":          {},
	"keep-alive":          {},
	"transfer-encoding":   {},
	"te":                  {},
	"trailer":             {},
	"upgrade":             {},
	"proxy-authorization": {},
	"proxy-connection":    {},
	"accept-encoding":     {},
}

// FilterAndWithPassthroughHeaders filters sensitive hop-by-hop / transport / MCP protocol headers
// (case-insensitive, plus all "mcp-*" headers) from rawHeaders and attaches the remainder to ctx.
func FilterAndWithPassthroughHeaders(ctx context.Context, rawHeaders map[string]string) context.Context {
	if len(rawHeaders) == 0 {
		return ctx
	}
	filtered := make(map[string]string, len(rawHeaders))
	for k, v := range rawHeaders {
		lk := strings.ToLower(strings.TrimSpace(k))
		if lk == "" {
			continue
		}
		if _, blocked := passthroughHeaderBlocklist[lk]; blocked || strings.HasPrefix(lk, "mcp-") {
			continue
		}
		filtered[k] = v
	}
	return WithPassthroughHeaders(ctx, filtered)
}

// PassthroughHeadersFromContext extracts any runtime passthrough headers attached to ctx.
func PassthroughHeadersFromContext(ctx context.Context) map[string]string {
	if ctx == nil {
		return nil
	}
	h, _ := ctx.Value(passthroughHeadersCtxKey{}).(map[string]string)
	return h
}

// ServerConfig holds the full connection & auth settings required to talk to a remote MCP server.
type ServerConfig struct {
	Endpoint           string            `json:"endpoint"`
	Transport          string            `json:"transport"` // streamable_http | sse
	AuthType           string            `json:"auth_type"` // none | bearer | headers
	BearerToken        string            `json:"bearer_token,omitempty"`
	Headers            map[string]string `json:"headers,omitempty"`
	PassthroughHeaders []string          `json:"passthrough_headers,omitempty"`
	TimeoutMs          int               `json:"timeout_ms,omitempty"`
}

// ToolDefinition describes one MCP tool returned by tools/list.
type ToolDefinition struct {
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	InputSchema  map[string]any `json:"inputSchema"`
	OutputSchema map[string]any `json:"outputSchema,omitempty"`
}

// ServerInfo holds handshake metadata returned by initialize.
type ServerInfo struct {
	Name            string `json:"name"`
	Version         string `json:"version"`
	ProtocolVersion string `json:"protocolVersion"`
}

// ContentBlock represents a content item returned by tools/call.
type ContentBlock struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
	Data     string `json:"data,omitempty"`
	URI      string `json:"uri,omitempty"`
}

// CallToolResult represents the parsed result of a tools/call invocation.
type CallToolResult struct {
	Content           []ContentBlock `json:"content,omitempty"`
	StructuredContent map[string]any `json:"structuredContent,omitempty"`
	IsError           bool           `json:"isError,omitempty"`
	Text              string         `json:"text"`
	LatencyMs         int64          `json:"latency_ms"`
}

// NormalizeAndValidate normalizes defaults and validates ServerConfig.
func NormalizeAndValidate(cfg *ServerConfig, checkSSRF bool) error {
	if cfg == nil {
		return fmt.Errorf("mcp server config is required")
	}
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	if cfg.Endpoint == "" {
		return fmt.Errorf("endpoint is required")
	}
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("endpoint must be a valid http(s) URL")
	}
	if checkSSRF {
		if err := ssrf.ValidateURL(cfg.Endpoint); err != nil {
			return fmt.Errorf("endpoint blocked by SSRF policy: %w", err)
		}
	}
	cfg.Transport = strings.ToLower(strings.TrimSpace(cfg.Transport))
	if cfg.Transport == "" {
		cfg.Transport = TransportStreamableHTTP
	}
	if cfg.Transport != TransportStreamableHTTP && cfg.Transport != TransportSSE {
		return fmt.Errorf("unsupported transport %q (expected %q or %q)", cfg.Transport, TransportStreamableHTTP, TransportSSE)
	}
	cfg.AuthType = strings.ToLower(strings.TrimSpace(cfg.AuthType))
	if cfg.AuthType == "" {
		cfg.AuthType = AuthTypeNone
	}
	switch cfg.AuthType {
	case AuthTypeNone, AuthTypeBearer, AuthTypeHeaders:
	default:
		return fmt.Errorf("unsupported auth_type %q (expected none|bearer|headers)", cfg.AuthType)
	}
	if cfg.TimeoutMs == 0 {
		cfg.TimeoutMs = DefaultTimeoutMs
	}
	if cfg.TimeoutMs < MinTimeoutMs || cfg.TimeoutMs > MaxTimeoutMs {
		return fmt.Errorf("timeout_ms must be in %d..%d", MinTimeoutMs, MaxTimeoutMs)
	}
	// Clean passthrough header names.
	if len(cfg.PassthroughHeaders) > 0 {
		cleaned := make([]string, 0, len(cfg.PassthroughHeaders))
		seen := make(map[string]struct{}, len(cfg.PassthroughHeaders))
		for _, h := range cfg.PassthroughHeaders {
			h = strings.TrimSpace(h)
			if h == "" || isReservedHeader(h) {
				continue
			}
			key := strings.ToLower(h)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			cleaned = append(cleaned, h)
		}
		cfg.PassthroughHeaders = cleaned
	}
	return nil
}

func isReservedHeader(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "host", "content-length", "content-type", "accept", "transfer-encoding", "connection", "mcp-session-id", "mcp-protocol-version":
		return true
	default:
		return false
	}
}

// Client invokes remote MCP servers over Streamable HTTP or legacy HTTP+SSE.
type Client struct {
	httpClient *http.Client
	skipSSRF   bool
	reqSeq     atomic.Int64
}

// NewClient creates an SSRF-protected MCP client suitable for production traffic.
func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Transport: ssrf.NewSafeTransport(nil),
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return fmt.Errorf("stopped after 5 redirects")
				}
				return ssrf.CheckRedirect(req, via)
			},
		},
	}
}

// NewUnsafeClientForTest creates a client without SSRF checks for local httptest unit tests.
func NewUnsafeClientForTest(httpCli *http.Client) *Client {
	if httpCli == nil {
		httpCli = &http.Client{}
	}
	return &Client{
		httpClient: httpCli,
		skipSSRF:   true,
	}
}

func (c *Client) nextID() int64 {
	return c.reqSeq.Add(1)
}

type jsonRPCRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      *int64 `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

// ListTools handshakes with the MCP server and fetches all available tool definitions.
func (c *Client) ListTools(ctx context.Context, cfg ServerConfig, extraHeaders map[string]string) (*ServerInfo, []ToolDefinition, error) {
	if err := NormalizeAndValidate(&cfg, !c.skipSSRF); err != nil {
		return nil, nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutMs)*time.Millisecond)
	defer cancel()

	sess, err := c.openSession(reqCtx, cfg, extraHeaders)
	if err != nil {
		return nil, nil, err
	}
	defer sess.Close()

	var allTools []ToolDefinition
	cursor := ""
	for page := 0; page < maxToolPages; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := sess.Call(reqCtx, "tools/list", params)
		if err != nil {
			return nil, nil, fmt.Errorf("tools/list failed: %w", err)
		}
		var pageRes struct {
			Tools      []ToolDefinition `json:"tools"`
			NextCursor string           `json:"nextCursor"`
		}
		if err := json.Unmarshal(raw, &pageRes); err != nil {
			return nil, nil, fmt.Errorf("decode tools/list response: %w", err)
		}
		for _, t := range pageRes.Tools {
			t.Name = strings.TrimSpace(t.Name)
			if t.Name == "" {
				continue
			}
			if t.InputSchema == nil {
				t.InputSchema = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			allTools = append(allTools, t)
		}
		if pageRes.NextCursor == "" {
			break
		}
		cursor = pageRes.NextCursor
	}
	return sess.ServerInfo(), allTools, nil
}

// CallTool handshakes with the MCP server and invokes a single tool.
func (c *Client) CallTool(ctx context.Context, cfg ServerConfig, toolName string, arguments map[string]any, extraHeaders map[string]string) (*CallToolResult, error) {
	if err := NormalizeAndValidate(&cfg, !c.skipSSRF); err != nil {
		return nil, err
	}
	toolName = strings.TrimSpace(toolName)
	if toolName == "" {
		return nil, fmt.Errorf("tool_name is required")
	}
	if arguments == nil {
		arguments = map[string]any{}
	}

	reqCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutMs)*time.Millisecond)
	defer cancel()

	start := time.Now()
	sess, err := c.openSession(reqCtx, cfg, extraHeaders)
	if err != nil {
		return nil, err
	}
	defer sess.Close()

	raw, err := sess.Call(reqCtx, "tools/call", map[string]any{
		"name":      toolName,
		"arguments": arguments,
	})
	if err != nil {
		return nil, fmt.Errorf("tools/call %q failed: %w", toolName, err)
	}

	var result CallToolResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("decode tools/call response: %w", err)
	}
	result.LatencyMs = time.Since(start).Milliseconds()
	result.Text = extractResultText(&result)
	return &result, nil
}

func extractResultText(res *CallToolResult) string {
	if res == nil {
		return ""
	}
	var parts []string
	for _, blk := range res.Content {
		if blk.Text != "" {
			parts = append(parts, blk.Text)
		} else if blk.URI != "" {
			parts = append(parts, blk.URI)
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, "\n")
	}
	if len(res.StructuredContent) > 0 {
		if b, err := json.Marshal(res.StructuredContent); err == nil {
			return string(b)
		}
	}
	return ""
}

type mcpSession interface {
	ServerInfo() *ServerInfo
	Call(ctx context.Context, method string, params any) (json.RawMessage, error)
	Close()
}

func (c *Client) openSession(ctx context.Context, cfg ServerConfig, extraHeaders map[string]string) (mcpSession, error) {
	headers := buildAuthHeaders(cfg, extraHeaders)
	if cfg.Transport == TransportSSE {
		return c.openSSESession(ctx, cfg, headers)
	}
	return c.openStreamableHTTPSession(ctx, cfg, headers)
}

func buildAuthHeaders(cfg ServerConfig, extraHeaders map[string]string) http.Header {
	h := make(http.Header)
	switch cfg.AuthType {
	case AuthTypeBearer:
		if tok := strings.TrimSpace(cfg.BearerToken); tok != "" {
			h.Set("Authorization", "Bearer "+tok)
		}
	case AuthTypeHeaders:
		for k, v := range cfg.Headers {
			k = strings.TrimSpace(k)
			if k == "" || isReservedHeader(k) {
				continue
			}
			h.Set(k, v)
		}
	}
	if len(extraHeaders) > 0 && len(cfg.PassthroughHeaders) > 0 {
		allow := make(map[string]struct{}, len(cfg.PassthroughHeaders))
		for _, name := range cfg.PassthroughHeaders {
			allow[strings.ToLower(strings.TrimSpace(name))] = struct{}{}
		}
		for k, v := range extraHeaders {
			lk := strings.ToLower(strings.TrimSpace(k))
			if _, ok := allow[lk]; ok && !isReservedHeader(k) && strings.TrimSpace(v) != "" {
				h.Set(k, v)
			}
		}
	}
	return h
}

func copyHeaders(dst, src http.Header) {
	for k, vals := range src {
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}

func initializeParams() map[string]any {
	return map[string]any{
		"protocolVersion": ProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo": map[string]any{
			"name":    ClientName,
			"version": ClientVersion,
		},
	}
}

func parseInitializeResult(raw json.RawMessage) *ServerInfo {
	var parsed struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	_ = json.Unmarshal(raw, &parsed)
	return &ServerInfo{
		Name:            parsed.ServerInfo.Name,
		Version:         parsed.ServerInfo.Version,
		ProtocolVersion: parsed.ProtocolVersion,
	}
}

// ---------------- Streamable HTTP Transport ----------------

type streamableHTTPSession struct {
	client          *Client
	endpoint        string
	headers         http.Header
	sessionID       string
	protocolVersion string
	serverInfo      *ServerInfo
}

func (c *Client) openStreamableHTTPSession(ctx context.Context, cfg ServerConfig, headers http.Header) (*streamableHTTPSession, error) {
	sess := &streamableHTTPSession{
		client:          c,
		endpoint:        cfg.Endpoint,
		headers:         headers,
		protocolVersion: ProtocolVersion,
	}
	raw, err := sess.Call(ctx, "initialize", initializeParams())
	if err != nil {
		return nil, fmt.Errorf("mcp initialize failed: %w", err)
	}
	sess.serverInfo = parseInitializeResult(raw)
	if sess.serverInfo.ProtocolVersion != "" {
		sess.protocolVersion = sess.serverInfo.ProtocolVersion
	}
	// Best-effort initialized notification per MCP spec.
	_ = sess.notify(ctx, "notifications/initialized", map[string]any{})
	return sess, nil
}

func (s *streamableHTTPSession) ServerInfo() *ServerInfo { return s.serverInfo }

func (s *streamableHTTPSession) Close() {
	if s.sessionID == "" {
		return
	}
	closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(closeCtx, http.MethodDelete, s.endpoint, nil)
	if err != nil {
		return
	}
	copyHeaders(req.Header, s.headers)
	req.Header.Set("Mcp-Session-Id", s.sessionID)
	req.Header.Set("MCP-Protocol-Version", s.protocolVersion)
	resp, err := s.client.httpClient.Do(req)
	if err == nil && resp != nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}
}

func (s *streamableHTTPSession) notify(ctx context.Context, method string, params any) error {
	payload, err := json.Marshal(jsonRPCRequest{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	copyHeaders(req.Header, s.headers)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", s.protocolVersion)
	if s.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", s.sessionID)
	}
	resp, err := s.client.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}

func (s *streamableHTTPSession) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := s.client.nextID()
	payload, err := json.Marshal(jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      &id,
		Method:  method,
		Params:  params,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	copyHeaders(req.Header, s.headers)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", s.protocolVersion)
	if s.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", s.sessionID)
	}

	resp, err := s.client.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if sid := strings.TrimSpace(resp.Header.Get("Mcp-Session-Id")); sid != "" {
		s.sessionID = sid
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/event-stream") {
		return readJSONRPCFromSSE(resp.Body, id)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	return unwrapJSONRPCResponse(body, id)
}

func unwrapJSONRPCResponse(body []byte, expectedID int64) (json.RawMessage, error) {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return nil, fmt.Errorf("empty JSON-RPC response")
	}
	// Support both single object and JSON-RPC batch response array.
	if body[0] == '[' {
		var batch []jsonRPCResponse
		if err := json.Unmarshal(body, &batch); err != nil {
			return nil, fmt.Errorf("decode JSON-RPC batch: %w", err)
		}
		for _, item := range batch {
			if matchesID(item.ID, expectedID) {
				if item.Error != nil {
					return nil, fmt.Errorf("JSON-RPC error %d: %s", item.Error.Code, item.Error.Message)
				}
				return item.Result, nil
			}
		}
		return nil, fmt.Errorf("matching JSON-RPC id %d not found in batch", expectedID)
	}
	var rpc jsonRPCResponse
	if err := json.Unmarshal(body, &rpc); err != nil {
		return nil, fmt.Errorf("decode JSON-RPC response: %w", err)
	}
	if rpc.Error != nil {
		return nil, fmt.Errorf("JSON-RPC error %d: %s", rpc.Error.Code, rpc.Error.Message)
	}
	return rpc.Result, nil
}

func matchesID(raw json.RawMessage, expected int64) bool {
	if len(raw) == 0 {
		return false
	}
	var num int64
	if err := json.Unmarshal(raw, &num); err == nil {
		return num == expected
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		return str == fmt.Sprintf("%d", expected)
	}
	return false
}

// readJSONRPCFromSSE parses a Streamable HTTP text/event-stream response and returns
// the result payload matching expectedID.
func readJSONRPCFromSSE(r io.Reader, expectedID int64) (json.RawMessage, error) {
	scanner := bufio.NewScanner(io.LimitReader(r, maxResponseBytes))
	scanner.Buffer(make([]byte, 0, 64*1024), maxResponseBytes)

	var dataLines []string
	flush := func() (json.RawMessage, bool, error) {
		if len(dataLines) == 0 {
			return nil, false, nil
		}
		payload := strings.TrimSpace(strings.Join(dataLines, "\n"))
		dataLines = nil
		if payload == "" {
			return nil, false, nil
		}
		var rpc jsonRPCResponse
		if err := json.Unmarshal([]byte(payload), &rpc); err != nil {
			return nil, false, nil
		}
		if !matchesID(rpc.ID, expectedID) {
			return nil, false, nil
		}
		if rpc.Error != nil {
			return nil, true, fmt.Errorf("JSON-RPC error %d: %s", rpc.Error.Code, rpc.Error.Message)
		}
		return rpc.Result, true, nil
	}

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			res, matched, err := flush()
			if matched {
				return res, err
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if res, matched, err := flush(); matched {
		return res, err
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read SSE stream: %w", err)
	}
	return nil, fmt.Errorf("SSE stream closed before receiving JSON-RPC response id=%d", expectedID)
}

// ---------------- Legacy HTTP + SSE Transport ----------------

type sseEvent struct {
	Event string
	Data  string
}

type sseSession struct {
	client          *Client
	messageEndpoint string
	headers         http.Header
	serverInfo      *ServerInfo

	cancel  context.CancelFunc
	events  chan sseEvent
	readErr chan error
}

func (c *Client) openSSESession(ctx context.Context, cfg ServerConfig, headers http.Header) (*sseSession, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(streamCtx, http.MethodGet, cfg.Endpoint, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	copyHeaders(req.Header, headers)
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Cache-Control", "no-cache")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("connect SSE endpoint failed: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		cancel()
		return nil, fmt.Errorf("SSE endpoint HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	sess := &sseSession{
		client:  c,
		headers: headers,
		cancel:  cancel,
		events:  make(chan sseEvent, 32),
		readErr: make(chan error, 1),
	}

	go func() {
		defer resp.Body.Close()
		defer close(sess.events)
		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), maxResponseBytes)
		var eventName string
		var dataLines []string
		emit := func() {
			if len(dataLines) == 0 && eventName == "" {
				return
			}
			ev := sseEvent{
				Event: eventName,
				Data:  strings.Join(dataLines, "\n"),
			}
			eventName = ""
			dataLines = nil
			select {
			case sess.events <- ev:
			case <-streamCtx.Done():
			}
		}
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				emit()
				continue
			}
			if strings.HasPrefix(line, ":") {
				continue
			}
			if strings.HasPrefix(line, "event:") {
				eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			} else if strings.HasPrefix(line, "data:") {
				dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			}
		}
		emit()
		if err := scanner.Err(); err != nil && !errors.Is(err, context.Canceled) {
			sess.readErr <- err
		}
	}()

	// Wait for initial `event: endpoint` from legacy SSE MCP server.
	var msgPath string
	for {
		select {
		case <-ctx.Done():
			sess.Close()
			return nil, fmt.Errorf("timeout waiting for SSE endpoint event: %w", ctx.Err())
		case err := <-sess.readErr:
			sess.Close()
			return nil, fmt.Errorf("SSE stream error before endpoint event: %w", err)
		case ev, ok := <-sess.events:
			if !ok {
				sess.Close()
				return nil, fmt.Errorf("SSE stream closed before endpoint event")
			}
			if ev.Event == "endpoint" && strings.TrimSpace(ev.Data) != "" {
				msgPath = strings.TrimSpace(ev.Data)
			}
		}
		if msgPath != "" {
			break
		}
	}

	baseURL, err := url.Parse(cfg.Endpoint)
	if err != nil {
		sess.Close()
		return nil, err
	}
	relURL, err := url.Parse(msgPath)
	if err != nil {
		sess.Close()
		return nil, fmt.Errorf("invalid SSE message endpoint %q: %w", msgPath, err)
	}
	resolved := baseURL.ResolveReference(relURL).String()
	if !c.skipSSRF {
		if err := ssrf.ValidateURL(resolved); err != nil {
			sess.Close()
			return nil, fmt.Errorf("SSE message endpoint blocked by SSRF policy: %w", err)
		}
	}
	sess.messageEndpoint = resolved

	raw, err := sess.Call(ctx, "initialize", initializeParams())
	if err != nil {
		sess.Close()
		return nil, fmt.Errorf("mcp initialize failed: %w", err)
	}
	sess.serverInfo = parseInitializeResult(raw)
	_ = sess.post(ctx, jsonRPCRequest{
		JSONRPC: "2.0",
		Method:  "notifications/initialized",
		Params:  map[string]any{},
	})
	return sess, nil
}

func (s *sseSession) ServerInfo() *ServerInfo { return s.serverInfo }

func (s *sseSession) Close() {
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *sseSession) post(ctx context.Context, msg jsonRPCRequest) error {
	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.messageEndpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	copyHeaders(req.Header, s.headers)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("SSE POST HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}

func (s *sseSession) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := s.client.nextID()
	if err := s.post(ctx, jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      &id,
		Method:  method,
		Params:  params,
	}); err != nil {
		return nil, err
	}

	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("timeout waiting for SSE response id=%d: %w", id, ctx.Err())
		case err := <-s.readErr:
			return nil, fmt.Errorf("SSE stream error: %w", err)
		case ev, ok := <-s.events:
			if !ok {
				return nil, fmt.Errorf("SSE stream closed before response id=%d", id)
			}
			if ev.Event != "" && ev.Event != "message" {
				continue
			}
			var rpc jsonRPCResponse
			if err := json.Unmarshal([]byte(ev.Data), &rpc); err != nil {
				continue
			}
			if !matchesID(rpc.ID, id) {
				continue
			}
			if rpc.Error != nil {
				return nil, fmt.Errorf("JSON-RPC error %d: %s", rpc.Error.Code, rpc.Error.Message)
			}
			return rpc.Result, nil
		}
	}
}
