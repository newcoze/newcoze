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

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	crossworkflow "github.com/newcoze/newcoze/backend/crossdomain/workflow"
	resourcegroup "github.com/newcoze/newcoze/backend/domain/group"
	"github.com/newcoze/newcoze/backend/domain/mcp/entity"
	"github.com/newcoze/newcoze/backend/domain/mcp/repository"
	"github.com/newcoze/newcoze/backend/domain/star"
	"github.com/newcoze/newcoze/backend/infra/idgen"
	"github.com/newcoze/newcoze/backend/infra/mcpclient"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
)

type CreateServerRequest struct {
	SpaceID            int64
	CreatorID          int64
	Name               string
	Description        string
	IconURI            string
	Endpoint           string
	Transport          string
	AuthType           string
	BearerToken        string
	Headers            map[string]string
	PassthroughHeaders []string
	TimeoutMs          int
}

type UpdateServerRequest struct {
	ID                 int64
	Name               string
	Description        string
	IconURI            string
	Endpoint           string
	Transport          string
	AuthType           string
	BearerToken        string            // empty preserves existing secret when auth_type == bearer
	Headers            map[string]string // empty preserves existing secret when auth_type == headers
	ClearSecret        bool
	PassthroughHeaders []string
	TimeoutMs          int
	Status             *int16

	// Provided flags distinguish "field omitted" from "explicitly set to zero value" in partial updates.
	DescriptionProvided        bool
	IconURIProvided            bool
	PassthroughHeadersProvided bool
	TimeoutMsProvided          bool
}

type TestConnectionRequest struct {
	ServerID           int64 // optional: reuse stored secret when editing/testing an existing server
	Endpoint           string
	Transport          string
	AuthType           string
	BearerToken        string
	Headers            map[string]string
	PassthroughHeaders []string
	TimeoutMs          int
}

type CallToolRequest struct {
	ServerID      int64
	ToolID        int64
	ToolName      string // optional fallback if ToolID == 0
	Arguments     map[string]any
	ExtraHeaders  map[string]string
	AllowDisabled bool // true in debug bench
}

type Service interface {
	CreateServer(ctx context.Context, req *CreateServerRequest) (*entity.Server, *entity.SyncResult, error)
	UpdateServer(ctx context.Context, req *UpdateServerRequest) (*entity.Server, error)
	DeleteServer(ctx context.Context, serverID int64) error
	GetServer(ctx context.Context, serverID int64) (*entity.Server, error)
	MGetServers(ctx context.Context, ids []int64) ([]*entity.Server, error)
	ListServers(ctx context.Context, spaceID int64, keyword string, enabledOnly bool) ([]*entity.Server, error)
	ToggleServer(ctx context.Context, serverID int64, enabled bool) (*entity.Server, error)

	TestConnection(ctx context.Context, req *TestConnectionRequest) (*entity.TestResult, error)
	SyncTools(ctx context.Context, serverID int64) (*entity.SyncResult, error)

	ListTools(ctx context.Context, serverID int64) ([]*entity.Tool, error)
	ListToolsByServerIDs(ctx context.Context, serverIDs []int64, enabledOnly bool) ([]*entity.Tool, error)
	GetTool(ctx context.Context, toolID int64) (*entity.Tool, error)
	MGetTools(ctx context.Context, toolIDs []int64) ([]*entity.Tool, error)
	ToggleTool(ctx context.Context, toolID int64, enabled bool) (*entity.Tool, error)

	CallTool(ctx context.Context, req *CallToolRequest) (*mcpclient.CallToolResult, *entity.Tool, error)
	ListReferences(ctx context.Context, serverID, toolID int64) ([]*crossworkflow.ReferencingWorkflow, error)
	MaskAuthSecret(srv *entity.Server) (hasSecret bool, headerKeys []string, bearerMasked string)
}

type serviceImpl struct {
	repo   *repository.Repository
	client *mcpclient.Client
}

func NewService(db *gorm.DB, idGen idgen.IDGenerator, client *mcpclient.Client) Service {
	if client == nil {
		client = mcpclient.NewClient()
	}
	return &serviceImpl{
		repo:   repository.NewRepository(db, idGen),
		client: client,
	}
}

