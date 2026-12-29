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

package knowledge

import (
	"context"
	"encoding/base64"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/bytedance/sonic"

	dataset "github.com/newcoze/newcoze/backend/api/model/data/knowledge"
	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	model "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	crossuser "github.com/newcoze/newcoze/backend/crossdomain/user"
	"github.com/newcoze/newcoze/backend/domain/group"
	"github.com/newcoze/newcoze/backend/domain/knowledge/entity"
	"github.com/newcoze/newcoze/backend/domain/knowledge/service"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/domain/star"
	"github.com/newcoze/newcoze/backend/infra/document/parser"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/pkg/lang/slices"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type KnowledgeApplicationService struct {
	DomainSVC service.Knowledge
	storage   storage.Storage
}

var KnowledgeSVC = &KnowledgeApplicationService{}

func isAllowedKnowledgeExt(ext string) bool {
	switch ext {
	case "pdf", "docx", "md", "txt", "xlsx", "csv":
		return true
	}
	return false
}

func (k *KnowledgeApplicationService) requireWebSpaceRole(ctx context.Context, spaceID int64, action permission.Action) (int64, error) {
	uid := ctxutil.GetUIDFromCtx(ctx)
	if uid == nil {
		return 0, errorx.New(errno.ErrKnowledgePermissionCode, errorx.KV("msg", "session required"))
	}
	if spaceID <= 0 {
		return 0, errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "resource not found"))
	}
	role, ok, err := crossuser.DefaultSVC().GetSpaceUserRole(ctx, spaceID, *uid)
	if err != nil {
		return 0, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	if !ok {
		return 0, errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "resource not found"))
	}
	if err := permission.CheckRoleForAction(role, action); err != nil {
		return 0, errorx.New(errno.ErrKnowledgePermissionCode, errorx.KV("msg", err.Error()))
	}
	return *uid, nil
}

func (k *KnowledgeApplicationService) isWebSpaceEditor(ctx context.Context, spaceID, uid int64) (bool, error) {
	role, ok, err := crossuser.DefaultSVC().GetSpaceUserRole(ctx, spaceID, uid)
	if err != nil {
		return false, err
	}
	return ok && role == crossuser.SpaceRoleEditor, nil
}

func (k *KnowledgeApplicationService) requireOpenAPISpace(ctx context.Context, reqSpaceID int64) (int64, error) {
	apiKey := ctxutil.GetApiAuthFromCtx(ctx)
	if apiKey == nil || !apiKey.HasValidSpaceBinding() {
		return 0, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "api key space_id is invalid"))
	}
	if reqSpaceID > 0 {
		if !apiKey.HasSpaceAccess(reqSpaceID) {
			return 0, errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "resource not found"))
		}
		return reqSpaceID, nil
	}
	if apiKey.AllSpaces {
		return 0, nil
	}
	ids := apiKey.EffectiveSpaceIDs()
	if len(ids) == 0 {
		return 0, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "api key space_id is invalid"))
	}
	return ids[0], nil
}

func (k *KnowledgeApplicationService) checkKnowledgeAccess(ctx context.Context, knowledgeID int64, fromOpenAPI bool, action permission.Action) (*model.Knowledge, int64, error) {
	if knowledgeID <= 0 {
		return nil, 0, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "knowledge id is required"))
	}
	getResp, err := k.DomainSVC.GetKnowledgeByID(ctx, &service.GetKnowledgeByIDRequest{KnowledgeID: knowledgeID})
	if err != nil {
		return nil, 0, err
	}
	if getResp == nil || getResp.Knowledge == nil {
		return nil, 0, errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "knowledge not found"))
	}
	kn := getResp.Knowledge
	if fromOpenAPI {
		apiKey := ctxutil.GetApiAuthFromCtx(ctx)
		if apiKey == nil || !apiKey.HasValidSpaceBinding() {
			return nil, 0, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "api key space_id is invalid"))
		}
		if !apiKey.HasSpaceAccess(kn.SpaceID) {
			return nil, 0, errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "dataset not found"))
		}
		return kn, 0, nil
	}
	uid, err := k.requireWebSpaceRole(ctx, kn.SpaceID, action)
	if err != nil {
		return nil, 0, err
	}
	return kn, uid, nil
}

func (k *KnowledgeApplicationService) checkDocumentAccess(ctx context.Context, docIDs []int64, fromOpenAPI bool, action permission.Action) (int64, error) {
	if len(docIDs) == 0 {
		return 0, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "document ids is empty"))
	}
	listResp, err := k.DomainSVC.ListDocument(ctx, &service.ListDocumentRequest{DocumentIDs: docIDs, SelectAll: true})
	if err != nil {
		return 0, err
	}
	found := make(map[int64]bool, len(listResp.Documents))
	seenKB := make(map[int64]bool)
	uid := int64(0)
	for _, doc := range listResp.Documents {
		found[doc.ID] = true
		if seenKB[doc.KnowledgeID] {
			continue
		}
		seenKB[doc.KnowledgeID] = true
		_, u, err := k.checkKnowledgeAccess(ctx, doc.KnowledgeID, fromOpenAPI, action)
		if err != nil {
			return 0, err
		}
		if u > 0 {
			uid = u
		}
	}
	for _, id := range docIDs {
		if !found[id] {
			return 0, errorx.New(errno.ErrKnowledgeDocumentNotExistCode, errorx.KV("msg", "document not found"))
		}
	}
	return uid, nil
}

