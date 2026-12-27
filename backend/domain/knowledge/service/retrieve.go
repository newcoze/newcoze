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
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/cloudwego/eino/schema"
	"golang.org/x/sync/errgroup"
	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
	bizconf "github.com/newcoze/newcoze/backend/bizpkg/config"
	knowledgeModel "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	"github.com/newcoze/newcoze/backend/infra/document/rerank"
	rerankhttp "github.com/newcoze/newcoze/backend/infra/document/rerank/impl/http"
	"github.com/newcoze/newcoze/backend/infra/document/rerank/impl/rrf"
	"github.com/newcoze/newcoze/backend/infra/document/rerank/impl/vikingdb"
	"github.com/newcoze/newcoze/backend/infra/embedding"
	"github.com/newcoze/newcoze/backend/infra/extknowledge"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
	semv "github.com/newcoze/newcoze/backend/pkg/semver"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type normalizedRetrieve struct {
	SpaceID            int64
	Targets            []knowledgeModel.RetrieveTarget
	Query              string
	History            []*schema.Message
	TopK               int64
	SearchType         knowledgeModel.SearchType
	MinScore           float64
	EnableRerank       bool
	EnableQueryRewrite bool
	DraftMode          bool
}

type retrieveCandidateRow struct {
	SliceID      int64   `gorm:"column:slice_id"`
	KnowledgeID  int64   `gorm:"column:knowledge_id"`
	DocumentID   int64   `gorm:"column:document_id"`
	DocumentName string  `gorm:"column:document_name"`
	Content      string  `gorm:"column:content"`
	ContextText  string  `gorm:"column:context_content"`
	IndexText    string  `gorm:"column:index_text"`
	ContentHash  string  `gorm:"column:content_hash"`
	CharCount    int64   `gorm:"column:char_count"`
	Sequence     int64   `gorm:"column:sequence"`
	MetadataJSON string  `gorm:"column:metadata_json"`
	Bm25Score    float64 `gorm:"column:bm25_score"`
	CosineSim    float64 `gorm:"column:cosine_sim"`
}

type targetRetrieveResult struct {
	resolved knowledgeModel.ResolvedTarget
	bm25List []*rerank.Data
	vecList  []*rerank.Data
}

type queryVecMemo struct {
	mu  sync.Mutex
	byP map[int64]string
}

func (m *queryVecMemo) get(k *knowledgeSVC, ctx context.Context, profileID int64, query string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.byP[profileID]; ok {
		return s, nil
	}
	pe, err := k.getProfileEmbedder(ctx, profileID)
	if err != nil {
		return "", err
	}
	vecs, err := pe.emb.EmbedStrings(embedding.WithPurpose(ctx, embedding.PurposeQuery), []string{query})
	if err != nil {
		return "", errorx.New(errno.ErrKnowledgeEmbeddingCode, errorx.KV("msg", err.Error()))
	}
	if len(vecs) != 1 || len(vecs[0]) != int(pe.dim) {
		got := -1
		if len(vecs) == 1 {
			got = len(vecs[0])
		}
		return "", errorx.New(errno.ErrKnowledgeEmbeddingDimMismatchCode, errorx.KV("msg", fmt.Sprintf("profile dim %d != query vector len %d", pe.dim, got)))
	}
	lit := formatVectorLiteral(vecs[0])
	m.byP[profileID] = lit
	return lit, nil
}

func (k *knowledgeSVC) Retrieve(ctx context.Context, req *RetrieveRequest) (*RetrieveResponse, error) {
	return k.retrieveInternal(ctx, req, false)
}

func (k *knowledgeSVC) RetrieveDraft(ctx context.Context, req *RetrieveRequest) (*RetrieveResponse, error) {
	return k.retrieveInternal(ctx, req, true)
}

