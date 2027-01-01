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

// Package mcpserver implements the built-in MCP tools backed by in-process OpenAPI application services.
package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"

	appknowledge "github.com/newcoze/newcoze/backend/application/knowledge"
	appworkflow "github.com/newcoze/newcoze/backend/application/workflow"
	vo "github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/infra/mcpclient"
	mcpserverinfra "github.com/newcoze/newcoze/backend/infra/mcpserver"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

const (
	CategoryWorkflow  = "workflow"
	CategoryChatFlow  = "chatflow"
	CategoryKnowledge = "knowledge"

	ScopeWorkflowsRead    = "workflows:read"
	ScopeWorkflowsRun     = "workflows:run"
	ScopeDatasetsRead     = "datasets:read"
	ScopeDatasetsRetrieve = "datasets:retrieve"
)

type chatStreamReader interface {
	Recv() ([]*appworkflow.OpenAPIChatSSEEvent, error)
	Close()
}

// Indirection points allow hermetic unit tests without touching global service singletons or mockey.
var (
	listWorkflowsFn = func(ctx context.Context, req *appworkflow.OpenAPIListWorkflowsRequest) (*appworkflow.OpenAPIListWorkflowsResponse, error) {
		return appworkflow.SVC.OpenAPIListWorkflows(ctx, req)
	}
	getWorkflowInfoFn = func(ctx context.Context, req *appworkflow.OpenAPIGetWorkflowInfoV1Request) (*appworkflow.OpenAPIGetWorkflowInfoV1Response, error) {
		return appworkflow.SVC.OpenAPIGetWorkflowInfoV1(ctx, req)
	}
	runWorkflowFn = func(ctx context.Context, req *appworkflow.OpenAPIRunRequest) (*appworkflow.OpenAPIRunResponse, error) {
		return appworkflow.SVC.OpenAPIRunV1(ctx, req)
	}
	chatFlowRunFn = func(ctx context.Context, req *appworkflow.OpenAPIChatRequest) (chatStreamReader, error) {
		return appworkflow.SVC.OpenAPIChatFlowRunV1(ctx, req)
	}
	clearChatContextFn = func(ctx context.Context, req *appworkflow.OpenAPIClearChatContextRequest) (*appworkflow.OpenAPIClearChatContextResponse, error) {
		return appworkflow.SVC.OpenAPIClearChatFlowContextV1(ctx, req)
	}
	listDatasetsFn = func(ctx context.Context, req *appknowledge.OpenAPIListDatasetsRequest) (*appknowledge.OpenAPIListDatasetsResponse, error) {
		return appknowledge.KnowledgeSVC.ListDatasetOpenAPIV1(ctx, req)
	}
	listDatasetVersionsFn = func(ctx context.Context, req *appknowledge.OpenAPIListDatasetVersionsRequest) (*appknowledge.OpenAPIListDatasetVersionsResponse, error) {
		return appknowledge.KnowledgeSVC.ListDatasetVersionsOpenAPIV1(ctx, req)
	}
	retrieveDatasetFn = func(ctx context.Context, req *appknowledge.OpenAPIRetrieveDatasetRequest) (*appknowledge.OpenAPIRetrieveDatasetResponse, error) {
		return appknowledge.KnowledgeSVC.RetrieveDatasetOpenAPIV1(ctx, req)
	}
)

type rawRequestHeadersCtxKey struct{}

// WithRawRequestHeaders carries the caller's HTTP headers for downstream header passthrough injection.
// Only run_workflow consumes these (mirroring the /v1 HTTP handlers).
func WithRawRequestHeaders(ctx context.Context, headers map[string]string) context.Context {
	if len(headers) == 0 {
		return ctx
	}
	copied := make(map[string]string, len(headers))
	for k, v := range headers {
		copied[k] = v
	}
	return context.WithValue(ctx, rawRequestHeadersCtxKey{}, copied)
}

func rawRequestHeadersFromCtx(ctx context.Context) map[string]string {
	if ctx == nil {
		return nil
	}
	h, _ := ctx.Value(rawRequestHeadersCtxKey{}).(map[string]string)
	return h
}

