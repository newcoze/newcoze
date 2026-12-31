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
	"encoding/json"
	"strings"

	dataset "github.com/newcoze/newcoze/backend/api/model/data/knowledge"
	"github.com/newcoze/newcoze/backend/application/base/appinfra"
	knowledgeModel "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	"github.com/newcoze/newcoze/backend/domain/knowledge/service"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/types/errno"
)

func convertGateMetrics2Model(m *service.GateMetricsView) *dataset.GateMetrics {
	if m == nil {
		return nil
	}
	return &dataset.GateMetrics{HitRate: m.HitRate, Mrr: m.MRR, Recall: m.Recall}
}

func convertGateResult2Model(g *service.GateResultView) *dataset.ReleaseGateResult {
	if g == nil {
		return nil
	}
	out := &dataset.ReleaseGateResult{
		Status:            g.Status,
		Mode:              g.Mode,
		TopK:              g.TopK,
		CasesTotal:        g.CasesTotal,
		BaselineReleaseID: g.BaselineReleaseID,
		Candidate:         convertGateMetrics2Model(g.Candidate),
		Baseline:          convertGateMetrics2Model(g.Baseline),
		HitDrop:           g.HitDrop,
		MrrDrop:           g.MrrDrop,
		ForceReason:       g.ForceReason,
		EvaluatedAt:       g.EvaluatedAt,
	}
	if g.Reason != "" {
		r := g.Reason
		out.Reason = &r
	}
	return out
}

func convertReleaseView2Model(v *service.ReleaseView) *dataset.ReleaseInfo {
	if v == nil {
		return nil
	}
	return &dataset.ReleaseInfo{
		ReleaseID:          v.ReleaseID,
		DatasetID:          v.DatasetID,
		Version:            v.Version,
		Status:             v.Status,
		Stage:              v.Stage,
		ManifestHash:       v.ManifestHash,
		DocCount:           v.DocCount,
		SliceCount:         v.SliceCount,
		SourceDraftRev:     v.SourceDraftRev,
		BaselineReleaseID:  v.BaselineReleaseID,
		EmbeddingProfileID: v.EmbeddingProfileID,
		EmbeddingDim:       v.EmbeddingDim,
		DataCopied:         v.DataCopied,
		IndexesReady:       v.IndexesReady,
		GateResult:         convertGateResult2Model(v.GateResult),
		ForceGate:          v.ForceGate,
		ForceReason:        v.ForceReason,
		LastError:          v.LastError,
		CreatorID:          v.CreatorID,
		CreatedAt:          v.CreatedAt,
		PublishedAt:        v.PublishedAt,
		RevokedAt:          v.RevokedAt,
		RevokedReason:      v.RevokedReason,
		PurgedAt:           v.PurgedAt,
		IsLatest:           v.IsLatest,
		InUseCount:         v.InUseCount,
	}
}

func (k *KnowledgeApplicationService) CreateRelease(ctx context.Context, req *dataset.CreateReleaseRequest) (*dataset.CreateReleaseResponse, error) {
	kn, uid, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionWrite)
	if err != nil {
		return &dataset.CreateReleaseResponse{}, err
	}
	if kn.SourceType == knowledgeModel.KnowledgeSourceTypeExternal {
		return &dataset.CreateReleaseResponse{}, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "external knowledge base does not support local releases"))
	}
	d, err := k.DomainSVC.CreateRelease(ctx, &service.CreateReleaseDomainRequest{
		KnowledgeID: req.GetDatasetID(),
		Version:     req.GetVersion(),
		ForceGate:   req.GetForceGate(),
		ForceReason: req.GetForceReason(),
		CreatorID:   uid,
	})
	if err != nil {
		return &dataset.CreateReleaseResponse{}, err
	}
	return &dataset.CreateReleaseResponse{ReleaseID: d.ReleaseID, Version: d.Version, Status: d.Status}, nil
}

func (k *KnowledgeApplicationService) RetryRelease(ctx context.Context, req *dataset.ReleaseIDRequest) (*dataset.ReleaseBaseResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionWrite); err != nil {
		return &dataset.ReleaseBaseResponse{}, err
	}
	if err := k.DomainSVC.RetryRelease(ctx, req.GetDatasetID(), req.GetReleaseID()); err != nil {
		return &dataset.ReleaseBaseResponse{}, err
	}
	return &dataset.ReleaseBaseResponse{}, nil
}

