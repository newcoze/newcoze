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
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"github.com/newcoze/newcoze/backend/bizpkg/config"
	"github.com/newcoze/newcoze/backend/bizpkg/config/system"
	uploadEntity "github.com/newcoze/newcoze/backend/domain/upload/entity"
	userEntity "github.com/newcoze/newcoze/backend/domain/user/entity"
	"github.com/newcoze/newcoze/backend/domain/user/internal/dal/model"
	"github.com/newcoze/newcoze/backend/domain/user/repository"
	"github.com/newcoze/newcoze/backend/infra/idgen"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/lang/conv"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/pkg/lang/slices"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/types/consts"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type Components struct {
	IconOSS      storage.Storage
	IDGen        idgen.IDGenerator
	UserRepo     repository.UserRepository
	SpaceRepo    repository.SpaceRepository
	SessionStore *SessionStore
}

func NewUserDomain(ctx context.Context, c *Components) User {
	return &userImpl{Components: c}
}

type userImpl struct {
	*Components
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func sessionTTL() time.Duration {
	if sys := config.System(); sys != nil {
		if days := sys.GetCachedSecuritySettings().SessionTTLDays; days > 0 {
			return time.Duration(days) * 24 * time.Hour
		}
	}
	return consts.DefaultSessionDuration
}

func defaultLocale() string {
	if sys := config.System(); sys != nil {
		return system.NormalizeLocale(sys.GetCachedSettings().DefaultLocale)
	}
	return system.DefaultLocaleZH
}

func (u *userImpl) Login(ctx context.Context, email, password string) (*userEntity.User, error) {
	email = normalizeEmail(email)
	userModel, exist, err := u.UserRepo.GetUsersByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if !exist {
		return nil, errorx.New(errno.ErrUserInfoInvalidateCode)
	}
	if userModel.Status != model.UserStatusActive {
		return nil, errorx.New(errno.ErrUserPermissionCode, errorx.KV("msg", "account is disabled"))
	}

	valid, err := verifyPassword(password, userModel.Password)
	if err != nil {
		return nil, err
	}
	if !valid {
		return nil, errorx.New(errno.ErrUserInfoInvalidateCode)
	}

	token, _, err := u.SessionStore.Create(ctx, userModel.ID, sessionTTL())
	if err != nil {
		return nil, fmt.Errorf("create redis session: %w", err)
	}

	resURL, _ := u.IconOSS.GetObjectUrl(ctx, userModel.IconURI)
	out := userPo2Do(userModel, resURL)
	out.SessionKey = token
	return out, nil
}

func (u *userImpl) LogoutToken(ctx context.Context, token string) error {
	return u.SessionStore.RevokeToken(ctx, token)
}

func (u *userImpl) Logout(ctx context.Context, userID int64) error {
	return u.SessionStore.RevokeAllForUser(ctx, userID)
}

func (u *userImpl) ResetPassword(ctx context.Context, email, password string) error {
	email = normalizeEmail(email)
	userModel, exist, err := u.UserRepo.GetUsersByEmail(ctx, email)
	if err != nil {
		return err
	}
	if !exist {
		return errorx.New(errno.ErrUserResourceNotFound, errorx.KV("type", "user"), errorx.KV("id", email))
	}
	return u.ResetPasswordByID(ctx, userModel.ID, password)
}

func (u *userImpl) ResetPasswordByID(ctx context.Context, userID int64, password string) error {
	if len(password) < 8 {
		return errorx.New(errno.ErrUserInvalidParamCode, errorx.KV("msg", "password must be at least 8 characters"))
	}
	if _, err := u.UserRepo.GetUserByID(ctx, userID); err != nil {
		return errorx.New(errno.ErrUserResourceNotFound, errorx.KV("type", "user"), errorx.KV("id", strconv.FormatInt(userID, 10)))
	}
	hashed, err := hashPassword(password)
	if err != nil {
		return err
	}
	if err := u.UserRepo.UpdatePasswordByID(ctx, userID, hashed); err != nil {
		return err
	}
	// Immediately revoke every active session after password reset.
	return u.SessionStore.RevokeAllForUser(ctx, userID)
}

func (u *userImpl) VerifyPasswordByID(ctx context.Context, userID int64, password string) (bool, error) {
	if userID <= 0 || password == "" {
		return false, nil
	}
	userModel, err := u.UserRepo.GetUserByID(ctx, userID)
	if err != nil {
		return false, err
	}
	return verifyPassword(password, userModel.Password)
}

func (u *userImpl) HasActiveSession(ctx context.Context, userID int64) (bool, error) {
	if u.SessionStore == nil || userID <= 0 {
		return false, nil
	}
	return u.SessionStore.HasActiveSession(ctx, userID)
}

func (u *userImpl) GetUserInfo(ctx context.Context, userID int64) (*userEntity.User, error) {
	if userID <= 0 {
		return nil, errorx.New(errno.ErrUserInvalidParamCode, errorx.KVf("msg", "invalid user id : %d", userID))
	}
	userModel, err := u.UserRepo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	resURL, _ := u.IconOSS.GetObjectUrl(ctx, userModel.IconURI)
	return userPo2Do(userModel, resURL), nil
}

func (u *userImpl) UpdateAvatar(ctx context.Context, userID int64, ext string, imagePayload []byte) (string, error) {
	var contentType string
	switch ext {
	case "png":
		contentType = "image/png"
	case "jpg", "jpeg":
		ext = "jpg"
		contentType = "image/jpeg"
	case "gif":
		contentType = "image/gif"
	case "webp":
		contentType = "image/webp"
	default:
		return "", errorx.New(errno.ErrUserInvalidParamCode, errorx.KV("msg", "上传文件内容不是有效的图片格式"))
	}
	avatarKey := "user_avatar/" + strconv.FormatInt(userID, 10) + "." + ext
	if err := u.IconOSS.PutObject(ctx, avatarKey, imagePayload, storage.WithContentType(contentType)); err != nil {
		return "", err
	}
	if err := u.UserRepo.UpdateAvatar(ctx, userID, avatarKey); err != nil {
		return "", err
	}
	return u.IconOSS.GetObjectUrl(ctx, avatarKey)
}

func (u *userImpl) ValidateProfileUpdate(ctx context.Context, req *ValidateProfileUpdateRequest) (*ValidateProfileUpdateResponse, error) {
	if req.UniqueName == nil && req.Email == nil {
		return nil, errorx.New(errno.ErrUserInvalidParamCode, errorx.KV("msg", "missing parameter"))
	}
	if req.UniqueName != nil {
		uniqueName := ptr.From(req.UniqueName)
		charNum := utf8.RuneCountInString(uniqueName)
		if charNum < 2 || charNum > 32 {
			return &ValidateProfileUpdateResponse{
				Code: UniqueNameTooShortOrTooLong,
				Msg:  "unique name length should be between 2 and 32",
			}, nil
		}
		exist, err := u.UserRepo.CheckUniqueNameExist(ctx, uniqueName)
		if err != nil {
			return nil, err
		}
		if exist {
			return &ValidateProfileUpdateResponse{
				Code: UniqueNameExist,
				Msg:  "unique name existed",
			}, nil
		}
	}
	return &ValidateProfileUpdateResponse{Code: ValidateSuccess, Msg: "success"}, nil
}

const nicknameInvalidMsg = "昵称长度需为 1~64 个字符且不能包含 HTML 标签"

// ValidateNickname trims surrounding whitespace and enforces plain-text nicknames of 1~64 characters.
func ValidateNickname(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	charNum := utf8.RuneCountInString(trimmed)
	if charNum < 1 || charNum > 64 || strings.ContainsAny(trimmed, "<>") {
		return "", errors.New(nicknameInvalidMsg)
	}
	return trimmed, nil
}

func (u *userImpl) UpdateProfile(ctx context.Context, req *UpdateProfileRequest) error {
	updates := map[string]any{"updated_at": time.Now().UnixMilli()}
	if req.UniqueName != nil {
		resp, err := u.ValidateProfileUpdate(ctx, &ValidateProfileUpdateRequest{UniqueName: req.UniqueName})
		if err != nil {
			return err
		}
		if resp.Code != ValidateSuccess {
			return errorx.New(errno.ErrUserInvalidParamCode, errorx.KV("msg", resp.Msg))
		}
		updates["unique_name"] = ptr.From(req.UniqueName)
	}
	if req.Name != nil {
		trimmedName, err := ValidateNickname(ptr.From(req.Name))
		if err != nil {
			return errorx.New(errno.ErrUserInvalidParamCode, errorx.KV("msg", nicknameInvalidMsg))
		}
		updates["name"] = trimmedName
	}
	if req.Description != nil {
		updates["description"] = ptr.From(req.Description)
	}
	if req.Locale != nil {
		updates["locale"] = system.NormalizeLocale(ptr.From(req.Locale))
	}
	return u.UserRepo.UpdateProfile(ctx, req.UserID, updates)
}

// Create inserts a new user WITHOUT auto-creating any personal space.
func (u *userImpl) Create(ctx context.Context, req *CreateUserRequest) (*userEntity.User, error) {
	email := normalizeEmail(req.Email)
	exist, err := u.UserRepo.CheckEmailExist(ctx, email)
	if err != nil {
		return nil, err
	}
	if exist {
		return nil, errorx.New(errno.ErrUserEmailAlreadyExistCode, errorx.KV("email", email))
	}

	uniqueName := strings.TrimSpace(req.UniqueName)
	if uniqueName != "" {
		exist, err = u.UserRepo.CheckUniqueNameExist(ctx, uniqueName)
		if err != nil {
			return nil, err
		}
		if exist {
			return nil, errorx.New(errno.ErrUserUniqueNameAlreadyExistCode, errorx.KV("name", uniqueName))
		}
	} else {
		uniqueName = u.getUniqueNameFromEmail(ctx, email)
	}

	hashedPassword, err := hashPassword(req.Password)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = strings.Split(email, "@")[0]
	}
	locale := req.Locale
	if strings.TrimSpace(locale) == "" {
		locale = defaultLocale()
	} else {
		locale = system.NormalizeLocale(locale)
	}

	userID, err := u.IDGen.GenID(ctx)
	if err != nil {
		return nil, fmt.Errorf("generate id error: %w", err)
	}
	now := time.Now().UnixMilli()
	newUser := &model.User{
		ID:          userID,
		IconURI:     uploadEntity.UserIconURI,
		Name:        name,
		UniqueName:  uniqueName,
		Email:       email,
		Password:    hashedPassword,
		Description: req.Description,
		Locale:      locale,
		IsAdmin:     req.IsAdmin,
		Status:      model.UserStatusActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := u.UserRepo.CreateUser(ctx, newUser); err != nil {
		return nil, fmt.Errorf("insert user failed: %w", err)
	}
	iconURL, _ := u.IconOSS.GetObjectUrl(ctx, newUser.IconURI)
	return userPo2Do(newUser, iconURL), nil
}

// EnsureInitialAdmin creates a single default administrator account ONLY when the user table is empty.
// On greenfield boot it also creates a default workspace and adds the administrator as an editor.
// For existing deployments where the default administrator belongs to no workspace yet, the
// default workspace is created and assigned as well (idempotent, never duplicates).
func (u *userImpl) EnsureInitialAdmin(ctx context.Context, email, password, name string) error {
	count, err := u.UserRepo.CountUsers(ctx)
	if err != nil {
		return err
	}
	email = normalizeEmail(email)
	if email == "" {
		email = "admin@newcoze.local"
	}
	if count == 0 {
		generated := false
		if password == "" {
			raw := make([]byte, 12)
			if _, rErr := rand.Read(raw); rErr != nil {
				return fmt.Errorf("generate initial admin password: %w", rErr)
			}
			password = base64.RawURLEncoding.EncodeToString(raw)
			generated = true
		}
		if strings.TrimSpace(name) == "" {
			name = "管理员"
		}
		admin, err := u.Create(ctx, &CreateUserRequest{
			Email:    email,
			Password: password,
			Name:     name,
			Locale:   system.DefaultLocaleZH,
			IsAdmin:  true,
		})
		if err != nil {
			return err
		}
		if generated {
			logs.CtxWarnf(ctx, "[bootstrap] initialized default admin account email=%s generated_password=%s (please save and change immediately)", email, password)
		} else {
			logs.CtxWarnf(ctx, "[bootstrap] initialized default admin account email=%s (please change password in production)", email)
		}
		return u.ensureDefaultWorkspaceForAdmin(ctx, admin.UserID)
	}

	// Existing database: only backfill when the default admin has no workspace membership.
	admin, exist, err := u.UserRepo.GetUsersByEmail(ctx, email)
	if err != nil {
		return err
	}
	if !exist || admin == nil || !admin.IsAdmin {
		return nil
	}
	return u.ensureDefaultWorkspaceForAdmin(ctx, admin.ID)
}

// ensureDefaultWorkspaceForAdmin creates a default workspace owned by / containing the given
// admin when that admin is not a member of any workspace yet.
func (u *userImpl) ensureDefaultWorkspaceForAdmin(ctx context.Context, adminID int64) error {
	spaces, err := u.GetUserSpaceList(ctx, adminID)
	if err != nil {
		return err
	}
	if len(spaces) > 0 {
		return nil
	}
	const defaultSpaceName = "默认工作空间"
	sp, err := u.CreateSpace(ctx, adminID, defaultSpaceName, "系统初始化创建的默认工作空间")
	if err != nil {
		return err
	}
	if err := u.ReplaceSpaceMembers(ctx, sp.ID, []SpaceMemberInput{
		{UserID: adminID, RoleType: userEntity.SpaceRoleEditor},
	}); err != nil {
		return err
	}
	logs.CtxWarnf(ctx, "[bootstrap] initialized default workspace space_id=%d for admin user_id=%d", sp.ID, adminID)
	return nil
}

func (u *userImpl) getUniqueNameFromEmail(ctx context.Context, email string) string {
	arr := strings.Split(email, "@")
	if len(arr) != 2 {
		return email
	}
	username := arr[0]
	exist, err := u.UserRepo.CheckUniqueNameExist(ctx, username)
	if err != nil || exist {
		return email
	}
	return username
}

// ValidateSession verifies the opaque token against Redis AND reads live DB status/is_admin/locale.
func (u *userImpl) ValidateSession(ctx context.Context, sessionKey string) (*userEntity.Session, bool, error) {
	uid, hash, createdAt, expiresAt, ok, err := u.SessionStore.Lookup(ctx, sessionKey)
	if err != nil || !ok {
		return nil, false, err
	}
	userModel, err := u.UserRepo.GetUserByID(ctx, uid)
	if err != nil {
		return nil, false, nil
	}
	if userModel.Status != model.UserStatusActive {
		_ = u.SessionStore.RevokeAllForUser(ctx, uid)
		return nil, false, nil
	}
	return &userEntity.Session{
		UserID:    userModel.ID,
		Locale:    system.NormalizeLocale(userModel.Locale),
		UserEmail: userModel.Email,
		IsAdmin:   userModel.IsAdmin,
		TokenHash: hash,
		CreatedAt: createdAt,
		ExpiresAt: expiresAt,
	}, true, nil
}

func (u *userImpl) MGetUserProfiles(ctx context.Context, userIDs []int64) ([]*userEntity.User, error) {
	userModels, err := u.UserRepo.GetUsersByIDs(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	users := make([]*userEntity.User, 0, len(userModels))
	for _, um := range userModels {
		resURL, _ := u.IconOSS.GetObjectUrl(ctx, um.IconURI)
		users = append(users, userPo2Do(um, resURL))
	}
	return users, nil
}

func (u *userImpl) GetUserProfiles(ctx context.Context, userID int64) (*userEntity.User, error) {
	userInfos, err := u.MGetUserProfiles(ctx, []int64{userID})
	if err != nil {
		return nil, err
	}
	if len(userInfos) == 0 {
		return nil, errorx.New(errno.ErrUserResourceNotFound, errorx.KV("type", "user"), errorx.KV("id", conv.Int64ToStr(userID)))
	}
	return userInfos[0], nil
}

func (u *userImpl) GetUserSpaceList(ctx context.Context, userID int64) ([]*userEntity.Space, error) {
	userSpaces, err := u.SpaceRepo.GetSpaceList(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(userSpaces) == 0 {
		return []*userEntity.Space{}, nil
	}
	roleMap := make(map[int64]userEntity.SpaceRole, len(userSpaces))
	spaceIDs := make([]int64, 0, len(userSpaces))
	for _, us := range userSpaces {
		roleMap[us.SpaceID] = userEntity.SpaceRole(us.RoleType)
		spaceIDs = append(spaceIDs, us.SpaceID)
	}
	spaceModels, err := u.SpaceRepo.GetSpaceByIDs(ctx, spaceIDs)
	if err != nil {
		return nil, err
	}
	urls := u.signSpaceIcons(ctx, spaceModels)
	return slices.Transform(spaceModels, func(sm *model.Space) *userEntity.Space {
		do := spacePo2Do(sm, urls[sm.IconURI])
		do.RoleType = roleMap[sm.ID]
		return do
	}), nil
}

func (u *userImpl) GetUserSpaceBySpaceID(ctx context.Context, spaceIDs []int64) ([]*userEntity.Space, error) {
	if len(spaceIDs) == 0 {
		return []*userEntity.Space{}, nil
	}
	spaceModels, err := u.SpaceRepo.GetSpaceByIDs(ctx, spaceIDs)
	if err != nil {
		return nil, err
	}
	urls := u.signSpaceIcons(ctx, spaceModels)
	return slices.Transform(spaceModels, func(sm *model.Space) *userEntity.Space {
		return spacePo2Do(sm, urls[sm.IconURI])
	}), nil
}

func (u *userImpl) GetSpaceUserRole(ctx context.Context, spaceID, userID int64) (userEntity.SpaceRole, bool, error) {
	role, ok, err := u.SpaceRepo.GetSpaceUserRole(ctx, spaceID, userID)
	if err != nil || !ok {
		return userEntity.SpaceRoleNone, false, err
	}
	return userEntity.SpaceRole(role), true, nil
}

func (u *userImpl) ListUsers(ctx context.Context, keyword string, page, pageSize int) ([]*userEntity.User, int64, error) {
	models, total, err := u.UserRepo.ListUsers(ctx, keyword, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	out := make([]*userEntity.User, 0, len(models))
	for _, m := range models {
		iconURL, _ := u.IconOSS.GetObjectUrl(ctx, m.IconURI)
		out = append(out, userPo2Do(m, iconURL))
	}
	return out, total, nil
}

func (u *userImpl) AdminUpdateUser(ctx context.Context, userID int64, name, description, locale *string, isAdmin *bool, status *int16) error {
	if status != nil && *status != model.UserStatusActive && *status != model.UserStatusDisabled {
		return errorx.New(errno.ErrUserInvalidParamCode, errorx.KV("msg", "invalid status, must be 0 or 1"))
	}
	if _, err := u.UserRepo.GetUserByID(ctx, userID); err != nil {
		return errorx.New(errno.ErrUserResourceNotFound, errorx.KV("type", "user"), errorx.KV("id", strconv.FormatInt(userID, 10)))
	}
	if isAdmin != nil || status != nil {
		if err := u.UserRepo.UpdateAdminOrStatus(ctx, userID, isAdmin, status); err != nil {
			if errors.Is(err, repository.ErrLastAdmin) {
				return errorx.New(errno.ErrUserPermissionCode, errorx.KV("msg", err.Error()))
			}
			return err
		}
		if status != nil && *status != model.UserStatusActive {
			_ = u.SessionStore.RevokeAllForUser(ctx, userID)
		}
	}
	updates := map[string]any{}
	if name != nil {
		trimmedName, err := ValidateNickname(*name)
		if err != nil {
			return errorx.New(errno.ErrUserInvalidParamCode, errorx.KV("msg", nicknameInvalidMsg))
		}
		updates["name"] = trimmedName
	}
	if description != nil {
		updates["description"] = *description
	}
	if locale != nil {
		updates["locale"] = system.NormalizeLocale(*locale)
	}
	if len(updates) > 0 {
		return u.UserRepo.UpdateProfile(ctx, userID, updates)
	}
	return nil
}

func (u *userImpl) ListAllSpaces(ctx context.Context, keyword string, page, pageSize int) ([]*SpaceSummary, int64, error) {
	spaces, total, err := u.SpaceRepo.ListAllSpaces(ctx, keyword, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]int64, 0, len(spaces))
	for _, s := range spaces {
		ids = append(ids, s.ID)
	}
	counts, err := u.SpaceRepo.CountMembersBySpaceIDs(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	urls := u.signSpaceIcons(ctx, spaces)
	out := make([]*SpaceSummary, 0, len(spaces))
	for _, s := range spaces {
		out = append(out, &SpaceSummary{
			Space:       spacePo2Do(s, urls[s.IconURI]),
			MemberCount: counts[s.ID],
		})
	}
	return out, total, nil
}

func (u *userImpl) CreateSpace(ctx context.Context, creatorID int64, name, description string) (*userEntity.Space, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errorx.New(errno.ErrUserInvalidParamCode, errorx.KV("msg", "space name is required"))
	}
	sid, err := u.IDGen.GenID(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	po := &model.Space{
		ID:          sid,
		Name:        name,
		Description: strings.TrimSpace(description),
		IconURI:     uploadEntity.EnterpriseIconURI,
		CreatedBy:   creatorID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := u.SpaceRepo.CreateSpace(ctx, po); err != nil {
		return nil, err
	}
	iconURL, _ := u.IconOSS.GetObjectUrl(ctx, po.IconURI)
	return spacePo2Do(po, iconURL), nil
}

func (u *userImpl) UpdateSpace(ctx context.Context, spaceID int64, name, description string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errorx.New(errno.ErrUserInvalidParamCode, errorx.KV("msg", "space name is required"))
	}
	return u.SpaceRepo.UpdateSpace(ctx, spaceID, name, strings.TrimSpace(description), "")
}

func (u *userImpl) DeleteSpace(ctx context.Context, spaceID int64) error {
	return u.SpaceRepo.DeleteSpaceCascade(ctx, spaceID)
}

func (u *userImpl) ListSpaceMembers(ctx context.Context, spaceID int64) ([]*userEntity.SpaceMember, error) {
	rows, err := u.SpaceRepo.ListSpaceMembers(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []*userEntity.SpaceMember{}, nil
	}
	uids := make([]int64, 0, len(rows))
	for _, r := range rows {
		uids = append(uids, r.UserID)
	}
	users, err := u.UserRepo.GetUsersByIDs(ctx, uids)
	if err != nil {
		return nil, err
	}
	umap := make(map[int64]*model.User, len(users))
	for _, usr := range users {
		umap[usr.ID] = usr
	}
	out := make([]*userEntity.SpaceMember, 0, len(rows))
	for _, r := range rows {
		m := &userEntity.SpaceMember{
			UserID:    r.UserID,
			RoleType:  userEntity.SpaceRole(r.RoleType),
			CreatedAt: r.CreatedAt,
			UpdatedAt: r.UpdatedAt,
		}
		if usr, ok := umap[r.UserID]; ok {
			m.Name = usr.Name
			m.Email = usr.Email
			m.Status = usr.Status
			m.IconURL, _ = u.IconOSS.GetObjectUrl(ctx, usr.IconURI)
		}
		out = append(out, m)
	}
	return out, nil
}

func (u *userImpl) ReplaceSpaceMembers(ctx context.Context, spaceID int64, members []SpaceMemberInput) error {
	dedup := make(map[int64]model.SpaceUser, len(members))
	now := time.Now().UnixMilli()
	for _, m := range members {
		if m.UserID <= 0 {
			continue
		}
		role := int16(m.RoleType)
		if role != model.SpaceRoleEditor && role != model.SpaceRoleViewer {
			return errorx.New(errno.ErrUserInvalidParamCode, errorx.KV("msg", "role_type must be 1 (editor) or 2 (viewer)"))
		}
		dedup[m.UserID] = model.SpaceUser{
			SpaceID:   spaceID,
			UserID:    m.UserID,
			RoleType:  role,
			CreatedAt: now,
			UpdatedAt: now,
		}
	}
	list := make([]*model.SpaceUser, 0, len(dedup))
	for _, v := range dedup {
		item := v
		list = append(list, &item)
	}
	return u.SpaceRepo.ReplaceSpaceMembers(ctx, spaceID, list)
}

func (u *userImpl) GetUserSpaceRolesMap(ctx context.Context, userIDs []int64) (map[int64][]*userEntity.Space, error) {
	out := make(map[int64][]*userEntity.Space, len(userIDs))
	for _, uid := range userIDs {
		spaces, err := u.GetUserSpaceList(ctx, uid)
		if err != nil {
			return nil, err
		}
		out[uid] = spaces
	}
	return out, nil
}

func (u *userImpl) signSpaceIcons(ctx context.Context, spaces []*model.Space) map[string]string {
	urls := make(map[string]string)
	for _, sm := range spaces {
		if sm.IconURI == "" {
			continue
		}
		if _, ok := urls[sm.IconURI]; ok {
			continue
		}
		if url, err := u.IconOSS.GetObjectUrl(ctx, sm.IconURI); err == nil {
			urls[sm.IconURI] = url
		}
	}
	return urls
}

func spacePo2Do(space *model.Space, iconURL string) *userEntity.Space {
	return &userEntity.Space{
		ID:          space.ID,
		Name:        space.Name,
		Description: space.Description,
		IconURL:     iconURL,
		SpaceType:   userEntity.SpaceTypeTeam,
		CreatedBy:   space.CreatedBy,
		CreatedAt:   space.CreatedAt,
		UpdatedAt:   space.UpdatedAt,
	}
}

type argon2Params struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
	saltLength  uint32
	keyLength   uint32
}

var defaultArgon2Params = &argon2Params{
	memory:      64 * 1024,
	iterations:  3,
	parallelism: 4,
	saltLength:  16,
	keyLength:   32,
}

func hashPassword(password string) (string, error) {
	p := defaultArgon2Params
	salt := make([]byte, p.saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, p.iterations, p.memory, p.parallelism, p.keyLength)
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		p.memory, p.iterations, p.parallelism, b64Salt, b64Hash), nil
}

func verifyPassword(password, encodedHash string) (bool, error) {
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 {
		return false, fmt.Errorf("invalid hash format")
	}
	var p argon2Params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.iterations, &p.parallelism); err != nil {
		return false, err
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, err
	}
	decodedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, err
	}
	computedHash := argon2.IDKey([]byte(password), salt, p.iterations, p.memory, p.parallelism, uint32(len(decodedHash)))
	return subtle.ConstantTimeCompare(decodedHash, computedHash) == 1, nil
}

func userPo2Do(m *model.User, iconURL string) *userEntity.User {
	return &userEntity.User{
		UserID:      m.ID,
		Name:        m.Name,
		UniqueName:  m.UniqueName,
		Email:       m.Email,
		Description: m.Description,
		IconURI:     m.IconURI,
		IconURL:     iconURL,
		Locale:      system.NormalizeLocale(m.Locale),
		IsAdmin:     m.IsAdmin,
		Status:      m.Status,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
}