func normalizeRetrieveRequest(req *RetrieveRequest, draftMode bool) (*normalizedRetrieve, error) {
	if req == nil || req.SpaceID <= 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "space_id must be > 0"))
	}
	seenKB := make(map[int64]string, len(req.Targets))
	targets := make([]knowledgeModel.RetrieveTarget, 0, len(req.Targets))
	for _, t := range req.Targets {
		if t.KnowledgeID <= 0 {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "target knowledge_id must be > 0"))
		}
		ver := "draft"
		if !draftMode {
			ver = strings.TrimSpace(t.Version)
			if ver == "" {
				ver = "latest"
			}
			if ver == "draft" {
				return nil, errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg", "draft is not allowed in release retrieve"))
			}
			if ver != "latest" && ver != "external" {
				if _, _, _, err := semv.Parse(ver); err != nil {
					return nil, errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg", "invalid version: "+ver))
				}
			}
		}
		if oldVer, ok := seenKB[t.KnowledgeID]; ok {
			if !draftMode && oldVer != ver {
				return nil, errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg", fmt.Sprintf("knowledge %d requested with conflicting versions %s and %s", t.KnowledgeID, oldVer, ver)))
			}
			continue
		}
		seenKB[t.KnowledgeID] = ver
		targets = append(targets, knowledgeModel.RetrieveTarget{KnowledgeID: t.KnowledgeID, Version: ver})
	}
	if len(targets) == 0 || len(targets) > 20 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "targets count after dedup must be in 1..20"))
	}
	q := strings.TrimSpace(req.Query)
	qRunes := utf8.RuneCountInString(q)
	if qRunes < 1 || qRunes > 2048 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "query length must be in 1..2048 runes"))
	}
	n := &normalizedRetrieve{
		SpaceID:            req.SpaceID,
		Targets:            targets,
		Query:              q,
		History:            req.History,
		TopK:               5,
		SearchType:         knowledgeModel.SearchTypeHybrid,
		MinScore:           0,
		EnableRerank:       false,
		EnableQueryRewrite: false,
		DraftMode:          draftMode,
	}
	if req.Strategy != nil {
		if req.Strategy.TopK != nil {
			n.TopK = *req.Strategy.TopK
		}
		n.SearchType = req.Strategy.SearchType
		if req.Strategy.MinScore != nil {
			n.MinScore = *req.Strategy.MinScore
		}
		n.EnableRerank = req.Strategy.EnableRerank
		n.EnableQueryRewrite = req.Strategy.EnableQueryRewrite
	}
	if n.TopK < 1 || n.TopK > 50 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "top_k must be in 1..50"))
	}
	if n.SearchType != knowledgeModel.SearchTypeSemantic && n.SearchType != knowledgeModel.SearchTypeFullText && n.SearchType != knowledgeModel.SearchTypeHybrid {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "search_type must be 0(semantic), 1(full_text) or 2(hybrid)"))
	}
	if n.MinScore < 0 || n.MinScore > 1 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "min_score must be in 0..1"))
	}
	if n.MinScore != 0 && n.SearchType != knowledgeModel.SearchTypeSemantic && !n.EnableRerank {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "min_score can only be non-zero for semantic search or when enable_rerank is true"))
	}
	return n, nil
}

