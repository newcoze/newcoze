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

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	knowledgeModel "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	"github.com/newcoze/newcoze/backend/infra/document/rerank"
	"github.com/newcoze/newcoze/backend/infra/document/rerank/impl/rrf"
	"github.com/newcoze/newcoze/backend/infra/embedding"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type gateConfigInternal struct {
	Mode           string
	TopK           int
	MaxHitRateDrop float64
	MaxMrrDrop     float64
}

func parseGateConfigInternal(raw string) (gateConfigInternal, error) {
	cfg := gateConfigInternal{Mode: "block", TopK: 10, MaxHitRateDrop: 0.05, MaxMrrDrop: 0.05}
	if raw == "" {
		return cfg, nil
	}
	var in struct {
		Mode           string   `json:"mode"`
		TopK           *int     `json:"top_k"`
		MaxHitRateDrop *float64 `json:"max_hit_rate_drop"`
		MaxMrrDrop     *float64 `json:"max_mrr_drop"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return cfg, fmt.Errorf("invalid gate_config JSON: %w", err)
	}
	if in.Mode != "" {
		if in.Mode != "block" && in.Mode != "warn" {
			return cfg, fmt.Errorf("gate_config.mode must be block or warn")
		}
		cfg.Mode = in.Mode
	}
	if in.TopK != nil {
		if *in.TopK < 1 || *in.TopK > 50 {
			return cfg, fmt.Errorf("gate_config.top_k must be in 1..50")
		}
		cfg.TopK = *in.TopK
	}
	if in.MaxHitRateDrop != nil {
		if *in.MaxHitRateDrop < 0 || *in.MaxHitRateDrop > 1 {
			return cfg, fmt.Errorf("gate_config.max_hit_rate_drop must be in 0..1")
		}
		cfg.MaxHitRateDrop = *in.MaxHitRateDrop
	}
	if in.MaxMrrDrop != nil {
		if *in.MaxMrrDrop < 0 || *in.MaxMrrDrop > 1 {
			return cfg, fmt.Errorf("gate_config.max_mrr_drop must be in 0..1")
		}
		cfg.MaxMrrDrop = *in.MaxMrrDrop
	}
	return cfg, nil
}

// caseHitStats 纯函数计算单用例 hit、reciprocal_rank、recall_at_k（rankedDocIDs 为已按名次排好且去重的文档 ID 序列）。
func caseHitStats(rankedDocIDs []int64, expected map[int64]bool) (float64, float64, float64) {
	if len(expected) == 0 {
		return 0, 0, 0
	}
	hit := 0.0
	rr := 0.0
	matched := 0
	seenDoc := make(map[int64]bool)
	for idx, docID := range rankedDocIDs {
		if seenDoc[docID] {
			continue
		}
		seenDoc[docID] = true
		if expected[docID] {
			matched++
			if hit == 0 {
				hit = 1
				rr = 1.0 / float64(idx+1)
			}
		}
	}
	recall := float64(matched) / float64(len(expected))
	return hit, rr, recall
}

func aggregateGateMetrics(hits, rrs, recalls []float64) *GateMetricsView {
	n := len(hits)
	if n == 0 {
		return &GateMetricsView{}
	}
	var h, m, r float64
	for i := 0; i < n; i++ {
		h += hits[i]
		m += rrs[i]
		r += recalls[i]
	}
	nf := float64(n)
	return &GateMetricsView{HitRate: h / nf, MRR: m / nf, Recall: r / nf}
}

const (
	// gateSemanticCosineThreshold 期望文档最高余弦相似度语义相关阈值：实测正常语义问句约 0.44~0.85，乱码问句约 0.25~0.41。
	gateSemanticCosineThreshold = 0.42
	// gateMaxIrrelevantCaseRatio 低相关（疑似乱码）评测问题占比达到 50% 时，门禁绝对质量不达标（即使与基线 drop 为 0）。
	gateMaxIrrelevantCaseRatio = 0.5
)

// effectiveGateTopK 收缩小库评测 top_k：min(configTopK, max(1, totalSlices/2))，避免小库默认 top_k=10 无差别全召回。
func effectiveGateTopK(configTopK int, totalSlices int64) int {
	if configTopK < 1 {
		configTopK = 1
	}
	half := int(totalSlices) / 2
	if half < 1 {
		half = 1
	}
	if configTopK > half {
		return half
	}
	return configTopK
}

// gateCaseRelevant 判断单条评测问题对期望文档是否具备真实相关性（非随机乱码撞上 top_k 全召回）：
// 满足任一即视为相关：期望文档有切片被 BM25 真实命中，或期望文档切片的最高向量余弦相似度 >= gateSemanticCosineThreshold。
func gateCaseRelevant(bmRows, vecRows []retrieveCandidateRow, expected map[int64]bool) bool {
	for _, r := range bmRows {
		if expected[r.DocumentID] {
			return true
		}
	}
	for _, vr := range vecRows {
		if expected[vr.DocumentID] && vr.CosineSim >= gateSemanticCosineThreshold {
			return true
		}
	}
	return false
}

func (k *knowledgeSVC) retrieveGateCaseOnPartition(ctx context.Context, part string, profileID int64, dim int32, query, vecStr string, effTopK int, expected map[int64]bool) ([]int64, bool, error) {
	candidateK := int64(effTopK * 3)
	if candidateK < 50 {
		candidateK = 50
	}
	if candidateK > 200 {
		candidateK = 200
	}
	var bmRows, vecRows []retrieveCandidateRow
	err := k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		b, err := queryReleaseBM25(tx, part, query, candidateK)
		if err != nil {
			return err
		}
		bmRows = b
		v, err := queryReleaseVector(tx, part, dim, profileID, vecStr, 2.0, candidateK)
		if err != nil {
			return err
		}
		vecRows = v
		return nil
	})
	if err != nil {
		return nil, false, errorx.New(errno.ErrKnowledgeRetrieveExecFailCode, errorx.KV("msg", err.Error()))
	}
	relevant := gateCaseRelevant(bmRows, vecRows, expected)
	resolved := knowledgeModel.ResolvedTarget{ReleaseID: 0, Version: "gate"}
	channels := [][]*rerank.Data{rowsToRerankData(bmRows, resolved), rowsToRerankData(vecRows, resolved)}
	tn := int64(effTopK)
	resp, err := rrf.NewRRFReranker(60).Rerank(ctx, &rerank.Request{Data: channels, TopN: &tn})
	if err != nil {
		return nil, false, err
	}
	docIDs := make([]int64, 0, len(resp.SortedData))
	for _, d := range resp.SortedData {
		if d == nil || d.Document == nil {
			continue
		}
		docIDs = append(docIDs, metaInt64(d.Document.MetaData, "document_id"))
	}
	return docIDs, relevant, nil
}

func (k *knowledgeSVC) retrieveDocIDsOnPartition(ctx context.Context, part string, profileID int64, dim int32, query, vecStr string, topK int) ([]int64, error) {
	candidateK := int64(topK * 3)
	if candidateK < 20 {
		candidateK = 20
	}
	if candidateK > 200 {
		candidateK = 200
	}
	var bmRows, vecRows []retrieveCandidateRow
	err := k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		b, err := queryReleaseBM25(tx, part, query, candidateK)
		if err != nil {
			return err
		}
		bmRows = b
		maxDist := 2.0
		v, err := queryReleaseVector(tx, part, dim, profileID, vecStr, maxDist, candidateK)
		if err != nil {
			return err
		}
		vecRows = v
		return nil
	})
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeRetrieveExecFailCode, errorx.KV("msg", err.Error()))
	}
	resolved := knowledgeModel.ResolvedTarget{ReleaseID: 0, Version: "gate"}
	channels := [][]*rerank.Data{rowsToRerankData(bmRows, resolved), rowsToRerankData(vecRows, resolved)}
	tn := int64(topK)
	resp, err := rrf.NewRRFReranker(60).Rerank(ctx, &rerank.Request{Data: channels, TopN: &tn})
	if err != nil {
		return nil, err
	}
	docIDs := make([]int64, 0, len(resp.SortedData))
	for _, d := range resp.SortedData {
		if d == nil || d.Document == nil {
			continue
		}
		docIDs = append(docIDs, metaInt64(d.Document.MetaData, "document_id"))
	}
	return docIDs, nil
}

func (k *knowledgeSVC) embedQueriesForProfile(ctx context.Context, profileID int64, queries []string) ([]string, error) {
	out := make([]string, len(queries))
	if len(queries) == 0 {
		return out, nil
	}
	pe, err := k.getProfileEmbedder(ctx, profileID)
	if err != nil {
		return nil, err
	}
	bsz := pe.maxBatch
	if bsz <= 0 {
		bsz = 100
	}
	for start := 0; start < len(queries); start += bsz {
		end := start + bsz
		if end > len(queries) {
			end = len(queries)
		}
		vecs, err := pe.emb.EmbedStrings(embedding.WithPurpose(ctx, embedding.PurposeQuery), queries[start:end])
		if err != nil {
			return nil, errorx.New(errno.ErrKnowledgeEmbeddingCode, errorx.KV("msg", err.Error()))
		}
		if len(vecs) != end-start {
			return nil, errorx.New(errno.ErrKnowledgeEmbeddingDimMismatchCode, errorx.KV("msg", "gate query embed count mismatch"))
		}
		for i, v := range vecs {
			if len(v) != int(pe.dim) {
				return nil, errorx.New(errno.ErrKnowledgeEmbeddingDimMismatchCode, errorx.KV("msg", fmt.Sprintf("query vector dim %d != %d", len(v), pe.dim)))
			}
			out[start+i] = formatVectorLiteral(v)
		}
	}
	return out, nil
}

func (k *knowledgeSVC) evalPartitionMetrics(ctx context.Context, part string, profileID int64, dim int32, queries []string, vecStrs []string, expectedList []map[int64]bool, configTopK int) (*GateMetricsView, int32, int, error) {
	var totalSlices int64
	if err := k.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM " + part).Scan(&totalSlices).Error; err != nil {
		return nil, 0, configTopK, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	effTopK := effectiveGateTopK(configTopK, totalSlices)
	hits := make([]float64, len(queries))
	rrs := make([]float64, len(queries))
	recalls := make([]float64, len(queries))
	var irrelevantCount int32
	for i, q := range queries {
		ranked, relevant, err := k.retrieveGateCaseOnPartition(ctx, part, profileID, dim, q, vecStrs[i], effTopK, expectedList[i])
		if err != nil {
			return nil, 0, effTopK, err
		}
		if !relevant {
			// 低相关/乱码问题即使因 top_k 召回到期望文档，也不计入有效命中，防止指标虚高恒为 1.0。
			irrelevantCount++
			continue
		}
		hits[i], rrs[i], recalls[i] = caseHitStats(ranked, expectedList[i])
	}
	return aggregateGateMetrics(hits, rrs, recalls), irrelevantCount, effTopK, nil
}

// evaluateGateJSON 执行 G1–G7 门禁判定；返回可落库的 gate_result JSON，或（G6 failed 已写回）105000047。
func (k *knowledgeSVC) evaluateGateJSON(ctx context.Context, rel *releaseBuildRow) ([]byte, error) {
	var gcRaw string
	_ = k.db.WithContext(ctx).Raw("SELECT gate_config FROM knowledge WHERE id = ?", rel.KnowledgeID).Scan(&gcRaw).Error
	cfg, err := parseGateConfigInternal(gcRaw)
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", err.Error()))
	}
	gv := &GateResultView{
		Mode:              cfg.Mode,
		TopK:              int32(cfg.TopK),
		BaselineReleaseID: rel.BaselineReleaseID,
		Thresholds:        &GateThresholdsView{MaxHitRateDrop: cfg.MaxHitRateDrop, MaxMrrDrop: cfg.MaxMrrDrop},
		EvaluatedAt:       time.Now().UnixMilli(),
	}
	if rel.ForceGate {
		gv.ForceReason = rel.ForceReason
	}
	finish := func() ([]byte, error) { return json.Marshal(gv) }

	cases := make([]struct {
		ID           int64  `gorm:"column:id"`
		Query        string `gorm:"column:query"`
		ExpectedText string `gorm:"column:expected_text"`
	}, 0)
	if err := k.db.WithContext(ctx).Raw(`SELECT id, query, COALESCE(expected_document_ids, '[]'::jsonb)::text AS expected_text
		FROM knowledge_release_eval_case
		WHERE knowledge_id = ? AND enabled = TRUE AND deleted_at IS NULL
		ORDER BY id ASC`, rel.KnowledgeID).Scan(&cases).Error; err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	queries := make([]string, 0, len(cases))
	expectedList := make([]map[int64]bool, 0, len(cases))
	for _, c := range cases {
		var idsStr []string
		_ = json.Unmarshal([]byte(c.ExpectedText), &idsStr)
		em := make(map[int64]bool, len(idsStr))
		for _, s := range idsStr {
			id, perr := strconv.ParseInt(s, 10, 64)
			if perr == nil && id > 0 {
				em[id] = true
			}
		}
		if len(em) == 0 {
			continue
		}
		queries = append(queries, c.Query)
		expectedList = append(expectedList, em)
	}
	gv.CasesTotal = int32(len(queries))

	// G1：无启用用例 -> skipped 放行（force_gate 不改变 skipped）。
	if len(queries) == 0 {
		gv.Status = "skipped"
		gv.Reason = "no_eval_cases"
		return finish()
	}

	// G2：指定了非 0 基线但基线当前非 active -> skipped(reason=baseline_revoked)。
	baselineActive := false
	var baseRow struct {
		Status             int32 `gorm:"column:status"`
		EmbeddingProfileID int64 `gorm:"column:embedding_profile_id"`
		EmbeddingDim       int32 `gorm:"column:embedding_dim"`
	}
	if rel.BaselineReleaseID > 0 {
		br := k.db.WithContext(ctx).Raw(`SELECT status, embedding_profile_id, embedding_dim FROM knowledge_release
			WHERE id = ? AND knowledge_id = ?`, rel.BaselineReleaseID, rel.KnowledgeID).Scan(&baseRow)
		if br.RowsAffected == 0 || baseRow.Status != ReleaseStatusActive {
			gv.Status = "skipped"
			gv.Reason = "baseline_revoked"
			return finish()
		}
		baselineActive = true
	}

	// 预 embed 一次查询向量（候选侧），基线同 profile 时复用；不同 profile 时基线单独预 embed 一次，绝不跨模型混用向量。
	candVecs, err := k.embedQueriesForProfile(ctx, rel.EmbeddingProfileID, queries)
	if err != nil {
		return nil, err
	}
	candPart, err := PartitionName(rel.ID)
	if err != nil {
		return nil, err
	}
	candM, candIrrelevant, candEffTopK, err := k.evalPartitionMetrics(ctx, candPart, rel.EmbeddingProfileID, rel.EmbeddingDim, queries, candVecs, expectedList, cfg.TopK)
	if err != nil {
		return nil, err
	}
	gv.Candidate = candM
	gv.EffectiveTopK = int32(candEffTopK)
	gv.IrrelevantCases = candIrrelevant
	gv.HitDrop = 0
	gv.MrrDrop = 0

	if baselineActive {
		basePart, err := PartitionName(rel.BaselineReleaseID)
		if err != nil {
			return nil, err
		}
		baseVecs := candVecs
		if baseRow.EmbeddingProfileID != rel.EmbeddingProfileID {
			baseVecs, err = k.embedQueriesForProfile(ctx, baseRow.EmbeddingProfileID, queries)
			if err != nil {
				// 若管理员此前已强制删除基线版本绑定的旧向量模型，优雅降级为 skipped，避免阻断新版本迁移发布。
				var se errorx.StatusError
				if errors.As(err, &se) && se.Code() == errno.ErrKnowledgeEmbeddingProfileNotFoundCode {
					gv.Status = "skipped"
					gv.Reason = "baseline_profile_deleted"
					return finish()
				}
				return nil, err
			}
		}
		baseM, _, _, err := k.evalPartitionMetrics(ctx, basePart, baseRow.EmbeddingProfileID, baseRow.EmbeddingDim, queries, baseVecs, expectedList, cfg.TopK)
		if err != nil {
			return nil, err
		}
		gv.Baseline = baseM
		if d := baseM.HitRate - candM.HitRate; d > 0 {
			gv.HitDrop = d
		}
		if d := baseM.MRR - candM.MRR; d > 0 {
			gv.MrrDrop = d
		}
	}

	// 绝对相关性门禁：防止乱码问题在候选库与基线库同时"伪命中"导致 hit_drop=0 放行。
	irrelevantRatio := 0.0
	if len(queries) > 0 {
		irrelevantRatio = float64(candIrrelevant) / float64(len(queries))
	}
	absRelevanceFailed := irrelevantRatio >= gateMaxIrrelevantCaseRatio
	dropFailed := gv.HitDrop > cfg.MaxHitRateDrop || gv.MrrDrop > cfg.MaxMrrDrop

	reasonParts := make([]string, 0, 3)
	if gv.HitDrop > cfg.MaxHitRateDrop {
		reasonParts = append(reasonParts, fmt.Sprintf("hit_drop=%.4f > max_hit_rate_drop=%.4f", gv.HitDrop, cfg.MaxHitRateDrop))
	}
	if gv.MrrDrop > cfg.MaxMrrDrop {
		reasonParts = append(reasonParts, fmt.Sprintf("mrr_drop=%.4f > max_mrr_drop=%.4f", gv.MrrDrop, cfg.MaxMrrDrop))
	}
	if absRelevanceFailed {
		reasonParts = append(reasonParts, fmt.Sprintf(
			"低相关或疑似乱码评测问题占比 %.2f%%（%d/%d 条期望文档无 BM25 命中且最高余弦相似度低于 %.2f）>= 阈值 %.2f%%",
			irrelevantRatio*100, candIrrelevant, len(queries), gateSemanticCosineThreshold, gateMaxIrrelevantCaseRatio*100))
	}

	// G3：未超相对阈值且满足绝对相关性要求（<=，含等号）恒 passed（即使 force_gate=true）。
	if !dropFailed && !absRelevanceFailed {
		gv.Status = "passed"
		return finish()
	}
	gv.Reason = strings.Join(reasonParts, "; ")
	// G4：超阈值且 force_gate=true -> forced。
	if rel.ForceGate {
		gv.Status = "forced"
		return finish()
	}
	// G5：warn 模式超阈值且未强制 -> warn 放行。
	if cfg.Mode == "warn" {
		gv.Status = "warn"
		return finish()
	}
	// G6：block 模式超阈值 -> failed，停放 status=1, stage=3，返回 105000047。
	gv.Status = "failed"
	gateJSON, jerr := json.Marshal(gv)
	if jerr != nil {
		return nil, jerr
	}
	lastErr := "gate failed: " + gv.Reason
	now := time.Now().UnixMilli()
	if err := k.db.WithContext(ctx).Exec(`UPDATE knowledge_release
		SET gate_result = CAST(? AS jsonb), last_error = ?, updated_at = ?
		WHERE id = ? AND status = 1`, string(gateJSON), lastErr, now, rel.ID).Error; err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	return nil, errorx.New(errno.ErrKnowledgeGateFailedCode, errorx.KV("msg", lastErr))
}
