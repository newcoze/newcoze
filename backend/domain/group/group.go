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

// Package group manages user-defined resource groups inside a space.
//
// Groups are scoped by (space_id, res_type): every resource kind has its own
// set of custom groups, so the workflow sidebar and the plugin sidebar never
// mix. The res_type values intentionally mirror the star domain -- workflow
// and chatflow share res_type=2 so that switching a workflow to a chatflow
// keeps its group.
//
// A resource belongs to at most one group, enforced by the primary key of
// space_resource_group_item on (space_id, res_type, res_id).
//
// Groups are visible to every member of a space and never mutate the
// resource's own updated_at, mirroring the semantics of the star domain.
package group

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// ResTypeMCP matches star.ResTypeMCP.
	ResTypeMCP int16 = 1
	// ResTypeWorkflow  matches star.ResTypeWorkflow (workflow mode=0, chatflow mode=3).
	ResTypeWorkflow int16 = 2
	// ResTypeKnowledge matches star.ResTypeKnowledge.
	ResTypeKnowledge int16 = 4
	// ResTypeDatabase  matches star.ResTypeDatabase.
	ResTypeDatabase int16 = 6
	// ResTypeSkill     matches star.ResTypeSkill.
	ResTypeSkill int16 = 7
	// ResTypeFileBox   matches star.ResTypeFileBox.
	ResTypeFileBox int16 = 8
)

// MaxGroupsPerScope caps the number of custom groups a single
// (space, res_type) scope may own.
const MaxGroupsPerScope = 10

// Group is a user-defined collection of resources inside a space.
type Group struct {
	ID        int64  `gorm:"column:id;primaryKey" json:"id,string"`
	SpaceID   int64  `gorm:"column:space_id;not null" json:"space_id,string"`
	ResType   int16  `gorm:"column:res_type;not null" json:"res_type"`
	Name      string `gorm:"column:name;not null" json:"name"`
	CreatorID int64  `gorm:"column:creator_id;not null" json:"creator_id,string"`
	CreatedAt int64  `gorm:"column:created_at;not null" json:"created_at"`
	UpdatedAt int64  `gorm:"column:updated_at;not null" json:"updated_at"`
}

func (*Group) TableName() string { return "space_resource_group" }

// Item links a resource to the group that owns it. The composite primary key
// on (space_id, res_type, res_id) guarantees a resource belongs to exactly one
// group at most -- group_id is a plain column, so re-assigning a resource
// overwrites its previous membership instead of adding a second one.
type Item struct {
	SpaceID   int64 `gorm:"column:space_id;primaryKey" json:"space_id,string"`
	ResType   int16 `gorm:"column:res_type;primaryKey" json:"res_type"`
	ResID     int64 `gorm:"column:res_id;primaryKey" json:"res_id,string"`
	GroupID   int64 `gorm:"column:group_id;not null" json:"group_id,string"`
	CreatedAt int64 `gorm:"column:created_at;not null" json:"created_at"`
}

func (*Item) TableName() string { return "space_resource_group_item" }

// Repo is the persistence layer for groups and their membership.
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

// List returns every group of a (space, res_type) scope ordered by creation time.
func (r *Repo) List(ctx context.Context, spaceID int64, resType int16) ([]*Group, error) {
	if r == nil || r.db == nil {
		return nil, nil
	}
	var groups []*Group
	if err := r.db.WithContext(ctx).
		Where("space_id = ? AND res_type = ?", spaceID, resType).
		Order("created_at ASC, id ASC").
		Find(&groups).Error; err != nil {
		return nil, err
	}
	return groups, nil
}

// Count returns how many groups a (space, res_type) scope already owns.
func (r *Repo) Count(ctx context.Context, spaceID int64, resType int16) (int64, error) {
	if r == nil || r.db == nil {
		return 0, nil
	}
	var total int64
	if err := r.db.WithContext(ctx).
		Model(&Group{}).
		Where("space_id = ? AND res_type = ?", spaceID, resType).
		Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

// Create inserts a new group. It fails when the scope already reached the
// group limit.
func (r *Repo) Create(ctx context.Context, spaceID int64, resType int16, name string, creatorID int64) (*Group, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("group repository not initialized")
	}
	total, err := r.Count(ctx, spaceID, resType)
	if err != nil {
		return nil, err
	}
	if total >= MaxGroupsPerScope {
		return nil, fmt.Errorf("最多只能创建 %d 个分组", MaxGroupsPerScope)
	}
	now := time.Now().UnixMilli()
	grp := &Group{
		SpaceID:   spaceID,
		ResType:   resType,
		Name:      name,
		CreatorID: creatorID,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := r.db.WithContext(ctx).Create(grp).Error; err != nil {
		return nil, err
	}
	return grp, nil
}

// Rename updates the display name of an existing group.
func (r *Repo) Rename(ctx context.Context, spaceID, groupID int64, resType int16, name string) error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.WithContext(ctx).
		Model(&Group{}).
		Where("space_id = ? AND id = ? AND res_type = ?", spaceID, groupID, resType).
		Update("name", name).Error
}

