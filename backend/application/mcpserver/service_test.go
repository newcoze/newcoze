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
	"io"
	"net/http"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appknowledge "github.com/newcoze/newcoze/backend/application/knowledge"
	appworkflow "github.com/newcoze/newcoze/backend/application/workflow"
	openapiauthentity "github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	vo "github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/infra/mcpclient"
	mcpserverinfra "github.com/newcoze/newcoze/backend/infra/mcpserver"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/types/consts"
)

func fullScopeCtx() context.Context {
	ctx := ctxcache.Init(context.Background())
	ctx = context.WithValue(ctx, consts.CtxLogIDKey, "lg-tool-test")
	ctxcache.Store(ctx, consts.OpenapiAuthKeyInCtx, &openapiauthentity.ApiKey{
		AllSpaces: true,
		Scopes:    []string{openapiauthentity.DefaultAPIKeyScope},
		Status:    openapiauthentity.ApiKeyStatusActive,
	})
	return ctx
}

func invokeTool(ctx context.Context, name string, argsJSON string) (mcpserverinfra.CallToolResult, map[string]any) {
	d := mcpserverinfra.NewDispatcher(BuiltInTools())
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `"`
	if argsJSON != "" {
		body += `,"arguments":` + argsJSON
	}
	body += `}}`
	var rc app.RequestContext
	rc.Request.Header.SetMethod(http.MethodPost)
	rc.Request.Header.Set("Content-Type", "application/json")
	rc.Request.SetBodyString(body)
	d.ServeHTTP(ctx, &rc)

	var envelope struct {
		Result mcpserverinfra.CallToolResult `json:"result"`
	}
	_ = json.Unmarshal(rc.Response.Body(), &envelope)
	ctr := envelope.Result
	parsed := map[string]any{}
	if len(ctr.Content) > 0 {
		_ = json.Unmarshal([]byte(ctr.Content[0].Text), &parsed)
	}
	return ctr, parsed
}

type fakeChatStream struct {
	batches [][]*appworkflow.OpenAPIChatSSEEvent
	pos     int
	errAt   int
	err     error
	closed  bool
}

func (f *fakeChatStream) Recv() ([]*appworkflow.OpenAPIChatSSEEvent, error) {
	if f.pos < len(f.batches) {
		b := f.batches[f.pos]
		f.pos++
		return b, nil
	}
	if f.err != nil {
		return nil, f.err
	}
	return nil, io.EOF
}

func (f *fakeChatStream) Close() { f.closed = true }

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestBuiltInToolsRegistryMetadata(t *testing.T) {
	tools := BuiltInTools()
	require.Len(t, tools, 8)
	catCount := map[string]int{}
	for _, tl := range tools {
		catCount[tl.Category]++
		assert.NotEmpty(t, tl.RequiredScope)
		assert.NotEmpty(t, tl.InputSchema)
		assert.NotEmpty(t, tl.Description)
	}
	assert.Equal(t, 3, catCount[CategoryWorkflow])
	assert.Equal(t, 2, catCount[CategoryChatFlow])
	assert.Equal(t, 3, catCount[CategoryKnowledge])
}