// BuiltInTools returns the 8 stateless built-in MCP tools.
func BuiltInTools() []mcpserverinfra.Tool {
	return []mcpserverinfra.Tool{
		{
			Name:          "list_workflows",
			Description:   "List workflows and chatflows in the current API key workspace",
			Category:      CategoryWorkflow,
			RequiredScope: ScopeWorkflowsRead,
			InputSchema: objectSchema(map[string]any{
				"workflow_mode": map[string]any{"type": "string", "enum": []string{"workflow", "chatflow"}, "description": "Optional workflow mode filter"},
				"page_num":      map[string]any{"type": "integer", "default": 1, "minimum": 1},
				"page_size":     map[string]any{"type": "integer", "default": 20, "minimum": 1, "maximum": 100},
			}, nil),
			Handler: handleListWorkflows,
		},
		{
			Name:          "get_workflow_info",
			Description:   "Get workflow or chatflow metadata and input/output parameter schema",
			Category:      CategoryWorkflow,
			RequiredScope: ScopeWorkflowsRead,
			InputSchema: objectSchema(map[string]any{
				"workflow_id":          map[string]any{"type": "string", "description": "Workflow ID (or id:<id>)"},
				"include_input_output": map[string]any{"type": "boolean", "default": true},
			}, []string{"workflow_id"}),
			Handler: handleGetWorkflowInfo,
		},
		{
			Name:          "run_workflow",
			Description:   "Run a published workflow synchronously",
			Category:      CategoryWorkflow,
			RequiredScope: ScopeWorkflowsRun,
			InputSchema: objectSchema(map[string]any{
				"workflow_id":      map[string]any{"type": "string", "description": "Workflow ID (or id:<id>)"},
				"parameters":       map[string]any{"type": "object", "description": "Workflow input parameters"},
				"workflow_version": map[string]any{"type": "string", "description": "Published workflow version (defaults to latest)"},
			}, []string{"workflow_id"}),
			Handler: handleRunWorkflow,
		},
		{
			Name:          "chat_with_workflow",
			Description:   "Chat with a published chatflow (auto-creates or reuses conversation_id)",
			Category:      CategoryChatFlow,
			RequiredScope: ScopeWorkflowsRun,
			InputSchema: objectSchema(map[string]any{
				"workflow_id":      map[string]any{"type": "string", "description": "Chatflow ID (or id:<id>)"},
				"content":          map[string]any{"type": "string", "description": "User message text"},
				"conversation_id":  map[string]any{"type": "string", "description": "Existing conversation ID (or id:<id>)"},
				"parameters":       map[string]any{"type": "object", "description": "Chatflow input parameters"},
				"workflow_version": map[string]any{"type": "string"},
			}, []string{"workflow_id", "content"}),
			Handler: handleChatWithWorkflow,
		},
		{
			Name:          "clear_chat_context",
			Description:   "Clear conversation context for a chatflow by creating a new section_id",
			Category:      CategoryChatFlow,
			RequiredScope: ScopeWorkflowsRun,
			InputSchema: objectSchema(map[string]any{
				"conversation_id": map[string]any{"type": "string", "description": "Conversation ID (or id:<id>)"},
				"workflow_id":     map[string]any{"type": "string", "description": "Optional chatflow ID (or id:<id>)"},
			}, []string{"conversation_id"}),
			Handler: handleClearChatContext,
		},
		{
			Name:          "list_datasets",
			Description:   "List knowledge datasets in the current API key workspace",
			Category:      CategoryKnowledge,
			RequiredScope: ScopeDatasetsRead,
			InputSchema: objectSchema(map[string]any{
				"name":      map[string]any{"type": "string", "description": "Optional fuzzy name filter"},
				"page_num":  map[string]any{"type": "integer", "default": 1, "minimum": 1},
				"page_size": map[string]any{"type": "integer", "default": 20, "minimum": 1, "maximum": 100},
			}, nil),
			Handler: handleListDatasets,
		},
		{
			Name:          "list_dataset_versions",
			Description:   "List active released versions of a knowledge dataset (only active vX.Y.Z versions are returned)",
			Category:      CategoryKnowledge,
			RequiredScope: ScopeDatasetsRead,
			InputSchema: objectSchema(map[string]any{
				"dataset_id": map[string]any{"type": "string", "description": "Dataset numeric ID (or id:<id>)"},
				"page_num":   map[string]any{"type": "integer", "default": 1, "minimum": 1},
				"page_size":  map[string]any{"type": "integer", "default": 20, "minimum": 1, "maximum": 100},
			}, []string{"dataset_id"}),
			Handler: handleListDatasetVersions,
		},
		{
			Name:          "retrieve_dataset",
			Description:   "Retrieve relevant records from a knowledge dataset with version pinning. version defaults to 'latest' (supports 'vX.Y.Z', 'latest', or 'external'; 'draft' is forbidden). top_k is 1..50 (default 5); score_threshold is 0..1 (default 0).",
			Category:      CategoryKnowledge,
			RequiredScope: ScopeDatasetsRetrieve,
			InputSchema: objectSchema(map[string]any{
				"knowledge_id":    map[string]any{"type": "string", "description": "Numeric dataset ID or '<id>@<version>' (also supports 'id:' prefix)"},
				"query":           map[string]any{"type": "string", "description": "Retrieval query"},
				"version":         map[string]any{"type": "string", "default": "latest", "description": "'latest', 'external' or 'vX.Y.Z'"},
				"top_k":           map[string]any{"type": "integer", "default": 5, "minimum": 1, "maximum": 50},
				"score_threshold": map[string]any{"type": "number", "default": 0, "minimum": 0, "maximum": 1},
				"search_type":     map[string]any{"type": "string", "enum": []string{"hybrid", "semantic", "full_text"}},
				"enable_rerank":   map[string]any{"type": "boolean", "default": false},
			}, []string{"knowledge_id", "query"}),
			Handler: handleRetrieveDataset,
		},
	}
}