func encryptAuthSecret(authType, bearerToken string, headers map[string]string) (string, error) {
	switch authType {
	case mcpclient.AuthTypeNone:
		return "", nil
	case mcpclient.AuthTypeBearer:
		tok := strings.TrimSpace(bearerToken)
		if tok == "" {
			return "", nil
		}
		b, err := json.Marshal(entity.AuthSecret{BearerToken: tok})
		if err != nil {
			return "", err
		}
		return secretbox.Encrypt(string(b))
	case mcpclient.AuthTypeHeaders:
		clean := map[string]string{}
		for k, v := range headers {
			k = strings.TrimSpace(k)
			if k != "" {
				clean[k] = v
			}
		}
		if len(clean) == 0 {
			return "", nil
		}
		b, err := json.Marshal(entity.AuthSecret{Headers: clean})
		if err != nil {
			return "", err
		}
		return secretbox.Encrypt(string(b))
	default:
		return "", fmt.Errorf("unsupported auth_type: %s", authType)
	}
}

func decryptAuthSecret(ciphertext string) (*entity.AuthSecret, error) {
	if strings.TrimSpace(ciphertext) == "" {
		return &entity.AuthSecret{}, nil
	}
	plain, err := secretbox.Decrypt(ciphertext)
	if err != nil {
		return nil, fmt.Errorf("decrypt mcp auth secret failed: %w", err)
	}
	var sec entity.AuthSecret
	if err := json.Unmarshal([]byte(plain), &sec); err != nil {
		return nil, fmt.Errorf("decode mcp auth secret failed: %w", err)
	}
	return &sec, nil
}

func (s *serviceImpl) buildClientConfig(srv *entity.Server) (mcpclient.ServerConfig, error) {
	sec, err := decryptAuthSecret(srv.AuthSecretCiphertext)
	if err != nil {
		return mcpclient.ServerConfig{}, err
	}
	return mcpclient.ServerConfig{
		Endpoint:           srv.Endpoint,
		Transport:          srv.Transport,
		AuthType:           srv.AuthType,
		BearerToken:        sec.BearerToken,
		Headers:            sec.Headers,
		PassthroughHeaders: srv.PassthroughHeaders,
		TimeoutMs:          srv.TimeoutMs,
	}, nil
}

func (s *serviceImpl) CreateServer(ctx context.Context, req *CreateServerRequest) (*entity.Server, *entity.SyncResult, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, nil, fmt.Errorf("MCP 服务名称不能为空")
	}
	cfg := mcpclient.ServerConfig{
		Endpoint:           req.Endpoint,
		Transport:          req.Transport,
		AuthType:           req.AuthType,
		BearerToken:        req.BearerToken,
		Headers:            req.Headers,
		PassthroughHeaders: req.PassthroughHeaders,
		TimeoutMs:          req.TimeoutMs,
	}
	if err := mcpclient.NormalizeAndValidate(&cfg, true); err != nil {
		return nil, nil, err
	}

	cipher, err := encryptAuthSecret(cfg.AuthType, cfg.BearerToken, cfg.Headers)
	if err != nil {
		return nil, nil, err
	}

	iconURI := strings.TrimSpace(req.IconURI)
	if iconURI == "" {
		iconURI = entity.DefaultIconURI
	}

	// Probe & fetch initial tools/list before persisting so broken configs fail fast.
	serverInfo, remoteTools, probeErr := s.client.ListTools(ctx, cfg, nil)
	if probeErr != nil {
		return nil, nil, fmt.Errorf("连接 MCP 服务失败：%w", probeErr)
	}

	now := time.Now().UnixMilli()
	srv, err := s.repo.CreateServer(ctx, &entity.Server{
		SpaceID:              req.SpaceID,
		Name:                 name,
		Description:          strings.TrimSpace(req.Description),
		IconURI:              iconURI,
		Endpoint:             cfg.Endpoint,
		Transport:            cfg.Transport,
		AuthType:             cfg.AuthType,
		AuthSecretCiphertext: cipher,
		PassthroughHeaders:   cfg.PassthroughHeaders,
		TimeoutMs:            cfg.TimeoutMs,
		Status:               entity.StatusEnabled,
		LastSyncedAt:         now,
		LastSyncError:        "",
		CreatorID:            req.CreatorID,
	})
	if err != nil {
		return nil, nil, err
	}

	incoming := toIncomingToolEntities(remoteTools)
	added, updated, removed, err := s.repo.UpsertTools(ctx, srv.SpaceID, srv.ID, incoming, nil)
	if err != nil {
		return nil, nil, err
	}
	tools, err := s.repo.ListTools(ctx, srv.ID)
	if err != nil {
		return nil, nil, err
	}
	srv.ToolCount = int64(len(tools))
	return srv, &entity.SyncResult{
		ServerInfo: serverInfo,
		Added:      added,
		Updated:    updated,
		Removed:    removed,
		Total:      len(tools),
		Tools:      tools,
	}, nil
}

