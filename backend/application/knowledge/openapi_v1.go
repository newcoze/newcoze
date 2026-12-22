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

package knowledge

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	dataset "github.com/newcoze/newcoze/backend/api/model/data/knowledge"
	model "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	"github.com/newcoze/newcoze/backend/domain/knowledge/service"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/types/consts"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type OpenAPIDetail struct {
	LogID string `json:"logid,omitempty"`
}

func openAPIDetailFromCtx(ctx context.Context) *OpenAPIDetail {
	if v, ok := ctx.Value(consts.CtxLogIDKey).(string); ok && v != "" {
		return &OpenAPIDetail{LogID: v}
	}
	return nil
}

// ---------------- 10. GET /v1/datasets ----------------

type OpenAPIListDatasetsRequest struct {
	Name       *string
	FormatType *int32
	PageNum    int
	PageSize   int
}

type OpenAPIDatasetItem struct {
	DatasetID   string `json:"dataset_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	FormatType  int32  `json:"format_type"`
	Status      int32  `json:"status"`
	DocCount    int32  `json:"doc_count"`
	SliceCount  int32  `json:"slice_count"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

type OpenAPIListDatasetsData struct {
	DatasetList []*OpenAPIDatasetItem `json:"dataset_list"`
	TotalCount  int32                 `json:"total_count"`
}

type OpenAPIListDatasetsResponse struct {
	Code   int64                    `json:"code"`
	Msg    string                   `json:"msg"`
	Data   *OpenAPIListDatasetsData `json:"data"`
	Detail *OpenAPIDetail           `json:"detail,omitempty"`
}

func (k *KnowledgeApplicationService) ListDatasetOpenAPIV1(ctx context.Context, req *OpenAPIListDatasetsRequest) (*OpenAPIListDatasetsResponse, error) {
	spaceID, err := k.requireOpenAPISpace(ctx, 0)
	if err != nil {
		return nil, err
	}

	page := req.PageNum
	if page <= 0 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	var formatType *dataset.FormatType
	if req.FormatType != nil {
		ft := dataset.FormatType(*req.FormatType)
		formatType = &ft
	}

	listReq, err := k.buildListKnowledgeRequest(ctx, spaceID, req.Name, formatType, page, pageSize)
	if err != nil {
		logs.CtxErrorf(ctx, "build list knowledge request failed, err: %v", err)
		return nil, err
	}

	domainResp, err := k.DomainSVC.ListKnowledge(ctx, listReq)
	if err != nil {
		logs.CtxErrorf(ctx, "list knowledge failed, err: %v", err)
		return nil, err
	}

	items := make([]*OpenAPIDatasetItem, 0, len(domainResp.KnowledgeList))
	for _, kn := range domainResp.KnowledgeList {
		docResp, dErr := k.DomainSVC.ListDocument(ctx, &service.ListDocumentRequest{
			KnowledgeID: kn.ID,
			SelectAll:   true,
		})
		if dErr != nil {
			logs.CtxErrorf(ctx, "list document failed for knowledge %d, err: %v", kn.ID, dErr)
			return nil, dErr
		}
		var sliceCount int32
		for _, doc := range docResp.Documents {
			sliceCount += int32(doc.SliceCount)
		}
		status := int32(dataset.DatasetStatus_DatasetReady)
		if kn.Status == model.KnowledgeStatusDisable {
			status = int32(dataset.DatasetStatus_DatasetForbid)
		}
		items = append(items, &OpenAPIDatasetItem{
			DatasetID:   strconv.FormatInt(kn.ID, 10),
			Name:        kn.Name,
			Description: kn.Description,
			FormatType:  int32(convertDocumentTypeEntity2Dataset(kn.Type)),
			Status:      status,
			DocCount:    int32(len(docResp.Documents)),
			SliceCount:  sliceCount,
			CreatedAt:   kn.CreatedAtMs / 1000,
			UpdatedAt:   kn.UpdatedAtMs / 1000,
		})
	}

	return &OpenAPIListDatasetsResponse{
		Code: 0,
		Msg:  "",
		Data: &OpenAPIListDatasetsData{
			DatasetList: items,
			TotalCount:  int32(domainResp.Total),
		},
		Detail: openAPIDetailFromCtx(ctx),
	}, nil
}

// ---------------- 11. POST /v1/datasets/retrieve ----------------

type OpenAPIRetrieveDatasetRequest struct {
	DatasetIDs   []string `json:"dataset_ids"`
	Query        string   `json:"query"`
	SearchType   string   `json:"search_type,omitempty"`
	TopK         *int64   `json:"top_k,omitempty"`
	MinScore     *float64 `json:"min_score,omitempty"`
	EnableRerank bool     `json:"enable_rerank,omitempty"`
	DocumentIDs  []string `json:"document_ids,omitempty"`
}

type OpenAPIRetrieveChunk struct {
	SliceID      string            `json:"slice_id"`
	DocumentID   string            `json:"document_id"`
	DocumentName string            `json:"document_name"`
	DatasetID    string            `json:"dataset_id"`
	Content      string            `json:"content"`
	Score        float64           `json:"score"`
	Extra        map[string]string `json:"extra"`
}

type OpenAPIRetrieveDatasetData struct {
	Chunks []*OpenAPIRetrieveChunk `json:"chunks"`
}

type OpenAPIRetrieveDatasetResponse struct {
	Code   int64                       `json:"code"`
	Msg    string                      `json:"msg"`
	Data   *OpenAPIRetrieveDatasetData `json:"data"`
	Detail *OpenAPIDetail              `json:"detail,omitempty"`
}

func (k *KnowledgeApplicationService) RetrieveDatasetOpenAPIV1(ctx context.Context, req *OpenAPIRetrieveDatasetRequest) (*OpenAPIRetrieveDatasetResponse, error) {
	spaceID, err := k.requireOpenAPISpace(ctx, 0)
	if err != nil {
		return nil, err
	}
	if len(req.DatasetIDs) == 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "dataset_ids is required"))
	}
	query := strings.TrimSpace(req.Query)
	if query == "" {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "query is required"))
	}

	knowledgeIDs := make([]int64, 0, len(req.DatasetIDs))
	allowedDatasetSet := make(map[int64]struct{}, len(req.DatasetIDs))
	for _, rawID := range req.DatasetIDs {
		id, pErr := strconv.ParseInt(strings.TrimSpace(rawID), 10, 64)
		if pErr != nil || id <= 0 {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", fmt.Sprintf("invalid dataset_id %q", rawID)))
		}
		if _, dup := allowedDatasetSet[id]; dup {
			continue
		}
		knResp, gErr := k.DomainSVC.GetKnowledgeByID(ctx, &service.GetKnowledgeByIDRequest{KnowledgeID: id})
		if gErr != nil {
			return nil, gErr
		}
		if knResp == nil || knResp.Knowledge == nil {
			return nil, errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", fmt.Sprintf("dataset %d not found", id)))
		}
		if err = permission.AssertResourceInSpace(knResp.Knowledge.SpaceID, spaceID); err != nil {
			return nil, errorx.New(errno.ErrKnowledgePermissionCode, errorx.KV("msg", err.Error()))
		}
		allowedDatasetSet[id] = struct{}{}
		knowledgeIDs = append(knowledgeIDs, id)
	}

	var docIDs []int64
	if len(req.DocumentIDs) > 0 {
		docIDs = make([]int64, 0, len(req.DocumentIDs))
		for _, rawID := range req.DocumentIDs {
			id, pErr := strconv.ParseInt(strings.TrimSpace(rawID), 10, 64)
			if pErr != nil || id <= 0 {
				return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", fmt.Sprintf("invalid document_id %q", rawID)))
			}
			docIDs = append(docIDs, id)
		}
		docListResp, dErr := k.DomainSVC.ListDocument(ctx, &service.ListDocumentRequest{
			DocumentIDs: docIDs,
			SelectAll:   true,
		})
		if dErr != nil {
			return nil, dErr
		}
		if len(docListResp.Documents) != len(docIDs) {
			return nil, errorx.New(errno.ErrKnowledgePermissionCode, errorx.KV("msg", "document not found or permission denied"))
		}
		for _, doc := range docListResp.Documents {
			if err = permission.AssertResourceInSpace(doc.SpaceID, spaceID); err != nil {
				return nil, errorx.New(errno.ErrKnowledgePermissionCode, errorx.KV("msg", err.Error()))
			}
			if _, ok := allowedDatasetSet[doc.KnowledgeID]; !ok {
				return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", fmt.Sprintf("document %d does not belong to requested dataset_ids", doc.ID)))
			}
		}
	}

	searchType := model.SearchTypeHybrid
	switch strings.ToLower(strings.TrimSpace(req.SearchType)) {
	case "", "hybrid":
		searchType = model.SearchTypeHybrid
	case "semantic":
		searchType = model.SearchTypeSemantic
	case "full_text":
		searchType = model.SearchTypeFullText
	default:
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", fmt.Sprintf("invalid search_type %q: must be semantic, full_text, or hybrid", req.SearchType)))
	}

	topK := int64(5)
	if req.TopK != nil {
		if *req.TopK < 1 || *req.TopK > 50 {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "top_k must be between 1 and 50"))
		}
		topK = *req.TopK
	}

	minScore := 0.5
	if req.MinScore != nil {
		if *req.MinScore < 0.0 || *req.MinScore > 1.0 {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "min_score must be between 0.0 and 1.0"))
		}
		minScore = *req.MinScore
	}

	retrieveResp, err := k.DomainSVC.Retrieve(ctx, &service.RetrieveRequest{
		Query:        query,
		KnowledgeIDs: knowledgeIDs,
		DocumentIDs:  docIDs,
		Strategy: &model.RetrievalStrategy{
			TopK:         ptr.Of(topK),
			MinScore:     ptr.Of(minScore),
			SelectType:   model.SelectTypeOnDemand,
			SearchType:   searchType,
			EnableRerank: req.EnableRerank,
		},
	})
	if err != nil {
		logs.CtxErrorf(ctx, "retrieve dataset failed, err: %v", err)
		return nil, err
	}

	chunks := make([]*OpenAPIRetrieveChunk, 0, len(retrieveResp.RetrieveSlices))
	for _, rs := range retrieveResp.RetrieveSlices {
		if rs == nil || rs.Slice == nil {
			continue
		}
		extra := rs.Slice.Extra
		if extra == nil {
			extra = map[string]string{}
		}
		chunks = append(chunks, &OpenAPIRetrieveChunk{
			SliceID:      strconv.FormatInt(rs.Slice.ID, 10),
			DocumentID:   strconv.FormatInt(rs.Slice.DocumentID, 10),
			DocumentName: rs.Slice.DocumentName,
			DatasetID:    strconv.FormatInt(rs.Slice.KnowledgeID, 10),
			Content:      rs.Slice.GetSliceContent(),
			Score:        rs.Score,
			Extra:        extra,
		})
	}

	return &OpenAPIRetrieveDatasetResponse{
		Code:   0,
		Msg:    "",
		Data:   &OpenAPIRetrieveDatasetData{Chunks: chunks},
		Detail: openAPIDetailFromCtx(ctx),
	}, nil
}
