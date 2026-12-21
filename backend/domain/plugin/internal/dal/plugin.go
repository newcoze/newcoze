/*
 * Copyright 2025 coze-dev Authors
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
	"encoding/json"
	"errors"
	"fmt"

	"gorm.io/gen/field"
	"gorm.io/gorm"

	plugin_develop_common "github.com/newcoze/newcoze/backend/api/model/plugin_develop/common"
	pluginModel "github.com/newcoze/newcoze/backend/crossdomain/plugin/model"
	"github.com/newcoze/newcoze/backend/domain/plugin/dto"
	"github.com/newcoze/newcoze/backend/domain/plugin/entity"
	"github.com/newcoze/newcoze/backend/domain/plugin/internal/dal/model"
	"github.com/newcoze/newcoze/backend/domain/plugin/internal/dal/query"
	"github.com/newcoze/newcoze/backend/infra/idgen"
	"github.com/newcoze/newcoze/backend/pkg/lang/slices"
)

func NewPluginDAO(db *gorm.DB, idGen idgen.IDGenerator) *PluginDAO {
	return &PluginDAO{
		idGen: idGen,
		query: query.Use(db),
	}
}

type PluginDAO struct {
	idGen idgen.IDGenerator
	query *query.Query
}

type pluginPO model.Plugin

func (p pluginPO) ToDO() *entity.PluginInfo {
	return entity.NewPluginInfo(&pluginModel.PluginInfo{
		ID:          p.ID,
		SpaceID:     p.SpaceID,
		DeveloperID: p.DeveloperID,
		IconURI:     &p.IconURI,
		ServerURL:   &p.ServerURL,
		PluginType:  plugin_develop_common.PluginType(p.PluginType),
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
		Version:     &p.Version,
		VersionDesc: &p.VersionDesc,
		Manifest:    p.Manifest,
		OpenapiDoc:  p.OpenapiDoc,
	})
}

func (p *PluginDAO) getSelected(opt *PluginSelectedOption) (selected []field.Expr) {
	if opt == nil {
		return selected
	}

	table := p.query.Plugin
	// Always include ID, it may be used as cursor in pagination loops
	selected = append(selected, table.ID)

	if opt.OpenapiDoc {
		selected = append(selected, table.OpenapiDoc)
	}
	if opt.Version {
		selected = append(selected, table.Version)
	}
	if opt.Manifest {
		selected = append(selected, table.Manifest)
	}
	if opt.IconURI {
		selected = append(selected, table.IconURI)
	}

	return selected
}

func (p *PluginDAO) Get(ctx context.Context, pluginID int64, opt *PluginSelectedOption) (plugin *entity.PluginInfo, exist bool, err error) {
	table := p.query.Plugin

	pl, err := table.WithContext(ctx).
		Where(table.ID.Eq(pluginID)).
		Select(p.getSelected(opt)...).
		First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}

	plugin = pluginPO(*pl).ToDO()

	return plugin, true, nil
}

func (p *PluginDAO) MGet(ctx context.Context, pluginIDs []int64, opt *PluginSelectedOption) (plugins []*entity.PluginInfo, err error) {
	plugins = make([]*entity.PluginInfo, 0, len(pluginIDs))

	table := p.query.Plugin
	chunks := slices.Chunks(pluginIDs, 10)

	for _, chunk := range chunks {
		pls, err := table.WithContext(ctx).
			Select(p.getSelected(opt)...).
			Where(table.ID.In(chunk...)).
			Find()
		if err != nil {
			return nil, err
		}
		for _, pl := range pls {
			plugins = append(plugins, pluginPO(*pl).ToDO())
		}
	}

	return plugins, nil
}

func (p *PluginDAO) List(ctx context.Context, spaceID int64, pageInfo dto.PageInfo) (plugins []*entity.PluginInfo, total int64, err error) {
	if spaceID <= 0 {
		return nil, 0, fmt.Errorf("spaceID is required")
	}
	if pageInfo.SortBy == nil || pageInfo.OrderByACS == nil {
		return nil, 0, fmt.Errorf("sortBy or orderByACS is empty")
	}

	var orderClause string
	switch *pageInfo.SortBy {
	case dto.SortByCreatedAt:
		if *pageInfo.OrderByACS {
			orderClause = "created_at ASC"
		} else {
			orderClause = "created_at DESC"
		}
	case dto.SortByUpdatedAt:
		if *pageInfo.OrderByACS {
			orderClause = "updated_at ASC"
		} else {
			orderClause = "updated_at DESC"
		}
	default:
		return nil, 0, fmt.Errorf("invalid sortBy '%v'", *pageInfo.SortBy)
	}

	tx := p.query.Plugin.WithContext(ctx).UnderlyingDB().
		Model(&model.Plugin{}).
		Where("space_id = ?", spaceID)
	if pageInfo.Name != nil && *pageInfo.Name != "" {
		tx = tx.Where("COALESCE(manifest->>'name_for_human', '') ILIKE ?", "%"+*pageInfo.Name+"%")
	}

	if err = tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (pageInfo.Page - 1) * pageInfo.Size
	if offset < 0 {
		offset = 0
	}
	var pls []*model.Plugin
	if err = tx.Order(orderClause).Offset(offset).Limit(pageInfo.Size).Find(&pls).Error; err != nil {
		return nil, 0, err
	}

	plugins = make([]*entity.PluginInfo, 0, len(pls))
	for _, pl := range pls {
		plugins = append(plugins, pluginPO(*pl).ToDO())
	}

	return plugins, total, nil
}

func (p *PluginDAO) UpsertWithTX(ctx context.Context, tx *query.QueryTx, pluginInfo *entity.PluginInfo) (err error) {
	table := tx.Plugin
	_, err = table.WithContext(ctx).Select(table.ID).Where(table.ID.Eq(pluginInfo.ID)).First()
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		m := &model.Plugin{
			ID:          pluginInfo.ID,
			SpaceID:     pluginInfo.SpaceID,
			DeveloperID: pluginInfo.DeveloperID,
			Manifest:    pluginInfo.Manifest,
			OpenapiDoc:  pluginInfo.OpenapiDoc,
			PluginType:  int32(pluginInfo.PluginType),
			IconURI:     pluginInfo.GetIconURI(),
			ServerURL:   pluginInfo.GetServerURL(),
			Version:     pluginInfo.GetVersion(),
			VersionDesc: pluginInfo.GetVersionDesc(),
		}

		return table.WithContext(ctx).Create(m)
	}

	updateMap := map[string]any{}
	if pluginInfo.IconURI != nil {
		updateMap[table.IconURI.ColumnName().String()] = *pluginInfo.IconURI
	}
	if pluginInfo.Version != nil {
		updateMap[table.Version.ColumnName().String()] = *pluginInfo.Version
	}
	if pluginInfo.VersionDesc != nil {
		updateMap[table.VersionDesc.ColumnName().String()] = *pluginInfo.VersionDesc
	}
	if pluginInfo.ServerURL != nil {
		updateMap[table.ServerURL.ColumnName().String()] = *pluginInfo.ServerURL
	}
	if pluginInfo.Manifest != nil {
		b, mErr := json.Marshal(pluginInfo.Manifest)
		if mErr != nil {
			return mErr
		}
		updateMap[table.Manifest.ColumnName().String()] = b
	}
	if pluginInfo.OpenapiDoc != nil {
		b, mErr := json.Marshal(pluginInfo.OpenapiDoc)
		if mErr != nil {
			return mErr
		}
		updateMap[table.OpenapiDoc.ColumnName().String()] = b
	}

	_, err = table.WithContext(ctx).
		Where(table.ID.Eq(pluginInfo.ID)).
		Updates(updateMap)
	if err != nil {
		return err
	}

	return nil
}

func (p *PluginDAO) DeleteWithTX(ctx context.Context, tx *query.QueryTx, pluginID int64) (err error) {
	table := tx.Plugin
	_, err = table.WithContext(ctx).
		Where(table.ID.Eq(pluginID)).
		Delete()
	if err != nil {
		return err
	}

	return nil
}
