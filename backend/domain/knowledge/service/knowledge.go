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
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bytedance/sonic"
	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	knowledgeModel "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	"github.com/newcoze/newcoze/backend/domain/knowledge/entity"
	"github.com/newcoze/newcoze/backend/domain/knowledge/internal/consts"
	"github.com/newcoze/newcoze/backend/domain/knowledge/internal/dal/model"
	"github.com/newcoze/newcoze/backend/domain/knowledge/internal/events"
	"github.com/newcoze/newcoze/backend/domain/knowledge/repository"
	"github.com/newcoze/newcoze/backend/infra/cache"
	"github.com/newcoze/newcoze/backend/infra/document/messages2query"
	"github.com/newcoze/newcoze/backend/infra/document/parser"
	"github.com/newcoze/newcoze/backend/infra/document/progressbar"
	"github.com/newcoze/newcoze/backend/infra/document/rerank"
	"github.com/newcoze/newcoze/backend/infra/document/searchstore"
	"github.com/newcoze/newcoze/backend/infra/eventbus"
	"github.com/newcoze/newcoze/backend/infra/extknowledge"
	"github.com/newcoze/newcoze/backend/infra/idgen"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
	"github.com/newcoze/newcoze/backend/types/errno"
)

const (
	KnowledgeStatusEnabled  = 1
	KnowledgeStatusDisabled = 3
	defaultGateConfigJSON   = `{"mode":"block","top_k":10,"max_hit_rate_drop":0.05,"max_mrr_drop":0.05}`
	expireTime              = 21600
	cacheTime               = 7200
)

var allowedKnowledgeExts = map[string]bool{
	"pdf": true, "docx": true, "md": true, "txt": true, "xlsx": true, "csv": true,
}

func normalizeKnowledgeExt(ext string) string {
	e := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(ext, ".")))
	if e == "markdown" {
		return "md"
	}
	return e
}

type knowledgeSVC struct {
	db            *gorm.DB
	knowledgeRepo repository.KnowledgeRepo
	documentRepo  repository.KnowledgeDocumentRepo
	reviewRepo    repository.KnowledgeDocumentReviewRepo

	idgen                 idgen.IDGenerator
	producer              eventbus.Producer
	searchStoreManagersMu sync.RWMutex
	searchStoreManagers   []searchstore.Manager
	parseManager          parser.Manager
	rewriter              messages2query.MessagesToQuery
	reranker              rerank.Reranker
	storage               storage.Storage
	cacheCli              cache.Cmdable
	enableCompactTable    bool

	builder      *ReleaseBuilder
	embCache     *embedderLRU
	extClient    *extknowledge.Client
	hitCh        chan hitStatItem
	hitDropCount int64
}

type KnowledgeSVCConfig struct {
	DB                  *gorm.DB
	IDGen               idgen.IDGenerator
	Producer            eventbus.Producer
	SearchStoreManagers []searchstore.Manager
	ParseManager        parser.Manager
	Storage             storage.Storage
	Rewriter            messages2query.MessagesToQuery
	Reranker            rerank.Reranker
	EnableCompactTable  *bool
	CacheCli            cache.Cmdable
}

func NewKnowledgeSVC(config *KnowledgeSVCConfig) (Knowledge, eventbus.ConsumerHandler) {
	svc := &knowledgeSVC{
		db:                  config.DB,
		knowledgeRepo:       repository.NewKnowledgeDAO(config.DB),
		documentRepo:        repository.NewKnowledgeDocumentDAO(config.DB),
		reviewRepo:          repository.NewKnowledgeDocumentReviewDAO(config.DB),
		idgen:               config.IDGen,
		producer:            config.Producer,
		searchStoreManagers: config.SearchStoreManagers,
		parseManager:        config.ParseManager,
		storage:             config.Storage,
		reranker:            config.Reranker,
		rewriter:            config.Rewriter,
		cacheCli:            config.CacheCli,
		enableCompactTable:  ptr.FromOrDefault(config.EnableCompactTable, true),
		embCache:            newEmbedderLRU(64),
		extClient:           extknowledge.NewClient(),
		hitCh:               make(chan hitStatItem, 10000),
	}
	svc.builder = NewReleaseBuilder(svc)
	if config.DB != nil {
		ensureExternalKnowledgeSchema(config.DB)
		go svc.builder.StartScanner(context.Background())
		go svc.runHitStatLoop(context.Background())
	}
	return svc, svc
}

func ensureExternalKnowledgeSchema(db *gorm.DB) {
	if db == nil {
		return
	}
	stmts := []string{
		`ALTER TABLE "knowledge" ADD COLUMN IF NOT EXISTS "source_type" SMALLINT DEFAULT 0 NOT NULL`,
		`ALTER TABLE "knowledge" ADD COLUMN IF NOT EXISTS "external_config" JSONB DEFAULT '{}'::jsonb NOT NULL`,
		`ALTER TABLE "knowledge" ADD COLUMN IF NOT EXISTS "external_api_key_ciphertext" TEXT DEFAULT '' NOT NULL`,
	}
	for _, s := range stmts {
		if err := db.Exec(s).Error; err != nil {
			logs.Warnf("[knowledge] ensure external schema failed (%s): %v", s, err)
		}
	}
}

func isUniqueViolationErr(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "23505") || strings.Contains(err.Error(), "uk_knowledge_"))
}

