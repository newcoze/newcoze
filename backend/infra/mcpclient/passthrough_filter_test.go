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

package mcpclient

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFilterAndWithPassthroughHeaders(t *testing.T) {
	ctx := FilterAndWithPassthroughHeaders(context.Background(), map[string]string{
		"Authorization":        "Bearer x",
		"COOKIE":               "a=b",
		"host":                 "h",
		"Content-Length":       "10",
		"Content-Type":         "application/json",
		"MCP-Protocol-Version": "2025-06-18",
		"Mcp-Session-Id":       "s1",
		"Transfer-Encoding":    "chunked",
		"X-Trace-Id":           "t-1",
		"X-Custom-Header":      "keep",
	})
	got := PassthroughHeadersFromContext(ctx)
	assert.Len(t, got, 2)
	assert.Equal(t, "t-1", got["X-Trace-Id"])
	assert.Equal(t, "keep", got["X-Custom-Header"])
}
