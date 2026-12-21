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

package dal

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/newcoze/newcoze/backend/domain/user/internal/dal/model"
)

func (dao *SpaceDAO) AddSpaceUser(ctx context.Context, spaceUser *model.SpaceUser) error {
	return dao.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "space_id"}, {Name: "user_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"role_type", "updated_at"}),
		}).
		Create(spaceUser).Error
}

func (dao *SpaceDAO) GetSpaceList(ctx context.Context, userID int64) ([]*model.SpaceUser, error) {
	var rows []*model.SpaceUser
	err := dao.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("space_id ASC").
		Find(&rows).Error
	return rows, err
}

func (dao *SpaceDAO) GetSpaceUserRole(ctx context.Context, spaceID, userID int64) (int16, bool, error) {
	if spaceID <= 0 || userID <= 0 {
		return 0, false, nil
	}
	var su model.SpaceUser
	err := dao.db.WithContext(ctx).
		Select("role_type").
		Where("space_id = ? AND user_id = ?", spaceID, userID).
		First(&su).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return su.RoleType, true, nil
}

func (dao *SpaceDAO) ListSpaceMembers(ctx context.Context, spaceID int64) ([]*model.SpaceUser, error) {
	var rows []*model.SpaceUser
	err := dao.db.WithContext(ctx).
		Where("space_id = ?", spaceID).
		Order("role_type ASC, created_at ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// ReplaceSpaceMembers atomically replaces all memberships for a space.
func (dao *SpaceDAO) ReplaceSpaceMembers(ctx context.Context, spaceID int64, members []*model.SpaceUser) error {
	now := time.Now().UnixMilli()
	return dao.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("space_id = ?", spaceID).Delete(&model.SpaceUser{}).Error; err != nil {
			return err
		}
		if len(members) == 0 {
			return nil
		}
		for _, m := range members {
			m.ID = 0
			m.SpaceID = spaceID
			if m.CreatedAt == 0 {
				m.CreatedAt = now
			}
			m.UpdatedAt = now
		}
		return tx.Create(&members).Error
	})
}

func (dao *SpaceDAO) CountMembersBySpaceIDs(ctx context.Context, spaceIDs []int64) (map[int64]int64, error) {
	out := make(map[int64]int64, len(spaceIDs))
	if len(spaceIDs) == 0 {
		return out, nil
	}
	type row struct {
		SpaceID int64 `gorm:"column:space_id"`
		Cnt     int64 `gorm:"column:cnt"`
	}
	var rows []row
	err := dao.db.WithContext(ctx).
		Model(&model.SpaceUser{}).
		Select("space_id, COUNT(*) AS cnt").
		Where("space_id IN ?", spaceIDs).
		Group("space_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.SpaceID] = r.Cnt
	}
	return out, nil
}
