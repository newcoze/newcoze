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
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/newcoze/newcoze/backend/domain/filebox/entity"
)

type fileBoxModel struct {
	ID          int64          `gorm:"column:id;primaryKey"`
	SpaceID     int64          `gorm:"column:space_id;not null"`
	Slug        string         `gorm:"column:slug;not null"`
	Name        string         `gorm:"column:name;not null"`
	Description string         `gorm:"column:description;not null"`
	IconURI     string         `gorm:"column:icon_uri;not null"`
	QuotaBytes  int64          `gorm:"column:quota_bytes;not null"`
	UsedBytes   int64          `gorm:"column:used_bytes;not null"`
	FileCount   int            `gorm:"column:file_count;not null"`
	CreatorID   int64          `gorm:"column:creator_id;not null"`
	CreatedAt   int64          `gorm:"column:created_at;not null"`
	UpdatedAt   int64          `gorm:"column:updated_at;not null"`
	DeletedAt   gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (*fileBoxModel) TableName() string { return "file_box" }

type fileBoxEntryModel struct {
	ID          int64  `gorm:"column:id;primaryKey"`
	BoxID       int64  `gorm:"column:box_id;not null"`
	SpaceID     int64  `gorm:"column:space_id;not null"`
	Path        string `gorm:"column:path;not null"`
	ContentType string `gorm:"column:content_type;not null"`
	SizeBytes   int64  `gorm:"column:size_bytes;not null"`
	SHA256      string `gorm:"column:sha256;not null"`
	ObjectKey   string `gorm:"column:object_key;not null"`
	IsText      bool   `gorm:"column:is_text;not null"`
	CreatorID   int64  `gorm:"column:creator_id;not null"`
	CreatedAt   int64  `gorm:"column:created_at;not null"`
	UpdatedAt   int64  `gorm:"column:updated_at;not null"`
}

func (*fileBoxEntryModel) TableName() string { return "file_box_entry" }

type ListFilter struct {
	SpaceID  int64
	Keyword  string
	Page     int
	PageSize int
}

type Repository interface {
	CreateBox(ctx context.Context, b *entity.FileBox) error
	GetBox(ctx context.Context, id int64) (*entity.FileBox, error)
	GetBoxBySlug(ctx context.Context, spaceID int64, slug string) (*entity.FileBox, error)
	MGetBoxes(ctx context.Context, ids []int64) ([]*entity.FileBox, error)
	ListBoxes(ctx context.Context, filter ListFilter) ([]*entity.FileBox, int64, error)
	UpdateBox(ctx context.Context, b *entity.FileBox) error
	SoftDeleteBox(ctx context.Context, id int64) error

	ListEntries(ctx context.Context, boxID int64) ([]*entity.FileBoxEntry, error)
	GetEntry(ctx context.Context, boxID int64, filePath string) (*entity.FileBoxEntry, error)
	UpsertEntries(ctx context.Context, boxID int64, entries []*entity.FileBoxEntry) error
	DeleteEntry(ctx context.Context, boxID int64, filePath string) error
	DeletePrefix(ctx context.Context, boxID int64, prefix string) (int64, error)
	RenameEntry(ctx context.Context, boxID int64, oldPath, newPath string) error
	RenamePrefix(ctx context.Context, boxID int64, oldPrefix, newPrefix string) (int64, error)
	RefreshBoxStats(ctx context.Context, boxID int64) (int, int64, error)
	HasBlobBySHA256(ctx context.Context, sha256 string) (string, bool, error)
}

type repoImpl struct {
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &repoImpl{db: db}
}

func toBoxEntity(m *fileBoxModel) *entity.FileBox {
	if m == nil {
		return nil
	}
	return &entity.FileBox{
		ID:          m.ID,
		SpaceID:     m.SpaceID,
		Slug:        m.Slug,
		Name:        m.Name,
		Description: m.Description,
		IconURI:     m.IconURI,
		QuotaBytes:  m.QuotaBytes,
		UsedBytes:   m.UsedBytes,
		FileCount:   m.FileCount,
		CreatorID:   m.CreatorID,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
}

func toEntryEntity(m *fileBoxEntryModel) *entity.FileBoxEntry {
	if m == nil {
		return nil
	}
	return &entity.FileBoxEntry{
		ID:          m.ID,
		BoxID:       m.BoxID,
		SpaceID:     m.SpaceID,
		Path:        m.Path,
		ContentType: m.ContentType,
		SizeBytes:   m.SizeBytes,
		SHA256:      m.SHA256,
		ObjectKey:   m.ObjectKey,
		IsText:      m.IsText,
		CreatorID:   m.CreatorID,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
}

func (r *repoImpl) CreateBox(ctx context.Context, b *entity.FileBox) error {
	m := &fileBoxModel{
		ID:          b.ID,
		SpaceID:     b.SpaceID,
		Slug:        b.Slug,
		Name:        b.Name,
		Description: b.Description,
		IconURI:     b.IconURI,
		QuotaBytes:  b.QuotaBytes,
		UsedBytes:   b.UsedBytes,
		FileCount:   b.FileCount,
		CreatorID:   b.CreatorID,
		CreatedAt:   b.CreatedAt,
		UpdatedAt:   b.UpdatedAt,
	}
	return r.db.WithContext(ctx).Create(m).Error
}

func (r *repoImpl) GetBox(ctx context.Context, id int64) (*entity.FileBox, error) {
	var m fileBoxModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toBoxEntity(&m), nil
}

func (r *repoImpl) GetBoxBySlug(ctx context.Context, spaceID int64, slug string) (*entity.FileBox, error) {
	var m fileBoxModel
	err := r.db.WithContext(ctx).Where("space_id = ? AND slug = ?", spaceID, slug).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toBoxEntity(&m), nil
}

func (r *repoImpl) MGetBoxes(ctx context.Context, ids []int64) ([]*entity.FileBox, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var models []fileBoxModel
	if err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&models).Error; err != nil {
		return nil, err
	}
	out := make([]*entity.FileBox, 0, len(models))
	for i := range models {
		out = append(out, toBoxEntity(&models[i]))
	}
	return out, nil
}

func (r *repoImpl) ListBoxes(ctx context.Context, filter ListFilter) ([]*entity.FileBox, int64, error) {
	q := r.db.WithContext(ctx).Model(&fileBoxModel{}).Where("space_id = ?", filter.SpaceID)
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("(name ILIKE ? OR slug ILIKE ?)", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, pageSize := filter.Page, filter.PageSize
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	var models []fileBoxModel
	if err := q.Order("updated_at DESC, id DESC").Limit(pageSize).Offset((page - 1) * pageSize).Find(&models).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*entity.FileBox, 0, len(models))
	for i := range models {
		out = append(out, toBoxEntity(&models[i]))
	}
	return out, total, nil
}

func (r *repoImpl) UpdateBox(ctx context.Context, b *entity.FileBox) error {
	return r.db.WithContext(ctx).Model(&fileBoxModel{}).
		Where("id = ?", b.ID).
		Updates(map[string]any{
			"slug":        b.Slug,
			"name":        b.Name,
			"description": b.Description,
			"icon_uri":    b.IconURI,
			"quota_bytes": b.QuotaBytes,
			"updated_at":  b.UpdatedAt,
		}).Error
}

func (r *repoImpl) SoftDeleteBox(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&fileBoxModel{}).Error
}

func (r *repoImpl) ListEntries(ctx context.Context, boxID int64) ([]*entity.FileBoxEntry, error) {
	var models []fileBoxEntryModel
	if err := r.db.WithContext(ctx).Where("box_id = ?", boxID).Order("path ASC").Find(&models).Error; err != nil {
		return nil, err
	}
	out := make([]*entity.FileBoxEntry, 0, len(models))
	for i := range models {
		out = append(out, toEntryEntity(&models[i]))
	}
	return out, nil
}

func (r *repoImpl) GetEntry(ctx context.Context, boxID int64, filePath string) (*entity.FileBoxEntry, error) {
	var m fileBoxEntryModel
	err := r.db.WithContext(ctx).Where("box_id = ? AND path = ?", boxID, filePath).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toEntryEntity(&m), nil
}

func (r *repoImpl) UpsertEntries(ctx context.Context, boxID int64, entries []*entity.FileBoxEntry) error {
	if len(entries) == 0 {
		return nil
	}
	models := make([]fileBoxEntryModel, 0, len(entries))
	for _, e := range entries {
		models = append(models, fileBoxEntryModel{
			ID:          e.ID,
			BoxID:       boxID,
			SpaceID:     e.SpaceID,
			Path:        e.Path,
			ContentType: e.ContentType,
			SizeBytes:   e.SizeBytes,
			SHA256:      e.SHA256,
			ObjectKey:   e.ObjectKey,
			IsText:      e.IsText,
			CreatorID:   e.CreatorID,
			CreatedAt:   e.CreatedAt,
			UpdatedAt:   e.UpdatedAt,
		})
	}
	return r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "box_id"}, {Name: "path"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"content_type", "size_bytes", "sha256", "object_key", "is_text", "updated_at",
			}),
		}).
		Create(&models).Error
}