func (s *serviceImpl) UpdateServer(ctx context.Context, req *UpdateServerRequest) (*entity.Server, error) {
	existing, err := s.repo.GetServer(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, fmt.Errorf("MCP 服务不存在")
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = existing.Name
	}

	cfg := mcpclient.ServerConfig{
		Endpoint:           req.Endpoint,
		Transport:          req.Transport,
		AuthType:           req.AuthType,
		PassthroughHeaders: req.PassthroughHeaders,
		TimeoutMs:          req.TimeoutMs,
	}
	if strings.TrimSpace(cfg.Endpoint) == "" {
		cfg.Endpoint = existing.Endpoint
	}
	if strings.TrimSpace(cfg.Transport) == "" {
		cfg.Transport = existing.Transport
	}
	if strings.TrimSpace(cfg.AuthType) == "" {
		cfg.AuthType = existing.AuthType
	}
	if !req.PassthroughHeadersProvided && req.PassthroughHeaders == nil {
		cfg.PassthroughHeaders = existing.PassthroughHeaders
	}
	if !req.TimeoutMsProvided && req.TimeoutMs == 0 {
		cfg.TimeoutMs = existing.TimeoutMs
	}
	if err := mcpclient.NormalizeAndValidate(&cfg, true); err != nil {
		return nil, fmt.Errorf("MCP 配置参数无效：%s", cleanMCPErrorText(err.Error()))
	}

	cipher := existing.AuthSecretCiphertext
	if cfg.AuthType == mcpclient.AuthTypeNone || req.ClearSecret {
		cipher = ""
	} else if cfg.AuthType == mcpclient.AuthTypeBearer {
		if strings.TrimSpace(req.BearerToken) != "" {
			cipher, err = encryptAuthSecret(cfg.AuthType, req.BearerToken, nil)
			if err != nil {
				return nil, err
			}
		} else if existing.AuthType != mcpclient.AuthTypeBearer {
			cipher = ""
		}
	} else if cfg.AuthType == mcpclient.AuthTypeHeaders {
		if len(req.Headers) > 0 {
			cipher, err = encryptAuthSecret(cfg.AuthType, "", req.Headers)
			if err != nil {
				return nil, err
			}
		} else if existing.AuthType != mcpclient.AuthTypeHeaders {
			cipher = ""
		}
	}

	status := existing.Status
	if req.Status != nil && (*req.Status == entity.StatusEnabled || *req.Status == entity.StatusDisabled) {
		status = *req.Status
	}

	iconURI := strings.TrimSpace(req.IconURI)
	if !req.IconURIProvided && iconURI == "" {
		iconURI = existing.IconURI
	}
	description := existing.Description
	if req.DescriptionProvided || req.Description != "" {
		description = strings.TrimSpace(req.Description)
	}

	// Connection-critical changes must pass a lightweight MCP handshake + tools/list probe before saving.
	// Unchanged url/endpoint (even if explicitly re-sent) skips hard blocking so description-only edits never
	// fail on temporary network抖动 of the existing server.
	connectionChanged := strings.TrimSpace(cfg.Endpoint) != strings.TrimSpace(existing.Endpoint) ||
		cfg.Transport != existing.Transport ||
		cfg.AuthType != existing.AuthType ||
		req.ClearSecret ||
		strings.TrimSpace(req.BearerToken) != "" ||
		len(req.Headers) > 0
	if connectionChanged {
		probeCfg := cfg
		probeCfg.TimeoutMs = cfg.TimeoutMs
		if probeCfg.TimeoutMs <= 0 || probeCfg.TimeoutMs > 10000 {
			probeCfg.TimeoutMs = 10000
		}
		if sec, decErr := decryptAuthSecret(cipher); decErr == nil && sec != nil {
			probeCfg.BearerToken = sec.BearerToken
			probeCfg.Headers = sec.Headers
		}
		if _, _, probeErr := s.client.ListTools(ctx, probeCfg, nil); probeErr != nil {
			return nil, fmt.Errorf("MCP 新地址连接失败（已拒绝保存并保留原配置）：%s", cleanMCPErrorText(probeErr.Error()))
		}
		existing.LastSyncError = ""
		existing.LastSyncedAt = time.Now().UnixMilli()
	}

	existing.Name = name
	existing.Description = description
	existing.IconURI = iconURI
	existing.Endpoint = cfg.Endpoint
	existing.Transport = cfg.Transport
	existing.AuthType = cfg.AuthType
	existing.AuthSecretCiphertext = cipher
	existing.PassthroughHeaders = cfg.PassthroughHeaders
	existing.TimeoutMs = cfg.TimeoutMs
	existing.Status = status

	return s.repo.UpdateServer(ctx, existing)
}