func (k *KnowledgeApplicationService) checkSliceAccess(ctx context.Context, sliceIDs []int64, action permission.Action) (int64, error) {
	if len(sliceIDs) == 0 {
		return 0, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "slice ids is empty"))
	}
	docIDs := make([]int64, 0, len(sliceIDs))
	seen := make(map[int64]bool, len(sliceIDs))
	for _, sid := range sliceIDs {
		getSliceResp, err := k.DomainSVC.GetSlice(ctx, &service.GetSliceRequest{SliceID: sid})
		if err != nil || getSliceResp == nil || getSliceResp.Slice == nil {
			return 0, errorx.New(errno.ErrKnowledgeSliceNotExistCode, errorx.KV("msg", "slice not found in draft"))
		}
		if !seen[getSliceResp.Slice.DocumentID] {
			seen[getSliceResp.Slice.DocumentID] = true
			docIDs = append(docIDs, getSliceResp.Slice.DocumentID)
		}
	}
	return k.checkDocumentAccess(ctx, docIDs, false, action)
}

func (k *KnowledgeApplicationService) updateKnowledgeInternal(ctx context.Context, knowledgeID int64, name, description *string, iconURI *string, status *dataset.DatasetStatus, gateConfig *string) error {
	updateReq := service.UpdateKnowledgeRequest{KnowledgeID: knowledgeID}
	if name != nil && len(*name) != 0 {
		updateReq.Name = name
	}
	if description != nil {
		updateReq.Description = description
	}
	if iconURI != nil {
		updateReq.IconUri = iconURI
	}
	if status != nil {
		updateReq.Status = ptr.Of(convertDatasetStatus2Entity(*status))
	}
	if gateConfig != nil {
		if err := validateGateConfigJSON(*gateConfig); err != nil {
			return err
		}
		canon := canonicalGateConfigJSON(*gateConfig)
		updateReq.GateConfig = &canon
	}
	if err := k.DomainSVC.UpdateKnowledge(ctx, &updateReq); err != nil {
		logs.CtxErrorf(ctx, "update knowledge failed, err: %v", err)
		return err
	}
	return nil
}

func (k *KnowledgeApplicationService) buildListKnowledgeRequest(ctx context.Context, spaceID int64, name *string, page, pageSize int) (*service.ListKnowledgeRequest, error) {
	if spaceID <= 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "space_id is required"))
	}
	request := service.ListKnowledgeRequest{}
	if page > 0 {
		request.Page = &page
	}
	if pageSize > 0 {
		request.PageSize = &pageSize
	}
	orderBy := model.OrderUpdatedAt
	orderType := model.OrderTypeDesc
	request.Order = &orderBy
	request.OrderType = &orderType
	if name != nil && *name != "" {
		request.Query = name
	}
	request.SpaceID = &spaceID
	return &request, nil
}

func (k *KnowledgeApplicationService) createKnowledgeInternal(ctx context.Context, name, description string, spaceID, creatorID, embeddingProfileID int64, iconURI string, chunkStrategy *dataset.ChunkStrategy) (*service.CreateKnowledgeResponse, error) {
	if chunkStrategy != nil && chunkStrategy.ChunkType == dataset.ChunkType_LevelChunk {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "level chunk (chunk_type=2) is not supported"))
	}
	csStr := "{}"
	if chunkStrategy != nil {
		csBytes, mErr := sonic.Marshal(convertChunkingStrategy2Entity(chunkStrategy))
		if mErr != nil {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", mErr.Error()))
		}
		csStr = string(csBytes)
	}
	if iconURI == "" {
		iconURI = getIconURI()
	}
	return k.DomainSVC.CreateKnowledge(ctx, &service.CreateKnowledgeRequest{
		Name:               name,
		Description:        description,
		CreatorID:          creatorID,
		SpaceID:            spaceID,
		IconUri:            iconURI,
		EmbeddingProfileID: embeddingProfileID,
		ChunkStrategy:      csStr,
	})
}

func (k *KnowledgeApplicationService) CreateKnowledge(ctx context.Context, req *dataset.CreateDatasetRequest) (*dataset.CreateDatasetResponse, error) {
	uid, err := k.requireWebSpaceRole(ctx, req.GetSpaceID(), permission.ActionWrite)
	if err != nil {
		return dataset.NewCreateDatasetResponse(), err
	}
	domainResp, err := k.createKnowledgeInternal(ctx, req.GetName(), req.GetDescription(), req.GetSpaceID(), uid, req.GetEmbeddingProfileID(), req.GetIconURI(), req.ChunkStrategy)
	if err != nil {
		return dataset.NewCreateDatasetResponse(), err
	}
	return &dataset.CreateDatasetResponse{DatasetID: domainResp.KnowledgeID}, nil
}