func TestRetrieveDatasetValidationAndRetrievalSetting(t *testing.T) {
	orig := retrieveDatasetFn
	t.Cleanup(func() { retrieveDatasetFn = orig })

	var captured *appknowledge.OpenAPIRetrieveDatasetRequest
	calls := 0
	retrieveDatasetFn = func(_ context.Context, req *appknowledge.OpenAPIRetrieveDatasetRequest) (*appknowledge.OpenAPIRetrieveDatasetResponse, error) {
		calls++
		captured = req
		return &appknowledge.OpenAPIRetrieveDatasetResponse{
			KnowledgeID: req.KnowledgeID,
			Version:     req.Version,
			Records:     nil,
		}, nil
	}

	ctx := fullScopeCtx()
	// inline @version shorthand splits KnowledgeID and resolves Version
	ctr, out := invokeTool(ctx, "retrieve_dataset", `{"knowledge_id":"id:123@v1.2.3","query":"hi"}`)
	require.False(t, ctr.IsError, ctr.Content)
	assert.Equal(t, "123", captured.KnowledgeID)
	assert.Equal(t, "v1.2.3", captured.Version)
	assert.Equal(t, "123", out["knowledge_id"])
	assert.Contains(t, ctr.Content[0].Text, `"records":[]`)
	require.NotNil(t, captured.RetrievalSetting)
	assert.EqualValues(t, 5, *captured.RetrievalSetting.TopK)
	assert.Zero(t, *captured.RetrievalSetting.ScoreThreshold)

	// explicit non-latest version wins over inline version
	ctr, _ = invokeTool(ctx, "retrieve_dataset", `{"knowledge_id":"123@v1.2.3","query":"hi","version":"external","top_k":10,"score_threshold":0.4}`)
	require.False(t, ctr.IsError)
	assert.Equal(t, "123", captured.KnowledgeID)
	assert.Equal(t, "external", captured.Version)
	assert.EqualValues(t, 10, *captured.RetrievalSetting.TopK)
	assert.Equal(t, 0.4, *captured.RetrievalSetting.ScoreThreshold)

	// non-zero score_threshold allowed without explicit search_type (auto semantic routing)
	ctr, _ = invokeTool(ctx, "retrieve_dataset", `{"knowledge_id":"123","query":"hi","score_threshold":0.5}`)
	assert.False(t, ctr.IsError)
	assert.Empty(t, captured.SearchType)

	badCases := []string{
		`{"knowledge_id":"123","query":"hi","version":"draft"}`,
		`{"knowledge_id":"123","query":"hi","version":"1.0.0"}`,
		`{"knowledge_id":"123@draft","query":"hi"}`,
		`{"knowledge_id":"123@bogus","query":"hi"}`,
		`{"knowledge_id":"abc","query":"hi"}`,
		`{"knowledge_id":"","query":"hi"}`,
		`{"knowledge_id":"123","query":"   "}`,
		`{"knowledge_id":"123","query":"hi","top_k":0}`,
		`{"knowledge_id":"123","query":"hi","top_k":51}`,
		`{"knowledge_id":"123","query":"hi","top_k":5.5}`,
		`{"knowledge_id":"123","query":"hi","top_k":"5"}`,
		`{"knowledge_id":"123","query":"hi","score_threshold":1.1}`,
		`{"knowledge_id":"123","query":"hi","search_type":"hybrid","score_threshold":0.5}`,
		`{"knowledge_id":"123","query":"hi","search_type":"vector"}`,
		`{"knowledge_id":"123","query":"hi","enable_rerank":"yes"}`,
	}
	for _, tc := range badCases {
		before := calls
		ctr, parsed := invokeTool(ctx, "retrieve_dataset", tc)
		assert.True(t, ctr.IsError, tc)
		assert.Equal(t, "INVALID_PARAMS", parsed["error_code"], tc)
		assert.NotContains(t, ctr.Content[0].Text, "\n")
		assert.Equal(t, before, calls, "service must not be called for invalid input: "+tc)
	}

	// upstream error is surfaced without INVALID_PARAMS
	retrieveDatasetFn = func(_ context.Context, _ *appknowledge.OpenAPIRetrieveDatasetRequest) (*appknowledge.OpenAPIRetrieveDatasetResponse, error) {
		return nil, errors.New("dataset not found or space mismatch")
	}
	ctr, _ = invokeTool(ctx, "retrieve_dataset", `{"knowledge_id":"123","query":"hi"}`)
	assert.True(t, ctr.IsError)
	assert.NotContains(t, ctr.Content[0].Text, "INVALID_PARAMS")
	assert.Contains(t, ctr.Content[0].Text, "dataset not found")
}

