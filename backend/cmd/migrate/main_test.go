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

package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/migrations"
)

func TestLoadEmbeddedMigrations(t *testing.T) {
	files, err := loadMigrations(migrations.FS)
	require.NoError(t, err)
	require.NotEmpty(t, files)
	require.Equal(t, "000001_init", files[0].Version)
	require.Contains(t, files[0].SQL, `CREATE TABLE IF NOT EXISTS "api_key"`)
	require.Contains(t, files[0].SQL, `"scopes" JSONB NOT NULL DEFAULT '["*"]'::jsonb`)
	require.NotContains(t, files[0].SQL, `sys_kv_cache`)
	require.NotContains(t, files[0].SQL, `model_meta`)
	require.NotContains(t, files[0].SQL, `model_entity`)
}
