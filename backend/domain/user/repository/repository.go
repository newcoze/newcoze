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

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/user/internal/dal"
	"github.com/newcoze/newcoze/backend/domain/user/internal/dal/model"
)

var ErrLastAdmin = dal.ErrLastAdmin

func NewUserRepo(db *gorm.DB) UserRepository {
	return dal.NewUserDAO(db)
}

func NewSpaceRepo(db *gorm.DB) SpaceRepository {
	return dal.NewSpaceDAO(db)
}

type UserRepository interface {
	GetUsersByEmail(ctx context.Context, email string) (*model.User, bool, error)
	UpdatePassword(ctx context.Context, email, password string) error
	UpdatePasswordByID(ctx context.Context, userID int64, password string) error
	GetUserByID(ctx context.Context, userID int64) (*model.User, error)
	UpdateAvatar(ctx context.Context, userID int64, iconURI string) error
	CheckUniqueNameExist(ctx context.Context, uniqueName string) (bool, error)
	UpdateProfile(ctx context.Context, userID int64, updates map[string]any) error
	CheckEmailExist(ctx context.Context, email string) (bool, error)
	CreateUser(ctx context.Context, user *model.User) error
	GetUsersByIDs(ctx context.Context, userIDs []int64) ([]*model.User, error)
	CountUsers(ctx context.Context) (int64, error)
	ListUsers(ctx context.Context, keyword string, page, pageSize int) ([]*model.User, int64, error)
	UpdateAdminOrStatus(ctx context.Context, userID int64, isAdmin *bool, status *int16) error
}

type SpaceRepository interface {
	CreateSpace(ctx context.Context, space *model.Space) error
	UpdateSpace(ctx context.Context, spaceID int64, name, description, iconURI string) error
	DeleteSpaceCascade(ctx context.Context, spaceID int64) error
	GetSpaceByIDs(ctx context.Context, spaceIDs []int64) ([]*model.Space, error)
	ListAllSpaces(ctx context.Context, keyword string, page, pageSize int) ([]*model.Space, int64, error)
	AddSpaceUser(ctx context.Context, spaceUser *model.SpaceUser) error
	GetSpaceList(ctx context.Context, userID int64) ([]*model.SpaceUser, error)
	GetSpaceUserRole(ctx context.Context, spaceID, userID int64) (int16, bool, error)
	ListSpaceMembers(ctx context.Context, spaceID int64) ([]*model.SpaceUser, error)
	ReplaceSpaceMembers(ctx context.Context, spaceID int64, members []*model.SpaceUser) error
	CountMembersBySpaceIDs(ctx context.Context, spaceIDs []int64) (map[int64]int64, error)
}
