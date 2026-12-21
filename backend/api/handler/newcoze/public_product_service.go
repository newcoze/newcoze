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
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	"github.com/newcoze/newcoze/backend/api/model/marketplace/product_common"
	product_public_api "github.com/newcoze/newcoze/backend/api/model/marketplace/product_public_api"
	"github.com/newcoze/newcoze/backend/api/model/workflow"
	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	"github.com/newcoze/newcoze/backend/application/plugin"
	"github.com/newcoze/newcoze/backend/application/template"
	appworkflow "github.com/newcoze/newcoze/backend/application/workflow"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/pkg/logs"
)

func PublicGetProductList(ctx context.Context, c *app.RequestContext) {
	var req product_public_api.GetProductListRequest
	if err := c.BindAndValidate(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}

	var (
		resp *product_public_api.GetProductListResponse
		err  error
	)
	switch req.GetEntityType() {
	case product_common.ProductEntityType_TemplateCommon:
		resp, err = template.ApplicationSVC.PublicGetProductList(ctx, &req)
	case product_common.ProductEntityType_SaasPlugin:
		resp, err = plugin.PluginApplicationSVC.GetNewcozeSaasPluginList(ctx, &req)
	default:
		// Never expose space-private local plugins through the global explore marketplace.
		resp = &product_public_api.GetProductListResponse{
			Data: &product_public_api.GetProductListData{Products: []*product_public_api.ProductInfo{}},
		}
	}
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

func PublicGetProductDetail(ctx context.Context, c *app.RequestContext) {
	var req product_public_api.GetProductDetailRequest
	if err := c.BindAndValidate(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}
	if req.GetProductID() <= 0 {
		invalidParamRequestResponse(c, "productID is invalid")
		return
	}
	resp, err := plugin.PluginApplicationSVC.PublicGetProductDetail(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// PublicDuplicateProduct only allows duplicating workflow/chatflow templates into a space
// where the authenticated user holds editor role (role=1). Viewers are denied (403).
func PublicDuplicateProduct(ctx context.Context, c *app.RequestContext) {
	var req product_public_api.DuplicateProductRequest
	if err := c.BindAndValidate(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}
	if req.GetEntityType() != product_common.ProductEntityType_WorkflowTemplateV2 {
		errJSON(c, http.StatusBadRequest, "only workflow/chatflow templates can be duplicated")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, req.GetSpaceID(), uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "editor permission in target space is required to duplicate templates")
		return
	}

	workflowResp, err := appworkflow.SVC.CopyWorkflow(ctx, &workflow.CopyWorkflowRequest{
		WorkflowID: strconv.FormatInt(req.GetProductID(), 10),
		SpaceID:    strconv.FormatInt(req.GetSpaceID(), 10),
	})
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	newWorkflowID, err := strconv.ParseInt(workflowResp.Data.WorkflowID, 10, 64)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	if req.Name != nil {
		if _, err := appworkflow.SVC.UpdateWorkflowMeta(ctx, &workflow.UpdateWorkflowMetaRequest{
			WorkflowID: workflowResp.Data.WorkflowID,
			SpaceID:    strconv.FormatInt(req.GetSpaceID(), 10),
			Name:       req.Name,
		}); err != nil {
			internalServerErrorResponse(ctx, c, err)
			return
		}
	}
	c.JSON(consts.StatusOK, &product_public_api.DuplicateProductResponse{
		Data: &product_public_api.DuplicateProductData{
			NewEntityID: newWorkflowID,
			NewPluginID: &newWorkflowID,
		},
	})
}

func PublicSearchProduct(ctx context.Context, c *app.RequestContext) {
	var req product_public_api.SearchProductRequest
	var categoryIDs []int64
	if categoryIDsStr := string(c.Query("category_ids")); categoryIDsStr != "" {
		var err error
		categoryIDs, err = parseCategoryIDs(categoryIDsStr)
		if err != nil {
			invalidParamRequestResponse(c, err.Error())
			return
		}
		c.Request.URI().QueryArgs().Del("category_ids")
	}
	if err := c.BindAndValidate(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}
	if len(categoryIDs) > 0 {
		req.CategoryIDs = categoryIDs
	}
	resp, err := plugin.PluginApplicationSVC.PublicSearchProduct(ctx, &req)
	if err != nil {
		logs.CtxErrorf(ctx, "PublicSearchProduct failed: %v", err)
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

func parseCategoryIDs(raw string) ([]int64, error) {
	var out []int64
	for _, s := range strings.Split(raw, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid category_id: %s", s)
		}
		out = append(out, id)
	}
	return out, nil
}

func PublicSearchSuggest(ctx context.Context, c *app.RequestContext) {
	var req product_public_api.SearchSuggestRequest
	if err := c.BindAndValidate(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}
	resp, err := plugin.PluginApplicationSVC.PublicSearchSuggest(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

func PublicGetProductCategoryList(ctx context.Context, c *app.RequestContext) {
	var req product_public_api.GetProductCategoryListRequest
	if err := c.BindAndValidate(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}
	req.EntityType = product_common.ProductEntityType_SaasPlugin
	resp, err := plugin.PluginApplicationSVC.GetSaasProductCategoryList(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

func PublicGetProductCallInfo(ctx context.Context, c *app.RequestContext) {
	var req product_public_api.GetProductCallInfoRequest
	if err := c.BindAndValidate(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}
	resp, err := plugin.PluginApplicationSVC.GetProductCallInfo(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

func PublicGetMarketPluginConfig(ctx context.Context, c *app.RequestContext) {
	var req product_public_api.GetMarketPluginConfigRequest
	if err := c.BindAndValidate(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}
	resp, err := plugin.PluginApplicationSVC.GetMarketPluginConfig(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}