func (k *knowledgeSVC) retrieveInternal(ctx context.Context, req *RetrieveRequest, draftMode bool) (*RetrieveResponse, error) {
	n, err := normalizeRetrieveRequest(req, draftMode)
	if err != nil {
		return nil, err
	}
	kbIDs := make([]int64, len(n.Targets))
	for i, t := range n.Targets {
		kbIDs[i] = t.KnowledgeID
	}
	// 在调用任何外部模型前先做 KB 空间与 Enable 校验（防跨空间盗刷额度）。
	kbRows := make([]struct {
		ID     int64 `gorm:"column:id"`
		Space  int64 `gorm:"column:space_id"`
		Status int32 `gorm:"column:status"`
	}, 0)
	if err := k.db.WithContext(ctx).Raw("SELECT id, space_id, status FROM knowledge WHERE id IN ? AND deleted_at IS NULL", kbIDs).Scan(&kbRows).Error; err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	kbMap := make(map[int64]int32, len(kbRows))
	kbSpace := make(map[int64]int64, len(kbRows))
	for _, r := range kbRows {
		kbMap[r.ID] = r.Status
		kbSpace[r.ID] = r.Space
	}
	for _, t := range n.Targets {
		st, ok := kbMap[t.KnowledgeID]
		if !ok || kbSpace[t.KnowledgeID] != n.SpaceID {
			return nil, errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "dataset not found"))
		}
		if st != KnowledgeStatusEnabled {
			return nil, errorx.New(errno.ErrKnowledgeDisabledCode)
		}
	}

	// 可选 Query Rewrite：复用 messages2query（方法名 MessagesToQuery，传入 history + 当前 query 消息）。
	finalQuery := n.Query
	if n.EnableQueryRewrite && len(n.History) > 0 && k.rewriter != nil {
		msgs := append(append([]*schema.Message{}, n.History...), &schema.Message{Role: schema.User, Content: n.Query})
		rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		rq, rerr := k.rewriter.MessagesToQuery(rctx, msgs)
		cancel()
		if rerr != nil || strings.TrimSpace(rq) == "" {
			logs.CtxWarnf(ctx, "[retrieve] query rewrite fallback, err=%v", rerr)
		} else {
			finalQuery = strings.TrimSpace(rq)
		}
	}

	memo := &queryVecMemo{byP: make(map[int64]string)}
	candidateK := int64(n.TopK * 3)
	if candidateK < 20 {
		candidateK = 20
	}
	if candidateK > 200 {
		candidateK = 200
	}

	results := make([]targetRetrieveResult, len(n.Targets))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(8)
	for idx, t := range n.Targets {
		i, target := idx, t
		g.Go(func() error {
			res, qerr := k.queryOneTarget(gctx, target, n, finalQuery, candidateK, memo)
			if qerr != nil {
				return qerr
			}
			results[i] = *res
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		var se errorx.StatusError
		if errors.As(err, &se) {
			return nil, err
		}
		return nil, errorx.New(errno.ErrKnowledgeRetrieveExecFailCode, errorx.KV("msg", err.Error()))
	}

	selected, err := k.fuseAndRerank(ctx, n, results, candidateK)
	if err != nil {
		return nil, err
	}
	slicesOut := k.packResults(ctx, selected)
	resolvedOut := make([]knowledgeModel.ResolvedTarget, 0, len(results))
	for _, r := range results {
		resolvedOut = append(resolvedOut, r.resolved)
	}
	k.recordHitsAsync(slicesOut)
	return &RetrieveResponse{RetrieveSlices: slicesOut, Resolved: resolvedOut}, nil
}

func (k *knowledgeSVC) queryOneTarget(ctx context.Context, target knowledgeModel.RetrieveTarget, n *normalizedRetrieve, finalQuery string, candidateK int64, memo *queryVecMemo) (*targetRetrieveResult, error) {
	out := &targetRetrieveResult{}
	var extCfgJSON string
	var extKeyCipher string
	isExternal := false
	runInTx := func(tx *gorm.DB) error {
		var kb struct {
			ID                       int64  `gorm:"column:id"`
			SpaceID                  int64  `gorm:"column:space_id"`
			Status                   int32  `gorm:"column:status"`
			EmbeddingProfileID       int64  `gorm:"column:embedding_profile_id"`
			LatestReleaseID          int64  `gorm:"column:latest_release_id"`
			SourceType               int32  `gorm:"column:source_type"`
			ExternalConfig           string `gorm:"column:external_config"`
			ExternalAPIKeyCiphertext string `gorm:"column:external_api_key_ciphertext"`
		}
		rk := tx.Raw(`SELECT id, space_id, status, embedding_profile_id, latest_release_id,
			COALESCE(source_type, 0) AS source_type,
			COALESCE(external_config, '{}'::jsonb)::text AS external_config,
			COALESCE(external_api_key_ciphertext, '') AS external_api_key_ciphertext
			FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR SHARE`, target.KnowledgeID).Scan(&kb)
		if rk.Error != nil {
			return rk.Error
		}
		if rk.RowsAffected == 0 || kb.SpaceID != n.SpaceID {
			return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "dataset not found"))
		}
		if kb.Status != KnowledgeStatusEnabled {
			return errorx.New(errno.ErrKnowledgeDisabledCode)
		}
		if kb.SourceType == knowledgeModel.KnowledgeSourceTypeExternal {
			isExternal = true
			extCfgJSON = kb.ExternalConfig
			extKeyCipher = kb.ExternalAPIKeyCiphertext
			return nil
		}
		needVec := n.SearchType == knowledgeModel.SearchTypeSemantic || n.SearchType == knowledgeModel.SearchTypeHybrid
		needBM := n.SearchType == knowledgeModel.SearchTypeFullText || n.SearchType == knowledgeModel.SearchTypeHybrid

		if n.DraftMode {
			profileID := kb.EmbeddingProfileID
			out.resolved = knowledgeModel.ResolvedTarget{KnowledgeID: target.KnowledgeID, Version: "draft", ReleaseID: 0, ManifestHash: ""}
			if needBM {
				bm, err := queryDraftBM25(tx, target.KnowledgeID, finalQuery, candidateK)
				if err != nil {
					return err
				}
				out.bm25List = rowsToRerankData(bm, out.resolved)
			}
			if needVec {
				if profileID <= 0 {
					return errorx.New(errno.ErrKnowledgeEmbeddingProfileNotFoundCode, errorx.KV("msg", "knowledge has no embedding profile"))
				}
				vecStr, err := memo.get(k, ctx, profileID, finalQuery)
				if err != nil {
					return err
				}
				vec, err := queryDraftVector(tx, target.KnowledgeID, profileID, vecStr, candidateK)
				if err != nil {
					return err
				}
				out.vecList = rowsToRerankData(vec, out.resolved)
			}
			return nil
		}

		// Release 模式：在 knowledge FOR SHARE 锁内解析 latest 指针并锁 release 行。
		relID := int64(0)
		if target.Version == "latest" {
			relID = kb.LatestReleaseID
			if relID <= 0 {
				return errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "knowledge has no active latest release"))
			}
		} else {
			rr := tx.Raw("SELECT id FROM knowledge_release WHERE knowledge_id = ? AND version = ?", target.KnowledgeID, target.Version).Scan(&relID)
			if rr.Error != nil {
				return rr.Error
			}
			if rr.RowsAffected == 0 {
				return errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "version not found: "+target.Version))
			}
		}
		var rel struct {
			ID                 int64  `gorm:"column:id"`
			Status             int32  `gorm:"column:status"`
			Version            string `gorm:"column:version"`
			ManifestHash       string `gorm:"column:manifest_hash"`
			EmbeddingProfileID int64  `gorm:"column:embedding_profile_id"`
			EmbeddingDim       int32  `gorm:"column:embedding_dim"`
		}
		relRes := tx.Raw(`SELECT id, status, version, manifest_hash, embedding_profile_id, embedding_dim
			FROM knowledge_release WHERE id = ? AND knowledge_id = ? FOR SHARE`, relID, target.KnowledgeID).Scan(&rel)
		if relRes.Error != nil {
			return relRes.Error
		}
		if relRes.RowsAffected == 0 || rel.Status == 1 {
			return errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "release is unavailable"))
		}
		if rel.Status == 3 || rel.Status == 4 {
			return errorx.New(errno.ErrKnowledgeReleaseRevokedCode, errorx.KV("msg", "release is revoked or purged: "+target.Version))
		}
		if rel.Status != 2 {
			return errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg", "release is not active"))
		}
		part, perr := PartitionName(relID)
		if perr != nil {
			return perr
		}
		out.resolved = knowledgeModel.ResolvedTarget{
			KnowledgeID: target.KnowledgeID, Version: rel.Version, ReleaseID: rel.ID, ManifestHash: rel.ManifestHash,
		}
		if needBM {
			bm, err := queryReleaseBM25(tx, part, finalQuery, candidateK)
			if err != nil {
				return err
			}
			out.bm25List = rowsToRerankData(bm, out.resolved)
		}
		if needVec {
			if rel.EmbeddingDim < 1 || rel.EmbeddingDim > 4000 {
				return errorx.New(errno.ErrKnowledgeEmbeddingDimMismatchCode, errorx.KV("msg", "invalid release embedding_dim"))
			}
			vecStr, err := memo.get(k, ctx, rel.EmbeddingProfileID, finalQuery)
			if err != nil {
				return err
			}
			maxDist := 2.0
			if n.MinScore > 0 && n.SearchType == knowledgeModel.SearchTypeSemantic && !n.EnableRerank {
				maxDist = 1.0 - n.MinScore
			}
			vec, err := queryReleaseVector(tx, part, rel.EmbeddingDim, rel.EmbeddingProfileID, vecStr, maxDist, candidateK)
			if err != nil {
				return err
			}
			out.vecList = rowsToRerankData(vec, out.resolved)
		}
		return nil
	}
	if err := k.db.WithContext(ctx).Transaction(runInTx); err != nil {
		return nil, err
	}
	if isExternal {
		return k.queryExternalTarget(ctx, target.KnowledgeID, extCfgJSON, extKeyCipher, n, finalQuery, candidateK)
	}
	return out, nil
}

