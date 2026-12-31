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

	"github.com/newcoze/newcoze/backend/domain/skill/entity"
	"github.com/newcoze/newcoze/backend/infra/idgen"
)

type skillModel struct {
	ID            int64          `gorm:"column:id;primaryKey"`
	SpaceID       int64          `gorm:"column:space_id;not null"`
	Slug          string         `gorm:"column:slug;not null"`
	Name          string         `gorm:"column:name;not null"`
	Description   string         `gorm:"column:description;not null"`
	IconURI       string         `gorm:"column:icon_uri;not null"`
	Frontmatter   string         `gorm:"column:frontmatter;type:jsonb;not null"`
	Status        int16          `gorm:"column:status;not null"`
	LatestVersion string         `gorm:"column:latest_version;not null"`
	PublishedAt   int64          `gorm:"column:published_at;not null"`
	FileCount     int            `gorm:"column:file_count;not null"`
	CreatorID     int64          `gorm:"column:creator_id;not null"`
	CreatedAt     int64          `gorm:"column:created_at;not null"`
	UpdatedAt     int64          `gorm:"column:updated_at;not null"`
	DeletedAt     gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (*skillModel) TableName() string { return "skill" }

type skillFileModel struct {
	ID          int64  `gorm:"column:id;primaryKey"`
	SkillID     int64  `gorm:"column:skill_id;not null"`
	SpaceID     int64  `gorm:"column:space_id;not null"`
	Path        string `gorm:"column:path;not null"`
	Category    string `gorm:"column:category;not null"`
	ContentType string `gorm:"column:content_type;not null"`
	SizeBytes   int64  `gorm:"column:size_bytes;not null"`
	SHA256      string `gorm:"column:sha256;not null"`
	IsBinary    bool   `gorm:"column:is_binary;not null"`
	Content     string `gorm:"column:content;not null"`
	ObjectKey   string `gorm:"column:object_key;not null"`
	CreatedAt   int64  `gorm:"column:created_at;not null"`
	UpdatedAt   int64  `gorm:"column:updated_at;not null"`
}

func (*skillFileModel) TableName() string { return "skill_file" }

type skillVersionModel struct {
	ID            int64  `gorm:"column:id;primaryKey"`
	SkillID       int64  `gorm:"column:skill_id;not null"`
	SpaceID       int64  `gorm:"column:space_id;not null"`
	Version       string `gorm:"column:version;not null"`
	ReleaseNote   string `gorm:"column:release_note;not null"`
	Name          string `gorm:"column:name;not null"`
	Description   string `gorm:"column:description;not null"`
	Frontmatter   string `gorm:"column:frontmatter;type:jsonb;not null"`
	FilesSnapshot string `gorm:"column:files_snapshot;type:jsonb;not null"`
	Status        int16  `gorm:"column:status;not null"`
	PublisherID   int64  `gorm:"column:publisher_id;not null"`
	CreatedAt     int64  `gorm:"column:created_at;not null"`
}

func (*skillVersionModel) TableName() string { return "skill_version" }

type Repository struct {
	db    *gorm.DB
	idGen idgen.IDGenerator
}

func NewRepository(db *gorm.DB, idGen idgen.IDGenerator) *Repository {
	return &Repository{db: db, idGen: idGen}
}

func marshalJSONOrDefault(v any, def string) string {
	if v == nil {
		return def
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) == 0 || string(b) == "null" {
		return def
	}
	return string(b)
}

func toSkillEntity(m *skillModel) *entity.Skill {
	if m == nil {
		return nil
	}
	var fm *entity.Frontmatter
	if strings.TrimSpace(m.Frontmatter) != "" && strings.TrimSpace(m.Frontmatter) != "{}" {
		var parsed entity.Frontmatter
		if err := json.Unmarshal([]byte(m.Frontmatter), &parsed); err == nil {
			fm = &parsed
		}
	}
	return &entity.Skill{
		ID:            m.ID,
		SpaceID:       m.SpaceID,
		Slug:          m.Slug,
		Name:          m.Name,
		Description:   m.Description,
		IconURI:       m.IconURI,
		Frontmatter:   fm,
		Status:        m.Status,
		LatestVersion: m.LatestVersion,
		PublishedAt:   m.PublishedAt,
		FileCount:     m.FileCount,
		CreatorID:     m.CreatorID,
		CreatedAt:     m.CreatedAt,
		UpdatedAt:     m.UpdatedAt,
	}
}

func toSkillFileEntity(m *skillFileModel, includeContent bool) *entity.SkillFile {
	if m == nil {
		return nil
	}
	out := &entity.SkillFile{
		ID:          m.ID,
		SkillID:     m.SkillID,
		SpaceID:     m.SpaceID,
		Path:        m.Path,
		Category:    m.Category,
		ContentType: m.ContentType,
		SizeBytes:   m.SizeBytes,
		SHA256:      m.SHA256,
		IsBinary:    m.IsBinary,
		ObjectKey:   m.ObjectKey,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
	if includeContent {
		out.Content = m.Content
	}
	return out
}

func toSkillVersionEntity(m *skillVersionModel, includeSnapshot bool) *entity.SkillVersion {
	if m == nil {
		return nil
	}
	var fm *entity.Frontmatter
	if strings.TrimSpace(m.Frontmatter) != "" && strings.TrimSpace(m.Frontmatter) != "{}" {
		var parsed entity.Frontmatter
		if err := json.Unmarshal([]byte(m.Frontmatter), &parsed); err == nil {
			fm = &parsed
		}
	}
	var files []*entity.SkillFile
	if strings.TrimSpace(m.FilesSnapshot) != "" {
		_ = json.Unmarshal([]byte(m.FilesSnapshot), &files)
	}
	out := &entity.SkillVersion{
		ID:          m.ID,
		SkillID:     m.SkillID,
		SpaceID:     m.SpaceID,
		Version:     m.Version,
		ReleaseNote: m.ReleaseNote,
		Name:        m.Name,
		Description: m.Description,
		Frontmatter: fm,
		FileCount:   len(files),
		Status:      m.Status,
		PublisherID: m.PublisherID,
		CreatedAt:   m.CreatedAt,
	}
	if includeSnapshot {
		out.FilesSnapshot = files
	}
	return out
}

func (r *Repository) GenID(ctx context.Context) (int64, error) {
	return r.idGen.GenID(ctx)
}

func (r *Repository) CreateSkillWithFiles(ctx context.Context, sk *entity.Skill, files []*entity.SkillFile) (*entity.Skill, error) {
	now := time.Now().UnixMilli()
	if sk.ID == 0 {
		id, err := r.idGen.GenID(ctx)
		if err != nil {
			return nil, err
		}
		sk.ID = id
	}
	sk.FileCount = len(files)
	sk.CreatedAt = now
	sk.UpdatedAt = now
	if sk.Status == 0 {
		sk.Status = entity.StatusDraft
	}
	if sk.IconURI == "" {
		sk.IconURI = entity.DefaultIconURI
	}

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		sm := &skillModel{
			ID:            sk.ID,
			SpaceID:       sk.SpaceID,
			Slug:          sk.Slug,
			Name:          sk.Name,
			Description:   sk.Description,
			IconURI:       sk.IconURI,
			Frontmatter:   marshalJSONOrDefault(sk.Frontmatter, "{}"),
			Status:        sk.Status,
			LatestVersion: sk.LatestVersion,
			PublishedAt:   sk.PublishedAt,
			FileCount:     sk.FileCount,
			CreatorID:     sk.CreatorID,
			CreatedAt:     sk.CreatedAt,
			UpdatedAt:     sk.UpdatedAt,
		}
		if err := tx.Create(sm).Error; err != nil {
			return err
		}
		for _, f := range files {
			if f.ID == 0 {
				fid, genErr := r.idGen.GenID(ctx)
				if genErr != nil {
					return genErr
				}
				f.ID = fid
			}
			f.SkillID = sk.ID
			f.SpaceID = sk.SpaceID
			f.CreatedAt = now
			f.UpdatedAt = now
			fm := &skillFileModel{
				ID:          f.ID,
				SkillID:     f.SkillID,
				SpaceID:     f.SpaceID,
				Path:        f.Path,
				Category:    f.Category,
				ContentType: f.ContentType,
				SizeBytes:   f.SizeBytes,
				SHA256:      f.SHA256,
				IsBinary:    f.IsBinary,
				Content:     f.Content,
				ObjectKey:   f.ObjectKey,
				CreatedAt:   f.CreatedAt,
				UpdatedAt:   f.UpdatedAt,
			}
			if err := tx.Create(fm).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sk.Files = files
	return sk, nil
}

func (r *Repository) GetSkill(ctx context.Context, id int64) (*entity.Skill, error) {
	var m skillModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toSkillEntity(&m), nil
}

func (r *Repository) GetSkillBySlug(ctx context.Context, spaceID int64, slug string) (*entity.Skill, error) {
	var m skillModel
	err := r.db.WithContext(ctx).Where("space_id = ? AND slug = ?", spaceID, slug).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toSkillEntity(&m), nil
}

func (r *Repository) MGetSkills(ctx context.Context, ids []int64) ([]*entity.Skill, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var models []*skillModel
	if err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&models).Error; err != nil {
		return nil, err
	}
	out := make([]*entity.Skill, 0, len(models))
	for _, m := range models {
		out = append(out, toSkillEntity(m))
	}
	return out, nil
}

type ListSkillsFilter struct {
	SpaceID       int64
	Keyword       string
	Status        int16 // 0 = all, 1 = draft, 2 = published, 3 = offline
	PublishedOnly bool
	IDs           []int64
	Page          int
	PageSize      int
}

func (r *Repository) ListSkills(ctx context.Context, filter ListSkillsFilter) ([]*entity.Skill, int64, error) {
	q := r.db.WithContext(ctx).Model(&skillModel{}).Where("space_id = ?", filter.SpaceID)
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("(name ILIKE ? OR slug ILIKE ? OR description ILIKE ?)", like, like, like)
	}
	if filter.PublishedOnly {
		q = q.Where("status = ? AND latest_version <> ''", entity.StatusPublished)
	} else if filter.Status > 0 {
		q = q.Where("status = ?", filter.Status)
	}
	if len(filter.IDs) > 0 {
		q = q.Where("id IN ?", filter.IDs)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 50
	}
	var models []*skillModel
	if err := q.Order("updated_at DESC, id DESC").
		Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).
		Find(&models).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*entity.Skill, 0, len(models))
	for _, m := range models {
		out = append(out, toSkillEntity(m))
	}
	return out, total, nil
}

