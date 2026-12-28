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

// Package star manages space-shared resource stars (space_resource_star).
// Stars are visible to every member of a space, never mutate resource updated_at,
// and are strictly isolated by (space_id, res_type, res_id).
package star

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ResTypeMCP       int16 = 1
	ResTypeWorkflow  int16 = 2 // shared by Workflow (mode=0) and Chatflow (mode=3) so mode switches preserve stars
	ResTypeKnowledge int16 = 4
	ResTypeDatabase  int16 = 6
	ResTypeSkill     int16 = 7
	ResTypeFileBox   int16 = 8
)

type Record struct {
	SpaceID     int64 `gorm:"column:space_id;primaryKey" json:"space_id,string"`
	ResType     int16 `gorm:"column:res_type;primaryKey" json:"res_type"`
	ResID       int64 `gorm:"column:res_id;primaryKey" json:"res_id,string"`
	StarredBy   int64 `gorm:"column:starred_by;not null" json:"starred_by,string"`
	StarredAtMs int64 `gorm:"column:starred_at_ms;not null" json:"starred_at_ms"`
}

func (*Record) TableName() string { return "space_resource_star" }

type Repo struct {
	db *gorm.DB
}

func NewRepo(db *gorm.DB) *Repo {
	return &Repo{db: db}
}

var defaultRepo *Repo

func SetDefault(r *Repo) { defaultRepo = r }
func Default() *Repo     { return defaultRepo }

func IsValidResType(rt int16) bool {
	switch rt {
	case ResTypeMCP, ResTypeWorkflow, ResTypeKnowledge, ResTypeDatabase, ResTypeSkill, ResTypeFileBox:
		return true
	default:
		return false
	}
}

// Toggle sets or clears the star for (spaceID, resType, resID) after verifying the resource
// actually exists inside spaceID (preventing cross-space star injection).
func (r *Repo) Toggle(ctx context.Context, spaceID int64, resType int16, resID, userID int64, starred bool) (*Record, error) {
	if !IsValidResType(resType) {
		return nil, fmt.Errorf("invalid resource type: %d", resType)
	}
	if err := r.assertResourceExistsInSpace(ctx, spaceID, resType, resID); err != nil {
		return nil, err
	}
	if !starred {
		if err := r.Delete(ctx, spaceID, resType, resID); err != nil {
			return nil, err
		}
		return nil, nil
	}
	rec := &Record{
		SpaceID:     spaceID,
		ResType:     resType,
		ResID:       resID,
		StarredBy:   userID,
		StarredAtMs: time.Now().UnixMilli(),
	}
	err := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "space_id"}, {Name: "res_type"}, {Name: "res_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"starred_by", "starred_at_ms"}),
		}).
		Create(rec).Error
	if err != nil {
		return nil, err
	}
	return rec, nil
}

func (r *Repo) Delete(ctx context.Context, spaceID int64, resType int16, resID int64) error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.WithContext(ctx).
		Where("space_id = ? AND res_type = ? AND res_id = ?", spaceID, resType, resID).
		Delete(&Record{}).Error
}

func (r *Repo) MapByIDs(ctx context.Context, spaceID int64, resType int16, resIDs []int64) (map[int64]*Record, error) {
	out := make(map[int64]*Record, len(resIDs))
	if r == nil || r.db == nil || len(resIDs) == 0 {
		return out, nil
	}
	var rows []*Record
	err := r.db.WithContext(ctx).
		Where("space_id = ? AND res_type = ? AND res_id IN ?", spaceID, resType, resIDs).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ResID] = row
	}
	return out, nil
}

func (r *Repo) assertResourceExistsInSpace(ctx context.Context, spaceID int64, resType int16, resID int64) error {
	var count int64
	var err error
	switch resType {
	case ResTypeMCP:
		err = r.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM mcp_server WHERE id = ? AND space_id = ? AND deleted_at IS NULL", resID, spaceID).Scan(&count).Error
	case ResTypeWorkflow:
		err = r.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM workflow_meta WHERE id = ? AND space_id = ? AND deleted_at IS NULL", resID, spaceID).Scan(&count).Error
	case ResTypeKnowledge:
		err = r.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM knowledge WHERE id = ? AND space_id = ? AND deleted_at IS NULL", resID, spaceID).Scan(&count).Error
	case ResTypeDatabase:
		err = r.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM datasource_connection WHERE id = ? AND space_id = ? AND deleted_at IS NULL", resID, spaceID).Scan(&count).Error
	case ResTypeSkill:
		err = r.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM skill WHERE id = ? AND space_id = ? AND deleted_at IS NULL", resID, spaceID).Scan(&count).Error
	case ResTypeFileBox:
		err = r.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM file_box WHERE id = ? AND space_id = ? AND deleted_at IS NULL", resID, spaceID).Scan(&count).Error
	default:
		return fmt.Errorf("unsupported res_type: %d", resType)
	}
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("resource not found in space")
	}
	return nil
}
