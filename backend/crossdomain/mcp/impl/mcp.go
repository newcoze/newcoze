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

	crossmcp "github.com/newcoze/newcoze/backend/crossdomain/mcp"
	"github.com/newcoze/newcoze/backend/domain/mcp/entity"
	"github.com/newcoze/newcoze/backend/domain/mcp/service"
	"github.com/newcoze/newcoze/backend/infra/mcpclient"
)

type impl struct {
	svc service.Service
}

func InitDomainService(svc service.Service) crossmcp.Service {
	return &impl{svc: svc}
}

func (i *impl) GetServer(ctx context.Context, serverID int64) (*entity.Server, error) {
	return i.svc.GetServer(ctx, serverID)
}

func (i *impl) MGetServers(ctx context.Context, ids []int64) ([]*entity.Server, error) {
	return i.svc.MGetServers(ctx, ids)
}

func (i *impl) ListServers(ctx context.Context, spaceID int64, keyword string, enabledOnly bool) ([]*entity.Server, error) {
	return i.svc.ListServers(ctx, spaceID, keyword, enabledOnly)
}

func (i *impl) GetTool(ctx context.Context, toolID int64) (*entity.Tool, error) {
	return i.svc.GetTool(ctx, toolID)
}

func (i *impl) MGetTools(ctx context.Context, toolIDs []int64) ([]*entity.Tool, error) {
	return i.svc.MGetTools(ctx, toolIDs)
}

func (i *impl) ListTools(ctx context.Context, serverID int64) ([]*entity.Tool, error) {
	return i.svc.ListTools(ctx, serverID)
}

func (i *impl) ListToolsByServerIDs(ctx context.Context, serverIDs []int64, enabledOnly bool) ([]*entity.Tool, error) {
	return i.svc.ListToolsByServerIDs(ctx, serverIDs, enabledOnly)
}

func (i *impl) CallTool(ctx context.Context, req *crossmcp.CallToolRequest) (*mcpclient.CallToolResult, *entity.Tool, error) {
	return i.svc.CallTool(ctx, &service.CallToolRequest{
		ServerID:      req.ServerID,
		ToolID:        req.ToolID,
		ToolName:      req.ToolName,
		Arguments:     req.Arguments,
		ExtraHeaders:  req.ExtraHeaders,
		AllowDisabled: req.AllowDisabled,
	})
}
