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
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"gorm.io/gorm"

	storageimpl "github.com/newcoze/newcoze/backend/infra/storage/impl"
	"github.com/newcoze/newcoze/backend/pkg/kvstore"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
)

const (
	Namespace          = "kv_system_ns"
	settingsKey        = "system_settings"
	storageConfigKey   = "storage_config"
	configVersionKey   = "config_version"
	DefaultDocsURL     = "https://www.newcoze.com/open/docs/guides"
	DefaultLocaleZH    = "zh-CN"
	DefaultLocaleEN    = "en-US"
	DefaultSessionDays = 30
)

type Settings struct {
	ServerHost               string `json:"server_host"`
	DocsURL                  string `json:"docs_url"`
	DefaultLocale            string `json:"default_locale"` // "zh-CN" | "en-US"
	SessionTTLDays           int    `json:"session_ttl_days"`
	SSRFAllowPrivateNetwork  bool   `json:"ssrf_allow_private_network"`
	SSRFAllowHosts           string `json:"ssrf_allow_hosts"`
	SSRFAllowCIDRs           string `json:"ssrf_allow_cidrs"`
	SaasPluginEnabled        bool   `json:"saas_plugin_enabled"`
	SaasPluginAPIBaseURL     string `json:"saas_plugin_api_base_url"`
	SaasPluginAPITokenCipher string `json:"saas_plugin_api_token_cipher,omitempty"`
}

type VersionPayload struct {
	Version int64 `json:"version"`
}

type Store struct {
	settingsKV *kvstore.KVStore[Settings]
	storageKV  *kvstore.KVStore[storageimpl.BackendConfig]
	versionKV  *kvstore.KVStore[VersionPayload]
	cached     atomic.Pointer[Settings]
}

func NewStore(db *gorm.DB) *Store {
	return &Store{
		settingsKV: kvstore.New[Settings](db),
		storageKV:  kvstore.New[storageimpl.BackendConfig](db),
		versionKV:  kvstore.New[VersionPayload](db),
	}
}

func DefaultSettings() *Settings {
	return &Settings{
		DocsURL:              DefaultDocsURL,
		DefaultLocale:        DefaultLocaleZH,
		SessionTTLDays:       DefaultSessionDays,
		SaasPluginAPIBaseURL: "https://api.newcoze.com",
	}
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
	if cfg.SaasPluginAPIBaseURL == "" {
		cfg.SaasPluginAPIBaseURL = "https://api.newcoze.com"
	}
	s.cached.Store(cfg)
	return cfg, nil
}

// GetCachedSettings returns the last loaded settings without a DB round-trip.
func (s *Store) GetCachedSettings() *Settings {
	if p := s.cached.Load(); p != nil {
		return p
	}
	return DefaultSettings()
}

// SaveSettings persists settings, encrypting SaasPluginAPIToken when non-empty.
// If newToken is nil, the existing encrypted token is preserved.
func (s *Store) SaveSettings(ctx context.Context, in *Settings, newToken *string) error {
	existing, err := s.GetSettings(ctx)
	if err != nil {
		return err
	}
	out := *in
	if out.DocsURL == "" {
		out.DocsURL = DefaultDocsURL
	}
	out.DefaultLocale = NormalizeLocale(out.DefaultLocale)
	if out.SessionTTLDays <= 0 {
		out.SessionTTLDays = DefaultSessionDays
	}
	if out.SaasPluginAPIBaseURL == "" {
		out.SaasPluginAPIBaseURL = "https://api.newcoze.com"
	}
	if newToken == nil {
		out.SaasPluginAPITokenCipher = existing.SaasPluginAPITokenCipher
	} else if *newToken == "" {
		out.SaasPluginAPITokenCipher = ""
	} else {
		enc, err := secretbox.Encrypt(*newToken)
		if err != nil {
			return fmt.Errorf("encrypt saas plugin token: %w", err)
		}
		out.SaasPluginAPITokenCipher = enc
	}
	if err := s.settingsKV.Save(ctx, Namespace, settingsKey, &out); err != nil {
		return err
	}
	s.cached.Store(&out)
	_, err = s.BumpVersion(ctx)
	return err
}

func (s *Store) GetSaasPluginAPIToken(ctx context.Context) (string, error) {
	cfg, err := s.GetSettings(ctx)
	if err != nil {
		return "", err
	}
	if cfg.SaasPluginAPITokenCipher == "" {
		return "", nil
	}
	return secretbox.Decrypt(cfg.SaasPluginAPITokenCipher)
}

// GetStorageConfig loads object storage config from DB (decrypting secrets), falling back
// to env vars and auto-generating a persisted localfs URL secret on first boot.
func (s *Store) GetStorageConfig(ctx context.Context) (storageimpl.BackendConfig, error) {
	cfg, err := s.storageKV.Get(ctx, Namespace, storageConfigKey)
	if err != nil {
		if !errors.Is(err, kvstore.ErrKeyNotFound) {
			return storageimpl.BackendConfig{}, err
		}
		boot := storageimpl.BackendConfigFromEnv()
		if boot.Type == storageimpl.StorageTypeLocalFS && boot.LocalFSURLSecret == "" {
			if rnd, rErr := secretbox.RandomHex(32); rErr == nil {
				boot.LocalFSURLSecret = rnd
				// Persist generated secret so restarts/multi-node share the same HMAC key.
				_ = s.SaveStorageConfig(ctx, boot, nil, nil)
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
