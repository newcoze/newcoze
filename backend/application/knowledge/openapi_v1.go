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
	"strconv"
	"strings"

	"github.com/newcoze/newcoze/backend/application/base/appinfra"
	crossknowledge "github.com/newcoze/newcoze/backend/crossdomain/knowledge"
	knowledgeModel "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	semv "github.com/newcoze/newcoze/backend/pkg/semver"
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

// ---------------- GET /v1/datasets ----------------

type OpenAPIListDatasetsRequest struct {
	Name     string `json:"name" query:"name"`
	PageNum  int32  `json:"page_num" query:"page_num"`
	PageSize int32  `json:"page_size" query:"page_size"`
}

type OpenAPIDatasetItem struct {
	DatasetID       string `json:"dataset_id"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	IconURI         string `json:"icon_uri"`
	LatestVersion   string `json:"latest_version"`
	LatestReleaseID string `json:"latest_release_id"`
	DocCount        int32  `json:"doc_count"`
	SliceCount      int32  `json:"slice_count"`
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
	pageNum := int64(req.PageNum)
	if pageNum <= 0 {
		pageNum = 1
	}
	pageSize := int64(req.PageSize)
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	nameParam := strings.TrimSpace(req.Name)
	rows := make([]struct {
		ID              int64  `gorm:"column:id"`
		Name            string `gorm:"column:name"`
		Description     string `gorm:"column:description"`
		IconURI         string `gorm:"column:icon_uri"`
		LatestVersion   string `gorm:"column:latest_version"`
		LatestReleaseID int64  `gorm:"column:latest_release_id"`
		DocCount        int32  `gorm:"column:doc_count"`
		SliceCount      int32  `gorm:"column:slice_count"`
		TotalCount      int64  `gorm:"column:total_count"`
	}, 0)
	err = appinfra.ActiveDeps().DB.WithContext(ctx).Raw(
		`SELECT k.id, k.name, COALESCE(k.description, '') AS description, COALESCE(k.icon_uri, '') AS icon_uri,
		        r.version AS latest_version, r.id AS latest_release_id,
		        r.doc_count, r.slice_count, COUNT(*) OVER() AS total_count
		 FROM knowledge k
		 JOIN knowledge_release r ON r.id = k.latest_release_id AND r.status = 2
		 WHERE k.space_id = ? AND k.deleted_at IS NULL AND k.status = 1
		   AND (? = '' OR position(lower(?) in lower(k.name)) > 0)
		 ORDER BY k.updated_at DESC, k.id DESC
		 LIMIT ? OFFSET ?`,
		spaceID, nameParam, nameParam, pageSize, (pageNum-1)*pageSize,
	).Scan(&rows).Error
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	var total int64
	items := make([]*OpenAPIDatasetItem, 0, len(rows))
	for _, r := range rows {
		total = r.TotalCount
		items = append(items, &OpenAPIDatasetItem{
			DatasetID:       strconv.FormatInt(r.ID, 10),
			Name:            r.Name,
			Description:     r.Description,
			IconURI:         r.IconURI,
			LatestVersion:   r.LatestVersion,
			LatestReleaseID: strconv.FormatInt(r.LatestReleaseID, 10),
			DocCount:        r.DocCount,
			SliceCount:      r.SliceCount,
		})
	}
	return &OpenAPIListDatasetsResponse{
		Code: 0, Msg: "",
		Data:   &OpenAPIListDatasetsData{DatasetList: items, TotalCount: int32(total)},
		Detail: openAPIDetailFromCtx(ctx),
	}, nil
}

// ---------------- POST /v1/datasets/retrieve ----------------

type OpenAPIDatasetRef struct {
	DatasetID string `json:"dataset_id"`
	Version   string `json:"version,omitempty"`
}

type OpenAPIRetrieveDatasetRequest struct {
	Datasets     []*OpenAPIDatasetRef `json:"datasets"`
	Query        string               `json:"query"`
	SearchType   string               `json:"search_type,omitempty"`
	TopK         *int64               `json:"top_k,omitempty"`
	MinScore     *float64             `json:"min_score,omitempty"`
	EnableRerank bool                 `json:"enable_rerank,omitempty"`
}

type OpenAPIRetrieveChunk struct {
	SliceID        string            `json:"slice_id"`
	DocumentID     string            `json:"document_id"`
	DocumentName   string            `json:"document_name"`
	DatasetID      string            `json:"dataset_id"`
	Content        string            `json:"content"`
	ContextContent string            `json:"context_content"`
	Score          float64           `json:"score"`
	Version        string            `json:"version"`
	ReleaseID      string            `json:"release_id"`
	ManifestHash   string            `json:"manifest_hash"`
	Extra          map[string]string `json:"extra"`
}

type OpenAPIResolvedDataset struct {
	DatasetID    string `json:"dataset_id"`
	Version      string `json:"version"`
	ReleaseID    string `json:"release_id"`
	ManifestHash string `json:"manifest_hash"`
}

type OpenAPIRetrieveDatasetData struct {
	Chunks   []*OpenAPIRetrieveChunk   `json:"chunks"`
	Resolved []*OpenAPIResolvedDataset `json:"resolved"`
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
	if req == nil || len(req.Datasets) == 0 || len(req.Datasets) > 20 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "datasets count must be in 1..20"))
	}
	seen := make(map[string]bool, len(req.Datasets))
	targets := make([]knowledgeModel.RetrieveTarget, 0, len(req.Datasets))
	for _, ref := range req.Datasets {
		if ref == nil {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "datasets item must not be null"))
		}
		kbID, perr := strconv.ParseInt(strings.TrimSpace(ref.DatasetID), 10, 64)
		if perr != nil || kbID <= 0 {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid dataset_id: "+ref.DatasetID))
		}
		ver := strings.TrimSpace(ref.Version)
		if ver == "" {
			ver = "latest"
		}
		if ver != "latest" {
			// draft 或非严格 vX.Y.Z 一律报 105000045。
			if _, _, _, serr := semv.Parse(ver); serr != nil {
				return nil, errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg", "invalid knowledge version selector: "+ver))
			}
		}
		key := strconv.FormatInt(kbID, 10) + "\n" + ver
		if seen[key] {
			continue
		}
		seen[key] = true
		targets = append(targets, knowledgeModel.RetrieveTarget{KnowledgeID: kbID, Version: ver})
	}
	if len(targets) == 0 || len(targets) > 20 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "datasets after dedup count must be in 1..20"))
	}
	st := knowledgeModel.SearchTypeHybrid
	stStr := strings.ToLower(strings.TrimSpace(req.SearchType))
	switch stStr {
	case "", "hybrid":
		st = knowledgeModel.SearchTypeHybrid
	case "semantic":
		st = knowledgeModel.SearchTypeSemantic
	case "full_text":
		st = knowledgeModel.SearchTypeFullText
	default:
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "search_type must be hybrid/semantic/full_text"))
	}
	topK := int64(5)
	if req.TopK != nil {
		topK = *req.TopK
	}
	if topK < 1 || topK > 50 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "top_k must be in 1..50"))
	}
	minScore := float64(0)
	if req.MinScore != nil {
		minScore = *req.MinScore
	}
	if minScore < 0 || minScore > 1 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "min_score must be in 0..1"))
	}
	if minScore != 0 && st != knowledgeModel.SearchTypeSemantic && !req.EnableRerank {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "min_score can only be non-zero for semantic search or when enable_rerank is true"))
	}
	resp, err := crossknowledge.DefaultSVC().Retrieve(ctx, &knowledgeModel.RetrieveRequest{
		SpaceID: spaceID,
		Targets: targets,
		Query:   strings.TrimSpace(req.Query),
		Strategy: &knowledgeModel.RetrievalStrategy{
			TopK:         ptr.Of(topK),
			SearchType:   st,
			MinScore:     ptr.Of(minScore),
			EnableRerank: req.EnableRerank,
		},
	})
	if err != nil {
		return nil, err
	}
	out := &OpenAPIRetrieveDatasetResponse{
		Code: 0, Msg: "",
		Data: &OpenAPIRetrieveDatasetData{
			Chunks:   make([]*OpenAPIRetrieveChunk, 0),
			Resolved: make([]*OpenAPIResolvedDataset, 0, len(resp.Resolved)),
		},
		Detail: openAPIDetailFromCtx(ctx),
	}
	for _, rs := range resp.RetrieveSlices {
		if rs == nil || rs.Slice == nil {
			continue
		}
		ctxText := rs.ContextContent
		if ctxText == "" {
			ctxText = rs.Content
		}
		extra := rs.Slice.Extra
		if extra == nil {
			extra = map[string]string{"block_type": "text"}
		}
		out.Data.Chunks = append(out.Data.Chunks, &OpenAPIRetrieveChunk{
			SliceID:        strconv.FormatInt(rs.Slice.ID, 10),
			DocumentID:     strconv.FormatInt(rs.Slice.DocumentID, 10),
			DocumentName:   rs.Slice.DocumentName,
			DatasetID:      strconv.FormatInt(rs.Slice.KnowledgeID, 10),
			Content:        rs.Content,
			ContextContent: ctxText,
			Score:          rs.Score,
			Version:        rs.Slice.ReleaseVersion,
			ReleaseID:      strconv.FormatInt(rs.Slice.ReleaseID, 10),
			ManifestHash:   rs.Slice.ManifestHash,
			Extra:          extra,
		})
	}
	for _, r := range resp.Resolved {
		out.Data.Resolved = append(out.Data.Resolved, &OpenAPIResolvedDataset{
			DatasetID:    strconv.FormatInt(r.KnowledgeID, 10),
			Version:      r.Version,
			ReleaseID:    strconv.FormatInt(r.ReleaseID, 10),
			ManifestHash: r.ManifestHash,
		})
	}
	return out, nil
}

// ---------------- GET /v1/datasets/:dataset_id/versions ----------------

type OpenAPIListDatasetVersionsRequest struct {
	DatasetID string `json:"dataset_id" query:"dataset_id"`
	PageNum   int32  `json:"page_num" query:"page_num"`
	PageSize  int32  `json:"page_size" query:"page_size"`
}

type OpenAPIDatasetVersionItem struct {
	DatasetID    string `json:"dataset_id"`
	Version      string `json:"version"`
	ReleaseID    string `json:"release_id"`
	DocCount     int32  `json:"doc_count"`
	SliceCount   int32  `json:"slice_count"`
	ManifestHash string `json:"manifest_hash"`
	PublishedAt  int64  `json:"published_at"`
}

type OpenAPIListDatasetVersionsData struct {
	Versions   []*OpenAPIDatasetVersionItem `json:"versions"`
	TotalCount int32                        `json:"total_count"`
}

type OpenAPIListDatasetVersionsResponse struct {
	Code   int64                           `json:"code"`
	Msg    string                          `json:"msg"`
	Data   *OpenAPIListDatasetVersionsData `json:"data"`
	Detail *OpenAPIDetail                  `json:"detail,omitempty"`
}

func (k *KnowledgeApplicationService) ListDatasetVersionsOpenAPIV1(ctx context.Context, req *OpenAPIListDatasetVersionsRequest) (*OpenAPIListDatasetVersionsResponse, error) {
	spaceID, err := k.requireOpenAPISpace(ctx, 0)
	if err != nil {
		return nil, err
	}
	kbID, err := strconv.ParseInt(strings.TrimSpace(req.DatasetID), 10, 64)
	if err != nil || kbID <= 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid dataset_id"))
	}
	var kbStatus int32
	res := appinfra.ActiveDeps().DB.WithContext(ctx).
		Raw("SELECT status FROM knowledge WHERE id = ? AND space_id = ? AND deleted_at IS NULL", kbID, spaceID).
		Scan(&kbStatus)
	if res.Error != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", res.Error.Error()))
	}
	if res.RowsAffected == 0 {
		return nil, errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "dataset not found"))
	}
	if kbStatus != 1 {
		return nil, errorx.New(errno.ErrKnowledgeDisabledCode) // 105000038 模板无 {msg}，不传 KV
	}
	pageNum := int64(req.PageNum)
	if pageNum <= 0 {
		pageNum = 1
	}
	pageSize := int64(req.PageSize)
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	rows := make([]struct {
		ID           int64  `gorm:"column:id"`
		Version      string `gorm:"column:version"`
		DocCount     int32  `gorm:"column:doc_count"`
		SliceCount   int32  `gorm:"column:slice_count"`
		ManifestHash string `gorm:"column:manifest_hash"`
		PublishedAt  int64  `gorm:"column:published_at"`
		TotalCount   int64  `gorm:"column:total_count"`
	}, 0)
	if err := appinfra.ActiveDeps().DB.WithContext(ctx).Raw(
		`SELECT id, version, doc_count, slice_count, manifest_hash, COALESCE(published_at, 0) AS published_at,
		        COUNT(*) OVER() AS total_count
		 FROM knowledge_release
		 WHERE knowledge_id = ? AND status = 2
		 ORDER BY published_at DESC, id DESC
		 LIMIT ? OFFSET ?`,
		kbID, pageSize, (pageNum-1)*pageSize,
	).Scan(&rows).Error; err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	var total int64
	versions := make([]*OpenAPIDatasetVersionItem, 0, len(rows))
	for _, r := range rows {
		total = r.TotalCount
		versions = append(versions, &OpenAPIDatasetVersionItem{
			DatasetID:    strconv.FormatInt(kbID, 10),
			Version:      r.Version,
			ReleaseID:    strconv.FormatInt(r.ID, 10),
			DocCount:     r.DocCount,
			SliceCount:   r.SliceCount,
			ManifestHash: r.ManifestHash,
			PublishedAt:  r.PublishedAt,
		})
	}
	return &OpenAPIListDatasetVersionsResponse{
		Code: 0, Msg: "",
		Data:   &OpenAPIListDatasetVersionsData{Versions: versions, TotalCount: int32(total)},
		Detail: openAPIDetailFromCtx(ctx),
	}, nil
}
