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

package newcoze

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

func TestWriteDatasetOpenAPIErrorStatusMapping(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   int32
	}{
		{
			name:       "not_exist_returns_404",
			err:        errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "dataset not found")),
			wantStatus: consts.StatusNotFound,
			wantCode:   errno.ErrKnowledgeNotExistCode,
		},
		{
			name:       "not_released_returns_404",
			err:        errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "not released")),
			wantStatus: consts.StatusNotFound,
			wantCode:   errno.ErrKnowledgeNotReleasedCode,
		},
		{
			name:       "permission_denied_returns_403",
			err:        errorx.New(errno.ErrKnowledgePermissionCode, errorx.KV("msg", "forbidden")),
			wantStatus: consts.StatusForbidden,
			wantCode:   errno.ErrKnowledgePermissionCode,
		},
		{
			name:       "invalid_param_returns_400",
			err:        errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid dataset_id")),
			wantStatus: consts.StatusBadRequest,
			wantCode:   errno.ErrKnowledgeInvalidParamCode,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := app.NewContext(0)
			c.Request.Header.Set("X-Log-ID", "test-log-id-123")
			writeDatasetOpenAPIError(context.Background(), c, tc.err)

			if got := c.Response.StatusCode(); got != tc.wantStatus {
				t.Fatalf("status = %d, want %d", got, tc.wantStatus)
			}
			var body map[string]any
			if err := json.Unmarshal(c.Response.Body(), &body); err != nil {
				t.Fatalf("invalid JSON response: %v", err)
			}
			if gotCode := int32(body["code"].(float64)); gotCode != tc.wantCode {
				t.Fatalf("code = %d, want %d", gotCode, tc.wantCode)
			}
			if body["logid"] != "test-log-id-123" {
				t.Fatalf("logid = %v, want test-log-id-123", body["logid"])
			}
		})
	}
}
