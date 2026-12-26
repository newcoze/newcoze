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
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/infra/storage/impl/localfs"
)

func TestSeedDefaultAssetsFromDir(t *testing.T) {
	ctx := context.Background()
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	iconDir := filepath.Join(srcDir, "default_icon", "workflow_icon")
	require.NoError(t, os.MkdirAll(iconDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(srcDir, "default_icon", "connector-newcoze.png"), []byte("png-bytes"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(iconDir, "icon-start.jpg"), []byte("jpg-bytes"), 0o644))

	store, err := localfs.NewWithAllowedBase(ctx, dstDir, dstDir, "test-secret", "http://localhost:8888/api/static")
	require.NoError(t, err)

	require.NoError(t, SeedDefaultAssetsFromDir(ctx, store, srcDir))

	got, err := store.GetObject(ctx, "default_icon/connector-newcoze.png")
	require.NoError(t, err)
	require.Equal(t, []byte("png-bytes"), got)

	got2, err := store.GetObject(ctx, "default_icon/workflow_icon/icon-start.jpg")
	require.NoError(t, err)
	require.Equal(t, []byte("jpg-bytes"), got2)

	// Verify idempotency: existing customized object is not overwritten.
	require.NoError(t, store.PutObject(ctx, "default_icon/connector-newcoze.png", []byte("custom-icon")))
	require.NoError(t, SeedDefaultAssetsFromDir(ctx, store, srcDir))
	got3, err := store.GetObject(ctx, "default_icon/connector-newcoze.png")
	require.NoError(t, err)
	require.Equal(t, []byte("custom-icon"), got3)
}