func (k *knowledgeSVC) CreateKnowledge(ctx context.Context, request *CreateKnowledgeRequest) (*CreateKnowledgeResponse, error) {
	if request == nil || strings.TrimSpace(request.Name) == "" {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "knowledge name is empty"))
	}
	if len([]rune(request.Name)) > 150 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "knowledge name length must be <= 150"))
	}
	if request.SpaceID <= 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "space_id is required"))
	}
	isExternal := request.SourceType == knowledgeModel.KnowledgeSourceTypeExternal
	chunkStrategy := "{}"
	var embProfileID int64
	externalConfigJSON := "{}"
	externalAPIKeyCiphertext := ""

	if isExternal {
		if request.ExternalConfig == nil {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "external_config is required for external knowledge"))
		}
		cfgCopy := *request.ExternalConfig
		if err := extknowledge.NormalizeAndValidate(&cfgCopy, true); err != nil {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", err.Error()))
		}
		cfgStr, mErr := sonic.MarshalString(cfgCopy)
		if mErr != nil {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", mErr.Error()))
		}
		externalConfigJSON = cfgStr
		if trimmedKey := strings.TrimSpace(request.ExternalAPIKey); trimmedKey != "" {
			enc, encErr := secretbox.Encrypt(trimmedKey)
			if encErr != nil {
				return nil, errorx.New(errno.ErrKnowledgeSystemCode, errorx.KV("msg", "encrypt external api key failed: "+encErr.Error()))
			}
			externalAPIKeyCiphertext = enc
		}
	} else {
		chunkStrategy = strings.TrimSpace(request.ChunkStrategy)
		if chunkStrategy == "" {
			chunkStrategy = "{}"
		}
		var rawCS map[string]any
		if err := sonic.UnmarshalString(chunkStrategy, &rawCS); err != nil {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "chunk_strategy must be a JSON object"))
		}
		embProfileID = request.EmbeddingProfileID
		if embProfileID == 0 {
			if err := k.db.WithContext(ctx).Raw("SELECT id FROM knowledge_embedding_profile WHERE is_default = true ORDER BY id ASC LIMIT 1").Scan(&embProfileID).Error; err != nil {
				return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
		}
		if embProfileID == 0 {
			return nil, errorx.New(errno.ErrKnowledgeEmbeddingProfileNotFoundCode, errorx.KV("msg", "no default embedding profile configured; save one via embedding_profile/save first"))
		}
		var profExists int64
		if err := k.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM knowledge_embedding_profile WHERE id = ?", embProfileID).Scan(&profExists).Error; err != nil {
			return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if profExists == 0 {
			return nil, errorx.New(errno.ErrKnowledgeEmbeddingProfileNotFoundCode, errorx.KV("msg", "embedding profile not found"))
		}
	}
	id, err := k.idgen.GenID(ctx)
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeIDGenCode, errorx.KV("msg", err.Error()))
	}
	now := time.Now().UnixMilli()
	sourceType := knowledgeModel.KnowledgeSourceTypeInternal
	if isExternal {
		sourceType = knowledgeModel.KnowledgeSourceTypeExternal
	}
	if err := k.db.WithContext(ctx).Create(&model.Knowledge{
		ID:                       id,
		Name:                     strings.TrimSpace(request.Name),
		CreatorID:                request.CreatorID,
		SpaceID:                  request.SpaceID,
		CreatedAt:                now,
		UpdatedAt:                now,
		Status:                   KnowledgeStatusEnabled,
		Description:              request.Description,
		IconURI:                  request.IconUri,
		EmbeddingProfileID:       embProfileID,
		ChunkStrategy:            chunkStrategy,
		GateConfig:               defaultGateConfigJSON,
		SourceType:               sourceType,
		ExternalConfig:           externalConfigJSON,
		ExternalAPIKeyCiphertext: externalAPIKeyCiphertext,
	}).Error; err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	return &CreateKnowledgeResponse{KnowledgeID: id, CreatedAtMs: now}, nil
}

func (k *knowledgeSVC) UpdateKnowledge(ctx context.Context, request *UpdateKnowledgeRequest) error {
	if request == nil || request.KnowledgeID <= 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "knowledge id is invalid"))
	}
	if request.Name != nil && strings.TrimSpace(*request.Name) == "" {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "knowledge name is empty"))
	}
	now := time.Now().UnixMilli()
	err := k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row struct {
			ID     int64 `gorm:"column:id"`
			Status int32 `gorm:"column:status"`
		}
		r := tx.Raw("SELECT id, status FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR UPDATE", request.KnowledgeID).Scan(&row)
		if r.Error != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", r.Error.Error()))
		}
		if r.RowsAffected == 0 {
			return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "knowledge not found"))
		}
		if request.Status != nil {
			st := int32(*request.Status)
			if st != KnowledgeStatusEnabled && st != KnowledgeStatusDisabled {
				return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "knowledge status can only be 1 or 3"))
			}
		}
		updates := map[string]any{"updated_at": now}
		if request.Name != nil {
			updates["name"] = strings.TrimSpace(*request.Name)
		}
		if request.IconUri != nil {
			updates["icon_uri"] = *request.IconUri
		}
		if request.Description != nil {
			updates["description"] = *request.Description
		}
		if request.Status != nil {
			updates["status"] = int32(*request.Status)
		}
		if request.GateConfig != nil {
			gc := strings.TrimSpace(*request.GateConfig)
			if gc == "" || !strings.HasPrefix(gc, "{") {
				return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "gate_config must be JSON object"))
			}
			updates["gate_config"] = gorm.Expr("CAST(? AS jsonb)", gc)
		}
		if request.ExternalConfig != nil {
			cfgCopy := *request.ExternalConfig
			if err := extknowledge.NormalizeAndValidate(&cfgCopy, true); err != nil {
				return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", err.Error()))
			}
			cfgStr, mErr := sonic.MarshalString(cfgCopy)
			if mErr != nil {
				return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", mErr.Error()))
			}
			updates["external_config"] = gorm.Expr("CAST(? AS jsonb)", cfgStr)
		}
		if request.ExternalAPIKey != nil && !secretbox.IsMaskedOrEmpty(*request.ExternalAPIKey) {
			enc, encErr := secretbox.Encrypt(strings.TrimSpace(*request.ExternalAPIKey))
			if encErr != nil {
				return errorx.New(errno.ErrKnowledgeSystemCode, errorx.KV("msg", "encrypt external api key failed: "+encErr.Error()))
			}
			updates["external_api_key_ciphertext"] = enc
		}
		return tx.Model(&model.Knowledge{}).Where("id = ?", request.KnowledgeID).Updates(updates).Error
	})
	if err != nil {
		return err
	}
	return nil
}

