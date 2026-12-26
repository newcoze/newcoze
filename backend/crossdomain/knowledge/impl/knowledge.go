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

package impl

import (
	"context"

	crossknowledge "github.com/newcoze/newcoze/backend/crossdomain/knowledge"
	model "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	"github.com/newcoze/newcoze/backend/domain/knowledge/entity"
	"github.com/newcoze/newcoze/backend/domain/knowledge/service"
	"github.com/newcoze/newcoze/backend/pkg/lang/slices"
)

var defaultSVC crossknowledge.Knowledge

type impl struct {
	DomainSVC service.Knowledge
}

func InitDomainService(c service.Knowledge) crossknowledge.Knowledge {
	defaultSVC = &impl{
		DomainSVC: c,
	}

	return defaultSVC
}

func (i *impl) ListKnowledge(ctx context.Context, request *model.ListKnowledgeRequest) (response *model.ListKnowledgeResponse, err error) {
	return i.DomainSVC.ListKnowledge(ctx, request)
}

func (i *impl) Retrieve(ctx context.Context, req *model.RetrieveRequest) (*model.RetrieveResponse, error) {
	return i.DomainSVC.Retrieve(ctx, req)
}

func (i *impl) RetrieveDraft(ctx context.Context, req *model.RetrieveRequest) (*model.RetrieveResponse, error) {
	return i.DomainSVC.RetrieveDraft(ctx, req)
}

func (i *impl) DeleteKnowledge(ctx context.Context, req *model.DeleteKnowledgeRequest) error {
	return i.DomainSVC.DeleteKnowledge(ctx, req)
}

func (i *impl) GetKnowledgeByID(ctx context.Context, request *model.GetKnowledgeByIDRequest) (response *model.GetKnowledgeByIDResponse, err error) {
	return i.DomainSVC.GetKnowledgeByID(ctx, request)
}

func (i *impl) MGetKnowledgeByID(ctx context.Context, request *model.MGetKnowledgeByIDRequest) (response *model.MGetKnowledgeByIDResponse, err error) {
	return i.DomainSVC.MGetKnowledgeByID(ctx, request)
}

func (i *impl) ListKnowledgeDetail(ctx context.Context, req *model.ListKnowledgeDetailRequest) (*model.ListKnowledgeDetailResponse, error) {
	response, err := i.DomainSVC.MGetKnowledgeByID(ctx, &service.MGetKnowledgeByIDRequest{
		KnowledgeIDs: req.KnowledgeIDs,
	})
	if err != nil {
		return nil, err
	}

	resp := &model.ListKnowledgeDetailResponse{
		KnowledgeDetails: slices.Transform(response.Knowledge, func(a *model.Knowledge) *model.KnowledgeDetail {
			return &model.KnowledgeDetail{
				ID:          a.ID,
				SpaceID:     a.SpaceID,
				Name:        a.Name,
				Description: a.Description,
				IconURL:     a.IconURL,
			}
		}),
	}

	return resp, nil
}

func (i *impl) MGetSlice(ctx context.Context, request *model.MGetSliceRequest) (response *model.MGetSliceResponse, err error) {
	resp, err := i.DomainSVC.MGetSlice(ctx, &service.MGetSliceRequest{
		SliceIDs: request.SliceIDs,
	})
	if err != nil {
		return nil, err
	}

	return &model.MGetSliceResponse{
		Slices: slices.Transform(resp.Slices, func(a *entity.Slice) *model.Slice {
			return &model.Slice{
				Info: model.Info{
					ID:        a.ID,
					CreatorID: a.CreatorID,
					SpaceID:   a.SpaceID,
				},
				KnowledgeID: a.KnowledgeID,
				DocumentID:  a.DocumentID,
			}
		}),
	}, nil
}

func (i *impl) MGetDocument(ctx context.Context, request *model.MGetDocumentRequest) (response *model.MGetDocumentResponse, err error) {
	resp, err := i.DomainSVC.MGetDocument(ctx, &service.MGetDocumentRequest{
		DocumentIDs: request.DocumentIDs,
	})
	if err != nil {
		return nil, err
	}

	return &model.MGetDocumentResponse{
		Documents: slices.Transform(resp.Documents, func(a *entity.Document) *model.Document {
			return &model.Document{
				ID:        a.ID,
				Name:      a.Name,
				CreatorID: a.CreatorID,
				SpaceID:   a.SpaceID,
			}
		}),
	}, nil
}
