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

package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	openapiauthentity "github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/types/consts"
)

func testContext(scopes ...string) context.Context {
	ctx := ctxcache.Init(context.Background())
	ctx = context.WithValue(ctx, consts.CtxLogIDKey, "lg-mcp-unit-1")
	ctxcache.Store(ctx, consts.OpenapiAuthKeyInCtx, &openapiauthentity.ApiKey{
		Scopes: scopes,
		Status: openapiauthentity.ApiKeyStatusActive,
	})
	return ctx
}

func runRaw(ctx context.Context, d *Dispatcher, body string, headers map[string]string) (int, []byte, http.Header) {
	var rc app.RequestContext
	rc.Request.Header.SetMethod(http.MethodPost)
	rc.Request.Header.Set("Content-Type", "application/json")
	rc.Request.SetBodyString(body)
	for k, v := range headers {
		rc.Request.Header.Set(k, v)
	}
	d.ServeHTTP(ctx, &rc)
	outHeader := http.Header{}
	// Collect response headers via VisitAll.
	rc.Response.Header.VisitAll(func(key, value []byte) {
		outHeader.Set(string(key), string(value))
	})
	return rc.Response.StatusCode(), rc.Response.Body(), outHeader
}

func rpcResult(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var envelope map[string]any
	require.NoError(t, json.Unmarshal(body, &envelope))
	return envelope
}

func resultPayload(t *testing.T, body []byte) map[string]any {
	t.Helper()
	env := rpcResult(t, body)
	require.Nil(t, env["error"], "unexpected jsonrpc error: %v", env["error"])
	res, ok := env["result"].(map[string]any)
	require.True(t, ok, "result missing: %v", env)
	return res
}

func callToolResult(t *testing.T, body []byte) (CallToolResult, map[string]any) {
	t.Helper()
	res := resultPayload(t, body)
	var ctr CallToolResult
	raw, err := json.Marshal(res)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &ctr))
	require.NotEmpty(t, ctr.Content)
	var parsed map[string]any
	_ = json.Unmarshal([]byte(ctr.Content[0].Text), &parsed)
	return ctr, parsed
}

func sampleTools(called *map[string]int) []Tool {
	return []Tool{
		{
			Name: "wf_read", Category: "workflow", RequiredScope: "workflows:read", Description: "read",
			InputSchema: map[string]any{"type": "object"},
			Handler: func(ctx context.Context, args map[string]any) (any, error) {
				(*called)["wf_read"]++
				if s, ok := args["fail"].(string); ok && s != "" {
					if s == "invalid" {
						return nil, NewInvalidParamsError("参数 top_k 类型错误\n应为 integer")
					}
					return nil, errors.New(s)
				}
				_, hasArgs := args["_missing"]
				return map[string]any{"ok": true, "args_was_non_nil": args != nil, "has_missing": hasArgs}, nil
			},
		},
		{
			Name: "kb_retrieve", Category: "knowledge", RequiredScope: "datasets:retrieve", Description: "kb",
			InputSchema: map[string]any{"type": "object"},
			Handler: func(ctx context.Context, args map[string]any) (any, error) {
				(*called)["kb_retrieve"]++
				return map[string]any{"records": []any{}}, nil
			},
		},
	}
}

func TestInitializeVersionNegotiationAndLogID(t *testing.T) {
	d := NewDispatcher(nil)
	ctx := testContext("workflows:read")

	st, body, hdr := runRaw(ctx, d, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`, nil)
	require.Equal(t, http.StatusOK, st)
	res := resultPayload(t, body)
	assert.Equal(t, "2025-03-26", res["protocolVersion"])
	assert.Equal(t, "lg-mcp-unit-1", hdr.Get("X-Log-ID"))
	caps := res["capabilities"].(map[string]any)
	toolsCap := caps["tools"].(map[string]any)
	assert.Equal(t, false, toolsCap["listChanged"])

	_, body, _ = runRaw(ctx, d, `{"jsonrpc":"2.0","id":"abc","method":"initialize","params":{"protocolVersion":"2099-01-01"}}`, nil)
	assert.Equal(t, "2025-06-18", resultPayload(t, body)["protocolVersion"])

	_, body, _ = runRaw(ctx, d, `{"jsonrpc":"2.0","id":3,"method":"ping","params":{}}`, nil)
	assert.NotNil(t, resultPayload(t, body))

	st, _, _ = runRaw(ctx, d, `{"jsonrpc":"2.0","id":4,"method":"ping"}`, map[string]string{"MCP-Protocol-Version": "1999-01-01"})
	assert.Equal(t, http.StatusBadRequest, st)

	st, _, _ = runRaw(ctx, d, `{"jsonrpc":"2.0","id":4,"method":"ping"}`, map[string]string{"MCP-Protocol-Version": "2025-06-18"})
	assert.Equal(t, http.StatusOK, st)
}

func TestNotificationsBatchAndProtocolErrors(t *testing.T) {
	d := NewDispatcher(nil)
	ctx := testContext("workflows:read")

	for _, body := range []string{
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`,
		`{"jsonrpc":"2.0","method":"notifications/progress"}`,
		`{"jsonrpc":"2.0","method":"anything/unknown_notification"}`,
	} {
		st, respBody, _ := runRaw(ctx, d, body, nil)
		assert.Equal(t, http.StatusAccepted, st, body)
		assert.Empty(t, string(respBody), "notification must return empty body")
	}

	st, body, _ := runRaw(ctx, d, `[{"jsonrpc":"2.0","id":1,"method":"ping"}]`, nil)
	assert.Equal(t, http.StatusOK, st)
	env := rpcResult(t, body)
	assert.EqualValues(t, CodeInvalidRequest, env["error"].(map[string]any)["code"])

	_, body, _ = runRaw(ctx, d, `{broken`, nil)
	assert.EqualValues(t, CodeParseError, rpcResult(t, body)["error"].(map[string]any)["code"])

	_, body, _ = runRaw(ctx, d, `{"id":5,"method":"ping"}`, nil)
	assert.EqualValues(t, CodeInvalidRequest, rpcResult(t, body)["error"].(map[string]any)["code"])

	_, body, _ = runRaw(ctx, d, `{"jsonrpc":"2.0","id":6,"method":"missing/method"}`, nil)
	assert.EqualValues(t, CodeMethodNotFound, rpcResult(t, body)["error"].(map[string]any)["code"])
}