func (r *Repository) UpdateSkill(ctx context.Context, sk *entity.Skill) error {
	sk.UpdatedAt = time.Now().UnixMilli()
	return r.db.WithContext(ctx).Model(&skillModel{}).
		Where("id = ?", sk.ID).
		Updates(map[string]any{
			"slug":           sk.Slug,
			"name":           sk.Name,
			"description":    sk.Description,
			"icon_uri":       sk.IconURI,
			"frontmatter":    marshalJSONOrDefault(sk.Frontmatter, "{}"),
			"status":         sk.Status,
			"latest_version": sk.LatestVersion,
			"published_at":   sk.PublishedAt,
			"file_count":     sk.FileCount,
			"updated_at":     sk.UpdatedAt,
		}).Error
}

func (r *Repository) SoftDeleteSkill(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&skillModel{}).Error
}

func (r *Repository) ListFiles(ctx context.Context, skillID int64, includeContent bool) ([]*entity.SkillFile, error) {
	var models []*skillFileModel
	q := r.db.WithContext(ctx).Where("skill_id = ?", skillID).Order("path ASC")
	if !includeContent {
		q = q.Select("id, skill_id, space_id, path, category, content_type, size_bytes, sha256, is_binary, object_key, created_at, updated_at")
	}
	if err := q.Find(&models).Error; err != nil {
		return nil, err
	}
	out := make([]*entity.SkillFile, 0, len(models))
	for _, m := range models {
		out = append(out, toSkillFileEntity(m, includeContent))
	}
	return out, nil
}