func (k *knowledgeSVC) DeleteKnowledge(ctx context.Context, request *DeleteKnowledgeRequest) error {
	if request == nil || request.KnowledgeID <= 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "knowledge_id is required"))
	}
	kbID := request.KnowledgeID
	docURIs := make([]string, 0)
	err := k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		r := tx.Exec("SELECT id FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR UPDATE", kbID)
		if r.Error != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", r.Error.Error()))
		}
		// 校验 KB 存在
		var kbCnt int64
		if err := tx.Raw("SELECT COUNT(*) FROM knowledge WHERE id = ? AND deleted_at IS NULL", kbID).Scan(&kbCnt).Error; err != nil || kbCnt == 0 {
			return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "knowledge not found"))
		}
		deps := make([]struct {
			WorkflowID int64  `gorm:"column:workflow_id"`
			Version    string `gorm:"column:version"`
		}, 0)
		if err := tx.Raw(`SELECT workflow_id, version FROM workflow_version_dependency
			WHERE resource_type = 1 AND resource_id = ? AND deleted_at IS NULL LIMIT 20`, kbID).Scan(&deps).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if len(deps) > 0 {
			parts := make([]string, 0, len(deps))
			for _, d := range deps {
				parts = append(parts, fmt.Sprintf("%d:%s", d.WorkflowID, d.Version))
			}
			return errorx.New(errno.ErrKnowledgeInUseCode, errorx.KV("msg", strings.Join(parts, ", ")))
		}
		relIDs := make([]int64, 0)
		if err := tx.Raw("SELECT id FROM knowledge_release WHERE knowledge_id = ?", kbID).Scan(&relIDs).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		for _, rid := range relIDs {
			part, perr := PartitionName(rid)
			if perr != nil {
				return perr
			}
			if err := tx.Exec("DROP TABLE IF EXISTS " + part).Error; err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
		}
		uris := make([]string, 0)
		if err := tx.Raw("SELECT COALESCE(uri, '') FROM knowledge_document WHERE knowledge_id = ? AND uri <> ''", kbID).Scan(&uris).Error; err == nil {
			docURIs = append(docURIs, uris...)
		}
		for _, stmt := range []string{
			"DELETE FROM knowledge_draft_slice WHERE knowledge_id = ?",
			"DELETE FROM knowledge_document_review WHERE knowledge_id = ?",
			"DELETE FROM knowledge_release_eval_case WHERE knowledge_id = ?",
			"DELETE FROM knowledge_slice_hit_stat WHERE knowledge_id = ?",
			"DELETE FROM knowledge_release WHERE knowledge_id = ?",
		} {
			if err := tx.Exec(stmt, kbID).Error; err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
		}
		if err := tx.Exec("UPDATE knowledge_document SET deleted_at = NOW() WHERE knowledge_id = ? AND deleted_at IS NULL", kbID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if err := tx.Exec("UPDATE knowledge SET deleted_at = NOW(), updated_at = ? WHERE id = ?", time.Now().UnixMilli(), kbID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		return nil
	})
	if err != nil {
		return err
	}
	// 只异步删除本库文档原文件 URI（独占对象）；BIZ_KNOWLEDGE/ 下图片对象绝不按前缀或猜测 key 物理删除。
	go func(uris []string) {
		cctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		for _, u := range uris {
			if u == "" || strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
				continue
			}
			if derr := k.storage.DeleteObject(cctx, u); derr != nil {
				logs.CtxWarnf(cctx, "[DeleteKnowledge] async delete doc object failed key=%s err=%v", u, derr)
			}
		}
	}(append([]string(nil), docURIs...))
	return nil
}

func (k *knowledgeSVC) ListKnowledge(ctx context.Context, request *ListKnowledgeRequest) (*ListKnowledgeResponse, error) {
	if request == nil || (len(request.IDs) == 0 && ptr.From(request.SpaceID) <= 0) {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "space_id is required when knowledge ids are empty"))
	}
	opts := &entity.WhereKnowledgeOption{
		KnowledgeIDs: request.IDs,
		SpaceID:      request.SpaceID,
		Name:         request.Name,
		Status:       request.Status,
		UserID:       request.UserID,
		Query:        request.Query,
		Page:         request.Page,
		PageSize:     request.PageSize,
		Order:        convertOrder(request.Order),
		OrderType:    convertOrderType(request.OrderType),
	}
	pos, total, err := k.knowledgeRepo.FindKnowledgeByCondition(ctx, opts)
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	knList := make([]*knowledgeModel.Knowledge, 0, len(pos))
	for i := range pos {
		if pos[i] == nil {
			continue
		}
		kn, err := k.fromModelKnowledge(ctx, pos[i])
		if err != nil {
			return nil, err
		}
		knList = append(knList, kn)
	}
	return &ListKnowledgeResponse{KnowledgeList: knList, Total: total}, nil
}

func (k *knowledgeSVC) GetKnowledgeByID(ctx context.Context, request *GetKnowledgeByIDRequest) (*GetKnowledgeByIDResponse, error) {
	if request == nil || request.KnowledgeID <= 0 {
		return &GetKnowledgeByIDResponse{}, nil
	}
	m, err := k.knowledgeRepo.GetByID(ctx, request.KnowledgeID)
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	if m == nil || m.DeletedAt.Valid {
		return &GetKnowledgeByIDResponse{}, nil
	}
	kn, err := k.fromModelKnowledge(ctx, m)
	if err != nil {
		return nil, err
	}
	return &GetKnowledgeByIDResponse{Knowledge: kn}, nil
}

func (k *knowledgeSVC) MGetKnowledgeByID(ctx context.Context, request *MGetKnowledgeByIDRequest) (*MGetKnowledgeByIDResponse, error) {
	if request == nil || len(request.KnowledgeIDs) == 0 {
		return &MGetKnowledgeByIDResponse{Knowledge: []*knowledgeModel.Knowledge{}}, nil
	}
	models, err := k.knowledgeRepo.MGetByID(ctx, request.KnowledgeIDs)
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	out := make([]*knowledgeModel.Knowledge, 0, len(models))
	for _, m := range models {
		if m == nil || m.DeletedAt.Valid {
			continue
		}
		kn, err := k.fromModelKnowledge(ctx, m)
		if err != nil {
			return nil, err
		}
		out = append(out, kn)
	}
	return &MGetKnowledgeByIDResponse{Knowledge: out}, nil
}

