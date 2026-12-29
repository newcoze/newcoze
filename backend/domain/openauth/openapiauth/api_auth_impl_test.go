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
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	"github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/internal/dal/model"
	mock "github.com/newcoze/newcoze/backend/internal/mock/infra/idgen"
	"github.com/newcoze/newcoze/backend/internal/mock/infra/orm"
)

func TestApiAuthImpl_SpaceBoundLifecycle(t *testing.T) {
	ctx := context.Background()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	idGen := mock.NewMockIDGenerator(ctrl)
	idGen.EXPECT().GenID(gomock.Any()).Return(int64(10000000001), nil).Times(1)

	mockDBGen := orm.NewMockDB()
	mockDBGen.AddTable(&model.APIKey{})
	mockDB, err := mockDBGen.DB()
	require.NoError(t, err)

	apiAuth := NewService(&Components{IDGen: idGen, DB: mockDB})

	created, err := apiAuth.Create(ctx, &entity.CreateApiKey{
		SpaceID:     42,
		Name:        "space-key",
		ExpiredAtMs: time.Now().Add(time.Hour).UnixMilli(),
		CreatedBy:   9,
	})
	require.NoError(t, err)
	require.NotNil(t, created)
	assert.Equal(t, int64(42), created.SpaceID)
	assert.Equal(t, "space-key", created.Name)
	assert.True(t, strings.HasPrefix(created.PlainKey, "sk-"))
	assert.NotEmpty(t, created.KeyPrefix)
	assert.Equal(t, []string{"*"}, created.Scopes)
	assert.True(t, created.HasScope("workflow:run"))

	scoped := &entity.ApiKey{Scopes: []string{"workflow:run", "knowledge:*"}}
	assert.True(t, scoped.HasScope("workflow:run"))
	assert.False(t, scoped.HasScope("workflow:write"))
	assert.True(t, scoped.HasScope("knowledge:read"))
	assert.False(t, scoped.HasScope("files:write"))
}

func TestApiAuthImpl_GetListAndStatus(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UnixMilli()
	mockDBGen := orm.NewMockDB()
	mockDBGen.AddTable(&model.APIKey{}).AddRows(
		&model.APIKey{
			ID:          101,
			SpaceID:     42,
			Name:        "k1",
			KeyPrefix:   "sk-aaaa",
			KeyHash:     "hash1",
			Status:      entity.ApiKeyStatusActive,
			ExpiredAtMs: now + 3600_000,
			CreatedAtMs: now,
			UpdatedAtMs: now,
		},
		&model.APIKey{
			ID:          102,
			SpaceID:     43,
			Name:        "k2",
			KeyPrefix:   "sk-bbbb",
			KeyHash:     "hash2",
			Status:      entity.ApiKeyStatusDisabled,
			ExpiredAtMs: now + 3600_000,
			CreatedAtMs: now,
			UpdatedAtMs: now,
		},
	)

	mockDB, err := mockDBGen.DB()
	require.NoError(t, err)
	apiAuth := NewService(&Components{DB: mockDB})

	got, err := apiAuth.Get(ctx, 101)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, int64(42), got.SpaceID)
	assert.Empty(t, got.PlainKey) // never returned on subsequent reads

	resp, err := apiAuth.List(ctx, &entity.ListApiKey{SpaceID: 42, Page: 1, PageSize: 20})
	require.NoError(t, err)
	assert.Equal(t, int64(1), resp.Total)
	assert.Len(t, resp.ApiKeys, 1)
	assert.Equal(t, int64(101), resp.ApiKeys[0].ID)

	require.NoError(t, apiAuth.SetStatus(ctx, 101, entity.ApiKeyStatusDisabled))
	require.NoError(t, apiAuth.Revoke(ctx, 101))
}

func TestApiKey_MultiSpaceAndAllSpaces(t *testing.T) {
	multi := &entity.ApiKey{
		SpaceID:  10,
		SpaceIDs: entity.Int64StringSlice{10, 20, 30},
	}
	assert.True(t, multi.HasValidSpaceBinding())
	assert.True(t, multi.HasSpaceAccess(10))
	assert.True(t, multi.HasSpaceAccess(20))
	assert.True(t, multi.HasSpaceAccess(30))
	assert.False(t, multi.HasSpaceAccess(40))
	assert.False(t, multi.HasSpaceAccess(0))

	all := &entity.ApiKey{
		AllSpaces: true,
	}
	assert.True(t, all.HasValidSpaceBinding())
	assert.True(t, all.HasSpaceAccess(10))
	assert.True(t, all.HasSpaceAccess(999999))
	assert.False(t, all.HasSpaceAccess(0))
}