func (k *KnowledgeApplicationService) DatasetDetail(ctx context.Context, req *dataset.DatasetDetailRequest) (*dataset.DatasetDetailResponse, error) {
	datasetIDs, err := slices.TransformWithErrorCheck(req.GetDatasetIds(), func(s string) (int64, error) {
		return strconv.ParseInt(s, 10, 64)
	})
	if err != nil {
		return dataset.NewDatasetDetailResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid dataset_id in list"))
	}
	if len(datasetIDs) == 0 {
		return dataset.NewDatasetDetailResponse(), nil
	}
	spaceID := req.GetSpaceID()
	var uid int64
	if spaceID > 0 {
		uid, err = k.requireWebSpaceRole(ctx, spaceID, permission.ActionRead)
		if err != nil {
			return dataset.NewDatasetDetailResponse(), err
		}
	} else {
		ctxUID := ctxutil.GetUIDFromCtx(ctx)
		if ctxUID == nil {
			return dataset.NewDatasetDetailResponse(), errorx.New(errno.ErrKnowledgePermissionCode, errorx.KV("msg", "session required"))
		}
		uid = *ctxUID
	}
	var spaceFilter *int64
	if spaceID > 0 {
		spaceFilter = &spaceID
	}
	domainResp, err := k.DomainSVC.ListKnowledge(ctx, &service.ListKnowledgeRequest{IDs: datasetIDs, SpaceID: spaceFilter})
	if err != nil {
		return dataset.NewDatasetDetailResponse(), err
	}
	if len(domainResp.KnowledgeList) == 0 {
		return dataset.NewDatasetDetailResponse(), errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "knowledge not found"))
	}
	for _, kn := range domainResp.KnowledgeList {
		if spaceID > 0 && kn.SpaceID != spaceID {
			return dataset.NewDatasetDetailResponse(), errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "dataset not found"))
		}
		if spaceID == 0 {
			if _, _, err := k.checkKnowledgeAccess(ctx, kn.ID, false, permission.ActionRead); err != nil {
				return dataset.NewDatasetDetailResponse(), err
			}
		}
	}
	canEdit, err := k.isWebSpaceEditor(ctx, domainResp.KnowledgeList[0].SpaceID, uid)
	if err != nil {
		return dataset.NewDatasetDetailResponse(), err
	}
	knowledgeMap, err := batchConvertKnowledgeEntity2Model(ctx, domainResp.KnowledgeList, canEdit)
	if err != nil {
		return dataset.NewDatasetDetailResponse(), err
	}
	resp := dataset.NewDatasetDetailResponse()
	resp.DatasetDetails = make(map[string]*dataset.Dataset, len(knowledgeMap))
	for id, d := range knowledgeMap {
		resp.DatasetDetails[strconv.FormatInt(id, 10)] = d
	}
	return resp, nil
}

func (k *KnowledgeApplicationService) ListKnowledge(ctx context.Context, req *dataset.ListDatasetRequest) (*dataset.ListDatasetResponse, error) {
	uid, err := k.requireWebSpaceRole(ctx, req.GetSpaceID(), permission.ActionRead)
	if err != nil {
		return dataset.NewListDatasetResponse(), err
	}
	var name *string
	if req.GetFilter() != nil && req.GetFilter().GetName() != "" {
		nv := req.GetFilter().GetName()
		name = &nv
	}
	page, pageSize := 1, 20
	if req.Page != nil && *req.Page > 0 {
		page = int(*req.Page)
	}
	if req.Size != nil && *req.Size > 0 {
		pageSize = int(*req.Size)
		if pageSize > 100 {
			pageSize = 100
		}
	}
	request, err := k.buildListKnowledgeRequest(ctx, req.GetSpaceID(), name, page, pageSize)
	if err != nil {
		return dataset.NewListDatasetResponse(), err
	}
	if req.GetFilter() != nil && len(req.GetFilter().GetDatasetIds()) > 0 {
		request.IDs, err = slices.TransformWithErrorCheck(req.GetFilter().GetDatasetIds(), func(s string) (int64, error) {
			return strconv.ParseInt(s, 10, 64)
		})
		if err != nil {
			return dataset.NewListDatasetResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid dataset_ids"))
		}
	}
	if req.GetOrderField() == dataset.OrderField_CreateTime {
		request.Order = ptr.Of(model.OrderCreatedAt)
	}
	if req.GetOrderType() == dataset.OrderType_Asc {
		request.OrderType = ptr.Of(model.OrderTypeAsc)
	}
	domainResp, err := k.DomainSVC.ListKnowledge(ctx, request)
	if err != nil {
		return dataset.NewListDatasetResponse(), err
	}
	editorFlag, err := k.isWebSpaceEditor(ctx, req.GetSpaceID(), uid)
	if err != nil {
		return dataset.NewListDatasetResponse(), err
	}
	resp := dataset.NewListDatasetResponse()
	resp.Total = int32(domainResp.Total)
	knowledgeMap, err := batchConvertKnowledgeEntity2Model(ctx, domainResp.KnowledgeList, editorFlag)
	if err != nil {
		return dataset.NewListDatasetResponse(), err
	}
	resp.DatasetList = make([]*dataset.Dataset, 0, len(domainResp.KnowledgeList))
	for i := range domainResp.KnowledgeList {
		if d := knowledgeMap[domainResp.KnowledgeList[i].ID]; d != nil {
			resp.DatasetList = append(resp.DatasetList, d)
		}
	}
	return resp, nil
}