// objectOrUntypedNil converts a nil map[string]any to untyped nil for `any` request fields.
// A typed nil map boxed into an interface is non-nil and makes downstream nil-map writes panic.
func objectOrUntypedNil(m map[string]any) any {
	if m == nil {
		return nil
	}
	return m
}

func objectSchema(props map[string]any, required []string) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	schema := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func handleListWorkflows(ctx context.Context, args map[string]any) (any, error) {
	mode, err := mcpserverinfra.OptionalString(args, "workflow_mode", "")
	if err != nil {
		return nil, err
	}
	if mode != "" && mode != "workflow" && mode != "chatflow" {
		return nil, mcpserverinfra.NewInvalidParamsError("workflow_mode must be 'workflow' or 'chatflow'")
	}
	pageNum, err := mcpserverinfra.OptionalInt(args, "page_num", 1)
	if err != nil {
		return nil, err
	}
	pageSize, err := mcpserverinfra.OptionalInt(args, "page_size", 20)
	if err != nil {
		return nil, err
	}
	if pageNum < 1 || pageSize < 1 || pageSize > 100 {
		return nil, mcpserverinfra.NewInvalidParamsError("page_num must be >= 1 and page_size must be between 1 and 100")
	}
	resp, err := listWorkflowsFn(ctx, &appworkflow.OpenAPIListWorkflowsRequest{
		WorkflowMode: mode,
		PageNum:      int32(pageNum),
		PageSize:     int32(pageSize),
	})
	if err != nil {
		return nil, newUpstreamToolError(ctx, err)
	}
	if resp == nil || resp.Data == nil {
		return nil, newUpstreamToolError(ctx, errors.New("empty list_workflows response"))
	}
	if resp.Data.Items == nil {
		resp.Data.Items = []*appworkflow.OpenAPIWorkflowSummary{}
	}
	return resp.Data, nil
}

