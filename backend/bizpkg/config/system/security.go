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
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/newcoze/newcoze/backend/pkg/kvstore"
	"github.com/newcoze/newcoze/backend/pkg/ssrf"
)

const (
	securitySettingsKey   = "security_settings"
	DefaultSessionDays    = 30
	MinSessionDays        = 1
	MaxSessionDays        = 90
	DefaultCookieSameSite = "lax"
	DefaultCookieSecure   = "auto"
)

// SecuritySettings holds hot-reloadable security policies (session TTL, cookie
// attributes, CORS allowlist, outbound SSRF policy, and external DB allowlist).
type SecuritySettings struct {
	SessionTTLDays           int    `json:"session_ttl_days"`
	CORSAllowOrigins         string `json:"cors_allow_origins"`
	CookieSameSite           string `json:"cookie_samesite"` // "lax" | "strict" | "none"
	CookieSecure             string `json:"cookie_secure"`   // "auto" | "true" | "false"
	SSRFAllowPrivateNetwork  bool   `json:"ssrf_allow_private_network"`
	SSRFAllowHosts           string `json:"ssrf_allow_hosts"`
	SSRFAllowCIDRs           string `json:"ssrf_allow_cidrs"`
	ExtDBAllowPrivateNetwork bool   `json:"ext_db_allow_private_network"`
	ExtDBAllowHosts          string `json:"ext_db_allow_hosts"`
	ExtDBAllowCIDRs          string `json:"ext_db_allow_cidrs"`
}

// legacySecurityRecord detects security fields persisted in the old combined
// "system_settings" KV record so existing deployments migrate without data loss.
type legacySecurityRecord struct {
	SessionTTLDays           *int    `json:"session_ttl_days"`
	CORSAllowOrigins         *string `json:"cors_allow_origins"`
	CookieSameSite           *string `json:"cookie_samesite"`
	CookieSecure             *string `json:"cookie_secure"`
	SSRFAllowPrivateNetwork  *bool   `json:"ssrf_allow_private_network"`
	SSRFAllowHosts           *string `json:"ssrf_allow_hosts"`
	SSRFAllowCIDRs           *string `json:"ssrf_allow_cidrs"`
	ExtDBAllowPrivateNetwork *bool   `json:"ext_db_allow_private_network"`
	ExtDBAllowHosts          *string `json:"ext_db_allow_hosts"`
	ExtDBAllowCIDRs          *string `json:"ext_db_allow_cidrs"`
}

func (r *legacySecurityRecord) hasAnyField() bool {
	if r == nil {
		return false
	}
	return r.SessionTTLDays != nil ||
		r.CORSAllowOrigins != nil ||
		r.CookieSameSite != nil ||
		r.CookieSecure != nil ||
		r.SSRFAllowPrivateNetwork != nil ||
		r.SSRFAllowHosts != nil ||
		r.SSRFAllowCIDRs != nil ||
		r.ExtDBAllowPrivateNetwork != nil ||
		r.ExtDBAllowHosts != nil ||
		r.ExtDBAllowCIDRs != nil
}

func (r *legacySecurityRecord) toSecuritySettings() *SecuritySettings {
	out := DefaultSecuritySettings()
	if r == nil {
		return out
	}
	if r.SessionTTLDays != nil {
		out.SessionTTLDays = *r.SessionTTLDays
	}
	if r.CORSAllowOrigins != nil {
		out.CORSAllowOrigins = *r.CORSAllowOrigins
	}
	if r.CookieSameSite != nil {
		out.CookieSameSite = *r.CookieSameSite
	}
	if r.CookieSecure != nil {
		out.CookieSecure = *r.CookieSecure
	}
	if r.SSRFAllowPrivateNetwork != nil {
		out.SSRFAllowPrivateNetwork = *r.SSRFAllowPrivateNetwork
	}
	if r.SSRFAllowHosts != nil {
		out.SSRFAllowHosts = *r.SSRFAllowHosts
	}
	if r.SSRFAllowCIDRs != nil {
		out.SSRFAllowCIDRs = *r.SSRFAllowCIDRs
	}
	if r.ExtDBAllowPrivateNetwork != nil {
		out.ExtDBAllowPrivateNetwork = *r.ExtDBAllowPrivateNetwork
	}
	if r.ExtDBAllowHosts != nil {
		out.ExtDBAllowHosts = *r.ExtDBAllowHosts
	}
	if r.ExtDBAllowCIDRs != nil {
		out.ExtDBAllowCIDRs = *r.ExtDBAllowCIDRs
	}
	return normalizeLoadedSecuritySettings(out)
}

