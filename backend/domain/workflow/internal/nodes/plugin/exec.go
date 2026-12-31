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

package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	crossmcp "github.com/newcoze/newcoze/backend/crossdomain/mcp"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

// ExecutePlugin invokes an MCP tool for a deterministic workflow MCP tool node.
func ExecutePlugin(ctx context.Context, input map[string]any, pe *vo.PluginEntity,
	toolID int64, _ workflowModel.ExecuteConfig) (map[string]any, error) {
	svc := crossmcp.DefaultSVC()
	if svc == nil {
		return nil, vo.NewError(errno.ErrMCPExecFailedCode, errorx.KV("msg", "mcp service not initialized"))
	}

	res, _, err := svc.CallTool(ctx, &crossmcp.CallToolRequest{
		ServerID:  pe.PluginID,
		ToolID:    toolID,
		Arguments: input,
	})
	if err != nil {
		return nil, vo.WrapError(errno.ErrMCPExecFailedCode, err, errorx.KV("msg", vo.UnwrapRootErr(err).Error()))
	}
	if res == nil {
		return nil, vo.NewError(errno.ErrMCPExecFailedCode, errorx.KV("msg", "mcp tool returned nil response"))
	}
	if res.IsError {
		return nil, vo.NewError(errno.ErrMCPExecFailedCode, errorx.KV("msg", fmt.Sprintf("MCP tool error: %s", res.Text)))
	}

	// Merge all real fields returned by the tool (both structured content and JSON object text),
	// regardless of whether the node canvas declared each field in outputs.
	out := make(map[string]any)

	trimmed := strings.TrimSpace(res.Text)
	if strings.HasPrefix(trimmed, "{") {
		var parsed map[string]any
		if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil && parsed != nil {
			for k, v := range parsed {
				out[k] = v
			}
		}
	}

	for k, v := range res.StructuredContent {
		out[k] = v
	}

	if len(out) > 0 {
		return out, nil
	}

	return map[string]any{
		"result": res.Text,
	}, nil
}
