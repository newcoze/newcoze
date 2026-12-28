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

// Package system manages hot-reloadable platform settings:
// - system settings (ServerHost, docs URL, default locale) in "system_settings"
// - security settings (session TTL, cookie attrs, CORS, SSRF & ext DB allowlists) in "security_settings"
// - object storage config in "storage_config" (with AES-256-GCM encryption for secrets)
// - shared config_version for multi-instance hot reload.
package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	storageimpl "github.com/newcoze/newcoze/backend/infra/storage/impl"
	"github.com/newcoze/newcoze/backend/pkg/kvstore"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
)

const (
	Namespace         = "kv_system_ns"
	settingsKey       = "system_settings"
	storageConfigKey  = "storage_config"
	configVersionKey  = "config_version"
	DefaultDocsURL    = "https://www.newcoze.com/open/docs/guides"
	DefaultLocaleZH   = "zh-CN"
	DefaultLocaleEN   = "en-US"
	DefaultServerHost = "http://127.0.0.1:8888"
)

// Settings holds basic site-level system settings.
type Settings struct {
	ServerHost    string `json:"server_host"`
	DocsURL       string `json:"docs_url"`
	DefaultLocale string `json:"default_locale"` // "zh-CN" | "en-US"
}

type VersionPayload struct {
	Version int64 `json:"version"`
}

type Store struct {
	db               *gorm.DB
	settingsKV       *kvstore.KVStore[Settings]
	securityKV       *kvstore.KVStore[SecuritySettings]
	legacySecurityKV *kvstore.KVStore[legacySecurityRecord]
	storageKV        *kvstore.KVStore[storageimpl.BackendConfig]
	versionKV        *kvstore.KVStore[VersionPayload]
	cached           atomic.Pointer[Settings]
	cachedSecurity   atomic.Pointer[SecuritySettings]
}

func NewStore(db *gorm.DB) *Store {
	return &Store{
		db:               db,
		settingsKV:       kvstore.New[Settings](db),
		securityKV:       kvstore.New[SecuritySettings](db),
		legacySecurityKV: kvstore.New[legacySecurityRecord](db),
		storageKV:        kvstore.New[storageimpl.BackendConfig](db),
		versionKV:        kvstore.New[VersionPayload](db),
	}
}

func DefaultSettings() *Settings {
	return &Settings{
		DocsURL:       DefaultDocsURL,
		DefaultLocale: DefaultLocaleZH,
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

// SaveSettings persists basic system settings to "system_settings".
func (s *Store) SaveSettings(ctx context.Context, in *Settings) error {
	if in == nil {
		return errors.New("system settings cannot be nil")
	}
	// Preserve any legacy security fields embedded in "system_settings" before
	// rewriting the record with the slim system-only schema.
	if _, err := s.securityKV.Get(ctx, Namespace, securitySettingsKey); errors.Is(err, kvstore.ErrKeyNotFound) {
		if migrated, mErr := s.migrateLegacySecurityIfNeeded(ctx); mErr != nil {
			return mErr
		} else if migrated != nil {
			s.cachedSecurity.Store(migrated)
		}
	} else if err != nil {
		return err
	}

	out := Settings{
		ServerHost:    strings.TrimSpace(in.ServerHost),
		DocsURL:       strings.TrimSpace(in.DocsURL),
		DefaultLocale: NormalizeLocale(in.DefaultLocale),
	}
	if out.DocsURL == "" {
		out.DocsURL = DefaultDocsURL
	}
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
