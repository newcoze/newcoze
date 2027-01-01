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

package workflow

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"

	"github.com/newcoze/newcoze/backend/api/model/workflow"
	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	"github.com/newcoze/newcoze/backend/bizpkg/debugutil"
	crossagentrun "github.com/newcoze/newcoze/backend/crossdomain/agentrun"
	crossconversation "github.com/newcoze/newcoze/backend/crossdomain/conversation"
	convmodel "github.com/newcoze/newcoze/backend/crossdomain/conversation/model"
	crossmessage "github.com/newcoze/newcoze/backend/crossdomain/message"
	message "github.com/newcoze/newcoze/backend/crossdomain/message/model"
	crossupload "github.com/newcoze/newcoze/backend/crossdomain/upload"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	agententity "github.com/newcoze/newcoze/backend/domain/conversation/agentrun/entity"
	conventity "github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	"github.com/newcoze/newcoze/backend/domain/openauth/openapiauth"
	"github.com/newcoze/newcoze/backend/domain/permission"
	uploadservice "github.com/newcoze/newcoze/backend/domain/upload/service"
	domainworkflow "github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/pkg/lang/ternary"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/pkg/safego"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
	"github.com/newcoze/newcoze/backend/types/consts"
	"github.com/newcoze/newcoze/backend/types/errno"
)

// ---------------- Common OpenAPI v1 Types ----------------

type OpenAPIDetail struct {
	LogID string `json:"logid,omitempty"`
}

type OpenAPIUsage struct {
	InputCount  int64 `json:"input_count"`
	OutputCount int64 `json:"output_count"`
	TokenCount  int64 `json:"token_count"`
}

type OpenAPIInterruptData struct {
	EventID            string         `json:"event_id"`
	Type               int64          `json:"type"`
	Data               string         `json:"data"`
	RequiredParameters map[string]any `json:"required_parameters,omitempty"`
}

func openAPIDetailFromCtx(ctx context.Context) *OpenAPIDetail {
	if v, ok := ctx.Value(consts.CtxLogIDKey).(string); ok && v != "" {
		return &OpenAPIDetail{LogID: v}
	}
	return nil
}

func formatWorkflowMode(m workflow.WorkflowMode) string {
	if m == workflow.WorkflowMode_ChatFlow {
		return "chatflow"
	}
	return "workflow"
}

func parseWorkflowParameters(raw any) (map[string]any, error) {
	if raw == nil {
		return make(map[string]any), nil
	}
	switch v := raw.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return make(map[string]any), nil
		}
		out := make(map[string]any)
		if err := sonic.UnmarshalString(trimmed, &out); err != nil {
			return nil, vo.WrapError(errno.ErrInvalidParameter, errors.New("invalid parameters format: parameters must be a valid JSON object string"))
		}
		return out, nil
	case map[string]any:
		return v, nil
	default:
		return nil, vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("invalid parameters type: expected JSON object or JSON object string, got %T", raw))
	}
}

func buildInterruptData(executeID int64, ie *entity.InterruptEvent) *OpenAPIInterruptData {
	if ie == nil {
		return nil
	}
	data := &OpenAPIInterruptData{
		EventID: fmt.Sprintf("%d/%d", executeID, ie.ID),
		Type:    int64(ie.EventType),
		Data:    ie.InterruptData,
	}
	if ie.EventType == entity.InterruptEventInput && ie.InterruptData != "" {
		if reqParams := parseRequiredInputParams(ie.InterruptData); len(reqParams) > 0 {
			data.RequiredParameters = reqParams
		}
	}
	return data
}

func parseRequiredInputParams(interruptData string) map[string]any {
	var wrapper struct {
		Content string `json:"content"`
	}
	if err := sonic.UnmarshalString(interruptData, &wrapper); err != nil || wrapper.Content == "" {
		return nil
	}
	var fields []struct {
		Type        string `json:"type"`
		Name        string `json:"name"`
		Required    bool   `json:"required"`
		Description string `json:"description"`
	}
	if err := sonic.UnmarshalString(wrapper.Content, &fields); err != nil || len(fields) == 0 {
		return nil
	}
	res := make(map[string]any, len(fields))
	for _, f := range fields {
		if f.Name == "" {
			continue
		}
		entry := map[string]any{
			"type":     f.Type,
			"required": f.Required,
		}
		if f.Description != "" {
			entry["description"] = f.Description
		}
		res[f.Name] = entry
	}
	return res
}

// ---------------- 1. GET /v1/workflows ----------------

type OpenAPIListWorkflowsRequest struct {
	WorkflowMode string
	PageNum      int32
	PageSize     int32
}

type OpenAPIWorkflowSummary struct {
	WorkflowID    string `json:"workflow_id"`
	WorkflowName  string `json:"workflow_name"`
	WorkflowMode  string `json:"workflow_mode"`
	Description   string `json:"description"`
	LatestVersion string `json:"latest_version"`
}

type OpenAPIListWorkflowsData struct {
	Items      []*OpenAPIWorkflowSummary `json:"items"`
	HasMore    bool                      `json:"has_more"`
	TotalCount int64                     `json:"total_count"`
}

type OpenAPIListWorkflowsResponse struct {
	Code   int64                     `json:"code"`
	Msg    string                    `json:"msg"`
	Data   *OpenAPIListWorkflowsData `json:"data"`
	Detail *OpenAPIDetail            `json:"detail,omitempty"`
}

func (w *ApplicationService) OpenAPIListWorkflows(ctx context.Context, req *OpenAPIListWorkflowsRequest) (
	_ *OpenAPIListWorkflowsResponse, err error,
) {
	defer func() {
		if panicErr := recover(); panicErr != nil {
			err = safego.NewPanicErr(panicErr, debug.Stack())
		}
		if err != nil {
			err = vo.WrapIfNeeded(errno.ErrWorkflowOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
		}
	}()

	apiKeyInfo := ctxutil.GetApiAuthFromCtx(ctx)
	if apiKeyInfo == nil || !apiKeyInfo.HasValidSpaceBinding() {
		return nil, vo.NewError(errno.ErrUserAuthenticationFailed)
	}

	pageNum := req.PageNum
	if pageNum <= 0 {
		pageNum = 1
	}
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	mq := vo.MetaQuery{
		NeedTotalNumber: true,
		DescByUpdate:    true,
		Page: &vo.Page{
			Page: pageNum,
			Size: pageSize,
		},
	}
	if !apiKeyInfo.AllSpaces {
		spaceIDs := apiKeyInfo.EffectiveSpaceIDs()
		if len(spaceIDs) == 1 {
			mq.SpaceID = ptr.Of(spaceIDs[0])
		} else {
			mq.SpaceIDs = spaceIDs
		}
	}

	switch strings.ToLower(strings.TrimSpace(req.WorkflowMode)) {
	case "":
		// all modes
	case "workflow":
		mq.Mode = ptr.Of(workflow.WorkflowMode_Workflow)
	case "chatflow":
		mq.Mode = ptr.Of(workflow.WorkflowMode_ChatFlow)
	default:
		return nil, vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("invalid workflow_mode %q: must be workflow or chatflow", req.WorkflowMode))
	}

	// Only published workflows are exposed to runtime API callers. Drafts stay
	// private to the workspace editor regardless of query parameters.
	mq.PublishStatus = ptr.Of(vo.HasPublished)

	wfs, total, err := GetWorkflowDomainSVC().MGet(ctx, &vo.MGetPolicy{
		MetaQuery: mq,
		MetaOnly:  true,
	})
	if err != nil {
		return nil, err
	}

	items := make([]*OpenAPIWorkflowSummary, 0, len(wfs))
	for _, wf := range wfs {
		items = append(items, &OpenAPIWorkflowSummary{
			WorkflowID:    strconv.FormatInt(wf.ID, 10),
			WorkflowName:  wf.Name,
			WorkflowMode:  formatWorkflowMode(wf.Mode),
			Description:   wf.Desc,
			LatestVersion: wf.GetLatestVersion(),
		})
	}

	hasMore := int64(pageNum)*int64(pageSize) < total
	return &OpenAPIListWorkflowsResponse{
		Code: 0,
		Msg:  "",
		Data: &OpenAPIListWorkflowsData{
			Items:      items,
			HasMore:    hasMore,
			TotalCount: total,
		},
		Detail: openAPIDetailFromCtx(ctx),
	}, nil
}

// ---------------- 2. GET /v1/workflows/:workflow_id ----------------

type OpenAPIGetWorkflowInfoV1Request struct {
	WorkflowID         string
	IncludeInputOutput bool
	IsDebug            bool
}

type OpenAPIParameterSchema struct {
	Type         string                             `json:"type"`
	Required     bool                               `json:"required"`
	Description  string                             `json:"description,omitempty"`
	DefaultValue any                                `json:"default_value,omitempty"`
	Properties   map[string]*OpenAPIParameterSchema `json:"properties,omitempty"`
	Items        *OpenAPIParameterSchema            `json:"items,omitempty"`
}

type OpenAPIWorkflowInputSchema struct {
	Parameters map[string]*OpenAPIParameterSchema `json:"parameters"`
}

type OpenAPIWorkflowOutputSchema struct {
	TerminatePlan string                             `json:"terminate_plan"`
	Parameters    map[string]*OpenAPIParameterSchema `json:"parameters,omitempty"`
	Content       string                             `json:"content,omitempty"`
}

type OpenAPIGetWorkflowInfoData struct {
	WorkflowDetail *OpenAPIWorkflowSummary      `json:"workflow_detail"`
	Input          *OpenAPIWorkflowInputSchema  `json:"input,omitempty"`
	Output         *OpenAPIWorkflowOutputSchema `json:"output,omitempty"`
}