func cleanMCPErrorText(s string) string {
	for _, marker := range []string{"\nstack=", "\nstack:", " stack=", "goroutine ", "\ncause="} {
		if idx := strings.Index(s, marker); idx >= 0 {
			s = s[:idx]
		}
	}
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > 300 {
		s = string(runes[:300]) + "..."
	}
	return s
}

func (s *serviceImpl) DeleteServer(ctx context.Context, serverID int64) error {
	existing, err := s.repo.GetServer(ctx, serverID)
	if err != nil {
		return err
	}
	if existing == nil {
		return fmt.Errorf("MCP 服务不存在")
	}
	refs, err := s.ListReferences(ctx, serverID, 0)
	if err != nil {
		return err
	}
	if len(refs) > 0 {
		return &entity.ResourceInUseError{
			ResourceName:         existing.Name,
			ReferencingWorkflows: refs,
		}
	}
	if err := s.repo.DeleteServer(ctx, serverID); err != nil {
		return err
	}
	_ = star.Default().Delete(ctx, existing.SpaceID, star.ResTypeMCP, existing.ID)
	_ = resourcegroup.Default().RemoveItem(ctx, existing.SpaceID, resourcegroup.ResTypeMCP, existing.ID)
	return nil
}

func (s *serviceImpl) GetServer(ctx context.Context, serverID int64) (*entity.Server, error) {
	return s.repo.GetServer(ctx, serverID)
}

func (s *serviceImpl) MGetServers(ctx context.Context, ids []int64) ([]*entity.Server, error) {
	return s.repo.MGetServers(ctx, ids)
}

func (s *serviceImpl) ListServers(ctx context.Context, spaceID int64, keyword string, enabledOnly bool) ([]*entity.Server, error) {
	return s.repo.ListServers(ctx, spaceID, keyword, enabledOnly)
}

func (s *serviceImpl) ToggleServer(ctx context.Context, serverID int64, enabled bool) (*entity.Server, error) {
	status := entity.StatusDisabled
	if enabled {
		status = entity.StatusEnabled
	}
	if err := s.repo.SetServerStatus(ctx, serverID, status); err != nil {
		return nil, err
	}
	return s.repo.GetServer(ctx, serverID)
}

func (s *serviceImpl) TestConnection(ctx context.Context, req *TestConnectionRequest) (*entity.TestResult, error) {
	cfg := mcpclient.ServerConfig{
		Endpoint:           req.Endpoint,
		Transport:          req.Transport,
		AuthType:           req.AuthType,
		BearerToken:        req.BearerToken,
		Headers:            req.Headers,
		PassthroughHeaders: req.PassthroughHeaders,
		TimeoutMs:          req.TimeoutMs,
	}
	if req.ServerID > 0 {
		existing, err := s.repo.GetServer(ctx, req.ServerID)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			if strings.TrimSpace(cfg.Endpoint) == "" {
				cfg.Endpoint = existing.Endpoint
			}
			if strings.TrimSpace(cfg.Transport) == "" {
				cfg.Transport = existing.Transport
			}
			if strings.TrimSpace(cfg.AuthType) == "" {
				cfg.AuthType = existing.AuthType
			}
			if cfg.TimeoutMs == 0 {
				cfg.TimeoutMs = existing.TimeoutMs
			}
			sec, decErr := decryptAuthSecret(existing.AuthSecretCiphertext)
			if decErr == nil && sec != nil {
				if cfg.AuthType == mcpclient.AuthTypeBearer && strings.TrimSpace(cfg.BearerToken) == "" {
					cfg.BearerToken = sec.BearerToken
				}
				if cfg.AuthType == mcpclient.AuthTypeHeaders && len(cfg.Headers) == 0 {
					cfg.Headers = sec.Headers
				}
			}
		}
	}

	start := time.Now()
	info, tools, err := s.client.ListTools(ctx, cfg, nil)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return &entity.TestResult{
			OK:        false,
			LatencyMs: latency,
			Error:     err.Error(),
		}, nil
	}
	return &entity.TestResult{
		OK:         true,
		LatencyMs:  latency,
		ServerInfo: info,
		ToolCount:  len(tools),
		Tools:      tools,
	}, nil
}

