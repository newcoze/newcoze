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
	"net/http"
	"regexp"
	"strings"

	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	"github.com/newcoze/newcoze/backend/domain/openauth/openapiauth"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
	"github.com/newcoze/newcoze/backend/types/errno"
)

const (
	OpenAPIExternalPanicMsg  = "节点执行异常，请检查节点配置或稍后重试（详情请联系管理员并提供 logid）"
	OpenAPIExternalMapKeyMsg = "节点执行失败，请检查节点变量引用或输出配置（详情请联系管理员并提供 logid）"

	// TraceQueryNotOpenCode / TraceQueryNotOpenMsg explicitly report that span/trace query is not open.
	TraceQueryNotOpenCode = 105005002
	TraceQueryNotOpenMsg  = "链路追踪(span/trace)查询接口当前版本暂未开放"

	// WorkflowDeleteRefusedCode is returned when deletion is blocked (e.g. referenced workflow).
	WorkflowDeleteRefusedCode = 105005001
)

// WebBusinessError carries an explicit non-zero business code/message to Web HTTP 200 responses.
type WebBusinessError struct {
	Code int64
	Msg  string
	Data any
}

func (e *WebBusinessError) Error() string { return e.Msg }

var (
	ErrOpenAPIDebugForbidden = errors.New("debug mode is not allowed with production API key")

	reCodeMessagePrefix = regexp.MustCompile(`(?i)code\s*=\s*-?\d+\s+message\s*=\s*`)
	reMemoryAddress     = regexp.MustCompile(`0x[0-9a-fA-F]+`)
	reGoKeyError        = regexp.MustCompile(`(?i)Workflow execution failure:\s*key=[A-Za-z0-9_]+.*`)
	reExecFuncPanic     = regexp.MustCompile(`(?i)exec func panic,\s*`)

	panicKeywords = []string{
		"panic error", "runtime error", "slice bounds out of range",
		"nil pointer dereference", "exec func panic", "goroutine ", "... traceback",
		"runtime.", "invalid memory address or nil pointer dereference",
	}
)

// SanitizeExternalErrorMessage cleans internal wrappers, Go stacks, source paths,
// memory addresses and runtime panic details from messages exposed externally.
func SanitizeExternalErrorMessage(msg string) string {
	trimmed := strings.TrimSpace(msg)
	if trimmed == "" {
		return ""
	}

	lower := strings.ToLower(trimmed)
	for _, kw := range panicKeywords {
		if strings.Contains(lower, strings.ToLower(kw)) {
			return OpenAPIExternalPanicMsg
		}
	}
	if strings.Contains(trimmed, "/src/") && strings.Contains(lower, ".go:") {
		if idx := strings.Index(trimmed, "/src/"); idx >= 0 {
			cut := strings.TrimRight(trimmed[:idx], " \t\r\n:,")
			trimmed = strings.TrimSpace(cut)
			if strings.TrimSpace(reCodeMessagePrefix.ReplaceAllString(trimmed, "")) == "" {
				return OpenAPIExternalPanicMsg
			}
		}
	}

	s := reGoKeyError.ReplaceAllString(trimmed, OpenAPIExternalMapKeyMsg)
	s = reExecFuncPanic.ReplaceAllString(s, "")
	for reCodeMessagePrefix.MatchString(s) {
		s = reCodeMessagePrefix.ReplaceAllString(s, "")
	}

	// Truncate at stack-trace boundaries if present.
	for _, marker := range []string{"\n\t/src/", "\n\t", "goroutine ", "/src/"} {
		if idx := strings.Index(s, marker); idx > 0 {
			s = s[:idx]
		}
	}
	s = reMemoryAddress.ReplaceAllString(s, "")
	s = reExecFuncPanic.ReplaceAllString(s, "")
	for reCodeMessagePrefix.MatchString(s) {
		s = reCodeMessagePrefix.ReplaceAllString(s, "")
	}
	// Collapse duplicate ", cause: " chains into readable single detail.
	lines := strings.Split(s, "\n")
	if len(lines) > 1 {
		s = lines[0]
	}
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, " \t\r\n:,")
	// Avoid leaking bare internal Go map-key formatting like "key=USER_RESPONSE".
	if strings.HasPrefix(s, "key=") && !strings.Contains(s, " ") {
		return OpenAPIExternalMapKeyMsg
	}
	runes := []rune(s)
	if len(runes) > 400 {
		s = string(runes[:400])
	}
	return strings.TrimSpace(s)
}

