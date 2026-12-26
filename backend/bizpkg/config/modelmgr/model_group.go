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
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
	"github.com/newcoze/newcoze/backend/api/model/app/developer_api"
	"github.com/newcoze/newcoze/backend/pkg/lang/ternary"
)

// ModelGroupStartID separates model_group IDs from model_instance auto-increment IDs
// so existing workflow nodes referencing concrete model_instance IDs never collide
// with model group IDs in LLMParams.ModelType.
const ModelGroupStartID int64 = 100000000

// Int64Slice stores an ordered list of int64 model IDs as JSON in PostgreSQL JSONB or SQLite TEXT.
type Int64Slice []int64

func (s Int64Slice) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	b, err := json.Marshal([]int64(s))
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (s *Int64Slice) Scan(src any) error {
	if src == nil {
		*s = Int64Slice{}
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("unsupported type %T for Int64Slice", src)
	}
	if len(raw) == 0 {
		*s = Int64Slice{}
		return nil
	}
	var ids []int64
	if err := json.Unmarshal(raw, &ids); err != nil {
		return err
	}
	*s = Int64Slice(ids)
	return nil
}

// ModelGroupPO is the GORM persistence model for the model_group table.
type ModelGroupPO struct {
	ID          int64          `gorm:"column:id;primaryKey;autoIncrement"`
	Name        string         `gorm:"column:name;type:varchar(128);not null"`
	Description string         `gorm:"column:description;type:text;not null;default:''"`
	ModelIDs    Int64Slice     `gorm:"column:model_ids;type:jsonb;not null"`
	CreatedAt   int64          `gorm:"column:created_at;autoCreateTime:milli;not null;default:0"`
	UpdatedAt   int64          `gorm:"column:updated_at;autoUpdateTime:milli;not null;default:0"`
	DeletedAt   gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (ModelGroupPO) TableName() string {
	return "model_group"
}

// ModelGroup represents a named, ordered failover group of concrete LLM models.
type ModelGroup struct {
	ID          int64
	Name        string
	Description string
	ModelIDs    []int64
	Models      []*Model // Concrete models resolved in the same order as ModelIDs (may omit missing IDs).
	Status      config.ModelStatus
	CreatedAt   int64
	UpdatedAt   int64
	DeleteAtMs  int64
}

func normalizeModelIDs(modelIDs []int64) ([]int64, error) {
	if len(modelIDs) == 0 {
		return nil, fmt.Errorf("模型分组至少需要包含一个模型")
	}
	seen := make(map[int64]struct{}, len(modelIDs))
	deduped := make([]int64, 0, len(modelIDs))
	for _, id := range modelIDs {
		if id <= 0 {
			return nil, fmt.Errorf("无效的模型 ID: %d", id)
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		deduped = append(deduped, id)
	}
	if len(deduped) == 0 {
		return nil, fmt.Errorf("模型分组至少需要包含一个有效模型")
	}
	return deduped, nil
}

func (c *ModelConfig) validateActiveModelsExist(ctx context.Context, modelIDs []int64) error {
	models, err := c.MGetModelByID(ctx, modelIDs)
	if err != nil {
		return fmt.Errorf("查询模型列表失败: %w", err)
	}
	activeSet := make(map[int64]struct{}, len(models))
	for _, m := range models {
		if m != nil && m.Status != config.ModelStatus_StatusDeleted {
			activeSet[m.ID] = struct{}{}
		}
	}
	for _, id := range modelIDs {
		if _, ok := activeSet[id]; !ok {
			return fmt.Errorf("模型 ID %d 不存在或已被删除", id)
		}
	}
	return nil
}

func (c *ModelConfig) CreateModelGroup(ctx context.Context, name, description string, modelIDs []int64) (int64, error) {
	if c == nil || c.db == nil {
		return 0, fmt.Errorf("model config db is not initialized")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, fmt.Errorf("分组名称不能为空")
	}
	if len([]rune(name)) > 128 {
		return 0, fmt.Errorf("分组名称不能超过 128 个字符")
	}
	normalized, err := normalizeModelIDs(modelIDs)
	if err != nil {
		return 0, err
	}
	if err := c.validateActiveModelsExist(ctx, normalized); err != nil {
		return 0, err
	}

	po := &ModelGroupPO{
		Name:        name,
		Description: strings.TrimSpace(description),
		ModelIDs:    Int64Slice(normalized),
	}

	// Ensure non-Postgres (e.g. SQLite tests) also uses IDs >= ModelGroupStartID.
	if c.db.Dialector.Name() != "postgres" {
		var maxID int64
		c.db.WithContext(ctx).Unscoped().Model(&ModelGroupPO{}).Select("COALESCE(MAX(id), 0)").Scan(&maxID)
		if maxID < ModelGroupStartID {
			po.ID = ModelGroupStartID
		} else {
			po.ID = maxID + 1
		}
	}

	if err := c.db.WithContext(ctx).Create(po).Error; err != nil {
		return 0, err
	}
	return po.ID, nil
}

func (c *ModelConfig) UpdateModelGroup(ctx context.Context, groupID int64, name, description string, modelIDs []int64) error {
	if c == nil || c.db == nil {
		return fmt.Errorf("model config db is not initialized")
	}
	if groupID <= 0 {
		return fmt.Errorf("无效的分组 ID")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("分组名称不能为空")
	}
	if len([]rune(name)) > 128 {
		return fmt.Errorf("分组名称不能超过 128 个字符")
	}
	normalized, err := normalizeModelIDs(modelIDs)
	if err != nil {
		return err
	}
	if err := c.validateActiveModelsExist(ctx, normalized); err != nil {
		return err
	}

	var existing ModelGroupPO
	if err := c.db.WithContext(ctx).Where("id = ?", groupID).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("模型分组 %d 不存在", groupID)
		}
		return err
	}

	existing.Name = name
	existing.Description = strings.TrimSpace(description)
	existing.ModelIDs = Int64Slice(normalized)
	return c.db.WithContext(ctx).Save(&existing).Error
}