func handleGetWorkflowInfo(ctx context.Context, args map[string]any) (any, error) {
	wfID, err := mcpserverinfra.RequiredString(args, "workflow_id")
	if err != nil {
		return nil, err
	}
	includeIO, err := mcpserverinfra.OptionalBool(args, "include_input_output", true)
	if err != nil {
		return nil, err
	}
	resp, err := getWorkflowInfoFn(ctx, &appworkflow.OpenAPIGetWorkflowInfoV1Request{
		WorkflowID:         mcpserverinfra.UnwrapID(wfID),
		IncludeInputOutput: includeIO,
		IsDebug:            false,
	})
	if err != nil {
		return nil, newUpstreamToolError(ctx, err)
	}
	if resp == nil || resp.Data == nil {
		return nil, newUpstreamToolError(ctx, errors.New("empty get_workflow_info response"))
	}
	return resp.Data, nil
}

type runWorkflowResult struct {
	DebugURL      string                            `json:"debug_url"`
	Data          string                            `json:"data"`
	ExecuteID     string                            `json:"execute_id"`
	Usage         *appworkflow.OpenAPIUsage         `json:"usage,omitempty"`
	InterruptData *appworkflow.OpenAPIInterruptData `json:"interrupt_data,omitempty"`
}

func handleRunWorkflow(ctx context.Context, args map[string]any) (any, error) {
	wfID, err := mcpserverinfra.RequiredString(args, "workflow_id")
	if err != nil {
		return nil, err
	}
	parameters, err := mcpserverinfra.OptionalObject(args, "parameters")
	if err != nil {
		return nil, err
	}
	version, err := mcpserverinfra.OptionalString(args, "workflow_version", "")
	if err != nil {
		return nil, err
	}
	runCtx := mcpclient.FilterAndWithPassthroughHeaders(ctx, rawRequestHeadersFromCtx(ctx))
	resp, err := runWorkflowFn(runCtx, &appworkflow.OpenAPIRunRequest{
		WorkflowID:      mcpserverinfra.UnwrapID(wfID),
		Parameters:      objectOrUntypedNil(parameters),
		IsAsync:         false,
		WorkflowVersion: version,
	})
	if err != nil {
		return nil, newUpstreamToolError(ctx, err)
	}
	if resp == nil {
		return nil, newUpstreamToolError(ctx, errors.New("empty run_workflow response"))
	}
	return runWorkflowResult{
		DebugURL:      resp.DebugURL,
		Data:          resp.Data,
		ExecuteID:     resp.ExecuteID,
		Usage:         resp.Usage,
		InterruptData: resp.InterruptData,
	}, nil
}