func TestChatWithWorkflowStreamAndFailureContract(t *testing.T) {
	orig := chatFlowRunFn
	t.Cleanup(func() { chatFlowRunFn = orig })
	ctx := fullScopeCtx()

	// 1. delta preferred over completed; follow_up filtered; conversation_id extracted; Close called
	st := &fakeChatStream{
		batches: [][]*appworkflow.OpenAPIChatSSEEvent{{
			{Event: string(vo.ChatFlowCreated), Data: `{"conversation_id":"conv-999"}`},
			{Event: string(vo.ChatFlowMessageDelta), Data: mustJSON(&vo.MessageDetail{Type: "answer", Content: "Hello "})},
			{Event: string(vo.ChatFlowMessageCompleted), Data: mustJSON(&vo.MessageDetail{Type: "follow_up", Content: "Follow up question"})},
			{Event: string(vo.ChatFlowMessageCompleted), Data: mustJSON(&vo.MessageDetail{Type: "answer", Content: "Hello world"})},
		}},
	}
	chatFlowRunFn = func(_ context.Context, req *appworkflow.OpenAPIChatRequest) (chatStreamReader, error) {
		assert.Equal(t, "123", req.WorkflowID)
		assert.Equal(t, "text", req.Message.ContentType)
		return st, nil
	}
	ctr, out := invokeTool(ctx, "chat_with_workflow", `{"workflow_id":"id:123","content":"hi"}`)
	require.False(t, ctr.IsError, ctr.Content)
	assert.Equal(t, "Hello ", out["content"])
	assert.Equal(t, "conv-999", out["conversation_id"])
	assert.True(t, st.closed)

	// 2. fallback to completed answer without mixing follow_up
	st2 := &fakeChatStream{
		batches: [][]*appworkflow.OpenAPIChatSSEEvent{{
			{Event: string(vo.ChatFlowMessageCompleted), Data: mustJSON(&vo.MessageDetail{Type: "follow_up", Content: "Follow up question"})},
			{Event: string(vo.ChatFlowMessageCompleted), Data: mustJSON(&vo.MessageDetail{Type: "answer", Content: "interrupt card payload"})},
		}},
	}
	chatFlowRunFn = func(_ context.Context, _ *appworkflow.OpenAPIChatRequest) (chatStreamReader, error) { return st2, nil }
	ctr, out = invokeTool(ctx, "chat_with_workflow", `{"workflow_id":"123","content":"hi"}`)
	require.False(t, ctr.IsError)
	assert.Equal(t, "interrupt card payload", out["content"])
	assert.True(t, st2.closed)

	// 3. ChatFlowFailed + ChatFlowError in same batch -> isError true with code/msg/debug_url
	st3 := &fakeChatStream{
		batches: [][]*appworkflow.OpenAPIChatSSEEvent{{
			{Event: string(vo.ChatFlowMessageDelta), Data: mustJSON(&vo.MessageDetail{Type: "answer", Content: "partial"})},
			{Event: string(vo.ChatFlowFailed), Data: `{}`},
			{Event: string(vo.ChatFlowError), Data: `{"code":72001,"msg":"node boom","debug_url":"https://debug.example/1"}`},
		}},
	}
	chatFlowRunFn = func(_ context.Context, _ *appworkflow.OpenAPIChatRequest) (chatStreamReader, error) { return st3, nil }
	ctr, out = invokeTool(ctx, "chat_with_workflow", `{"workflow_id":"123","content":"hi"}`)
	assert.True(t, ctr.IsError)
	assert.Contains(t, ctr.Content[0].Text, "node boom")
	assert.Contains(t, ctr.Content[0].Text, "debug.example")
	assert.EqualValues(t, 72001, out["code"])
	assert.True(t, st3.closed)

	// 4. ChatFlowFailed without ErrorDetail -> fallback failure
	st4 := &fakeChatStream{
		batches: [][]*appworkflow.OpenAPIChatSSEEvent{{{Event: string(vo.ChatFlowFailed), Data: `{}`}}},
	}
	chatFlowRunFn = func(_ context.Context, _ *appworkflow.OpenAPIChatRequest) (chatStreamReader, error) { return st4, nil }
	ctr, _ = invokeTool(ctx, "chat_with_workflow", `{"workflow_id":"123","content":"hi"}`)
	assert.True(t, ctr.IsError)
	assert.Contains(t, ctr.Content[0].Text, "workflow execution failed")
	assert.True(t, st4.closed)

	// 5. Non-EOF Recv error -> isError true and stream closed
	st5 := &fakeChatStream{
		batches: [][]*appworkflow.OpenAPIChatSSEEvent{{{Event: string(vo.ChatFlowMessageDelta), Data: `{"content":"hi"}`}}},
		err:     errors.New("rpc stream broken"),
	}
	chatFlowRunFn = func(_ context.Context, _ *appworkflow.OpenAPIChatRequest) (chatStreamReader, error) { return st5, nil }
	ctr, _ = invokeTool(ctx, "chat_with_workflow", `{"workflow_id":"123","content":"hi"}`)
	assert.True(t, ctr.IsError)
	assert.NotContains(t, ctr.Content[0].Text, "INVALID_PARAMS")
	assert.True(t, st5.closed)

	// 6. Missing content -> INVALID_PARAMS
	beforeCalled := false
	chatFlowRunFn = func(_ context.Context, _ *appworkflow.OpenAPIChatRequest) (chatStreamReader, error) {
		beforeCalled = true
		return nil, nil
	}
	ctr, parsed := invokeTool(ctx, "chat_with_workflow", `{"workflow_id":"123","message":"hi"}`)
	assert.True(t, ctr.IsError)
	assert.Equal(t, "INVALID_PARAMS", parsed["error_code"])
	assert.Contains(t, parsed["error_msg"], "content")
	assert.False(t, beforeCalled)
}