func (k *knowledgeSVC) fromModelKnowledge(ctx context.Context, kn *model.Knowledge) (*knowledgeModel.Knowledge, error) {
	if kn == nil {
		return nil, nil
	}
	var hit int64
	_ = k.db.WithContext(ctx).Raw("SELECT COALESCE(SUM(hit), 0) FROM knowledge_slice_hit_stat WHERE knowledge_id = ?", kn.ID).Scan(&hit).Error
	out := &knowledgeModel.Knowledge{
		Info: knowledgeModel.Info{
			ID:          kn.ID,
			Name:        kn.Name,
			Description: kn.Description,
			IconURI:     kn.IconURI,
			CreatorID:   kn.CreatorID,
			SpaceID:     kn.SpaceID,
			CreatedAtMs: kn.CreatedAt,
			UpdatedAtMs: kn.UpdatedAt,
		},
		SliceHit:           hit,
		Status:             knowledgeModel.KnowledgeStatus(kn.Status),
		EmbeddingProfileID: kn.EmbeddingProfileID,
		DraftRev:           kn.DraftRev,
		LatestReleaseID:    kn.LatestReleaseID,
		GateConfig:         kn.GateConfig,
		SourceType:         kn.SourceType,
		ExternalConfig:     kn.ExternalConfig,
	}
	if kn.ExternalAPIKeyCiphertext != "" {
		out.HasExternalAPIKey = true
		if dec, decErr := secretbox.Decrypt(kn.ExternalAPIKeyCiphertext); decErr == nil {
			out.ExternalAPIKeyMasked = secretbox.MaskSecret(dec)
		} else {
			out.ExternalAPIKeyMasked = "********"
		}
	}
	if kn.IconURI != "" {
		objURL, err := k.storage.GetObjectUrl(ctx, kn.IconURI)
		if err != nil {
			logs.CtxWarnf(ctx, "fromModelKnowledge get icon url failed, err=%v", err)
		} else {
			out.IconURL = objURL
		}
	}
	return out, nil
}

func (k *knowledgeSVC) fromModelDocument(ctx context.Context, doc *model.KnowledgeDocument) (*entity.Document, error) {
	if doc == nil {
		return nil, nil
	}
	out := &entity.Document{
		Info: knowledgeModel.Info{
			ID:          doc.ID,
			Name:        doc.Name,
			CreatorID:   doc.CreatorID,
			SpaceID:     doc.SpaceID,
			CreatedAtMs: doc.CreatedAt,
			UpdatedAtMs: doc.UpdatedAt,
		},
		KnowledgeID:     doc.KnowledgeID,
		URI:             doc.URI,
		Size:            doc.Size,
		SliceCount:      doc.SliceCount,
		CharCount:       doc.CharCount,
		FileExtension:   parser.FileExtension(doc.FileExtension),
		Source:          entity.DocumentSource(doc.SourceType),
		Status:          entity.DocumentStatus(doc.Status),
		DraftRev:        doc.DraftRev,
		IndexedDraftRev: doc.IndexedDraftRev,
	}
	if doc.ParseRule != nil {
		out.ParsingStrategy = doc.ParseRule.ParsingStrategy
		out.ChunkingStrategy = doc.ParseRule.ChunkingStrategy
	}
	if doc.FailReason != "" {
		out.StatusMsg = doc.FailReason
	}
	if doc.URI != "" {
		objURL, err := k.storage.GetObjectUrl(ctx, doc.URI)
		if err == nil {
			out.URL = objURL
		} else {
			logs.CtxWarnf(ctx, "fromModelDocument get object url failed, err=%v", err)
		}
	}
	return out, nil
}

