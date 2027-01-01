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
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/schema"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/config"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appknowledge "github.com/newcoze/newcoze/backend/application/knowledge"
	appworkflow "github.com/newcoze/newcoze/backend/application/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/types/errno"
)

func newOpenAPIV1TestServer(opts ...config.Option) *server.Hertz {
	h := server.Default(opts...)
	v1 := h.Group("/v1")
	wf := v1.Group("/workflows")
	wf.GET("", OpenAPIListWorkflows)
	wf.GET("/:workflow_id", OpenAPIGetWorkflowInfo)
	wf.POST("/run", OpenAPIRunFlow)
	wf.POST("/stream_run", OpenAPIStreamRunFlow)
	wf.POST("/resume", OpenAPIResumeFlow)
	wf.POST("/stream_resume", OpenAPIStreamResumeFlow)
	wf.GET("/:workflow_id/run_histories/:execute_id", OpenAPIGetWorkflowRunHistory)
	wf.POST("/chat", OpenAPIChatFlowRun)
	wf.POST("/chat/clear", OpenAPIClearChatFlowContext)

	ds := v1.Group("/datasets")
	ds.GET("", ListDatasetOpenAPI)
	ds.POST("/retrieval", RetrieveDatasetOpenAPI)
	ds.GET("/:dataset_id/versions", ListDatasetVersionsOpenAPI)
	return h
}