// IsProductionAPIKeyCtx reports whether the request is authenticated with a
// production OpenAPI sk- API key (as opposed to a Web session/impersonation token).
func IsProductionAPIKeyCtx(ctx context.Context) bool {
	info := ctxutil.GetApiAuthFromCtx(ctx)
	if info != nil {
		return info.ID < openapiauth.WebImpersonationIDBase
	}
	return false
}

// HasProductionDebugParam reports whether a raw JSON body attempts to enable debug mode.
func HasProductionDebugParam(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	var m map[string]any
	if err := sonic.Unmarshal(body, &m); err != nil {
		return false
	}
	if v, ok := m["is_debug"]; ok {
		switch b := v.(type) {
		case bool:
			if b {
				return true
			}
		case string:
			if strings.EqualFold(strings.TrimSpace(b), "true") {
				return true
			}
		}
	}
	if v, ok := m["execute_mode"]; ok {
		if s, ok := v.(string); ok && strings.EqualFold(strings.TrimSpace(s), "debug") {
			return true
		}
	}
	return false
}

type OpenAPIErrorResult struct {
	HTTPStatus int
	Code       int64
	Msg        string
}

func sanitizePtrString(s *string) *string {
	if s == nil {
		return nil
	}
	v := SanitizeExternalErrorMessage(*s)
	return &v
}

func statusCodeOf(err error) int32 {
	var se interface{ Code() int32 }
	if errors.As(err, &se) {
		return se.Code()
	}
	return 0
}

func isStatusCodeIn(err error, codes ...int32) bool {
	for cur, depth := err, 0; cur != nil && depth < 32; cur, depth = errors.Unwrap(cur), depth+1 {
		cs, ok := cur.(interface{ Code() int32 })
		if !ok {
			continue
		}
		c := cs.Code()
		if c != 0 {
			for _, want := range codes {
				if c == want {
					return true
				}
			}
		}
	}
	return false
}

func specificCauseMessage(err error) string {
	genericPrefixes := []string{
		"invalid request parameters",
		"the operation is forbidden",
		"workflow operation failure",
		"workflow operation failed",
		"workflow execution failure",
		"internal error",
	}
	type candidate struct {
		msg   string
		rank  int
		depth int
	}
	var best *candidate
	for cur, depth := err, 0; cur != nil && depth < 32; cur, depth = errors.Unwrap(cur), depth+1 {
		raw := ""
		if m, ok := cur.(interface{ Msg() string }); ok {
			raw = m.Msg()
		} else {
			raw = cur.Error()
		}
		s := SanitizeExternalErrorMessage(raw)
		if s == "" {
			continue
		}
		head := s
		if idx := strings.Index(head, ", cause: "); idx > 0 {
			head = strings.TrimSpace(head[:idx])
		}
		low := strings.ToLower(strings.TrimSpace(head))
		rank := 2
		if head == "" || strings.HasPrefix(low, "code=") {
			continue
		}
		for _, gp := range genericPrefixes {
			if strings.HasPrefix(low, gp) {
				rank = 3
				break
			}
		}
		if strings.Contains(low, "is required") || strings.Contains(low, "invalid ") ||
			strings.Contains(low, "not found") || strings.Contains(low, "not published") ||
			strings.Contains(low, "mismatch") || strings.Contains(low, "expected") ||
			strings.Contains(low, "must be") || strings.Contains(low, "cannot unmarshal") ||
			strings.HasPrefix(low, "parameter ") || strings.Contains(low, "不能为空") ||
			strings.Contains(low, "不存在") || strings.Contains(low, "缺少") ||
			strings.Contains(low, "未指定") || strings.Contains(low, "格式") {
			rank = 0
		}
		if best == nil || rank < best.rank || (rank == best.rank && depth > best.depth) {
			best = &candidate{msg: head, rank: rank, depth: depth}
		}
	}
	if best != nil {
		b := SanitizeExternalErrorMessage(best.msg)
		b = reCodeMessagePrefix.ReplaceAllString(b, "")
		return strings.TrimSpace(b)
	}
	var wfe vo.WorkflowError
	if errors.As(err, &wfe) && wfe.Msg() != "" {
		return SanitizeExternalErrorMessage(wfe.Msg())
	}
	return SanitizeExternalErrorMessage(err.Error())
}

