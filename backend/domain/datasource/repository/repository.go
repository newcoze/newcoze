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

package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/datasource/entity"
	"github.com/newcoze/newcoze/backend/infra/extdb"
	"github.com/newcoze/newcoze/backend/infra/idgen"
)

type connModel struct {
	ID             int64          `gorm:"column:id;primaryKey"`
	SpaceID        int64          `gorm:"column:space_id;not null"`
	Name           string         `gorm:"column:name;not null"`
	Description    string         `gorm:"column:description;not null"`
	IconURI        string         `gorm:"column:icon_uri;not null"`
	DBType         string         `gorm:"column:db_type;not null"`
	Host           string         `gorm:"column:host;not null"`
	Port           int            `gorm:"column:port;not null"`
	DatabaseName   string         `gorm:"column:database_name;not null"`
	Username       string         `gorm:"column:username;not null"`
	PasswordCipher string         `gorm:"column:password_cipher;not null"`
	Options        string         `gorm:"column:options;type:jsonb;not null"`
	CreatorID      int64          `gorm:"column:creator_id;not null"`
	CreatedAt      int64          `gorm:"column:created_at;not null"`
	UpdatedAt      int64          `gorm:"column:updated_at;not null"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (*connModel) TableName() string { return "datasource_connection" }

type tableModel struct {
	ID           int64          `gorm:"column:id;primaryKey"`
	ConnectionID int64          `gorm:"column:connection_id;not null"`
	SpaceID      int64          `gorm:"column:space_id;not null"`
	SchemaName   string         `gorm:"column:schema_name;not null"`
	TableNameCol string         `gorm:"column:table_name;not null"`
	Description  string         `gorm:"column:description;not null"`
	CreatedAt    int64          `gorm:"column:created_at;not null"`
	UpdatedAt    int64          `gorm:"column:updated_at;not null"`
	DeletedAt    gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (*tableModel) TableName() string { return "datasource_table" }

type Repository struct {
	db    *gorm.DB
	idGen idgen.IDGenerator
}

func NewRepository(db *gorm.DB, idGen idgen.IDGenerator) *Repository {
	return &Repository{db: db, idGen: idGen}
}

func connToEntity(m *connModel) *entity.Connection {
	if m == nil {
		return nil
	}
	var opts extdb.ConnOptions
	if strings.TrimSpace(m.Options) != "" {
		_ = json.Unmarshal([]byte(m.Options), &opts)
	}
	return &entity.Connection{
		ID:             m.ID,
		SpaceID:        m.SpaceID,
		Name:           m.Name,
		Description:    m.Description,
		IconURI:        m.IconURI,
		DBType:         extdb.DBType(m.DBType),
		Host:           m.Host,
		Port:           m.Port,
		DatabaseName:   m.DatabaseName,
		Username:       m.Username,
		PasswordCipher: m.PasswordCipher,
		Options:        opts,
		CreatorID:      m.CreatorID,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
	}
}

func tableToEntity(m *tableModel) *entity.SelectedTable {
	if m == nil {
		return nil
	}
	return &entity.SelectedTable{
		ID:           m.ID,
		ConnectionID: m.ConnectionID,
		SpaceID:      m.SpaceID,
		SchemaName:   m.SchemaName,
		TableName:    m.TableNameCol,
		Description:  m.Description,
		CreatedAt:    m.CreatedAt,
		UpdatedAt:    m.UpdatedAt,
	}
}

func (r *Repository) CreateConnection(ctx context.Context, c *entity.Connection) (*entity.Connection, error) {
	id, err := r.idGen.GenID(ctx)
	if err != nil {
		return nil, err
	}
	optsBytes, _ := json.Marshal(c.Options)
	now := time.Now().UnixMilli()
	m := &connModel{
		ID:             id,
		SpaceID:        c.SpaceID,
		Name:           c.Name,
		Description:    c.Description,
		IconURI:        c.IconURI,
		DBType:         string(c.DBType),
		Host:           c.Host,
		Port:           c.Port,
		DatabaseName:   c.DatabaseName,
		Username:       c.Username,
		PasswordCipher: c.PasswordCipher,
		Options:        string(optsBytes),
		CreatorID:      c.CreatorID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := r.db.WithContext(ctx).Create(m).Error; err != nil {
		return nil, err
	}
	return connToEntity(m), nil
}

func (r *Repository) UpdateConnection(ctx context.Context, c *entity.Connection) (*entity.Connection, error) {
	optsBytes, _ := json.Marshal(c.Options)
	now := time.Now().UnixMilli()
	updates := map[string]any{
		"name":            c.Name,
		"description":     c.Description,
		"db_type":         string(c.DBType),
		"host":            c.Host,
		"port":            c.Port,
		"database_name":   c.DatabaseName,
		"username":        c.Username,
		"password_cipher": c.PasswordCipher,
		"options":         string(optsBytes),
		"updated_at":      now,
	}
	if c.IconURI != "" {
		updates["icon_uri"] = c.IconURI
	}
	res := r.db.WithContext(ctx).Model(&connModel{}).Where("id = ? AND deleted_at IS NULL", c.ID).Updates(updates)
	if res.Error != nil {
		return nil, res.Error
	}
	return r.GetConnection(ctx, c.ID)
}

func (r *Repository) GetConnection(ctx context.Context, id int64) (*entity.Connection, error) {
	var m connModel
	err := r.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", id).First(&m).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	out := connToEntity(&m)
	var cnt int64
	_ = r.db.WithContext(ctx).Model(&tableModel{}).
		Where("connection_id = ? AND deleted_at IS NULL", id).
		Count(&cnt).Error
	out.TableCount = cnt
	return out, nil
}

func (r *Repository) MGetConnections(ctx context.Context, ids []int64) ([]*entity.Connection, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []connModel
	if err := r.db.WithContext(ctx).Where("id IN ? AND deleted_at IS NULL", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	counts, _ := r.countTablesByConnIDs(ctx, ids)
	out := make([]*entity.Connection, 0, len(rows))
	for i := range rows {
		e := connToEntity(&rows[i])
		e.TableCount = counts[e.ID]
		out = append(out, e)
	}
	return out, nil
}

func (r *Repository) ListConnections(ctx context.Context, spaceID int64, keyword string, page, pageSize int) ([]*entity.Connection, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	q := r.db.WithContext(ctx).Model(&connModel{}).Where("space_id = ? AND deleted_at IS NULL", spaceID)
	if kw := strings.TrimSpace(keyword); kw != "" {
		q = q.Where("name ILIKE ?", "%"+kw+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []connModel
	if err := q.Order("updated_at DESC, id DESC").Limit(pageSize).Offset((page - 1) * pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	counts, _ := r.countTablesByConnIDs(ctx, ids)
	out := make([]*entity.Connection, 0, len(rows))
	for i := range rows {
		e := connToEntity(&rows[i])
		e.TableCount = counts[e.ID]
		out = append(out, e)
	}
	return out, total, nil
}

func (r *Repository) countTablesByConnIDs(ctx context.Context, connIDs []int64) (map[int64]int64, error) {
	out := make(map[int64]int64, len(connIDs))
	if len(connIDs) == 0 {
		return out, nil
	}
	type row struct {
		ConnectionID int64 `gorm:"column:connection_id"`
		Total        int64 `gorm:"column:total"`
	}
	var rows []row
	err := r.db.WithContext(ctx).
		Raw("SELECT connection_id, COUNT(*) AS total FROM datasource_table WHERE connection_id IN ? AND deleted_at IS NULL GROUP BY connection_id", connIDs).
		Scan(&rows).Error
	if err != nil {
		return out, err
	}
	for _, rw := range rows {
		out[rw.ConnectionID] = rw.Total
	}
	return out, nil
}

func (r *Repository) DeleteConnection(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("connection_id = ? AND deleted_at IS NULL", id).Delete(&tableModel{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ? AND deleted_at IS NULL", id).Delete(&connModel{}).Error
	})
}

func (r *Repository) SelectTables(ctx context.Context, connID, spaceID int64, items []entity.SelectedTable) ([]*entity.SelectedTable, error) {
	if len(items) == 0 {
		return nil, nil
	}
	existing, err := r.ListTablesByConnection(ctx, connID)
	if err != nil {
		return nil, err
	}
	type key struct{ schema, name string }
	byKey := make(map[key]*entity.SelectedTable, len(existing))
	for _, e := range existing {
		byKey[key{e.SchemaName, e.TableName}] = e
	}

	var toCreate []entity.SelectedTable
	var result []*entity.SelectedTable
	for _, it := range items {
		k := key{strings.TrimSpace(it.SchemaName), strings.TrimSpace(it.TableName)}
		if k.name == "" {
			continue
		}
		if ex, ok := byKey[k]; ok {
			result = append(result, ex)
			continue
		}
		toCreate = append(toCreate, entity.SelectedTable{
			ConnectionID: connID,
			SpaceID:      spaceID,
			SchemaName:   k.schema,
			TableName:    k.name,
			Description:  it.Description,
		})
	}
	if len(toCreate) > 0 {
		ids, err := r.idGen.GenMultiIDs(ctx, len(toCreate))
		if err != nil {
			return nil, err
		}
		now := time.Now().UnixMilli()
		models := make([]tableModel, 0, len(toCreate))
		for i, tc := range toCreate {
			models = append(models, tableModel{
				ID:           ids[i],
				ConnectionID: tc.ConnectionID,
				SpaceID:      tc.SpaceID,
				SchemaName:   tc.SchemaName,
				TableNameCol: tc.TableName,
				Description:  tc.Description,
				CreatedAt:    now,
				UpdatedAt:    now,
			})
		}
		if err := r.db.WithContext(ctx).Create(&models).Error; err != nil {
			return nil, err
		}
		for i := range models {
			result = append(result, tableToEntity(&models[i]))
		}
	}
	return result, nil
}

func (r *Repository) UnselectTable(ctx context.Context, tableID int64) error {
	return r.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", tableID).Delete(&tableModel{}).Error
}

func (r *Repository) GetTable(ctx context.Context, tableID int64) (*entity.SelectedTable, error) {
	var m tableModel
	err := r.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", tableID).First(&m).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return tableToEntity(&m), nil
}

func (r *Repository) MGetTables(ctx context.Context, tableIDs []int64) ([]*entity.SelectedTable, error) {
	if len(tableIDs) == 0 {
		return nil, nil
	}
	var rows []tableModel
	if err := r.db.WithContext(ctx).Where("id IN ? AND deleted_at IS NULL", tableIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*entity.SelectedTable, 0, len(rows))
	for i := range rows {
		out = append(out, tableToEntity(&rows[i]))
	}
	return out, nil
}

func (r *Repository) ListTablesByConnection(ctx context.Context, connID int64) ([]*entity.SelectedTable, error) {
	var rows []tableModel
	if err := r.db.WithContext(ctx).
		Where("connection_id = ? AND deleted_at IS NULL", connID).
		Order("schema_name ASC, table_name ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*entity.SelectedTable, 0, len(rows))
	for i := range rows {
		out = append(out, tableToEntity(&rows[i]))
	}
	return out, nil
}

func (r *Repository) ListTablesBySpace(ctx context.Context, spaceID int64) ([]*entity.SelectedTable, error) {
	var rows []tableModel
	if err := r.db.WithContext(ctx).
		Where("space_id = ? AND deleted_at IS NULL", spaceID).
		Order("connection_id ASC, schema_name ASC, table_name ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*entity.SelectedTable, 0, len(rows))
	for i := range rows {
		out = append(out, tableToEntity(&rows[i]))
	}
	return out, nil
}
