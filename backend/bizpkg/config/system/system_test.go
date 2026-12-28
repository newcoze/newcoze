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
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDefaultSettings(t *testing.T) {
	def := DefaultSettings()
	require.Equal(t, DefaultDocsURL, def.DocsURL)
	require.Equal(t, DefaultLocaleZH, def.DefaultLocale)
}

func TestDefaultSecuritySettings(t *testing.T) {
	def := DefaultSecuritySettings()
	require.Equal(t, DefaultSessionDays, def.SessionTTLDays)
	require.Equal(t, DefaultCookieSameSite, def.CookieSameSite)
	require.Equal(t, DefaultCookieSecure, def.CookieSecure)
	require.False(t, def.SSRFAllowPrivateNetwork)
	require.False(t, def.ExtDBAllowPrivateNetwork)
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

func TestNormalizeAndValidateSecuritySettings(t *testing.T) {
	valid, err := NormalizeAndValidateSecuritySettings(&SecuritySettings{
		SessionTTLDays:           14,
		CORSAllowOrigins:         " https://app.example.com ",
		CookieSameSite:           "STRICT",
		CookieSecure:             "TRUE",
		SSRFAllowPrivateNetwork:  true,
		SSRFAllowHosts:           " internal.svc ",
		SSRFAllowCIDRs:           " 10.0.0.0/8 ",
		ExtDBAllowPrivateNetwork: true,
		ExtDBAllowHosts:          " db.internal ",
		ExtDBAllowCIDRs:          " 192.168.1.0/24 ",
	})
	require.NoError(t, err)
	require.Equal(t, 14, valid.SessionTTLDays)
	require.Equal(t, "https://app.example.com", valid.CORSAllowOrigins)
	require.Equal(t, "strict", valid.CookieSameSite)
	require.Equal(t, "true", valid.CookieSecure)
	require.Equal(t, "internal.svc", valid.SSRFAllowHosts)
	require.Equal(t, "10.0.0.0/8", valid.SSRFAllowCIDRs)
	require.Equal(t, "db.internal", valid.ExtDBAllowHosts)
	require.Equal(t, "192.168.1.0/24", valid.ExtDBAllowCIDRs)

	_, err = NormalizeAndValidateSecuritySettings(nil)
	require.Error(t, err)

	_, err = NormalizeAndValidateSecuritySettings(&SecuritySettings{SessionTTLDays: 0})
	require.Error(t, err)

	_, err = NormalizeAndValidateSecuritySettings(&SecuritySettings{SessionTTLDays: 91})
	require.Error(t, err)

	_, err = NormalizeAndValidateSecuritySettings(&SecuritySettings{
		SessionTTLDays: 7,
		CookieSameSite: "none",
		CookieSecure:   "false",
	})
	require.Error(t, err)

	_, err = NormalizeAndValidateSecuritySettings(&SecuritySettings{
		SessionTTLDays: 7,
		SSRFAllowCIDRs: "not-a-cidr",
	})
	require.Error(t, err)

	_, err = NormalizeAndValidateSecuritySettings(&SecuritySettings{
		SessionTTLDays:  7,
		ExtDBAllowCIDRs: "bad-cidr",
	})
	require.Error(t, err)
}

func TestLegacySecurityRecordMigrationExtraction(t *testing.T) {
	// Slim system_settings JSON must NOT trigger legacy migration.
	slimRaw := []byte(`{"server_host":"https://newcoze.example.com","docs_url":"https://docs.example.com","default_locale":"zh-CN"}`)
	var slim legacySecurityRecord
	require.NoError(t, json.Unmarshal(slimRaw, &slim))
	require.False(t, slim.hasAnyField())

	// Old combined system_settings JSON MUST be detected and extracted losslessly.
	legacyRaw := []byte(`{
		"server_host": "https://newcoze.example.com",
		"docs_url": "https://docs.example.com",
		"default_locale": "en-US",
		"session_ttl_days": 14,
		"cors_allow_origins": "https://app.example.com",
		"cookie_samesite": "strict",
		"cookie_secure": "true",
		"ssrf_allow_private_network": true,
		"ssrf_allow_hosts": "internal.svc",
		"ssrf_allow_cidrs": "10.0.0.0/8",
		"ext_db_allow_private_network": true,
		"ext_db_allow_hosts": "db.internal",
		"ext_db_allow_cidrs": "192.168.1.0/24"
	}`)
	var legacy legacySecurityRecord
	require.NoError(t, json.Unmarshal(legacyRaw, &legacy))
	require.True(t, legacy.hasAnyField())

	got := legacy.toSecuritySettings()
	require.Equal(t, 14, got.SessionTTLDays)
	require.Equal(t, "https://app.example.com", got.CORSAllowOrigins)
	require.Equal(t, "strict", got.CookieSameSite)
	require.Equal(t, "true", got.CookieSecure)
	require.True(t, got.SSRFAllowPrivateNetwork)
	require.Equal(t, "internal.svc", got.SSRFAllowHosts)
	require.Equal(t, "10.0.0.0/8", got.SSRFAllowCIDRs)
	require.True(t, got.ExtDBAllowPrivateNetwork)
	require.Equal(t, "db.internal", got.ExtDBAllowHosts)
	require.Equal(t, "192.168.1.0/24", got.ExtDBAllowCIDRs)
}
