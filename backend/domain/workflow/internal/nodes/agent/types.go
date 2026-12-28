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

package agent

import (
	"context"
	"strings"

	einoschema "github.com/cloudwego/eino/schema"
)

const (
	DefaultMaxIterations = 10
	MaxAllowedIterations = 50
	DefaultTimeoutMs     = 120000
	MaxToolOutputBytes   = 32 * 1024

	PermissionAllowAll  = "allow_all"
	PermissionAllowList = "allow_list"
	PermissionDenyAll   = "deny_all"

	ApprovalNever         = "never"
	ApprovalSensitiveOnly = "sensitive_only"
	ApprovalAlways        = "always"

	OnMaxIterForceSummary = "force_summary"
	OnMaxIterFail         = "fail"

	TerminationCompleted     = "completed"
	TerminationMaxIterations = "max_iterations"
	TerminationTokenBudget   = "token_budget"
	TerminationTimeout       = "timeout"
	TerminationError         = "error"

	ToolCategorySkill     = "skill"
	ToolCategoryMCP       = "mcp"
	ToolCategoryKnowledge = "knowledge"
	ToolCategoryFileBox   = "filebox"

	ApprovalStatusNotRequired = "not_required"
	ApprovalStatusApproved    = "approved"
	ApprovalStatusRejected    = "rejected"
	ApprovalStatusPending     = "pending"
	ApprovalStatusDenied      = "permission_denied"
)

// RuntimeTool wraps any tool callable by the Agent Runtime (Skill loader, Knowledge search, MCP, Workflow, HTTP).
type RuntimeTool struct {
	Name            string
	Category        string // skill | mcp | workflow | knowledge | http
	Sensitive       bool   // true for run_skill_script, mutating HTTP, or user-flagged tools
	RequireApproval bool   // explicitly flagged by node config
	Info            *einoschema.ToolInfo
	Execute         func(ctx context.Context, arguments string) (string, error)
}

// SkillCatalogEntry carries ONLY Level-1 metadata (name & description) for initial progressive disclosure.
type SkillCatalogEntry struct {
	SkillID      int64  `json:"skill_id,string"`
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Version      string `json:"version"`
	AllowScripts bool   `json:"allow_scripts"`
	HasScripts   bool   `json:"has_scripts"`
	FileCount    int    `json:"file_count"`
}

// KnowledgeCatalogEntry describes a bound knowledge base the Agent may choose to search.
type KnowledgeCatalogEntry struct {
	KnowledgeID int64  `json:"knowledge_id,string"`
	Version     string `json:"version,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// FileBoxCatalogEntry describes a bound read-only workspace file library available to the Agent.
type FileBoxCatalogEntry struct {
	BoxID       int64  `json:"box_id,string"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SubPath     string `json:"sub_path,omitempty"`
	FileCount   int    `json:"file_count"`
}

// TokenStats tracks cumulative token usage inside an Agent execution.
type TokenStats struct {
	PromptTokens     int64 `json:"prompt_tokens"`
	CompletionTokens int64 `json:"completion_tokens"`
	TotalTokens      int64 `json:"total_tokens"`
}

// LoadedSkillTrace tracks which skills and files were progressively loaded during execution.
type LoadedSkillTrace struct {
	SkillID     int64    `json:"skill_id,string"`
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	LoadedFiles []string `json:"loaded_files"`
}

// AgentToolCallTrace captures complete audit data for one tool invocation.
type AgentToolCallTrace struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Category       string `json:"category"`
	Arguments      string `json:"arguments"`
	ApprovalStatus string `json:"approval_status"`
	ApprovalNote   string `json:"approval_note,omitempty"`
	Result         string `json:"result,omitempty"`
	Error          string `json:"error,omitempty"`
	DurationMs     int64  `json:"duration_ms"`
}

// AgentTraceStep captures a single model reasoning turn and its tool executions.
type AgentTraceStep struct {
	Step       int                  `json:"step"`
	Thought    string               `json:"thought,omitempty"`
	Reasoning  string               `json:"reasoning,omitempty"`
	ToolCalls  []AgentToolCallTrace `json:"tool_calls,omitempty"`
	Tokens     TokenStats           `json:"tokens"`
	DurationMs int64                `json:"duration_ms"`
}

// AgentTrace is persisted in node_execution.extra["agent_trace"] for debugging and auditing.
type AgentTrace struct {
	Iterations        int                `json:"iterations"`
	MaxIterations     int                `json:"max_iterations"`
	TerminationReason string             `json:"termination_reason"`
	TotalTokens       TokenStats         `json:"total_tokens"`
	LoadedSkills      []LoadedSkillTrace `json:"loaded_skills,omitempty"`
	Steps             []AgentTraceStep   `json:"steps"`
	TotalDurationMs   int64              `json:"total_duration_ms"`
}

// ApprovalInterruptPayload is sent in InterruptEvent.InterruptData when a sensitive tool needs user approval.
type ApprovalInterruptPayload struct {
	ToolCallID   string   `json:"tool_call_id"`
	ToolName     string   `json:"tool_name"`
	ToolCategory string   `json:"tool_category"`
	Arguments    string   `json:"arguments"`
	Reason       string   `json:"reason"`
	Step         int      `json:"step"`
	Options      []string `json:"options"`
}

// ApprovalDecision is parsed from ResumeData when resuming an AgentApproval interrupt.
type ApprovalDecision struct {
	Decision          string `json:"decision"`                     // approve | reject
	Comment           string `json:"comment,omitempty"`            // optional reviewer message
	ModifiedArguments string `json:"modified_arguments,omitempty"` // optional JSON override
}

func (d ApprovalDecision) IsApproved() bool {
	v := strings.ToLower(strings.TrimSpace(d.Decision))
	switch v {
	case "approve", "approved", "allow", "yes", "true", "批准", "同意", "确认", "通过", "允许":
		return true
	default:
		return false
	}
}

// CheckpointMessage is a JSON-serializable mirror of schema.Message for gob-safe checkpoint storage.
type CheckpointMessage struct {
	Role             string                `json:"role"`
	Content          string                `json:"content"`
	ReasoningContent string                `json:"reasoning_content,omitempty"`
	ToolCallID       string                `json:"tool_call_id,omitempty"`
	ToolName         string                `json:"tool_name,omitempty"`
	ToolCalls        []einoschema.ToolCall `json:"tool_calls,omitempty"`
}

// RuntimeCheckpoint captures the exact suspended Agent Runtime state across an approval interrupt.
type RuntimeCheckpoint struct {
	Messages         []CheckpointMessage         `json:"messages"`
	Iteration        int                         `json:"iteration"`
	TotalTokens      TokenStats                  `json:"total_tokens"`
	LoadedSkills     map[string]LoadedSkillTrace `json:"loaded_skills,omitempty"`
	Steps            []AgentTraceStep            `json:"steps"`
	PendingToolCalls []einoschema.ToolCall       `json:"pending_tool_calls"`
	PendingToolIndex int                         `json:"pending_tool_index"`
	PendingStepIndex int                         `json:"pending_step_index"`
	StartedAtMs      int64                       `json:"started_at_ms"`
}

func truncateText(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	return s[:maxBytes] + "\n...[truncated]"
}
