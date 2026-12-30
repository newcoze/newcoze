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
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	appworkflow "github.com/newcoze/newcoze/backend/application/workflow"
)

// ListWorkflowVersions .
// @router /api/workflow_api/version_list [POST]
func ListWorkflowVersions(ctx context.Context, c *app.RequestContext) {
	var req appworkflow.WorkflowVersionListReq
	if err := c.BindAndValidate(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}
	items, err := appworkflow.SVC.ListWorkflowVersions(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{
		"code": 0,
		"msg":  "success",
		"data": map[string]any{
			"versions": items,
		},
	})
}

// GetWorkflowVersionReferences .
// @router /api/workflow_api/version_references [POST]
func GetWorkflowVersionReferences(ctx context.Context, c *app.RequestContext) {
	var req appworkflow.WorkflowVersionRefReq
	if err := c.BindAndValidate(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}
	refs, err := appworkflow.SVC.GetWorkflowVersionReferences(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{
		"code": 0,
		"msg":  "success",
		"data": map[string]any{
			"references": refs,
		},
	})
}

// UnpublishWorkflowVersion .
// @router /api/workflow_api/version_unpublish [POST]
func UnpublishWorkflowVersion(ctx context.Context, c *app.RequestContext) {
	var req appworkflow.WorkflowVersionUnpublishReq
	if err := c.BindAndValidate(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}
	if err := appworkflow.SVC.UnpublishWorkflowVersion(ctx, &req); err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{
		"code": 0,
		"msg":  "success",
		"data": map[string]any{
			"success": true,
		},
	})
}