func TestOpenAPIV1WorkflowHandlers(t *testing.T) {
	h := newOpenAPIV1TestServer()
	appworkflow.SVC = &appworkflow.ApplicationService{}

	mockey.PatchConvey("GET /v1/workflows parses query params and returns list", t, func() {
		var called bool
		mockey.Mock((*appworkflow.ApplicationService).OpenAPIListWorkflows).To(
			func(_ *appworkflow.ApplicationService, _ context.Context, req *appworkflow.OpenAPIListWorkflowsRequest) (*appworkflow.OpenAPIListWorkflowsResponse, error) {
				called = true
				assert.Equal(t, "chatflow", req.WorkflowMode)
				assert.Equal(t, int32(2), req.PageNum)
				assert.Equal(t, int32(2), req.PageNum)
				assert.Equal(t, int32(10), req.PageSize)
				return &appworkflow.OpenAPIListWorkflowsResponse{
					Code: 0,
					Data: &appworkflow.OpenAPIListWorkflowsData{
						Items: []*appworkflow.OpenAPIWorkflowSummary{
							{WorkflowID: "100", WorkflowName: "wf1", WorkflowMode: "workflow"},
						},
						HasMore: false,
					},
				}, nil
			}).Build()

		w := ut.PerformRequest(h.Engine, http.MethodGet, "/v1/workflows?workflow_mode=chatflow&page_num=2&page_size=10", nil)
		require.Equal(t, http.StatusOK, w.Code)
		assert.True(t, called)

		var resp appworkflow.OpenAPIListWorkflowsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, int64(0), resp.Code)
		require.Len(t, resp.Data.Items, 1)
		assert.Equal(t, "100", resp.Data.Items[0].WorkflowID)
	})

	mockey.PatchConvey("GET /v1/workflows/:workflow_id parses path and query flags", t, func() {
		var called bool
		mockey.Mock((*appworkflow.ApplicationService).OpenAPIGetWorkflowInfoV1).To(
			func(_ *appworkflow.ApplicationService, _ context.Context, req *appworkflow.OpenAPIGetWorkflowInfoV1Request) (*appworkflow.OpenAPIGetWorkflowInfoV1Response, error) {
				called = true
				assert.Equal(t, "778899", req.WorkflowID)
				assert.True(t, req.IncludeInputOutput)
				assert.True(t, req.IsDebug)
				return &appworkflow.OpenAPIGetWorkflowInfoV1Response{
					Code: 0,
					Data: &appworkflow.OpenAPIGetWorkflowInfoData{
						WorkflowDetail: &appworkflow.OpenAPIWorkflowSummary{
							WorkflowID:   "778899",
							WorkflowName: "demo",
							WorkflowMode: "chatflow",
						},
					},
				}, nil
			}).Build()

		w := ut.PerformRequest(h.Engine, http.MethodGet, "/v1/workflows/778899?include_input_output=true&is_debug=true", nil)
		require.Equal(t, http.StatusOK, w.Code)
		assert.True(t, called)
	})

	mockey.PatchConvey("POST /v1/workflows/run binds JSON and returns result", t, func() {
		var gotReq *appworkflow.OpenAPIRunRequest
		mockey.Mock((*appworkflow.ApplicationService).OpenAPIRunV1).To(
			func(_ *appworkflow.ApplicationService, _ context.Context, req *appworkflow.OpenAPIRunRequest) (*appworkflow.OpenAPIRunResponse, error) {
				gotReq = req
				return &appworkflow.OpenAPIRunResponse{
					Code:      0,
					ExecuteID: "exec-1",
					Data:      `{"answer":"ok"}`,
				}, nil
			}).Build()

		body := bytes.NewBufferString(`{"workflow_id":"100","parameters":{"q":"hi"},"is_async":false}`)
		w := ut.PerformRequest(h.Engine, http.MethodPost, "/v1/workflows/run", &ut.Body{Body: body, Len: body.Len()})
		require.Equal(t, http.StatusOK, w.Code)
		require.NotNil(t, gotReq)
		assert.Equal(t, "100", gotReq.WorkflowID)
		params, ok := gotReq.Parameters.(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "hi", params["q"])

		var resp appworkflow.OpenAPIRunResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "exec-1", resp.ExecuteID)
	})

	mockey.PatchConvey("POST /v1/workflows/resume binds JSON and returns result", t, func() {
		var gotReq *appworkflow.OpenAPIResumeRequest
		mockey.Mock((*appworkflow.ApplicationService).OpenAPIResumeV1).To(
			func(_ *appworkflow.ApplicationService, _ context.Context, req *appworkflow.OpenAPIResumeRequest) (*appworkflow.OpenAPIRunResponse, error) {
				gotReq = req
				return &appworkflow.OpenAPIRunResponse{
					Code:      0,
					ExecuteID: "exec-2",
					Data:      `{"resumed":true}`,
				}, nil
			}).Build()

		body := bytes.NewBufferString(`{"workflow_id":"100","event_id":"ev-1","resume_data":"yes","interrupt_type":2}`)
		w := ut.PerformRequest(h.Engine, http.MethodPost, "/v1/workflows/resume", &ut.Body{Body: body, Len: body.Len()})
		require.Equal(t, http.StatusOK, w.Code)
		require.NotNil(t, gotReq)
		assert.Equal(t, "ev-1", gotReq.EventID)
		assert.Equal(t, "yes", gotReq.ResumeData)
		assert.Equal(t, int32(2), gotReq.InterruptType)
	})

	mockey.PatchConvey("POST /v1/workflows/stream_run and /v1/workflows/chat emit SSE events", t, func() {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		srv := newOpenAPIV1TestServer(server.WithListener(ln))
		go srv.Spin()
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = srv.Shutdown(ctx)
		}()
		baseURL := "http://" + ln.Addr().String()

		mockey.Mock((*appworkflow.ApplicationService).OpenAPIStreamRunV1).To(
			func(_ *appworkflow.ApplicationService, _ context.Context, _ *appworkflow.OpenAPIRunRequest) (*schema.StreamReader[*appworkflow.OpenAPIStreamEvent], error) {
				sr, sw := schema.Pipe[*appworkflow.OpenAPIStreamEvent](2)
				sw.Send(&appworkflow.OpenAPIStreamEvent{ID: "0", Event: "Message", Content: ptr.Of("hello")}, nil)
				sw.Send(&appworkflow.OpenAPIStreamEvent{ID: "1", Event: "Done"}, nil)
				sw.Close()
				return sr, nil
			}).Build()

		mockey.Mock((*appworkflow.ApplicationService).OpenAPIChatFlowRunV1).To(
			func(_ *appworkflow.ApplicationService, _ context.Context, req *appworkflow.OpenAPIChatRequest) (*schema.StreamReader[[]*appworkflow.OpenAPIChatSSEEvent], error) {
				assert.Equal(t, "200", req.WorkflowID)
				require.NotNil(t, req.Message)
				assert.Equal(t, "hello", req.Message.Content)
				sr, sw := schema.Pipe[[]*appworkflow.OpenAPIChatSSEEvent](2)
				sw.Send([]*appworkflow.OpenAPIChatSSEEvent{
					{Event: "conversation.chat.created", Data: `{"id":"c1","conversation_id":"conv1","workflow_id":"200"}`},
				}, nil)
				sw.Send([]*appworkflow.OpenAPIChatSSEEvent{
					{Event: "done", Data: `"[DONE]"`},
				}, nil)
				sw.Close()
				return sr, nil
			}).Build()

		// Wait briefly for listener readiness
		time.Sleep(50 * time.Millisecond)

		resp1, err := http.Post(baseURL+"/v1/workflows/stream_run", "application/json", bytes.NewBufferString(`{"workflow_id":"100"}`))
		require.NoError(t, err)
		defer resp1.Body.Close()
		require.Equal(t, http.StatusOK, resp1.StatusCode)
		raw1, err := io.ReadAll(resp1.Body)
		require.NoError(t, err)
		assert.Contains(t, string(raw1), "event: Message")
		assert.Contains(t, string(raw1), "event: Done")

		resp2, err := http.Post(baseURL+"/v1/workflows/chat", "application/json", bytes.NewBufferString(`{"workflow_id":"200","message":{"content":"hello"}}`))
		require.NoError(t, err)
		defer resp2.Body.Close()
		require.Equal(t, http.StatusOK, resp2.StatusCode)
		raw2, err := io.ReadAll(resp2.Body)
		require.NoError(t, err)
		assert.Contains(t, string(raw2), "event: conversation.chat.created")
		assert.Contains(t, string(raw2), `"workflow_id":"200"`)
		assert.NotContains(t, string(raw2), "bot_id")
	})

	mockey.PatchConvey("GET /v1/workflows/:workflow_id/run_histories/:execute_id returns run history", t, func() {
		mockey.Mock((*appworkflow.ApplicationService).OpenAPIGetWorkflowRunHistoryV1).To(
			func(_ *appworkflow.ApplicationService, _ context.Context, wfID, execID string) (*appworkflow.OpenAPIRunHistoryResponse, error) {
				return &appworkflow.OpenAPIRunHistoryResponse{
					Code: 0,
					Data: []*appworkflow.OpenAPIRunHistoryItem{
						{ExecuteID: execID, ExecuteStatus: "Success", Output: `{"v":1}`},
					},
				}, nil
			}).Build()

		w := ut.PerformRequest(h.Engine, http.MethodGet, "/v1/workflows/100/run_histories/exec-9", nil)
		require.Equal(t, http.StatusOK, w.Code)
		var resp appworkflow.OpenAPIRunHistoryResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		require.Len(t, resp.Data, 1)
		assert.Equal(t, "exec-9", resp.Data[0].ExecuteID)
	})

	mockey.PatchConvey("POST /v1/workflows/chat/clear binds JSON and returns new section_id", t, func() {
		mockey.Mock((*appworkflow.ApplicationService).OpenAPIClearChatFlowContextV1).To(
			func(_ *appworkflow.ApplicationService, _ context.Context, req *appworkflow.OpenAPIClearChatContextRequest) (*appworkflow.OpenAPIClearChatContextResponse, error) {
				assert.Equal(t, "conv-1", req.ConversationID)
				return &appworkflow.OpenAPIClearChatContextResponse{
					Code: 0,
					Data: &appworkflow.OpenAPIClearChatContextData{
						ID:             "sec-2",
						ConversationID: "conv-1",
						WorkflowID:     "200",
					},
				}, nil
			}).Build()

		body := bytes.NewBufferString(`{"conversation_id":"conv-1"}`)
		w := ut.PerformRequest(h.Engine, http.MethodPost, "/v1/workflows/chat/clear", &ut.Body{Body: body, Len: body.Len()})
		require.Equal(t, http.StatusOK, w.Code)
		var resp appworkflow.OpenAPIClearChatContextResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "sec-2", resp.Data.ID)
	})
}