func (k *KnowledgeApplicationService) ForcePassRelease(ctx context.Context, req *dataset.ForcePassReleaseRequest) (*dataset.ReleaseBaseResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionWrite); err != nil {
		return &dataset.ReleaseBaseResponse{}, err
	}
	if err := k.DomainSVC.ForcePassRelease(ctx, req.GetDatasetID(), req.GetReleaseID(), req.GetForceReason()); err != nil {
		return &dataset.ReleaseBaseResponse{}, err
	}
	return &dataset.ReleaseBaseResponse{}, nil
}

func (k *KnowledgeApplicationService) CancelRelease(ctx context.Context, req *dataset.ReleaseIDRequest) (*dataset.ReleaseBaseResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionWrite); err != nil {
		return &dataset.ReleaseBaseResponse{}, err
	}
	if err := k.DomainSVC.CancelRelease(ctx, req.GetDatasetID(), req.GetReleaseID()); err != nil {
		return &dataset.ReleaseBaseResponse{}, err
	}
	return &dataset.ReleaseBaseResponse{}, nil
}

func (k *KnowledgeApplicationService) ListRelease(ctx context.Context, req *dataset.ListReleaseRequest) (*dataset.ListReleaseResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionRead); err != nil {
		return &dataset.ListReleaseResponse{}, err
	}
	rows, total, err := k.DomainSVC.ListRelease(ctx, req.GetDatasetID(), req.GetStatus(), req.GetPage(), req.GetSize())
	if err != nil {
		return &dataset.ListReleaseResponse{}, err
	}
	out := make([]*dataset.ReleaseInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, convertReleaseView2Model(r))
	}
	fillReleaseEmbeddingInfo(ctx, out)
	return &dataset.ListReleaseResponse{Releases: out, Total: total}, nil
}

func (k *KnowledgeApplicationService) GetReleaseDetail(ctx context.Context, req *dataset.ReleaseIDRequest) (*dataset.GetReleaseDetailResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionRead); err != nil {
		return &dataset.GetReleaseDetailResponse{}, err
	}
	r, err := k.DomainSVC.GetReleaseDetail(ctx, req.GetDatasetID(), req.GetReleaseID())
	if err != nil {
		return &dataset.GetReleaseDetailResponse{}, err
	}
	rel := convertReleaseView2Model(r)
	if rel != nil {
		fillReleaseEmbeddingInfo(ctx, []*dataset.ReleaseInfo{rel})
	}
	return &dataset.GetReleaseDetailResponse{Release: rel}, nil
}

func (k *KnowledgeApplicationService) RevokeRelease(ctx context.Context, req *dataset.RevokeReleaseRequest) (*dataset.ReleaseBaseResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionWrite); err != nil {
		return &dataset.ReleaseBaseResponse{}, err
	}
	if err := k.DomainSVC.RevokeRelease(ctx, req.GetDatasetID(), req.GetReleaseID(), req.GetReason()); err != nil {
		return &dataset.ReleaseBaseResponse{}, err
	}
	return &dataset.ReleaseBaseResponse{}, nil
}

func (k *KnowledgeApplicationService) PurgeRelease(ctx context.Context, req *dataset.PurgeReleaseRequest) (*dataset.ReleaseBaseResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionWrite); err != nil {
		return &dataset.ReleaseBaseResponse{}, err
	}
	if err := k.DomainSVC.PurgeRelease(ctx, req.GetDatasetID(), req.GetReleaseID(), req.GetConfirmInUse()); err != nil {
		return &dataset.ReleaseBaseResponse{}, err
	}
	return &dataset.ReleaseBaseResponse{}, nil
}

func (k *KnowledgeApplicationService) SetLatestRelease(ctx context.Context, req *dataset.ReleaseIDRequest) (*dataset.ReleaseBaseResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionWrite); err != nil {
		return &dataset.ReleaseBaseResponse{}, err
	}
	if err := k.DomainSVC.SetLatestRelease(ctx, req.GetDatasetID(), req.GetReleaseID()); err != nil {
		return &dataset.ReleaseBaseResponse{}, err
	}
	return &dataset.ReleaseBaseResponse{}, nil
}