func TestScopeFilteringAndToolCallErrorContracts(t *testing.T) {
	called := map[string]int{}
	d := NewDispatcher(sampleTools(&called))
	readCtx := testContext("workflows:read")

	_, body, _ := runRaw(readCtx, d, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`, nil)
	tools := resultPayload(t, body)["tools"].([]any)
	require.Len(t, tools, 1)
	assert.Equal(t, "wf_read", tools[0].(map[string]any)["name"])

	// arguments omitted -> treated as empty object
	_, body, _ = runRaw(readCtx, d, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"wf_read"}}`, nil)
	ctr, parsed := callToolResult(t, body)
	assert.False(t, ctr.IsError)
	assert.Equal(t, true, parsed["args_was_non_nil"])

	// insufficient scope blocked before handler
	_, body, _ = runRaw(readCtx, d, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"kb_retrieve","arguments":{}}}`, nil)
	ctr, _ = callToolResult(t, body)
	assert.True(t, ctr.IsError)
	assert.Equal(t, 0, called["kb_retrieve"])

	// anonymous context sees no tools
	_, body, _ = runRaw(context.Background(), d, `{"jsonrpc":"2.0","id":4,"method":"tools/list"}`, nil)
	assert.Empty(t, resultPayload(t, body)["tools"])

	// invalid params -> single-line compact JSON, no raw input_value leakage
	_, body, _ = runRaw(readCtx, d, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"wf_read","arguments":{"fail":"invalid"}}}`, nil)
	ctr, parsed = callToolResult(t, body)
	assert.True(t, ctr.IsError)
	assert.NotContains(t, ctr.Content[0].Text, "\n")
	assert.NotContains(t, ctr.Content[0].Text, "input_value")
	assert.NotContains(t, ctr.Content[0].Text, "pydantic")
	assert.Equal(t, "INVALID_PARAMS", parsed["error_code"])
	assert.Contains(t, parsed["error_msg"], "top_k")

	// arbitrary runtime error must NOT become INVALID_PARAMS
	_, body, _ = runRaw(readCtx, d, `{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"wf_read","arguments":{"fail":"internal sdk decode failure"}}}`, nil)
	ctr, _ = callToolResult(t, body)
	assert.True(t, ctr.IsError)
	assert.Contains(t, ctr.Content[0].Text, "internal sdk decode failure")
	assert.NotContains(t, ctr.Content[0].Text, "INVALID_PARAMS")

	// non-object arguments rejected
	_, body, _ = runRaw(readCtx, d, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"wf_read","arguments":123}}`, nil)
	ctr, parsed = callToolResult(t, body)
	assert.True(t, ctr.IsError)
	assert.Equal(t, "INVALID_PARAMS", parsed["error_code"])

	// unknown tool
	_, body, _ = runRaw(readCtx, d, `{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"nope"}}`, nil)
	ctr, _ = callToolResult(t, body)
	assert.True(t, ctr.IsError)
}

func TestStrictArgumentValidator(t *testing.T) {
	args := map[string]any{
		"int_ok":   json.Number("10"),
		"float":    json.Number("5.5"),
		"num_str":  "10",
		"bool_str": "true",
		"obj_str":  "not-a-dict",
		"truthy":   true,
	}

	n, err := OptionalInt(args, "int_ok", 1)
	require.NoError(t, err)
	assert.EqualValues(t, 10, n)

	for _, field := range []string{"float", "num_str", "truthy"} {
		_, err := OptionalInt(args, field, 1)
		var invalid *InvalidParamsError
		require.True(t, errors.As(err, &invalid), field)
		assert.True(t, strings.Contains(invalid.Message(), field))
	}

	_, err = OptionalBool(args, "bool_str", false)
	require.Error(t, err)
	_, err = OptionalObject(args, "obj_str")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "obj_str")

	_, err = RequiredString(args, "missing")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing")
}