func (c *ModelConfig) DeleteModelGroup(ctx context.Context, groupID int64) error {
	if c == nil || c.db == nil {
		return fmt.Errorf("model config db is not initialized")
	}
	if groupID <= 0 {
		return fmt.Errorf("无效的分组 ID")
	}
	return c.db.WithContext(ctx).Where("id = ?", groupID).Delete(&ModelGroupPO{}).Error
}

func (c *ModelConfig) FindModelGroupByID(ctx context.Context, groupID int64) (*ModelGroup, bool, error) {
	if c == nil || c.db == nil || groupID <= 0 {
		return nil, false, nil
	}
	var po ModelGroupPO
	err := c.db.WithContext(ctx).Unscoped().Where("id = ?", groupID).First(&po).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	groups, err := c.hydrateModelGroups(ctx, []*ModelGroupPO{&po})
	if err != nil {
		return nil, false, err
	}
	if len(groups) == 0 {
		return nil, false, nil
	}
	return groups[0], true, nil
}

func (c *ModelConfig) GetModelGroupByID(ctx context.Context, groupID int64) (*ModelGroup, error) {
	g, ok, err := c.FindModelGroupByID(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("model group %d not found", groupID)
	}
	return g, nil
}

func (c *ModelConfig) GetModelGroupList(ctx context.Context, includeDeleted bool) ([]*ModelGroup, error) {
	if c == nil || c.db == nil {
		return nil, nil
	}
	var pos []*ModelGroupPO
	tx := c.db.WithContext(ctx)
	if includeDeleted {
		tx = tx.Unscoped()
	}
	if err := tx.Order("id ASC").Find(&pos).Error; err != nil {
		return nil, err
	}
	return c.hydrateModelGroups(ctx, pos)
}

func (c *ModelConfig) FindGroupsReferencingModel(ctx context.Context, modelID int64) ([]*ModelGroup, error) {
	if c == nil || c.db == nil || modelID <= 0 {
		return nil, nil
	}
	var pos []*ModelGroupPO
	if err := c.db.WithContext(ctx).Order("id ASC").Find(&pos).Error; err != nil {
		return nil, err
	}
	var matched []*ModelGroup
	for _, po := range pos {
		for _, id := range po.ModelIDs {
			if id == modelID {
				matched = append(matched, &ModelGroup{
					ID:          po.ID,
					Name:        po.Name,
					Description: po.Description,
					ModelIDs:    []int64(po.ModelIDs),
					Status:      config.ModelStatus_StatusInUse,
					CreatedAt:   po.CreatedAt,
					UpdatedAt:   po.UpdatedAt,
				})
				break
			}
		}
	}
	return matched, nil
}