func handleChatWithWorkflow(ctx context.Context, args map[string]any) (any, error) {
	wfID, err := mcpserverinfra.RequiredString(args, "workflow_id")
	if err != nil {
		return nil, err
	}
	content, err := mcpserverinfra.RequiredString(args, "content")
	if err != nil {
		return nil, err
	}
	conversationID, err := mcpserverinfra.OptionalString(args, "conversation_id", "")
	if err != nil {
		return nil, err
	}
	parameters, err := mcpserverinfra.OptionalObject(args, "parameters")
	if err != nil {
		return nil, err
	}
	version, err := mcpserverinfra.OptionalString(args, "workflow_version", "")
	if err != nil {
		return nil, err
	}

	resolvedConversationID := ""
	if conversationID != "" {
		resolvedConversationID = mcpserverinfra.UnwrapID(conversationID)
	}
	sr, err := chatFlowRunFn(ctx, &appworkflow.OpenAPIChatRequest{
		WorkflowID:      mcpserverinfra.UnwrapID(wfID),
		Message:         &appworkflow.OpenAPIChatMessage{Content: content, ContentType: "text"},
		ConversationID:  resolvedConversationID,
		Parameters:      objectOrUntypedNil(parameters),
		WorkflowVersion: version,
	})
	if err != nil {
		return nil, newUpstreamToolError(ctx, err)
	}
	if sr == nil {
		return nil, newUpstreamToolError(ctx, errors.New("empty chat stream reader"))
	}
	defer sr.Close()

	var (
		deltaChunks     []string
		completedChunks []string
		chatFailed      bool
	)
	for {
		events, recvErr := sr.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			return nil, newUpstreamToolError(ctx, recvErr)
		}
		for _, ev := range events {
			if ev == nil {
				continue
			}
			if convID := extractConversationID(ev.Data); convID != "" {
				resolvedConversationID = convID
			}
			switch ev.Event {
			case string(vo.ChatFlowError):
				var detail vo.ErrorDetail
				_ = json.Unmarshal([]byte(ev.Data), &detail)
				msg := appworkflow.SanitizeExternalErrorMessage(detail.Msg)
				if msg == "" {
					msg = "workflow execution failed"
				}
				payload := map[string]any{
					"code":      detail.Code,
					"msg":       msg,
					"error_msg": msg,
					"logid":     mcpserverinfra.LogIDFromContext(ctx),
				}
				if detail.DebugUrl != "" {
					payload["debug_url"] = detail.DebugUrl
				}
				return nil, &mcpserverinfra.ToolError{Payload: payload, Message: msg}
			case string(vo.ChatFlowFailed):
				chatFailed = true
			case string(vo.ChatFlowMessageDelta):
				var detail vo.MessageDetail
				if json.Unmarshal([]byte(ev.Data), &detail) == nil {
					deltaChunks = append(deltaChunks, detail.Content)
				}
			case string(vo.ChatFlowMessageCompleted):
				var detail vo.MessageDetail
				if json.Unmarshal([]byte(ev.Data), &detail) == nil {
					if (detail.Type == "" || detail.Type == "answer") && detail.Content != "" {
						completedChunks = append(completedChunks, detail.Content)
					}
				}
			}
		}
		if chatFailed {
			msg := "workflow execution failed"
			return nil, &mcpserverinfra.ToolError{
				Payload: map[string]any{
					"code":      int64(0),
					"msg":       msg,
					"error_msg": msg,
					"logid":     mcpserverinfra.LogIDFromContext(ctx),
				},
				Message: msg,
			}
		}
	}

	finalContent := ""
	if len(deltaChunks) > 0 {
		finalContent = strings.Join(deltaChunks, "")
	} else if len(completedChunks) > 0 {
		finalContent = strings.Join(completedChunks, "")
	}
	return map[string]any{
		"conversation_id": resolvedConversationID,
		"content":         finalContent,
	}, nil
}

func extractConversationID(data string) string {
	if strings.TrimSpace(data) == "" {
		return ""
	}
	var envelope struct {
		ConversationID string `json:"conversation_id"`
	}
	if json.Unmarshal([]byte(data), &envelope) != nil {
		return ""
	}
	return envelope.ConversationID
}

func handleClearChatContext(ctx context.Context, args map[string]any) (any, error) {
	convID, err := mcpserverinfra.RequiredString(args, "conversation_id")
	if err != nil {
		return nil, err
	}
	wfID, err := mcpserverinfra.OptionalString(args, "workflow_id", "")
	if err != nil {
		return nil, err
	}
	req := &appworkflow.OpenAPIClearChatContextRequest{ConversationID: mcpserverinfra.UnwrapID(convID)}
	if strings.TrimSpace(wfID) != "" {
		req.WorkflowID = mcpserverinfra.UnwrapID(wfID)
	}
	resp, err := clearChatContextFn(ctx, req)
	if err != nil {
		return nil, newUpstreamToolError(ctx, err)
	}
	if resp == nil || resp.Data == nil {
		return nil, newUpstreamToolError(ctx, errors.New("empty clear_chat_context response"))
	}
	return resp.Data, nil
}

