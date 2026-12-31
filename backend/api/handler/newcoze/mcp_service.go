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
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	appmcp "github.com/newcoze/newcoze/backend/application/mcp"
	"github.com/newcoze/newcoze/backend/domain/mcp/entity"
	"github.com/newcoze/newcoze/backend/domain/mcp/service"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type MCPServerDTO struct {
	ID                 string   `json:"id"`
	SpaceID            string   `json:"space_id"`
	Name               string   `json:"name"`
	Description        string   `json:"description"`
	IconURI            string   `json:"icon_uri"`
	IconURL            string   `json:"icon_url"`
	Endpoint           string   `json:"endpoint"`
	Transport          string   `json:"transport"`
	AuthType           string   `json:"auth_type"`
	HasSecret          bool     `json:"has_secret"`
	BearerMasked       string   `json:"bearer_masked,omitempty"`
	HeaderKeys         []string `json:"header_keys,omitempty"`
	PassthroughHeaders []string `json:"passthrough_headers"`
	TimeoutMs          int      `json:"timeout_ms"`
	Status             int16    `json:"status"`
	ToolCount          int64    `json:"tool_count"`
	LastSyncedAt       int64    `json:"last_synced_at"`
	LastSyncError      string   `json:"last_sync_error"`
	CreatorID          string   `json:"creator_id"`
	CreatedAt          int64    `json:"created_at"`
	UpdatedAt          int64    `json:"updated_at"`
}

type MCPToolDTO struct {
	ID           string         `json:"id"`
	ServerID     string         `json:"server_id"`
	SpaceID      string         `json:"space_id"`
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	InputSchema  map[string]any `json:"input_schema"`
	OutputSchema map[string]any `json:"output_schema"`
	Enabled      bool           `json:"enabled"`
	// EffectiveEnabled reflects serverEnabled && toolEnabled so callers can tell when a tool is unusable due to server disable.
	EffectiveEnabled bool  `json:"effective_enabled"`
	CreatedAt        int64 `json:"created_at"`
	UpdatedAt        int64 `json:"updated_at"`
}

func toMCPServerDTO(ctx context.Context, svc service.Service, s *entity.Server) MCPServerDTO {
	hasSec, headerKeys, bearerMasked := svc.MaskAuthSecret(s)
	pt := s.PassthroughHeaders
	if pt == nil {
		pt = []string{}
	}
	return MCPServerDTO{
		ID:                 strconv.FormatInt(s.ID, 10),
		SpaceID:            strconv.FormatInt(s.SpaceID, 10),
		Name:               s.Name,
		Description:        s.Description,
		IconURI:            s.IconURI,
		IconURL:            signIconURL(ctx, s.IconURI),
		Endpoint:           s.Endpoint,
		Transport:          s.Transport,
		AuthType:           s.AuthType,
		HasSecret:          hasSec,
		BearerMasked:       bearerMasked,
		HeaderKeys:         headerKeys,
		PassthroughHeaders: pt,
		TimeoutMs:          s.TimeoutMs,
		Status:             s.Status,
		ToolCount:          s.ToolCount,
		LastSyncedAt:       s.LastSyncedAt,
		LastSyncError:      s.LastSyncError,
		CreatorID:          strconv.FormatInt(s.CreatorID, 10),
		CreatedAt:          s.CreatedAt,
		UpdatedAt:          s.UpdatedAt,
	}
}

func toMCPToolDTO(t *entity.Tool) MCPToolDTO {
	inSchema := t.InputSchema
	if inSchema == nil {
		inSchema = map[string]any{}
	}
	outSchema := t.OutputSchema
	if outSchema == nil {
		outSchema = map[string]any{}
	}
	return MCPToolDTO{
		ID:               strconv.FormatInt(t.ID, 10),
		ServerID:         strconv.FormatInt(t.ServerID, 10),
		SpaceID:          strconv.FormatInt(t.SpaceID, 10),
		Name:             t.Name,
		Description:      t.Description,
		InputSchema:      inSchema,
		OutputSchema:     outSchema,
		Enabled:          t.Enabled,
		EffectiveEnabled: t.Enabled,
		CreatedAt:        t.CreatedAt,
		UpdatedAt:        t.UpdatedAt,
	}
}