func (c *ModelConfig) hydrateModelGroups(ctx context.Context, pos []*ModelGroupPO) ([]*ModelGroup, error) {
	if len(pos) == 0 {
		return []*ModelGroup{}, nil
	}
	idSet := make(map[int64]struct{})
	allIDs := make([]int64, 0)
	for _, po := range pos {
		for _, id := range po.ModelIDs {
			if _, ok := idSet[id]; !ok {
				idSet[id] = struct{}{}
				allIDs = append(allIDs, id)
			}
		}
	}

	modelMap := make(map[int64]*Model, len(allIDs))
	if len(allIDs) > 0 {
		models, err := c.MGetModelByID(ctx, allIDs)
		if err != nil {
			return nil, err
		}
		for _, m := range models {
			if m != nil {
				modelMap[m.ID] = m
			}
		}
	}

	res := make([]*ModelGroup, 0, len(pos))
	for _, po := range pos {
		orderedModels := make([]*Model, 0, len(po.ModelIDs))
		for _, id := range po.ModelIDs {
			if m, ok := modelMap[id]; ok {
				orderedModels = append(orderedModels, m)
			}
		}
		status := ternary.IFElse(po.DeletedAt.Time.IsZero(), config.ModelStatus_StatusInUse, config.ModelStatus_StatusDeleted)
		res = append(res, &ModelGroup{
			ID:          po.ID,
			Name:        po.Name,
			Description: po.Description,
			ModelIDs:    append([]int64(nil), po.ModelIDs...),
			Models:      orderedModels,
			Status:      status,
			CreatedAt:   po.CreatedAt,
			UpdatedAt:   po.UpdatedAt,
			DeleteAtMs:  po.DeletedAt.Time.UnixMilli(),
		})
	}
	return res, nil
}

// PrimaryModel returns the first active (non-deleted) model in the group,
// falling back to the first resolved model if all models are deleted.
func (g *ModelGroup) PrimaryModel() *Model {
	if g == nil || len(g.Models) == 0 {
		return nil
	}
	for _, m := range g.Models {
		if m != nil && m.Status != config.ModelStatus_StatusDeleted {
			return m
		}
	}
	return g.Models[0]
}

// ActiveModels returns the ordered list of non-deleted concrete models in the group.
func (g *ModelGroup) ActiveModels() []*Model {
	if g == nil || len(g.Models) == 0 {
		return nil
	}
	active := make([]*Model, 0, len(g.Models))
	for _, m := range g.Models {
		if m != nil && m.Status != config.ModelStatus_StatusDeleted {
			active = append(active, m)
		}
	}
	return active
}

// ToVirtualModel converts a ModelGroup into a *Model representation so business-layer
// callers (workflow nodes, model list API) can inspect its capabilities, parameters,
// quota, and display info seamlessly via the existing Model abstraction.
func (g *ModelGroup) ToVirtualModel() *Model {
	if g == nil {
		return nil
	}
	primary := g.PrimaryModel()

	var (
		provider        *config.ModelProvider
		capability      *developer_api.ModelAbility
		parameters      []*developer_api.ModelParameter
		maxTokens       int64
		outputTokens    int64
		enableBase64URL bool
		skipTLSVerify   bool
		extraMaxTokens  int64
	)

	if primary != nil && primary.Model != nil {
		if primary.Provider != nil {
			p := *primary.Provider
			provider = &p
		}
		capability = primary.Capability
		parameters = primary.Parameters
		if primary.DisplayInfo != nil {
			maxTokens = primary.DisplayInfo.MaxTokens
			outputTokens = primary.DisplayInfo.OutputTokens
		}
		enableBase64URL = primary.EnableBase64URL
		skipTLSVerify = primary.SkipTLSVerify
		extraMaxTokens = primary.MaxTokens
	}

	if provider == nil {
		provider = &config.ModelProvider{
			ModelClass: developer_api.ModelClass_GPT,
			Name: &config.I18nText{
				ZhCn: "模型分组",
				EnUs: "Model Group",
			},
		}
	}

	chainNames := make([]string, 0, len(g.Models))
	for _, m := range g.Models {
		if m != nil && m.Status != config.ModelStatus_StatusDeleted && m.DisplayInfo != nil && m.DisplayInfo.Name != "" {
			chainNames = append(chainNames, m.DisplayInfo.Name)
		}
	}
	desc := strings.TrimSpace(g.Description)
	if len(chainNames) > 0 {
		chainText := "主备顺序：" + strings.Join(chainNames, " → ")
		if desc == "" {
			desc = chainText
		} else {
			desc = desc + "（" + chainText + "）"
		}
	}

	return &Model{
		Model: &config.Model{
			ID:       g.ID,
			Provider: provider,
			DisplayInfo: &config.DisplayInfo{
				Name: g.Name,
				Description: &config.I18nText{
					ZhCn: desc,
					EnUs: desc,
				},
				MaxTokens:    maxTokens,
				OutputTokens: outputTokens,
			},
			Type:            config.ModelType_LLM,
			Capability:      capability,
			Parameters:      parameters,
			Status:          g.Status,
			EnableBase64URL: enableBase64URL,
			MaxTokens:       extraMaxTokens,
			SkipTLSVerify:   skipTLSVerify,
			DeleteAtMs:      g.DeleteAtMs,
		},
	}
}
