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

package modelmgr

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
	"github.com/newcoze/newcoze/backend/api/model/app/developer_api"
	"github.com/newcoze/newcoze/backend/bizpkg/config/modelmgr/internal/model"
	"github.com/newcoze/newcoze/backend/bizpkg/config/modelmgr/internal/query"
	"github.com/newcoze/newcoze/backend/pkg/kvstore"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func setupModelGroupTestConfig(t *testing.T) (*ModelConfig, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(t, db.Exec(`CREATE TABLE model_instance (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		type INTEGER NOT NULL,
		provider TEXT NOT NULL,
		display_info TEXT NOT NULL,
		connection TEXT NOT NULL,
		capability TEXT NOT NULL,
		parameters TEXT NOT NULL,
		extra TEXT,
		created_at INTEGER DEFAULT 0 NOT NULL,
		updated_at INTEGER DEFAULT 0 NOT NULL,
		deleted_at DATETIME
	)`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE kv_entries (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		namespace TEXT NOT NULL,
		key_data TEXT NOT NULL,
		value_data BLOB NOT NULL,
		UNIQUE (namespace, key_data)
	)`).Error)

	query.SetDefault(db)
	c := &ModelConfig{
		db: db,
		kv: kvstore.New[struct{}](db),
	}
	require.NoError(t, c.ensureModelGroupTable(context.Background()))
	require.NoError(t, c.SetDoNotUseOldModelConf(context.Background()))
	return c, db
}

func seedTestModel(t *testing.T, name string, class developer_api.ModelClass) int64 {
	t.Helper()
	m := &model.ModelInstance{
		Type: int32(config.ModelType_LLM),
		Provider: &config.ModelProvider{
			ModelClass: class,
			Name:       &config.I18nText{ZhCn: class.String(), EnUs: class.String()},
		},
		DisplayInfo: &config.DisplayInfo{
			Name:         name,
			MaxTokens:    128000,
			OutputTokens: 4096,
		},
		Connection: &config.Connection{
			BaseConnInfo: &config.BaseConnectionInfo{
				BaseURL: "https://example.com/v1",
				Model:   name,
			},
		},
		Capability: &developer_api.ModelAbility{FunctionCall: ptr.Of(true)},
		Parameters: []*developer_api.ModelParameter{},
		Extra:      "{}",
	}
	require.NoError(t, query.ModelInstance.WithContext(context.Background()).Create(m))
	return m.ID
}

func TestModelGroup_CRUDOrderingAndDeleteProtection(t *testing.T) {
	ctx := context.Background()
	c, _ := setupModelGroupTestConfig(t)

	idA := seedTestModel(t, "GPT-4o", developer_api.ModelClass_GPT)
	idB := seedTestModel(t, "Claude-Sonnet", developer_api.ModelClass_Claude)
	idC := seedTestModel(t, "Gemini-Pro", developer_api.ModelClass_Gemini)

	// Create group with duplicate ID -> deduplicates while preserving order.
	groupID, err := c.CreateModelGroup(ctx, "通用对话", "主备容灾", []int64{idA, idB, idA, idC})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, groupID, ModelGroupStartID)

	g, ok, err := c.FindModelGroupByID(ctx, groupID)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "通用对话", g.Name)
	assert.Equal(t, []int64{idA, idB, idC}, g.ModelIDs)
	require.Len(t, g.Models, 3)
	assert.Equal(t, "GPT-4o", g.Models[0].DisplayInfo.Name)
	assert.Equal(t, "Claude-Sonnet", g.Models[1].DisplayInfo.Name)
	assert.Equal(t, "Gemini-Pro", g.Models[2].DisplayInfo.Name)

	// Virtual model inherits primary model capabilities and describes failover chain.
	vm := g.ToVirtualModel()
	require.NotNil(t, vm)
	assert.Equal(t, groupID, vm.ID)
	assert.Equal(t, "通用对话", vm.DisplayInfo.Name)
	assert.True(t, ptr.From(vm.Capability.FunctionCall))
	assert.Contains(t, vm.DisplayInfo.Description.ZhCn, "GPT-4o → Claude-Sonnet → Gemini-Pro")

	// Deleting a model referenced by an active group must fail.
	err = c.DeleteModel(ctx, idA)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "通用对话")

	// Reorder and remove idA from the group.
	require.NoError(t, c.UpdateModelGroup(ctx, groupID, "通用对话-更新", "已切换主力", []int64{idC, idB}))
	g, err = c.GetModelGroupByID(ctx, groupID)
	require.NoError(t, err)
	assert.Equal(t, []int64{idC, idB}, g.ModelIDs)
	assert.Equal(t, "Gemini-Pro", g.Models[0].DisplayInfo.Name)
	assert.Equal(t, "Claude-Sonnet", g.Models[1].DisplayInfo.Name)

	// Now idA is unreferenced, so DeleteModel succeeds.
	require.NoError(t, c.DeleteModel(ctx, idA))

	// Soft-delete group.
	require.NoError(t, c.DeleteModelGroup(ctx, groupID))
	activeGroups, err := c.GetModelGroupList(ctx, false)
	require.NoError(t, err)
	assert.Empty(t, activeGroups)
}
