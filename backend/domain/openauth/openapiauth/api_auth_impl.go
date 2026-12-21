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

package openapiauth

import (
	"context"
	"crypto/subtle"
	"time"

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	"github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/internal/dal"
	"github.com/newcoze/newcoze/backend/infra/idgen"
)

type Components struct {
	IDGen idgen.IDGenerator
	DB    *gorm.DB
}

type apiAuthImpl struct {
	dao *dal.ApiKeyDAO
}

func NewService(c *Components) APIAuth {
	return &apiAuthImpl{dao: dal.NewApiKeyDAO(c.IDGen, c.DB)}
}

func (a *apiAuthImpl) Create(ctx context.Context, req *entity.CreateApiKey) (*entity.ApiKey, error) {
	return a.dao.Create(ctx, req)
}

func (a *apiAuthImpl) Get(ctx context.Context, id int64) (*entity.ApiKey, error) {
	po, err := a.dao.GetByID(ctx, id)
	if err != nil || po == nil {
		return nil, err
	}
	return &entity.ApiKey{
		ID:           po.ID,
		SpaceID:      po.SpaceID,
		Name:         po.Name,
		KeyPrefix:    po.KeyPrefix,
		Status:       po.Status,
		ExpiredAtMs:  po.ExpiredAtMs,
		LastUsedAtMs: po.LastUsedAtMs,
		CreatedBy:    po.CreatedBy,
		CreatedAtMs:  po.CreatedAtMs,
		UpdatedAtMs:  po.UpdatedAtMs,
	}, nil
}

func (a *apiAuthImpl) List(ctx context.Context, req *entity.ListApiKey) (*entity.ListApiKeyResp, error) {
	list, total, err := a.dao.List(ctx, req.SpaceID, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	items := make([]*entity.ApiKey, 0, len(list))
	for _, po := range list {
		items = append(items, &entity.ApiKey{
			ID:           po.ID,
			SpaceID:      po.SpaceID,
			Name:         po.Name,
			KeyPrefix:    po.KeyPrefix,
			Status:       po.Status,
			ExpiredAtMs:  po.ExpiredAtMs,
			LastUsedAtMs: po.LastUsedAtMs,
			CreatedBy:    po.CreatedBy,
			CreatedAtMs:  po.CreatedAtMs,
			UpdatedAtMs:  po.UpdatedAtMs,
		})
	}
	return &entity.ListApiKeyResp{ApiKeys: items, Total: total}, nil
}

func (a *apiAuthImpl) SetStatus(ctx context.Context, id int64, status int16) error {
	return a.dao.SetStatus(ctx, id, status)
}

func (a *apiAuthImpl) Revoke(ctx context.Context, id int64) error {
	return a.dao.SetStatus(ctx, id, entity.ApiKeyStatusRevoked)
}

// Authenticate validates the bearer token's SHA-256 digest, active status, and expiration.
func (a *apiAuthImpl) Authenticate(ctx context.Context, plainToken string) (*entity.ApiKey, error) {
	if plainToken == "" {
		return nil, nil
	}
	hash := dal.HashToken(plainToken)
	po, err := a.dao.FindByHash(ctx, hash)
	if err != nil || po == nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(po.KeyHash), []byte(hash)) != 1 {
		return nil, nil
	}
	if po.Status != entity.ApiKeyStatusActive {
		return nil, nil
	}
	if po.ExpiredAtMs > 0 && time.Now().UnixMilli() > po.ExpiredAtMs {
		return nil, nil
	}
	return &entity.ApiKey{
		ID:           po.ID,
		SpaceID:      po.SpaceID,
		Name:         po.Name,
		KeyPrefix:    po.KeyPrefix,
		Status:       po.Status,
		ExpiredAtMs:  po.ExpiredAtMs,
		LastUsedAtMs: po.LastUsedAtMs,
		CreatedBy:    po.CreatedBy,
		CreatedAtMs:  po.CreatedAtMs,
		UpdatedAtMs:  po.UpdatedAtMs,
	}, nil
}

func (a *apiAuthImpl) TouchLastUsed(ctx context.Context, id int64) error {
	return a.dao.UpdateLastUsedAt(ctx, id, time.Now().UnixMilli())
}
