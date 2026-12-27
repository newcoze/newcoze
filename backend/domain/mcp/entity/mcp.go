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

package entity

import (
	"fmt"

	crossworkflow "github.com/newcoze/newcoze/backend/crossdomain/workflow"
	"github.com/newcoze/newcoze/backend/infra/mcpclient"
)

const (
	StatusEnabled  int16 = 1
	StatusDisabled int16 = 3

	DefaultIconURI = "default_icon/plugin_default_icon.png"
)

// AuthSecret is serialized as JSON and encrypted via secretbox in mcp_server.auth_secret_ciphertext.
type AuthSecret struct {
	BearerToken string            `json:"bearer_token,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
}

// Server represents a remote MCP server connection inside a workspace.
type Server struct {
	ID                   int64
	SpaceID              int64
	Name                 string
	Description          string
	IconURI              string
	Endpoint             string
	Transport            string // streamable_http | sse
	AuthType             string // none | bearer | headers
	AuthSecretCiphertext string
	PassthroughHeaders   []string
	TimeoutMs            int
	Status               int16 // 1: enabled, 3: disabled
	LastSyncedAt         int64
	LastSyncError        string
	CreatorID            int64
	CreatedAt            int64
	UpdatedAt            int64

	// Computed fields (not stored directly on mcp_server).
	ToolCount int64
}

func (s *Server) IsEnabled() bool {
	return s != nil && s.Status == StatusEnabled
}

// Tool represents a synchronized MCP tool belonging to an MCP Server.
type Tool struct {
	ID           int64
	ServerID     int64
	SpaceID      int64
	Name         string
	Description  string
	InputSchema  map[string]any
	OutputSchema map[string]any
	Enabled      bool
	CreatedAt    int64
	UpdatedAt    int64
}

// SyncResult summarizes the outcome of syncing tools/list from a remote MCP server.
type SyncResult struct {
	ServerInfo *mcpclient.ServerInfo
	Added      int
	Updated    int
	Removed    int
	Total      int
	Warnings   []string
	Tools      []*Tool
}

// TestResult summarizes a live connectivity + tools/list probe.
type TestResult struct {
	OK         bool
	LatencyMs  int64
	ServerInfo *mcpclient.ServerInfo
	ToolCount  int
	Tools      []mcpclient.ToolDefinition
	Error      string
}

// ResourceInUseError is returned when deleting an MCP server or removing a tool still referenced by workflows.
type ResourceInUseError struct {
	ResourceName         string
	ReferencingWorkflows []*crossworkflow.ReferencingWorkflow
}

func (e *ResourceInUseError) Error() string {
	return fmt.Sprintf("MCP 资源「%s」仍被 %d 个工作流引用，无法删除", e.ResourceName, len(e.ReferencingWorkflows))
}
