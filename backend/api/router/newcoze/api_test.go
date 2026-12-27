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

package newcoze

import (
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/stretchr/testify/assert"
)

func TestOpenAPIv1RoutesContract(t *testing.T) {
	h := server.New()
	Register(h)

	registered := make(map[string]bool)
	for _, r := range h.Routes() {
		registered[r.Method+" "+r.Path] = true
	}

	// All 12 unified plural RESTful /v1/* endpoints MUST be registered.
	expectedV1 := []string{
		"GET /v1/workflows",
		"GET /v1/workflows/:workflow_id",
		"POST /v1/workflows/run",
		"POST /v1/workflows/stream_run",
		"POST /v1/workflows/resume",
		"POST /v1/workflows/stream_resume",
		"GET /v1/workflows/:workflow_id/run_histories/:execute_id",
		"POST /v1/workflows/chat",
		"POST /v1/workflows/chat/clear",
		"GET /v1/datasets",
		"POST /v1/datasets/retrieval",
		"GET /v1/datasets/:dataset_id/versions",
	}
	for _, route := range expectedV1 {
		assert.True(t, registered[route], "expected route %s to be registered", route)
	}

	// Verify NO extra /v1/* routes exist beyond the 12 authoritative endpoints.
	v1Count := 0
	for _, r := range h.Routes() {
		if len(r.Path) >= 3 && r.Path[:3] == "/v1" {
			v1Count++
		}
	}
	assert.Equal(t, len(expectedV1), v1Count, "must expose strictly the 12 OpenAPI v1 routes")

	// Legacy & pruned routes MUST NOT exist.
	forbidden := []string{
		"POST /open_api/knowledge/document/create",
		"POST /open_api/knowledge/document/list",
		"POST /open_api/knowledge/document/update",
		"POST /v1/workflow/run",
		"POST /v1/workflow/stream_run",
		"POST /v1/workflow/stream_resume",
		"GET /v1/workflow/get_run_history",
		"POST /v1/workflow/conversation/create",
		"GET /v1/conversations",
		"POST /v1/conversation/create",
		"GET /v1/conversation/retrieve",
		"POST /v1/conversation/message/list",
		"POST /v1/conversations/:conversation_id/clear",
		"POST /v1/datasets",
		"PUT /v1/datasets/:dataset_id",
		"DELETE /v1/datasets/:dataset_id",
		"POST /v1/files/upload",
		"POST /api/conversation/get_message_list",
		"POST /api/conversation/clear_message",
		"POST /api/workflow_api/project_conversation/create",
		"POST /api/plugin_api/get_queried_oauth_plugins",
		"GET /api/memory/table_mode_config",
		"POST /api/bot/get_type_list",
		"POST /api/bot/upload_file",
	}
	for _, route := range forbidden {
		assert.False(t, registered[route], "forbidden legacy route %s must not be registered", route)
	}

	// Renamed Studio routes MUST exist.
	assert.True(t, registered["POST /api/model/get_type_list"])
	assert.True(t, registered["POST /api/common/upload_file"])

	// Legacy internal-table database routes MUST NOT exist.
	for _, r := range []string{
		"POST /api/memory/database/add",
		"POST /api/memory/database/delete",
		"POST /api/memory/database/get_by_id",
		"POST /api/memory/database/list",
		"POST /api/memory/table_file/submit",
		"POST /api/memory/table_file/get_progress",
		"POST /api/memory/table_schema/get",
		"POST /api/memory/table_schema/validate",
	} {
		assert.False(t, registered[r], "legacy database route %s must not be registered", r)
	}

	// External datasource routes MUST exist.
	for _, r := range []string{
		"POST /api/memory/datasource/connection/create",
		"POST /api/memory/datasource/connection/update",
		"POST /api/memory/datasource/connection/delete",
		"POST /api/memory/datasource/connection/get",
		"POST /api/memory/datasource/connection/list",
		"POST /api/memory/datasource/connection/test",
		"POST /api/memory/datasource/connection/references",
		"POST /api/memory/datasource/table/browse",
		"POST /api/memory/datasource/table/select",
		"POST /api/memory/datasource/table/unselect",
		"POST /api/memory/datasource/table/list",
		"POST /api/memory/datasource/table/describe",
		"POST /api/memory/datasource/table/mget",
	} {
		assert.True(t, registered[r], "expected datasource route %s to be registered", r)
	}

	// Legacy plugin routes MUST NOT exist.
	for _, r := range []string{
		"POST /api/plugin_api/register_plugin_meta",
		"POST /api/plugin_api/get_playground_plugin_list",
		"POST /api/plugin_api/publish_plugin",
		"POST /api/plugin/get_oauth_schema",
		"GET /api/oauth/authorization_code",
		"GET /api/plugin_oauth/:plugin_id/authorization_code",
	} {
		assert.False(t, registered[r], "legacy plugin route %s must not be registered", r)
	}

	// MCP routes MUST exist.
	for _, r := range []string{
		"POST /api/mcp/server/create",
		"POST /api/mcp/server/update",
		"POST /api/mcp/server/delete",
		"POST /api/mcp/server/detail",
		"POST /api/mcp/server/list",
		"POST /api/mcp/server/test",
		"POST /api/mcp/server/sync",
		"POST /api/mcp/server/toggle",
		"POST /api/mcp/tool/toggle",
		"POST /api/mcp/tool/debug",
	} {
		assert.True(t, registered[r], "expected MCP route %s to be registered", r)
	}
}