// SpecificErrorMessage returns the cleanest, most specific root-cause message in an error chain.
func SpecificErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	return specificCauseMessage(err)
}

// NewOpenAPIInvalidParamError wraps a specific parameter validation message with ErrInvalidParameter.
func NewOpenAPIInvalidParamError(msg string) error {
	msg = SanitizeExternalErrorMessage(msg)
	if msg == "" {
		msg = "invalid request parameter"
	}
	return vo.WrapError(errno.ErrInvalidParameter, errors.New(msg))
}

func cleanParamMsg(detail string) string {
	detail = strings.TrimSpace(detail)
	detail = strings.TrimPrefix(detail, "Workflow execution failure: ")
	detail = strings.TrimPrefix(detail, "Workflow operation failure: ")
	detail = strings.TrimSpace(detail)
	if detail == "" {
		return "invalid request parameter"
	}
	if runes := []rune(detail); len(runes) > 300 {
		detail = string(runes[:300])
	}
	return detail
}

// ClassifyOpenAPIError maps an OpenAPI v1 service error to HTTP status, code and clean message.
// Pre-stream validation / auth / permission / resource / publish-state errors always get non-2xx HTTP codes.
func ClassifyOpenAPIError(err error) OpenAPIErrorResult {
	if err == nil {
		return OpenAPIErrorResult{HTTPStatus: http.StatusOK, Code: 0, Msg: "success"}
	}
	if errors.Is(err, ErrOpenAPIDebugForbidden) {
		return OpenAPIErrorResult{HTTPStatus: http.StatusForbidden, Code: 403, Msg: ErrOpenAPIDebugForbidden.Error()}
	}
	if errors.Is(err, permission.ErrForbidden) || errors.Is(err, permission.ErrSpaceMismatch) {
		return OpenAPIErrorResult{HTTPStatus: http.StatusForbidden, Code: 403, Msg: "forbidden: no permission to access this resource"}
	}

	code := statusCodeOf(err)
	detail := specificCauseMessage(err)
	lowDetail := strings.ToLower(detail)

	// 401 authentication errors.
	if code == errno.ErrUserAuthenticationFailed || isStatusCodeIn(err, errno.ErrUserAuthenticationFailed) ||
		strings.Contains(lowDetail, "invalid api key") || strings.Contains(lowDetail, "api key has expired") ||
		strings.Contains(lowDetail, "api key is disabled") || strings.Contains(lowDetail, "authentication failed") {
		msg := detail
		if msg == "" || isStatusCodeIn(err, errno.ErrUserAuthenticationFailed) {
			msg = "authentication failed: invalid, disabled, or expired API key"
		}
		return OpenAPIErrorResult{HTTPStatus: http.StatusUnauthorized, Code: 401, Msg: msg}
	}

	// Workflow not published -> unified 400.
	if code == errno.ErrWorkflowNotPublished || isStatusCodeIn(err, errno.ErrWorkflowNotPublished, 6031) ||
		strings.Contains(lowDetail, "not published") {
		return OpenAPIErrorResult{HTTPStatus: http.StatusBadRequest, Code: 400, Msg: "workflow is not published or no available release version"}
	}

	// Resource not found -> 404.
	notFoundByCode := code == errno.ErrWorkflowNotFound || isStatusCodeIn(err,
		errno.ErrWorkflowNotFound, errno.ErrWorkflowSpecifiedVersionNotFound, errno.ErrConversationOfAppNotFound, errno.ErrConversationNotFoundForOperation)
	notFoundByText := strings.Contains(lowDetail, "not found") || strings.Contains(lowDetail, "not exist") ||
		strings.Contains(lowDetail, "does not exist") || strings.Contains(lowDetail, "doesn't exist")
	eventDoesNotExist := strings.Contains(lowDetail, "interrupt event does not exist")
	if notFoundByCode || (notFoundByText && !eventDoesNotExist && !strings.Contains(lowDetail, "interrupt event id mismatch")) {
		msg := detail
		if msg == "" || strings.HasPrefix(msg, "workflow not found") {
			msg = "requested resource not found"
		}
		// Keep messages clear and prefixed by resource type when helpful.
		if strings.Contains(lowDetail, "execute_id") && !strings.Contains(lowDetail, "not found") {
			msg = "execution not found: " + msg
		}
		return OpenAPIErrorResult{HTTPStatus: http.StatusNotFound, Code: 404, Msg: msg}
	}

	// Pre-stream parameter / resume event validation -> 400.
	invalidParamByCode := code == errno.ErrInvalidParameter || code == errno.ErrMissingRequiredParam ||
		code == errno.ErrInternalBadRequest || code == errno.ErrOpenAPIBadRequest ||
		isStatusCodeIn(err, errno.ErrInvalidParameter, errno.ErrMissingRequiredParam, errno.ErrInternalBadRequest, errno.ErrOpenAPIBadRequest, errno.ErrArrIndexOutOfRange, errno.ErrInterruptNotSupported)
	invalidParamByText := strings.Contains(lowDetail, "is required") ||
		strings.Contains(lowDetail, "invalid parameter") || strings.Contains(lowDetail, "invalid event_id") ||
		strings.Contains(lowDetail, "invalid workflow_id") || strings.Contains(lowDetail, "invalid resume_data") ||
		strings.Contains(lowDetail, "invalid parameters") || strings.Contains(lowDetail, "interrupt event id mismatch") ||
		strings.Contains(lowDetail, "is not interrupted") || strings.Contains(lowDetail, "already") && strings.Contains(lowDetail, "resum") ||
		strings.Contains(lowDetail, "does not belong to workflow_id") || strings.Contains(lowDetail, "not a chatflow") ||
		strings.Contains(lowDetail, "unmarshal") || strings.Contains(lowDetail, "failed to convert") ||
		strings.Contains(lowDetail, "convert input") || strings.Contains(lowDetail, "cannot convert")

	if invalidParamByCode || invalidParamByText {
		msg := cleanParamMsg(detail)
		// Ensure event_id related errors explicitly mention event_id.
		if strings.Contains(lowDetail, "event_id") && !strings.Contains(strings.ToLower(msg), "event_id") {
			msg = "invalid event_id: " + msg
		}
		return OpenAPIErrorResult{HTTPStatus: http.StatusBadRequest, Code: 400, Msg: msg}
	}

	// Runtime business failures after execution started (non-stream sync /run or /resume):
	// keep HTTP 200 with non-zero business code and sanitized message, matching docs convention.
	var wfe vo.WorkflowError
	if errors.As(err, &wfe) {
		oc := wfe.OpenAPICode()
		if oc != 0 && oc != errno.ErrOpenAPIBadRequest && oc != errno.ErrWorkflowNotPublished && oc != 6031 {
			msg := SanitizeExternalErrorMessage(detail)
			if msg == "" {
				msg = SanitizeExternalErrorMessage(wfe.Msg())
			}
			if msg == "" || strings.Contains(msg, OpenAPIExternalPanicMsg) {
				msg = SanitizeExternalErrorMessage(err.Error())
			}
			if msg == "" {
				msg = "workflow execution failed"
			}
			return OpenAPIErrorResult{HTTPStatus: http.StatusOK, Code: int64(oc), Msg: msg}
		}
	}
	msg := SanitizeExternalErrorMessage(detail)
	if msg == "" {
		msg = "internal server error"
	}
	return OpenAPIErrorResult{HTTPStatus: http.StatusInternalServerError, Code: 500, Msg: msg}
}
