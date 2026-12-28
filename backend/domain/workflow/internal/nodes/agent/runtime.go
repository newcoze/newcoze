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
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/model"
	einoschema "github.com/cloudwego/eino/schema"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
)

var (
	ErrAgentMaxIterationsExceeded = errors.New("agent reached maximum iterations")
	ErrAgentTokenBudgetExceeded   = errors.New("agent exceeded maximum token budget")
	ErrAgentTimeout               = errors.New("agent execution timed out")
)

type RuntimeRequest struct {
	Model              model.ToolCallingChatModel
	CallModel          func(ctx context.Context, m model.ToolCallingChatModel, msgs []*einoschema.Message) (*einoschema.Message, error)
	SystemPrompt       string
	TaskPrompt         string
	ChatHistory        []*einoschema.Message
	OutputFormat       string // text | markdown | json
	OutputJSONSchema   string
	Skills             []SkillCatalogEntry
	Knowledge          []KnowledgeCatalogEntry
	FileBoxes          []FileBoxCatalogEntry
	Tools              map[string]RuntimeTool
	Control            vo.AgentExecutionControl
	Checkpoint         *RuntimeCheckpoint
	ApprovalDecision   *ApprovalDecision
	OnLoadedSkillTrack func(slug string, filePath string) // optional external tracker
}

type RuntimeResult struct {
	Content       string
	Reasoning     string
	Trace         *AgentTrace
	NeedsApproval *ApprovalInterruptPayload
	Checkpoint    *RuntimeCheckpoint
}

func normalizeControl(c vo.AgentExecutionControl) vo.AgentExecutionControl {
	if c.MaxIterations <= 0 {
		c.MaxIterations = DefaultMaxIterations
	}
	if c.MaxIterations > MaxAllowedIterations {
		c.MaxIterations = MaxAllowedIterations
	}
	if c.TimeoutMs <= 0 {
		c.TimeoutMs = DefaultTimeoutMs
	}
	if c.ToolPermissionMode == "" {
		c.ToolPermissionMode = PermissionAllowAll
	}
	if c.ApprovalPolicy == "" {
		c.ApprovalPolicy = ApprovalSensitiveOnly
	}
	if c.OnMaxIterations == "" {
		c.OnMaxIterations = OnMaxIterForceSummary
	}
	return c
}