func (r *Repository) GetFile(ctx context.Context, skillID int64, filePath string) (*entity.SkillFile, error) {
	var m skillFileModel
	err := r.db.WithContext(ctx).Where("skill_id = ? AND path = ?", skillID, filePath).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toSkillFileEntity(&m, true), nil
}

func (r *Repository) UpsertFile(ctx context.Context, f *entity.SkillFile, updateSkillMeta *entity.Skill) (*entity.SkillFile, error) {
	now := time.Now().UnixMilli()
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing skillFileModel
		findErr := tx.Where("skill_id = ? AND path = ?", f.SkillID, f.Path).First(&existing).Error
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			if f.ID == 0 {
				fid, genErr := r.idGen.GenID(ctx)
				if genErr != nil {
					return genErr
				}
				f.ID = fid
			}
			f.CreatedAt = now
			f.UpdatedAt = now
			fm := &skillFileModel{
				ID:          f.ID,
				SkillID:     f.SkillID,
				SpaceID:     f.SpaceID,
				Path:        f.Path,
				Category:    f.Category,
				ContentType: f.ContentType,
				SizeBytes:   f.SizeBytes,
				SHA256:      f.SHA256,
				IsBinary:    f.IsBinary,
				Content:     f.Content,
				ObjectKey:   f.ObjectKey,
				CreatedAt:   f.CreatedAt,
				UpdatedAt:   f.UpdatedAt,
			}
			if err := tx.Create(fm).Error; err != nil {
				return err
			}
		} else if findErr != nil {
			return findErr
		} else {
			f.ID = existing.ID
			f.CreatedAt = existing.CreatedAt
			f.UpdatedAt = now
			if err := tx.Model(&skillFileModel{}).Where("id = ?", existing.ID).Updates(map[string]any{
				"category":     f.Category,
				"content_type": f.ContentType,
				"size_bytes":   f.SizeBytes,
				"sha256":       f.SHA256,
				"is_binary":    f.IsBinary,
				"content":      f.Content,
				"object_key":   f.ObjectKey,
				"updated_at":   now,
			}).Error; err != nil {
				return err
			}
		}

		var count int64
		if err := tx.Model(&skillFileModel{}).Where("skill_id = ?", f.SkillID).Count(&count).Error; err != nil {
			return err
		}
		skillUpdates := map[string]any{
			"file_count": int(count),
			"updated_at": now,
		}
		if updateSkillMeta != nil {
			skillUpdates["name"] = updateSkillMeta.Name
			skillUpdates["description"] = updateSkillMeta.Description
			skillUpdates["frontmatter"] = marshalJSONOrDefault(updateSkillMeta.Frontmatter, "{}")
		}
		return tx.Model(&skillModel{}).Where("id = ?", f.SkillID).Updates(skillUpdates).Error
	})
	if err != nil {
		return nil, err
	}
	return f, nil
}

