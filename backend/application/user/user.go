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

package user

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/newcoze/newcoze/backend/api/model/app/developer_api"
	"github.com/newcoze/newcoze/backend/api/model/passport"
	"github.com/newcoze/newcoze/backend/api/model/playground"
	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	"github.com/newcoze/newcoze/backend/domain/user/entity"
	user "github.com/newcoze/newcoze/backend/domain/user/service"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	langSlices "github.com/newcoze/newcoze/backend/pkg/lang/slices"
	"github.com/newcoze/newcoze/backend/types/errno"
)

var UserApplicationSVC = &UserApplicationService{}

type UserApplicationService struct {
	oss       storage.Storage
	DomainSVC user.User
}

func (u *UserApplicationService) PassportWebLogoutGet(ctx context.Context, token string, req *passport.PassportWebLogoutGetRequest) (*passport.PassportWebLogoutGetResponse, error) {
	if token != "" {
		if err := u.DomainSVC.LogoutToken(ctx, token); err != nil {
			return nil, err
		}
	}
	return &passport.PassportWebLogoutGetResponse{Code: 0}, nil
}

func (u *UserApplicationService) PassportWebEmailLoginPost(ctx context.Context, req *passport.PassportWebEmailLoginPostRequest) (*passport.PassportWebEmailLoginPostResponse, string, error) {
	userInfo, err := u.DomainSVC.Login(ctx, req.GetEmail(), req.GetPassword())
	if err != nil {
		return nil, "", err
	}
	return &passport.PassportWebEmailLoginPostResponse{
		Data: userDo2PassportTo(userInfo),
		Code: 0,
	}, userInfo.SessionKey, nil
}

func (u *UserApplicationService) PassportWebEmailPasswordResetGet(ctx context.Context, req *passport.PassportWebEmailPasswordResetGetRequest) (*passport.PassportWebEmailPasswordResetGetResponse, error) {
	session := ctxutil.GetUserSessionFromCtx(ctx)
	if session == nil {
		return nil, errorx.New(errno.ErrUserAuthenticationFailed, errorx.KV("reason", "session data is nil"))
	}
	if req.GetEmail() != "" && !strings.EqualFold(session.UserEmail, req.GetEmail()) {
		return nil, errorx.New(errno.ErrUserPermissionCode, errorx.KV("msg", "email mismatch"))
	}
	if strings.TrimSpace(req.GetOldPassword()) == "" {
		return nil, errorx.New(errno.ErrUserInvalidParamCode, errorx.KV("msg", "current password is required"))
	}
	valid, err := u.DomainSVC.VerifyPasswordByID(ctx, session.UserID, req.GetOldPassword())
	if err != nil {
		return nil, err
	}
	if !valid {
		return nil, errorx.New(errno.ErrUserInvalidParamCode, errorx.KV("msg", "current password is incorrect"))
	}
	if err := u.DomainSVC.ResetPasswordByID(ctx, session.UserID, req.GetPassword()); err != nil {
		return nil, err
	}
	return &passport.PassportWebEmailPasswordResetGetResponse{Code: 0}, nil
}

