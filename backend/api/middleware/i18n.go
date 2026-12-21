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
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/bizpkg/config"
	"github.com/newcoze/newcoze/backend/bizpkg/config/system"
	"github.com/newcoze/newcoze/backend/domain/user/entity"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/pkg/i18n"
	"github.com/newcoze/newcoze/backend/types/consts"
)

func I18nMW() app.HandlerFunc {
	return func(c context.Context, ctx *app.RequestContext) {
		if session, ok := ctxcache.Get[*entity.Session](c, consts.SessionDataKeyInCtx); ok && session != nil && session.Locale != "" {
			c = i18n.SetLocale(c, system.NormalizeLocale(session.Locale))
			ctx.Next(c)
			return
		}

		defaultLoc := system.DefaultLocaleZH
		if sys := config.System(); sys != nil {
			defaultLoc = system.NormalizeLocale(sys.GetCachedSettings().DefaultLocale)
		}

		locale := defaultLoc
		if acceptLanguage := strings.TrimSpace(string(ctx.Request.Header.Get("Accept-Language"))); acceptLanguage != "" {
			parts := strings.Split(acceptLanguage, ",")
			if len(parts) > 0 {
				primary := strings.TrimSpace(strings.Split(parts[0], ";")[0])
				if primary != "" {
					locale = system.NormalizeLocale(primary)
				}
			}
		}

		c = i18n.SetLocale(c, locale)
		ctx.Next(c)
	}
}