func (r *Repository) DeleteFile(ctx context.Context, skillID int64, filePath string) error {
	now := time.Now().UnixMilli()
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Where("skill_id = ? AND path = ?", skillID, filePath).Delete(&skillFileModel{})
		if res.Error != nil {
			return res.Error
		}
		var count int64
		if err := tx.Model(&skillFileModel{}).Where("skill_id = ?", skillID).Count(&count).Error; err != nil {
			return err
		}
		return tx.Model(&skillModel{}).Where("id = ?", skillID).Updates(map[string]any{
			"file_count": int(count),
			"updated_at": now,
		}).Error
	})
}

func (r *Repository) RenameFile(ctx context.Context, skillID int64, oldPath, newPath, newCategory, newContentType string) error {
	now := time.Now().UnixMilli()
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&skillFileModel{}).
			Where("skill_id = ? AND path = ?", skillID, oldPath).
			Updates(map[string]any{
				"path":         newPath,
				"category":     newCategory,
				"content_type": newContentType,
				"updated_at":   now,
			}).Error; err != nil {
			return err
		}
		return tx.Model(&skillModel{}).Where("id = ?", skillID).Update("updated_at", now).Error
	})
}

func (r *Repository) ReplaceAllFiles(ctx context.Context, sk *entity.Skill, files []*entity.SkillFile) error {
	now := time.Now().UnixMilli()
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("skill_id = ?", sk.ID).Delete(&skillFileModel{}).Error; err != nil {
			return err
		}
		for _, f := range files {
			if f.ID == 0 {
				fid, genErr := r.idGen.GenID(ctx)
				if genErr != nil {
					return genErr
				}
				f.ID = fid
			}
			f.SkillID = sk.ID
			f.SpaceID = sk.SpaceID
			f.CreatedAt = now
			f.UpdatedAt = now
			fm := &skillFileModel{
				ID:          f.ID,
				SkillID:     f.SkillID,
				SpaceID:     f.SpaceID,
				Path:        f.Path,
				Category:    f.Category,
				ContentType: f.ContentType,
				SizeBytes:   f.SizeBytes,
				SHA256:      f.SHA256,
				IsBinary:    f.IsBinary,
				Content:     f.Content,
				ObjectKey:   f.ObjectKey,
				CreatedAt:   f.CreatedAt,
				UpdatedAt:   f.UpdatedAt,
			}
			if err := tx.Create(fm).Error; err != nil {
				return err
			}
		}
		return tx.Model(&skillModel{}).Where("id = ?", sk.ID).Updates(map[string]any{
			"name":        sk.Name,
			"description": sk.Description,
			"frontmatter": marshalJSONOrDefault(sk.Frontmatter, "{}"),
			"file_count":  len(files),
			"updated_at":  now,
		}).Error
	})
}