func DefaultSecuritySettings() *SecuritySettings {
	return &SecuritySettings{
		SessionTTLDays: DefaultSessionDays,
		CookieSameSite: DefaultCookieSameSite,
		CookieSecure:   DefaultCookieSecure,
	}
}

func NormalizeCookieSameSite(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "strict":
		return "strict"
	case "none":
		return "none"
	default:
		return DefaultCookieSameSite
	}
}

func NormalizeCookieSecure(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "1", "yes":
		return "true"
	case "false", "0", "no":
		return "false"
	default:
		return DefaultCookieSecure
	}
}

// SplitCORSOrigins splits a comma/semicolon/newline-separated CORS origin list,
// trimming whitespace and trailing slashes.
func SplitCORSOrigins(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", ",")
	raw = strings.ReplaceAll(raw, "\n", ",")
	raw = strings.ReplaceAll(raw, ";", ",")
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimRight(strings.TrimSpace(p), "/")
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// ValidateCORSOrigins checks that each entry is "*" or a valid http(s) origin
// with a non-empty host and no query or fragment.
func ValidateCORSOrigins(raw string) error {
	for _, origin := range SplitCORSOrigins(raw) {
		if origin == "*" {
			continue
		}
		u, err := url.Parse(origin)
		if err != nil {
			return fmt.Errorf("invalid origin %q: %w", origin, err)
		}
		if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("invalid origin %q: must be \"*\" or an http(s) URL", origin)
		}
		if u.RawQuery != "" || u.Fragment != "" {
			return fmt.Errorf("invalid origin %q: query and fragment are not allowed", origin)
		}
	}
	return nil
}

func normalizeLoadedSecuritySettings(in *SecuritySettings) *SecuritySettings {
	out := *DefaultSecuritySettings()
	if in != nil {
		out = *in
	}
	if out.SessionTTLDays < MinSessionDays {
		out.SessionTTLDays = DefaultSessionDays
	} else if out.SessionTTLDays > MaxSessionDays {
		out.SessionTTLDays = MaxSessionDays
	}
	out.CORSAllowOrigins = strings.TrimSpace(out.CORSAllowOrigins)
	out.CookieSameSite = NormalizeCookieSameSite(out.CookieSameSite)
	out.CookieSecure = NormalizeCookieSecure(out.CookieSecure)
	out.SSRFAllowHosts = strings.TrimSpace(out.SSRFAllowHosts)
	out.SSRFAllowCIDRs = strings.TrimSpace(out.SSRFAllowCIDRs)
	out.ExtDBAllowHosts = strings.TrimSpace(out.ExtDBAllowHosts)
	out.ExtDBAllowCIDRs = strings.TrimSpace(out.ExtDBAllowCIDRs)
	return &out
}