type OpenAPIGetWorkflowInfoV1Response struct {
	Code   int64                       `json:"code"`
	Msg    string                      `json:"msg"`
	Data   *OpenAPIGetWorkflowInfoData `json:"data"`
	Detail *OpenAPIDetail              `json:"detail,omitempty"`
}

func namedTypeInfoToSchema(t *vo.NamedTypeInfo) *OpenAPIParameterSchema {
	if t == nil {
		return nil
	}
	s := &OpenAPIParameterSchema{
		Type:        string(t.Type),
		Required:    t.Required,
		Description: t.Desc,
	}
	if len(t.Properties) > 0 {
		s.Properties = make(map[string]*OpenAPIParameterSchema, len(t.Properties))
		for _, prop := range t.Properties {
			if prop != nil && prop.Name != "" {
				s.Properties[prop.Name] = namedTypeInfoToSchema(prop)
			}
		}
	}
	if t.ElemTypeInfo != nil {
		s.Items = namedTypeInfoToSchema(t.ElemTypeInfo)
	}
	return s
}

func extractCanvasIOSchema(wf *entity.Workflow) (*OpenAPIWorkflowInputSchema, *OpenAPIWorkflowOutputSchema) {
	inputSchema := &OpenAPIWorkflowInputSchema{
		Parameters: make(map[string]*OpenAPIParameterSchema),
	}
	for _, p := range wf.InputParams {
		if p != nil && p.Name != "" {
			inputSchema.Parameters[p.Name] = namedTypeInfoToSchema(p)
		}
	}

	outputSchema := &OpenAPIWorkflowOutputSchema{
		TerminatePlan: "return_variables",
		Parameters:    make(map[string]*OpenAPIParameterSchema),
	}
	for _, p := range wf.OutputParams {
		if p != nil && p.Name != "" {
			outputSchema.Parameters[p.Name] = namedTypeInfoToSchema(p)
		}
	}

	if wf.Canvas != "" {
		var canvas vo.Canvas
		if err := sonic.UnmarshalString(wf.Canvas, &canvas); err == nil {
			for _, n := range canvas.Nodes {
				if n == nil || n.Data == nil {
					continue
				}
				if n.Type == entity.NodeTypeEntry.IDStr() {
					for _, rawOut := range n.Data.Outputs {
						if v, err := vo.ParseVariable(rawOut); err == nil && v != nil {
							if param, ok := inputSchema.Parameters[v.Name]; ok && v.DefaultValue != nil {
								param.DefaultValue = v.DefaultValue
							}
						}
					}
				} else if n.Type == entity.NodeTypeExit.IDStr() && n.Data.Inputs != nil {
					if n.Data.Inputs.Exit != nil && n.Data.Inputs.Exit.TerminatePlan != nil && *n.Data.Inputs.Exit.TerminatePlan == vo.UseAnswerContent {
						outputSchema.TerminatePlan = "use_answer_content"
					}
					if n.Data.Inputs.OutputEmitter != nil && n.Data.Inputs.OutputEmitter.Content != nil && n.Data.Inputs.OutputEmitter.Content.Value != nil {
						if cStr, ok := n.Data.Inputs.OutputEmitter.Content.Value.Content.(string); ok {
							outputSchema.Content = cStr
						}
					}
				}
			}
		}
	}

	return inputSchema, outputSchema
}

