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

package impl

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/logs"
)

// SeedDefaultAssets ensures built-in default icons (default_icon/* and
// official_plugin_icon/*) exist in the configured object storage backend
// (localfs, S3, OSS, MinIO, TOS). Existing objects are skipped, so startup
// seeding is idempotent and cheap after the first boot.
func SeedDefaultAssets(ctx context.Context, s Storage) error {
	if s == nil {
		return nil
	}
	assetsRoot := resolveDefaultAssetsRoot()
	if assetsRoot == "" {
		logs.CtxWarnf(ctx, "[storage] default static_assets directory not found; skipping default icon seeding")
		return nil
	}
	return SeedDefaultAssetsFromDir(ctx, s, assetsRoot)
}

// SeedDefaultAssetsFromDir uploads all regular files under assetsRoot into s
// using their slash-separated relative paths as object keys, skipping objects
// that already exist.
func SeedDefaultAssetsFromDir(ctx context.Context, s Storage, assetsRoot string) error {
	if s == nil || assetsRoot == "" {
		return nil
	}
	var seeded, skipped int
	err := filepath.WalkDir(assetsRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(assetsRoot, p)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(rel)
		if _, headErr := s.HeadObject(ctx, key); headErr == nil {
			skipped++
			return nil
		} else if !errors.Is(headErr, storage.ErrObjectNotFound) {
			// Some remote object stores return provider-specific not-found errors
			// rather than ErrObjectNotFound; proceed to PutObject idempotently.
			logs.CtxDebugf(ctx, "[storage] head default asset %s returned %v, attempting upload", key, headErr)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := s.PutObject(ctx, key, data); err != nil {
			return err
		}
		seeded++
		return nil
	})
	if err != nil {
		return err
	}
	if seeded > 0 {
		logs.CtxInfof(ctx, "[storage] seeded %d default assets from %s (%d already present)", seeded, assetsRoot, skipped)
	}
	return nil
}

func resolveDefaultAssetsRoot() string {
	candidates := []string{
		"resources/conf/static_assets",
		"conf/static_assets",
		"backend/conf/static_assets",
	}
	if cwd, err := os.Getwd(); err == nil {
		for _, rel := range candidates {
			p := filepath.Join(cwd, rel)
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				return p
			}
		}
	}
	return ""
}