func (r *repoImpl) DeleteEntry(ctx context.Context, boxID int64, filePath string) error {
	return r.db.WithContext(ctx).
		Where("box_id = ? AND path = ?", boxID, filePath).
		Delete(&fileBoxEntryModel{}).Error
}

func (r *repoImpl) DeletePrefix(ctx context.Context, boxID int64, prefix string) (int64, error) {
	p := strings.TrimSuffix(prefix, "/") + "/"
	res := r.db.WithContext(ctx).
		Where("box_id = ? AND (path = ? OR path LIKE ?)", boxID, strings.TrimSuffix(prefix, "/"), p+"%").
		Delete(&fileBoxEntryModel{})
	return res.RowsAffected, res.Error
}

func (r *repoImpl) RenameEntry(ctx context.Context, boxID int64, oldPath, newPath string) error {
	return r.db.WithContext(ctx).Model(&fileBoxEntryModel{}).
		Where("box_id = ? AND path = ?", boxID, oldPath).
		Updates(map[string]any{
			"path":       newPath,
			"updated_at": time.Now().UnixMilli(),
		}).Error
}

func (r *repoImpl) RenamePrefix(ctx context.Context, boxID int64, oldPrefix, newPrefix string) (int64, error) {
	oldDir := strings.TrimSuffix(oldPrefix, "/") + "/"
	newDir := strings.TrimSuffix(newPrefix, "/") + "/"
	var entries []fileBoxEntryModel
	if err := r.db.WithContext(ctx).
		Where("box_id = ? AND path LIKE ?", boxID, oldDir+"%").
		Find(&entries).Error; err != nil {
		return 0, err
	}
	if len(entries) == 0 {
		return 0, nil
	}
	now := time.Now().UnixMilli()
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, e := range entries {
			nextPath := newDir + strings.TrimPrefix(e.Path, oldDir)
			if err := tx.Model(&fileBoxEntryModel{}).
				Where("id = ?", e.ID).
				Updates(map[string]any{"path": nextPath, "updated_at": now}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return int64(len(entries)), err
}

func (r *repoImpl) RefreshBoxStats(ctx context.Context, boxID int64) (int, int64, error) {
	var agg struct {
		Cnt   int   `gorm:"column:cnt"`
		Total int64 `gorm:"column:total"`
	}
	if err := r.db.WithContext(ctx).
		Raw("SELECT COUNT(*)::int AS cnt, COALESCE(SUM(size_bytes), 0)::bigint AS total FROM file_box_entry WHERE box_id = ?", boxID).
		Scan(&agg).Error; err != nil {
		return 0, 0, err
	}
	err := r.db.WithContext(ctx).Model(&fileBoxModel{}).
		Where("id = ?", boxID).
		Updates(map[string]any{
			"file_count": agg.Cnt,
			"used_bytes": agg.Total,
			"updated_at": time.Now().UnixMilli(),
		}).Error
	return agg.Cnt, agg.Total, err
}

func (r *repoImpl) HasBlobBySHA256(ctx context.Context, sha256Hex string) (string, bool, error) {
	var objKey string
	err := r.db.WithContext(ctx).
		Raw("SELECT object_key FROM file_box_entry WHERE sha256 = ? LIMIT 1", sha256Hex).
		Scan(&objKey).Error
	if err != nil {
		return "", false, err
	}
	return objKey, objKey != "", nil
}
