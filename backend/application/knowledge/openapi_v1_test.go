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

package knowledge

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseKnowledgeIDAndVersion(t *testing.T) {
	id, ver, err := ParseKnowledgeIDAndVersion("1001", "")
	require.NoError(t, err)
	assert.EqualValues(t, 1001, id)
	assert.Equal(t, "latest", ver)

	id, ver, err = ParseKnowledgeIDAndVersion("1001", "v1.2.3")
	require.NoError(t, err)
	assert.EqualValues(t, 1001, id)
	assert.Equal(t, "v1.2.3", ver)

	id, ver, err = ParseKnowledgeIDAndVersion("1001@v2.0.0", "")
	require.NoError(t, err)
	assert.EqualValues(t, 1001, id)
	assert.Equal(t, "v2.0.0", ver)

	id, ver, err = ParseKnowledgeIDAndVersion("1001", "external")
	require.NoError(t, err)
	assert.EqualValues(t, 1001, id)
	assert.Equal(t, "external", ver)

	// Draft selector must be rejected in OpenAPI retrieval.
	_, _, err = ParseKnowledgeIDAndVersion("1001", "draft")
	require.Error(t, err)

	_, _, err = ParseKnowledgeIDAndVersion("1001@draft", "")
	require.Error(t, err)

	_, _, err = ParseKnowledgeIDAndVersion("not-a-number", "v1.0.0")
	require.Error(t, err)
}