func (k *knowledgeSVC) MGetDocument(ctx context.Context, request *MGetDocumentRequest) (*MGetDocumentResponse, error) {
	if request == nil || len(request.DocumentIDs) == 0 {
		return &MGetDocumentResponse{Documents: []*entity.Document{}}, nil
	}
	docs, err := k.documentRepo.MGetByID(ctx, request.DocumentIDs)
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	out := make([]*entity.Document, 0, len(docs))
	for _, d := range docs {
		if d == nil || d.DeletedAt.Valid {
			continue
		}
		e, err := k.fromModelDocument(ctx, d)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return &MGetDocumentResponse{Documents: out}, nil
}

func (k *knowledgeSVC) CreateDocument(ctx context.Context, request *CreateDocumentRequest) (*CreateDocumentResponse, error) {
	if request == nil || len(request.Documents) == 0 || len(request.Documents) > 50 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "documents count must be in 1..50"))
	}
	kbID := request.Documents[0].KnowledgeID
	creatorID := request.Documents[0].CreatorID
	spaceID := request.Documents[0].SpaceID
	if uid := ctxutil.GetUIDFromCtx(ctx); uid != nil && creatorID <= 0 {
		creatorID = *uid
	}
	ids, err := k.genMultiIDs(ctx, len(request.Documents))
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeIDGenCode, errorx.KV("msg", err.Error()))
	}
	type preparedDoc struct {
		entity *entity.Document
		model  *model.KnowledgeDocument
	}
	prepared := make([]preparedDoc, len(request.Documents))
	for i, d := range request.Documents {
		if d == nil || d.KnowledgeID != kbID || kbID <= 0 {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "all documents in one request must belong to the same dataset"))
		}
		ext := normalizeKnowledgeExt(string(d.FileExtension))
		if ext == "" {
			ext = normalizeKnowledgeExt(GetExtFromName(d.Name))
		}
		if !allowedKnowledgeExts[ext] {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "unsupported file extension: "+ext))
		}
		name := strings.TrimSpace(d.Name)
		if name == "" {
			name = fmt.Sprintf("doc_%d.%s", i+1, ext)
		}
		now := time.Now().UnixMilli()
		uri := strings.TrimSpace(d.URI)
		size := d.Size
		if uri == "" {
			b := []byte(d.RawContent)
			if len(b) == 0 {
				return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "empty inline document content"))
			}
			if len(b) > 50*1024*1024 {
				return nil, errorx.New(errno.ErrKnowledgeDocOversizeCode, errorx.KV("msg", "document exceeds 50 MiB limit"))
			}
			size = int64(len(b))
			uri = fmt.Sprintf("BIZ_KNOWLEDGE_DOC/%d.%s", ids[i], ext)
			ct := "application/octet-stream"
			if ext == "txt" || ext == "md" || ext == "csv" {
				ct = "text/plain; charset=utf-8"
			}
			if perr := k.storage.PutObject(ctx, uri, b, storage.WithContentType(ct)); perr != nil {
				return nil, errorx.New(errno.ErrKnowledgePutObjectFailCode, errorx.KV("msg", perr.Error()))
			}
		} else if strings.HasPrefix(uri, "http://") || strings.HasPrefix(uri, "https://") {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "tos_uri must be an uploaded object key, not an external URL"))
		} else if size <= 0 && k.storage != nil {
			if fi, headErr := k.storage.HeadObject(ctx, uri); headErr == nil && fi != nil {
				size = fi.Size
			} else {
				logs.CtxWarnf(ctx, "head document object %s failed: %v", uri, headErr)
			}
		}
		cs, cerr := normalizeKnowledgeChunking(d.ChunkingStrategy)
		if cerr != nil {
			return nil, cerr
		}
		ps := d.ParsingStrategy
		if ps == nil {
			ps = &entity.ParsingStrategy{ExtractTable: true, HeaderLine: 0, DataStartLine: 1}
		}
		docEntity := &entity.Document{
			KnowledgeID:      kbID,
			URI:              uri,
			Size:             size,
			FileExtension:    parser.FileExtension(ext),
			Source:           d.Source,
			Status:           entity.DocumentStatusChunking,
			ParsingStrategy:  ps,
			ChunkingStrategy: cs,
		}
		docEntity.ID = ids[i]
		docEntity.Name = name
		docEntity.CreatorID = creatorID
		docEntity.SpaceID = spaceID
		docEntity.CreatedAtMs = now
		docEntity.UpdatedAtMs = now
		prepared[i] = preparedDoc{
			entity: docEntity,
			model: &model.KnowledgeDocument{
				ID:            ids[i],
				KnowledgeID:   kbID,
				Name:          name,
				FileExtension: ext,
				DocumentType:  0,
				URI:           uri,
				Size:          size,
				SliceCount:    0,
				CharCount:     0,
				CreatorID:     creatorID,
				SpaceID:       spaceID,
				CreatedAt:     now,
				UpdatedAt:     now,
				SourceType:    int32(d.Source),
				Status:        int32(entity.DocumentStatusChunking),
				ParseRule:     &model.DocumentParseRule{ParsingStrategy: ps, ChunkingStrategy: cs},
			},
		}
	}
	err = k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var kbRow struct {
			Status             int32 `gorm:"column:status"`
			DraftRev           int64 `gorm:"column:draft_rev"`
			EmbeddingProfileID int64 `gorm:"column:embedding_profile_id"`
		}
		r := tx.Raw("SELECT status, draft_rev, embedding_profile_id FROM knowledge WHERE id = ? AND deleted_at IS NULL FOR UPDATE", kbID).Scan(&kbRow)
		if r.Error != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", r.Error.Error()))
		}
		if r.RowsAffected == 0 {
			return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "knowledge not found"))
		}
		if kbRow.Status != KnowledgeStatusEnabled {
			return errorx.New(errno.ErrKnowledgeDisabledCode)
		}
		if kbRow.EmbeddingProfileID <= 0 {
			return errorx.New(errno.ErrKnowledgeEmbeddingProfileNotFoundCode, errorx.KV("msg", "knowledge has no embedding profile"))
		}
		now := time.Now().UnixMilli()
		newRev := kbRow.DraftRev + 1
		if err := tx.Exec("UPDATE knowledge SET draft_rev = ?, updated_at = ? WHERE id = ?", newRev, now, kbID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		for i := range prepared {
			pm := prepared[i].model
			pm.DraftRev = newRev
			pm.IndexedDraftRev = 0
			if err := tx.Create(pm).Error; err != nil {
				return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
			}
			prepared[i].entity.DraftRev = newRev
			if err := k.sendKnowledgeEventTx(ctx, tx, &KnowledgeOutboxEvent{
				EventType:       OutboxEventIndexDocument,
				KnowledgeID:     kbID,
				DocumentID:      pm.ID,
				TargetDraftRev:  newRev,
				TargetProfileID: kbRow.EmbeddingProfileID,
				OperatorID:      creatorID,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	docsOut := make([]*entity.Document, 0, len(prepared))
	for i := range prepared {
		docsOut = append(docsOut, prepared[i].entity)
	}
	return &CreateDocumentResponse{Documents: docsOut}, nil
}

func GetExtFromName(name string) string {
	ext := path.Ext(path.Base(name))
	return strings.TrimPrefix(ext, ".")
}

func (k *knowledgeSVC) UpdateDocument(ctx context.Context, request *UpdateDocumentRequest) error {
	if request == nil || request.DocumentID <= 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "document_id is required"))
	}
	if request.DocumentName == nil {
		return nil
	}
	name := strings.TrimSpace(*request.DocumentName)
	if name == "" || len([]rune(name)) > 128 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "document_name length must be 1..128 chars"))
	}
	now := time.Now().UnixMilli()
	return k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		info, err := lockKBAndDocumentTx(tx, request.DocumentID)
		if err != nil {
			return err
		}
		if err := tx.Exec("UPDATE knowledge_document SET name = ?, updated_at = ? WHERE id = ?", name, now, request.DocumentID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		// 重命名不改 doc.draft_rev / indexed_draft_rev、不失效向量；只推进 kb.draft_rev（document_name 计入 Release 行摘要）。
		return tx.Exec("UPDATE knowledge SET draft_rev = draft_rev + 1, updated_at = ? WHERE id = ?", now, info.KBID).Error
	})
}