func handleListDatasets(ctx context.Context, args map[string]any) (any, error) {
	name, err := mcpserverinfra.OptionalString(args, "name", "")
	if err != nil {
		return nil, err
	}
	pageNum, err := mcpserverinfra.OptionalInt(args, "page_num", 1)
	if err != nil {
		return nil, err
	}
	pageSize, err := mcpserverinfra.OptionalInt(args, "page_size", 20)
	if err != nil {
		return nil, err
	}
	if pageNum < 1 {
		return nil, mcpserverinfra.NewInvalidParamsError("page_num must be >= 1")
	}
	if pageSize < 1 || pageSize > 100 {
		return nil, mcpserverinfra.NewInvalidParamsError("page_size must be between 1 and 100")
	}
	resp, err := listDatasetsFn(ctx, &appknowledge.OpenAPIListDatasetsRequest{
		Name:     name,
		PageNum:  int32(pageNum),
		PageSize: int32(pageSize),
	})
	if err != nil {
		return nil, newUpstreamToolError(ctx, err)
	}
	if resp == nil || resp.Data == nil {
		return nil, newUpstreamToolError(ctx, errors.New("empty list_datasets response"))
	}
	if resp.Data.DatasetList == nil {
		resp.Data.DatasetList = []*appknowledge.OpenAPIDatasetItem{}
	}
	return resp.Data, nil
}

func handleListDatasetVersions(ctx context.Context, args map[string]any) (any, error) {
	rawID, err := mcpserverinfra.RequiredString(args, "dataset_id")
	if err != nil {
		return nil, err
	}
	datasetID := mcpserverinfra.UnwrapID(rawID)
	if !digitsRE.MatchString(datasetID) {
		return nil, mcpserverinfra.NewInvalidParamsError("dataset_id must be a numeric string")
	}
	if n, pErr := strconv.ParseInt(datasetID, 10, 64); pErr != nil || n <= 0 {
		return nil, mcpserverinfra.NewInvalidParamsError("dataset_id must be a positive numeric string")
	}
	pageNum, err := mcpserverinfra.OptionalInt(args, "page_num", 1)
	if err != nil {
		return nil, err
	}
	pageSize, err := mcpserverinfra.OptionalInt(args, "page_size", 20)
	if err != nil {
		return nil, err
	}
	if pageNum < 1 || pageSize < 1 || pageSize > 100 {
		return nil, mcpserverinfra.NewInvalidParamsError("page_num must be >= 1 and page_size must be between 1 and 100")
	}
	resp, err := listDatasetVersionsFn(ctx, &appknowledge.OpenAPIListDatasetVersionsRequest{
		DatasetID: datasetID,
		PageNum:   int32(pageNum),
		PageSize:  int32(pageSize),
	})
	if err != nil {
		return nil, newUpstreamToolError(ctx, err)
	}
	if resp == nil || resp.Data == nil {
		return nil, newUpstreamToolError(ctx, errors.New("empty list_dataset_versions response"))
	}
	if resp.Data.Versions == nil {
		resp.Data.Versions = []*appknowledge.OpenAPIDatasetVersionItem{}
	}
	return resp.Data, nil
}

var (
	digitsRE = regexp.MustCompile(`^\d+$`)
	semverRE = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)
)

func isValidVersionSelector(v string) bool {
	return v == "latest" || v == "external" || semverRE.MatchString(v)
}