// Delete removes a group together with all of its membership rows.
func (r *Repo) Delete(ctx context.Context, spaceID, groupID int64) error {
	if r == nil || r.db == nil {
		return nil
	}
	if err := r.db.WithContext(ctx).
		Where("space_id = ? AND group_id = ?", spaceID, groupID).
		Delete(&Item{}).Error; err != nil {
		return err
	}
	return r.db.WithContext(ctx).
		Where("space_id = ? AND id = ?", spaceID, groupID).
		Delete(&Group{}).Error
}

// Assign puts a resource into a group. The resource is moved out of its
// previous group first, so a resource never belongs to two groups at once.
func (r *Repo) Assign(ctx context.Context, spaceID, groupID int64, resType int16, resID int64) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("group repository not initialized")
	}
	if !IsValidResType(resType) {
		return fmt.Errorf("invalid resource type: %d", resType)
	}
	var count int64
	if err := r.db.WithContext(ctx).
		Model(&Group{}).
		Where("space_id = ? AND id = ? AND res_type = ?", spaceID, groupID, resType).
		Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("分组不存在")
	}
	if err := r.assertResourceExistsInSpace(ctx, spaceID, resType, resID); err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	item := &Item{
		SpaceID:   spaceID,
		ResType:   resType,
		ResID:     resID,
		GroupID:   groupID,
		CreatedAt: now,
	}
	// The composite primary key on (space_id, res_type, res_id) makes the
	// upsert move an existing membership to the new group instead of
	// duplicating it, which keeps the "one group per resource" rule.
	return r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "space_id"}, {Name: "res_type"}, {Name: "res_id"},
			},
			DoUpdates: clause.AssignmentColumns([]string{"group_id", "created_at"}),
		}).
		Create(item).Error
}

// Unassign removes a resource from whichever group it belongs to.
func (r *Repo) Unassign(ctx context.Context, spaceID int64, resType int16, resID int64) error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.WithContext(ctx).
		Where("space_id = ? AND res_type = ? AND res_id = ?", spaceID, resType, resID).
		Delete(&Item{}).Error
}

// RemoveItem is an alias for Unassign, called when a resource is deleted to prevent orphan group items.
func (r *Repo) RemoveItem(ctx context.Context, spaceID int64, resType int16, resID int64) error {
	return r.Unassign(ctx, spaceID, resType, resID)
}

// CountsByGroup returns the number of resources of a given type per group.
func (r *Repo) CountsByGroup(ctx context.Context, spaceID int64, resType int16) (map[int64]int64, error) {
	out := make(map[int64]int64)
	if r == nil || r.db == nil {
		return out, nil
	}
	type row struct {
		GroupID int64 `gorm:"column:group_id"`
		Total   int64 `gorm:"column:total"`
	}
	var rows []row
	if err := r.db.WithContext(ctx).
		Raw("SELECT group_id, COUNT(*) AS total FROM space_resource_group_item WHERE space_id = ? AND res_type = ? GROUP BY group_id", spaceID, resType).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.GroupID] = r.Total
	}
	return out, nil
}

// Exists reports whether the group belongs to the given space and resource type.
func (r *Repo) Exists(ctx context.Context, spaceID, groupID int64, resType int16) (bool, error) {
	if r == nil || r.db == nil {
		return false, nil
	}
	var count int64
	if err := r.db.WithContext(ctx).
		Model(&Group{}).
		Where("space_id = ? AND id = ? AND res_type = ?", spaceID, groupID, resType).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// AssertResourceExistsInSpace verifies that the given resource exists and belongs to spaceID.
func (r *Repo) AssertResourceExistsInSpace(ctx context.Context, spaceID int64, resType int16, resID int64) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("group repository not initialized")
	}
	return r.assertResourceExistsInSpace(ctx, spaceID, resType, resID)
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