func (k *knowledgeSVC) queryExternalTarget(
	ctx context.Context,
	knowledgeID int64,
	extCfgJSON string,
	extKeyCipher string,
	n *normalizedRetrieve,
	finalQuery string,
	candidateK int64,
) (*targetRetrieveResult, error) {
	var cfg extknowledge.ExternalConfig
	if err := sonic.UnmarshalString(extCfgJSON, &cfg); err != nil {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid external_config: "+err.Error()))
	}
	apiKey := ""
	if extKeyCipher != "" {
		dec, err := secretbox.Decrypt(extKeyCipher)
		if err != nil {
			return nil, errorx.New(errno.ErrKnowledgeRetrieveExecFailCode, errorx.KV("msg", "decrypt external api key failed"))
		}
		apiKey = dec
	}
	client := k.extClient
	if client == nil {
		client = extknowledge.NewClient()
	}
	topK := int(candidateK)
	if topK > 50 {
		topK = 50
	}
	var scoreThreshold *float64
	if n.MinScore > 0 {
		ms := n.MinScore
		scoreThreshold = &ms
	}
	records, _, err := client.Retrieve(ctx, &cfg, apiKey, extknowledge.RetrieveParams{
		Query:          finalQuery,
		TopK:           topK,
		ScoreThreshold: scoreThreshold,
	})
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeRetrieveExecFailCode, errorx.KV("msg", err.Error()))
	}
	resolved := knowledgeModel.ResolvedTarget{
		KnowledgeID:  knowledgeID,
		Version:      "external",
		ReleaseID:    0,
		ManifestHash: "",
	}
	items := externalRecordsToRerankData(knowledgeID, records, resolved)
	out := &targetRetrieveResult{
		resolved: resolved,
		vecList:  items,
	}
	if n.SearchType == knowledgeModel.SearchTypeFullText {
		out.bm25List = items
	}
	return out, nil
}

func externalRecordsToRerankData(knowledgeID int64, records []extknowledge.RetrieveRecord, resolved knowledgeModel.ResolvedTarget) []*rerank.Data {
	out := make([]*rerank.Data, 0, len(records))
	for idx, rec := range records {
		content := strings.TrimSpace(rec.Content)
		if content == "" {
			continue
		}
		idStr := fmt.Sprintf("ext:%d:%d", knowledgeID, idx)
		m := map[string]any{
			"slice_id":        int64(0),
			"knowledge_id":    knowledgeID,
			"document_id":     int64(0),
			"document_name":   rec.Title,
			"content":         content,
			"context_content": content,
			"index_text":      content,
			"content_hash":    "",
			"char_count":      int64(utf8.RuneCountInString(content)),
			"sequence":        int64(idx + 1),
			"block_type":      "external",
			"release_id":      int64(0),
			"version":         resolved.Version,
			"manifest_hash":   "",
		}
		out = append(out, &rerank.Data{
			Document: &schema.Document{ID: idStr, Content: content, MetaData: m},
			Score:    rec.Score,
		})
	}
	return out
}

