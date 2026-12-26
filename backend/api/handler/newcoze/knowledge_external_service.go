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

	application "github.com/newcoze/newcoze/backend/application/knowledge"
)

// CreateExternalKnowledge .
// @router /api/knowledge/external/create [POST]
func CreateExternalKnowledge(ctx context.Context, c *app.RequestContext) {
	var req application.CreateExternalKnowledgeReq
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.CreateExternalKnowledge(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{
		"code":       0,
		"msg":        "",
		"dataset_id": resp.DatasetID,
		"data":       resp,
	})
}

// GetExternalKnowledgeDetail .
// @router /api/knowledge/external/detail [POST]
func GetExternalKnowledgeDetail(ctx context.Context, c *app.RequestContext) {
	var req application.ExternalKnowledgeDetailReq
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.GetExternalKnowledgeDetail(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{
		"code": 0,
		"msg":  "",
		"data": resp,
	})
}

// UpdateExternalKnowledge .
// @router /api/knowledge/external/update [POST]
func UpdateExternalKnowledge(ctx context.Context, c *app.RequestContext) {
	var req application.UpdateExternalKnowledgeReq
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	if err := application.KnowledgeSVC.UpdateExternalKnowledge(ctx, &req); err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{
		"code": 0,
		"msg":  "",
	})
}

// TestExternalKnowledge .
// @router /api/knowledge/external/test [POST]
func TestExternalKnowledge(ctx context.Context, c *app.RequestContext) {
	var req application.TestExternalKnowledgeAppReq
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.TestExternalKnowledge(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{
		"code": 0,
		"msg":  "",
		"data": resp,
	})
}
