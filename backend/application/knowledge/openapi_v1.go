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
	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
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
	SourceType      int32  `json:"source_type"`
	LatestVersion   string `json:"latest_version"`
	LatestReleaseID string `json:"latest_release_id"`
	DocCount        int32  `json:"doc_count"`
	SliceCount      int32  `json:"slice_count"`
}

type OpenAPIListDatasetsData struct {
	DatasetList []*OpenAPIDatasetItem `json:"dataset_list"`
	TotalCount  int32                 `json:"total_count"`
	HasMore     bool                  `json:"has_more"`
}

type OpenAPIListDatasetsResponse struct {
	Code   int64                    `json:"code"`
	Msg    string                   `json:"msg"`
	Data   *OpenAPIListDatasetsData `json:"data"`
	Detail *OpenAPIDetail           `json:"detail,omitempty"`
}

func (k *KnowledgeApplicationService) ListDatasetOpenAPIV1(ctx context.Context, req *OpenAPIListDatasetsRequest) (*OpenAPIListDatasetsResponse, error) {
	apiKey := ctxutil.GetApiAuthFromCtx(ctx)
	if apiKey == nil || !apiKey.HasValidSpaceBinding() {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "api key space_id is invalid"))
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
		SourceType      int32  `gorm:"column:source_type"`
		LatestVersion   string `gorm:"column:latest_version"`
		LatestReleaseID int64  `gorm:"column:latest_release_id"`
		DocCount        int32  `gorm:"column:doc_count"`
		SliceCount      int32  `gorm:"column:slice_count"`
		TotalCount      int64  `gorm:"column:total_count"`
	}, 0)
	var err error
	if apiKey.AllSpaces {
		err = appinfra.ActiveDeps().DB.WithContext(ctx).Raw(
			`SELECT k.id, k.name, COALESCE(k.description, '') AS description,
			        COALESCE(k.source_type, 0) AS source_type,
			        CASE WHEN COALESCE(k.source_type, 0) = 1 THEN 'external' ELSE COALESCE(r.version, '') END AS latest_version,
			        COALESCE(r.id, 0) AS latest_release_id,
			        COALESCE(r.doc_count, 0) AS doc_count, COALESCE(r.slice_count, 0) AS slice_count,
			        COUNT(*) OVER() AS total_count
			 FROM knowledge k
			 LEFT JOIN knowledge_release r ON r.id = k.latest_release_id AND r.status = 2
			 WHERE k.deleted_at IS NULL AND k.status = 1
			   AND (COALESCE(k.source_type, 0) = 1 OR r.id IS NOT NULL)
			   AND (? = '' OR position(lower(?) in lower(k.name)) > 0)
			 ORDER BY k.updated_at DESC, k.id DESC
			 LIMIT ? OFFSET ?`,
			nameParam, nameParam, pageSize, (pageNum-1)*pageSize,
		).Scan(&rows).Error
	} else {
		spaceIDs := apiKey.EffectiveSpaceIDs()
		err = appinfra.ActiveDeps().DB.WithContext(ctx).Raw(
			`SELECT k.id, k.name, COALESCE(k.description, '') AS description,
			        COALESCE(k.source_type, 0) AS source_type,
			        CASE WHEN COALESCE(k.source_type, 0) = 1 THEN 'external' ELSE COALESCE(r.version, '') END AS latest_version,
			        COALESCE(r.id, 0) AS latest_release_id,
			        COALESCE(r.doc_count, 0) AS doc_count, COALESCE(r.slice_count, 0) AS slice_count,
			        COUNT(*) OVER() AS total_count
			 FROM knowledge k
			 LEFT JOIN knowledge_release r ON r.id = k.latest_release_id AND r.status = 2
			 WHERE k.space_id IN ? AND k.deleted_at IS NULL AND k.status = 1
			   AND (COALESCE(k.source_type, 0) = 1 OR r.id IS NOT NULL)
			   AND (? = '' OR position(lower(?) in lower(k.name)) > 0)
			 ORDER BY k.updated_at DESC, k.id DESC
			 LIMIT ? OFFSET ?`,
			spaceIDs, nameParam, nameParam, pageSize, (pageNum-1)*pageSize,
		).Scan(&rows).Error
	}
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
			SourceType:      r.SourceType,
			LatestVersion:   r.LatestVersion,
			LatestReleaseID: strconv.FormatInt(r.LatestReleaseID, 10),
			DocCount:        r.DocCount,
			SliceCount:      r.SliceCount,
		})
	}
	hasMore := pageNum*pageSize < total
	return &OpenAPIListDatasetsResponse{
		Code: 0, Msg: "",
		Data:   &OpenAPIListDatasetsData{DatasetList: items, TotalCount: int32(total), HasMore: hasMore},
		Detail: openAPIDetailFromCtx(ctx),
	}, nil
}

// ---------------- POST /v1/datasets/retrieval (Dify External Knowledge API + Version) ----------------

type OpenAPIRetrievalSetting struct {
	TopK           *int64   `json:"top_k,omitempty"`
	ScoreThreshold *float64 `json:"score_threshold,omitempty"`
}

