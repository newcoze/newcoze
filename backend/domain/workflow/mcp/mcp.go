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
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/cloudwego/eino/schema"

	"github.com/newcoze/newcoze/backend/api/model/workflow"
	crossmcp "github.com/newcoze/newcoze/backend/crossdomain/mcp"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/mcp/entity"
	mcpService "github.com/newcoze/newcoze/backend/domain/mcp/service"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

var oss storage.Storage

func SetOSS(s storage.Storage) {
	oss = s
}

type ToolsInfoRequest struct {
	ServerID int64
	ToolIDs  []int64
}

type ToolsInfoResponse struct {
	ServerID     int64
	SpaceID      int64
	ServerName   string
	Description  string
	IconURL      string
	ToolInfoList map[int64]ToolInfoW
}

type ToolInfoW struct {
	ToolName    string
	ToolID      int64
	Description string
	Inputs      []*workflow.APIParameter
	Outputs     []*workflow.APIParameter
}

// InvokableTool represents an MCP tool exposed to workflow LLM nodes as an Eino Function Calling tool.
type InvokableTool interface {
	Info(ctx context.Context) (*schema.ToolInfo, error)
	Invoke(ctx context.Context, argumentsInJSON string, cfg workflowModel.ExecuteConfig) (string, error)
}

func GetToolsInfo(ctx context.Context, req *ToolsInfoRequest) (_ *ToolsInfoResponse, err error) {
	defer func() {
		if err != nil {
			err = vo.WrapIfNeeded(errno.ErrMCPExecFailedCode, err)
		}
	}()

	svc := crossmcp.DefaultSVC()
	if svc == nil {
		return nil, fmt.Errorf("mcp service not initialized")
	}
	srv, err := svc.GetServer(ctx, req.ServerID)
	if err != nil {
		return nil, err
	}
	if srv == nil {
		return nil, errorx.New(errno.ErrMCPNotFoundCode, errorx.KV("msg", "mcp server "+strconv.FormatInt(req.ServerID, 10)+" not found"))
	}

	tools, err := svc.MGetTools(ctx, req.ToolIDs)
	if err != nil {
		return nil, err
	}

	iconURL := ""
	if oss != nil && srv.IconURI != "" {
		if u, uErr := oss.GetObjectUrl(ctx, srv.IconURI); uErr == nil {
			iconURL = u
		}
	}

	resp := &ToolsInfoResponse{
		ServerID:     srv.ID,
		SpaceID:      srv.SpaceID,
		ServerName:   srv.Name,
		Description:  srv.Description,
		IconURL:      iconURL,
		ToolInfoList: make(map[int64]ToolInfoW, len(tools)),
	}

	for _, t := range tools {
		if t.ServerID != srv.ID {
			continue
		}
		inputs := mcpService.JSONSchemaToWorkflowParams(t.InputSchema)
		outputs := mcpService.JSONSchemaToWorkflowParams(t.OutputSchema)
		if len(outputs) == 0 {
			outputs = mcpService.DefaultOutputWorkflowParams()
		}
		resp.ToolInfoList[t.ID] = ToolInfoW{
			ToolID:      t.ID,
			ToolName:    t.Name,
			Description: t.Description,
			Inputs:      inputs,
			Outputs:     outputs,
		}
	}
	return resp, nil
}

func GetInvokableTools(ctx context.Context, serverID int64, toolIDs []int64) (map[int64]InvokableTool, error) {
	svc := crossmcp.DefaultSVC()
	if svc == nil {
		return nil, fmt.Errorf("mcp service not initialized")
	}
	srv, err := svc.GetServer(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if srv == nil {
		return nil, errorx.New(errno.ErrMCPNotFoundCode, errorx.KV("msg", "mcp server "+strconv.FormatInt(serverID, 10)+" not found"))
	}
	tools, err := svc.MGetTools(ctx, toolIDs)
	if err != nil {
		return nil, err
	}

	out := make(map[int64]InvokableTool, len(tools))
	for _, t := range tools {
		if t.ServerID != srv.ID {
			continue
		}
		out[t.ID] = &mcpInvokeTool{
			serverID: srv.ID,
			tool:     t,
		}
	}
	return out, nil
}

type mcpInvokeTool struct {
	serverID int64
	tool     *entity.Tool
}

func (m *mcpInvokeTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	params := mcpService.JSONSchemaToEinoParams(m.tool.InputSchema)
	return &schema.ToolInfo{
		Name:        m.tool.Name,
		Desc:        m.tool.Description,
		ParamsOneOf: schema.NewParamsOneOfByParams(params),
	}, nil
}

func (m *mcpInvokeTool) Invoke(ctx context.Context, argumentsInJSON string, _ workflowModel.ExecuteConfig) (string, error) {
	args := map[string]any{}
	if argumentsInJSON != "" {
		if err := json.Unmarshal([]byte(argumentsInJSON), &args); err != nil {
			return "", fmt.Errorf("invalid MCP tool arguments JSON: %w", err)
		}
	}
	res, _, err := crossmcp.DefaultSVC().CallTool(ctx, &crossmcp.CallToolRequest{
		ServerID:  m.serverID,
		ToolID:    m.tool.ID,
		Arguments: args,
	})
	if err != nil {
		return "", err
	}
	if res.IsError {
		return "", fmt.Errorf("MCP tool %q returned error: %s", m.tool.Name, res.Text)
	}
	if len(res.StructuredContent) > 0 {
		if b, err := json.Marshal(res.StructuredContent); err == nil {
			return string(b), nil
		}
	}
	return res.Text, nil
}