func (k *KnowledgeApplicationService) UpdateKnowledge(ctx context.Context, req *dataset.UpdateDatasetRequest) (*dataset.UpdateDatasetResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionWrite); err != nil {
		return dataset.NewUpdateDatasetResponse(), err
	}
	if err := k.updateKnowledgeInternal(ctx, req.GetDatasetID(), &req.Name, &req.Description, &req.IconURI, req.Status, req.GateConfig); err != nil {
		return dataset.NewUpdateDatasetResponse(), err
	}
	return &dataset.UpdateDatasetResponse{}, nil
}

func (k *KnowledgeApplicationService) CreateDocument(ctx context.Context, req *dataset.CreateDocumentRequest, fromOpenAPI bool) (*dataset.CreateDocumentResponse, error) {
	knowledgeInfo, uid, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), fromOpenAPI, permission.ActionWrite)
	if err != nil {
		return dataset.NewCreateDocumentResponse(), err
	}
	if knowledgeInfo.SourceType == model.KnowledgeSourceTypeExternal {
		return dataset.NewCreateDocumentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "external knowledge base is read-only"))
	}
	if len(req.DocumentBases) == 0 || len(req.DocumentBases) > 50 {
		return dataset.NewCreateDocumentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "document_bases count must be in 1..50"))
	}
	if req.GetChunkStrategy() != nil && req.GetChunkStrategy().ChunkType == dataset.ChunkType_LevelChunk {
		return dataset.NewCreateDocumentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "chunk_type=2 level chunk is not supported"))
	}
	hasLocal, hasInline := false, false
	for _, db := range req.DocumentBases {
		if db == nil || db.SourceInfo == nil {
			return dataset.NewCreateDocumentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "document_bases item or source_info is nil"))
		}
		si := db.SourceInfo
		nLocal := strings.TrimSpace(si.GetTosURI()) != ""
		nInline := strings.TrimSpace(si.GetFileBase64()) != "" || si.GetCustomContent() != ""
		if (nLocal && nInline) || (!nLocal && !nInline) {
			return dataset.NewCreateDocumentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "each document_base must specify exactly one of tos_uri, file_base64, custom_content"))
		}
		if nLocal {
			hasLocal = true
		} else {
			hasInline = true
		}
	}
	if hasLocal && hasInline {
		return dataset.NewCreateDocumentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "tos_uri and inline content cannot be mixed in one CreateDocument request"))
	}
	documents := make([]*entity.Document, 0, len(req.DocumentBases))
	for i, db := range req.DocumentBases {
		si := db.SourceInfo
		doc := entity.Document{
			KnowledgeID:      req.GetDatasetID(),
			ParsingStrategy:  convertParsingStrategy2Entity(req.GetParsingStrategy()),
			ChunkingStrategy: convertChunkingStrategy2Entity(req.GetChunkStrategy()),
		}
		doc.Info.Name = strings.TrimSpace(db.GetName())
		doc.Info.CreatorID = uid
		doc.Info.SpaceID = knowledgeInfo.SpaceID

		if uri := strings.TrimSpace(si.GetTosURI()); uri != "" {
			ext := strings.ToLower(GetExtension(uri))
			if ext == "markdown" {
				ext = "md"
			}
			if !isAllowedKnowledgeExt(ext) {
				return dataset.NewCreateDocumentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "unsupported file extension: "+ext))
			}
			if doc.Info.Name == "" {
				doc.Info.Name = path.Base(uri)
			}
			doc.Source = entity.DocumentSourceLocal
			doc.URI = uri
			doc.FileExtension = parser.FileExtension(ext)
			if k.storage != nil {
				if fi, headErr := k.storage.HeadObject(ctx, uri); headErr == nil && fi != nil {
					doc.Size = fi.Size
				} else {
					logs.CtxWarnf(ctx, "head document object %s failed: %v", uri, headErr)
				}
			}
		} else {
			ext := strings.ToLower(GetExtension(doc.Info.Name))
			if ext == "markdown" {
				ext = "md"
			}
			if rawB64 := strings.TrimSpace(si.GetFileBase64()); rawB64 != "" {
				cleanB64 := strings.NewReplacer("\r", "", "\n", "").Replace(rawB64)
				b, decErr := base64.StdEncoding.DecodeString(cleanB64)
				if decErr != nil {
					return dataset.NewCreateDocumentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "file_base64 decode failed"))
				}
				if len(b) > 50*1024*1024 {
					return dataset.NewCreateDocumentResponse(), errorx.New(errno.ErrKnowledgeDocOversizeCode, errorx.KV("msg", "file exceeds 50 MiB limit"))
				}
				if ext == "" {
					ext = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(si.GetFileType()), "."))
					if ext == "markdown" {
						ext = "md"
					}
				}
				if !isAllowedKnowledgeExt(ext) {
					return dataset.NewCreateDocumentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "unsupported inline file extension: "+ext))
				}
				doc.RawContent = string(b)
				doc.Size = int64(len(b))
			} else {
				content := si.GetCustomContent()
				if strings.TrimSpace(content) == "" {
					return dataset.NewCreateDocumentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "custom_content must not be blank"))
				}
				if len([]byte(content)) > 50*1024*1024 {
					return dataset.NewCreateDocumentResponse(), errorx.New(errno.ErrKnowledgeDocOversizeCode, errorx.KV("msg", "custom_content exceeds 50 MiB limit"))
				}
				if ext == "" {
					ext = "txt"
				}
				if !isAllowedKnowledgeExt(ext) {
					return dataset.NewCreateDocumentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "unsupported custom_content extension: "+ext))
				}
				doc.RawContent = content
				doc.Size = int64(len(content))
			}
			if doc.Info.Name == "" {
				doc.Info.Name = fmt.Sprintf("doc_%d.%s", i+1, ext)
			} else if GetExtension(doc.Info.Name) == "" {
				doc.Info.Name = doc.Info.Name + "." + ext
			}
			doc.Source = entity.DocumentSourceCustom
			doc.FileExtension = parser.FileExtension(ext)
		}
		documents = append(documents, &doc)
	}
	resp := dataset.NewCreateDocumentResponse()
	createResp, err := k.DomainSVC.CreateDocument(ctx, &service.CreateDocumentRequest{Documents: documents})
	if err != nil {
		logs.CtxErrorf(ctx, "create document failed, err: %v", err)
		return resp, err
	}
	resp.DocumentInfos = make([]*dataset.DocumentInfo, 0, len(createResp.Documents))
	for i := range createResp.Documents {
		resp.DocumentInfos = append(resp.DocumentInfos, convertDocument2Model(createResp.Documents[i]))
	}
	return resp, nil
}

