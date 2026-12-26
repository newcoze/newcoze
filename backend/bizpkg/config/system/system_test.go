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

package system

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDefaultSettings(t *testing.T) {
	def := DefaultSettings()
	require.Equal(t, DefaultDocsURL, def.DocsURL)
	require.Equal(t, DefaultLocaleZH, def.DefaultLocale)
	require.Equal(t, DefaultSessionDays, def.SessionTTLDays)
	require.Equal(t, DefaultCookieSameSite, def.CookieSameSite)
	require.Equal(t, DefaultCookieSecure, def.CookieSecure)
}

func TestNormalizeCookieSettings(t *testing.T) {
	require.Equal(t, "lax", NormalizeCookieSameSite(""))
	require.Equal(t, "lax", NormalizeCookieSameSite("invalid"))
	require.Equal(t, "strict", NormalizeCookieSameSite("Strict"))
	require.Equal(t, "none", NormalizeCookieSameSite(" NONE "))

	require.Equal(t, "auto", NormalizeCookieSecure(""))
	require.Equal(t, "auto", NormalizeCookieSecure("weird"))
	require.Equal(t, "true", NormalizeCookieSecure("TRUE"))
	require.Equal(t, "true", NormalizeCookieSecure("1"))
	require.Equal(t, "false", NormalizeCookieSecure("false"))
	require.Equal(t, "false", NormalizeCookieSecure("0"))
}

func TestSplitAndValidateCORSOrigins(t *testing.T) {
	require.Empty(t, SplitCORSOrigins(""))
	require.Equal(t,
		[]string{"https://a.example.com", "http://localhost:3000", "https://b.example.com"},
		SplitCORSOrigins("https://a.example.com/, http://localhost:3000\nhttps://b.example.com;"),
	)

	require.NoError(t, ValidateCORSOrigins(""))
	require.NoError(t, ValidateCORSOrigins("*"))
	require.NoError(t, ValidateCORSOrigins("https://app.example.com, http://localhost:8080"))
	require.Error(t, ValidateCORSOrigins("ftp://app.example.com"))
	require.Error(t, ValidateCORSOrigins("app.example.com"))
	require.Error(t, ValidateCORSOrigins("https://app.example.com?foo=bar"))
	require.Error(t, ValidateCORSOrigins("https://app.example.com#frag"))
}