func TestRunWorkflowPassthroughAndUnwrappedOutput(t *testing.T) {
	orig := runWorkflowFn
	t.Cleanup(func() { runWorkflowFn = orig })

	var gotHeaders map[string]string
	var gotReq *appworkflow.OpenAPIRunRequest
	runWorkflowFn = func(ctx context.Context, req *appworkflow.OpenAPIRunRequest) (*appworkflow.OpenAPIRunResponse, error) {
		gotReq = req
		gotHeaders = mcpclient.PassthroughHeadersFromContext(ctx)
		return &appworkflow.OpenAPIRunResponse{Code: 0, Msg: "", Data: "", ExecuteID: "", DebugURL: ""}, nil
	}

	ctx := WithRawRequestHeaders(fullScopeCtx(), map[string]string{
		"Authorization":        "Bearer sk-secret",
		"Cookie":               "session=abc",
		"Host":                 "example.com",
		"Content-Type":         "application/json",
		"MCP-Protocol-Version": "2025-06-18",
		"X-Trace-Id":           "trace-123",
		"X-User-Id":            "u-1",
	})
	ctr, out := invokeTool(ctx, "run_workflow", `{"workflow_id":"id:1006056","parameters":{"a":"b"}}`)
	require.False(t, ctr.IsError, ctr.Content)
	require.NotNil(t, gotReq)
	assert.Equal(t, "1006056", gotReq.WorkflowID)
	assert.False(t, gotReq.IsAsync)
	assert.Equal(t, "trace-123", gotHeaders["X-Trace-Id"])
	assert.Equal(t, "u-1", gotHeaders["X-User-Id"])
	for _, forbidden := range []string{"Authorization", "Cookie", "Host", "Content-Type", "MCP-Protocol-Version"} {
		_, exists := gotHeaders[forbidden]
		assert.False(t, exists, forbidden)
	}

	// Empty strings retained, nil usage/interrupt_data omitted, outer code/msg absent.
	assert.Contains(t, ctr.Content[0].Text, `"data":""`)
	assert.Contains(t, ctr.Content[0].Text, `"debug_url":""`)
	assert.Contains(t, ctr.Content[0].Text, `"execute_id":""`)
	assert.NotContains(t, ctr.Content[0].Text, `"usage"`)
	assert.NotContains(t, ctr.Content[0].Text, `"interrupt_data"`)
	_, hasCode := out["code"]
	assert.False(t, hasCode)

	// Strict param type checks
	before := gotReq
	ctr, parsed := invokeTool(ctx, "run_workflow", `{"workflow_id":12345,"parameters":{}}`)
	assert.True(t, ctr.IsError)
	assert.Equal(t, "INVALID_PARAMS", parsed["error_code"])
	assert.Same(t, before, gotReq)

	ctr, parsed = invokeTool(ctx, "run_workflow", `{"workflow_id":"1006056","parameters":"not-a-dict"}`)
	assert.True(t, ctr.IsError)
	assert.Equal(t, "INVALID_PARAMS", parsed["error_code"])
	assert.Contains(t, parsed["error_msg"], "parameters")
}