// BuildSystemPrompt dynamically constructs the Agent Runtime system prompt with progressive skill & knowledge catalogs.
// Crucially, only Level-1 Skill metadata (slug, name, description, version) is included here — never full SKILL.md bodies.
func BuildSystemPrompt(req *RuntimeRequest) string {
	var b strings.Builder
	b.WriteString("You are an autonomous AI Agent executing a task inside a workflow.\n")
	b.WriteString("Plan your approach carefully, use the available skills, tools, and knowledge bases only as needed, and return an accurate, complete final answer.\n")

	if sp := strings.TrimSpace(req.SystemPrompt); sp != "" {
		b.WriteString("\n## Role & Instructions\n")
		b.WriteString(sp)
		b.WriteString("\n")
	}

	if len(req.Skills) > 0 {
		b.WriteString("\n## Available Skills (Progressive Disclosure)\n")
		b.WriteString("The following Skills provide domain knowledge, standards, and workflows. Only their names and descriptions are loaded initially.\n")
		b.WriteString("When a task matches a Skill, call `load_skill` with its `skill` slug or ID to load its full SKILL.md instructions. Then, if instructed, use `read_skill_file` (and `run_skill_script` when enabled) on demand.\n")
		for _, sk := range req.Skills {
			ver := sk.Version
			if ver == "" {
				ver = "latest"
			}
			b.WriteString(fmt.Sprintf("- **%s** (`slug`: `%s`, `id`: `%d`, `version`: `%s`): %s\n", sk.Name, sk.Slug, sk.SkillID, ver, sk.Description))
		}
	}

	if len(req.Knowledge) > 0 {
		b.WriteString("\n## Available Knowledge Bases\n")
		b.WriteString("You may autonomously decide whether to search these knowledge bases using `search_knowledge`:\n")
		for _, kb := range req.Knowledge {
			desc := kb.Description
			if desc == "" {
				desc = "Workspace knowledge base"
			}
			b.WriteString(fmt.Sprintf("- **%s** (`knowledge_id`: `%d`): %s\n", kb.Name, kb.KnowledgeID, desc))
		}
	}

	if len(req.FileBoxes) > 0 {
		b.WriteString("\n## Available Workspace File Libraries (Strictly Read-Only)\n")
		b.WriteString("The following read-only file libraries are bound to this task. Use `list_workspace_files` to browse files and `read_workspace_file` to read text files. When executing Skill scripts via `run_skill_script`, these libraries are mounted read-only under `/workspace/<slug>` (and scripts may write outputs to `/out`). Never attempt to modify `/workspace`.\n")
		for _, fb := range req.FileBoxes {
			desc := fb.Description
			if desc == "" {
				desc = "Workspace read-only file library"
			}
			subNote := ""
			if fb.SubPath != "" {
				subNote = fmt.Sprintf(", scoped to `%s`", fb.SubPath)
			}
			b.WriteString(fmt.Sprintf("- **%s** (`slug`: `%s`, `mount`: `/workspace/%s`, `files`: %d%s): %s\n",
				fb.Name, fb.Slug, fb.Slug, fb.FileCount, subNote, desc))
		}
	}

	switch strings.ToLower(strings.TrimSpace(req.OutputFormat)) {
	case "json":
		b.WriteString("\n## Output Format\nStrictly reply in valid JSON without markdown code fences or extra commentary.\n")
		if req.OutputJSONSchema != "" {
			b.WriteString("Target JSON Schema:\n")
			b.WriteString(req.OutputJSONSchema)
			b.WriteString("\n")
		}
	case "markdown":
		b.WriteString("\n## Output Format\nFormat your final response cleanly in Markdown.\n")
	}
	return b.String()
}