func TestOpenAPIV1DatasetHandlers(t *testing.T) {
	h := newOpenAPIV1TestServer()
	appknowledge.KnowledgeSVC = &appknowledge.KnowledgeApplicationService{}

	mockey.PatchConvey("GET /v1/datasets parses query params", t, func() {
		var called bool
		mockey.Mock((*appknowledge.KnowledgeApplicationService).ListDatasetOpenAPIV1).To(
			func(_ *appknowledge.KnowledgeApplicationService, _ context.Context, req *appknowledge.OpenAPIListDatasetsRequest) (*appknowledge.OpenAPIListDatasetsResponse, error) {
				called = true
				assert.Equal(t, "FAQ", req.Name)
				assert.EqualValues(t, 1, req.PageNum)
				assert.EqualValues(t, 20, req.PageSize)
				return &appknowledge.OpenAPIListDatasetsResponse{
					Code: 0,
					Data: &appknowledge.OpenAPIListDatasetsData{
						TotalCount: 1,
						DatasetList: []*appknowledge.OpenAPIDatasetItem{
							{DatasetID: "1001", Name: "FAQ", LatestVersion: "v1.0.0", LatestReleaseID: "9001"},
						},
					},
				}, nil
			}).Build()

		w := ut.PerformRequest(h.Engine, http.MethodGet, "/v1/datasets?name=FAQ&page_num=1&page_size=20", nil)
		require.Equal(t, http.StatusOK, w.Code)
		assert.True(t, called)
	})

	mockey.PatchConvey("POST /v1/datasets/retrieval binds Dify-compatible JSON with version and returns records", t, func() {
		mockey.Mock((*appknowledge.KnowledgeApplicationService).RetrieveDatasetOpenAPIV1).To(
			func(_ *appknowledge.KnowledgeApplicationService, _ context.Context, req *appknowledge.OpenAPIRetrieveDatasetRequest) (*appknowledge.OpenAPIRetrieveDatasetResponse, error) {
				assert.Equal(t, "1001", req.KnowledgeID)
				assert.Equal(t, "v1.0.0", req.Version)
				assert.Equal(t, "pricing", req.Query)
				require.NotNil(t, req.RetrievalSetting)
				require.NotNil(t, req.RetrievalSetting.TopK)
				assert.EqualValues(t, 5, *req.RetrievalSetting.TopK)
				return &appknowledge.OpenAPIRetrieveDatasetResponse{
					KnowledgeID: "1001",
					Version:     "v1.0.0",
					ReleaseID:   "9001",
					Records: []*appknowledge.OpenAPIRetrieveRecord{
						{
							Content: "chunk text",
							Score:   0.92,
							Title:   "pricing.md",
							Metadata: map[string]any{
								"slice_id":     "s-1",
								"knowledge_id": "1001",
								"version":      "v1.0.0",
							},
						},
					},
				}, nil
			}).Build()

		body := bytes.NewBufferString(`{"knowledge_id":"1001","version":"v1.0.0","query":"pricing","retrieval_setting":{"top_k":5,"score_threshold":0.5}}`)
		w := ut.PerformRequest(h.Engine, http.MethodPost, "/v1/datasets/retrieval", &ut.Body{Body: body, Len: body.Len()})
		require.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"records"`)
		assert.Contains(t, w.Body.String(), `"chunk text"`)
		assert.Contains(t, w.Body.String(), `"version":"v1.0.0"`)
	})

	mockey.PatchConvey("GET /v1/datasets/:dataset_id/versions returns active versions", t, func() {
		mockey.Mock((*appknowledge.KnowledgeApplicationService).ListDatasetVersionsOpenAPIV1).To(
			func(_ *appknowledge.KnowledgeApplicationService, _ context.Context, req *appknowledge.OpenAPIListDatasetVersionsRequest) (*appknowledge.OpenAPIListDatasetVersionsResponse, error) {
				assert.Equal(t, "1001", req.DatasetID)
				return &appknowledge.OpenAPIListDatasetVersionsResponse{
					Code: 0,
					Data: &appknowledge.OpenAPIListDatasetVersionsData{
						TotalCount: 1,
						Versions: []*appknowledge.OpenAPIDatasetVersionItem{
							{DatasetID: "1001", Version: "v1.0.0", ReleaseID: "9001"},
						},
					},
				}, nil
			}).Build()
		w := ut.PerformRequest(h.Engine, http.MethodGet, "/v1/datasets/1001/versions", nil)
		require.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), "v1.0.0")
	})
}

func TestHasValidDebugURL(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want bool
	}{
		{name: "valid", url: "http://127.0.0.1:8888/work_flow?execute_id=101&space_id=202&workflow_id=303&execute_mode=2", want: true},
		{name: "zero_execute_id", url: "http://127.0.0.1:8888/work_flow?execute_id=0&space_id=202&workflow_id=303", want: false},
		{name: "zero_space_id", url: "http://127.0.0.1:8888/work_flow?execute_id=101&space_id=0&workflow_id=303", want: false},
		{name: "zero_workflow_id", url: "http://127.0.0.1:8888/work_flow?execute_id=101&space_id=202&workflow_id=0", want: false},
		{name: "missing_execute_id", url: "http://127.0.0.1:8888/work_flow?space_id=202&workflow_id=303", want: false},
		{name: "empty", url: "", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, hasValidDebugURL(tc.url))
		})
	}
}

type stubDebugWorkflowError struct {
	vo.WorkflowError
	debugURL string
}

func (s *stubDebugWorkflowError) DebugURL() string { return s.debugURL }

func TestWriteOpenAPIErrorJSONDebugURL(t *testing.T) {
	validDebugURL := "http://127.0.0.1:8888/work_flow?execute_id=101&space_id=202&workflow_id=303&execute_mode=2"
	zeroExecDebugURL := "http://127.0.0.1:8888/work_flow?execute_id=0&space_id=202&workflow_id=303&execute_mode=2"

	t.Run("omits debug_url on 4xx even when WorkflowError carries debug_url", func(t *testing.T) {
		c := app.NewContext(0)
		err := &stubDebugWorkflowError{
			WorkflowError: vo.NewError(errno.ErrInvalidParameter),
			debugURL:      validDebugURL,
		}
		writeOpenAPIErrorJSON(context.Background(), c, err)
		assert.Equal(t, http.StatusBadRequest, c.Response.StatusCode())

		var body map[string]any
		require.NoError(t, json.Unmarshal(c.Response.Body(), &body))
		_, hasDebugURL := body["debug_url"]
		assert.False(t, hasDebugURL, "4xx response should not include debug_url")
	})

	t.Run("omits debug_url on 200 error when execute_id is 0", func(t *testing.T) {
		c := app.NewContext(0)
		err := &stubDebugWorkflowError{
			WorkflowError: vo.NewError(errno.ErrWorkflowExecuteFail),
			debugURL:      zeroExecDebugURL,
		}
		writeOpenAPIErrorJSON(context.Background(), c, err)
		assert.Equal(t, http.StatusOK, c.Response.StatusCode())

		var body map[string]any
		require.NoError(t, json.Unmarshal(c.Response.Body(), &body))
		_, hasDebugURL := body["debug_url"]
		assert.False(t, hasDebugURL, "debug_url with execute_id=0 should be omitted")
	})

	t.Run("includes debug_url on 200 error when debug_url is valid", func(t *testing.T) {
		c := app.NewContext(0)
		err := &stubDebugWorkflowError{
			WorkflowError: vo.NewError(errno.ErrWorkflowExecuteFail),
			debugURL:      validDebugURL,
		}
		writeOpenAPIErrorJSON(context.Background(), c, err)
		assert.Equal(t, http.StatusOK, c.Response.StatusCode())

		var body map[string]any
		require.NoError(t, json.Unmarshal(c.Response.Body(), &body))
		assert.Equal(t, validDebugURL, body["debug_url"])
	})
}