// checkReleaseOwningKBAccess ensures that when a caller references a release_id by its owning KB
// that differs from dataset_id, the caller still has read permission on the release's real KB.
func (k *KnowledgeApplicationService) checkReleaseOwningKBAccess(ctx context.Context, releaseID, datasetID int64) error {
	if releaseID <= 0 {
		return nil
	}
	var rows []struct {
		KnowledgeID int64 `gorm:"column:knowledge_id"`
	}
	if err := appinfra.ActiveDeps().DB.WithContext(ctx).Raw(
		`SELECT knowledge_id FROM knowledge_release WHERE id = ?`, releaseID).Scan(&rows).Error; err != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	if len(rows) == 0 {
		return errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "release not found"))
	}
	if rows[0].KnowledgeID != datasetID {
		if _, _, err := k.checkKnowledgeAccess(ctx, rows[0].KnowledgeID, false, permission.ActionRead); err != nil {
			return err
		}
	}
	return nil
}

func (k *KnowledgeApplicationService) DiffRelease(ctx context.Context, req *dataset.DiffReleaseRequest) (*dataset.DiffReleaseResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionRead); err != nil {
		return &dataset.DiffReleaseResponse{}, err
	}
	for _, rid := range []int64{req.GetBaseReleaseID(), req.GetTargetReleaseID()} {
		if err := k.checkReleaseOwningKBAccess(ctx, rid, req.GetDatasetID()); err != nil {
			return &dataset.DiffReleaseResponse{}, err
		}
	}
	d, err := k.DomainSVC.DiffRelease(ctx, &service.DiffReleaseDomainRequest{
		KnowledgeID:     req.GetDatasetID(),
		BaseReleaseID:   req.GetBaseReleaseID(),
		TargetReleaseID: req.GetTargetReleaseID(),
		ChangeType:      req.GetChangeType(),
		Page:            req.GetPage(),
		Size:            req.GetSize(),
	})
	if err != nil {
		return &dataset.DiffReleaseResponse{}, err
	}
	changes := make([]*dataset.SliceDiffItem, 0, len(d.Changes))
	for _, c := range d.Changes {
		changes = append(changes, &dataset.SliceDiffItem{
			SliceID: c.SliceID, DocumentID: c.DocumentID, DocumentName: c.DocumentName,
			ChangeType: c.ChangeType, OldContent: c.OldContent, NewContent: c.NewContent,
		})
	}
	return &dataset.DiffReleaseResponse{
		Summary: &dataset.DiffSummary{
			AddedCount: d.Summary.AddedCount, ModifiedCount: d.Summary.ModifiedCount,
			DeletedCount: d.Summary.DeletedCount, DocAddedCount: d.Summary.DocAddedCount,
			DocDeletedCount: d.Summary.DocDeletedCount,
		},
		Changes: changes,
		Total:   d.Total,
	}, nil
}

func (k *KnowledgeApplicationService) ListReleaseSlices(ctx context.Context, req *dataset.ListReleaseSlicesRequest) (*dataset.ListReleaseSlicesResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionRead); err != nil {
		return &dataset.ListReleaseSlicesResponse{}, err
	}
	if err := k.checkReleaseOwningKBAccess(ctx, req.GetReleaseID(), req.GetDatasetID()); err != nil {
		return &dataset.ListReleaseSlicesResponse{}, err
	}
	rows, total, err := k.DomainSVC.ListReleaseSlices(ctx, &service.ListReleaseSlicesDomainRequest{
		KnowledgeID: req.GetDatasetID(), ReleaseID: req.GetReleaseID(),
		DocumentID: req.GetDocumentID(), Keyword: req.GetKeyword(),
		Page: req.GetPage(), Size: req.GetSize(),
	})
	if err != nil {
		return &dataset.ListReleaseSlicesResponse{}, err
	}
	out := make([]*dataset.ReleaseSliceItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, &dataset.ReleaseSliceItem{
			SliceID: r.SliceID, DocumentID: r.DocumentID, DocumentName: r.DocumentName,
			Content: r.Content, ContextContent: r.ContextContent, CharCount: r.CharCount, BlockType: r.BlockType,
		})
	}
	return &dataset.ListReleaseSlicesResponse{Slices: out, Total: total}, nil
}