// Run executes the multi-turn Agent Runtime loop with full boundary controls, progressive disclosure,
// approval interrupts/resumes, and structured trace capture.
func Run(ctx context.Context, req *RuntimeRequest) (*RuntimeResult, error) {
	if req == nil || req.Model == nil {
		return nil, fmt.Errorf("agent runtime requires a chat model")
	}
	ctrl := normalizeControl(req.Control)

	runCtx := ctx
	var cancel context.CancelFunc
	if ctrl.TimeoutMs > 0 {
		runCtx, cancel = context.WithTimeout(ctx, time.Duration(ctrl.TimeoutMs)*time.Millisecond)
		defer cancel()
	}

	callModel := req.CallModel
	if callModel == nil {
		callModel = func(c context.Context, m model.ToolCallingChatModel, msgs []*einoschema.Message) (*einoschema.Message, error) {
			return m.Generate(c, msgs)
		}
	}

	// Prepare tool infos for model binding (sorted deterministically by tool name).
	toolNames := make([]string, 0, len(req.Tools))
	for name := range req.Tools {
		toolNames = append(toolNames, name)
	}
	sort.Strings(toolNames)

	toolInfos := make([]*einoschema.ToolInfo, 0, len(toolNames))
	for _, name := range toolNames {
		if req.Tools[name].Info != nil {
			toolInfos = append(toolInfos, req.Tools[name].Info)
		}
	}

	boundModel := req.Model
	if len(toolInfos) > 0 && ctrl.ToolPermissionMode != PermissionDenyAll {
		var err error
		boundModel, err = req.Model.WithTools(toolInfos)
		if err != nil {
			return nil, fmt.Errorf("failed to bind tools to agent model: %w", err)
		}
	}

	allowedSet := make(map[string]bool, len(ctrl.AllowedTools))
	for _, t := range ctrl.AllowedTools {
		allowedSet[strings.TrimSpace(t)] = true
	}
	approvalToolSet := make(map[string]bool, len(ctrl.ApprovalTools))
	for _, t := range ctrl.ApprovalTools {
		approvalToolSet[strings.TrimSpace(t)] = true
	}

	// Initialize or restore execution state.
	var (
		messages      []*einoschema.Message
		iteration     int
		totalTokens   TokenStats
		loadedSkills  = make(map[string]LoadedSkillTrace)
		steps         []AgentTraceStep
		startedAtMs   = time.Now().UnixMilli()
		lastReasoning string
	)

	// Index skills by slug/id for loaded_skills trace recording.
	skillByKey := make(map[string]SkillCatalogEntry, len(req.Skills)*2)
	for _, sk := range req.Skills {
		skillByKey[sk.Slug] = sk
		skillByKey[fmt.Sprintf("%d", sk.SkillID)] = sk
	}

	trackSkillToolCall := func(toolName, argsJSON string) {
		if toolName != "load_skill" && toolName != "read_skill_file" && toolName != "run_skill_script" {
			return
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(argsJSON), &parsed); err != nil {
			return
		}
		key, _ := parsed["skill"].(string)
		if key == "" {
			key, _ = parsed["skill_id"].(string)
		}
		sk, ok := skillByKey[strings.TrimSpace(key)]
		if !ok {
			return
		}
		tr, exists := loadedSkills[sk.Slug]
		if !exists {
			tr = LoadedSkillTrace{
				SkillID: sk.SkillID,
				Slug:    sk.Slug,
				Name:    sk.Name,
				Version: sk.Version,
			}
		}
		filePath := "SKILL.md"
		if toolName != "load_skill" {
			if p, _ := parsed["path"].(string); p != "" {
				filePath = p
			}
		}
		found := false
		for _, f := range tr.LoadedFiles {
			if f == filePath {
				found = true
				break
			}
		}
		if !found {
			tr.LoadedFiles = append(tr.LoadedFiles, filePath)
		}
		loadedSkills[sk.Slug] = tr
		if req.OnLoadedSkillTrack != nil {
			req.OnLoadedSkillTrack(sk.Slug, filePath)
		}
	}

	buildTrace := func(termReason string) *AgentTrace {
		ls := make([]LoadedSkillTrace, 0, len(loadedSkills))
		for _, v := range loadedSkills {
			ls = append(ls, v)
		}
		sort.Slice(ls, func(i, j int) bool { return ls[i].Slug < ls[j].Slug })
		return &AgentTrace{
			Iterations:        iteration,
			MaxIterations:     ctrl.MaxIterations,
			TerminationReason: termReason,
			TotalTokens:       totalTokens,
			LoadedSkills:      ls,
			Steps:             steps,
			TotalDurationMs:   time.Now().UnixMilli() - startedAtMs,
		}
	}

	isToolPermitted := func(toolName string) bool {
		// Built-in progressive skill reading, read-only workspace file browsing, and knowledge search are always permitted if registered.
		if toolName == "load_skill" || toolName == "read_skill_file" || toolName == "search_knowledge" ||
			toolName == "list_workspace_files" || toolName == "read_workspace_file" {
			_, ok := req.Tools[toolName]
			return ok
		}
		switch ctrl.ToolPermissionMode {
		case PermissionDenyAll:
			return false
		case PermissionAllowList:
			return allowedSet[toolName]
		default:
			_, ok := req.Tools[toolName]
			return ok
		}
	}

	needsApprovalFor := func(rt RuntimeTool) (bool, string) {
		// Progressive skill reading, read-only workspace file browsing, and knowledge search are read-only operations.
		if rt.Name == "load_skill" || rt.Name == "read_skill_file" || rt.Name == "search_knowledge" ||
			rt.Name == "list_workspace_files" || rt.Name == "read_workspace_file" {
			if approvalToolSet[rt.Name] {
				return true, "Explicitly configured to require approval"
			}
			return false, ""
		}
		switch ctrl.ApprovalPolicy {
		case ApprovalNever:
			if rt.RequireApproval || approvalToolSet[rt.Name] {
				return true, "Tool explicitly requires approval"
			}
			return false, ""
		case ApprovalAlways:
			return true, "Agent approval policy requires approval for all tool calls"
		default: // sensitive_only
			if rt.RequireApproval || rt.Sensitive || approvalToolSet[rt.Name] {
				return true, "Sensitive operation requires approval before execution"
			}
			return false, ""
		}
	}

	// Execute a slice of tool calls starting at startIdx, supporting approval suspend & resume.
	executeToolCalls := func(
		toolCalls []einoschema.ToolCall,
		startIdx int,
		stepIdx int,
		resumedDecision *ApprovalDecision,
	) (*ApprovalInterruptPayload, *RuntimeCheckpoint) {
		for i := startIdx; i < len(toolCalls); i++ {
			tc := toolCalls[i]
			tName := tc.Function.Name
			tArgs := tc.Function.Arguments

			rt, exists := req.Tools[tName]
			cat := "unknown"
			if exists {
				cat = rt.Category
			}

			// 1. Permission boundary enforcement.
			if !exists || !isToolPermitted(tName) {
				errMsg := fmt.Sprintf("Tool %q is not permitted by the workflow's Agent permission policy.", tName)
				steps[stepIdx].ToolCalls = append(steps[stepIdx].ToolCalls, AgentToolCallTrace{
					ID:             tc.ID,
					Name:           tName,
					Category:       cat,
					Arguments:      tArgs,
					ApprovalStatus: ApprovalStatusDenied,
					Error:          errMsg,
				})
				messages = append(messages, einoschema.ToolMessage(errMsg, tc.ID, einoschema.WithToolName(tName)))
				continue
			}

			// 2. Approval check (unless this exact tool call is being resumed with a decision).
			approvalStatus := ApprovalStatusNotRequired
			approvalNote := ""
			if resumedDecision != nil && i == startIdx {
				approvalNote = resumedDecision.Comment
				if !resumedDecision.IsApproved() {
					approvalStatus = ApprovalStatusRejected
					rejMsg := "Tool execution was rejected by human reviewer."
					if strings.TrimSpace(resumedDecision.Comment) != "" {
						rejMsg += " Reviewer comment: " + strings.TrimSpace(resumedDecision.Comment)
					}
					steps[stepIdx].ToolCalls = append(steps[stepIdx].ToolCalls, AgentToolCallTrace{
						ID:             tc.ID,
						Name:           tName,
						Category:       cat,
						Arguments:      tArgs,
						ApprovalStatus: approvalStatus,
						ApprovalNote:   approvalNote,
						Error:          rejMsg,
					})
					messages = append(messages, einoschema.ToolMessage(rejMsg, tc.ID, einoschema.WithToolName(tName)))
					continue
				}
				approvalStatus = ApprovalStatusApproved
				if strings.TrimSpace(resumedDecision.ModifiedArguments) != "" {
					tArgs = strings.TrimSpace(resumedDecision.ModifiedArguments)
				}
			} else if reqAppr, reason := needsApprovalFor(rt); reqAppr {
				payload := &ApprovalInterruptPayload{
					ToolCallID:   tc.ID,
					ToolName:     tName,
					ToolCategory: cat,
					Arguments:    tArgs,
					Reason:       reason,
					Step:         steps[stepIdx].Step,
					Options:      []string{"approve", "reject"},
				}
				cp := &RuntimeCheckpoint{
					Messages:         encodeCheckpointMessages(messages),
					Iteration:        iteration,
					TotalTokens:      totalTokens,
					LoadedSkills:     loadedSkills,
					Steps:            steps,
					PendingToolCalls: toolCalls,
					PendingToolIndex: i,
					PendingStepIndex: stepIdx,
					StartedAtMs:      startedAtMs,
				}
				return payload, cp
			}

			// 3. Execute tool within remaining deadline.
			tStart := time.Now()
			outStr, execErr := rt.Execute(runCtx, tArgs)
			tDur := time.Since(tStart).Milliseconds()

			tr := AgentToolCallTrace{
				ID:             tc.ID,
				Name:           tName,
				Category:       cat,
				Arguments:      tArgs,
				ApprovalStatus: approvalStatus,
				ApprovalNote:   approvalNote,
				DurationMs:     tDur,
			}
			if execErr != nil {
				tr.Error = execErr.Error()
				errPayload := fmt.Sprintf("Tool %q execution error: %s", tName, execErr.Error())
				messages = append(messages, einoschema.ToolMessage(errPayload, tc.ID, einoschema.WithToolName(tName)))
			} else {
				capped := truncateText(outStr, MaxToolOutputBytes)
				tr.Result = capped
				trackSkillToolCall(tName, tArgs)
				messages = append(messages, einoschema.ToolMessage(capped, tc.ID, einoschema.WithToolName(tName)))
			}
			steps[stepIdx].ToolCalls = append(steps[stepIdx].ToolCalls, tr)
		}
		return nil, nil
	}

	// Restore checkpoint if resuming from an approval interrupt, else start fresh.
	if req.Checkpoint != nil {
		cp := req.Checkpoint
		messages = decodeCheckpointMessages(cp.Messages)
		iteration = cp.Iteration
		totalTokens = cp.TotalTokens
		if cp.LoadedSkills != nil {
			loadedSkills = cp.LoadedSkills
		}
		steps = cp.Steps
		if cp.StartedAtMs > 0 {
			startedAtMs = cp.StartedAtMs
		}
		if len(cp.PendingToolCalls) > 0 && cp.PendingToolIndex < len(cp.PendingToolCalls) {
			if payload, nextCP := executeToolCalls(cp.PendingToolCalls, cp.PendingToolIndex, cp.PendingStepIndex, req.ApprovalDecision); payload != nil {
				return &RuntimeResult{
					Trace:         buildTrace("interrupted_for_approval"),
					NeedsApproval: payload,
					Checkpoint:    nextCP,
				}, nil
			}
			iteration++
		}
	} else {
		messages = append(messages, einoschema.SystemMessage(BuildSystemPrompt(req)))
		if len(req.ChatHistory) > 0 {
			messages = append(messages, req.ChatHistory...)
		}
		messages = append(messages, einoschema.UserMessage(req.TaskPrompt))
	}

	// Main multi-turn reasoning & action loop.
	for iteration < ctrl.MaxIterations {
		if err := runCtx.Err(); err != nil {
			term := TerminationError
			if errors.Is(err, context.DeadlineExceeded) {
				term = TerminationTimeout
				err = fmt.Errorf("%w (%dms)", ErrAgentTimeout, ctrl.TimeoutMs)
			}
			return &RuntimeResult{Trace: buildTrace(term)}, err
		}
		if ctrl.MaxTotalTokens > 0 && totalTokens.TotalTokens >= ctrl.MaxTotalTokens {
			return &RuntimeResult{Trace: buildTrace(TerminationTokenBudget)},
				fmt.Errorf("%w (used=%d, limit=%d)", ErrAgentTokenBudgetExceeded, totalTokens.TotalTokens, ctrl.MaxTotalTokens)
		}

		stepStart := time.Now()
		respMsg, err := callModel(runCtx, boundModel, messages)
		stepDur := time.Since(stepStart).Milliseconds()
		if err != nil {
			term := TerminationError
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(runCtx.Err(), context.DeadlineExceeded) {
				term = TerminationTimeout
				err = fmt.Errorf("%w: %v", ErrAgentTimeout, err)
			}
			return &RuntimeResult{Trace: buildTrace(term)}, err
		}
		if respMsg == nil {
			return &RuntimeResult{Trace: buildTrace(TerminationError)}, fmt.Errorf("agent model returned empty message")
		}

		stepTokens := extractMessageTokens(respMsg)
		totalTokens.PromptTokens += stepTokens.PromptTokens
		totalTokens.CompletionTokens += stepTokens.CompletionTokens
		totalTokens.TotalTokens += stepTokens.TotalTokens

		if respMsg.ReasoningContent != "" {
			lastReasoning = respMsg.ReasoningContent
		}

		messages = append(messages, respMsg)
		stepIdx := len(steps)
		steps = append(steps, AgentTraceStep{
			Step:       iteration + 1,
			Thought:    respMsg.Content,
			Reasoning:  respMsg.ReasoningContent,
			Tokens:     stepTokens,
			DurationMs: stepDur,
		})

		// If the model produced no tool calls, the task is complete!
		if len(respMsg.ToolCalls) == 0 {
			iteration++
			return &RuntimeResult{
				Content:   respMsg.Content,
				Reasoning: lastReasoning,
				Trace:     buildTrace(TerminationCompleted),
			}, nil
		}

		// Execute requested tool calls (may pause for human approval).
		if payload, cp := executeToolCalls(respMsg.ToolCalls, 0, stepIdx, nil); payload != nil {
			return &RuntimeResult{
				Trace:         buildTrace("interrupted_for_approval"),
				NeedsApproval: payload,
				Checkpoint:    cp,
			}, nil
		}

		iteration++
		if ctrl.MaxTotalTokens > 0 && totalTokens.TotalTokens >= ctrl.MaxTotalTokens {
			return &RuntimeResult{Trace: buildTrace(TerminationTokenBudget)},
				fmt.Errorf("%w (used=%d, limit=%d)", ErrAgentTokenBudgetExceeded, totalTokens.TotalTokens, ctrl.MaxTotalTokens)
		}
	}

	// Reached max_iterations.
	if ctrl.OnMaxIterations == OnMaxIterForceSummary {
		summaryMsgs := append(append([]*einoschema.Message{}, messages...),
			einoschema.UserMessage("You have reached the maximum number of tool execution turns. Without calling any more tools, provide the best final answer based on all findings gathered so far."))
		stepStart := time.Now()
		respMsg, err := callModel(runCtx, req.Model, summaryMsgs) // unbound model: no tools
		stepDur := time.Since(stepStart).Milliseconds()
		if err != nil {
			return &RuntimeResult{Trace: buildTrace(TerminationMaxIterations)}, err
		}
		if respMsg != nil {
			stepTokens := extractMessageTokens(respMsg)
			totalTokens.PromptTokens += stepTokens.PromptTokens
			totalTokens.CompletionTokens += stepTokens.CompletionTokens
			totalTokens.TotalTokens += stepTokens.TotalTokens
			steps = append(steps, AgentTraceStep{
				Step:       iteration + 1,
				Thought:    respMsg.Content,
				Reasoning:  respMsg.ReasoningContent,
				Tokens:     stepTokens,
				DurationMs: stepDur,
			})
			return &RuntimeResult{
				Content:   respMsg.Content,
				Reasoning: respMsg.ReasoningContent,
				Trace:     buildTrace(TerminationMaxIterations),
			}, nil
		}
	}
	return &RuntimeResult{Trace: buildTrace(TerminationMaxIterations)},
		fmt.Errorf("%w (max_iterations=%d)", ErrAgentMaxIterationsExceeded, ctrl.MaxIterations)
}