func (k *knowledgeSVC) DeleteDocument(ctx context.Context, request *DeleteDocumentRequest) error {
	if request == nil || request.DocumentID <= 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "document_id is required"))
	}
	var docURI string
	err := k.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		info, err := lockKBAndDocumentTx(tx, request.DocumentID)
		if err != nil {
			return err
		}
		if err := tx.Raw("SELECT COALESCE(uri, '') FROM knowledge_document WHERE id = ?", request.DocumentID).Scan(&docURI).Error; err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		if err := tx.Exec(`DELETE FROM knowledge_slice_hit_stat WHERE release_id = 0 AND knowledge_id = ? AND slice_id IN
			(SELECT id FROM knowledge_draft_slice WHERE document_id = ?)`, info.KBID, request.DocumentID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if err := tx.Exec("DELETE FROM knowledge_draft_slice WHERE document_id = ?", request.DocumentID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		newRev := info.KBDraftRev + 1
		if err := tx.Exec("UPDATE knowledge SET draft_rev = ?, updated_at = ? WHERE id = ?", newRev, now, info.KBID).Error; err != nil {
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		return tx.Exec("UPDATE knowledge_document SET deleted_at = NOW(), draft_rev = ?, updated_at = ? WHERE id = ?", newRev, now, request.DocumentID).Error
	})
	if err != nil {
		return err
	}
	if docURI != "" && !strings.HasPrefix(docURI, "http://") && !strings.HasPrefix(docURI, "https://") {
		go func(u string) {
			cctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if derr := k.storage.DeleteObject(cctx, u); derr != nil {
				logs.CtxWarnf(cctx, "[DeleteDocument] delete object failed key=%s err=%v", u, derr)
			}
		}(docURI)
	}
	return nil
}

func (k *knowledgeSVC) getSearchStoreManagers() []searchstore.Manager {
	k.searchStoreManagersMu.RLock()
	defer k.searchStoreManagersMu.RUnlock()
	return k.searchStoreManagers
}

func (k *knowledgeSVC) SetSearchStoreManagers(managers []searchstore.Manager) {
	k.searchStoreManagersMu.Lock()
	defer k.searchStoreManagersMu.Unlock()
	k.searchStoreManagers = managers
}

func (k *knowledgeSVC) ListDocument(ctx context.Context, request *ListDocumentRequest) (response *ListDocumentResponse, err error) {
	if request == nil {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "request is empty"))
	}
	opts := entity.WhereDocumentOpt{
		StatusNotIn: []int32{int32(entity.DocumentStatusDeleted)},
	}
	if request.Limit != nil {
		opts.Limit = ptr.From(request.Limit)
	}
	if request.Offset != nil {
		opts.Offset = request.Offset
	}
	if request.Cursor != nil {
		opts.Cursor = request.Cursor
	}
	if len(request.DocumentIDs) > 0 {
		opts.IDs = request.DocumentIDs
	}
	if request.KnowledgeID != 0 {
		opts.KnowledgeIDs = []int64{request.KnowledgeID}
	}
	if request.Keyword != nil {
		opts.Name = request.Keyword
	}
	if request.SelectAll {
		opts.SelectAll = true
	}
	documents, total, err := k.documentRepo.FindDocumentByCondition(ctx, &opts)
	if err != nil {
		logs.CtxErrorf(ctx, "list document failed, err: %v", err)
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}

	resp := &ListDocumentResponse{
		Total: total,
	}
	if len(documents)+ptr.From(opts.Offset) < int(total) {
		resp.HasMore = true
		if len(documents) > 0 {
			nextCursor := strconv.FormatInt(documents[len(documents)-1].ID, 10)
			resp.NextCursor = &nextCursor
		}
	}
	resp.Documents = []*entity.Document{}
	for i := range documents {
		docItem, err := k.fromModelDocument(ctx, documents[i])
		if err != nil {
			return nil, err
		}
		resp.Documents = append(resp.Documents, docItem)
	}
	return resp, nil
}

func (k *knowledgeSVC) MGetDocumentProgress(ctx context.Context, request *MGetDocumentProgressRequest) (response *MGetDocumentProgressResponse, err error) {
	if request == nil {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "request is empty"))
	}
	documents, err := k.documentRepo.MGetByID(ctx, request.DocumentIDs)
	if err != nil {
		logs.CtxErrorf(ctx, "mget document failed, err: %v", err)
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	progresslist := []*DocumentProgress{}
	for i := range documents {
		item := DocumentProgress{
			ID:            documents[i].ID,
			Name:          documents[i].Name,
			Size:          documents[i].Size,
			FileExtension: documents[i].FileExtension,
			Status:        entity.DocumentStatus(documents[i].Status),
			StatusMsg:     entity.DocumentStatus(documents[i].Status).String(),
		}
		if documents[i].Status == int32(entity.DocumentStatusEnable) || documents[i].Status == int32(entity.DocumentStatusFailed) {
			item.Progress = progressbar.ProcessDone
		} else {
			if documents[i].FailReason != "" {
				item.StatusMsg = documents[i].FailReason
				item.Status = entity.DocumentStatusFailed
				progresslist = append(progresslist, &item)
				continue
			}
			err = k.getProgressFromCache(ctx, &item)
			if err != nil {
				logs.CtxErrorf(ctx, "get progress from cache failed, err: %v", err)
				return nil, errorx.New(errno.ErrKnowledgeGetDocProgressFailCode, errorx.KV("msg", err.Error()))
			}
		}
		progresslist = append(progresslist, &item)
	}
	return &MGetDocumentProgressResponse{
		ProgressList: progresslist,
	}, nil
}

func (k *knowledgeSVC) getProgressFromCache(ctx context.Context, documentProgress *DocumentProgress) (err error) {
	progressBar := progressbar.New(ctx, documentProgress.ID, 0, k.cacheCli, false)
	percent, remainSec, errMsg := progressBar.GetProgress(ctx)
	documentProgress.Progress = int(percent)
	documentProgress.RemainingSec = int64(remainSec)
	if len(errMsg) != 0 {
		documentProgress.Status = entity.DocumentStatusFailed
		documentProgress.StatusMsg = errMsg
		return err
	}
	return err
}