func (k *KnowledgeApplicationService) ListKnowledgeDependents(ctx context.Context, req *dataset.ListDependentsRequest) (*dataset.ListDependentsResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionRead); err != nil {
		return &dataset.ListDependentsResponse{}, err
	}
	rows, total, err := k.DomainSVC.ListKnowledgeDependents(ctx, &service.ListDependentsDomainRequest{
		KnowledgeID: req.GetDatasetID(), ReleaseID: req.GetReleaseID(), Page: req.GetPage(), Size: req.GetSize(),
	})
	if err != nil {
		return &dataset.ListDependentsResponse{}, err
	}
	out := make([]*dataset.DependentItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, &dataset.DependentItem{
			WorkflowID: r.WorkflowID, WorkflowVersion: r.WorkflowVersion, WorkflowName: r.WorkflowName,
			ResourceVersion: r.ResourceVersion, ReleaseID: r.ReleaseID, ManifestHash: r.ManifestHash,
		})
	}
	return &dataset.ListDependentsResponse{Dependents: out, Total: total}, nil
}

func (k *KnowledgeApplicationService) TestRetrieve(ctx context.Context, req *dataset.RetrieveTestRequest) (*dataset.RetrieveTestResponse, error) {
	kn, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionWrite)
	if err != nil {
		return &dataset.RetrieveTestResponse{}, err
	}
	mode := strings.ToLower(strings.TrimSpace(req.GetMode()))
	if mode == "" {
		mode = "draft"
	}
	if mode != "draft" && mode != "release" {
		return &dataset.RetrieveTestResponse{}, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "mode must be draft or release"))
	}
	st := knowledgeModel.SearchTypeHybrid
	switch strings.ToLower(strings.TrimSpace(req.GetSearchType())) {
	case "", "hybrid":
		st = knowledgeModel.SearchTypeHybrid
	case "semantic":
		st = knowledgeModel.SearchTypeSemantic
	case "full_text":
		st = knowledgeModel.SearchTypeFullText
	default:
		return &dataset.RetrieveTestResponse{}, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "search_type must be semantic/full_text/hybrid"))
	}
	topK := int64(req.GetTopK())
	if topK == 0 {
		topK = 5
	}
	strategy := &knowledgeModel.RetrievalStrategy{
		TopK:               ptr.Of(topK),
		SearchType:         st,
		MinScore:           ptr.Of(req.GetMinScore()),
		EnableRerank:       req.GetEnableRerank(),
		EnableQueryRewrite: req.GetEnableQueryRewrite(),
	}
	rReq := &service.RetrieveRequest{
		SpaceID:  kn.SpaceID, // 强制使用目标 KB 所属空间覆盖请求中的 space_id，防跨空间伪造
		Targets:  []knowledgeModel.RetrieveTarget{{KnowledgeID: req.GetDatasetID(), Version: req.GetVersion()}},
		Query:    req.GetQuery(),
		Strategy: strategy,
	}
	var resp *service.RetrieveResponse
	if mode == "draft" {
		resp, err = k.DomainSVC.RetrieveDraft(ctx, rReq)
	} else {
		resp, err = k.DomainSVC.Retrieve(ctx, rReq)
	}
	if err != nil {
		return &dataset.RetrieveTestResponse{}, err
	}
	out := &dataset.RetrieveTestResponse{
		Slices:   make([]*dataset.RetrieveTestSlice, 0, len(resp.RetrieveSlices)),
		Resolved: make([]*dataset.RetrieveTestResolved, 0, len(resp.Resolved)),
	}
	for _, s := range resp.RetrieveSlices {
		if s == nil || s.Slice == nil {
			continue
		}
		ct := s.ContextContent
		if ct == "" {
			ct = s.Content
		}
		out.Slices = append(out.Slices, &dataset.RetrieveTestSlice{
			SliceID: s.Slice.ID, DocumentID: s.Slice.DocumentID, DocumentName: s.Slice.DocumentName,
			Content: s.Content, ContextContent: ct, Score: s.Score,
		})
	}
	for _, r := range resp.Resolved {
		out.Resolved = append(out.Resolved, &dataset.RetrieveTestResolved{
			DatasetID: r.KnowledgeID, Version: r.Version, ReleaseID: r.ReleaseID, ManifestHash: r.ManifestHash,
		})
	}
	return out, nil
}

func (k *KnowledgeApplicationService) AdminListEmbeddingProfiles(ctx context.Context) ([]*service.EmbeddingProfileAdminView, error) {
	return k.DomainSVC.AdminListEmbeddingProfiles(ctx)
}

