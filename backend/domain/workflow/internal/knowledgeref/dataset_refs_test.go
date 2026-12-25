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

package knowledgeref

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

func TestParseRefsFromContentRules(t *testing.T) {
	// 字符串数组兼容读取，version 归一为 latest
	r, err := parseRefsFromContent([]any{"1001", "1002"})
	require.NoError(t, err)
	require.Len(t, r, 2)
	require.Equal(t, "latest", r[0].Version)

	// 相同 ID 相同版本去重保留首次
	r, err = parseRefsFromContent([]any{
		map[string]any{"id": "1001", "version": "v1.0.0"},
		map[string]any{"id": "1001", "version": "v1.0.0"},
	})
	require.NoError(t, err)
	require.Len(t, r, 1)

	// 相同 ID 不同版本冲突 -> 105000045
	_, err = parseRefsFromContent([]any{
		map[string]any{"id": "1001", "version": "v1.0.0"},
		map[string]any{"id": "1001", "version": "v1.1.0"},
	})
	var se errorx.StatusError
	require.ErrorAs(t, err, &se)
	require.EqualValues(t, errno.ErrKnowledgeInvalidSelectorCode, se.Code())

	// float64 精度风险拒绝（雪花 ID 超过 2^53）
	_, err = parseRefsFromContent([]any{map[string]any{"id": float64(9007199254740993)}})
	require.Error(t, err)
	_, err = parseRefsFromContent([]any{map[string]any{"id": float64(1001.5)}})
	require.Error(t, err)

	// draft 在 ParseVersionSelector 层允许（发布层单独拦截）
	vs, err := ParseVersionSelector("draft")
	require.NoError(t, err)
	require.Equal(t, "draft", vs)
	_, err = ParseVersionSelector("1.2.0")
	require.Error(t, err)
}