func queryReleaseBM25(tx *gorm.DB, part, query string, limit int64) ([]retrieveCandidateRow, error) {
	idx := part + "_bm25"
	if !indexNameRe.MatchString(idx) {
		return nil, errorx.New(errno.ErrKnowledgeRetrieveExecFailCode, errorx.KV("msg", "invalid bm25 index name"))
	}
	sqlText := `SELECT slice_id, knowledge_id, document_id, document_name, content, context_content, index_text,
       content_hash, char_count, sequence, COALESCE(metadata, '{}'::jsonb)::text AS metadata_json,
       index_text <@> to_bm25query(?, '__BM25_IDX__') AS bm25_score, 0.0 AS cosine_sim
FROM __PART__
WHERE index_text <@> to_bm25query(?, '__BM25_IDX__') < 0
ORDER BY index_text <@> to_bm25query(?, '__BM25_IDX__') ASC, slice_id ASC
LIMIT ?`
	sqlText = strings.NewReplacer("__BM25_IDX__", idx, "__PART__", part).Replace(sqlText)
	rows := make([]retrieveCandidateRow, 0)
	if err := tx.Raw(sqlText, query, query, query, limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func queryReleaseVector(tx *gorm.DB, part string, dim int32, profileID int64, vecStr string, maxDist float64, limit int64) ([]retrieveCandidateRow, error) {
	if dim < 1 || dim > 4000 {
		return nil, errorx.New(errno.ErrKnowledgeEmbeddingDimMismatchCode, errorx.KV("msg", "invalid embedding dimension"))
	}
	for _, stmt := range []string{
		"SET LOCAL hnsw.iterative_scan = 'strict_order'",
		"SET LOCAL hnsw.ef_search = 100",
		"SET LOCAL plan_cache_mode = force_custom_plan",
	} {
		if err := tx.Exec(stmt).Error; err != nil {
			return nil, err
		}
	}
	sqlText := `SELECT slice_id, knowledge_id, document_id, document_name, content, context_content, index_text,
       content_hash, char_count, sequence, COALESCE(metadata, '{}'::jsonb)::text AS metadata_json,
       0.0 AS bm25_score, (1 - ((embedding::halfvec(__DIM__)) <=> CAST(? AS halfvec))) AS cosine_sim
FROM __PART__
WHERE embedding IS NOT NULL
  AND embedding_profile_id = ?
  AND (embedding::halfvec(__DIM__)) <=> CAST(? AS halfvec) <= ?
ORDER BY (embedding::halfvec(__DIM__)) <=> CAST(? AS halfvec) ASC, slice_id ASC
LIMIT ?`
	sqlText = strings.NewReplacer("__DIM__", strconv.Itoa(int(dim)), "__PART__", part).Replace(sqlText)
	rows := make([]retrieveCandidateRow, 0)
	if err := tx.Raw(sqlText, vecStr, profileID, vecStr, maxDist, vecStr, limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func queryDraftBM25(tx *gorm.DB, kbID int64, query string, limit int64) ([]retrieveCandidateRow, error) {
	sqlText := `SELECT s.id AS slice_id, s.knowledge_id, s.document_id, COALESCE(d.name, '') AS document_name,
       s.content, s.context_content, s.index_text, s.content_hash, s.char_count, s.sequence,
       COALESCE(s.metadata, '{}'::jsonb)::text AS metadata_json,
       s.index_text <@> to_bm25query(?, '__BM25_IDX__') AS bm25_score, 0.0 AS cosine_sim
FROM knowledge_draft_slice s
JOIN knowledge_document d ON d.id = s.document_id AND d.deleted_at IS NULL
WHERE s.knowledge_id = ?
  AND s.index_text <@> to_bm25query(?, '__BM25_IDX__') < 0
ORDER BY s.index_text <@> to_bm25query(?, '__BM25_IDX__') ASC, s.id ASC
LIMIT ?`
	sqlText = strings.ReplaceAll(sqlText, "__BM25_IDX__", "idx_draft_slice_bm25")
	rows := make([]retrieveCandidateRow, 0)
	if err := tx.Raw(sqlText, query, kbID, query, query, limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func queryDraftVector(tx *gorm.DB, kbID, profileID int64, vecStr string, limit int64) ([]retrieveCandidateRow, error) {
	for _, stmt := range []string{
		"SET LOCAL hnsw.iterative_scan = 'strict_order'",
		"SET LOCAL hnsw.ef_search = 100",
		"SET LOCAL plan_cache_mode = force_custom_plan",
	} {
		if err := tx.Exec(stmt).Error; err != nil {
			return nil, err
		}
	}
	sqlText := `SELECT s.id AS slice_id, s.knowledge_id, s.document_id, COALESCE(d.name, '') AS document_name,
       s.content, s.context_content, s.index_text, s.content_hash, s.char_count, s.sequence,
       COALESCE(s.metadata, '{}'::jsonb)::text AS metadata_json, 0.0 AS bm25_score,
       (1 - (s.embedding <=> CAST(? AS halfvec))) AS cosine_sim
FROM knowledge_draft_slice s
JOIN knowledge_document d ON d.id = s.document_id AND d.deleted_at IS NULL
WHERE s.knowledge_id = ? AND s.embedding IS NOT NULL AND s.embedding_profile_id = ?
ORDER BY s.embedding <=> CAST(? AS halfvec) ASC, s.id ASC
LIMIT ?`
	rows := make([]retrieveCandidateRow, 0)
	if err := tx.Raw(sqlText, vecStr, kbID, profileID, vecStr, limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func rowsToRerankData(rows []retrieveCandidateRow, resolved knowledgeModel.ResolvedTarget) []*rerank.Data {
	out := make([]*rerank.Data, 0, len(rows))
	for _, r := range rows {
		blockType := metaStr(parseJSONMap(r.MetadataJSON), "block_type")
		if blockType == "" {
			blockType = "text"
		}
		idStr := strconv.FormatInt(r.SliceID, 10)
		m := map[string]any{
			"slice_id":        r.SliceID,
			"knowledge_id":    r.KnowledgeID,
			"document_id":     r.DocumentID,
			"document_name":   r.DocumentName,
			"content":         r.Content,
			"context_content": r.ContextText,
			"index_text":      r.IndexText,
			"content_hash":    r.ContentHash,
			"char_count":      r.CharCount,
			"sequence":        r.Sequence,
			"block_type":      blockType,
			"release_id":      resolved.ReleaseID,
			"version":         resolved.Version,
			"manifest_hash":   resolved.ManifestHash,
		}
		score := r.CosineSim
		if r.Bm25Score < 0 {
			score = -r.Bm25Score // BM25 <@> 距离为负值且越小越相关，取相反数作为展示参考分
		}
		out = append(out, &rerank.Data{
			Document: &schema.Document{ID: idStr, Content: r.IndexText, MetaData: m},
			Score:    score,
		})
	}
	return out
}

func parseJSONMap(s string) map[string]any {
	m := make(map[string]any)
	if s != "" {
		_ = sonic.UnmarshalString(s, &m)
	}
	return m
}

func metaInt64(m map[string]any, key string) int64 {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	case string:
		n, _ := strconv.ParseInt(v, 10, 64)
		return n
	}
	return 0
}

func (k *knowledgeSVC) fuseAndRerank(ctx context.Context, n *normalizedRetrieve, results []targetRetrieveResult, candidateK int64) ([]*rerank.Data, error) {
	topK := int(n.TopK)
	poolN := candidateK

	// 未开启 cross-encoder 的分支
	if !n.EnableRerank {
		switch n.SearchType {
		case knowledgeModel.SearchTypeSemantic:
			pool := make([]*rerank.Data, 0)
			for _, tr := range results {
				for _, d := range tr.vecList {
					if n.MinScore > 0 && d.Score < n.MinScore {
						continue
					}
					pool = append(pool, d)
				}
			}
			sort.Slice(pool, func(i, j int) bool {
				if pool[i].Score != pool[j].Score {
					return pool[i].Score > pool[j].Score
				}
				return metaInt64(pool[i].Document.MetaData, "slice_id") < metaInt64(pool[j].Document.MetaData, "slice_id")
			})
			if len(pool) > topK {
				pool = pool[:topK]
			}
			return pool, nil
		case knowledgeModel.SearchTypeFullText:
			if len(results) == 1 {
				pool := results[0].bm25List // rowsToRerankData 已写入 Score = -bm25_score
				if len(pool) > topK {
					pool = pool[:topK]
				}
				return pool, nil
			}
			channels := make([][]*rerank.Data, 0, len(results))
			for _, tr := range results {
				if len(tr.bm25List) > 0 {
					channels = append(channels, tr.bm25List)
				}
			}
			if len(channels) == 0 {
				return []*rerank.Data{}, nil
			}
			tn := int64(topK)
			resp, err := rrf.NewRRFReranker(60).Rerank(ctx, &rerank.Request{Data: channels, TopN: &tn})
			if err != nil {
				return nil, errorx.New(errno.ErrKnowledgeRetrieveExecFailCode, errorx.KV("msg", err.Error()))
			}
			return resp.SortedData, nil
		default: // hybrid 未开 rerank
			channels := make([][]*rerank.Data, 0, len(results)*2)
			for _, tr := range results {
				if len(tr.bm25List) > 0 {
					channels = append(channels, tr.bm25List)
				}
				if len(tr.vecList) > 0 {
					channels = append(channels, tr.vecList)
				}
			}
			if len(channels) == 0 {
				return []*rerank.Data{}, nil
			}
			tn := int64(topK)
			resp, err := rrf.NewRRFReranker(60).Rerank(ctx, &rerank.Request{Data: channels, TopN: &tn})
			if err != nil {
				return nil, errorx.New(errno.ErrKnowledgeRetrieveExecFailCode, errorx.KV("msg", err.Error()))
			}
			return resp.SortedData, nil
		}
	}

	// EnableRerank=true：组装重排池
	pool := make([]*rerank.Data, 0)
	switch n.SearchType {
	case knowledgeModel.SearchTypeSemantic:
		for _, tr := range results {
			pool = appendUniqueRerankData(pool, tr.vecList)
		}
	case knowledgeModel.SearchTypeFullText:
		for _, tr := range results {
			pool = appendUniqueRerankData(pool, tr.bm25List)
		}
	default:
		channels := make([][]*rerank.Data, 0, len(results)*2)
		for _, tr := range results {
			if len(tr.bm25List) > 0 {
				channels = append(channels, tr.bm25List)
			}
			if len(tr.vecList) > 0 {
				channels = append(channels, tr.vecList)
			}
		}
		if len(channels) > 0 {
			tn := poolN
			resp, err := rrf.NewRRFReranker(60).Rerank(ctx, &rerank.Request{Data: channels, TopN: &tn})
			if err != nil {
				return nil, errorx.New(errno.ErrKnowledgeRetrieveExecFailCode, errorx.KV("msg", err.Error()))
			}
			pool = resp.SortedData
		}
	}
	if len(pool) > int(poolN) {
		pool = pool[:int(poolN)]
	}
	if len(pool) == 0 {
		return []*rerank.Data{}, nil
	}
	ranked, err := k.runCrossEncoder(ctx, n.Query, pool, int64(topK))
	if err != nil {
		return nil, err
	}
	out := make([]*rerank.Data, 0, len(ranked))
	for _, d := range ranked {
		if n.MinScore > 0 && d.Score < n.MinScore {
			continue
		}
		out = append(out, d)
	}
	if len(out) > topK {
		out = out[:topK]
	}
	return out, nil
}

func appendUniqueRerankData(dst []*rerank.Data, in []*rerank.Data) []*rerank.Data {
	seen := make(map[string]bool, len(dst))
	for _, d := range dst {
		if d != nil && d.Document != nil {
			seen[d.Document.ID] = true
		}
	}
	for _, d := range in {
		if d == nil || d.Document == nil || seen[d.Document.ID] {
			continue
		}
		seen[d.Document.ID] = true
		dst = append(dst, d)
	}
	return dst
}

func (k *knowledgeSVC) runCrossEncoder(ctx context.Context, query string, pool []*rerank.Data, topK int64) ([]*rerank.Data, error) {
	var ce rerank.Reranker
	if rrCfg, rErr := bizconf.Knowledge().GetCrossEncoderRerankConfig(ctx); rErr == nil && rrCfg != nil &&
		rrCfg.Enabled && strings.TrimSpace(rrCfg.BaseURL) != "" {
		ce = rerankhttp.NewCrossEncoderReranker(rrCfg.BaseURL, rrCfg.Model, rrCfg.APIKey)
	} else {
		globalConf, gErr := bizconf.Knowledge().GetKnowledgeConfig(ctx)
		if gErr == nil && globalConf != nil && globalConf.RerankConfig != nil &&
			globalConf.RerankConfig.Type == config.RerankType_VikingDB && globalConf.RerankConfig.VikingdbConfig != nil &&
			globalConf.RerankConfig.VikingdbConfig.Ak != "" && globalConf.RerankConfig.VikingdbConfig.Sk != "" {
			vc := *globalConf.RerankConfig.VikingdbConfig
			ce = vikingdb.NewReranker(&vc)
		}
	}
	if ce == nil {
		return nil, errorx.New(errno.ErrKnowledgeRetrieveExecFailCode, errorx.KV("msg", "rerank model is not configured"))
	}
	// 重排输入文本用 Document.Content（通道组装时放入的 index_text）；保留 MetaData 原始 content。
	rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	type rrOut struct {
		resp *rerank.Response
		err  error
	}
	ch := make(chan rrOut, 1)
	go func() {
		resp, err := ce.Rerank(rctx, &rerank.Request{Query: query, Data: [][]*rerank.Data{pool}, TopN: &topK})
		ch <- rrOut{resp: resp, err: err}
	}()
	select {
	case <-rctx.Done():
		return nil, errorx.New(errno.ErrKnowledgeRetrieveExecFailCode, errorx.KV("msg", "cross-encoder rerank timeout: "+rctx.Err().Error()))
	case out := <-ch:
		if out.err != nil {
			return nil, errorx.New(errno.ErrKnowledgeRetrieveExecFailCode, errorx.KV("msg", out.err.Error()))
		}
		if out.resp == nil {
			return []*rerank.Data{}, nil
		}
		return out.resp.SortedData, nil
	}
}

// packResults 把内部有序候选转换为自包含 RetrieveSlice（2 参签名；不在此处做 DB 查询，全部来自 MetaData）。
func (k *knowledgeSVC) packResults(ctx context.Context, items []*rerank.Data) []*knowledgeModel.RetrieveSlice {
	outPtr := make([]*knowledgeModel.RetrieveSlice, 0, len(items))
	for _, d := range items {
		if d == nil || d.Document == nil {
			continue
		}
		m := d.Document.MetaData
		sliceID := metaInt64(m, "slice_id")
		kbID := metaInt64(m, "knowledge_id")
		docID := metaInt64(m, "document_id")
		docName, _ := m["document_name"].(string)
		content, _ := m["content"].(string)
		if content == "" {
			content = d.Document.Content
		}
		ctxContent, _ := m["context_content"].(string)
		if ctxContent == "" {
			ctxContent = content
		}
		charCount := metaInt64(m, "char_count")
		if charCount == 0 {
			charCount = int64(utf8.RuneCountInString(content))
		}
		seq := metaInt64(m, "sequence")
		relID := metaInt64(m, "release_id")
		version, _ := m["version"].(string)
		manifest, _ := m["manifest_hash"].(string)
		blockType, _ := m["block_type"].(string)
		if blockType == "" {
			blockType = "text"
		}
		contentHash, _ := m["content_hash"].(string)

		signedContent := k.replaceImageKeysWithSignedURL(ctx, content)
		signedCtx := k.replaceImageKeysWithSignedURL(ctx, ctxContent)
		t := signedContent
		sl := &knowledgeModel.Slice{
			Info: knowledgeModel.Info{
				ID:   sliceID,
				Name: docName,
			},
			KnowledgeID:    kbID,
			DocumentID:     docID,
			DocumentName:   docName,
			CharCount:      charCount,
			Sequence:       seq,
			SliceStatus:    knowledgeModel.SliceStatusFinishStore,
			RawContent:     []*knowledgeModel.SliceContent{{Type: knowledgeModel.SliceContentTypeText, Text: &t}},
			ContextContent: signedCtx,
			ContentHash:    contentHash,
			ReleaseVersion: version,
			ReleaseID:      relID,
			ManifestHash:   manifest,
			EmbeddingReady: true,
			Extra: map[string]string{
				"block_type":   blockType,
				"content_hash": contentHash,
			},
		}
		outPtr = append(outPtr, &knowledgeModel.RetrieveSlice{
			Slice:          sl,
			Content:        signedContent,
			ContextContent: signedCtx,
			Score:          d.Score,
		})
	}
	return outPtr
}

var imgTagWithKeyRe = regexp.MustCompile(`<img[^>]*data-tos-key="([^"]+)"[^>]*>`)
var imgSrcAttrRe = regexp.MustCompile(`src="[^"]*"`)

// replaceImageKeysWithSignedURL 用 3600s 预签名 URL 替换 <img> 标签的 src，保留 data-tos-key 不变。
// 存储态内容永不改写；预签名 URL 为易失传输字段。
func (k *knowledgeSVC) replaceImageKeysWithSignedURL(ctx context.Context, text string) string {
	if text == "" || !strings.Contains(text, "data-tos-key=") {
		return text
	}
	return replaceImageKeysWithSigner(ctx, text, func(c context.Context, key string) (string, error) {
		return k.storage.GetObjectUrl(c, key, storage.WithExpire(3600))
	})
}

func replaceImageKeysWithSigner(ctx context.Context, text string, sign func(context.Context, string) (string, error)) string {
	matches := imgTagWithKeyRe.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return text
	}
	urlCache := make(map[string]string)
	var sb strings.Builder
	last := 0
	for _, m := range matches {
		tagStart, tagEnd := m[0], m[1]
		key := text[m[2]:m[3]]
		sb.WriteString(text[last:tagStart])
		signed, ok := urlCache[key]
		if !ok {
			u, err := sign(ctx, key)
			if err != nil || u == "" {
				logs.CtxWarnf(ctx, "[packResults] presign image failed key=%s err=%v", key, err)
				sb.WriteString(text[tagStart:tagEnd])
				last = tagEnd
				continue
			}
			signed = u
			urlCache[key] = u
		}
		tag := text[tagStart:tagEnd]
		if imgSrcAttrRe.MatchString(tag) {
			tag = imgSrcAttrRe.ReplaceAllLiteralString(tag, `src="`+signed+`"`)
		} else {
			tag = strings.TrimSuffix(tag, ">") + ` src="` + signed + `">`
		}
		sb.WriteString(tag)
		last = tagEnd
	}
	sb.WriteString(text[last:])
	return sb.String()
}

// ---------------- 6.6 命中统计异步批量累加 ----------------

type hitStatItem struct {
	ReleaseID   int64
	KnowledgeID int64
	SliceID     int64
}

func (k *knowledgeSVC) recordHitsAsync(slices []*knowledgeModel.RetrieveSlice) {
	if k == nil || len(slices) == 0 || k.hitCh == nil {
		return
	}
	for _, rs := range slices {
		if rs == nil || rs.Slice == nil || rs.Slice.ID <= 0 {
			continue
		}
		it := hitStatItem{ReleaseID: rs.Slice.ReleaseID, KnowledgeID: rs.Slice.KnowledgeID, SliceID: rs.Slice.ID}
		select {
		case k.hitCh <- it:
		default:
			// channel 满（容量 10000）丢弃并累加丢弃计数，绝不阻塞检索主链路。
			atomic.AddInt64(&k.hitDropCount, 1)
		}
	}
}

func (k *knowledgeSVC) runHitStatLoop(ctx context.Context) {
	buf := make([]hitStatItem, 0, 200)
	flush := func() {
		if len(buf) == 0 || k.db == nil {
			return
		}
		agg := make(map[[3]int64]int64, len(buf))
		for _, it := range buf {
			agg[[3]int64{it.ReleaseID, it.KnowledgeID, it.SliceID}]++
		}
		relIDs := make([]int64, 0, len(agg))
		kbIDs := make([]int64, 0, len(agg))
		slIDs := make([]int64, 0, len(agg))
		hits := make([]int64, 0, len(agg))
		nows := make([]int64, 0, len(agg))
		now := time.Now().UnixMilli()
		for key, cnt := range agg {
			relIDs = append(relIDs, key[0])
			kbIDs = append(kbIDs, key[1])
			slIDs = append(slIDs, key[2])
			hits = append(hits, cnt)
			nows = append(nows, now)
		}
		sqlText := `INSERT INTO knowledge_slice_hit_stat (release_id, knowledge_id, slice_id, hit, updated_at)
SELECT v.release_id, v.knowledge_id, v.slice_id, v.hit, v.updated_at
FROM unnest($1::bigint[], $2::bigint[], $3::bigint[], $4::bigint[], $5::bigint[]) AS v(release_id, knowledge_id, slice_id, hit, updated_at)
ON CONFLICT (release_id, slice_id) DO UPDATE
SET hit = knowledge_slice_hit_stat.hit + EXCLUDED.hit, updated_at = EXCLUDED.updated_at`
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := k.db.WithContext(cctx).Exec(sqlText, relIDs, kbIDs, slIDs, hits, nows).Error
		cancel()
		if err != nil {
			logs.CtxWarnf(ctx, "[hit-stat] batch upsert failed: %v", err)
		}
		buf = buf[:0]
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			flush()
			return
		case it := <-k.hitCh:
			buf = append(buf, it)
			if len(buf) >= 200 {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}
