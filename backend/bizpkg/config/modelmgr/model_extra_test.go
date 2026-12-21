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

package modelmgr

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	config "github.com/newcoze/newcoze/backend/api/model/admin/config"
	"github.com/newcoze/newcoze/backend/api/model/app/developer_api"
	"github.com/newcoze/newcoze/backend/bizpkg/config/modelmgr/internal/model"
)

func TestApplyExtraMaxTokens(t *testing.T) {
	// Updates existing max_tokens parameter and bumps Max when larger.
	m := &model.ModelInstance{
		DisplayInfo: &config.DisplayInfo{OutputTokens: 4096},
		Parameters: []*developer_api.ModelParameter{
			{
				Name:       maxTokens,
				Max:        "4096",
				DefaultVal: &developer_api.ModelParamDefaultValue{DefaultVal: "1024"},
			},
		},
	}
	applyExtraMaxTokens(m, 8192)
	assert.Equal(t, int64(8192), m.DisplayInfo.OutputTokens)
	assert.Equal(t, "8192", m.Parameters[0].DefaultVal.DefaultVal)
	assert.Equal(t, "8192", m.Parameters[0].Max)

	// Appends max_tokens parameter when absent.
	m2 := &model.ModelInstance{DisplayInfo: &config.DisplayInfo{}}
	applyExtraMaxTokens(m2, 2048)
	require.Len(t, m2.Parameters, 1)
	assert.Equal(t, maxTokens, m2.Parameters[0].Name)
	assert.Equal(t, "2048", m2.Parameters[0].DefaultVal.DefaultVal)
	assert.Equal(t, "2048", m2.Parameters[0].Max)

	// Builtin env config picks up MAX_TOKENS and SKIP_TLS_VERIFY.
	t.Setenv("TEST_BUILTIN_CM_TYPE", "openai")
	t.Setenv("TEST_BUILTIN_CM_OPENAI_MODEL", "gpt-test")
	t.Setenv("TEST_BUILTIN_CM_MAX_TOKENS", "16384")
	t.Setenv("TEST_BUILTIN_CM_SKIP_TLS_VERIFY", "true")
	bm := getBuiltinChatModelConfigByPrefix("TEST_")
	require.NotNil(t, bm)
	assert.Equal(t, int64(16384), bm.MaxTokens)
	assert.True(t, bm.SkipTLSVerify)
}