func getDefaultChunkStrategy() *entity.ChunkingStrategy {
	return &entity.ChunkingStrategy{
		ChunkType:       parser.ChunkTypeDefault,
		ChunkSize:       consts.DefaultChunkSize,
		Separator:       consts.DefaultSeparator,
		Overlap:         consts.DefaultOverlap,
		TrimSpace:       consts.DefaultTrimSpace,
		TrimURLAndEmail: consts.DefaultTrimURLAndEmail,
	}
}

func (k *knowledgeSVC) CreateDocumentReview(ctx context.Context, request *CreateDocumentReviewRequest) (response *CreateDocumentReviewResponse, err error) {
	if request == nil {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "request is empty"))
	}
	if request.ChunkStrategy != nil {
		if request.ChunkStrategy.ChunkType == parser.ChunkTypeDefault {
			request.ChunkStrategy = getDefaultChunkStrategy()
		}
	}
	uid := ctxutil.GetUIDFromCtx(ctx)
	if uid == nil {
		return nil, errorx.New(errno.ErrKnowledgePermissionCode, errorx.KV("msg", "session required"))
	}
	kn, err := k.knowledgeRepo.GetByID(ctx, request.KnowledgeID)
	if err != nil {
		logs.CtxErrorf(ctx, "get knowledge failed, err: %v", err)
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	if kn == nil {
		return nil, errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "knowledge not found or deleted"))
	}
	documentIDs := make([]int64, 0, len(request.Reviews))
	documentMap := make(map[int64]*model.KnowledgeDocument)
	for _, input := range request.Reviews {
		if input.DocumentID != nil && *input.DocumentID > 0 {
			documentIDs = append(documentIDs, *input.DocumentID)
		}
	}
	if len(documentIDs) > 0 {
		documents, err := k.documentRepo.MGetByID(ctx, documentIDs)
		if err != nil {
			return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		for _, document := range documents {
			documentMap[document.ID] = document
		}
	}
	reviews := make([]*entity.Review, 0, len(request.Reviews))
	for _, input := range request.Reviews {
		review := &entity.Review{
			DocumentName: input.DocumentName,
			DocumentType: input.DocumentType,
			Uri:          input.TosUri,
		}
		if input.DocumentID != nil && *input.DocumentID > 0 {
			if document, ok := documentMap[*input.DocumentID]; ok {
				review.DocumentName = document.Name
				names := strings.Split(document.URI, "/")
				objectName := strings.Split(names[len(names)-1], ".")
				review.DocumentType = objectName[len(objectName)-1]
				review.Uri = document.URI
			}
		}
		review.Url, err = k.storage.GetObjectUrl(ctx, review.Uri)
		if err != nil {
			logs.CtxErrorf(ctx, "get object url failed, err: %v", err)
			return nil, errorx.New(errno.ErrKnowledgeGetObjectURLFailCode, errorx.KV("msg", err.Error()))
		}
		reviews = append(reviews, review)
	}
	// STEP 1. Generate ID
	reviewIDs, err := k.genMultiIDs(ctx, len(request.Reviews))
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeIDGenCode, errorx.KV("msg", err.Error()))
	}
	for i := range request.Reviews {
		reviews[i].ReviewID = ptr.Of(reviewIDs[i])
	}
	modelReviews := make([]*model.KnowledgeDocumentReview, 0, len(reviews))
	for _, review := range reviews {
		modelReviews = append(modelReviews, &model.KnowledgeDocumentReview{
			ID:          *review.ReviewID,
			KnowledgeID: request.KnowledgeID,
			SpaceID:     kn.SpaceID,
			Name:        review.DocumentName,
			Type:        review.DocumentType,
			URI:         review.Uri,
			CreatorID:   *uid,
		})
	}
	err = k.reviewRepo.CreateInBatches(ctx, modelReviews)
	if err != nil {
		logs.CtxErrorf(ctx, "create review failed, err: %v", err)
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	for i := range reviews {
		review := reviews[i]
		doc := &entity.Document{
			KnowledgeID:      request.KnowledgeID,
			ParsingStrategy:  request.ParsingStrategy,
			ChunkingStrategy: request.ChunkStrategy,
			URI:              review.Uri,
			FileExtension:    parser.FileExtension(review.DocumentType),
			Info: knowledgeModel.Info{
				Name:      review.DocumentName,
				CreatorID: *uid,
			},
			Source: entity.DocumentSourceLocal,
		}
		reviewEvent := events.NewDocumentReviewEvent(doc, review)
		body, err := sonic.Marshal(&reviewEvent)
		if err != nil {
			logs.CtxErrorf(ctx, "marshal event failed, err: %v", err)
			return nil, errorx.New(errno.ErrKnowledgeParseJSONCode, errorx.KV("msg", err.Error()))
		}
		err = k.producer.Send(ctx, body)
		if err != nil {
			logs.CtxErrorf(ctx, "send message failed, err: %v", err)
			return nil, errorx.New(errno.ErrKnowledgeMQSendFailCode, errorx.KV("msg", err.Error()))
		}
	}
	return &CreateDocumentReviewResponse{
		Reviews: reviews,
	}, nil
}