type OpenAPIRetrieveDatasetRequest struct {
	// KnowledgeID is the target knowledge base ID (Dify External Knowledge API standard).
	// Also supports "<id>@<version>" shorthand when Version is omitted.
	KnowledgeID string `json:"knowledge_id"`
	// Version is Newcoze's steady-state release version selector: "vX.Y.Z", "latest" (default), or "external".
	Version string `json:"version,omitempty"`
	// Query is the user's retrieval query text.
	Query string `json:"query"`
	// RetrievalSetting follows the Dify External Knowledge API retrieval_setting object.
	RetrievalSetting *OpenAPIRetrievalSetting `json:"retrieval_setting,omitempty"`
	// SearchType is an optional Newcoze extension: "hybrid" (default), "semantic", or "full_text".
	SearchType string `json:"search_type,omitempty"`
	// EnableRerank is an optional Newcoze extension to enable cross-encoder reranking.
	EnableRerank bool `json:"enable_rerank,omitempty"`
}

type OpenAPIRetrieveRecord struct {
	Content  string         `json:"content"`
	Score    float64        `json:"score"`
	Title    string         `json:"title"`
	Metadata map[string]any `json:"metadata"`
}

type OpenAPIRetrieveDatasetResponse struct {
	Records      []*OpenAPIRetrieveRecord `json:"records"`
	KnowledgeID  string                   `json:"knowledge_id"`
	Version      string                   `json:"version"`
	ReleaseID    string                   `json:"release_id,omitempty"`
	ManifestHash string                   `json:"manifest_hash,omitempty"`
}

// ParseKnowledgeIDAndVersion splits an optional "<id>@<version>" knowledge_id shorthand
// when explicitVersion is empty, and validates both knowledge_id and version selector.
func ParseKnowledgeIDAndVersion(rawKnowledgeID, explicitVersion string) (int64, string, error) {
	kidStr := strings.TrimSpace(rawKnowledgeID)
	ver := strings.TrimSpace(explicitVersion)
	if ver == "" {
		if idx := strings.Index(kidStr, "@"); idx > 0 {
			ver = strings.TrimSpace(kidStr[idx+1:])
			kidStr = strings.TrimSpace(kidStr[:idx])
		}
	}
	kbID, err := strconv.ParseInt(kidStr, 10, 64)
	if err != nil || kbID <= 0 {
		return 0, "", errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid knowledge_id: "+rawKnowledgeID))
	}
	if ver == "" {
		ver = "latest"
	}
	if ver != "latest" && ver != "external" {
		// draft 或非严格 vX.Y.Z 一律报 105000045。
		if _, _, _, serr := semv.Parse(ver); serr != nil {
			return 0, "", errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg", "invalid knowledge version selector: "+ver))
		}
	}
	return kbID, ver, nil
}

