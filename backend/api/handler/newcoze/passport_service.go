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

package newcoze

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol"

	"github.com/newcoze/newcoze/backend/api/model/passport"
	"github.com/newcoze/newcoze/backend/application/user"
	"github.com/newcoze/newcoze/backend/bizpkg/config"
	"github.com/newcoze/newcoze/backend/bizpkg/config/system"
	"github.com/newcoze/newcoze/backend/domain/user/entity"
	usersvc "github.com/newcoze/newcoze/backend/domain/user/service"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/types/consts"
)

func sessionCookieMaxAge() int {
	days := system.DefaultSessionDays
	if sys := config.System(); sys != nil && sys.GetCachedSecuritySettings().SessionTTLDays > 0 {
		days = sys.GetCachedSecuritySettings().SessionTTLDays
	}
	return days * 24 * 60 * 60
}

func sessionCookieAttrs(c *app.RequestContext) (protocol.CookieSameSite, bool) {
	rawSameSite := system.DefaultCookieSameSite
	rawSecure := system.DefaultCookieSecure
	if sys := config.System(); sys != nil {
		st := sys.GetCachedSecuritySettings()
		rawSameSite = system.NormalizeCookieSameSite(st.CookieSameSite)
		rawSecure = system.NormalizeCookieSecure(st.CookieSecure)
	}

	sameSite := protocol.CookieSameSiteLaxMode
	switch rawSameSite {
	case "strict":
		sameSite = protocol.CookieSameSiteStrictMode
	case "none":
		sameSite = protocol.CookieSameSiteNoneMode
	}

	var secure bool
	switch rawSecure {
	case "true":
		secure = true
	case "false":
		secure = sameSite == protocol.CookieSameSiteNoneMode
	default: // "auto"
		secure = strings.TrimSpace(os.Getenv(consts.UseSSL)) == "1" ||
			sameSite == protocol.CookieSameSiteNoneMode ||
			strings.EqualFold(strings.TrimSpace(c.Request.Header.Get("X-Forwarded-Proto")), "https")
	}
	return sameSite, secure
}

// PassportWebLogoutGet revokes the current browser session token in Redis and clears the cookie.
func PassportWebLogoutGet(ctx context.Context, c *app.RequestContext) {
	var req passport.PassportWebLogoutGetRequest
	_ = c.BindAndValidate(&req)

	token := string(c.Cookie(entity.SessionKey))
	resp, err := user.UserApplicationSVC.PassportWebLogoutGet(ctx, token, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}

	sameSite, secure := sessionCookieAttrs(c)
	c.SetCookie(entity.SessionKey, "", -1, "/", "", sameSite, secure, true)
	c.JSON(http.StatusOK, resp)
}

// PassportWebEmailLoginPost authenticates an active user and sets an opaque HttpOnly session cookie.
func PassportWebEmailLoginPost(ctx context.Context, c *app.RequestContext) {
	var req passport.PassportWebEmailLoginPostRequest
	if err := c.BindAndValidate(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}

	resp, sessionKey, err := user.UserApplicationSVC.PassportWebEmailLoginPost(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}

	sameSite, secure := sessionCookieAttrs(c)
	c.SetCookie(entity.SessionKey,
		sessionKey,
		sessionCookieMaxAge(),
		"/", "",
		sameSite,
		secure, true)
	c.JSON(http.StatusOK, resp)
}

// PassportWebEmailPasswordResetGet updates the authenticated user's own password and revokes sessions.
func PassportWebEmailPasswordResetGet(ctx context.Context, c *app.RequestContext) {
	if _, ok := c.GetQuery("password"); ok {
		invalidParamRequestResponse(c, "密码参数必须通过请求体提交，不支持 URL 参数传递")
		return
	}
	if _, ok := c.GetQuery("old_password"); ok {
		invalidParamRequestResponse(c, "密码参数必须通过请求体提交，不支持 URL 参数传递")
		return
	}
	var req passport.PassportWebEmailPasswordResetGetRequest
	if err := c.BindJSON(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}

	resp, err := user.UserApplicationSVC.PassportWebEmailPasswordResetGet(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}

	sameSite, secure := sessionCookieAttrs(c)
	c.SetCookie(entity.SessionKey, "", -1, "/", "", sameSite, secure, true)
	c.JSON(http.StatusOK, resp)
}

func PassportAccountInfoV2(ctx context.Context, c *app.RequestContext) {
	var req passport.PassportAccountInfoV2Request
	if err := c.BindAndValidate(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}

	resp, err := user.UserApplicationSVC.PassportAccountInfoV2(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func UserUpdateAvatar(ctx context.Context, c *app.RequestContext) {
	var req passport.UserUpdateAvatarRequest
	file, err := c.FormFile("avatar")
	if err != nil {
		logs.CtxErrorf(ctx, "Get Avatar Fail: %v", err)
		invalidParamRequestResponse(c, "missing avatar file")
		return
	}
	src, err := file.Open()
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	defer src.Close()

	fileContent, err := io.ReadAll(src)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	detectedType := http.DetectContentType(fileContent)
	if idx := strings.IndexByte(detectedType, ';'); idx >= 0 {
		detectedType = detectedType[:idx]
	}
	detectedType = strings.TrimSpace(detectedType)
	switch detectedType {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		invalidParamRequestResponse(c, "上传文件内容不是有效的图片格式")
		return
	}
	req.Avatar = fileContent
	resp, err := user.UserApplicationSVC.UserUpdateAvatar(ctx, detectedType, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func UserUpdateProfile(ctx context.Context, c *app.RequestContext) {
	var req passport.UserUpdateProfileRequest
	if err := c.BindAndValidate(&req); err != nil {
		invalidParamRequestResponse(c, err.Error())
		return
	}
	if req.Name != nil {
		trimmedName, err := usersvc.ValidateNickname(*req.Name)
		if err != nil {
			invalidParamRequestResponse(c, err.Error())
			return
		}
		req.Name = &trimmedName
	}
	resp, err := user.UserApplicationSVC.UserUpdateProfile(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}