func TestListAndInfoUnwrapAndNonNullSlices(t *testing.T) {
	ctx := fullScopeCtx()

	origListWf := listWorkflowsFn
	origInfo := getWorkflowInfoFn
	origClear := clearChatContextFn
	origListDs := listDatasetsFn
	origVer := listDatasetVersionsFn
	t.Cleanup(func() {
		listWorkflowsFn = origListWf
		getWorkflowInfoFn = origInfo
		clearChatContextFn = origClear
		listDatasetsFn = origListDs
		listDatasetVersionsFn = origVer
	})

	listWorkflowsFn = func(_ context.Context, req *appworkflow.OpenAPIListWorkflowsRequest) (*appworkflow.OpenAPIListWorkflowsResponse, error) {
		return &appworkflow.OpenAPIListWorkflowsResponse{Code: 0, Data: &appworkflow.OpenAPIListWorkflowsData{Items: nil, TotalCount: 0}}, nil
	}
	ctr, _ := invokeTool(ctx, "list_workflows", `{}`)
	assert.False(t, ctr.IsError)
	assert.Contains(t, ctr.Content[0].Text, `"items":[]`)
	assert.NotContains(t, ctr.Content[0].Text, `"code"`)

	var gotInfoReq *appworkflow.OpenAPIGetWorkflowInfoV1Request
	getWorkflowInfoFn = func(_ context.Context, req *appworkflow.OpenAPIGetWorkflowInfoV1Request) (*appworkflow.OpenAPIGetWorkflowInfoV1Response, error) {
		gotInfoReq = req
		return &appworkflow.OpenAPIGetWorkflowInfoV1Response{
			Data: &appworkflow.OpenAPIGetWorkflowInfoData{
				WorkflowDetail: &appworkflow.OpenAPIWorkflowSummary{WorkflowID: "55"},
			},
		}, nil
	}
	ctr, out := invokeTool(ctx, "get_workflow_info", `{"workflow_id":"id:55"}`)
	require.False(t, ctr.IsError)
	assert.False(t, gotInfoReq.IsDebug)
	assert.Equal(t, "55", gotInfoReq.WorkflowID)
	assert.Contains(t, ctr.Content[0].Text, `"workflow_detail"`)
	_, hasOuterData := out["data"]
	assert.False(t, hasOuterData)

	var gotClearReq *appworkflow.OpenAPIClearChatContextRequest
	clearChatContextFn = func(_ context.Context, req *appworkflow.OpenAPIClearChatContextRequest) (*appworkflow.OpenAPIClearChatContextResponse, error) {
		gotClearReq = req
		return &appworkflow.OpenAPIClearChatContextResponse{
			Data: &appworkflow.OpenAPIClearChatContextData{ID: "c1", ConversationID: req.ConversationID, WorkflowID: req.WorkflowID},
		}, nil
	}
	ctr, _ = invokeTool(ctx, "clear_chat_context", `{"conversation_id":"id:777","workflow_id":"id:88"}`)
	assert.False(t, ctr.IsError)
	assert.Equal(t, "777", gotClearReq.ConversationID)
	assert.Equal(t, "88", gotClearReq.WorkflowID)

	listDatasetsFn = func(_ context.Context, req *appknowledge.OpenAPIListDatasetsRequest) (*appknowledge.OpenAPIListDatasetsResponse, error) {
		return &appknowledge.OpenAPIListDatasetsResponse{Data: &appknowledge.OpenAPIListDatasetsData{DatasetList: nil}}, nil
	}
	ctr, _ = invokeTool(ctx, "list_datasets", `{}`)
	assert.False(t, ctr.IsError)
	assert.Contains(t, ctr.Content[0].Text, `"dataset_list":[]`)
	ctr, _ = invokeTool(ctx, "list_datasets", `{"page_size":200}`)
	assert.True(t, ctr.IsError)

	var gotVerReq *appknowledge.OpenAPIListDatasetVersionsRequest
	listDatasetVersionsFn = func(_ context.Context, req *appknowledge.OpenAPIListDatasetVersionsRequest) (*appknowledge.OpenAPIListDatasetVersionsResponse, error) {
		gotVerReq = req
		return &appknowledge.OpenAPIListDatasetVersionsResponse{Data: &appknowledge.OpenAPIListDatasetVersionsData{Versions: nil}}, nil
	}
	ctr, _ = invokeTool(ctx, "list_dataset_versions", `{"dataset_id":"id:1000001"}`)
	assert.False(t, ctr.IsError)
	assert.Equal(t, "1000001", gotVerReq.DatasetID)
	assert.Contains(t, ctr.Content[0].Text, `"versions":[]`)
	ctr, parsed := invokeTool(ctx, "list_dataset_versions", `{"dataset_id":"abc"}`)
	assert.True(t, ctr.IsError)
	assert.Equal(t, "INVALID_PARAMS", parsed["error_code"])
}