func (k *KnowledgeApplicationService) AdminCreateEmbeddingProfile(ctx context.Context, req *service.CreateEmbeddingProfileRequest) (*service.EmbeddingProfileAdminView, error) {
	return k.DomainSVC.AdminCreateEmbeddingProfile(ctx, req)
}

func (k *KnowledgeApplicationService) AdminUpdateEmbeddingProfile(ctx context.Context, req *service.UpdateEmbeddingProfileRequest) (*service.EmbeddingProfileAdminView, error) {
	return k.DomainSVC.AdminUpdateEmbeddingProfile(ctx, req)
}

func (k *KnowledgeApplicationService) AdminSetDefaultEmbeddingProfile(ctx context.Context, profileID int64) error {
	return k.DomainSVC.AdminSetDefaultEmbeddingProfile(ctx, profileID)
}

func (k *KnowledgeApplicationService) AdminDeleteEmbeddingProfile(ctx context.Context, req *service.DeleteEmbeddingProfileRequest) error {
	return k.DomainSVC.AdminDeleteEmbeddingProfile(ctx, req)
}

func (k *KnowledgeApplicationService) AdminTestEmbeddingProfile(ctx context.Context, req *service.TestEmbeddingProfileRequest) (*service.TestEmbeddingProfileResult, error) {
	return k.DomainSVC.AdminTestEmbeddingProfile(ctx, req)
}

func (k *KnowledgeApplicationService) AdminGetEmbeddingProfileReferences(ctx context.Context, profileID int64) (*service.EmbeddingProfileReferencesResult, error) {
	return k.DomainSVC.AdminGetEmbeddingProfileReferences(ctx, profileID)
}

func (k *KnowledgeApplicationService) ListEvalCases(ctx context.Context, req *dataset.ListEvalCasesRequest) (*dataset.ListEvalCasesResponse, error) {
	if _, _, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionRead); err != nil {
		return &dataset.ListEvalCasesResponse{}, err
	}
	rows, total, err := k.DomainSVC.ListEvalCases(ctx, req.GetDatasetID(), req.GetPage(), req.GetSize())
	if err != nil {
		return &dataset.ListEvalCasesResponse{}, err
	}
	out := make([]*dataset.EvalCaseInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, &dataset.EvalCaseInfo{
			CaseID: r.CaseID, DatasetID: r.KnowledgeID, Query: r.Query,
			ExpectedDocumentIds: r.ExpectedDocumentIDs, Enabled: r.Enabled, UpdatedAt: r.UpdatedAt,
		})
	}
	return &dataset.ListEvalCasesResponse{Cases: out, Total: total}, nil
}

func (k *KnowledgeApplicationService) CreateEvalCase(ctx context.Context, req *dataset.CreateEvalCaseRequest) (*dataset.CreateEvalCaseResponse, error) {
	_, uid, err := k.checkKnowledgeAccess(ctx, req.GetDatasetID(), false, permission.ActionWrite)
	if err != nil {
		return &dataset.CreateEvalCaseResponse{}, err
	}
	id, err := k.DomainSVC.CreateEvalCase(ctx, &service.EvalCaseDomainInput{
		KnowledgeID: req.GetDatasetID(), Query: req.GetQuery(),
		ExpectedDocumentIDs: req.ExpectedDocumentIds, Enabled: req.Enabled, CreatorID: uid,
	})
	if err != nil {
		return &dataset.CreateEvalCaseResponse{}, err
	}
	return &dataset.CreateEvalCaseResponse{CaseID: id}, nil
}

// checkEvalCaseAccess 先按 case_id 查归属 knowledge_id 再做知识库权限校验（不存在统一 105000011 不泄露存在性）。
func (k *KnowledgeApplicationService) checkEvalCaseAccess(ctx context.Context, caseID int64, action permission.Action) error {
	if caseID <= 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "case_id is required"))
	}
	var kbID int64
	r := appinfra.ActiveDeps().DB.WithContext(ctx).Raw(
		"SELECT knowledge_id FROM knowledge_release_eval_case WHERE id = ? AND deleted_at IS NULL", caseID).Scan(&kbID)
	if r.Error != nil {
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", r.Error.Error()))
	}
	if r.RowsAffected == 0 || kbID <= 0 {
		return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "eval case not found"))
	}
	_, _, err := k.checkKnowledgeAccess(ctx, kbID, false, action)
	return err
}

