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

	"github.com/newcoze/newcoze/backend/domain/mcp/entity"
	"github.com/newcoze/newcoze/backend/infra/idgen"
)

type serverModel struct {
	ID                   int64          `gorm:"column:id;primaryKey"`
	SpaceID              int64          `gorm:"column:space_id;not null"`
	Name                 string         `gorm:"column:name;not null"`
	Description          string         `gorm:"column:description;not null"`
	IconURI              string         `gorm:"column:icon_uri;not null"`
	Endpoint             string         `gorm:"column:endpoint;not null"`
	Transport            string         `gorm:"column:transport;not null"`
	AuthType             string         `gorm:"column:auth_type;not null"`
	AuthSecretCiphertext string         `gorm:"column:auth_secret_ciphertext;not null"`
	PassthroughHeaders   string         `gorm:"column:passthrough_headers;type:jsonb;not null"`
	TimeoutMs            int            `gorm:"column:timeout_ms;not null"`
	Status               int16          `gorm:"column:status;not null"`
	LastSyncedAt         int64          `gorm:"column:last_synced_at;not null"`
	LastSyncError        string         `gorm:"column:last_sync_error;not null"`
	CreatorID            int64          `gorm:"column:creator_id;not null"`
	CreatedAt            int64          `gorm:"column:created_at;not null"`
	UpdatedAt            int64          `gorm:"column:updated_at;not null"`
	DeletedAt            gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (*serverModel) TableName() string { return "mcp_server" }

type toolModel struct {
	ID           int64          `gorm:"column:id;primaryKey"`
	ServerID     int64          `gorm:"column:server_id;not null"`
	SpaceID      int64          `gorm:"column:space_id;not null"`
	Name         string         `gorm:"column:name;not null"`
	Description  string         `gorm:"column:description;not null"`
	InputSchema  string         `gorm:"column:input_schema;type:jsonb;not null"`
	OutputSchema string         `gorm:"column:output_schema;type:jsonb;not null"`
	Enabled      bool           `gorm:"column:enabled;not null"`
	CreatedAt    int64          `gorm:"column:created_at;not null"`
	UpdatedAt    int64          `gorm:"column:updated_at;not null"`
	DeletedAt    gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (*toolModel) TableName() string { return "mcp_tool" }

type Repository struct {
	db    *gorm.DB
	idGen idgen.IDGenerator
}

func NewRepository(db *gorm.DB, idGen idgen.IDGenerator) *Repository {
	return &Repository{db: db, idGen: idGen}
}

func toServerEntity(m *serverModel) *entity.Server {
	if m == nil {
		return nil
	}
	var ptHeaders []string
	if strings.TrimSpace(m.PassthroughHeaders) != "" {
		_ = json.Unmarshal([]byte(m.PassthroughHeaders), &ptHeaders)
	}
	return &entity.Server{
		ID:                   m.ID,
		SpaceID:              m.SpaceID,
		Name:                 m.Name,
		Description:          m.Description,
		IconURI:              m.IconURI,
		Endpoint:             m.Endpoint,
		Transport:            m.Transport,
		AuthType:             m.AuthType,
		AuthSecretCiphertext: m.AuthSecretCiphertext,
		PassthroughHeaders:   ptHeaders,
		TimeoutMs:            m.TimeoutMs,
		Status:               m.Status,
		LastSyncedAt:         m.LastSyncedAt,
		LastSyncError:        m.LastSyncError,
		CreatorID:            m.CreatorID,
		CreatedAt:            m.CreatedAt,
		UpdatedAt:            m.UpdatedAt,
	}
}

func toToolEntity(m *toolModel) *entity.Tool {
	if m == nil {
		return nil
	}
	inSchema := map[string]any{}
	if strings.TrimSpace(m.InputSchema) != "" {
		_ = json.Unmarshal([]byte(m.InputSchema), &inSchema)
	}
	outSchema := map[string]any{}
	if strings.TrimSpace(m.OutputSchema) != "" {
		_ = json.Unmarshal([]byte(m.OutputSchema), &outSchema)
	}
	return &entity.Tool{
		ID:           m.ID,
		ServerID:     m.ServerID,
		SpaceID:      m.SpaceID,
		Name:         m.Name,
		Description:  m.Description,
		InputSchema:  inSchema,
		OutputSchema: outSchema,
		Enabled:      m.Enabled,
		CreatedAt:    m.CreatedAt,
		UpdatedAt:    m.UpdatedAt,
	}
}

func marshalJSONOrDefault(v any, fallback string) string {
	if v == nil {
		return fallback
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) == 0 || string(b) == "null" {
		return fallback
	}
	return string(b)
}

func (r *Repository) GenID(ctx context.Context) (int64, error) {
	return r.idGen.GenID(ctx)
}

func (r *Repository) CreateServer(ctx context.Context, srv *entity.Server) (*entity.Server, error) {
	if srv.ID == 0 {
		id, err := r.idGen.GenID(ctx)
		if err != nil {
			return nil, err
		}
		srv.ID = id
	}
	now := time.Now().UnixMilli()
	if srv.CreatedAt == 0 {
		srv.CreatedAt = now
	}
	srv.UpdatedAt = now
	m := &serverModel{
		ID:                   srv.ID,
		SpaceID:              srv.SpaceID,
		Name:                 srv.Name,
		Description:          srv.Description,
		IconURI:              srv.IconURI,
		Endpoint:             srv.Endpoint,
		Transport:            srv.Transport,
		AuthType:             srv.AuthType,
		AuthSecretCiphertext: srv.AuthSecretCiphertext,
		PassthroughHeaders:   marshalJSONOrDefault(srv.PassthroughHeaders, "[]"),
		TimeoutMs:            srv.TimeoutMs,
		Status:               srv.Status,
		LastSyncedAt:         srv.LastSyncedAt,
		LastSyncError:        srv.LastSyncError,
		CreatorID:            srv.CreatorID,
		CreatedAt:            srv.CreatedAt,
		UpdatedAt:            srv.UpdatedAt,
	}
	if err := r.db.WithContext(ctx).Create(m).Error; err != nil {
		return nil, err
	}
	return toServerEntity(m), nil
}

func (r *Repository) UpdateServer(ctx context.Context, srv *entity.Server) (*entity.Server, error) {
	srv.UpdatedAt = time.Now().UnixMilli()
	updates := map[string]any{
		"name":                   srv.Name,
		"description":            srv.Description,
		"icon_uri":               srv.IconURI,
		"endpoint":               srv.Endpoint,
		"transport":              srv.Transport,
		"auth_type":              srv.AuthType,
		"auth_secret_ciphertext": srv.AuthSecretCiphertext,
		"passthrough_headers":    marshalJSONOrDefault(srv.PassthroughHeaders, "[]"),
		"timeout_ms":             srv.TimeoutMs,
		"status":                 srv.Status,
		"last_synced_at":         srv.LastSyncedAt,
		"last_sync_error":        srv.LastSyncError,
		"updated_at":             srv.UpdatedAt,
	}
	if err := r.db.WithContext(ctx).Model(&serverModel{}).Where("id = ? AND deleted_at IS NULL", srv.ID).Updates(updates).Error; err != nil {
		return nil, err
	}
	return r.GetServer(ctx, srv.ID)
}

func (r *Repository) UpdateSyncStatus(ctx context.Context, serverID int64, syncedAt int64, syncErr string) error {
	return r.db.WithContext(ctx).Model(&serverModel{}).
		Where("id = ? AND deleted_at IS NULL", serverID).
		Updates(map[string]any{
			"last_synced_at":  syncedAt,
			"last_sync_error": syncErr,
			"updated_at":      time.Now().UnixMilli(),
		}).Error
}

func (r *Repository) SetServerStatus(ctx context.Context, serverID int64, status int16) error {
	return r.db.WithContext(ctx).Model(&serverModel{}).
		Where("id = ? AND deleted_at IS NULL", serverID).
		Updates(map[string]any{
			"status":     status,
			"updated_at": time.Now().UnixMilli(),
		}).Error
}

func (r *Repository) DeleteServer(ctx context.Context, serverID int64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("server_id = ?", serverID).Delete(&toolModel{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", serverID).Delete(&serverModel{}).Error
	})
}

func (r *Repository) GetServer(ctx context.Context, serverID int64) (*entity.Server, error) {
	var m serverModel
	err := r.db.WithContext(ctx).Where("id = ?", serverID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	srv := toServerEntity(&m)
	var cnt int64
	_ = r.db.WithContext(ctx).Model(&toolModel{}).Where("server_id = ?", serverID).Count(&cnt).Error
	srv.ToolCount = cnt
	return srv, nil
}

func (r *Repository) MGetServers(ctx context.Context, ids []int64) ([]*entity.Server, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []*serverModel
	if err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	counts, _ := r.countToolsByServerIDs(ctx, ids)
	out := make([]*entity.Server, 0, len(rows))
	for _, m := range rows {
		e := toServerEntity(m)
		e.ToolCount = counts[m.ID]
		out = append(out, e)
	}
	return out, nil
}

func (r *Repository) ListServers(ctx context.Context, spaceID int64, keyword string, enabledOnly bool) ([]*entity.Server, error) {
	q := r.db.WithContext(ctx).Model(&serverModel{}).Where("space_id = ?", spaceID)
	if kw := strings.TrimSpace(keyword); kw != "" {
		q = q.Where("name ILIKE ?", "%"+kw+"%")
	}
	if enabledOnly {
		q = q.Where("status = ?", entity.StatusEnabled)
	}
	var rows []*serverModel
	if err := q.Order("updated_at DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, m := range rows {
		ids = append(ids, m.ID)
	}
	counts, _ := r.countToolsByServerIDs(ctx, ids)
	out := make([]*entity.Server, 0, len(rows))
	for _, m := range rows {
		e := toServerEntity(m)
		e.ToolCount = counts[m.ID]
		out = append(out, e)
	}
	return out, nil
}

func (r *Repository) countToolsByServerIDs(ctx context.Context, serverIDs []int64) (map[int64]int64, error) {
	out := make(map[int64]int64, len(serverIDs))
	if len(serverIDs) == 0 {
		return out, nil
	}
	type row struct {
		ServerID int64 `gorm:"column:server_id"`
		Total    int64 `gorm:"column:total"`
	}
	var rows []row
	if err := r.db.WithContext(ctx).
		Raw("SELECT server_id, COUNT(*) AS total FROM mcp_tool WHERE server_id IN ? AND deleted_at IS NULL GROUP BY server_id", serverIDs).
		Scan(&rows).Error; err != nil {
		return out, err
	}
	for _, item := range rows {
		out[item.ServerID] = item.Total
	}
	return out, nil
}

func (r *Repository) ListTools(ctx context.Context, serverID int64) ([]*entity.Tool, error) {
	var rows []*toolModel
	if err := r.db.WithContext(ctx).
		Where("server_id = ?", serverID).
		Order("name ASC, id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*entity.Tool, 0, len(rows))
	for _, m := range rows {
		out = append(out, toToolEntity(m))
	}
	return out, nil
}

func (r *Repository) ListToolsByServerIDs(ctx context.Context, serverIDs []int64, enabledOnly bool) ([]*entity.Tool, error) {
	if len(serverIDs) == 0 {
		return nil, nil
	}
	q := r.db.WithContext(ctx).Where("server_id IN ?", serverIDs)
	if enabledOnly {
		q = q.Where("enabled = ?", true)
	}
	var rows []*toolModel
	if err := q.Order("name ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*entity.Tool, 0, len(rows))
	for _, m := range rows {
		out = append(out, toToolEntity(m))
	}
	return out, nil
}

func (r *Repository) GetTool(ctx context.Context, toolID int64) (*entity.Tool, error) {
	var m toolModel
	err := r.db.WithContext(ctx).Where("id = ?", toolID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toToolEntity(&m), nil
}

func (r *Repository) MGetTools(ctx context.Context, toolIDs []int64) ([]*entity.Tool, error) {
	if len(toolIDs) == 0 {
		return nil, nil
	}
	var rows []*toolModel
	if err := r.db.WithContext(ctx).Where("id IN ?", toolIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*entity.Tool, 0, len(rows))
	for _, m := range rows {
		out = append(out, toToolEntity(m))
	}
	return out, nil
}

func (r *Repository) SetToolEnabled(ctx context.Context, toolID int64, enabled bool) error {
	return r.db.WithContext(ctx).Model(&toolModel{}).
		Where("id = ? AND deleted_at IS NULL", toolID).
		Updates(map[string]any{
			"enabled":    enabled,
			"updated_at": time.Now().UnixMilli(),
		}).Error
}

// UpsertTools synchronizes tool definitions for serverID while preserving existing tool IDs by name.
// Tools absent from incoming are soft-deleted unless present in keepDisabledIDs, in which case they are disabled.
func (r *Repository) UpsertTools(ctx context.Context, spaceID, serverID int64, incoming []*entity.Tool, keepDisabledIDs map[int64]bool) (added, updated, removed int, err error) {
	existing, err := r.ListTools(ctx, serverID)
	if err != nil {
		return 0, 0, 0, err
	}
	byName := make(map[string]*entity.Tool, len(existing))
	for _, t := range existing {
		byName[t.Name] = t
	}
	incomingNames := make(map[string]bool, len(incoming))
	now := time.Now().UnixMilli()

	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, item := range incoming {
			incomingNames[item.Name] = true
			inJSON := marshalJSONOrDefault(item.InputSchema, "{}")
			outJSON := marshalJSONOrDefault(item.OutputSchema, "{}")

			if prev, ok := byName[item.Name]; ok {
				if prev.Description == item.Description &&
					marshalJSONOrDefault(prev.InputSchema, "{}") == inJSON &&
					marshalJSONOrDefault(prev.OutputSchema, "{}") == outJSON {
					continue
				}
				if err := tx.Model(&toolModel{}).
					Where("id = ?", prev.ID).
					Updates(map[string]any{
						"description":   item.Description,
						"input_schema":  inJSON,
						"output_schema": outJSON,
						"updated_at":    now,
					}).Error; err != nil {
					return err
				}
				updated++
			} else {
				id, idErr := r.idGen.GenID(ctx)
				if idErr != nil {
					return idErr
				}
				m := &toolModel{
					ID:           id,
					ServerID:     serverID,
					SpaceID:      spaceID,
					Name:         item.Name,
					Description:  item.Description,
					InputSchema:  inJSON,
					OutputSchema: outJSON,
					Enabled:      true,
					CreatedAt:    now,
					UpdatedAt:    now,
				}
				if err := tx.Create(m).Error; err != nil {
					return err
				}
				added++
			}
		}

		for _, prev := range existing {
			if incomingNames[prev.Name] {
				continue
			}
			if keepDisabledIDs[prev.ID] {
				if err := tx.Model(&toolModel{}).
					Where("id = ?", prev.ID).
					Updates(map[string]any{
						"enabled":    false,
						"updated_at": now,
					}).Error; err != nil {
					return err
				}
				continue
			}
			if err := tx.Where("id = ?", prev.ID).Delete(&toolModel{}).Error; err != nil {
				return err
			}
			removed++
		}
		return nil
	})
	return added, updated, removed, err
}
