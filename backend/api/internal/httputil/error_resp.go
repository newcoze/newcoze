/*
 * Copyright 2025 coze-dev Authors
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

package httputil

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/types/consts"
)

type errorDetail struct {
	LogID string `json:"logid,omitempty"`
}

type data struct {
	Code   int32        `json:"code"`
	Msg    string       `json:"msg"`
	Detail *errorDetail `json:"detail,omitempty"`
}

func detailFromReq(ctx context.Context, c *app.RequestContext) *errorDetail {
	if c != nil {
		if id := strings.TrimSpace(string(c.Response.Header.Peek("X-Log-ID"))); id != "" {
			return &errorDetail{LogID: id}
		}
	}
	if ctx != nil {
		if id, ok := ctx.Value(consts.CtxLogIDKey).(string); ok && id != "" {
			return &errorDetail{LogID: id}
		}
	}
	return nil
}

func BadRequest(c *app.RequestContext, errMsg string) {
	c.AbortWithStatusJSON(http.StatusBadRequest, data{Code: http.StatusBadRequest, Msg: errMsg, Detail: detailFromReq(nil, c)})
}

func Unauthorized(c *app.RequestContext, errMsg string) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, data{Code: http.StatusUnauthorized, Msg: errMsg, Detail: detailFromReq(nil, c)})
}

func Forbidden(c *app.RequestContext, errMsg string) {
	c.AbortWithStatusJSON(http.StatusForbidden, data{Code: http.StatusForbidden, Msg: errMsg, Detail: detailFromReq(nil, c)})
}

func InternalError(ctx context.Context, c *app.RequestContext, err error) {
	var customErr errorx.StatusError
	detail := detailFromReq(ctx, c)

	if errors.Is(err, permission.ErrForbidden) || errors.Is(err, permission.ErrSpaceMismatch) {
		logs.CtxWarnf(ctx, "[Forbidden] error: %v\n", err)
		c.AbortWithStatusJSON(http.StatusForbidden, data{Code: http.StatusForbidden, Msg: err.Error(), Detail: detail})
		return
	}

	if errors.As(err, &customErr) && customErr.Code() != 0 {
		logs.CtxWarnf(ctx, "[ErrorX] error:  %v %v \n", customErr.Code(), err)
		msg := customErr.Msg()
		if idx := strings.Index(msg, "\nstack="); idx >= 0 {
			msg = msg[:idx]
		}
		if idx := strings.Index(msg, "\nstack:"); idx >= 0 {
			msg = msg[:idx]
		}
		c.AbortWithStatusJSON(http.StatusOK, data{Code: customErr.Code(), Msg: msg, Detail: detail})
		return
	}

	logs.CtxErrorf(ctx, "[InternalError]  error: %v \n", err)
	c.AbortWithStatusJSON(http.StatusInternalServerError, data{Code: 500, Msg: "internal server error", Detail: detail})
}