// NormalizeAndValidateSecuritySettings trims, normalizes, and validates a
// user-submitted SecuritySettings payload before persistence.
func NormalizeAndValidateSecuritySettings(in *SecuritySettings) (*SecuritySettings, error) {
	if in == nil {
		return nil, errors.New("security settings cannot be nil")
	}
	if in.SessionTTLDays < MinSessionDays || in.SessionTTLDays > MaxSessionDays {
		return nil, fmt.Errorf("session_ttl_days must be between %d and %d", MinSessionDays, MaxSessionDays)
	}
	out := SecuritySettings{
		SessionTTLDays:           in.SessionTTLDays,
		CORSAllowOrigins:         strings.TrimSpace(in.CORSAllowOrigins),
		CookieSameSite:           NormalizeCookieSameSite(in.CookieSameSite),
		CookieSecure:             NormalizeCookieSecure(in.CookieSecure),
		SSRFAllowPrivateNetwork:  in.SSRFAllowPrivateNetwork,
		SSRFAllowHosts:           strings.TrimSpace(in.SSRFAllowHosts),
		SSRFAllowCIDRs:           strings.TrimSpace(in.SSRFAllowCIDRs),
		ExtDBAllowPrivateNetwork: in.ExtDBAllowPrivateNetwork,
		ExtDBAllowHosts:          strings.TrimSpace(in.ExtDBAllowHosts),
		ExtDBAllowCIDRs:          strings.TrimSpace(in.ExtDBAllowCIDRs),
	}
	if err := ValidateCORSOrigins(out.CORSAllowOrigins); err != nil {
		return nil, fmt.Errorf("cors_allow_origins: %w", err)
	}
	if out.CookieSameSite == "none" && out.CookieSecure == "false" {
		return nil, errors.New("cookie_secure cannot be false when cookie_samesite is none")
	}
	if err := ssrf.ValidateCIDRs(out.SSRFAllowCIDRs); err != nil {
		return nil, fmt.Errorf("ssrf_allow_cidrs: %w", err)
	}
	if err := ssrf.ValidateCIDRs(out.ExtDBAllowCIDRs); err != nil {
		return nil, fmt.Errorf("ext_db_allow_cidrs: %w", err)
	}
	return &out, nil
}

// migrateLegacySecurityIfNeeded checks whether "security_settings" exists and,
// if not, copies any legacy security fields out of "system_settings" so they
// are preserved independently before "system_settings" is rewritten.
func (s *Store) migrateLegacySecurityIfNeeded(ctx context.Context) (*SecuritySettings, error) {
	legacy, err := s.legacySecurityKV.Get(ctx, Namespace, settingsKey)
	if err != nil {
		if errors.Is(err, kvstore.ErrKeyNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if !legacy.hasAnyField() {
		return nil, nil
	}
	migrated := legacy.toSecuritySettings()
	if err := s.securityKV.Save(ctx, Namespace, securitySettingsKey, migrated); err != nil {
		return nil, err
	}
	return migrated, nil
}

func (s *Store) GetSecuritySettings(ctx context.Context) (*SecuritySettings, error) {
	cfg, err := s.securityKV.Get(ctx, Namespace, securitySettingsKey)
	if err != nil {
		if !errors.Is(err, kvstore.ErrKeyNotFound) {
			return nil, err
		}
		migrated, mErr := s.migrateLegacySecurityIfNeeded(ctx)
		if mErr != nil {
			return nil, mErr
		}
		if migrated != nil {
			s.cachedSecurity.Store(migrated)
			return migrated, nil
		}
		def := DefaultSecuritySettings()
		s.cachedSecurity.Store(def)
		return def, nil
	}
	out := normalizeLoadedSecuritySettings(cfg)
	s.cachedSecurity.Store(out)
	return out, nil
}

// GetCachedSecuritySettings returns the last loaded security settings without a DB round-trip.
func (s *Store) GetCachedSecuritySettings() *SecuritySettings {
	if p := s.cachedSecurity.Load(); p != nil {
		return p
	}
	return DefaultSecuritySettings()
}

// SaveSecuritySettings validates and persists security settings to "security_settings".
func (s *Store) SaveSecuritySettings(ctx context.Context, in *SecuritySettings) error {
	out, err := NormalizeAndValidateSecuritySettings(in)
	if err != nil {
		return err
	}
	if err := s.securityKV.Save(ctx, Namespace, securitySettingsKey, out); err != nil {
		return err
	}
	s.cachedSecurity.Store(out)
	_, err = s.BumpVersion(ctx)
	return err
}
