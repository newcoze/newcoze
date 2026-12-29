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
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/user/internal/dal/model"
)

func NewSpaceDAO(db *gorm.DB) *SpaceDAO {
	return &SpaceDAO{db: db}
}

type SpaceDAO struct {
	db *gorm.DB
}

func (dao *SpaceDAO) CreateSpace(ctx context.Context, space *model.Space) error {
	return dao.db.WithContext(ctx).Create(space).Error
}

func (dao *SpaceDAO) UpdateSpace(ctx context.Context, spaceID int64, name, description, iconURI string) error {
	updates := map[string]any{
		"name":        name,
		"description": description,
		"updated_at":  time.Now().UnixMilli(),
	}
	if iconURI != "" {
		updates["icon_uri"] = iconURI
	}
	return dao.db.WithContext(ctx).
		Model(&model.Space{}).
		Where("id = ? AND deleted_at IS NULL", spaceID).
		Updates(updates).Error
}

// DeleteSpaceCascade soft-deletes the space, removes all space_user memberships,
// and revokes all space-bound API keys in a single transaction.
func (dao *SpaceDAO) DeleteSpaceCascade(ctx context.Context, spaceID int64) error {
	now := time.Now()
	nowMs := now.UnixMilli()
	return dao.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.Space{}).
			Where("id = ? AND deleted_at IS NULL", spaceID).
			Updates(map[string]any{
				"deleted_at": now,
				"updated_at": nowMs,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		if err := tx.Where("space_id = ?", spaceID).Delete(&model.SpaceUser{}).Error; err != nil {
			return err
		}
		// Remove deleted space from specific-space API keys; revoke keys that have no remaining spaces.
		// Keys bound to all_spaces remain active.
		if err := tx.Exec(
			`WITH updated AS (
				SELECT id,
				       COALESCE(
				           (SELECT jsonb_agg(elem)
				            FROM jsonb_array_elements(
				                CASE
				                    WHEN jsonb_typeof(space_ids) = 'array' AND jsonb_array_length(space_ids) > 0 THEN space_ids
				                    WHEN space_id > 0 THEN jsonb_build_array(space_id)
				                    ELSE '[]'::jsonb
				                END
				            ) AS elem
				            WHERE elem::text::bigint <> ?),
				           '[]'::jsonb
				       ) AS new_space_ids
				FROM api_key
				WHERE all_spaces = FALSE
				  AND status <> 2
				  AND (space_id = ? OR space_ids @> jsonb_build_array(?::bigint))
			)
			UPDATE api_key ak
			SET space_ids = updated.new_space_ids,
			    space_id = CASE
			        WHEN jsonb_array_length(updated.new_space_ids) > 0 THEN (updated.new_space_ids->>0)::bigint
			        ELSE 0
			    END,
			    status = CASE
			        WHEN jsonb_array_length(updated.new_space_ids) = 0 THEN 2
			        ELSE ak.status
			    END,
			    updated_at_ms = ?
			FROM updated
			WHERE ak.id = updated.id`,
			spaceID, spaceID, spaceID, nowMs,
		).Error; err != nil {
			return err
		}
		for _, table := range []string{
			"space_resource_star",
			"space_resource_group_item",
			"space_resource_group",
		} {
			if err := tx.Exec("DELETE FROM "+table+" WHERE space_id = ?", spaceID).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (dao *SpaceDAO) GetSpaceByIDs(ctx context.Context, spaceIDs []int64) ([]*model.Space, error) {
	if len(spaceIDs) == 0 {
		return []*model.Space{}, nil
	}
	var spaces []*model.Space
	err := dao.db.WithContext(ctx).
		Where("id IN ? AND deleted_at IS NULL", spaceIDs).
		Order("id ASC").
		Find(&spaces).Error
	return spaces, err
}

func (dao *SpaceDAO) ListAllSpaces(ctx context.Context, keyword string, page, pageSize int) ([]*model.Space, int64, error) {
	q := dao.db.WithContext(ctx).Model(&model.Space{}).Where("deleted_at IS NULL")
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("(name ILIKE ? OR description ILIKE ?)", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 50
	}
	var spaces []*model.Space
	err := q.Order("created_at ASC, id ASC").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&spaces).Error
	return spaces, total, err
}
