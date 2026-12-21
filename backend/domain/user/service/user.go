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

package service

import (
	"context"

	"github.com/newcoze/newcoze/backend/domain/user/entity"
)

type UpdateProfileRequest struct {
	UserID      int64
	Name        *string
	UniqueName  *string
	Description *string
	Locale      *string
}

type ValidateProfileUpdateRequest struct {
	UniqueName *string
	Email      *string
}

type ValidateProfileUpdateResult int

const (
	ValidateSuccess             ValidateProfileUpdateResult = 0
	UniqueNameExist             ValidateProfileUpdateResult = 2
	UniqueNameTooShortOrTooLong ValidateProfileUpdateResult = 3
	EmailExist                  ValidateProfileUpdateResult = 5
)

type ValidateProfileUpdateResponse struct {
	Code ValidateProfileUpdateResult
	Msg  string
}

type CreateUserRequest struct {
	Email       string
	Password    string
	Name        string
	UniqueName  string
	Description string
	Locale      string
	IsAdmin     bool
}

type SpaceMemberInput struct {
	UserID   int64
	RoleType entity.SpaceRole
}

type SpaceSummary struct {
	Space       *entity.Space
	MemberCount int64
}

type User interface {
	SaasUserProvider
	Create(ctx context.Context, req *CreateUserRequest) (user *entity.User, err error)
	EnsureInitialAdmin(ctx context.Context, email, password, name string) error
	Login(ctx context.Context, email, password string) (user *entity.User, err error)
	LogoutToken(ctx context.Context, token string) error
	Logout(ctx context.Context, userID int64) error
	ResetPassword(ctx context.Context, email, password string) error
	ResetPasswordByID(ctx context.Context, userID int64, password string) error
	GetUserInfo(ctx context.Context, userID int64) (user *entity.User, err error)
	UpdateAvatar(ctx context.Context, userID int64, ext string, imagePayload []byte) (url string, err error)
	UpdateProfile(ctx context.Context, req *UpdateProfileRequest) error
	ValidateProfileUpdate(ctx context.Context, req *ValidateProfileUpdateRequest) (resp *ValidateProfileUpdateResponse, err error)
	GetUserProfiles(ctx context.Context, userID int64) (user *entity.User, err error)
	MGetUserProfiles(ctx context.Context, userIDs []int64) (users []*entity.User, err error)
	ValidateSession(ctx context.Context, sessionKey string) (session *entity.Session, exist bool, err error)

	// Space queries & RBAC
	GetUserSpaceList(ctx context.Context, userID int64) (spaces []*entity.Space, err error)
	GetUserSpaceBySpaceID(ctx context.Context, spaceID []int64) (spaces []*entity.Space, err error)
	GetSpaceUserRole(ctx context.Context, spaceID, userID int64) (entity.SpaceRole, bool, error)

	// Admin user & space management
	ListUsers(ctx context.Context, keyword string, page, pageSize int) ([]*entity.User, int64, error)
	AdminUpdateUser(ctx context.Context, userID int64, name, description, locale *string, isAdmin *bool, status *int16) error
	ListAllSpaces(ctx context.Context, keyword string, page, pageSize int) ([]*SpaceSummary, int64, error)
	CreateSpace(ctx context.Context, creatorID int64, name, description string) (*entity.Space, error)
	UpdateSpace(ctx context.Context, spaceID int64, name, description string) error
	DeleteSpace(ctx context.Context, spaceID int64) error
	ListSpaceMembers(ctx context.Context, spaceID int64) ([]*entity.SpaceMember, error)
	ReplaceSpaceMembers(ctx context.Context, spaceID int64, members []SpaceMemberInput) error
	GetUserSpaceRolesMap(ctx context.Context, userIDs []int64) (map[int64][]*entity.Space, error)
}

type SaasUserProvider interface {
	GetSaasUserInfo(ctx context.Context) (user *entity.SaasUserData, err error)
	GetUserBenefit(ctx context.Context) (benefit *entity.UserBenefit, err error)
}