func (k *KnowledgeApplicationService) ListDocument(ctx context.Context, req *dataset.ListDocumentRequest, fromOpenAPI bool) (*dataset.ListDocumentResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), fromOpenAPI, permission.ActionRead); err != nil {
		return dataset.NewListDocumentResponse(), err
	}
	limit := int(req.GetSize())
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	page := int(req.GetPage())
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * limit
	var docIDs []int64
	var err error
	if len(req.GetDocumentIds()) != 0 {
		docIDs, err = slices.TransformWithErrorCheck(req.GetDocumentIds(), func(s string) (int64, error) {
			return strconv.ParseInt(s, 10, 64)
		})
		if err != nil {
			return dataset.NewListDocumentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid document_ids"))
		}
	}
	listResp, err := k.DomainSVC.ListDocument(ctx, &service.ListDocumentRequest{
		KnowledgeID: req.GetDatasetID(),
		DocumentIDs: docIDs,
		Keyword:     req.Keyword,
		Limit:       &limit,
		Offset:      &offset,
	})
	if err != nil {
		return dataset.NewListDocumentResponse(), err
	}
	resp := dataset.NewListDocumentResponse()
	resp.Total = int32(listResp.Total)
	resp.DocumentInfos = make([]*dataset.DocumentInfo, 0, len(listResp.Documents))
	for i := range listResp.Documents {
		resp.DocumentInfos = append(resp.DocumentInfos, convertDocument2Model(listResp.Documents[i]))
	}
	return resp, nil
}

func (k *KnowledgeApplicationService) UpdateDocument(ctx context.Context, req *dataset.UpdateDocumentRequest, fromOpenAPI bool) (*dataset.UpdateDocumentResponse, error) {
	if _, err := k.checkDocumentAccess(ctx, []int64{req.GetDocumentID()}, fromOpenAPI, permission.ActionWrite); err != nil {
		return dataset.NewUpdateDocumentResponse(), err
	}
	if req.DocumentName != nil {
		name := strings.TrimSpace(*req.DocumentName)
		if name == "" || len([]rune(name)) > 128 {
			return dataset.NewUpdateDocumentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "document_name length must be 1..128 chars"))
		}
		req.DocumentName = &name
	}
	if err := k.DomainSVC.UpdateDocument(ctx, &service.UpdateDocumentRequest{
		DocumentID:   req.GetDocumentID(),
		DocumentName: req.DocumentName,
	}); err != nil {
		return dataset.NewUpdateDocumentResponse(), err
	}
	return &dataset.UpdateDocumentResponse{}, nil
}

