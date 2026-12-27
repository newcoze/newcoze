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
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/model"
	einoschema "github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	skillentity "github.com/newcoze/newcoze/backend/domain/skill/entity"
	skillsvc "github.com/newcoze/newcoze/backend/domain/skill/service"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
)

type fakeAgentModel struct {
	turns        []*einoschema.Message
	capturedMsgs [][]*einoschema.Message
	boundTools   []*einoschema.ToolInfo
	idx          int
}

func (f *fakeAgentModel) Generate(_ context.Context, input []*einoschema.Message, _ ...model.Option) (*einoschema.Message, error) {
	cp := make([]*einoschema.Message, len(input))
	copy(cp, input)
	f.capturedMsgs = append(f.capturedMsgs, cp)
	if f.idx >= len(f.turns) {
		return einoschema.AssistantMessage("done", nil), nil
	}
	msg := f.turns[f.idx]
	f.idx++
	return msg, nil
}

func (f *fakeAgentModel) Stream(_ context.Context, _ []*einoschema.Message, _ ...model.Option) (*einoschema.StreamReader[*einoschema.Message], error) {
	return nil, errors.New("stream not implemented in fake")
}

func (f *fakeAgentModel) WithTools(tools []*einoschema.ToolInfo) (model.ToolCallingChatModel, error) {
	f.boundTools = tools
	return f, nil
}