func (k *KnowledgeApplicationService) UpdateEvalCase(ctx context.Context, req *dataset.UpdateEvalCaseRequest) (*dataset.UpdateEvalCaseResponse, error) {
	if err := k.checkEvalCaseAccess(ctx, req.GetCaseID(), permission.ActionWrite); err != nil {
		return &dataset.UpdateEvalCaseResponse{}, err
	}
	inp := &service.UpdateEvalCaseDomainInput{CaseID: req.GetCaseID(), Query: req.Query, Enabled: req.Enabled}
	if req.ExpectedDocumentIds != nil {
		e := req.ExpectedDocumentIds
		inp.ExpectedDocumentIDs = &e
	}
	if err := k.DomainSVC.UpdateEvalCase(ctx, req.GetCaseID(), inp); err != nil {
		return &dataset.UpdateEvalCaseResponse{}, err
	}
	return &dataset.UpdateEvalCaseResponse{}, nil
}

func (k *KnowledgeApplicationService) DeleteEvalCase(ctx context.Context, req *dataset.DeleteEvalCaseRequest) (*dataset.DeleteEvalCaseResponse, error) {
	if err := k.checkEvalCaseAccess(ctx, req.GetCaseID(), permission.ActionWrite); err != nil {
		return &dataset.DeleteEvalCaseResponse{}, err
	}
	if err := k.DomainSVC.DeleteEvalCase(ctx, req.GetCaseID()); err != nil {
		return &dataset.DeleteEvalCaseResponse{}, err
	}
	return &dataset.DeleteEvalCaseResponse{}, nil
}

// ---------------- 知识库应用层公共 helper（gate_config 校验/canonical 与 latest 版本信息补齐） ----------------

func normalizeGateConfig(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || !strings.HasPrefix(s, "{") {
		return "", errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "gate_config must be a JSON object string"))
	}
	var in struct {
		Mode           string   `json:"mode"`
		TopK           *int     `json:"top_k"`
		MaxHitRateDrop *float64 `json:"max_hit_rate_drop"`
		MaxMrrDrop     *float64 `json:"max_mrr_drop"`
	}
	if err := json.Unmarshal([]byte(s), &in); err != nil {
		return "", errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid gate_config: "+err.Error()))
	}
	out := struct {
		Mode           string  `json:"mode"`
		TopK           int     `json:"top_k"`
		MaxHitRateDrop float64 `json:"max_hit_rate_drop"`
		MaxMrrDrop     float64 `json:"max_mrr_drop"`
	}{Mode: "block", TopK: 10, MaxHitRateDrop: 0.05, MaxMrrDrop: 0.05}
	if in.Mode != "" {
		if in.Mode != "block" && in.Mode != "warn" {
			return "", errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "gate_config.mode must be block or warn"))
		}
		out.Mode = in.Mode
	}
	if in.TopK != nil {
		if *in.TopK < 1 || *in.TopK > 50 {
			return "", errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "gate_config.top_k must be in 1..50"))
		}
		out.TopK = *in.TopK
	}
	if in.MaxHitRateDrop != nil {
		if *in.MaxHitRateDrop < 0 || *in.MaxHitRateDrop > 1 {
			return "", errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "gate_config.max_hit_rate_drop must be in 0..1"))
		}
		out.MaxHitRateDrop = *in.MaxHitRateDrop
	}
	if in.MaxMrrDrop != nil {
		if *in.MaxMrrDrop < 0 || *in.MaxMrrDrop > 1 {
			return "", errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "gate_config.max_mrr_drop must be in 0..1"))
		}
		out.MaxMrrDrop = *in.MaxMrrDrop
	}
	b, _ := json.Marshal(out)
	return string(b), nil
}

func validateGateConfigJSON(s string) error {
	_, err := normalizeGateConfig(s)
	return err
}

func canonicalGateConfigJSON(s string) string {
	out, err := normalizeGateConfig(s)
	if err != nil {
		return `{"mode":"block","top_k":10,"max_hit_rate_drop":0.05,"max_mrr_drop":0.05}`
	}
	return out
}

