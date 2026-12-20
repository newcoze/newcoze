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
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/stretchr/testify/require"
)

func TestParseBearerAuthToken(t *testing.T) {
	cases := []struct {
		header string
		want   string
	}{
		{"Bearer pat_12345", "pat_12345"},
		{"bearer pat_lower", "pat_lower"},
		{"BEARER   pat_spaces  ", "pat_spaces"},
		{"Bearer tokenWithBearerInside", "tokenWithBearerInside"},
		{"Basic dXNlcjpwYXNz", ""},
		{"Bearer", ""},
		{"", ""},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, parseBearerAuthToken(tc.header), "header=%q", tc.header)
	}
}

func TestIsStaticFileIncludesSignedLocalFSAndHealthProbes(t *testing.T) {
	for _, p := range []string{
		"/api/static/default_icon/connector-newcoze.png",
		"/healthz",
		"/readyz",
		"/static/app.js",
		"/admin/index.html",
	} {
		ctx := app.NewContext(0)
		ctx.Request.SetRequestURI(p)
		require.True(t, isStaticFile(ctx), "expected static/public path: %s", p)
	}

	for _, p := range []string{
		"/api/bot/get_bot_info",
		"/v3/chat",
		"/v1/workflow/run",
	} {
		ctx := app.NewContext(0)
		ctx.Request.SetRequestURI(p)
		require.False(t, isStaticFile(ctx), "expected authenticated path: %s", p)
	}
}

func TestIsNeedOpenapiAuth(t *testing.T) {
	for _, p := range []string{
		"/v3/chat",
		"/v1/workflow/run",
		"/v1/bots/12345",
		"/v1/conversations/999/clear",
		"/open_api/knowledge/document/create",
	} {
		ctx := app.NewContext(0)
		ctx.Request.SetRequestURI(p)
		require.True(t, isNeedOpenapiAuth(ctx), "expected openapi auth: %s", p)
	}

	ctx := app.NewContext(0)
	ctx.Request.SetRequestURI("/api/user/me")
	require.False(t, isNeedOpenapiAuth(ctx))
}