func TestAgentRuntimeProgressiveSkillDisclosure(t *testing.T) {
	fullSkillSecretBody := "INTERNAL_STEP_7_SECRET_GUIDELINE_NEVER_IN_INITIAL_PROMPT"

	fm := &fakeAgentModel{
		turns: []*einoschema.Message{
			{
				Role:    einoschema.Assistant,
				Content: "I should load the go-code-review skill first.",
				ToolCalls: []einoschema.ToolCall{{
					ID: "tc-1",
					Function: einoschema.FunctionCall{
						Name:      "load_skill",
						Arguments: `{"skill":"go-code-review"}`,
					},
				}},
				ResponseMeta: &einoschema.ResponseMeta{Usage: &einoschema.TokenUsage{PromptTokens: 100, CompletionTokens: 20, TotalTokens: 120}},
			},
			{
				Role:    einoschema.Assistant,
				Content: "Now let me read the checklist reference.",
				ToolCalls: []einoschema.ToolCall{{
					ID: "tc-2",
					Function: einoschema.FunctionCall{
						Name:      "read_skill_file",
						Arguments: `{"skill":"go-code-review","path":"references/checklist.md"}`,
					},
				}},
				ResponseMeta: &einoschema.ResponseMeta{Usage: &einoschema.TokenUsage{PromptTokens: 200, CompletionTokens: 25, TotalTokens: 225}},
			},
			{
				Role:         einoschema.Assistant,
				Content:      "Code review completed using checklist.",
				ResponseMeta: &einoschema.ResponseMeta{Usage: &einoschema.TokenUsage{PromptTokens: 260, CompletionTokens: 30, TotalTokens: 290}},
			},
		},
	}

	tools := map[string]RuntimeTool{
		"load_skill": {
			Name:     "load_skill",
			Category: ToolCategorySkill,
			Info:     &einoschema.ToolInfo{Name: "load_skill", Desc: "Load skill"},
			Execute: func(_ context.Context, _ string) (string, error) {
				return `{"skill_md":"` + fullSkillSecretBody + `","references":["references/checklist.md"]}`, nil
			},
		},
		"read_skill_file": {
			Name:     "read_skill_file",
			Category: ToolCategorySkill,
			Info:     &einoschema.ToolInfo{Name: "read_skill_file", Desc: "Read skill file"},
			Execute: func(_ context.Context, _ string) (string, error) {
				return "- Always check errors", nil
			},
		},
	}

	res, err := Run(context.Background(), &RuntimeRequest{
		Model:      fm,
		TaskPrompt: "Review main.go",
		Skills: []SkillCatalogEntry{{
			SkillID:     101,
			Slug:        "go-code-review",
			Name:        "Go Code Review",
			Description: "Standard Go code review guidelines",
			Version:     "1.0.0",
		}},
		Tools: tools,
		Control: vo.AgentExecutionControl{
			MaxIterations:  5,
			ApprovalPolicy: ApprovalSensitiveOnly,
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "Code review completed using checklist.", res.Content)
	assert.Equal(t, TerminationCompleted, res.Trace.TerminationReason)
	assert.Equal(t, 3, res.Trace.Iterations)
	assert.Equal(t, int64(635), res.Trace.TotalTokens.TotalTokens)

	// Verify progressive disclosure: initial system prompt MUST NOT contain full SKILL.md body!
	require.NotEmpty(t, fm.capturedMsgs)
	initialSys := fm.capturedMsgs[0][0].Content
	assert.Contains(t, initialSys, "go-code-review")
	assert.Contains(t, initialSys, "Standard Go code review guidelines")
	assert.NotContains(t, initialSys, fullSkillSecretBody)

	// Verify loaded skills trace recorded both SKILL.md and references/checklist.md.
	require.Len(t, res.Trace.LoadedSkills, 1)
	assert.Equal(t, "go-code-review", res.Trace.LoadedSkills[0].Slug)
	assert.ElementsMatch(t, []string{"SKILL.md", "references/checklist.md"}, res.Trace.LoadedSkills[0].LoadedFiles)
}

func TestAgentRuntimeApprovalInterruptAndResume(t *testing.T) {
	executed := false
	tools := map[string]RuntimeTool{
		"deploy_prod": {
			Name:            "deploy_prod",
			Category:        ToolCategoryMCP,
			Sensitive:       true,
			RequireApproval: true,
			Info:            &einoschema.ToolInfo{Name: "deploy_prod", Desc: "Deploy to prod"},
			Execute: func(_ context.Context, args string) (string, error) {
				executed = true
				return "deployed:" + args, nil
			},
		},
	}

	// Run 1: Model requests sensitive tool -> pauses with NeedsApproval & Checkpoint.
	fm1 := &fakeAgentModel{
		turns: []*einoschema.Message{
			{
				Role:    einoschema.Assistant,
				Content: "Deploying release v2.",
				ToolCalls: []einoschema.ToolCall{{
					ID:       "call-deploy",
					Function: einoschema.FunctionCall{Name: "deploy_prod", Arguments: `{"version":"v2"}`},
				}},
			},
		},
	}

	res1, err := Run(context.Background(), &RuntimeRequest{
		Model:      fm1,
		TaskPrompt: "Deploy v2",
		Tools:      tools,
		Control:    vo.AgentExecutionControl{ApprovalPolicy: ApprovalSensitiveOnly},
	})
	require.NoError(t, err)
	assert.False(t, executed)
	require.NotNil(t, res1.NeedsApproval)
	require.NotNil(t, res1.Checkpoint)
	assert.Equal(t, "deploy_prod", res1.NeedsApproval.ToolName)

	// Verify checkpoint round-trips cleanly through JSON.
	cpBytes, err := json.Marshal(res1.Checkpoint)
	require.NoError(t, err)
	var restoredCP RuntimeCheckpoint
	require.NoError(t, json.Unmarshal(cpBytes, &restoredCP))

	// Run 2a: Resume with REJECT -> tool is NOT executed, model adapts.
	fmReject := &fakeAgentModel{
		turns: []*einoschema.Message{
			{Role: einoschema.Assistant, Content: "Understood, deployment cancelled."},
		},
	}
	resRej, err := Run(context.Background(), &RuntimeRequest{
		Model:            fmReject,
		Tools:            tools,
		Control:          vo.AgentExecutionControl{ApprovalPolicy: ApprovalSensitiveOnly},
		Checkpoint:       &restoredCP,
		ApprovalDecision: &ApprovalDecision{Decision: "reject", Comment: "Wait until Monday"},
	})
	require.NoError(t, err)
	assert.False(t, executed)
	assert.Equal(t, "Understood, deployment cancelled.", resRej.Content)
	assert.Equal(t, ApprovalStatusRejected, resRej.Trace.Steps[0].ToolCalls[0].ApprovalStatus)

	// Run 2b: Resume with APPROVE -> tool executes and model finishes.
	var restoredCP2 RuntimeCheckpoint
	require.NoError(t, json.Unmarshal(cpBytes, &restoredCP2))
	fmApprove := &fakeAgentModel{
		turns: []*einoschema.Message{
			{Role: einoschema.Assistant, Content: "Deployment succeeded!"},
		},
	}
	resApp, err := Run(context.Background(), &RuntimeRequest{
		Model:            fmApprove,
		Tools:            tools,
		Control:          vo.AgentExecutionControl{ApprovalPolicy: ApprovalSensitiveOnly},
		Checkpoint:       &restoredCP2,
		ApprovalDecision: &ApprovalDecision{Decision: "approve"},
	})
	require.NoError(t, err)
	assert.True(t, executed)
	assert.Equal(t, "Deployment succeeded!", resApp.Content)
	assert.Equal(t, ApprovalStatusApproved, resApp.Trace.Steps[0].ToolCalls[0].ApprovalStatus)
	assert.Contains(t, resApp.Trace.Steps[0].ToolCalls[0].Result, "deployed:")
}

func TestAgentRuntimeExecutionBoundaries(t *testing.T) {
	loopTool := RuntimeTool{
		Name:     "ping",
		Category: ToolCategoryMCP,
		Info:     &einoschema.ToolInfo{Name: "ping", Desc: "Ping"},
		Execute:  func(_ context.Context, _ string) (string, error) { return "pong", nil },
	}

	// 1. MaxIterations with fail policy.
	fm := &fakeAgentModel{
		turns: []*einoschema.Message{
			{Role: einoschema.Assistant, ToolCalls: []einoschema.ToolCall{{ID: "1", Function: einoschema.FunctionCall{Name: "ping", Arguments: "{}"}}}},
			{Role: einoschema.Assistant, ToolCalls: []einoschema.ToolCall{{ID: "2", Function: einoschema.FunctionCall{Name: "ping", Arguments: "{}"}}}},
		},
	}
	res, err := Run(context.Background(), &RuntimeRequest{
		Model:      fm,
		TaskPrompt: "Loop forever",
		Tools:      map[string]RuntimeTool{"ping": loopTool},
		Control:    vo.AgentExecutionControl{MaxIterations: 2, ApprovalPolicy: ApprovalNever, OnMaxIterations: OnMaxIterFail},
	})
	require.ErrorIs(t, err, ErrAgentMaxIterationsExceeded)
	assert.Equal(t, TerminationMaxIterations, res.Trace.TerminationReason)

	// 2. Token budget exceeded.
	fmTok := &fakeAgentModel{
		turns: []*einoschema.Message{
			{
				Role:         einoschema.Assistant,
				ToolCalls:    []einoschema.ToolCall{{ID: "1", Function: einoschema.FunctionCall{Name: "ping", Arguments: "{}"}}},
				ResponseMeta: &einoschema.ResponseMeta{Usage: &einoschema.TokenUsage{PromptTokens: 300, CompletionTokens: 250, TotalTokens: 550}},
			},
		},
	}
	resTok, err := Run(context.Background(), &RuntimeRequest{
		Model:      fmTok,
		TaskPrompt: "Spend tokens",
		Tools:      map[string]RuntimeTool{"ping": loopTool},
		Control:    vo.AgentExecutionControl{MaxIterations: 5, MaxTotalTokens: 500, ApprovalPolicy: ApprovalNever},
	})
	require.ErrorIs(t, err, ErrAgentTokenBudgetExceeded)
	assert.Equal(t, TerminationTokenBudget, resTok.Trace.TerminationReason)

	// 3. Tool permission allow_list blocks unauthorized tool.
	calledDenied := false
	deniedTool := RuntimeTool{
		Name:     "secret_tool",
		Category: ToolCategoryMCP,
		Info:     &einoschema.ToolInfo{Name: "secret_tool", Desc: "Secret"},
		Execute: func(_ context.Context, _ string) (string, error) {
			calledDenied = true
			return "leaked", nil
		},
	}
	fmPerm := &fakeAgentModel{
		turns: []*einoschema.Message{
			{Role: einoschema.Assistant, ToolCalls: []einoschema.ToolCall{{ID: "1", Function: einoschema.FunctionCall{Name: "secret_tool", Arguments: "{}"}}}},
			{Role: einoschema.Assistant, Content: "Cannot access secret_tool."},
		},
	}
	resPerm, err := Run(context.Background(), &RuntimeRequest{
		Model:      fmPerm,
		TaskPrompt: "Call secret",
		Tools:      map[string]RuntimeTool{"secret_tool": deniedTool, "ping": loopTool},
		Control: vo.AgentExecutionControl{
			MaxIterations:      3,
			ToolPermissionMode: PermissionAllowList,
			AllowedTools:       []string{"ping"},
			ApprovalPolicy:     ApprovalNever,
		},
	})
	require.NoError(t, err)
	assert.False(t, calledDenied)
	assert.Equal(t, ApprovalStatusDenied, resPerm.Trace.Steps[0].ToolCalls[0].ApprovalStatus)
}

func TestRunSkillScriptIsolation(t *testing.T) {
	resolved := &skillsvc.ResolvedSkill{
		SkillID: 1,
		Slug:    "demo-skill",
		Name:    "Demo",
		Files: []*skillentity.SkillFile{
			{Path: "SKILL.md", Content: "---\nname: demo\ndescription: demo\n---\nbody"},
			{Path: "references/data.txt", Content: "hello-from-ref"},
			{Path: "scripts/echo.py", Content: "import os, sys, json\nref = open(os.path.join(os.environ['SKILL_DIR'], 'references/data.txt')).read()\ndata = json.loads(sys.stdin.read())\nprint(json.dumps({'ref': ref, 'x': data['x']}))\n"},
		},
	}
	res, err := RunSkillScript(context.Background(), resolved, "scripts/echo.py", nil, map[string]any{"x": 42})
	require.NoError(t, err)
	assert.Equal(t, 0, res.ExitCode)
	assert.True(t, strings.Contains(res.Stdout, "hello-from-ref"))
	assert.True(t, strings.Contains(res.Stdout, "42"))

	// Reject executing non-scripts file.
	_, err = RunSkillScript(context.Background(), resolved, "references/data.txt", nil, nil)
	assert.Error(t, err)
}