func (k *KnowledgeApplicationService) RetrieveDatasetOpenAPIV1(ctx context.Context, req *OpenAPIRetrieveDatasetRequest) (*OpenAPIRetrieveDatasetResponse, error) {
	apiKey := ctxutil.GetApiAuthFromCtx(ctx)
	if apiKey == nil || !apiKey.HasValidSpaceBinding() {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "api key space_id is invalid"))
	}
	if req == nil {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "request body is required"))
	}
	kbID, ver, err := ParseKnowledgeIDAndVersion(req.KnowledgeID, req.Version)
	if err != nil {
		return nil, err
	}
	var kbSpaceID int64
	if deps := appinfra.ActiveDeps(); deps != nil && deps.DB != nil {
		res := deps.DB.WithContext(ctx).
			Raw("SELECT space_id FROM knowledge WHERE id = ? AND deleted_at IS NULL", kbID).
			Scan(&kbSpaceID)
		if res.Error != nil {
			return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", res.Error.Error()))
		}
		if res.RowsAffected == 0 || !apiKey.HasSpaceAccess(kbSpaceID) {
			return nil, errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "dataset not found"))
		}
	} else if !apiKey.AllSpaces {
		ids := apiKey.EffectiveSpaceIDs()
		if len(ids) > 0 {
			kbSpaceID = ids[0]
		}
	}
	spaceID := kbSpaceID
	query := strings.TrimSpace(req.Query)
	if query == "" {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "query is required"))
	}

	topK := int64(5)
	minScore := float64(0)
	if req.RetrievalSetting != nil {
		if req.RetrievalSetting.TopK != nil {
			topK = *req.RetrievalSetting.TopK
		}
		if req.RetrievalSetting.ScoreThreshold != nil {
			minScore = *req.RetrievalSetting.ScoreThreshold
		}
	}
	if topK < 1 || topK > 50 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "retrieval_setting.top_k must be in 1..50"))
	}
	if minScore < 0 || minScore > 1 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "retrieval_setting.score_threshold must be in 0..1"))
	}

	stStr := strings.ToLower(strings.TrimSpace(req.SearchType))
	var st knowledgeModel.SearchType
	switch stStr {
	case "":
		// Standard Dify clients commonly send score_threshold > 0 without search_type.
		// Route to semantic search so score_threshold filtering works out of the box.
		if minScore > 0 && !req.EnableRerank {
			st = knowledgeModel.SearchTypeSemantic
		} else {
			st = knowledgeModel.SearchTypeHybrid
		}
	case "hybrid":
		st = knowledgeModel.SearchTypeHybrid
	case "semantic":
		st = knowledgeModel.SearchTypeSemantic
	case "full_text":
		st = knowledgeModel.SearchTypeFullText
	default:
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "search_type must be hybrid/semantic/full_text"))
	}
	if minScore != 0 && st != knowledgeModel.SearchTypeSemantic && !req.EnableRerank {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "score_threshold can only be non-zero for semantic search or when enable_rerank is true"))
	}

	resp, err := crossknowledge.DefaultSVC().Retrieve(ctx, &knowledgeModel.RetrieveRequest{
		SpaceID: spaceID,
		Targets: []knowledgeModel.RetrieveTarget{{KnowledgeID: kbID, Version: ver}},
		Query:   query,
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
		Records:     make([]*OpenAPIRetrieveRecord, 0, len(resp.RetrieveSlices)),
		KnowledgeID: strconv.FormatInt(kbID, 10),
		Version:     ver,
	}
	if len(resp.Resolved) > 0 {
		r := resp.Resolved[0]
		out.KnowledgeID = strconv.FormatInt(r.KnowledgeID, 10)
		out.Version = r.Version
		if r.ReleaseID > 0 {
			out.ReleaseID = strconv.FormatInt(r.ReleaseID, 10)
		}
		out.ManifestHash = r.ManifestHash
	}
	for _, rs := range resp.RetrieveSlices {
		if rs == nil || rs.Slice == nil {
			continue
		}
		ctxText := rs.ContextContent
		if ctxText == "" {
			ctxText = rs.Content
		}
		meta := map[string]any{
			"knowledge_id": strconv.FormatInt(rs.Slice.KnowledgeID, 10),
			"version":      rs.Slice.ReleaseVersion,
		}
		if rs.Slice.ID > 0 {
			meta["slice_id"] = strconv.FormatInt(rs.Slice.ID, 10)
		}
		if rs.Slice.DocumentID > 0 {
			meta["document_id"] = strconv.FormatInt(rs.Slice.DocumentID, 10)
		}
		if rs.Slice.ReleaseID > 0 {
			meta["release_id"] = strconv.FormatInt(rs.Slice.ReleaseID, 10)
		}
		if rs.Slice.ManifestHash != "" {
			meta["manifest_hash"] = rs.Slice.ManifestHash
		}
		if ctxText != rs.Content {
			meta["context_content"] = ctxText
		}
		for ek, ev := range rs.Slice.Extra {
			if _, exists := meta[ek]; !exists {
				meta[ek] = ev
			}
		}
		out.Records = append(out.Records, &OpenAPIRetrieveRecord{
			Content:  rs.Content,
			Score:    rs.Score,
			Title:    rs.Slice.DocumentName,
			Metadata: meta,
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
	HasMore    bool                         `json:"has_more"`
}

type OpenAPIListDatasetVersionsResponse struct {
	Code   int64                           `json:"code"`
	Msg    string                          `json:"msg"`
	Data   *OpenAPIListDatasetVersionsData `json:"data"`
	Detail *OpenAPIDetail                  `json:"detail,omitempty"`
}

func (k *KnowledgeApplicationService) ListDatasetVersionsOpenAPIV1(ctx context.Context, req *OpenAPIListDatasetVersionsRequest) (*OpenAPIListDatasetVersionsResponse, error) {
	apiKey := ctxutil.GetApiAuthFromCtx(ctx)
	if apiKey == nil || !apiKey.HasValidSpaceBinding() {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "api key space_id is invalid"))
	}
	kbID, err := strconv.ParseInt(strings.TrimSpace(req.DatasetID), 10, 64)
	if err != nil || kbID <= 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid dataset_id"))
	}
	var kbRow struct {
		Status  int32 `gorm:"column:status"`
		SpaceID int64 `gorm:"column:space_id"`
	}
	res := appinfra.ActiveDeps().DB.WithContext(ctx).
		Raw("SELECT status, space_id FROM knowledge WHERE id = ? AND deleted_at IS NULL", kbID).
		Scan(&kbRow)
	if res.Error != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", res.Error.Error()))
	}
	if res.RowsAffected == 0 || !apiKey.HasSpaceAccess(kbRow.SpaceID) {
		return nil, errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "dataset not found"))
	}
	if kbRow.Status != 1 {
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
	hasMore := pageNum*pageSize < total
	return &OpenAPIListDatasetVersionsResponse{
		Code: 0, Msg: "",
		Data:   &OpenAPIListDatasetVersionsData{Versions: versions, TotalCount: int32(total), HasMore: hasMore},
		Detail: openAPIDetailFromCtx(ctx),
	}, nil
}
