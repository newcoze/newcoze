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

package middleware

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/user/entity"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/pkg/i18n"
	"github.com/newcoze/newcoze/backend/types/consts"
)

func TestParseBearerAuthToken(t *testing.T) {
	cases := []struct {
		header string
		want   string
	}{
		{"Bearer ncz_12345", "ncz_12345"},
		{"bearer ncz_lower", "ncz_lower"},
		{"BEARER   ncz_spaces  ", "ncz_spaces"},
		{"Bearer tokenWithBearerInside", "tokenWithBearerInside"},
		{"Basic dXNlcjpwYXNz", ""},
		{"Bearer", ""},
		{"", ""},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, parseBearerAuthToken(tc.header), "header=%q", tc.header)
	}
}

func runI18n(ctx context.Context, acceptLang string) i18n.Locale {
	var got i18n.Locale
	rc := app.NewContext(0)
	if acceptLang != "" {
		rc.Request.Header.Set("Accept-Language", acceptLang)
	}
	rc.SetHandlers([]app.HandlerFunc{
		I18nMW(),
		func(c context.Context, _ *app.RequestContext) {
			got = i18n.GetLocale(c)
		},
	})
	rc.Next(ctx)
	return got
}

func TestI18nMWDefaultsToChineseAndRespectsSession(t *testing.T) {
	require.Equal(t, i18n.LocaleZH, runI18n(context.Background(), ""))
	require.Equal(t, i18n.LocaleEN, runI18n(context.Background(), "en-US;q=0.9,zh-CN;q=0.8"))
	require.Equal(t, i18n.LocaleZH, runI18n(context.Background(), "zh-CN,en-US;q=0.5"))

	ctx := ctxcache.Init(context.Background())
	ctxcache.Store(ctx, consts.SessionDataKeyInCtx, &entity.Session{Locale: "en-US"})
	require.Equal(t, i18n.LocaleEN, runI18n(ctx, "zh-CN"))
}