func (w *ApplicationService) OpenAPIGetWorkflowInfoV1(ctx context.Context, req *OpenAPIGetWorkflowInfoV1Request) (
	_ *OpenAPIGetWorkflowInfoV1Response, err error,
) {
	defer func() {
		if panicErr := recover(); panicErr != nil {
			err = safego.NewPanicErr(panicErr, debug.Stack())
		}
		if err != nil {
			err = vo.WrapIfNeeded(errno.ErrWorkflowOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
		}
	}()

	apiKeyInfo := ctxutil.GetApiAuthFromCtx(ctx)
	if apiKeyInfo == nil || !apiKeyInfo.HasValidSpaceBinding() {
		return nil, vo.NewError(errno.ErrUserAuthenticationFailed)
	}
	if req.IsDebug && apiKeyInfo.ID < openapiauth.WebImpersonationIDBase {
		return nil, ErrOpenAPIDebugForbidden
	}
	wfID, err := parseRequiredID("workflow_id", req.WorkflowID)
	if err != nil {
		return nil, err
	}

	meta, err := GetWorkflowDomainSVC().Get(ctx, &vo.GetPolicy{
		ID:       wfID,
		MetaOnly: true,
	})
	if err != nil {
		return nil, err
	}
	if !apiKeyInfo.HasSpaceAccess(meta.SpaceID) {
		return nil, permission.ErrSpaceMismatch
	}
	if !req.IsDebug && (meta.LatestPublishedVersion == nil || *meta.LatestPublishedVersion == "") {
		return nil, vo.NewError(errno.ErrWorkflowNotPublished)
	}

	wf := meta
	if req.IncludeInputOutput {
		qType := workflowModel.FromDraft
		if !req.IsDebug && meta.LatestPublishedVersion != nil {
			qType = workflowModel.FromLatestVersion
		}
		fullWf, gErr := GetWorkflowDomainSVC().Get(ctx, &vo.GetPolicy{
			ID:    wfID,
			QType: qType,
		})
		if gErr != nil {
			return nil, gErr
		}
		wf = fullWf
	}

	data := &OpenAPIGetWorkflowInfoData{
		WorkflowDetail: &OpenAPIWorkflowSummary{
			WorkflowID:    strconv.FormatInt(wf.ID, 10),
			WorkflowName:  wf.Name,
			WorkflowMode:  formatWorkflowMode(wf.Mode),
			Description:   wf.Desc,
			LatestVersion: wf.GetLatestVersion(),
		},
	}

	if req.IncludeInputOutput {
		data.Input, data.Output = extractCanvasIOSchema(wf)
	}

	return &OpenAPIGetWorkflowInfoV1Response{
		Code:   0,
		Msg:    "",
		Data:   data,
		Detail: openAPIDetailFromCtx(ctx),
	}, nil
}

// ---------------- 3. POST /v1/workflows/run ----------------

type OpenAPIRunRequest struct {
	WorkflowID      string `json:"workflow_id"`
	Parameters      any    `json:"parameters,omitempty"`
	IsAsync         bool   `json:"is_async,omitempty"`
	WorkflowVersion string `json:"workflow_version,omitempty"`
}

type OpenAPIRunResponse struct {
	Code          int64                 `json:"code"`
	Msg           string                `json:"msg"`
	Data          string                `json:"data,omitempty"`
	ExecuteID     string                `json:"execute_id,omitempty"`
	DebugURL      string                `json:"debug_url,omitempty"`
	Usage         *OpenAPIUsage         `json:"usage,omitempty"`
	InterruptData *OpenAPIInterruptData `json:"interrupt_data,omitempty"`
	Detail        *OpenAPIDetail        `json:"detail,omitempty"`
}

func (w *ApplicationService) formatSyncExecutionResponse(ctx context.Context, wfExe *entity.WorkflowExecution, tPlan vo.TerminatePlan) (*OpenAPIRunResponse, error) {
	resp := &OpenAPIRunResponse{
		Code:      0,
		Msg:       "",
		ExecuteID: strconv.FormatInt(wfExe.ID, 10),
		DebugURL:  debugutil.GetWorkflowDebugURL(ctx, wfExe.WorkflowID, wfExe.SpaceID, wfExe.ID),
		Detail:    openAPIDetailFromCtx(ctx),
	}
	if wfExe.TokenInfo != nil {
		resp.Usage = &OpenAPIUsage{
			InputCount:  wfExe.TokenInfo.InputTokens,
			OutputCount: wfExe.TokenInfo.OutputTokens,
			TokenCount:  wfExe.TokenInfo.InputTokens + wfExe.TokenInfo.OutputTokens,
		}
	}

	if wfExe.Status == entity.WorkflowInterrupted {
		if len(wfExe.InterruptEvents) > 0 {
			resp.InterruptData = buildInterruptData(wfExe.ID, wfExe.InterruptEvents[0])
		}
		return resp, nil
	}

	if wfExe.Output != nil {
		if tPlan == vo.ReturnVariables {
			resp.Data = *wfExe.Output
		} else {
			answerOutput := map[string]any{
				"content_type":   1,
				"data":           *wfExe.Output,
				"type_for_model": 2,
			}
			answerOutputStr, err := sonic.MarshalString(answerOutput)
			if err != nil {
				return nil, err
			}
			resp.Data = answerOutputStr
		}
	}
	return resp, nil
}

func (w *ApplicationService) OpenAPIRunV1(ctx context.Context, req *OpenAPIRunRequest) (
	_ *OpenAPIRunResponse, err error,
) {
	defer func() {
		if panicErr := recover(); panicErr != nil {
			err = safego.NewPanicErr(panicErr, debug.Stack())
		}
		if err != nil {
			err = vo.WrapIfNeeded(errno.ErrWorkflowExecuteFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
		}
	}()

	apiKeyInfo := ctxutil.GetApiAuthFromCtx(ctx)
	if apiKeyInfo == nil || !apiKeyInfo.HasValidSpaceBinding() {
		return nil, vo.NewError(errno.ErrUserAuthenticationFailed)
	}
	wfID, err := parseRequiredID("workflow_id", req.WorkflowID)
	if err != nil {
		return nil, err
	}
	parameters, err := parseWorkflowParameters(req.Parameters)
	if err != nil {
		return nil, err
	}

	meta, err := GetWorkflowDomainSVC().Get(ctx, &vo.GetPolicy{
		ID:       wfID,
		MetaOnly: true,
	})
	if err != nil {
		return nil, err
	}
	if !apiKeyInfo.HasSpaceAccess(meta.SpaceID) {
		return nil, permission.ErrSpaceMismatch
	}
	if meta.LatestPublishedVersion == nil || *meta.LatestPublishedVersion == "" {
		return nil, vo.NewError(errno.ErrWorkflowNotPublished)
	}

	version := *meta.LatestPublishedVersion
	locator := workflowModel.FromLatestVersion
	if v := strings.TrimSpace(req.WorkflowVersion); v != "" {
		version = v
		locator = workflowModel.FromSpecificVersion
	}

	exeCfg := workflowModel.ExecuteConfig{
		ID:            meta.ID,
		SpaceID:       meta.SpaceID,
		APIKeyID:      apiKeyInfo.ID,
		From:          locator,
		Version:       version,
		Operator:      0,
		Mode:          workflowModel.ExecuteModeRelease,
		ConnectorID:   consts.NewcozeConnectorID,
		InputFailFast: true,
		BizType:       workflowModel.BizTypeWorkflow,
	}

	if req.IsAsync {
		exeCfg.SyncPattern = workflowModel.SyncPatternAsync
		exeCfg.TaskType = workflowModel.TaskTypeBackground
		exeID, err := GetWorkflowDomainSVC().AsyncExecute(ctx, exeCfg, parameters)
		if err != nil {
			return nil, err
		}
		return &OpenAPIRunResponse{
			Code:      0,
			Msg:       "",
			ExecuteID: strconv.FormatInt(exeID, 10),
			DebugURL:  debugutil.GetWorkflowDebugURL(ctx, meta.ID, meta.SpaceID, exeID),
			Detail:    openAPIDetailFromCtx(ctx),
		}, nil
	}

	exeCfg.SyncPattern = workflowModel.SyncPatternSync
	exeCfg.TaskType = workflowModel.TaskTypeForeground
	wfExe, tPlan, err := GetWorkflowDomainSVC().SyncExecute(ctx, exeCfg, parameters)
	if err != nil {
		return nil, err
	}
	return w.formatSyncExecutionResponse(ctx, wfExe, tPlan)
}

// ---------------- 4. POST /v1/workflows/stream_run ----------------

type OpenAPIStreamEvent struct {
	ID            string                `json:"-"`
	Event         string                `json:"-"`
	Content       *string               `json:"content,omitempty"`
	ContentType   *string               `json:"content_type,omitempty"`
	NodeSeqID     *string               `json:"node_seq_id,omitempty"`
	NodeID        *string               `json:"node_id,omitempty"`
	NodeIsFinish  *bool                 `json:"node_is_finish,omitempty"`
	NodeType      *string               `json:"node_type,omitempty"`
	NodeTitle     *string               `json:"node_title,omitempty"`
	Usage         *OpenAPIUsage         `json:"usage,omitempty"`
	DebugURL      *string               `json:"debug_url,omitempty"`
	ErrorCode     *int64                `json:"error_code,omitempty"`
	ErrorMessage  *string               `json:"error_message,omitempty"`
	InterruptData *OpenAPIInterruptData `json:"interrupt_data,omitempty"`
	LogID         string                `json:"logid,omitempty"`
}

func convertStreamEventV1(ctx context.Context, workflowID, initSpaceID int64) func(*entity.Message) (*OpenAPIStreamEvent, error) {
	var (
		messageID  = 0
		nodeID2Seq = make(map[string]int)
		executeID  int64
		spaceID    = initSpaceID
	)
	logID, _ := ctx.Value(consts.CtxLogIDKey).(string)
	return func(msg *entity.Message) (*OpenAPIStreamEvent, error) {
		var res *OpenAPIStreamEvent
		if msg.StateMessage != nil {
			if msg.StateMessage.ExecuteID > 0 && executeID == 0 {
				executeID = msg.StateMessage.ExecuteID
			}
			if executeID > 0 && executeID != msg.StateMessage.ExecuteID {
				return nil, schema.ErrNoValue
			}
			if msg.StateMessage.SpaceID > 0 {
				spaceID = msg.StateMessage.SpaceID
			}
			switch msg.StateMessage.Status {
			case entity.WorkflowSuccess:
				res = &OpenAPIStreamEvent{
					ID:       strconv.Itoa(messageID),
					Event:    string(DoneEvent),
					DebugURL: ptr.Of(debugutil.GetWorkflowDebugURL(ctx, workflowID, spaceID, executeID)),
				}
			case entity.WorkflowFailed, entity.WorkflowCancel:
				var wfe vo.WorkflowError
				debugURL := debugutil.GetWorkflowDebugURL(ctx, workflowID, spaceID, executeID)
				if msg.StateMessage.LastError != nil && errors.As(msg.StateMessage.LastError, &wfe) {
					msgText := SanitizeExternalErrorMessage(SpecificErrorMessage(msg.StateMessage.LastError))
					if msgText == "" {
						msgText = SanitizeExternalErrorMessage(wfe.Msg())
					}
					if msgText == "" {
						msgText = "workflow execution failed"
					}
					res = &OpenAPIStreamEvent{
						ID:           strconv.Itoa(messageID),
						Event:        string(ErrEvent),
						ErrorCode:    ptr.Of(int64(wfe.OpenAPICode())),
						ErrorMessage: ptr.Of(msgText),
						DebugURL:     ptr.Of(debugURL),
						LogID:        logID,
					}
				} else {
					errMsg := "workflow execution failed"
					if msg.StateMessage.LastError != nil {
						errMsg = SpecificErrorMessage(msg.StateMessage.LastError)
					}
					res = &OpenAPIStreamEvent{
						ID:           strconv.Itoa(messageID),
						Event:        string(ErrEvent),
						ErrorCode:    ptr.Of(int64(errno.ErrWorkflowExecuteFail)),
						ErrorMessage: ptr.Of(SanitizeExternalErrorMessage(errMsg)),
						DebugURL:     ptr.Of(debugURL),
						LogID:        logID,
					}
				}
			case entity.WorkflowInterrupted:
				ie := msg.StateMessage.InterruptEvent
				var intData *OpenAPIInterruptData
				if ie != nil {
					if ie.ToolInterruptEvent != nil {
						intData = &OpenAPIInterruptData{
							EventID: fmt.Sprintf("%d/%d", executeID, ie.ID),
							Type:    int64(ie.ToolInterruptEvent.EventType),
							Data:    ie.ToolInterruptEvent.InterruptData,
						}
					} else {
						intData = buildInterruptData(executeID, ie)
					}
				}
				res = &OpenAPIStreamEvent{
					ID:            strconv.Itoa(messageID),
					Event:         string(InterruptEvent),
					DebugURL:      ptr.Of(debugutil.GetWorkflowDebugURL(ctx, workflowID, spaceID, executeID)),
					InterruptData: intData,
				}
			case entity.WorkflowRunning:
				return nil, schema.ErrNoValue
			default:
				return nil, schema.ErrNoValue
			}
		}

		if msg.DataMessage != nil {
			if msg.DataMessage.ExecuteID > 0 && executeID == 0 {
				executeID = msg.DataMessage.ExecuteID
			}
			if executeID > 0 && msg.DataMessage.ExecuteID > 0 && executeID != msg.DataMessage.ExecuteID {
				return nil, schema.ErrNoValue
			}
			if msg.Type != entity.Answer {
				return nil, schema.ErrNoValue
			}
			res = &OpenAPIStreamEvent{
				ID:           strconv.Itoa(messageID),
				Event:        string(MessageEvent),
				NodeTitle:    ptr.Of(msg.NodeTitle),
				Content:      ptr.Of(msg.Content),
				ContentType:  ptr.Of("text"),
				NodeIsFinish: ptr.Of(msg.Last),
				NodeType:     ptr.Of(entity.NodeMetaByNodeType(msg.NodeType).GetDisplayKey()),
				NodeID:       ptr.Of(msg.NodeID),
			}
			if msg.DataMessage.Usage != nil {
				res.Usage = &OpenAPIUsage{
					InputCount:  msg.DataMessage.Usage.InputTokens,
					OutputCount: msg.DataMessage.Usage.OutputTokens,
					TokenCount:  msg.DataMessage.Usage.InputTokens + msg.DataMessage.Usage.OutputTokens,
				}
			}
			seq := nodeID2Seq[msg.NodeID]
			res.NodeSeqID = ptr.Of(strconv.Itoa(seq))
			nodeID2Seq[msg.NodeID] = seq + 1
		}
		if res == nil {
			return nil, schema.ErrNoValue
		}
		messageID++
		return res, nil
	}
}

func (w *ApplicationService) OpenAPIStreamRunV1(ctx context.Context, req *OpenAPIRunRequest) (
	_ *schema.StreamReader[*OpenAPIStreamEvent], err error,
) {
	defer func() {
		if panicErr := recover(); panicErr != nil {
			err = safego.NewPanicErr(panicErr, debug.Stack())
		}
		if err != nil {
			err = vo.WrapIfNeeded(errno.ErrWorkflowExecuteFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
		}
	}()

	apiKeyInfo := ctxutil.GetApiAuthFromCtx(ctx)
	if apiKeyInfo == nil || !apiKeyInfo.HasValidSpaceBinding() {
		return nil, vo.NewError(errno.ErrUserAuthenticationFailed)
	}
	wfID, err := parseRequiredID("workflow_id", req.WorkflowID)
	if err != nil {
		return nil, err
	}
	parameters, err := parseWorkflowParameters(req.Parameters)
	if err != nil {
		return nil, err
	}

	meta, err := GetWorkflowDomainSVC().Get(ctx, &vo.GetPolicy{
		ID:       wfID,
		MetaOnly: true,
	})
	if err != nil {
		return nil, err
	}
	if !apiKeyInfo.HasSpaceAccess(meta.SpaceID) {
		return nil, permission.ErrSpaceMismatch
	}
	if meta.LatestPublishedVersion == nil || *meta.LatestPublishedVersion == "" {
		return nil, vo.NewError(errno.ErrWorkflowNotPublished)
	}

	version := *meta.LatestPublishedVersion
	locator := workflowModel.FromLatestVersion
	if v := strings.TrimSpace(req.WorkflowVersion); v != "" {
		version = v
		locator = workflowModel.FromSpecificVersion
	}

	exeCfg := workflowModel.ExecuteConfig{
		ID:            meta.ID,
		SpaceID:       meta.SpaceID,
		APIKeyID:      apiKeyInfo.ID,
		From:          locator,
		Version:       version,
		Operator:      0,
		Mode:          workflowModel.ExecuteModeRelease,
		ConnectorID:   consts.NewcozeConnectorID,
		TaskType:      workflowModel.TaskTypeForeground,
		SyncPattern:   workflowModel.SyncPatternStream,
		InputFailFast: true,
		BizType:       workflowModel.BizTypeWorkflow,
	}

	sr, err := GetWorkflowDomainSVC().StreamExecute(ctx, exeCfg, parameters)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderWithConvert(sr, convertStreamEventV1(ctx, meta.ID, meta.SpaceID)), nil
}

// ---------------- 5 & 6. POST /v1/workflows/resume & /v1/workflows/stream_resume ----------------

type OpenAPIResumeRequest struct {
	WorkflowID    string `json:"workflow_id"`
	EventID       string `json:"event_id"`
	ResumeData    string `json:"resume_data"`
	InterruptType int32  `json:"interrupt_type"`
}

func (w *ApplicationService) parseAndValidateResume(ctx context.Context, req *OpenAPIResumeRequest) (*entity.ResumeRequest, *entity.WorkflowExecution, int64, int64, error) {
	apiKeyInfo := ctxutil.GetApiAuthFromCtx(ctx)
	if apiKeyInfo == nil || !apiKeyInfo.HasValidSpaceBinding() {
		return nil, nil, 0, 0, vo.NewError(errno.ErrUserAuthenticationFailed)
	}
	wfID, err := parseRequiredID("workflow_id", req.WorkflowID)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	trimmedEventID := strings.TrimSpace(req.EventID)
	if trimmedEventID == "" {
		return nil, nil, 0, 0, vo.WrapError(errno.ErrInvalidParameter, errors.New("parameter event_id is required"))
	}
	idSegments := strings.Split(trimmedEventID, "/")
	if len(idSegments) != 2 {
		return nil, nil, 0, 0, vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("invalid event_id format: %q (expected <execute_id>/<event_id>)", req.EventID))
	}
	executeID, err := strconv.ParseInt(strings.TrimSpace(idSegments[0]), 10, 64)
	if err != nil || executeID <= 0 {
		return nil, nil, 0, 0, vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("invalid event_id format: %q (invalid execute_id segment)", req.EventID))
	}
	eventID, err := strconv.ParseInt(strings.TrimSpace(idSegments[1]), 10, 64)
	if err != nil || eventID <= 0 {
		return nil, nil, 0, 0, vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("invalid event_id format: %q (invalid interrupt event id segment)", req.EventID))
	}

	meta, err := GetWorkflowDomainSVC().Get(ctx, &vo.GetPolicy{
		ID:       wfID,
		MetaOnly: true,
	})
	if err != nil {
		return nil, nil, 0, 0, err
	}
	if !apiKeyInfo.HasSpaceAccess(meta.SpaceID) {
		return nil, nil, 0, 0, permission.ErrSpaceMismatch
	}

	if domainworkflow.GetRepository() != nil {
		_, found, rErr := domainworkflow.GetRepository().GetWorkflowExecution(ctx, executeID)
		if rErr != nil {
			return nil, nil, 0, 0, rErr
		}
		if !found {
			return nil, nil, 0, 0, vo.WrapError(errno.ErrWorkflowNotFound, fmt.Errorf("event_id %s not found: execution %d does not exist", trimmedEventID, executeID))
		}
	}
	exeMeta, err := GetWorkflowDomainSVC().GetExecution(ctx, &entity.WorkflowExecution{
		ID: executeID,
	}, false)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	if !apiKeyInfo.HasSpaceAccess(exeMeta.SpaceID) {
		return nil, nil, 0, 0, permission.ErrSpaceMismatch
	}
	if exeMeta.WorkflowID != wfID {
		return nil, nil, 0, 0, vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("execute_id %d does not belong to workflow_id %d", executeID, wfID))
	}

	return &entity.ResumeRequest{
		ExecuteID:  executeID,
		EventID:    eventID,
		ResumeData: req.ResumeData,
	}, exeMeta, exeMeta.SpaceID, apiKeyInfo.ID, nil
}

