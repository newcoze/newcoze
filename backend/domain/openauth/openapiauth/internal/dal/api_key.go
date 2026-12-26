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

package dal

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	"github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/internal/dal/model"
	"github.com/newcoze/newcoze/backend/infra/idgen"
)

const TokenPrefix = "sk-"

func NormalizeScopes(scopes []string) []string {
	seen := make(map[string]struct{}, len(scopes))
	out := make([]string, 0, len(scopes))
	for _, s := range scopes {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	if len(out) == 0 {
		return []string{entity.DefaultAPIKeyScope}
	}
	return out
}

type ApiKeyDAO struct {
	IDGen idgen.IDGenerator
	db    *gorm.DB
}

func NewApiKeyDAO(idGen idgen.IDGenerator, db *gorm.DB) *ApiKeyDAO {
	return &ApiKeyDAO{IDGen: idGen, db: db}
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func generateToken() (plain, prefix, hash string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", err
	}
	plain = TokenPrefix + hex.EncodeToString(buf)
	prefix = plain[:12]
	hash = HashToken(plain)
	return plain, prefix, hash, nil
}

func (a *ApiKeyDAO) Create(ctx context.Context, do *entity.CreateApiKey) (*entity.ApiKey, error) {
	if do.SpaceID <= 0 {
		return nil, errors.New("space_id is required")
	}
	id, err := a.IDGen.GenID(ctx)
	if err != nil {
		return nil, errors.New("gen id failed")
	}
	plain, prefix, hash, err := generateToken()
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	po := &model.APIKey{
		ID:          id,
		SpaceID:     do.SpaceID,
		Name:        do.Name,
		KeyPrefix:   prefix,
		KeyHash:     hash,
		Scopes:      NormalizeScopes(do.Scopes),
		Status:      entity.ApiKeyStatusActive,
		ExpiredAtMs: do.ExpiredAtMs,
		CreatedBy:   do.CreatedBy,
		CreatedAtMs: now,
		UpdatedAtMs: now,
	}
	if err := a.db.WithContext(ctx).Create(po).Error; err != nil {
		return nil, err
	}
	out := PoToDo(po)
	out.PlainKey = plain
	return out, nil
}

func (a *ApiKeyDAO) FindByHash(ctx context.Context, hash string) (*model.APIKey, error) {
	var po model.APIKey
	err := a.db.WithContext(ctx).Where("key_hash = ?", hash).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &po, nil
}

func (a *ApiKeyDAO) GetByID(ctx context.Context, id int64) (*model.APIKey, error) {
	var po model.APIKey
	err := a.db.WithContext(ctx).Where("id = ?", id).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &po, nil
}

func (a *ApiKeyDAO) List(ctx context.Context, spaceID int64, page, pageSize int) ([]*model.APIKey, int64, error) {
	q := a.db.WithContext(ctx).Model(&model.APIKey{}).Where("status <> ?", entity.ApiKeyStatusRevoked)
	if spaceID > 0 {
		q = q.Where("space_id = ?", spaceID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	var list []*model.APIKey
	err := q.Order("created_at_ms DESC, id DESC").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&list).Error
	return list, total, err
}

func (a *ApiKeyDAO) SetStatus(ctx context.Context, id int64, status int16) error {
	return a.db.WithContext(ctx).
		Model(&model.APIKey{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":        status,
			"updated_at_ms": time.Now().UnixMilli(),
		}).Error
}

func (a *ApiKeyDAO) UpdateLastUsedAt(ctx context.Context, id int64, nowMs int64) error {
	return a.db.WithContext(ctx).
		Model(&model.APIKey{}).
		Where("id = ?", id).
		UpdateColumn("last_used_at_ms", nowMs).Error
}

func PoToDo(po *model.APIKey) *entity.ApiKey {
	if po == nil {
		return nil
	}
	return &entity.ApiKey{
		ID:           po.ID,
		SpaceID:      po.SpaceID,
		Name:         po.Name,
		KeyPrefix:    po.KeyPrefix,
		Scopes:       NormalizeScopes(po.Scopes),
		Status:       po.Status,
		ExpiredAtMs:  po.ExpiredAtMs,
		LastUsedAtMs: po.LastUsedAtMs,
		CreatedBy:    po.CreatedBy,
		CreatedAtMs:  po.CreatedAtMs,
		UpdatedAtMs:  po.UpdatedAtMs,
	}
}
