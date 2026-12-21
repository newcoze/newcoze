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

package template

import (
	"context"

	productAPI "github.com/newcoze/newcoze/backend/api/model/marketplace/product_public_api"
	"github.com/newcoze/newcoze/backend/domain/template/entity"
	"github.com/newcoze/newcoze/backend/domain/template/repository"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

type ApplicationService struct {
	templateRepo repository.TemplateRepository
	storage      storage.Storage
}

var ApplicationSVC = &ApplicationService{}

func (t *ApplicationService) PublicGetProductList(ctx context.Context, req *productAPI.GetProductListRequest) (resp *productAPI.GetProductListResponse, err error) {
	pageSize := 50
	if req.PageSize > 0 {
		pageSize = int(req.PageSize)
	}
	pagination := &entity.Pagination{
		Limit:  pageSize,
		Offset: int(req.PageNum) * pageSize,
	}

	listResp, allNum, err := t.templateRepo.List(ctx, &entity.TemplateFilter{
		ProductEntityType: ptr.Of(entity.ProductEntityTypeWorkflowTemplateV2),
	}, pagination, "")
	if err != nil {
		return nil, err
	}

	products := make([]*productAPI.ProductInfo, 0, len(listResp))
	for _, item := range listResp {
		meta := item.MetaInfo
		for _, cover := range meta.Covers {
			objURL, uRrr := t.storage.GetObjectUrl(ctx, cover.URI)
			if uRrr == nil {
				cover.URL = objURL
			}
		}

		avatarURL, uRrr := t.storage.GetObjectUrl(ctx, "default_icon/connector-newcoze.png")
		if uRrr == nil {
			if meta.Seller != nil {
				meta.Seller.AvatarURL = avatarURL
			}
			if meta.UserInfo != nil {
				meta.UserInfo.AvatarURL = avatarURL
			}
		}

		products = append(products, &productAPI.ProductInfo{
			MetaInfo:      item.MetaInfo,
			WorkflowExtra: item.WorkflowExtra,
		})
	}
	hasMore := false
	if int64(int(req.PageNum)*pageSize) < allNum {
		hasMore = true
	}
	resp = &productAPI.GetProductListResponse{
		Data: &productAPI.GetProductListData{
			Products: products,
			HasMore:  hasMore,
			Total:    int32(allNum),
		},
	}

	return resp, nil
}

// IsWorkflowTemplate checks whether workflowID is explicitly registered in the template table.
func (t *ApplicationService) IsWorkflowTemplate(ctx context.Context, workflowID int64) (bool, error) {
	if t == nil || t.templateRepo == nil || workflowID <= 0 {
		return false, nil
	}
	rec, err := t.templateRepo.GetByWorkflowID(ctx, workflowID)
	if err != nil {
		return false, err
	}
	return rec != nil, nil
}

// ListWorkflowTemplates returns all registered WorkflowTemplateV2 entries.
func (t *ApplicationService) ListWorkflowTemplates(ctx context.Context, page, size int) ([]int64, error) {
	if t == nil || t.templateRepo == nil {
		return nil, nil
	}
	limit := size
	if limit <= 0 {
		limit = 50
	}
	offset := 0
	if page > 1 {
		offset = (page - 1) * limit
	}
	listResp, _, err := t.templateRepo.List(ctx, &entity.TemplateFilter{
		ProductEntityType: ptr.Of(entity.ProductEntityTypeWorkflowTemplateV2),
	}, &entity.Pagination{Limit: limit, Offset: offset}, "created_at")
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(listResp))
	for _, item := range listResp {
		if item.WorkflowID > 0 {
			ids = append(ids, item.WorkflowID)
		}
	}
	return ids, nil
}
