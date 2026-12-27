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

package mcp

import (
	"context"

	"github.com/newcoze/newcoze/backend/domain/mcp/entity"
	"github.com/newcoze/newcoze/backend/infra/mcpclient"
)

type CallToolRequest struct {
	ServerID      int64
	ToolID        int64
	ToolName      string
	Arguments     map[string]any
	ExtraHeaders  map[string]string
	AllowDisabled bool
}

// Service is the cross-domain MCP contract consumed by workflow nodes and LLM Function Calling.
type Service interface {
	GetServer(ctx context.Context, serverID int64) (*entity.Server, error)
	MGetServers(ctx context.Context, ids []int64) ([]*entity.Server, error)
	ListServers(ctx context.Context, spaceID int64, keyword string, enabledOnly bool) ([]*entity.Server, error)
	GetTool(ctx context.Context, toolID int64) (*entity.Tool, error)
	MGetTools(ctx context.Context, toolIDs []int64) ([]*entity.Tool, error)
	ListTools(ctx context.Context, serverID int64) ([]*entity.Tool, error)
	ListToolsByServerIDs(ctx context.Context, serverIDs []int64, enabledOnly bool) ([]*entity.Tool, error)
	CallTool(ctx context.Context, req *CallToolRequest) (*mcpclient.CallToolResult, *entity.Tool, error)
}

var defaultSVC Service

func DefaultSVC() Service  { return defaultSVC }
func SetDefaultSVC(s Service) { defaultSVC = s }
