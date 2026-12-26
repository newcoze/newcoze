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

// Package system manages hot-reloadable system settings (docs URL, default locale,
// session TTL, outbound SSRF policy, object storage config, and config_version)
// persisted in kv_entries with AES-256-GCM encryption for secret fields.
package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	storageimpl "github.com/newcoze/newcoze/backend/infra/storage/impl"
	"github.com/newcoze/newcoze/backend/pkg/kvstore"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
)

const (
	Namespace            = "kv_system_ns"
	settingsKey          = "system_settings"
	storageConfigKey     = "storage_config"
	configVersionKey     = "config_version"
	DefaultDocsURL       = "https://www.newcoze.com/open/docs/guides"
	DefaultLocaleZH      = "zh-CN"
	DefaultLocaleEN      = "en-US"
	DefaultSessionDays   = 30
	DefaultCookieSameSite = "lax"
	DefaultCookieSecure   = "auto"
	DefaultServerHost     = "http://127.0.0.1:8888"
)

type Settings struct {
	ServerHost               string `json:"server_host"`
	DocsURL                  string `json:"docs_url"`
	DefaultLocale            string `json:"default_locale"` // "zh-CN" | "en-US"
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

type VersionPayload struct {
	Version int64 `json:"version"`
}

type Store struct {
	db         *gorm.DB
	settingsKV *kvstore.KVStore[Settings]
	storageKV  *kvstore.KVStore[storageimpl.BackendConfig]
	versionKV  *kvstore.KVStore[VersionPayload]
	cached     atomic.Pointer[Settings]
}

func NewStore(db *gorm.DB) *Store {
	return &Store{
		db:         db,
		settingsKV: kvstore.New[Settings](db),
		storageKV:  kvstore.New[storageimpl.BackendConfig](db),
		versionKV:  kvstore.New[VersionPayload](db),
	}
}

func DefaultSettings() *Settings {
	return &Settings{
		DocsURL:        DefaultDocsURL,
		DefaultLocale:  DefaultLocaleZH,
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

func NormalizeLocale(loc string) string {
	loc = strings.TrimSpace(loc)
	// Strip quality suffix if called with raw header token (e.g. "zh-CN;q=0.9").
	if idx := strings.IndexByte(loc, ';'); idx >= 0 {
		loc = strings.TrimSpace(loc[:idx])
	}
	lower := strings.ToLower(loc)
	if strings.HasPrefix(lower, "en") {
		return DefaultLocaleEN
	}
	if strings.HasPrefix(lower, "zh") {
		return DefaultLocaleZH
	}
	return DefaultLocaleZH
}

func (s *Store) GetSettings(ctx context.Context) (*Settings, error) {
	cfg, err := s.settingsKV.Get(ctx, Namespace, settingsKey)
	if err != nil {
		if errors.Is(err, kvstore.ErrKeyNotFound) {
			def := DefaultSettings()
			s.cached.Store(def)
			return def, nil
		}
		return nil, err
	}
	if cfg.DocsURL == "" {
		cfg.DocsURL = DefaultDocsURL
	}
	if cfg.DefaultLocale == "" {
		cfg.DefaultLocale = DefaultLocaleZH
	} else {
		cfg.DefaultLocale = NormalizeLocale(cfg.DefaultLocale)
	}
	if cfg.SessionTTLDays <= 0 {
		cfg.SessionTTLDays = DefaultSessionDays
	}
	cfg.CookieSameSite = NormalizeCookieSameSite(cfg.CookieSameSite)
	cfg.CookieSecure = NormalizeCookieSecure(cfg.CookieSecure)
	s.cached.Store(cfg)
	return cfg, nil
}

// GetServerHost returns the normalized ServerHost configured in system settings.
func (s *Store) GetServerHost(ctx context.Context) (string, error) {
	st, err := s.GetSettings(ctx)
	if err != nil {
		return "", err
	}
	host := strings.TrimSpace(st.ServerHost)
	if host == "" {
		return DefaultServerHost, nil
	}
	if strings.HasPrefix(host, "http://") || strings.HasPrefix(host, "https://") {
		return strings.TrimRight(host, "/"), nil
	}
	return "https://" + strings.TrimRight(host, "/"), nil
}

// GetCachedSettings returns the last loaded settings without a DB round-trip.
func (s *Store) GetCachedSettings() *Settings {
	if p := s.cached.Load(); p != nil {
		return p
	}
	return DefaultSettings()
}

// SaveSettings persists system settings.
func (s *Store) SaveSettings(ctx context.Context, in *Settings) error {
	out := *in
	if out.DocsURL == "" {
		out.DocsURL = DefaultDocsURL
	}
	out.DefaultLocale = NormalizeLocale(out.DefaultLocale)
	if out.SessionTTLDays <= 0 {
		out.SessionTTLDays = DefaultSessionDays
	}
	out.CookieSameSite = NormalizeCookieSameSite(out.CookieSameSite)
	out.CookieSecure = NormalizeCookieSecure(out.CookieSecure)
	if err := s.settingsKV.Save(ctx, Namespace, settingsKey, &out); err != nil {
		return err
	}
	s.cached.Store(&out)
	_, err := s.BumpVersion(ctx)
	return err
}

// GetStorageConfig loads object storage config from DB (decrypting secrets).
// On first boot when no config exists yet, it persists default localfs settings
// with a freshly generated 32-byte HMAC URL signing secret.
func (s *Store) GetStorageConfig(ctx context.Context) (storageimpl.BackendConfig, error) {
	cfg, err := s.storageKV.Get(ctx, Namespace, storageConfigKey)
	if err != nil {
		if !errors.Is(err, kvstore.ErrKeyNotFound) {
			return storageimpl.BackendConfig{}, err
		}
		boot := storageimpl.DefaultBackendConfig()
		if boot.Type == storageimpl.StorageTypeLocalFS && boot.LocalFSURLSecret == "" {
			rnd, rErr := secretbox.RandomHex(32)
			if rErr != nil {
				return storageimpl.BackendConfig{}, fmt.Errorf("generate localfs_url_secret: %w", rErr)
			}
			boot.LocalFSURLSecret = rnd
			// Persist generated secret so restarts/multi-node share the same HMAC key.
			if sErr := s.SaveStorageConfig(ctx, boot, nil, nil); sErr != nil {
				return storageimpl.BackendConfig{}, fmt.Errorf("persist initial storage config: %w", sErr)
			}
		}
		return boot, nil
	}
	out := *cfg
	if out.LocalFSURLSecret != "" {
		dec, err := secretbox.Decrypt(out.LocalFSURLSecret)
		if err != nil {
			return storageimpl.BackendConfig{}, fmt.Errorf("decrypt localfs_url_secret: %w", err)
		}
		out.LocalFSURLSecret = dec
	}
	if out.S3SecretKey != "" {
		dec, err := secretbox.Decrypt(out.S3SecretKey)
		if err != nil {
			return storageimpl.BackendConfig{}, fmt.Errorf("decrypt s3_secret_key: %w", err)
		}
		out.S3SecretKey = dec
	}
	return out, nil
}

// SaveStorageConfig persists storage config with encrypted secrets.
// When newLocalSecret / newS3Secret is nil, the existing stored secret is kept intact.
func (s *Store) SaveStorageConfig(ctx context.Context, in storageimpl.BackendConfig, newLocalSecret, newS3Secret *string) error {
	existing, err := s.storageKV.Get(ctx, Namespace, storageConfigKey)
	if err != nil && !errors.Is(err, kvstore.ErrKeyNotFound) {
		return err
	}
	out := in
	out.Type = strings.ToLower(strings.TrimSpace(out.Type))
	if out.Type != storageimpl.StorageTypeS3 {
		out.Type = storageimpl.StorageTypeLocalFS
	}
	if newLocalSecret != nil {
		if *newLocalSecret == "" {
			rnd, rErr := secretbox.RandomHex(32)
			if rErr != nil {
				return rErr
			}
			out.LocalFSURLSecret, err = secretbox.Encrypt(rnd)
		} else {
			out.LocalFSURLSecret, err = secretbox.Encrypt(*newLocalSecret)
		}
		if err != nil {
			return err
		}
	} else if existing != nil {
		out.LocalFSURLSecret = existing.LocalFSURLSecret
	} else if out.LocalFSURLSecret != "" {
		out.LocalFSURLSecret, err = secretbox.Encrypt(out.LocalFSURLSecret)
		if err != nil {
			return err
		}
	}

	if newS3Secret != nil {
		if *newS3Secret == "" {
			out.S3SecretKey = ""
		} else {
			out.S3SecretKey, err = secretbox.Encrypt(*newS3Secret)
			if err != nil {
				return err
			}
		}
	} else if existing != nil {
		out.S3SecretKey = existing.S3SecretKey
	} else if out.S3SecretKey != "" {
		out.S3SecretKey, err = secretbox.Encrypt(out.S3SecretKey)
		if err != nil {
			return err
		}
	}

	if err := s.storageKV.Save(ctx, Namespace, storageConfigKey, &out); err != nil {
		return err
	}
	_, err = s.BumpVersion(ctx)
	return err
}

func (s *Store) GetVersion(ctx context.Context) (int64, error) {
	vp, err := s.versionKV.Get(ctx, Namespace, configVersionKey)
	if err != nil {
		if errors.Is(err, kvstore.ErrKeyNotFound) {
			return 0, nil
		}
		return 0, err
	}
	return vp.Version, nil
}

func (s *Store) BumpVersion(ctx context.Context) (int64, error) {
	if s.db == nil {
		cur, err := s.GetVersion(ctx)
		if err != nil {
			return 0, err
		}
		next := cur + 1
		if err := s.versionKV.Save(ctx, Namespace, configVersionKey, &VersionPayload{Version: next}); err != nil {
			return 0, err
		}
		return next, nil
	}

	var next int64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		type kvRow struct {
			ID        int64  `gorm:"column:id;primaryKey"`
			Namespace string `gorm:"column:namespace"`
			KeyData   string `gorm:"column:key_data"`
			ValueData []byte `gorm:"column:value_data"`
		}

		q := tx.Table("kv_entries").Where("namespace = ? AND key_data = ?", Namespace, configVersionKey)
		if tx.Dialector.Name() == "postgres" {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}

		var row kvRow
		err := q.First(&row).Error
		var cur int64
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil && len(row.ValueData) > 0 {
			var vp VersionPayload
			if uErr := json.Unmarshal(row.ValueData, &vp); uErr == nil {
				cur = vp.Version
			}
		}

		next = cur + 1
		payload, mErr := json.Marshal(&VersionPayload{Version: next})
		if mErr != nil {
			return mErr
		}

		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Table("kv_entries").
				Clauses(clause.OnConflict{
					Columns:   []clause.Column{{Name: "namespace"}, {Name: "key_data"}},
					DoUpdates: clause.Assignments(map[string]any{"value_data": payload}),
				}).
				Create(&kvRow{
					Namespace: Namespace,
					KeyData:   configVersionKey,
					ValueData: payload,
				}).Error
		}

		return tx.Table("kv_entries").
			Where("namespace = ? AND key_data = ?", Namespace, configVersionKey).
			Update("value_data", payload).Error
	})
	if err != nil {
		return 0, err
	}
	return next, nil
}