func handleRetrieveDataset(ctx context.Context, args map[string]any) (any, error) {
	kidRaw, err := mcpserverinfra.RequiredString(args, "knowledge_id")
	if err != nil {
		return nil, err
	}
	kidUnwrapped := mcpserverinfra.UnwrapID(kidRaw)
	baseID := kidUnwrapped
	inlineVer := ""
	hasInline := false
	if idx := strings.Index(kidUnwrapped, "@"); idx >= 0 {
		hasInline = true
		baseID = strings.TrimSpace(kidUnwrapped[:idx])
		inlineVer = strings.TrimSpace(kidUnwrapped[idx+1:])
	}
	if !digitsRE.MatchString(baseID) {
		return nil, mcpserverinfra.NewInvalidParamsError("knowledge_id must be a numeric string or '<id>@<version>'")
	}
	if n, pErr := strconv.ParseInt(baseID, 10, 64); pErr != nil || n <= 0 {
		return nil, mcpserverinfra.NewInvalidParamsError("knowledge_id must be a positive numeric string")
	}
	if hasInline && !isValidVersionSelector(inlineVer) {
		return nil, mcpserverinfra.NewInvalidParamsError("inline version in knowledge_id must be 'latest', 'external', or 'vX.Y.Z' (draft is forbidden)")
	}

	ver, err := mcpserverinfra.OptionalString(args, "version", "latest")
	if err != nil {
		return nil, err
	}
	ver = strings.TrimSpace(ver)
	if ver == "" {
		ver = "latest"
	}
	if !isValidVersionSelector(ver) {
		return nil, mcpserverinfra.NewInvalidParamsError("version must be 'latest', 'external', or 'vX.Y.Z' (draft is forbidden)")
	}
	if hasInline && ver == "latest" {
		ver = inlineVer
	}

	query, err := mcpserverinfra.RequiredString(args, "query")
	if err != nil {
		return nil, err
	}
	topK, err := mcpserverinfra.OptionalInt(args, "top_k", 5)
	if err != nil {
		return nil, err
	}
	if topK < 1 || topK > 50 {
		return nil, mcpserverinfra.NewInvalidParamsError("top_k must be between 1 and 50")
	}
	scoreThreshold, err := mcpserverinfra.OptionalFloat(args, "score_threshold", 0)
	if err != nil {
		return nil, err
	}
	if scoreThreshold < 0 || scoreThreshold > 1 {
		return nil, mcpserverinfra.NewInvalidParamsError("score_threshold must be between 0 and 1")
	}

	searchType := ""
	searchTypeExplicit := false
	if rawST, exists := args["search_type"]; exists && rawST != nil {
		searchTypeExplicit = true
		st, ok := rawST.(string)
		if !ok {
			return nil, mcpserverinfra.NewInvalidParamsError("参数 search_type 类型错误，应为 string")
		}
		searchType = st
		if searchType != "hybrid" && searchType != "semantic" && searchType != "full_text" {
			return nil, mcpserverinfra.NewInvalidParamsError("search_type must be one of: hybrid, semantic, full_text")
		}
	}
	enableRerank, err := mcpserverinfra.OptionalBool(args, "enable_rerank", false)
	if err != nil {
		return nil, err
	}
	if searchTypeExplicit && searchType != "semantic" && !enableRerank && scoreThreshold != 0 {
		return nil, mcpserverinfra.NewInvalidParamsError("non-zero score_threshold is only allowed for search_type='semantic' (without rerank) or when enable_rerank=True")
	}

	resp, err := retrieveDatasetFn(ctx, &appknowledge.OpenAPIRetrieveDatasetRequest{
		KnowledgeID: baseID,
		Version:     ver,
		Query:       query,
		RetrievalSetting: &appknowledge.OpenAPIRetrievalSetting{
			TopK:           ptr.Of(topK),
			ScoreThreshold: ptr.Of(scoreThreshold),
		},
		SearchType:   searchType,
		EnableRerank: enableRerank,
	})
	if err != nil {
		return nil, newUpstreamToolError(ctx, err)
	}
	if resp == nil {
		return nil, newUpstreamToolError(ctx, errors.New("empty retrieve_dataset response"))
	}
	if resp.Records == nil {
		resp.Records = []*appknowledge.OpenAPIRetrieveRecord{}
	}
	return resp, nil
}

func newUpstreamToolError(ctx context.Context, err error) error {
	logID := mcpserverinfra.LogIDFromContext(ctx)
	code := int64(0)
	msg := err.Error()
	var statusErr errorx.StatusError
	if errors.As(err, &statusErr) && statusErr != nil {
		code = int64(statusErr.Code())
		if s := strings.TrimSpace(statusErr.Msg()); s != "" {
			msg = s
		}
	}
	msg = appworkflow.SanitizeExternalErrorMessage(msg)
	if msg == "" {
		msg = "upstream request failed"
	}
	payload := map[string]any{
		"code":      code,
		"msg":       msg,
		"error_msg": msg,
		"logid":     logID,
	}
	return &mcpserverinfra.ToolError{Payload: payload, Message: msg}
}