func (s *serviceImpl) SyncTools(ctx context.Context, serverID int64) (*entity.SyncResult, error) {
	srv, err := s.repo.GetServer(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if srv == nil {
		return nil, fmt.Errorf("MCP 服务不存在")
	}
	cfg, err := s.buildClientConfig(srv)
	if err != nil {
		return nil, err
	}
	info, remoteTools, err := s.client.ListTools(ctx, cfg, nil)
	now := time.Now().UnixMilli()
	if err != nil {
		_ = s.repo.UpdateSyncStatus(ctx, serverID, srv.LastSyncedAt, err.Error())
		return nil, fmt.Errorf("同步 MCP 工具失败：%w", err)
	}

	existingTools, err := s.repo.ListTools(ctx, serverID)
	if err != nil {
		return nil, err
	}
	remoteSet := make(map[string]bool, len(remoteTools))
	for _, rt := range remoteTools {
		remoteSet[rt.Name] = true
	}

	keepDisabled := map[int64]bool{}
	var warnings []string
	for _, prev := range existingTools {
		if remoteSet[prev.Name] {
			continue
		}
		refs, refErr := s.ListReferences(ctx, serverID, prev.ID)
		if refErr == nil && len(refs) > 0 {
			keepDisabled[prev.ID] = true
			warnings = append(warnings, fmt.Sprintf("工具「%s」已从远端移除，但仍被 %d 个工作流引用，已自动停用而非删除", prev.Name, len(refs)))
		}
	}

	added, updated, removed, err := s.repo.UpsertTools(ctx, srv.SpaceID, srv.ID, toIncomingToolEntities(remoteTools), keepDisabled)
	if err != nil {
		return nil, err
	}
	_ = s.repo.UpdateSyncStatus(ctx, serverID, now, "")

	tools, err := s.repo.ListTools(ctx, serverID)
	if err != nil {
		return nil, err
	}
	return &entity.SyncResult{
		ServerInfo: info,
		Added:      added,
		Updated:    updated,
		Removed:    removed,
		Total:      len(tools),
		Warnings:   warnings,
		Tools:      tools,
	}, nil
}

func toIncomingToolEntities(defs []mcpclient.ToolDefinition) []*entity.Tool {
	out := make([]*entity.Tool, 0, len(defs))
	for _, d := range defs {
		out = append(out, &entity.Tool{
			Name:         d.Name,
			Description:  d.Description,
			InputSchema:  d.InputSchema,
			OutputSchema: d.OutputSchema,
			Enabled:      true,
		})
	}
	return out
}

func (s *serviceImpl) ListTools(ctx context.Context, serverID int64) ([]*entity.Tool, error) {
	return s.repo.ListTools(ctx, serverID)
}

func (s *serviceImpl) ListToolsByServerIDs(ctx context.Context, serverIDs []int64, enabledOnly bool) ([]*entity.Tool, error) {
	return s.repo.ListToolsByServerIDs(ctx, serverIDs, enabledOnly)
}

func (s *serviceImpl) GetTool(ctx context.Context, toolID int64) (*entity.Tool, error) {
	return s.repo.GetTool(ctx, toolID)
}

func (s *serviceImpl) MGetTools(ctx context.Context, toolIDs []int64) ([]*entity.Tool, error) {
	return s.repo.MGetTools(ctx, toolIDs)
}

func (s *serviceImpl) ToggleTool(ctx context.Context, toolID int64, enabled bool) (*entity.Tool, error) {
	if err := s.repo.SetToolEnabled(ctx, toolID, enabled); err != nil {
		return nil, err
	}
	return s.repo.GetTool(ctx, toolID)
}

func (s *serviceImpl) CallTool(ctx context.Context, req *CallToolRequest) (*mcpclient.CallToolResult, *entity.Tool, error) {
	var tool *entity.Tool
	var err error
	if req.ToolID > 0 {
		tool, err = s.repo.GetTool(ctx, req.ToolID)
		if err != nil {
			return nil, nil, err
		}
		if tool == nil {
			return nil, nil, fmt.Errorf("MCP 工具不存在 (id=%d)", req.ToolID)
		}
	}

	serverID := req.ServerID
	if serverID == 0 && tool != nil {
		serverID = tool.ServerID
	}
	srv, err := s.repo.GetServer(ctx, serverID)
	if err != nil {
		return nil, nil, err
	}
	if srv == nil {
		return nil, nil, fmt.Errorf("MCP 服务不存在 (id=%d)", serverID)
	}
	if !req.AllowDisabled {
		if !srv.IsEnabled() {
			return nil, tool, fmt.Errorf("MCP 服务「%s」已停用", srv.Name)
		}
		if tool != nil && !tool.Enabled {
			return nil, tool, fmt.Errorf("MCP 工具「%s」已停用", tool.Name)
		}
	}

	toolName := strings.TrimSpace(req.ToolName)
	if tool != nil {
		toolName = tool.Name
	}
	if toolName == "" {
		return nil, tool, fmt.Errorf("缺少 MCP 工具名称")
	}

	cfg, err := s.buildClientConfig(srv)
	if err != nil {
		return nil, tool, err
	}
	extraHeaders := req.ExtraHeaders
	if len(extraHeaders) == 0 {
		extraHeaders = mcpclient.PassthroughHeadersFromContext(ctx)
	}
	res, err := s.client.CallTool(ctx, cfg, toolName, req.Arguments, extraHeaders)
	if err != nil {
		return nil, tool, err
	}
	return res, tool, nil
}

func (s *serviceImpl) ListReferences(ctx context.Context, serverID, toolID int64) ([]*crossworkflow.ReferencingWorkflow, error) {
	wfSVC := crossworkflow.DefaultSVC()
	if wfSVC == nil {
		return nil, nil
	}
	if toolID > 0 {
		return wfSVC.ListReferencingWorkflows(ctx, crossworkflow.ResourceRefMCPTool, toolID)
	}
	if serverID > 0 {
		byServer, err := wfSVC.ListReferencingWorkflows(ctx, crossworkflow.ResourceRefMCPServer, serverID)
		if err != nil {
			return nil, err
		}
		byParent, err := wfSVC.ListReferencingWorkflowsByParent(ctx, crossworkflow.ResourceRefMCPTool, serverID)
		if err != nil {
			return nil, err
		}
		seen := make(map[int64]bool, len(byServer)+len(byParent))
		merged := make([]*crossworkflow.ReferencingWorkflow, 0, len(byServer)+len(byParent))
		for _, item := range append(byServer, byParent...) {
			if seen[item.WorkflowID] {
				continue
			}
			seen[item.WorkflowID] = true
			merged = append(merged, item)
		}
		return merged, nil
	}
	return nil, nil
}

func (s *serviceImpl) MaskAuthSecret(srv *entity.Server) (hasSecret bool, headerKeys []string, bearerMasked string) {
	if srv == nil || strings.TrimSpace(srv.AuthSecretCiphertext) == "" {
		return false, nil, ""
	}
	sec, err := decryptAuthSecret(srv.AuthSecretCiphertext)
	if err != nil || sec == nil {
		return true, nil, "****"
	}
	switch srv.AuthType {
	case mcpclient.AuthTypeBearer:
		tok := strings.TrimSpace(sec.BearerToken)
		if tok == "" {
			return false, nil, ""
		}
		if len(tok) <= 8 {
			return true, nil, "****"
		}
		return true, nil, tok[:4] + "****" + tok[len(tok)-4:]
	case mcpclient.AuthTypeHeaders:
		if len(sec.Headers) == 0 {
			return false, nil, ""
		}
		keys := make([]string, 0, len(sec.Headers))
		for k := range sec.Headers {
			keys = append(keys, k)
		}
		return true, keys, ""
	default:
		return false, nil, ""
	}
}