func fillDatasetLatestReleaseInfo(ctx context.Context, items []*dataset.Dataset) {
	ids := make([]int64, 0, len(items))
	seen := make(map[int64]bool)
	for _, d := range items {
		if d != nil && d.LatestReleaseID > 0 && !seen[d.LatestReleaseID] {
			seen[d.LatestReleaseID] = true
			ids = append(ids, d.LatestReleaseID)
		}
	}
	if len(ids) == 0 || appinfra.ActiveDeps() == nil || appinfra.ActiveDeps().DB == nil {
		return
	}
	rows := make([]struct {
		ID          int64  `gorm:"column:id"`
		Version     string `gorm:"column:version"`
		PublishedAt int64  `gorm:"column:published_at"`
	}, 0)
	if err := appinfra.ActiveDeps().DB.WithContext(ctx).
		Raw("SELECT id, version, COALESCE(published_at, 0) AS published_at FROM knowledge_release WHERE id IN ?", ids).
		Scan(&rows).Error; err != nil {
		return
	}
	byID := make(map[int64]string, len(rows))
	pubAt := make(map[int64]int64, len(rows))
	for _, r := range rows {
		byID[r.ID] = r.Version
		pubAt[r.ID] = r.PublishedAt
	}
	for _, d := range items {
		if d == nil || d.LatestReleaseID <= 0 {
			continue
		}
		if v, ok := byID[d.LatestReleaseID]; ok {
			d.LatestVersion = v
			d.LatestPublishedAt = pubAt[d.LatestReleaseID]
		}
	}
}

type embeddingProfileBrief struct {
	ID        int64  `gorm:"column:id"`
	Name      string `gorm:"column:name"`
	Provider  string `gorm:"column:provider"`
	Model     string `gorm:"column:model"`
	Dim       int32  `gorm:"column:dim"`
	IsDefault bool   `gorm:"column:is_default"`
}

func (b embeddingProfileBrief) displayName() string {
	if s := strings.TrimSpace(b.Name); s != "" {
		return s
	}
	if s := strings.TrimSpace(b.Model); s != "" {
		return s
	}
	return b.Provider
}

func loadEmbeddingProfileBriefs(ctx context.Context) (map[int64]embeddingProfileBrief, *embeddingProfileBrief) {
	if appinfra.ActiveDeps() == nil || appinfra.ActiveDeps().DB == nil {
		return nil, nil
	}
	rows := make([]embeddingProfileBrief, 0)
	if err := appinfra.ActiveDeps().DB.WithContext(ctx).
		Raw("SELECT id, name, provider, model, dim, is_default FROM knowledge_embedding_profile ORDER BY is_default DESC, id ASC").
		Scan(&rows).Error; err != nil {
		return nil, nil
	}
	byID := make(map[int64]embeddingProfileBrief, len(rows))
	var def *embeddingProfileBrief
	for i := range rows {
		byID[rows[i].ID] = rows[i]
		if rows[i].IsDefault && def == nil {
			cp := rows[i]
			def = &cp
		}
	}
	return byID, def
}

func fillDatasetEmbeddingInfo(ctx context.Context, items []*dataset.Dataset) {
	if len(items) == 0 {
		return
	}
	byID, def := loadEmbeddingProfileBriefs(ctx)
	if byID == nil {
		return
	}
	for _, d := range items {
		if d == nil || d.SourceType == knowledgeModel.KnowledgeSourceTypeExternal {
			continue
		}
		if def != nil {
			d.DefaultEmbeddingProfileName = def.displayName()
			d.DefaultEmbeddingDim = def.Dim
		}
		if d.EmbeddingProfileID > 0 {
			if p, ok := byID[d.EmbeddingProfileID]; ok {
				d.EmbeddingProfileName = p.displayName()
				d.EmbeddingProfileDeleted = false
			} else {
				d.EmbeddingProfileDeleted = true
			}
			if def != nil && def.ID != d.EmbeddingProfileID {
				d.NeedsReembedOnPublish = true
			}
		} else if def != nil {
			d.NeedsReembedOnPublish = true
		}
	}
}

func fillReleaseEmbeddingInfo(ctx context.Context, items []*dataset.ReleaseInfo) {
	if len(items) == 0 {
		return
	}
	byID, _ := loadEmbeddingProfileBriefs(ctx)
	if byID == nil {
		return
	}
	for _, r := range items {
		if r == nil || r.EmbeddingProfileID <= 0 {
			continue
		}
		if p, ok := byID[r.EmbeddingProfileID]; ok {
			r.EmbeddingProfileName = p.displayName()
			r.EmbeddingProfileDeleted = false
		} else {
			r.EmbeddingProfileDeleted = true
		}
	}
}