func (k *KnowledgeApplicationService) Resegment(ctx context.Context, req *dataset.ResegmentRequest) (*dataset.ResegmentResponse, error) {
	docIDs, err := slices.TransformWithErrorCheck(req.GetDocumentIds(), func(s string) (int64, error) {
		return strconv.ParseInt(s, 10, 64)
	})
	if err != nil {
		return dataset.NewResegmentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid document_ids"))
	}
	if _, err = k.checkDocumentAccess(ctx, docIDs, false, permission.ActionWrite); err != nil {
		return dataset.NewResegmentResponse(), err
	}
	if req.GetChunkStrategy() != nil && req.GetChunkStrategy().ChunkType == dataset.ChunkType_LevelChunk {
		return dataset.NewResegmentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "chunk_type=2 level chunk is not supported"))
	}
	resp := dataset.NewResegmentResponse()
	resp.DocumentInfos = make([]*dataset.DocumentInfo, 0, len(docIDs))
	for _, docID := range docIDs {
		var cs *entity.ChunkingStrategy
		if req.GetChunkStrategy() != nil {
			cs = convertChunkingStrategy2Entity(req.GetChunkStrategy())
		}
		var ps *entity.ParsingStrategy
		if req.GetParsingStrategy() != nil {
			ps = convertParsingStrategy2Entity(req.GetParsingStrategy())
		}
		resegmentResp, err := k.DomainSVC.ResegmentDocument(ctx, &service.ResegmentDocumentRequest{
			DocumentID:       docID,
			ChunkingStrategy: cs,
			ParsingStrategy:  ps,
		})
		if err != nil {
			return dataset.NewResegmentResponse(), err
		}
		resp.DocumentInfos = append(resp.DocumentInfos, &dataset.DocumentInfo{
			Name: resegmentResp.Document.Name, DocumentID: resegmentResp.Document.ID,
		})
	}
	return resp, nil
}

func (k *KnowledgeApplicationService) CreateSlice(ctx context.Context, req *dataset.CreateSliceRequest) (*dataset.CreateSliceResponse, error) {
	uid, err := k.checkDocumentAccess(ctx, []int64{req.GetDocumentID()}, false, permission.ActionWrite)
	if err != nil {
		return dataset.NewCreateSliceResponse(), err
	}
	rawText := strings.TrimSpace(req.GetRawText())
	if rawText == "" {
		return dataset.NewCreateSliceResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "raw_text must not be empty"))
	}
	createResp, err := k.DomainSVC.CreateSlice(ctx, &service.CreateSliceRequest{
		DocumentID: req.GetDocumentID(),
		CreatorID:  uid,
		Position:   req.GetSequence(),
		RawContent: []*model.SliceContent{{Type: model.SliceContentTypeText, Text: ptr.Of(rawText)}},
	})
	if err != nil {
		return dataset.NewCreateSliceResponse(), err
	}
	return &dataset.CreateSliceResponse{SliceID: createResp.SliceID}, nil
}

func (k *KnowledgeApplicationService) DeleteSlice(ctx context.Context, req *dataset.DeleteSliceRequest) (*dataset.DeleteSliceResponse, error) {
	sliceIDs := make([]int64, 0, len(req.GetSliceIds()))
	for _, s := range req.GetSliceIds() {
		sliceID, err := strconv.ParseInt(s, 10, 64)
		if err != nil || sliceID <= 0 {
			return dataset.NewDeleteSliceResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid slice_id"))
		}
		sliceIDs = append(sliceIDs, sliceID)
	}
	if len(sliceIDs) == 0 {
		return dataset.NewDeleteSliceResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "slice_ids must not be empty"))
	}
	if _, err := k.checkSliceAccess(ctx, sliceIDs, permission.ActionWrite); err != nil {
		return dataset.NewDeleteSliceResponse(), err
	}
	// 领域 DeleteSlice 保持单切片 DTO 签名，逐条独立原子执行（每条失败时已完成的删除已落库，调用方按返回错误重新拉取列表）。
	for _, sliceID := range sliceIDs {
		if err := k.DomainSVC.DeleteSlice(ctx, &service.DeleteSliceRequest{SliceID: sliceID}); err != nil {
			return dataset.NewDeleteSliceResponse(), err
		}
	}
	return &dataset.DeleteSliceResponse{}, nil
}

func (k *KnowledgeApplicationService) UpdateSlice(ctx context.Context, req *dataset.UpdateSliceRequest) (*dataset.UpdateSliceResponse, error) {
	uid, err := k.checkSliceAccess(ctx, []int64{req.GetSliceID()}, permission.ActionWrite)
	if err != nil {
		return dataset.NewUpdateSliceResponse(), err
	}
	rawText := strings.TrimSpace(req.GetRawText())
	if rawText == "" {
		return dataset.NewUpdateSliceResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "raw_text must not be empty"))
	}
	getSliceResp, err := k.DomainSVC.GetSlice(ctx, &service.GetSliceRequest{SliceID: req.GetSliceID()})
	if err != nil || getSliceResp == nil || getSliceResp.Slice == nil {
		return dataset.NewUpdateSliceResponse(), errorx.New(errno.ErrKnowledgeSliceNotExistCode, errorx.KV("msg", "slice not found"))
	}
	docID := getSliceResp.Slice.DocumentID
	err = k.DomainSVC.UpdateSlice(ctx, &service.UpdateSliceRequest{
		SliceID:    req.GetSliceID(),
		DocumentID: docID,
		CreatorID:  uid,
		RawContent: []*model.SliceContent{{Type: model.SliceContentTypeText, Text: ptr.Of(rawText)}},
	})
	if err != nil {
		return dataset.NewUpdateSliceResponse(), err
	}
	return &dataset.UpdateSliceResponse{}, nil
}