func (w *ApplicationService) OpenAPIResumeV1(ctx context.Context, req *OpenAPIResumeRequest) (
	_ *OpenAPIRunResponse, err error,
) {
	defer func() {
		if panicErr := recover(); panicErr != nil {
			err = safego.NewPanicErr(panicErr, debug.Stack())
		}
		if err != nil {
			err = vo.WrapIfNeeded(errno.ErrWorkflowExecuteFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
		}
	}()

	resumeReq, exeMeta, spaceID, apiKeyID, err := w.parseAndValidateResume(ctx, req)
	if err != nil {
		return nil, err
	}

	exeCfg := workflowModel.ExecuteConfig{
		ID:          exeMeta.WorkflowID,
		SpaceID:     spaceID,
		APIKeyID:    apiKeyID,
		Operator:    0,
		Mode:        workflowModel.ExecuteModeRelease,
		ConnectorID: consts.NewcozeConnectorID,
		BizType:     workflowModel.BizTypeWorkflow,
	}

	if exeMeta.SyncPattern == workflowModel.SyncPatternAsync {
		exeCfg.SyncPattern = workflowModel.SyncPatternAsync
		exeCfg.TaskType = workflowModel.TaskTypeBackground
		if err := GetWorkflowDomainSVC().AsyncResume(ctx, resumeReq, exeCfg); err != nil {
			return nil, err
		}
		return &OpenAPIRunResponse{
			Code:      0,
			Msg:       "",
			ExecuteID: strconv.FormatInt(exeMeta.ID, 10),
			DebugURL:  debugutil.GetWorkflowDebugURL(ctx, exeMeta.WorkflowID, exeMeta.SpaceID, exeMeta.ID),
			Detail:    openAPIDetailFromCtx(ctx),
		}, nil
	}

	wfExe, tPlan, err := GetWorkflowDomainSVC().SyncResume(ctx, resumeReq, exeCfg)
	if err != nil {
		return nil, err
	}
	return w.formatSyncExecutionResponse(ctx, wfExe, tPlan)
}

func (w *ApplicationService) OpenAPIStreamResumeV1(ctx context.Context, req *OpenAPIResumeRequest) (
	_ *schema.StreamReader[*OpenAPIStreamEvent], err error,
) {
	defer func() {
		if panicErr := recover(); panicErr != nil {
			err = safego.NewPanicErr(panicErr, debug.Stack())
		}
		if err != nil {
			err = vo.WrapIfNeeded(errno.ErrWorkflowExecuteFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
		}
	}()

	resumeReq, exeMeta, spaceID, apiKeyID, err := w.parseAndValidateResume(ctx, req)
	if err != nil {
		return nil, err
	}

	sr, err := GetWorkflowDomainSVC().StreamResume(ctx, resumeReq, workflowModel.ExecuteConfig{
		ID:          exeMeta.WorkflowID,
		SpaceID:     spaceID,
		APIKeyID:    apiKeyID,
		Operator:    0,
		Mode:        workflowModel.ExecuteModeRelease,
		ConnectorID: consts.NewcozeConnectorID,
		BizType:     workflowModel.BizTypeWorkflow,
	})
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderWithConvert(sr, convertStreamEventV1(ctx, exeMeta.WorkflowID, spaceID)), nil
}

// ---------------- 7. GET /v1/workflows/:workflow_id/run_histories/:execute_id ----------------

type OpenAPIRunHistoryItem struct {
	ExecuteID     string        `json:"execute_id"`
	WorkflowID    string        `json:"workflow_id"`
	ExecuteStatus string        `json:"execute_status"`
	RunMode       int32         `json:"run_mode"`
	CreateTime    int64         `json:"create_time"`
	UpdateTime    int64         `json:"update_time"`
	Input         string        `json:"input"`
	Output        string        `json:"output"`
	Usage         *OpenAPIUsage `json:"usage,omitempty"`
	DebugURL      string        `json:"debug_url"`
	ErrorCode     string        `json:"error_code"`
	ErrorMessage  string        `json:"error_message"`
	LogID         string        `json:"logid"`
}

type OpenAPIRunHistoryResponse struct {
	Code   int64                    `json:"code"`
	Msg    string                   `json:"msg"`
	Data   []*OpenAPIRunHistoryItem `json:"data"`
	Detail *OpenAPIDetail           `json:"detail,omitempty"`
}

func (w *ApplicationService) OpenAPIGetWorkflowRunHistoryV1(ctx context.Context, workflowIDStr, executeIDStr string) (
	_ *OpenAPIRunHistoryResponse, err error,
) {
	defer func() {
		if panicErr := recover(); panicErr != nil {
			err = safego.NewPanicErr(panicErr, debug.Stack())
		}
		if err != nil {
			err = vo.WrapIfNeeded(errno.ErrWorkflowOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
		}
	}()

	apiKeyInfo := ctxutil.GetApiAuthFromCtx(ctx)
	if apiKeyInfo == nil || !apiKeyInfo.HasValidSpaceBinding() {
		return nil, vo.NewError(errno.ErrUserAuthenticationFailed)
	}
	wfID, err := parseRequiredID("workflow_id", workflowIDStr)
	if err != nil {
		return nil, err
	}
	execID, err := parseRequiredID("execute_id", executeIDStr)
	if err != nil {
		return nil, err
	}

	if domainworkflow.GetRepository() != nil {
		_, found, rErr := domainworkflow.GetRepository().GetWorkflowExecution(ctx, execID)
		if rErr != nil {
			return nil, rErr
		}
		if !found {
			return nil, vo.WrapError(errno.ErrWorkflowNotFound, fmt.Errorf("execute_id %d not found for workflow_id %d", execID, wfID))
		}
	}
	exe, err := GetWorkflowDomainSVC().GetExecution(ctx, &entity.WorkflowExecution{
		ID: execID,
	}, false)
	if err != nil {
		return nil, err
	}
	if !apiKeyInfo.HasSpaceAccess(exe.SpaceID) {
		return nil, permission.ErrSpaceMismatch
	}
	if exe.WorkflowID != wfID {
		return nil, vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("execute_id %d does not belong to workflow_id %d", execID, wfID))
	}

	updateTime := exe.CreatedAt.Unix()
	if exe.UpdatedAt != nil {
		updateTime = exe.UpdatedAt.Unix()
	}

	var runMode int32
	switch exe.SyncPattern {
	case workflowModel.SyncPatternSync:
		runMode = int32(workflow.WorkflowRunMode_Sync)
	case workflowModel.SyncPatternStream:
		runMode = int32(workflow.WorkflowRunMode_Stream)
	case workflowModel.SyncPatternAsync:
		runMode = int32(workflow.WorkflowRunMode_Async)
	}

	var usage *OpenAPIUsage
	if exe.TokenInfo != nil {
		usage = &OpenAPIUsage{
			InputCount:  exe.TokenInfo.InputTokens,
			OutputCount: exe.TokenInfo.OutputTokens,
			TokenCount:  exe.TokenInfo.InputTokens + exe.TokenInfo.OutputTokens,
		}
	}

	return &OpenAPIRunHistoryResponse{
		Code: 0,
		Msg:  "",
		Data: []*OpenAPIRunHistoryItem{
			{
				ExecuteID:     strconv.FormatInt(exe.ID, 10),
				WorkflowID:    strconv.FormatInt(exe.WorkflowID, 10),
				ExecuteStatus: workflow.WorkflowExeStatus(exe.Status).String(),
				RunMode:       runMode,
				CreateTime:    exe.CreatedAt.Unix(),
				UpdateTime:    updateTime,
				Input:         ptr.From(exe.Input),
				Output:        ptr.From(exe.Output),
				Usage:         usage,
				DebugURL:      debugutil.GetWorkflowDebugURL(ctx, exe.WorkflowID, exe.SpaceID, exe.ID),
				ErrorCode:     ptr.From(exe.ErrorCode),
				ErrorMessage:  SanitizeExternalErrorMessage(ptr.From(exe.FailReason)),
				LogID:         exe.LogID,
			},
		},
		Detail: openAPIDetailFromCtx(ctx),
	}, nil
}

// ---------------- 8. POST /v1/workflows/chat ----------------

type OpenAPIChatMessage struct {
	Content     string            `json:"content"`
	ContentType string            `json:"content_type,omitempty"`
	MetaData    map[string]string `json:"meta_data,omitempty"`
}

type OpenAPIChatRequest struct {
	WorkflowID       string                     `json:"workflow_id"`
	Message          *OpenAPIChatMessage        `json:"message"`
	ConversationID   string                     `json:"conversation_id,omitempty"`
	Parameters       any                        `json:"parameters,omitempty"`
	WorkflowVersion  string                     `json:"workflow_version,omitempty"`
	ExecuteMode      string                     `json:"execute_mode,omitempty"`
	SuggestReplyInfo *workflow.SuggestReplyInfo `json:"suggest_reply_info,omitempty"`
}

type OpenAPIChatSSEEvent struct {
	Event string
	Data  string
}

type chatObjectPart struct {
	Type    string  `json:"type"`
	Text    *string `json:"text,omitempty"`
	FileURL *string `json:"file_url,omitempty"`
	FileID  *string `json:"file_id,omitempty"`
}

func resolveObjectPartURL(ctx context.Context, spaceID int64, ct *chatObjectPart) (url string, uri string, name string, err error) {
	if ct.FileURL != nil && strings.TrimSpace(*ct.FileURL) != "" {
		return strings.TrimSpace(*ct.FileURL), "", "", nil
	}
	if ct.FileID != nil && strings.TrimSpace(*ct.FileID) != "" {
		fileID, pErr := strconv.ParseInt(strings.TrimSpace(*ct.FileID), 10, 64)
		if pErr != nil {
			return "", "", "", fmt.Errorf("invalid file_id %q: %w", *ct.FileID, pErr)
		}
		file, gErr := crossupload.DefaultSVC().GetFile(ctx, &uploadservice.GetFileRequest{ID: fileID})
		if gErr != nil {
			return "", "", "", gErr
		}
		if file.File == nil {
			return "", "", "", fmt.Errorf("file not found")
		}
		if err := permission.AssertResourceInSpace(file.File.SpaceID, spaceID); err != nil {
			return "", "", "", err
		}
		return file.File.Url, file.File.TosURI, file.File.Name, nil
	}
	return "", "", "", fmt.Errorf("invalid object_string item for type %q: text, file_url, or file_id required", ct.Type)
}

func chatMessageToUserInput(ctx context.Context, spaceID int64, msg *OpenAPIChatMessage) (string, error) {
	ct := msg.ContentType
	if ct == "" || ct == "text" {
		return msg.Content, nil
	}
	if ct != "object_string" {
		return "", fmt.Errorf("invalid message content_type %q", ct)
	}
	var parts []*chatObjectPart
	if err := sonic.UnmarshalString(msg.Content, &parts); err != nil {
		return "", err
	}
	texts := make([]string, 0)
	urls := make([]string, 0)
	for _, p := range parts {
		if p == nil {
			continue
		}
		if p.Text != nil && len(*p.Text) > 0 {
			texts = append(texts, *p.Text)
		} else if (p.FileURL != nil && *p.FileURL != "") || (p.FileID != nil && *p.FileID != "") {
			u, _, _, err := resolveObjectPartURL(ctx, spaceID, p)
			if err != nil {
				return "", err
			}
			urls = append(urls, u)
		}
	}
	return strings.Join(append(texts, urls...), ","), nil
}

func chatMessageToConvMessage(ctx context.Context, spaceID, workflowID, convID, apiKeyID, roundID, sectionID int64, msg *OpenAPIChatMessage) (*message.Message, error) {
	ct := msg.ContentType
	if ct == "" || ct == "text" {
		return &message.Message{
			Role:           schema.User,
			SpaceID:        spaceID,
			WorkflowID:     workflowID,
			ConversationID: convID,
			RunID:          roundID,
			ApiKeyID:       apiKeyID,
			Content:        msg.Content,
			ContentType:    message.ContentTypeText,
			MessageType:    message.MessageTypeQuestion,
			SectionID:      sectionID,
			Ext:            msg.MetaData,
		}, nil
	}
	if ct != "object_string" {
		return nil, fmt.Errorf("invalid message content_type %q", ct)
	}
	var parts []*chatObjectPart
	if err := sonic.UnmarshalString(msg.Content, &parts); err != nil {
		return nil, err
	}
	m := &message.Message{
		Role:           schema.User,
		MessageType:    message.MessageTypeQuestion,
		SpaceID:        spaceID,
		WorkflowID:     workflowID,
		ConversationID: convID,
		ApiKeyID:       apiKeyID,
		RunID:          roundID,
		ContentType:    message.ContentTypeMix,
		DisplayContent: msg.Content,
		MultiContent:   make([]*message.InputMetaData, 0, len(parts)),
		SectionID:      sectionID,
		Ext:            msg.MetaData,
	}
	for _, p := range parts {
		if p == nil {
			continue
		}
		if p.Text != nil {
			m.MultiContent = append(m.MultiContent, &message.InputMetaData{
				Type: message.InputTypeText,
				Text: *p.Text,
			})
		} else {
			u, uri, name, err := resolveObjectPartURL(ctx, spaceID, p)
			if err != nil {
				return nil, err
			}
			m.MultiContent = append(m.MultiContent, &message.InputMetaData{
				Type: message.InputType(p.Type),
				FileData: []*message.FileData{
					{
						Url:  u,
						URI:  uri,
						Name: name,
					},
				},
			})
		}
	}
	return m, nil
}

func chatMessageToSchemaMessage(ctx context.Context, spaceID int64, msg *OpenAPIChatMessage) (*schema.Message, error) {
	ct := msg.ContentType
	if ct == "" || ct == "text" {
		return &schema.Message{
			Role:    schema.User,
			Content: msg.Content,
		}, nil
	}
	if ct != "object_string" {
		return nil, fmt.Errorf("invalid message content_type %q", ct)
	}
	var parts []*chatObjectPart
	if err := sonic.UnmarshalString(msg.Content, &parts); err != nil {
		return nil, err
	}
	m := &schema.Message{
		Role:         schema.User,
		MultiContent: make([]schema.ChatMessagePart, 0, len(parts)),
	}
	for _, p := range parts {
		if p == nil {
			continue
		}
		if p.Text != nil {
			if len(*p.Text) == 0 {
				continue
			}
			m.MultiContent = append(m.MultiContent, schema.ChatMessagePart{
				Type: schema.ChatMessagePartTypeText,
				Text: *p.Text,
			})
		} else {
			u, _, _, err := resolveObjectPartURL(ctx, spaceID, p)
			if err != nil {
				return nil, err
			}
			switch p.Type {
			case "file":
				m.MultiContent = append(m.MultiContent, schema.ChatMessagePart{
					Type:    schema.ChatMessagePartTypeFileURL,
					FileURL: &schema.ChatMessageFileURL{URL: u},
				})
			case "image":
				m.MultiContent = append(m.MultiContent, schema.ChatMessagePart{
					Type:     schema.ChatMessagePartTypeImageURL,
					ImageURL: &schema.ChatMessageImageURL{URL: u},
				})
			case "audio":
				m.MultiContent = append(m.MultiContent, schema.ChatMessagePart{
					Type:     schema.ChatMessagePartTypeAudioURL,
					AudioURL: &schema.ChatMessageAudioURL{URL: u},
				})
			case "video":
				m.MultiContent = append(m.MultiContent, schema.ChatMessagePart{
					Type:     schema.ChatMessagePartTypeVideoURL,
					VideoURL: &schema.ChatMessageVideoURL{URL: u},
				})
			}
		}
	}
	return m, nil
}

func (w *ApplicationService) OpenAPIChatFlowRunV1(ctx context.Context, req *OpenAPIChatRequest) (
	_ *schema.StreamReader[[]*OpenAPIChatSSEEvent], err error,
) {
	defer func() {
		if panicErr := recover(); panicErr != nil {
			err = safego.NewPanicErr(panicErr, debug.Stack())
		}
		if err != nil {
			err = vo.WrapIfNeeded(errno.ErrWorkflowOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
		}
	}()

	apiKeyInfo := ctxutil.GetApiAuthFromCtx(ctx)
	if apiKeyInfo == nil || !apiKeyInfo.HasValidSpaceBinding() {
		return nil, vo.NewError(errno.ErrUserAuthenticationFailed)
	}
	if req.Message == nil {
		return nil, vo.WrapError(errno.ErrInvalidParameter, errors.New("message is required"))
	}
	if req.Message.ContentType == "" {
		req.Message.ContentType = "text"
	}
	workflowID, err := parseRequiredID("workflow_id", req.WorkflowID)
	if err != nil {
		return nil, err
	}
	parameters, err := parseWorkflowParameters(req.Parameters)
	if err != nil {
		return nil, err
	}

	apiKeyID := apiKeyInfo.ID
	isDebug := strings.EqualFold(strings.TrimSpace(req.ExecuteMode), "DEBUG")
	if isDebug && apiKeyInfo.ID < openapiauth.WebImpersonationIDBase {
		return nil, ErrOpenAPIDebugForbidden
	}

	meta, err := GetWorkflowDomainSVC().Get(ctx, &vo.GetPolicy{
		ID:       workflowID,
		MetaOnly: true,
	})
	if err != nil {
		return nil, err
	}
	if !apiKeyInfo.HasSpaceAccess(meta.SpaceID) {
		return nil, permission.ErrSpaceMismatch
	}
	spaceID := meta.SpaceID
	if meta.Mode != workflow.WorkflowMode_ChatFlow {
		return nil, vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("workflow %d is not a chatflow", workflowID))
	}

	var (
		version string
		locator workflowModel.Locator
	)
	if isDebug {
		locator = workflowModel.FromDraft
	} else {
		if meta.LatestPublishedVersion == nil || *meta.LatestPublishedVersion == "" {
			return nil, vo.NewError(errno.ErrWorkflowNotPublished)
		}
		if v := strings.TrimSpace(req.WorkflowVersion); v != "" {
			version = v
			locator = workflowModel.FromSpecificVersion
		} else {
			version = meta.GetLatestVersion()
			locator = workflowModel.FromLatestVersion
		}
	}

	convEnv := ternary.IFElse(isDebug, "draft", "online")
	var (
		conversationID int64
		sectionID      int64
	)
	if rawConvID := strings.TrimSpace(req.ConversationID); rawConvID != "" {
		convID, pErr := strconv.ParseInt(rawConvID, 10, 64)
		if pErr != nil || convID <= 0 {
			return nil, vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("invalid conversation_id %q", rawConvID))
		}
		cInfo, gErr := crossconversation.DefaultSVC().GetByID(ctx, convID)
		if gErr != nil {
			return nil, gErr
		}
		if cInfo == nil || cInfo.Status != convmodel.ConversationStatusNormal {
			return nil, vo.WrapError(errno.ErrConversationOfAppNotFound, fmt.Errorf("conversation not found: conversation_id %s", rawConvID))
		}
		if cInfo.SpaceID != spaceID {
			return nil, permission.ErrSpaceMismatch
		}
		if cInfo.WorkflowID != workflowID {
			return nil, vo.WrapError(errno.ErrInvalidParameter, errors.New("conversation does not belong to this chatflow"))
		}
		conversationID = cInfo.ID
		sectionID = cInfo.SectionID
	} else {
		created, cErr := crossconversation.DefaultSVC().CreateConversation(ctx, &conventity.CreateMeta{
			SpaceID:    spaceID,
			WorkflowID: workflowID,
			Env:        convEnv,
			ApiKeyID:   apiKeyID,
		})
		if cErr != nil {
			return nil, cErr
		}
		conversationID = created.ID
		sectionID = created.SectionID
	}

	runRecord, err := crossagentrun.DefaultSVC().Create(ctx, &agententity.AgentRunMeta{
		SpaceID:        spaceID,
		WorkflowID:     workflowID,
		ConversationID: conversationID,
		ApiKeyID:       apiKeyID,
		SectionID:      sectionID,
	})
	if err != nil {
		return nil, err
	}
	roundID := runRecord.ID

	userConvMsg, err := chatMessageToConvMessage(ctx, spaceID, workflowID, conversationID, apiKeyID, roundID, sectionID, req.Message)
	if err != nil {
		return nil, err
	}
	if _, err = crossmessage.DefaultSVC().Create(ctx, userConvMsg); err != nil {
		return nil, err
	}

	userSchemaMessage, err := chatMessageToSchemaMessage(ctx, spaceID, req.Message)
	if err != nil {
		return nil, err
	}

	info, existed, unbinding, err := GetWorkflowDomainSVC().GetConvRelatedInfo(ctx, conversationID)
	if err != nil {
		return nil, err
	}

	convInfo := convertChatFlowV1Info{
		spaceID:          spaceID,
		conversationID:   conversationID,
		roundID:          roundID,
		workflowID:       workflowID,
		sectionID:        sectionID,
		unbinding:        unbinding,
		userMessage:      userSchemaMessage,
		suggestReplyInfo: req.SuggestReplyInfo,
	}

	if existed {
		sr, rErr := GetWorkflowDomainSVC().StreamResume(ctx, &entity.ResumeRequest{
			EventID:    info.EventID,
			ExecuteID:  info.ExecID,
			ResumeData: req.Message.Content,
		}, workflowModel.ExecuteConfig{
			ID:             workflowID,
			SpaceID:        spaceID,
			APIKeyID:       apiKeyID,
			Operator:       0,
			Mode:           ternary.IFElse(isDebug, workflowModel.ExecuteModeDebug, workflowModel.ExecuteModeRelease),
			ConnectorID:    consts.NewcozeConnectorID,
			BizType:        workflowModel.BizTypeWorkflow,
			ConversationID: ptr.Of(conversationID),
			RoundID:        ptr.Of(roundID),
			InitRoundID:    ptr.Of(roundID),
			SectionID:      ptr.Of(sectionID),
		})
		if rErr != nil {
			if unbinding != nil {
				if unErr := unbinding(); unErr != nil {
					logs.CtxErrorf(ctx, "unbinding failed, error: %v", unErr)
				}
			}
			return nil, rErr
		}
		return schema.StreamReaderWithConvert(sr, w.convertChatFlowV1SSE(ctx, convInfo)), nil
	}

	parameters[vo.UserInputKey], err = chatMessageToUserInput(ctx, spaceID, req.Message)
	if err != nil {
		return nil, err
	}
	parameters[vo.ConversationIDKey] = strconv.FormatInt(conversationID, 10)

	exeCfg := workflowModel.ExecuteConfig{
		ID:             workflowID,
		SpaceID:        spaceID,
		APIKeyID:       apiKeyID,
		From:           locator,
		Version:        version,
		Operator:       0,
		Mode:           ternary.IFElse(isDebug, workflowModel.ExecuteModeDebug, workflowModel.ExecuteModeRelease),
		ConnectorID:    consts.NewcozeConnectorID,
		TaskType:       workflowModel.TaskTypeForeground,
		SyncPattern:    workflowModel.SyncPatternStream,
		InputFailFast:  true,
		BizType:        workflowModel.BizTypeWorkflow,
		ConversationID: ptr.Of(conversationID),
		RoundID:        ptr.Of(roundID),
		InitRoundID:    ptr.Of(roundID),
		SectionID:      ptr.Of(sectionID),
		UserMessage:    userSchemaMessage,
		Cancellable:    isDebug,
	}

	sr, err := GetWorkflowDomainSVC().StreamExecute(ctx, exeCfg, parameters)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderWithConvert(sr, w.convertChatFlowV1SSE(ctx, convInfo)), nil
}

type convertChatFlowV1Info struct {
	spaceID          int64
	userMessage      *schema.Message
	conversationID   int64
	roundID          int64
	workflowID       int64
	sectionID        int64
	unbinding        func() error
	suggestReplyInfo *workflow.SuggestReplyInfo
}

func (w *ApplicationService) convertChatFlowV1SSE(ctx context.Context, info convertChatFlowV1Info) func(msg *entity.Message) ([]*OpenAPIChatSSEEvent, error) {
	var (
		conversationID         = info.conversationID
		roundID                = info.roundID
		workflowID             = info.workflowID
		sectionID              = info.sectionID
		unbinding              = info.unbinding
		userMessage            = info.userMessage
		spaceID                = info.spaceID
		executeID              int64
		intermediateMessage    *message.Message
		needRegeneratedMessage = true
		messageDetailID        int64
	)
	wfIDStr := strconv.FormatInt(workflowID, 10)
	convIDStr := strconv.FormatInt(conversationID, 10)
	roundIDStr := strconv.FormatInt(roundID, 10)
	sectionIDStr := strconv.FormatInt(sectionID, 10)

	return func(msg *entity.Message) (responses []*OpenAPIChatSSEEvent, err error) {
		defer func() {
			if err != nil {
				if unbinding != nil {
					if unErr := unbinding(); unErr != nil {
						logs.CtxErrorf(ctx, "unbinding failed, error: %v", unErr)
					}
				}
				if intermediateMessage != nil {
					if _, mErr := crossmessage.DefaultSVC().Create(ctx, intermediateMessage); mErr != nil {
						logs.CtxWarnf(ctx, "create message failed, err: %v", mErr)
					}
				}
			}
		}()

		if msg.StateMessage != nil {
			if msg.StateMessage.ExecuteID > 0 && executeID == 0 {
				executeID = msg.StateMessage.ExecuteID
			}
			if executeID > 0 && executeID != msg.StateMessage.ExecuteID {
				return nil, schema.ErrNoValue
			}
			if msg.StateMessage.SpaceID > 0 {
				spaceID = msg.StateMessage.SpaceID
			}
			switch msg.StateMessage.Status {
			case entity.WorkflowSuccess:
				suggestResponses := make([]*OpenAPIChatSSEEvent, 0, 3)
				if info.suggestReplyInfo != nil && info.suggestReplyInfo.IsSetSuggestReplyMode() &&
					info.suggestReplyInfo.GetSuggestReplyMode() != workflow.SuggestReplyInfoMode_Disable {
					answerContent := ""
					if intermediateMessage != nil {
						answerContent = intermediateMessage.Content
					}
					sInfo := &vo.SuggestInfo{
						UserInput:    userMessage,
						AnswerInput:  schema.AssistantMessage(answerContent, nil),
						PersonaInput: info.suggestReplyInfo.CustomizedSuggestPrompt,
					}
					suggests, sErr := GetWorkflowDomainSVC().Suggest(ctx, sInfo)
					if sErr != nil {
						return nil, sErr
					}
					for idx, s := range suggests {
						sData, _ := sonic.MarshalString(&vo.MessageDetail{
							ID:             strconv.FormatInt(time.Now().UnixNano()+int64(idx), 10),
							ChatID:         roundIDStr,
							ConversationID: convIDStr,
							SectionID:      sectionIDStr,
							WorkflowID:     wfIDStr,
							Role:           string(schema.Assistant),
							Type:           "follow_up",
							ContentType:    "text",
							Content:        s,
						})
						suggestResponses = append(suggestResponses, &OpenAPIChatSSEEvent{
							Event: string(vo.ChatFlowMessageCompleted),
							Data:  sData,
						})
					}
				}

				chatDoneEvent := &vo.ChatFlowDetail{
					ID:             roundIDStr,
					ConversationID: convIDStr,
					WorkflowID:     wfIDStr,
					SectionID:      sectionIDStr,
					Status:         vo.Completed,
					ExecuteID:      strconv.FormatInt(executeID, 10),
				}
				if msg.StateMessage.Usage != nil {
					chatDoneEvent.Usage = &vo.Usage{
						InputTokens:  &msg.StateMessage.Usage.InputTokens,
						OutputTokens: &msg.StateMessage.Usage.OutputTokens,
						TokenCount:   ptr.Of(msg.StateMessage.Usage.InputTokens + msg.StateMessage.Usage.OutputTokens),
					}
				}

				data, mErr := sonic.MarshalString(chatDoneEvent)
				if mErr != nil {
					return nil, mErr
				}
				doneData, mErr := sonic.MarshalString(map[string]any{
					"debug_url": debugutil.GetWorkflowDebugURL(ctx, workflowID, spaceID, executeID),
				})
				if mErr != nil {
					return nil, mErr
				}

				if unbinding != nil {
					if unErr := unbinding(); unErr != nil {
						logs.CtxErrorf(ctx, "unbinding failed, error: %v", unErr)
					}
				}

				return append(suggestResponses,
					&OpenAPIChatSSEEvent{Event: string(vo.ChatFlowCompleted), Data: data},
					&OpenAPIChatSSEEvent{Event: string(vo.ChatFlowDone), Data: doneData},
				), nil

			case entity.WorkflowFailed:
				var wfe vo.WorkflowError
				codeVal := int64(errno.ErrWorkflowExecuteFail)
				errMsg := ""
				debugURL := debugutil.GetWorkflowDebugURL(ctx, workflowID, spaceID, executeID)
				if msg.StateMessage.LastError != nil {
					if errors.As(msg.StateMessage.LastError, &wfe) {
						codeVal = int64(wfe.OpenAPICode())
						errMsg = SanitizeExternalErrorMessage(wfe.Msg())
					} else {
						errMsg = SanitizeExternalErrorMessage(msg.StateMessage.LastError.Error())
					}
				}
				if errMsg == "" {
					errMsg = "workflow execution failed"
				}

				failedData, _ := sonic.MarshalString(&vo.ChatFlowDetail{
					ID:             roundIDStr,
					ConversationID: convIDStr,
					WorkflowID:     wfIDStr,
					SectionID:      sectionIDStr,
					Status:         vo.Failed,
					ExecuteID:      strconv.FormatInt(executeID, 10),
				})
				errData, _ := sonic.MarshalString(&vo.ErrorDetail{
					Code:     codeVal,
					Msg:      errMsg,
					DebugUrl: debugURL,
				})

				if intermediateMessage != nil {
					if _, cErr := crossmessage.DefaultSVC().Create(ctx, intermediateMessage); cErr != nil {
						logs.CtxWarnf(ctx, "create intermediate message on failure failed: %v", cErr)
					}
					intermediateMessage = nil
				}
				if unbinding != nil {
					if unErr := unbinding(); unErr != nil {
						logs.CtxErrorf(ctx, "unbinding failed, error: %v", unErr)
					}
				}

				return []*OpenAPIChatSSEEvent{
					{Event: string(vo.ChatFlowFailed), Data: failedData},
					{Event: string(vo.ChatFlowError), Data: errData},
				}, nil

			case entity.WorkflowCancel:
				if intermediateMessage != nil {
					if _, cErr := crossmessage.DefaultSVC().Create(ctx, intermediateMessage); cErr != nil {
						return nil, cErr
					}
					intermediateMessage = nil
				}
				if unbinding != nil {
					if unErr := unbinding(); unErr != nil {
						logs.CtxErrorf(ctx, "unbinding failed, error: %v", unErr)
					}
				}
				return nil, schema.ErrNoValue

			case entity.WorkflowInterrupted:
				interruptEvent := msg.StateMessage.InterruptEvent
				interruptData := interruptEvent.InterruptData
				var (
					msgContent  string
					contentType message.ContentType
				)
				if interruptEvent.EventType == entity.InterruptEventInput {
					msgContent, contentType, err = renderInputCardDSL(interruptData)
					if err != nil {
						return nil, err
					}
				} else if interruptEvent.EventType == entity.InterruptEventQuestion {
					msgContent, contentType, err = renderQACardDSL(interruptData)
					if err != nil {
						return nil, err
					}
				} else if interruptEvent.EventType == entity.InterruptEventAgentApproval {
					msgContent, contentType = renderAgentApprovalPrompt(interruptData)
				} else {
					return nil, fmt.Errorf("unsupported interrupt event type: %s", interruptEvent.EventType)
				}

				if _, err = crossmessage.DefaultSVC().Create(ctx, &message.Message{
					SpaceID:        spaceID,
					WorkflowID:     workflowID,
					RunID:          roundID,
					SectionID:      sectionID,
					Content:        msgContent,
					ConversationID: conversationID,
					Role:           schema.Assistant,
					MessageType:    message.MessageTypeAnswer,
					ContentType:    contentType,
				}); err != nil {
					return nil, err
				}

				completeData, _ := sonic.MarshalString(&vo.MessageDetail{
					ID:             strconv.FormatInt(interruptEvent.ID, 10),
					ChatID:         roundIDStr,
					ConversationID: convIDStr,
					SectionID:      sectionIDStr,
					WorkflowID:     wfIDStr,
					Role:           string(schema.Assistant),
					Type:           string(entity.Answer),
					ContentType:    string(contentType),
					Content:        msgContent,
				})
				if contentType == message.ContentTypeText {
					responses = append(responses, &OpenAPIChatSSEEvent{
						Event: string(vo.ChatFlowMessageDelta),
						Data:  completeData,
					})
				}
				responses = append(responses, &OpenAPIChatSSEEvent{
					Event: string(vo.ChatFlowMessageCompleted),
					Data:  completeData,
				})

				reqActionData, _ := sonic.MarshalString(&vo.ChatFlowDetail{
					ID:             roundIDStr,
					ConversationID: convIDStr,
					WorkflowID:     wfIDStr,
					SectionID:      sectionIDStr,
					Status:         vo.RequiresAction,
					ExecuteID:      strconv.FormatInt(executeID, 10),
				})
				doneData, _ := sonic.MarshalString(map[string]any{
					"debug_url": debugutil.GetWorkflowDebugURL(ctx, workflowID, spaceID, executeID),
				})
				responses = append(responses,
					&OpenAPIChatSSEEvent{Event: string(vo.ChatFlowRequiresAction), Data: reqActionData},
					&OpenAPIChatSSEEvent{Event: string(vo.ChatFlowDone), Data: doneData},
				)

				if err = GetWorkflowDomainSVC().BindConvRelatedInfo(ctx, conversationID, entity.ConvRelatedInfo{
					EventID:  interruptEvent.ID,
					ExecID:   executeID,
					NodeType: interruptEvent.NodeType,
				}); err != nil {
					return nil, err
				}
				return responses, nil

			case entity.WorkflowRunning:
				executeID = msg.StateMessage.ExecuteID
				if msg.StateMessage.SpaceID > 0 {
					spaceID = msg.StateMessage.SpaceID
				}
				chatEvent := &vo.ChatFlowDetail{
					ID:             roundIDStr,
					ConversationID: convIDStr,
					WorkflowID:     wfIDStr,
					Status:         vo.Created,
					ExecuteID:      strconv.FormatInt(executeID, 10),
					SectionID:      sectionIDStr,
				}
				createdData, _ := sonic.MarshalString(chatEvent)
				chatEvent.Status = vo.InProgress
				inProgressData, _ := sonic.MarshalString(chatEvent)
				return []*OpenAPIChatSSEEvent{
					{Event: string(vo.ChatFlowCreated), Data: createdData},
					{Event: string(vo.ChatFlowInProgress), Data: inProgressData},
				}, nil

			default:
				return nil, schema.ErrNoValue
			}
		}

		if msg.DataMessage != nil {
			if msg.Type != entity.Answer {
				return nil, schema.ErrNoValue
			}
			if executeID > 0 && executeID != msg.DataMessage.ExecuteID {
				return nil, schema.ErrNoValue
			}
			if msg.DataMessage.NodeType == entity.NodeTypeQuestionAnswer || msg.DataMessage.NodeType == entity.NodeTypeInputReceiver {
				return nil, schema.ErrNoValue
			}
			dataMessage := msg.DataMessage

			if needRegeneratedMessage {
				id, gErr := w.IDGenerator.GenID(ctx)
				if gErr != nil {
					return nil, gErr
				}
				intermediateMessage = &message.Message{
					ID:             id,
					SpaceID:        spaceID,
					WorkflowID:     workflowID,
					RunID:          roundID,
					SectionID:      sectionID,
					ConversationID: conversationID,
					Role:           schema.Assistant,
					MessageType:    message.MessageTypeAnswer,
					ContentType:    message.ContentTypeText,
				}
				messageDetailID = id
				needRegeneratedMessage = false
			}

			intermediateMessage.Content += msg.Content

			deltaData, _ := sonic.MarshalString(&vo.MessageDetail{
				ID:             strconv.FormatInt(messageDetailID, 10),
				ChatID:         roundIDStr,
				ConversationID: convIDStr,
				SectionID:      sectionIDStr,
				WorkflowID:     wfIDStr,
				Role:           string(dataMessage.Role),
				Type:           string(dataMessage.Type),
				ContentType:    string(message.ContentTypeText),
				Content:        msg.Content,
			})

			if !msg.Last {
				return []*OpenAPIChatSSEEvent{
					{Event: string(vo.ChatFlowMessageDelta), Data: deltaData},
				}, nil
			}

			if _, err = crossmessage.DefaultSVC().Create(ctx, intermediateMessage); err != nil {
				return nil, err
			}
			completeData, _ := sonic.MarshalString(&vo.MessageDetail{
				ID:             strconv.FormatInt(messageDetailID, 10),
				ChatID:         roundIDStr,
				ConversationID: convIDStr,
				SectionID:      sectionIDStr,
				WorkflowID:     wfIDStr,
				Role:           string(dataMessage.Role),
				Type:           string(dataMessage.Type),
				ContentType:    string(message.ContentTypeText),
				Content:        intermediateMessage.Content,
			})
			needRegeneratedMessage = true

			return []*OpenAPIChatSSEEvent{
				{Event: string(vo.ChatFlowMessageDelta), Data: deltaData},
				{Event: string(vo.ChatFlowMessageCompleted), Data: completeData},
			}, nil
		}

		return nil, schema.ErrNoValue
	}
}

// ---------------- 9. POST /v1/workflows/chat/clear ----------------

type OpenAPIClearChatContextRequest struct {
	ConversationID string `json:"conversation_id"`
	WorkflowID     string `json:"workflow_id,omitempty"`
}

type OpenAPIClearChatContextData struct {
	ID             string `json:"id"`
	ConversationID string `json:"conversation_id"`
	WorkflowID     string `json:"workflow_id"`
}

type OpenAPIClearChatContextResponse struct {
	Code   int64                        `json:"code"`
	Msg    string                       `json:"msg"`
	Data   *OpenAPIClearChatContextData `json:"data"`
	Detail *OpenAPIDetail               `json:"detail,omitempty"`
}

func (w *ApplicationService) OpenAPIClearChatFlowContextV1(ctx context.Context, req *OpenAPIClearChatContextRequest) (
	_ *OpenAPIClearChatContextResponse, err error,
) {
	defer func() {
		if panicErr := recover(); panicErr != nil {
			err = safego.NewPanicErr(panicErr, debug.Stack())
		}
		if err != nil {
			err = vo.WrapIfNeeded(errno.ErrWorkflowOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
		}
	}()

	apiKeyInfo := ctxutil.GetApiAuthFromCtx(ctx)
	if apiKeyInfo == nil || !apiKeyInfo.HasValidSpaceBinding() {
		return nil, vo.NewError(errno.ErrUserAuthenticationFailed)
	}
	convID, err := parseRequiredID("conversation_id", req.ConversationID)
	if err != nil {
		return nil, err
	}

	cInfo, err := crossconversation.DefaultSVC().GetByID(ctx, convID)
	if err != nil {
		return nil, err
	}
	if cInfo == nil || cInfo.Status != convmodel.ConversationStatusNormal {
		return nil, vo.WrapError(errno.ErrConversationOfAppNotFound, fmt.Errorf("conversation not found: conversation_id %d", convID))
	}
	if !apiKeyInfo.HasSpaceAccess(cInfo.SpaceID) {
		return nil, permission.ErrSpaceMismatch
	}
	if rawWfID := strings.TrimSpace(req.WorkflowID); rawWfID != "" {
		wfID, pErr := strconv.ParseInt(rawWfID, 10, 64)
		if pErr != nil || wfID <= 0 {
			return nil, vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("invalid workflow_id %q", rawWfID))
		}
		if cInfo.WorkflowID != wfID {
			return nil, vo.WrapError(errno.ErrInvalidParameter, errors.New("conversation does not belong to this chatflow"))
		}
	}

	res, err := crossconversation.DefaultSVC().ClearConversationHistory(ctx, &crossconversation.ClearConversationHistoryReq{
		ConversationID: convID,
	})
	if err != nil {
		return nil, err
	}

	return &OpenAPIClearChatContextResponse{
		Code: 0,
		Msg:  "",
		Data: &OpenAPIClearChatContextData{
			ID:             strconv.FormatInt(res.SectionID, 10),
			ConversationID: strconv.FormatInt(convID, 10),
			WorkflowID:     strconv.FormatInt(cInfo.WorkflowID, 10),
		},
		Detail: openAPIDetailFromCtx(ctx),
	}, nil
}

func renderAgentApprovalPrompt(interruptData string) (string, message.ContentType) {
	var payload struct {
		ToolName     string `json:"tool_name"`
		ToolCategory string `json:"tool_category"`
		Arguments    string `json:"arguments"`
		Reason       string `json:"reason"`
		Step         int    `json:"step"`
	}
	if err := sonic.UnmarshalString(interruptData, &payload); err == nil && payload.ToolName != "" {
		return fmt.Sprintf(
			"Agent 请求执行敏感操作，请审批：\n- 工具：%s (%s)\n- 参数：%s\n- 原因：%s\n\n请回复「同意」/「approve」或「拒绝」/「reject」（也可直接发送 JSON `{\"decision\":\"approve\"|\"reject\",\"comment\":\"...\"}`）。",
			payload.ToolName, payload.ToolCategory, payload.Arguments, payload.Reason,
		), message.ContentTypeText
	}
	return "Agent 请求执行敏感操作，请审批（回复 approve 或 reject）：\n" + interruptData, message.ContentTypeText
}