func extractMessageTokens(msg *einoschema.Message) TokenStats {
	if msg == nil || msg.ResponseMeta == nil || msg.ResponseMeta.Usage == nil {
		return TokenStats{}
	}
	u := msg.ResponseMeta.Usage
	return TokenStats{
		PromptTokens:     int64(u.PromptTokens),
		CompletionTokens: int64(u.CompletionTokens),
		TotalTokens:      int64(u.TotalTokens),
	}
}

func encodeCheckpointMessages(msgs []*einoschema.Message) []CheckpointMessage {
	out := make([]CheckpointMessage, 0, len(msgs))
	for _, m := range msgs {
		if m == nil {
			continue
		}
		out = append(out, CheckpointMessage{
			Role:             string(m.Role),
			Content:          m.Content,
			ReasoningContent: m.ReasoningContent,
			ToolCallID:       m.ToolCallID,
			ToolName:         m.ToolName,
			ToolCalls:        m.ToolCalls,
		})
	}
	return out
}

func decodeCheckpointMessages(cps []CheckpointMessage) []*einoschema.Message {
	out := make([]*einoschema.Message, 0, len(cps))
	for _, cm := range cps {
		out = append(out, &einoschema.Message{
			Role:             einoschema.RoleType(cm.Role),
			Content:          cm.Content,
			ReasoningContent: cm.ReasoningContent,
			ToolCallID:       cm.ToolCallID,
			ToolName:         cm.ToolName,
			ToolCalls:        cm.ToolCalls,
		})
	}
	return out
}