func (k *KnowledgeApplicationService) ListSlice(ctx context.Context, req *dataset.ListSliceRequest) (*dataset.ListSliceResponse, error) {
	if req.DatasetID != nil && *req.DatasetID > 0 {
		if _, _, err := k.checkKnowledgeAccess(ctx, *req.DatasetID, false, permission.ActionRead); err != nil {
			return dataset.NewListSliceResponse(), err
		}
	} else if req.DocumentID != nil && *req.DocumentID > 0 {
		if _, err := k.checkDocumentAccess(ctx, []int64{*req.DocumentID}, false, permission.ActionRead); err != nil {
			return dataset.NewListSliceResponse(), err
		}
	} else {
		return dataset.NewListSliceResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "dataset_id or document_id is required"))
	}
	listResp, err := k.DomainSVC.ListSlice(ctx, &service.ListSliceRequest{
		KnowledgeID: req.DatasetID,
		DocumentID:  req.DocumentID,
		Keyword:     req.Keyword,
		Sequence:    req.GetSequence(),
		Limit:       req.GetPageSize(),
	})
	if err != nil {
		return dataset.NewListSliceResponse(), err
	}
	resp := dataset.NewListSliceResponse()
	resp.Total = int64(listResp.Total)
	resp.Hasmore = listResp.HasMore
	resp.Slices = make([]*dataset.SliceInfo, 0, len(listResp.Slices))
	for i := range listResp.Slices {
		resp.Slices = append(resp.Slices, convertSlice2Model(listResp.Slices[i]))
	}
	return resp, nil
}

func (k *KnowledgeApplicationService) deleteKnowledgeInternal(ctx context.Context, knowledgeID int64) error {
	err := k.DomainSVC.DeleteKnowledge(ctx, &service.DeleteKnowledgeRequest{
		KnowledgeID: knowledgeID,
	})
	if err != nil {
		logs.CtxErrorf(ctx, "delete knowledge failed, err: %v", err)
		return err
	}
	return nil
}

func (k *KnowledgeApplicationService) DeleteKnowledge(ctx context.Context, req *dataset.DeleteDatasetRequest) (*dataset.DeleteDatasetResponse, error) {
	kn, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionWrite)
	if err != nil {
		return nil, err
	}

	err = k.deleteKnowledgeInternal(ctx, req.GetDatasetID())
	if err != nil {
		return dataset.NewDeleteDatasetResponse(), err
	}

	_ = star.Default().Delete(ctx, kn.SpaceID, star.ResTypeKnowledge, req.GetDatasetID())
	_ = group.Default().RemoveItem(ctx, kn.SpaceID, group.ResTypeKnowledge, req.GetDatasetID())

	return &dataset.DeleteDatasetResponse{}, nil
}

func (k *KnowledgeApplicationService) DeleteDocument(ctx context.Context, req *dataset.DeleteDocumentRequest, fromOpenAPI bool) (*dataset.DeleteDocumentResponse, error) {
	if len(req.GetDocumentIds()) == 0 {
		return dataset.NewDeleteDocumentResponse(), errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "document ids is empty"))
	}

	transformedIDs, err := slices.TransformWithErrorCheck(req.GetDocumentIds(), func(s string) (int64, error) {
		id, err := strconv.ParseInt(s, 10, 64)
		return id, err
	})
	if err != nil {
		logs.CtxErrorf(ctx, "convert string ids failed, err: %v", err)
		return dataset.NewDeleteDocumentResponse(), err
	}

	if _, err = k.checkDocumentAccess(ctx, transformedIDs, fromOpenAPI, permission.ActionWrite); err != nil {
		return dataset.NewDeleteDocumentResponse(), err
	}

	for _, docID := range transformedIDs {
		err = k.DomainSVC.DeleteDocument(ctx, &service.DeleteDocumentRequest{
			DocumentID: docID,
		})
		if err != nil {
			logs.CtxErrorf(ctx, "delete document failed, err: %v", err)
			return dataset.NewDeleteDocumentResponse(), err
		}
	}
	return &dataset.DeleteDocumentResponse{}, nil
}

