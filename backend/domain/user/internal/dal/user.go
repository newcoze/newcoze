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
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/newcoze/newcoze/backend/domain/user/internal/dal/model"
)

var ErrLastAdmin = errors.New("cannot disable or demote the last active administrator")

func NewUserDAO(db *gorm.DB) *UserDAO {
	return &UserDAO{db: db}
}

type UserDAO struct {
	db *gorm.DB
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func (dao *UserDAO) GetUsersByEmail(ctx context.Context, email string) (*model.User, bool, error) {
	var user model.User
	err := dao.db.WithContext(ctx).
		Where("lower(email) = ? AND deleted_at IS NULL", normalizeEmail(email)).
		First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &user, true, nil
}

func (dao *UserDAO) UpdatePassword(ctx context.Context, email, password string) error {
	return dao.db.WithContext(ctx).
		Model(&model.User{}).
		Where("lower(email) = ? AND deleted_at IS NULL", normalizeEmail(email)).
		Updates(map[string]any{
			"password":   password,
			"updated_at": time.Now().UnixMilli(),
		}).Error
}

func (dao *UserDAO) UpdatePasswordByID(ctx context.Context, userID int64, password string) error {
	return dao.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ? AND deleted_at IS NULL", userID).
		Updates(map[string]any{
			"password":   password,
			"updated_at": time.Now().UnixMilli(),
		}).Error
}

func (dao *UserDAO) GetUserByID(ctx context.Context, userID int64) (*model.User, error) {
	var user model.User
	err := dao.db.WithContext(ctx).
		Where("id = ? AND deleted_at IS NULL", userID).
		First(&user).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (dao *UserDAO) UpdateAvatar(ctx context.Context, userID int64, iconURI string) error {
	return dao.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ? AND deleted_at IS NULL", userID).
		Updates(map[string]any{
			"icon_uri":   iconURI,
			"updated_at": time.Now().UnixMilli(),
		}).Error
}

func (dao *UserDAO) CheckUniqueNameExist(ctx context.Context, uniqueName string) (bool, error) {
	var id int64
	err := dao.db.WithContext(ctx).
		Model(&model.User{}).
		Select("id").
		Where("unique_name = ? AND deleted_at IS NULL", uniqueName).
		First(&id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (dao *UserDAO) UpdateProfile(ctx context.Context, userID int64, updates map[string]any) error {
	if _, ok := updates["updated_at"]; !ok {
		updates["updated_at"] = time.Now().UnixMilli()
	}
	return dao.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ? AND deleted_at IS NULL", userID).
		Updates(updates).Error
}

func (dao *UserDAO) CheckEmailExist(ctx context.Context, email string) (bool, error) {
	_, exist, err := dao.GetUsersByEmail(ctx, email)
	return exist, err
}

func (dao *UserDAO) CreateUser(ctx context.Context, user *model.User) error {
	return dao.db.WithContext(ctx).Create(user).Error
}

func (dao *UserDAO) GetUsersByIDs(ctx context.Context, userIDs []int64) ([]*model.User, error) {
	if len(userIDs) == 0 {
		return []*model.User{}, nil
	}
	var users []*model.User
	err := dao.db.WithContext(ctx).
		Where("id IN ? AND deleted_at IS NULL", userIDs).
		Find(&users).Error
	return users, err
}

func (dao *UserDAO) CountUsers(ctx context.Context) (int64, error) {
	var count int64
	err := dao.db.WithContext(ctx).
		Model(&model.User{}).
		Where("deleted_at IS NULL").
		Count(&count).Error
	return count, err
}

func (dao *UserDAO) ListUsers(ctx context.Context, keyword string, page, pageSize int) ([]*model.User, int64, error) {
	q := dao.db.WithContext(ctx).Model(&model.User{}).Where("deleted_at IS NULL")
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("(name ILIKE ? OR email ILIKE ? OR unique_name ILIKE ?)", like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	var users []*model.User
	err := q.Order("is_admin DESC, created_at ASC, id ASC").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&users).Error
	return users, total, err
}

// UpdateAdminOrStatus atomically updates is_admin and/or status while locking active
// administrator rows with FOR UPDATE so concurrent calls cannot leave 0 active admins.
func (dao *UserDAO) UpdateAdminOrStatus(ctx context.Context, userID int64, isAdmin *bool, status *int16) error {
	return dao.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var admins []model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("is_admin = TRUE AND status = ? AND deleted_at IS NULL", model.UserStatusActive).
			Find(&admins).Error; err != nil {
			return err
		}

		var target model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND deleted_at IS NULL", userID).
			First(&target).Error; err != nil {
			return err
		}

		newAdmin := target.IsAdmin
		if isAdmin != nil {
			newAdmin = *isAdmin
		}
		newStatus := target.Status
		if status != nil {
			newStatus = *status
		}

		removingActiveAdmin := target.IsAdmin && target.Status == model.UserStatusActive &&
			(!newAdmin || newStatus != model.UserStatusActive)
		if removingActiveAdmin && len(admins) <= 1 {
			return ErrLastAdmin
		}

		return tx.Model(&model.User{}).
			Where("id = ?", userID).
			Updates(map[string]any{
				"is_admin":   newAdmin,
				"status":     newStatus,
				"updated_at": time.Now().UnixMilli(),
			}).Error
	})
}