func (u *UserApplicationService) PassportAccountInfoV2(ctx context.Context, req *passport.PassportAccountInfoV2Request) (*passport.PassportAccountInfoV2Response, error) {
	userID := ctxutil.MustGetUIDFromCtx(ctx)
	userInfo, err := u.DomainSVC.GetUserInfo(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &passport.PassportAccountInfoV2Response{
		Data: userDo2PassportTo(userInfo),
		Code: 0,
	}, nil
}

func (u *UserApplicationService) UserUpdateAvatar(ctx context.Context, _ string, req *passport.UserUpdateAvatarRequest) (*passport.UserUpdateAvatarResponse, error) {
	detectedType := http.DetectContentType(req.GetAvatar())
	if idx := strings.IndexByte(detectedType, ';'); idx >= 0 {
		detectedType = detectedType[:idx]
	}
	detectedType = strings.TrimSpace(detectedType)
	var ext string
	switch detectedType {
	case "image/jpeg":
		ext = "jpg"
	case "image/png":
		ext = "png"
	case "image/gif":
		ext = "gif"
	case "image/webp":
		ext = "webp"
	default:
		return nil, errorx.New(errno.ErrUserInvalidParamCode, errorx.KV("msg", "上传文件内容不是有效的图片格式"))
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	url, err := u.DomainSVC.UpdateAvatar(ctx, uid, ext, req.GetAvatar())
	if err != nil {
		return nil, err
	}
	return &passport.UserUpdateAvatarResponse{
		Data: &passport.UserUpdateAvatarResponseData{WebURI: url},
		Code: 0,
	}, nil
}

func (u *UserApplicationService) UserUpdateProfile(ctx context.Context, req *passport.UserUpdateProfileRequest) (*passport.UserUpdateProfileResponse, error) {
	userID := ctxutil.MustGetUIDFromCtx(ctx)
	if err := u.DomainSVC.UpdateProfile(ctx, &user.UpdateProfileRequest{
		UserID:      userID,
		Name:        req.Name,
		UniqueName:  req.UserUniqueName,
		Description: req.Description,
		Locale:      req.Locale,
	}); err != nil {
		return nil, err
	}
	return &passport.UserUpdateProfileResponse{Code: 0}, nil
}

func (u *UserApplicationService) GetSpaceListV2(ctx context.Context, req *playground.GetSpaceListV2Request) (*playground.GetSpaceListV2Response, error) {
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	spaces, err := u.DomainSVC.GetUserSpaceList(ctx, uid)
	if err != nil {
		return nil, err
	}
	botSpaces := langSlices.Transform(spaces, func(space *entity.Space) *playground.BotSpaceV2 {
		return &playground.BotSpaceV2{
			ID:          space.ID,
			Name:        space.Name,
			Description: space.Description,
			SpaceType:   playground.SpaceType_Team,
			RoleType:    int32(space.RoleType),
			IconURL:     space.IconURL,
		}
	})
	return &playground.GetSpaceListV2Response{
		Data: &playground.SpaceInfo{
			BotSpaceList:          botSpaces,
			HasPersonalSpace:      false,
			TeamSpaceNum:          int32(len(botSpaces)),
			RecentlyUsedSpaceList: botSpaces,
			Total:                 ptr.Of(int32(len(botSpaces))),
			HasMore:               ptr.Of(false),
		},
		Code: 0,
	}, nil
}

func (u *UserApplicationService) MGetUserBasicInfo(ctx context.Context, req *playground.MGetUserBasicInfoRequest) (*playground.MGetUserBasicInfoResponse, error) {
	userIDs, err := langSlices.TransformWithErrorCheck(req.GetUserIds(), func(s string) (int64, error) {
		return strconv.ParseInt(s, 10, 64)
	})
	if err != nil {
		return nil, errorx.WrapByCode(err, errno.ErrUserInvalidParamCode, errorx.KV("msg", "invalid user id"))
	}
	userInfos, err := u.DomainSVC.MGetUserProfiles(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	return &playground.MGetUserBasicInfoResponse{
		UserBasicInfoMap: langSlices.ToMap(userInfos, func(userInfo *entity.User) (string, *playground.UserBasicInfo) {
			return strconv.FormatInt(userInfo.UserID, 10), userDo2PlaygroundTo(userInfo)
		}),
		Code: 0,
	}, nil
}

func (u *UserApplicationService) UpdateUserProfileCheck(ctx context.Context, req *developer_api.UpdateUserProfileCheckRequest) (*developer_api.UpdateUserProfileCheckResponse, error) {
	if req.GetUserUniqueName() == "" {
		return &developer_api.UpdateUserProfileCheckResponse{Code: 0, Msg: "no content to update"}, nil
	}
	validateResp, err := u.DomainSVC.ValidateProfileUpdate(ctx, &user.ValidateProfileUpdateRequest{UniqueName: req.UserUniqueName})
	if err != nil {
		return nil, err
	}
	return &developer_api.UpdateUserProfileCheckResponse{
		Code: int64(validateResp.Code),
		Msg:  validateResp.Msg,
	}, nil
}

func (u *UserApplicationService) ValidateSession(ctx context.Context, sessionKey string) (*entity.Session, error) {
	session, exist, err := u.DomainSVC.ValidateSession(ctx, sessionKey)
	if err != nil {
		return nil, err
	}
	if !exist {
		return nil, errorx.New(errno.ErrUserAuthenticationFailed, errorx.KV("reason", "session not exist"))
	}
	return session, nil
}

func userDo2PassportTo(userDo *entity.User) *passport.User {
	var locale *string
	if userDo.Locale != "" {
		locale = ptr.Of(userDo.Locale)
	}
	return &passport.User{
		UserIDStr:      userDo.UserID,
		Name:           userDo.Name,
		ScreenName:     ptr.Of(userDo.Name),
		UserUniqueName: userDo.UniqueName,
		Email:          userDo.Email,
		Description:    userDo.Description,
		AvatarURL:      userDo.IconURL,
		AppUserInfo: &passport.AppUserInfo{
			UserUniqueName: userDo.UniqueName,
		},
		Locale:         locale,
		UserCreateTime: userDo.CreatedAt / 1000,
		IsAdmin:        ptr.Of(userDo.IsAdmin),
		Status:         ptr.Of(userDo.Status),
	}
}

func userDo2PlaygroundTo(userDo *entity.User) *playground.UserBasicInfo {
	return &playground.UserBasicInfo{
		UserId:         userDo.UserID,
		Username:       userDo.Name,
		UserUniqueName: ptr.Of(userDo.UniqueName),
		UserAvatar:     userDo.IconURL,
		CreateTime:     ptr.Of(userDo.CreatedAt / 1000),
	}
}