func TestOptionalParametersUntypedNilForAnyFields(t *testing.T) {
	origRun := runWorkflowFn
	origChat := chatFlowRunFn
	t.Cleanup(func() { runWorkflowFn = origRun; chatFlowRunFn = origChat })
	ctx := fullScopeCtx()

	var gotRunParams any
	runWorkflowFn = func(_ context.Context, req *appworkflow.OpenAPIRunRequest) (*appworkflow.OpenAPIRunResponse, error) {
		gotRunParams = req.Parameters
		return &appworkflow.OpenAPIRunResponse{Data: "{}"}, nil
	}

	for _, body := range []string{`{"workflow_id":"123"}`, `{"workflow_id":"123","parameters":null}`} {
		gotRunParams = "sentinel"
		ctr, _ := invokeTool(ctx, "run_workflow", body)
		require.False(t, ctr.IsError, ctr.Content)
		assert.True(t, gotRunParams == nil, "run_workflow Parameters must be untyped nil for %s, got %#v", body, gotRunParams)
	}

	gotRunParams = nil
	ctr, _ := invokeTool(ctx, "run_workflow", `{"workflow_id":"123","parameters":{}}`)
	require.False(t, ctr.IsError, ctr.Content)
	m, ok := gotRunParams.(map[string]any)
	assert.True(t, ok && m != nil && len(m) == 0, "explicit empty object must stay non-nil empty map")

	var gotChatParams any
	chatFlowRunFn = func(_ context.Context, req *appworkflow.OpenAPIChatRequest) (chatStreamReader, error) {
		gotChatParams = req.Parameters
		// Simulate OpenAPIChatFlowRunV1 write into resolved parameters map.
		if req.Parameters == nil {
			p := make(map[string]any)
			p["USER_INPUT"] = req.Message.Content
		}
		return &fakeChatStream{batches: [][]*appworkflow.OpenAPIChatSSEEvent{{
			{Event: string(vo.ChatFlowMessageDelta), Data: mustJSON(&vo.MessageDetail{Type: "answer", Content: "ok"})},
		}}}, nil
	}
	for _, body := range []string{`{"workflow_id":"123","content":"hi"}`, `{"workflow_id":"123","content":"hi","parameters":null}`} {
		gotChatParams = "sentinel"
		ctr, _ := invokeTool(ctx, "chat_with_workflow", body)
		require.False(t, ctr.IsError, ctr.Content)
		assert.True(t, gotChatParams == nil, "chat_with_workflow Parameters must be untyped nil for %s, got %#v", body, gotChatParams)
	}
}