func (k *KnowledgeApplicationService) GetDocumentProgress(ctx context.Context, req *dataset.GetDocumentProgressRequest) (*dataset.GetDocumentProgressResponse, error) {
	docIDs, err := slices.TransformWithErrorCheck(req.GetDocumentIds(), func(s string) (int64, error) {
		id, err := strconv.ParseInt(s, 10, 64)
		return id, err
	})
	if err != nil {
		logs.CtxErrorf(ctx, "convert string ids failed, err: %v", err)
		return dataset.NewGetDocumentProgressResponse(), err
	}
	if _, err = k.checkDocumentAccess(ctx, docIDs, false, permission.ActionRead); err != nil {
		return dataset.NewGetDocumentProgressResponse(), err
	}

	domainResp, err := k.DomainSVC.MGetDocumentProgress(ctx, &service.MGetDocumentProgressRequest{
		DocumentIDs: docIDs,
	})
	if err != nil {
		logs.CtxErrorf(ctx, "mget document progress failed, err: %v", err)
		return dataset.NewGetDocumentProgressResponse(), err
	}
	resp := dataset.NewGetDocumentProgressResponse()
	resp.Data = make([]*dataset.DocumentProgress, 0)
	for i := range domainResp.ProgressList {
		resp.Data = append(resp.Data, &dataset.DocumentProgress{
			DocumentID:     domainResp.ProgressList[i].ID,
			Progress:       int32(domainResp.ProgressList[i].Progress),
			Status:         convertDocumentStatus2Model(domainResp.ProgressList[i].Status),
			StatusDescript: &domainResp.ProgressList[i].StatusMsg,
			DocumentName:   domainResp.ProgressList[i].Name,
			RemainingTime:  &domainResp.ProgressList[i].RemainingSec,
			Size:           &domainResp.ProgressList[i].Size,
			Type:           &domainResp.ProgressList[i].FileExtension,
			URL:            ptr.Of(domainResp.ProgressList[i].URL),
		})
	}
	return resp, nil
}

func (k *KnowledgeApplicationService) CreateDocumentReview(ctx context.Context, req *dataset.CreateDocumentReviewRequest) (*dataset.CreateDocumentReviewResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionWrite); err != nil {
		return nil, err
	}

	createResp, err := k.DomainSVC.CreateDocumentReview(ctx, convertCreateDocReviewReq(req))
	if err != nil {
		logs.CtxErrorf(ctx, "create document review failed, err: %v", err)
		return dataset.NewCreateDocumentReviewResponse(), err
	}
	resp := dataset.NewCreateDocumentReviewResponse()
	resp.DatasetID = req.GetDatasetID()
	resp.Reviews = slices.Transform(createResp.Reviews, func(item *entity.Review) *dataset.Review {
		return &dataset.Review{
			ReviewID:      item.ReviewID,
			DocumentName:  item.DocumentName,
			DocumentType:  item.DocumentType,
			TosURL:        item.Url,
			Status:        convertReviewStatus2Model(item.Status),
			DocTreeTosURL: item.DocTreeTosUrl,
			PreviewTosURL: item.PreviewTosUrl,
		}
	})
	return resp, nil
}

func (k *KnowledgeApplicationService) MGetDocumentReview(ctx context.Context, req *dataset.MGetDocumentReviewRequest) (*dataset.MGetDocumentReviewResponse, error) {
	reviewIDs, err := slices.TransformWithErrorCheck(req.GetReviewIds(), func(s string) (int64, error) {
		id, err := strconv.ParseInt(s, 10, 64)
		return id, err
	})
	if err != nil {
		logs.CtxErrorf(ctx, "parse int failed, err: %v", err)
		return dataset.NewMGetDocumentReviewResponse(), err
	}

	if _, _, err = k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionRead); err != nil {
		return nil, err
	}

	mGetResp, err := k.DomainSVC.MGetDocumentReview(ctx, &service.MGetDocumentReviewRequest{
		KnowledgeID: req.GetDatasetID(),
		ReviewIDs:   reviewIDs,
	})
	if err != nil {
		logs.CtxErrorf(ctx, "mget document review failed, err: %v", err)
		return dataset.NewMGetDocumentReviewResponse(), err
	}
	resp := dataset.NewMGetDocumentReviewResponse()
	resp.Reviews = slices.Transform(mGetResp.Reviews, func(item *entity.Review) *dataset.Review {
		return &dataset.Review{
			ReviewID:      item.ReviewID,
			DocumentName:  item.DocumentName,
			DocumentType:  item.DocumentType,
			TosURL:        item.Url,
			Status:        convertReviewStatus2Model(item.Status),
			DocTreeTosURL: item.DocTreeTosUrl,
			PreviewTosURL: item.PreviewTosUrl,
		}
	})
	resp.DatasetID = req.GetDatasetID()
	return resp, nil
}

func (k *KnowledgeApplicationService) SaveDocumentReview(ctx context.Context, req *dataset.SaveDocumentReviewRequest) (*dataset.SaveDocumentReviewResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionWrite); err != nil {
		return nil, err
	}

	err := k.DomainSVC.SaveDocumentReview(ctx, &service.SaveDocumentReviewRequest{
		KnowledgeID: req.GetDatasetID(),
		DocTreeJson: req.GetDocTreeJSON(),
		ReviewID:    req.GetReviewID(),
	})
	if err != nil {
		logs.CtxErrorf(ctx, "save document review failed, err: %v", err)
		return dataset.NewSaveDocumentReviewResponse(), err
	}
	return &dataset.SaveDocumentReviewResponse{}, nil
}