func (r *Repository) CreateVersion(ctx context.Context, v *entity.SkillVersion, updateSkill bool) (*entity.SkillVersion, error) {
	now := time.Now().UnixMilli()
	if v.ID == 0 {
		id, err := r.idGen.GenID(ctx)
		if err != nil {
			return nil, err
		}
		v.ID = id
	}
	v.CreatedAt = now
	if v.Status == 0 {
		v.Status = entity.VersionStatusActive
	}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		vm := &skillVersionModel{
			ID:            v.ID,
			SkillID:       v.SkillID,
			SpaceID:       v.SpaceID,
			Version:       v.Version,
			ReleaseNote:   v.ReleaseNote,
			Name:          v.Name,
			Description:   v.Description,
			Frontmatter:   marshalJSONOrDefault(v.Frontmatter, "{}"),
			FilesSnapshot: marshalJSONOrDefault(v.FilesSnapshot, "[]"),
			Status:        v.Status,
			PublisherID:   v.PublisherID,
			CreatedAt:     v.CreatedAt,
		}
		if err := tx.Create(vm).Error; err != nil {
			return err
		}
		if updateSkill {
			return tx.Model(&skillModel{}).Where("id = ?", v.SkillID).Updates(map[string]any{
				"status":         entity.StatusPublished,
				"latest_version": v.Version,
				"published_at":   now,
				"updated_at":     now,
			}).Error
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	v.FileCount = len(v.FilesSnapshot)
	return v, nil
}

func (r *Repository) GetVersion(ctx context.Context, skillID int64, version string) (*entity.SkillVersion, error) {
	var m skillVersionModel
	err := r.db.WithContext(ctx).Where("skill_id = ? AND version = ?", skillID, version).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toSkillVersionEntity(&m, true), nil
}

func (r *Repository) ListVersions(ctx context.Context, skillID int64, includeSnapshot bool) ([]*entity.SkillVersion, error) {
	var models []*skillVersionModel
	if err := r.db.WithContext(ctx).
		Where("skill_id = ?", skillID).
		Order("created_at DESC, id DESC").
		Find(&models).Error; err != nil {
		return nil, err
	}
	out := make([]*entity.SkillVersion, 0, len(models))
	for _, m := range models {
		out = append(out, toSkillVersionEntity(m, includeSnapshot))
	}
	return out, nil
}

// SetAllVersionsStatus updates status for all versions of a skill (used when unpublishing).
func (r *Repository) SetAllVersionsStatus(ctx context.Context, skillID int64, status int16) error {
	return r.db.WithContext(ctx).Model(&skillVersionModel{}).Where("skill_id = ?", skillID).Update("status", status).Error
}

// SyncActiveVersionStatus keeps only the currently published version in VersionStatusActive and others offline.
func (r *Repository) SyncActiveVersionStatus(ctx context.Context, skillID int64, activeVersion string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&skillVersionModel{}).Where("skill_id = ?", skillID).Update("status", entity.VersionStatusOffline).Error; err != nil {
			return err
		}
		if activeVersion == "" {
			return nil
		}
		return tx.Model(&skillVersionModel{}).Where("skill_id = ? AND version = ?", skillID, activeVersion).
			Update("status", entity.VersionStatusActive).Error
	})
}

// ActivateExistingVersion re-activates an existing historical version and updates the Skill publish pointer atomically.
func (r *Repository) ActivateExistingVersion(ctx context.Context, skillID int64, version, releaseNote string) error {
	now := time.Now().UnixMilli()
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&skillVersionModel{}).Where("skill_id = ?", skillID).Update("status", entity.VersionStatusOffline).Error; err != nil {
			return err
		}
		vUpdates := map[string]any{"status": entity.VersionStatusActive}
		if strings.TrimSpace(releaseNote) != "" {
			vUpdates["release_note"] = strings.TrimSpace(releaseNote)
		}
		if err := tx.Model(&skillVersionModel{}).Where("skill_id = ? AND version = ?", skillID, version).Updates(vUpdates).Error; err != nil {
			return err
		}
		return tx.Model(&skillModel{}).Where("id = ?", skillID).Updates(map[string]any{
			"status":         entity.StatusPublished,
			"latest_version": version,
			"published_at":   now,
			"updated_at":     now,
		}).Error
	})
}