func (k *knowledgeSVC) MGetDocumentReview(ctx context.Context, request *MGetDocumentReviewRequest) (response *MGetDocumentReviewResponse, err error) {
	reviews, err := k.reviewRepo.MGetByIDs(ctx, request.ReviewIDs)
	if err != nil {
		logs.CtxErrorf(ctx, "mget review failed, err: %v", err)
		return nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	for _, review := range reviews {
		if review.KnowledgeID != request.KnowledgeID {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "knowledge_id and doc not match"))
		}
	}
	reviewEntity := make([]*entity.Review, 0, len(reviews))
	for _, review := range reviews {
		status := entity.ReviewStatus(review.Status)
		var reviewTosURL, reviewChunkRespTosURL string
		if review.URI != "" {
			reviewTosURL, err = k.getObjectURL(ctx, review.URI)
			if err != nil {
				logs.CtxErrorf(ctx, "get object url failed, err: %v", err)
				return nil, errorx.New(errno.ErrKnowledgeGetObjectURLFailCode, errorx.KV("msg", err.Error()))
			}
		}
		if review.ChunkRespURI != "" {
			reviewChunkRespTosURL, err = k.getObjectURL(ctx, review.ChunkRespURI)
			if err != nil {
				logs.CtxErrorf(ctx, "get object url failed, err: %v", err)
				return nil, errorx.New(errno.ErrKnowledgeGetObjectURLFailCode, errorx.KV("msg", err.Error()))
			}
		}
		reviewPreviewTosURL := reviewTosURL
		// Legacy binary .doc files cannot be rendered in the browser (docx-preview
		// only supports OpenXML .docx). Return an empty preview URL so the UI
		// shows the unavailable placeholder cleanly.
		if strings.EqualFold(strings.TrimPrefix(review.Type, "."), "doc") {
			reviewPreviewTosURL = ""
		}
		reviewEntity = append(reviewEntity, &entity.Review{
			ReviewID:      &review.ID,
			DocumentName:  review.Name,
			DocumentType:  review.Type,
			Url:           reviewTosURL,
			Status:        &status,
			DocTreeTosUrl: ptr.Of(reviewChunkRespTosURL),
			PreviewTosUrl: ptr.Of(reviewPreviewTosURL),
		})
	}
	return &MGetDocumentReviewResponse{
		Reviews: reviewEntity,
	}, nil
}

func (k *knowledgeSVC) SaveDocumentReview(ctx context.Context, request *SaveDocumentReviewRequest) error {
	if request == nil {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "request is empty"))
	}
	review, err := k.reviewRepo.GetByID(ctx, request.ReviewID)
	if err != nil {
		logs.CtxErrorf(ctx, "get review failed, err: %v", err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// review_id 指向的预分片记录不存在（常见于前端带了空/过期的 review_id 调用保存接口）
			return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", fmt.Sprintf("review %d not found", request.ReviewID)))
		}
		return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
	}
	uri := review.ChunkRespURI
	if review.Status == int32(entity.ReviewStatus_Enable) && len(uri) > 0 {
		newTosUri := fmt.Sprintf("DocReview/%d_%d_%d.txt", review.CreatorID, time.Now().UnixMilli(), review.ID)
		err = k.storage.PutObject(ctx, newTosUri, []byte(request.DocTreeJson))
		if err != nil {
			logs.CtxErrorf(ctx, "put object failed, err: %v", err)
			return errorx.New(errno.ErrKnowledgePutObjectFailCode, errorx.KV("msg", err.Error()))
		}
		err = k.reviewRepo.UpdateReview(ctx, review.ID, map[string]interface{}{
			"chunk_resp_uri": newTosUri,
		})
		if err != nil {
			logs.CtxErrorf(ctx, "update review chunk uri failed, err: %v", err)
			return errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
	}
	return nil
}

func (k *knowledgeSVC) getObjectURL(ctx context.Context, uri string) (string, error) {
	if k.cacheCli == nil {
		return k.storage.GetObjectUrl(ctx, uri, storage.WithExpire(expireTime))
	}
	cmd := k.cacheCli.Get(ctx, uri)
	if cmd.Err() != nil {
		url, err := k.storage.GetObjectUrl(ctx, uri, storage.WithExpire(expireTime))
		if err != nil {
			return "", errorx.New(errno.ErrKnowledgeGetObjectURLFailCode, errorx.KV("msg", fmt.Sprintf("get object url failed, %v", err)))
		}
		if errors.Is(cmd.Err(), cache.Nil) {
			err = k.cacheCli.Set(ctx, uri, url, cacheTime*time.Second).Err()
			if err != nil {
				logs.CtxErrorf(ctx, "[getObjectURL] set cache failed, %v", err)
			}
		}
		return url, nil
	}

	url := cmd.Val()
	return url, nil
}

func (k *knowledgeSVC) genMultiIDs(ctx context.Context, counts int) ([]int64, error) {
	allIDs := make([]int64, 0)
	retryInterval := 5 * time.Millisecond
	for l := 0; l < counts; l += 100 {
		r := min(l+100, counts)
		batchSize := r - l
		var ids []int64
		var err error
		maxRetries := 5
		retryCount := 0
		for {
			ids, err = k.idgen.GenMultiIDs(ctx, batchSize)
			if err != nil {
				if retryCount >= maxRetries {
					return nil, errorx.New(errno.ErrKnowledgeIDGenCode, errorx.KV("msg", fmt.Sprintf("GenMultiIDs failed, err: %v", err)))
				}
				logs.CtxErrorf(ctx, "[genMultiIDs] GenMultiIDs failed, retry %d/%d: %v", retryCount+1, maxRetries, err)
				time.Sleep(retryInterval)
				retryCount++
				continue
			}
			break
		}
		allIDs = append(allIDs, ids...)
	}
	return allIDs, nil
}

func convertOrderType(orderType *knowledgeModel.OrderType) *entity.OrderType {
	if orderType == nil {
		return nil
	}
	odType := *orderType
	switch odType {
	case knowledgeModel.OrderTypeAsc:
		return ptr.Of(entity.OrderTypeAsc)
	case knowledgeModel.OrderTypeDesc:
		return ptr.Of(entity.OrderTypeDesc)
	default:
		return ptr.Of(entity.OrderTypeDesc)
	}
}

func convertOrder(order *knowledgeModel.Order) *entity.Order {
	if order == nil {
		return nil
	}
	od := *order
	switch od {
	case knowledgeModel.OrderCreatedAt:
		return ptr.Of(entity.OrderCreatedAt)
	case knowledgeModel.OrderUpdatedAt:
		return ptr.Of(entity.OrderUpdatedAt)
	default:
		return ptr.Of(entity.OrderCreatedAt)
	}
}