func writeMCPErr(c *app.RequestContext, err error) {
	var inUse *entity.ResourceInUseError
	if errors.As(err, &inUse) {
		c.JSON(http.StatusOK, map[string]any{
			"code": errno.ErrMCPInUseCode,
			"msg":  inUse.Error(),
			"data": map[string]any{
				"referencing_workflows": inUse.ReferencingWorkflows,
			},
		})
		return
	}
	errJSON(c, http.StatusBadRequest, err.Error())
}

// CreateMCPServer creates a remote MCP server connection and performs initial tools/list sync.
// @router /api/mcp/server/create [POST]
func CreateMCPServer(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID            string            `json:"space_id"`
		Name               string            `json:"name"`
		Description        string            `json:"description"`
		IconURI            string            `json:"icon_uri"`
		Endpoint           string            `json:"endpoint"`
		Transport          string            `json:"transport"`
		AuthType           string            `json:"auth_type"`
		BearerToken        string            `json:"bearer_token"`
		Headers            map[string]string `json:"headers"`
		PassthroughHeaders []string          `json:"passthrough_headers"`
		TimeoutMs          int               `json:"timeout_ms"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	svc := appmcp.MCPApplicationSVC.DomainSVC
	srv, syncRes, err := svc.CreateServer(ctx, &service.CreateServerRequest{
		SpaceID:            spaceID,
		CreatorID:          uid,
		Name:               req.Name,
		Description:        req.Description,
		IconURI:            req.IconURI,
		Endpoint:           req.Endpoint,
		Transport:          req.Transport,
		AuthType:           req.AuthType,
		BearerToken:        req.BearerToken,
		Headers:            req.Headers,
		PassthroughHeaders: req.PassthroughHeaders,
		TimeoutMs:          req.TimeoutMs,
	})
	if err != nil {
		writeMCPErr(c, err)
		return
	}
	toolsDTO := make([]MCPToolDTO, 0, len(syncRes.Tools))
	for _, t := range syncRes.Tools {
		toolsDTO = append(toolsDTO, toMCPToolDTO(t))
	}
	okJSON(c, map[string]any{
		"server": toMCPServerDTO(ctx, svc, srv),
		"tools":  toolsDTO,
		"sync": map[string]any{
			"added":       syncRes.Added,
			"total":       syncRes.Total,
			"server_info": syncRes.ServerInfo,
		},
	})
}

// UpdateMCPServer updates an MCP server's connection settings.
// @router /api/mcp/server/update [POST]
func UpdateMCPServer(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ServerID           string            `json:"server_id"`
		Name               string            `json:"name"`
		Description        string            `json:"description"`
		IconURI            string            `json:"icon_uri"`
		Endpoint           string            `json:"endpoint"`
		Transport          string            `json:"transport"`
		AuthType           string            `json:"auth_type"`
		BearerToken        string            `json:"bearer_token"`
		Headers            map[string]string `json:"headers"`
		ClearSecret        bool              `json:"clear_secret"`
		PassthroughHeaders []string          `json:"passthrough_headers"`
		TimeoutMs          int               `json:"timeout_ms"`
		Status             *int16            `json:"status"`
	}
	rawBody := c.Request.Body()
	var rawFields map[string]json.RawMessage
	_ = json.Unmarshal(rawBody, &rawFields)
	if err := json.Unmarshal(rawBody, &req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	serverID, err := parseIDParam(req.ServerID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid server_id")
		return
	}
	svc := appmcp.MCPApplicationSVC.DomainSVC
	existing, err := svc.GetServer(ctx, serverID)
	if err != nil {
		writeMCPErr(c, err)
		return
	}
	if existing == nil {
		errJSON(c, http.StatusNotFound, "MCP 服务不存在")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, existing.SpaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	_, descProvided := rawFields["description"]
	_, iconProvided := rawFields["icon_uri"]
	_, ptProvided := rawFields["passthrough_headers"]
	_, timeoutProvided := rawFields["timeout_ms"]
	updated, err := svc.UpdateServer(ctx, &service.UpdateServerRequest{
		ID:                         serverID,
		Name:                       req.Name,
		Description:                req.Description,
		IconURI:                    req.IconURI,
		Endpoint:                   req.Endpoint,
		Transport:                  req.Transport,
		AuthType:                   req.AuthType,
		BearerToken:                req.BearerToken,
		Headers:                    req.Headers,
		ClearSecret:                req.ClearSecret,
		PassthroughHeaders:         req.PassthroughHeaders,
		TimeoutMs:                  req.TimeoutMs,
		Status:                     req.Status,
		DescriptionProvided:        descProvided,
		IconURIProvided:            iconProvided,
		PassthroughHeadersProvided: ptProvided,
		TimeoutMsProvided:          timeoutProvided,
	})
	if err != nil {
		writeMCPErr(c, err)
		return
	}
	okJSON(c, map[string]any{
		"server": toMCPServerDTO(ctx, svc, updated),
	})
}

// DeleteMCPServer deletes an MCP server if no workflow references it.
// @router /api/mcp/server/delete [POST]
func DeleteMCPServer(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ServerID string `json:"server_id"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	serverID, err := parseIDParam(req.ServerID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid server_id")
		return
	}
	svc := appmcp.MCPApplicationSVC.DomainSVC
	existing, err := svc.GetServer(ctx, serverID)
	if err != nil {
		writeMCPErr(c, err)
		return
	}
	if existing == nil {
		errJSON(c, http.StatusNotFound, "MCP 服务不存在")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, existing.SpaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	if err := svc.DeleteServer(ctx, serverID); err != nil {
		writeMCPErr(c, err)
		return
	}
	okJSON(c, map[string]any{"deleted": true})
}

// GetMCPServerDetail returns server config, synced tools, referencing workflows, and caller edit permission.
// @router /api/mcp/server/detail [POST]
func GetMCPServerDetail(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ServerID string `json:"server_id"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	serverID, err := parseIDParam(req.ServerID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid server_id")
		return
	}
	svc := appmcp.MCPApplicationSVC.DomainSVC
	srv, err := svc.GetServer(ctx, serverID)
	if err != nil {
		writeMCPErr(c, err)
		return
	}
	if srv == nil {
		errJSON(c, http.StatusNotFound, "MCP 服务不存在")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, srv.SpaceID, uid, permission.ActionRead); err != nil {
		errJSON(c, http.StatusForbidden, "无权访问该工作空间")
		return
	}
	canEdit := permission.RequireSpaceRole(ctx, srv.SpaceID, uid, permission.ActionWrite) == nil

	tools, err := svc.ListTools(ctx, serverID)
	if err != nil {
		writeMCPErr(c, err)
		return
	}
	refs, _ := svc.ListReferences(ctx, serverID, 0)

	toolsDTO := make([]MCPToolDTO, 0, len(tools))
	for _, t := range tools {
		dto := toMCPToolDTO(t)
		dto.EffectiveEnabled = srv.IsEnabled() && t.Enabled
		toolsDTO = append(toolsDTO, dto)
	}
	okJSON(c, map[string]any{
		"server":                toMCPServerDTO(ctx, svc, srv),
		"tools":                 toolsDTO,
		"referencing_workflows": refs,
		"can_edit":              canEdit,
	})
}

// ListMCPServersWithTools lists MCP servers in a space along with their tools (used by workflow pickers).
// @router /api/mcp/server/list [POST]
func ListMCPServersWithTools(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID     string   `json:"space_id"`
		Keyword     string   `json:"keyword"`
		ServerIDs   []string `json:"server_ids"`
		EnabledOnly bool     `json:"enabled_only"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	spaceID, err := parseIDParam(req.SpaceID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid space_id")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionRead); err != nil {
		errJSON(c, http.StatusForbidden, "无权访问该工作空间")
		return
	}

	svc := appmcp.MCPApplicationSVC.DomainSVC
	servers, err := svc.ListServers(ctx, spaceID, req.Keyword, req.EnabledOnly)
	if err != nil {
		writeMCPErr(c, err)
		return
	}

	if len(req.ServerIDs) > 0 {
		allow := make(map[string]bool, len(req.ServerIDs))
		for _, id := range req.ServerIDs {
			allow[id] = true
		}
		filtered := make([]*entity.Server, 0, len(servers))
		for _, s := range servers {
			if allow[strconv.FormatInt(s.ID, 10)] {
				filtered = append(filtered, s)
			}
		}
		servers = filtered
	}

	serverIDs := make([]int64, 0, len(servers))
	for _, s := range servers {
		serverIDs = append(serverIDs, s.ID)
	}
	allTools, err := svc.ListToolsByServerIDs(ctx, serverIDs, req.EnabledOnly)
	if err != nil {
		writeMCPErr(c, err)
		return
	}
	toolsByServer := make(map[int64][]MCPToolDTO, len(servers))
	for _, t := range allTools {
		toolsByServer[t.ServerID] = append(toolsByServer[t.ServerID], toMCPToolDTO(t))
	}

	type serverWithTools struct {
		MCPServerDTO
		Tools []MCPToolDTO `json:"tools"`
	}
	out := make([]serverWithTools, 0, len(servers))
	for _, s := range servers {
		tools := toolsByServer[s.ID]
		if tools == nil {
			tools = []MCPToolDTO{}
		} else {
			for i := range tools {
				tools[i].EffectiveEnabled = s.IsEnabled() && tools[i].Enabled
			}
		}
		out = append(out, serverWithTools{
			MCPServerDTO: toMCPServerDTO(ctx, svc, s),
			Tools:        tools,
		})
	}
	okJSON(c, map[string]any{
		"list":  out,
		"total": len(out),
	})
}

// TestMCPServer probes connectivity and previews discovered tools from a remote MCP server.
// @router /api/mcp/server/test [POST]
func TestMCPServer(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID            string            `json:"space_id"`
		ServerID           string            `json:"server_id"`
		Endpoint           string            `json:"endpoint"`
		Transport          string            `json:"transport"`
		AuthType           string            `json:"auth_type"`
		BearerToken        string            `json:"bearer_token"`
		Headers            map[string]string `json:"headers"`
		PassthroughHeaders []string          `json:"passthrough_headers"`
		TimeoutMs          int               `json:"timeout_ms"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	svc := appmcp.MCPApplicationSVC.DomainSVC

	var serverID int64
	if req.ServerID != "" {
		var err error
		serverID, err = parseIDParam(req.ServerID)
		if err != nil {
			errJSON(c, http.StatusBadRequest, "invalid server_id")
			return
		}
		srv, err := svc.GetServer(ctx, serverID)
		if err != nil || srv == nil {
			errJSON(c, http.StatusNotFound, "MCP 服务不存在")
			return
		}
		if err := permission.RequireSpaceRole(ctx, srv.SpaceID, uid, permission.ActionRead); err != nil {
			errJSON(c, http.StatusForbidden, "无权访问该工作空间")
			return
		}
	} else if req.SpaceID != "" {
		spaceID, err := parseIDParam(req.SpaceID)
		if err != nil {
			errJSON(c, http.StatusBadRequest, "invalid space_id")
			return
		}
		if err := permission.RequireSpaceRole(ctx, spaceID, uid, permission.ActionWrite); err != nil {
			errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
			return
		}
	}

	res, err := svc.TestConnection(ctx, &service.TestConnectionRequest{
		ServerID:           serverID,
		Endpoint:           req.Endpoint,
		Transport:          req.Transport,
		AuthType:           req.AuthType,
		BearerToken:        req.BearerToken,
		Headers:            req.Headers,
		PassthroughHeaders: req.PassthroughHeaders,
		TimeoutMs:          req.TimeoutMs,
	})
	if err != nil {
		writeMCPErr(c, err)
		return
	}
	okJSON(c, map[string]any{
		"ok":          res.OK,
		"latency_ms":  res.LatencyMs,
		"server_info": res.ServerInfo,
		"tool_count":  res.ToolCount,
		"tools":       res.Tools,
		"error":       res.Error,
	})
}

// SyncMCPServerTools re-syncs tools/list from the remote MCP server.
// @router /api/mcp/server/sync [POST]
func SyncMCPServerTools(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ServerID string `json:"server_id"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	serverID, err := parseIDParam(req.ServerID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid server_id")
		return
	}
	svc := appmcp.MCPApplicationSVC.DomainSVC
	srv, err := svc.GetServer(ctx, serverID)
	if err != nil || srv == nil {
		errJSON(c, http.StatusNotFound, "MCP 服务不存在")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, srv.SpaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	syncRes, err := svc.SyncTools(ctx, serverID)
	if err != nil {
		writeMCPErr(c, err)
		return
	}
	toolsDTO := make([]MCPToolDTO, 0, len(syncRes.Tools))
	for _, t := range syncRes.Tools {
		toolsDTO = append(toolsDTO, toMCPToolDTO(t))
	}
	okJSON(c, map[string]any{
		"added":       syncRes.Added,
		"updated":     syncRes.Updated,
		"removed":     syncRes.Removed,
		"total":       syncRes.Total,
		"warnings":    syncRes.Warnings,
		"server_info": syncRes.ServerInfo,
		"tools":       toolsDTO,
	})
}

// ToggleMCPServer enables or disables an MCP server.
// @router /api/mcp/server/toggle [POST]
func ToggleMCPServer(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ServerID string `json:"server_id"`
		Enabled  bool   `json:"enabled"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	serverID, err := parseIDParam(req.ServerID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid server_id")
		return
	}
	svc := appmcp.MCPApplicationSVC.DomainSVC
	srv, err := svc.GetServer(ctx, serverID)
	if err != nil || srv == nil {
		errJSON(c, http.StatusNotFound, "MCP 服务不存在")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, srv.SpaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	updated, err := svc.ToggleServer(ctx, serverID, req.Enabled)
	if err != nil {
		writeMCPErr(c, err)
		return
	}
	okJSON(c, map[string]any{
		"server": toMCPServerDTO(ctx, svc, updated),
	})
}

// ToggleMCPTool enables or disables an individual tool within an MCP server.
// @router /api/mcp/tool/toggle [POST]
func ToggleMCPTool(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ToolID  string `json:"tool_id"`
		Enabled bool   `json:"enabled"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	toolID, err := parseIDParam(req.ToolID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid tool_id")
		return
	}
	svc := appmcp.MCPApplicationSVC.DomainSVC
	tool, err := svc.GetTool(ctx, toolID)
	if err != nil || tool == nil {
		errJSON(c, http.StatusNotFound, "MCP 工具不存在")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, tool.SpaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	updated, err := svc.ToggleTool(ctx, toolID, req.Enabled)
	if err != nil {
		writeMCPErr(c, err)
		return
	}
	okJSON(c, map[string]any{
		"tool": toMCPToolDTO(updated),
	})
}

// DebugMCPTool executes an MCP tool from the detail page debug bench.
// @router /api/mcp/tool/debug [POST]
func DebugMCPTool(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ToolID       string            `json:"tool_id"`
		Arguments    map[string]any    `json:"arguments"`
		ExtraHeaders map[string]string `json:"extra_headers"`
		ForceDebug   bool              `json:"force_debug"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	toolID, err := parseIDParam(req.ToolID)
	if err != nil {
		errJSON(c, http.StatusBadRequest, "invalid tool_id")
		return
	}
	svc := appmcp.MCPApplicationSVC.DomainSVC
	tool, err := svc.GetTool(ctx, toolID)
	if err != nil || tool == nil {
		errJSON(c, http.StatusNotFound, "MCP 工具不存在")
		return
	}
	uid := ctxutil.MustGetUIDFromCtx(ctx)
	if err := permission.RequireSpaceRole(ctx, tool.SpaceID, uid, permission.ActionWrite); err != nil {
		errJSON(c, http.StatusForbidden, "需要工作空间编辑权限")
		return
	}
	srv, err := svc.GetServer(ctx, tool.ServerID)
	if err != nil || srv == nil {
		errJSON(c, http.StatusNotFound, "MCP 服务不存在")
		return
	}
	if req.ForceDebug {
		// force_debug bypasses disabled switches: restrict to server creator with edit permission.
		if srv.CreatorID != uid {
			errJSON(c, http.StatusForbidden, "强制调试（force_debug）仅限该 MCP 服务创建者且具备工作空间编辑权限的用户使用")
			return
		}
	} else if !srv.IsEnabled() || !tool.Enabled {
		msg := "该 MCP 服务/工具已停用，请先启用后再调试"
		c.JSON(http.StatusOK, map[string]any{
			"code": errno.ErrMCPExecFailedCode,
			"msg":  msg,
			"data": map[string]any{"ok": false, "error": msg},
		})
		return
	}
	res, _, err := svc.CallTool(ctx, &service.CallToolRequest{
		ServerID:      tool.ServerID,
		ToolID:        tool.ID,
		Arguments:     req.Arguments,
		ExtraHeaders:  req.ExtraHeaders,
		AllowDisabled: req.ForceDebug,
	})
	if err != nil {
		okJSON(c, map[string]any{
			"ok":    false,
			"error": err.Error(),
		})
		return
	}
	okJSON(c, map[string]any{
		"ok":                 !res.IsError,
		"is_error":           res.IsError,
		"latency_ms":         res.LatencyMs,
		"text":               res.Text,
		"content":            res.Content,
		"structured_content": res.StructuredContent,
	})
}
