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
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"
	einoschema "github.com/cloudwego/eino/schema"

	"github.com/newcoze/newcoze/backend/bizpkg/llm/modelbuilder"
	crossfilebox "github.com/newcoze/newcoze/backend/crossdomain/filebox"
	crossknowledge "github.com/newcoze/newcoze/backend/crossdomain/knowledge"
	knowledge "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	crossskill "github.com/newcoze/newcoze/backend/crossdomain/skill"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	fileboxentity "github.com/newcoze/newcoze/backend/domain/filebox/entity"
	fileboxsvc "github.com/newcoze/newcoze/backend/domain/filebox/service"
	skillsvc "github.com/newcoze/newcoze/backend/domain/skill/service"
	"github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/convert"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	schema2 "github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	wrapMCP "github.com/newcoze/newcoze/backend/domain/workflow/mcp"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
	"github.com/newcoze/newcoze/backend/types/errno"
)

const (
	ReasoningOutputKey = "reasoning_content"
	checkpointStateKey = "agent_runtime_checkpoint_json"
	traceCacheKeyFmt   = "agent_trace_%s"
	rawOutputCacheFmt  = "agent_raw_output_%s"
	warningCacheFmt    = "agent_warning_%s"
)

type Config struct {
	LLMParams          *vo.LLMParams
	AgentParam         *vo.AgentParam
	ChatHistorySetting *vo.ChatHistorySetting
	OutputFormat       string
	FullSources        map[string]*schema2.SourceInfo
}

func (c *Config) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema2.NodeSchema, error) {
	if n == nil || n.Data == nil {
		return nil, fmt.Errorf("agent node is empty")
	}
	if n.Data.Meta == nil {
		return nil, fmt.Errorf("agent node's nodeMeta is nil")
	}
	if n.Data.Inputs == nil {
		return nil, fmt.Errorf("agent node's inputs is nil")
	}

	ns := &schema2.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeAgent,
		Name:    n.Data.Meta.Title,
		Configs: c,
		StreamConfigs: &schema2.StreamConfig{
			CanGeneratesStream: false,
		},
	}

	llmParams, err := parseAgentLLMParams(n.Data.Inputs.LLMParam)
	if err != nil {
		return nil, err
	}
	c.LLMParams = llmParams

	if n.Data.Inputs.Agent != nil && n.Data.Inputs.AgentParam != nil {
		c.AgentParam = n.Data.Inputs.AgentParam
	} else {
		c.AgentParam = &vo.AgentParam{}
	}

	// Sync prompts if stored in llmParam (convenience fallback) while prioritizing agentParam.
	if strings.TrimSpace(c.AgentParam.SystemPrompt) == "" && llmParams.SystemPrompt != "" {
		c.AgentParam.SystemPrompt = llmParams.SystemPrompt
	}
	if strings.TrimSpace(c.AgentParam.TaskPrompt) == "" && llmParams.Prompt != "" {
		c.AgentParam.TaskPrompt = llmParams.Prompt
	}

	if n.Data.Inputs.ChatHistorySetting != nil && n.Data.Inputs.ChatHistorySetting.EnableChatHistory {
		c.ChatHistorySetting = n.Data.Inputs.ChatHistorySetting
	} else if llmParams.EnableChatHistory {
		c.ChatHistorySetting = &vo.ChatHistorySetting{
			EnableChatHistory: true,
			ChatHistoryRound:  llmParams.ChatHistoryRound,
		}
	}

	format := strings.ToLower(strings.TrimSpace(c.AgentParam.OutputFormat))
	if format == "" {
		switch llmParams.ResponseFormat {
		case vo.ResponseFormatMarkdown:
			format = "markdown"
		case vo.ResponseFormatJSON:
			format = "json"
		default:
			format = "text"
		}
	}
	c.OutputFormat = format

	if err := convert.SetInputsForNodeSchema(n, ns); err != nil {
		return nil, err
	}
	if err := convert.SetOutputTypesForNodeSchema(n, ns); err != nil {
		return nil, err
	}
	return ns, nil
}

func (c *Config) RequireCheckpoint() bool {
	return true
}

func (c *Config) ChatHistoryEnabled() bool {
	return c.ChatHistorySetting != nil && c.ChatHistorySetting.EnableChatHistory
}

func (c *Config) ChatHistoryRounds() int64 {
	if c.ChatHistorySetting == nil {
		return 0
	}
	return c.ChatHistorySetting.ChatHistoryRound
}

func (c *Config) Build(ctx context.Context, ns *schema2.NodeSchema, _ ...schema2.BuildOption) (any, error) {
	if c.LLMParams == nil || c.LLMParams.ModelType <= 0 {
		return nil, fmt.Errorf("agent node %q requires a configured chat model", ns.Name)
	}
	chatModel, _, err := modelbuilder.BuildModelByID(ctx, c.LLMParams.ModelType, c.LLMParams.ToModelBuilderLLMParams())
	if err != nil {
		return nil, fmt.Errorf("failed to build agent chat model: %w", err)
	}

	outputKey := "output"
	for k := range ns.OutputTypes {
		if k != ReasoningOutputKey {
			outputKey = k
			break
		}
	}

	var outputJSONSchema string
	if c.OutputFormat == "json" && len(ns.OutputTypes) > 0 {
		schemaObj := buildOutputSchemaPreview(ns.OutputTypes)
		if b, mErr := json.MarshalIndent(schemaObj, "", "  "); mErr == nil {
			outputJSONSchema = string(b)
		}
	}

	return &AgentNode{
		nodeKey:          ns.Key,
		nodeName:         ns.Name,
		model:            chatModel,
		param:            c.AgentParam,
		outputFormat:     c.OutputFormat,
		outputTypes:      ns.OutputTypes,
		outputKey:        outputKey,
		outputJSONSchema: outputJSONSchema,
		chatHistory:      c.ChatHistorySetting,
		fullSources:      ns.FullSources,
	}, nil
}

type AgentNode struct {
	nodeKey          vo.NodeKey
	nodeName         string
	model            modelbuilder.ToolCallingChatModel
	param            *vo.AgentParam
	outputFormat     string
	outputTypes      map[string]*vo.TypeInfo
	outputKey        string
	outputJSONSchema string
	chatHistory      *vo.ChatHistorySetting
	fullSources      map[string]*schema2.SourceInfo
}

func (a *AgentNode) Invoke(ctx context.Context, input map[string]any, _ ...nodes.NodeOption) (map[string]any, error) {
	execCtx := execute.GetExeCtx(ctx)
	var spaceID int64
	isDraftRun := true
	if execCtx != nil {
		spaceID = execCtx.ExeCfg.SpaceID
		isDraftRun = execCtx.ExeCfg.From == workflowModel.FromDraft
	}

	// Check for existing checkpoint & resume data (human-in-the-loop approval).
	var (
		checkpoint *RuntimeCheckpoint
		decision   *ApprovalDecision
		resumed    bool
		resumeRaw  string
	)
	_ = compose.ProcessState(ctx, func(_ context.Context, state nodes.IntermediateResultStore) error {
		ir := state.GetIntermediateResult(a.nodeKey)
		if len(ir) > 0 {
			if raw, ok := ir[checkpointStateKey].(string); ok && raw != "" {
				var cp RuntimeCheckpoint
				if err := json.Unmarshal([]byte(raw), &cp); err == nil {
					checkpoint = &cp
				}
			}
		}
		return nil
	})
	_ = compose.ProcessState(ctx, func(_ context.Context, state nodes.InterruptEventStore) error {
		resumeRaw, resumed = state.GetAndClearResumeData(a.nodeKey)
		return nil
	})

	// Parallel interrupt guard: if this node was interrupted earlier, and another node is being resumed now, pause again.
	if checkpoint != nil && !resumed {
		return nil, compose.InterruptAndRerun
	}
	if resumed {
		d := parseApprovalDecision(resumeRaw)
		decision = &d
	}

	// Render system & task prompts with workflow input variables.
	resolvedSources := a.resolveSources(ctx)
	sysPrompt, err := nodes.Render(ctx, a.param.SystemPrompt, input, resolvedSources)
	if err != nil {
		return nil, fmt.Errorf("failed to render agent system prompt: %w", err)
	}
	taskPromptTpl := strings.TrimSpace(a.param.TaskPrompt)
	if taskPromptTpl == "" {
		// Fallback to stringified inputs if task prompt template was left blank.
		b, _ := sonic.MarshalString(input)
		taskPromptTpl = b
	}
	taskPrompt, err := nodes.Render(ctx, taskPromptTpl, input, resolvedSources)
	if err != nil {
		return nil, fmt.Errorf("failed to render agent task prompt: %w", err)
	}

	// Resolve bound resources (Skills, Read-Only FileBoxes, Knowledge, MCP Tools).
	skillsCatalog, knowledgeCatalog, fileBoxCatalog, runtimeTools, err := a.buildRuntimeResources(ctx, spaceID, isDraftRun)
	if err != nil {
		return nil, err
	}

	var ctrl vo.AgentExecutionControl
	if a.param.Control != nil {
		ctrl = *a.param.Control
	}

	// Build chat history messages if enabled in Chatflow mode.
	var historyMsgs []*einoschema.Message
	if a.chatHistory != nil && a.chatHistory.EnableChatHistory && execCtx != nil && len(execCtx.ExeCfg.ConversationHistory) > 0 {
		rounds := int(a.chatHistory.ChatHistoryRound)
		if rounds <= 0 {
			rounds = 3
		}
		historyMsgs = extractChatHistoryMessages(execCtx.ExeCfg.ConversationHistory, rounds)
	}

	res, runErr := Run(ctx, &RuntimeRequest{
		Model:            a.model,
		CallModel:        callModelWithTokenCallbacks,
		SystemPrompt:     sysPrompt,
		TaskPrompt:       taskPrompt,
		ChatHistory:      historyMsgs,
		OutputFormat:     a.outputFormat,
		OutputJSONSchema: a.outputJSONSchema,
		Skills:           skillsCatalog,
		Knowledge:        knowledgeCatalog,
		FileBoxes:        fileBoxCatalog,
		Tools:            runtimeTools,
		Control:          ctrl,
		Checkpoint:       checkpoint,
		ApprovalDecision: decision,
	})

	if res != nil && res.Trace != nil {
		ctxcache.Store(ctx, fmt.Sprintf(traceCacheKeyFmt, a.nodeKey), res.Trace)
	}

	// Handle human-in-the-loop approval interrupt.
	if res != nil && res.NeedsApproval != nil && res.Checkpoint != nil {
		cpJSON, mErr := json.Marshal(res.Checkpoint)
		if mErr != nil {
			return nil, fmt.Errorf("failed to serialize agent checkpoint: %w", mErr)
		}
		_ = compose.ProcessState(ctx, func(_ context.Context, state nodes.IntermediateResultStore) error {
			state.SetIntermediateResult(a.nodeKey, map[string]any{
				checkpointStateKey: string(cpJSON),
			})
			return nil
		})
		eventID, idErr := workflow.GetRepository().GenID(ctx)
		if idErr != nil {
			return nil, fmt.Errorf("failed to generate interrupt event id: %w", idErr)
		}
		interruptData, _ := sonic.MarshalString(res.NeedsApproval)
		ie := &entity.InterruptEvent{
			ID:            eventID,
			NodeKey:       a.nodeKey,
			NodeType:      entity.NodeTypeAgent,
			NodeTitle:     a.nodeName,
			InterruptData: interruptData,
			EventType:     entity.InterruptEventAgentApproval,
		}
		return nil, compose.NewInterruptAndRerunErr(ie)
	}

	// Clear any stored checkpoint now that execution finished (success or failure).
	if checkpoint != nil {
		_ = compose.ProcessState(ctx, func(_ context.Context, state nodes.IntermediateResultStore) error {
			state.SetIntermediateResult(a.nodeKey, nil)
			return nil
		})
	}

	if runErr != nil {
		return nil, runErr
	}

	return a.formatOutput(ctx, res)
}

func (a *AgentNode) buildRuntimeResources(
	ctx context.Context,
	spaceID int64,
	isDraftRun bool,
) ([]SkillCatalogEntry, []KnowledgeCatalogEntry, []FileBoxCatalogEntry, map[string]RuntimeTool, error) {
	toolsMap := make(map[string]RuntimeTool)
	var skillsCatalog []SkillCatalogEntry
	var knowledgeCatalog []KnowledgeCatalogEntry
	var fileBoxCatalog []FileBoxCatalogEntry
	var resolvedFileBoxes []*fileboxentity.ResolvedFileBox

	// 0. Bound Read-Only Workspace FileBoxes (snapshot locked at execution start so concurrent edits never cause dirty reads).
	if len(a.param.FileBoxes) > 0 {
		fbSVC := crossfilebox.DefaultSVC()
		if fbSVC == nil {
			return nil, nil, nil, nil, fmt.Errorf("filebox service is not initialized")
		}
		boxByKey := make(map[string]*fileboxentity.ResolvedFileBox)
		for _, ref := range a.param.FileBoxes {
			if ref == nil || strings.TrimSpace(ref.FileBoxID) == "" {
				continue
			}
			bid, err := strconv.ParseInt(strings.TrimSpace(ref.FileBoxID), 10, 64)
			if err != nil || bid <= 0 {
				return nil, nil, nil, nil, fmt.Errorf("invalid filebox_id %q", ref.FileBoxID)
			}
			resolved, err := fbSVC.ResolveFileBoxForAgent(ctx, spaceID, bid, ref.SubPath)
			if err != nil {
				return nil, nil, nil, nil, fmt.Errorf("failed to resolve filebox %d: %w", bid, err)
			}
			resolvedFileBoxes = append(resolvedFileBoxes, resolved)
			boxByKey[resolved.Slug] = resolved
			boxByKey[strconv.FormatInt(resolved.BoxID, 10)] = resolved
			fileBoxCatalog = append(fileBoxCatalog, FileBoxCatalogEntry{
				BoxID:       resolved.BoxID,
				Slug:        resolved.Slug,
				Name:        resolved.Name,
				Description: resolved.Description,
				SubPath:     resolved.SubPath,
				FileCount:   len(resolved.Files),
			})
		}

		if len(resolvedFileBoxes) > 0 {
			lookupBox := func(key string) (*fileboxentity.ResolvedFileBox, error) {
				k := strings.TrimSpace(key)
				if b, ok := boxByKey[k]; ok {
					return b, nil
				}
				return nil, fmt.Errorf("file library %q is not bound to this Agent node", key)
			}

			toolsMap["list_workspace_files"] = RuntimeTool{
				Name:     "list_workspace_files",
				Category: ToolCategoryFileBox,
				Info: &einoschema.ToolInfo{
					Name: "list_workspace_files",
					Desc: "List files inside a bound read-only workspace file library (optionally filtered by directory prefix).",
					ParamsOneOf: einoschema.NewParamsOneOfByParams(map[string]*einoschema.ParameterInfo{
						"filebox": {Type: einoschema.String, Desc: "File library slug or ID from Available Workspace File Libraries", Required: true},
						"prefix":  {Type: einoschema.String, Desc: "Optional relative directory prefix (e.g. reports/2026)"},
					}),
				},
				Execute: func(_ context.Context, arguments string) (string, error) {
					var p struct {
						FileBox string `json:"filebox"`
						Slug    string `json:"slug"`
						Prefix  string `json:"prefix"`
					}
					if err := json.Unmarshal([]byte(arguments), &p); err != nil {
						return "", fmt.Errorf("invalid arguments: %w", err)
					}
					key := p.FileBox
					if key == "" {
						key = p.Slug
					}
					box, err := lookupBox(key)
					if err != nil {
						return "", err
					}
					prefix := strings.Trim(strings.TrimSpace(p.Prefix), "/")
					type fileItem struct {
						Path        string `json:"path"`
						MountPath   string `json:"mount_path"`
						SizeBytes   int64  `json:"size_bytes"`
						ContentType string `json:"content_type"`
						IsText      bool   `json:"is_text"`
					}
					items := make([]fileItem, 0, len(box.Files))
					for _, f := range box.Files {
						if prefix != "" && f.Path != prefix && !strings.HasPrefix(f.Path, prefix+"/") {
							continue
						}
						items = append(items, fileItem{
							Path:        f.Path,
							MountPath:   "/workspace/" + box.Slug + "/" + f.Path,
							SizeBytes:   f.SizeBytes,
							ContentType: f.ContentType,
							IsText:      f.IsText,
						})
					}
					b, _ := json.Marshal(map[string]any{
						"filebox": box.Slug,
						"name":    box.Name,
						"count":   len(items),
						"files":   items,
					})
					return string(b), nil
				},
			}

			toolsMap["read_workspace_file"] = RuntimeTool{
				Name:     "read_workspace_file",
				Category: ToolCategoryFileBox,
				Info: &einoschema.ToolInfo{
					Name: "read_workspace_file",
					Desc: "Read a text file from a bound read-only workspace file library. Supports optional 1-indexed line range pagination.",
					ParamsOneOf: einoschema.NewParamsOneOfByParams(map[string]*einoschema.ParameterInfo{
						"filebox":    {Type: einoschema.String, Desc: "File library slug or ID", Required: true},
						"path":       {Type: einoschema.String, Desc: "Relative file path inside the library (e.g. data/rules.md)", Required: true},
						"start_line": {Type: einoschema.Integer, Desc: "Optional 1-indexed start line"},
						"max_lines":  {Type: einoschema.Integer, Desc: "Optional maximum number of lines to return (default 200)"},
					}),
				},
				Execute: func(c context.Context, arguments string) (string, error) {
					var p struct {
						FileBox   string `json:"filebox"`
						Slug      string `json:"slug"`
						Path      string `json:"path"`
						StartLine int    `json:"start_line"`
						MaxLines  int    `json:"max_lines"`
					}
					if err := json.Unmarshal([]byte(arguments), &p); err != nil {
						return "", fmt.Errorf("invalid arguments: %w", err)
					}
					key := p.FileBox
					if key == "" {
						key = p.Slug
					}
					box, err := lookupBox(key)
					if err != nil {
						return "", err
					}
					norm, err := fileboxsvc.NormalizeFilePath(p.Path)
					if err != nil {
						return "", err
					}
					for _, f := range box.Files {
						if f.Path != norm {
							continue
						}
						if !f.IsText {
							return "", fmt.Errorf("file %q is binary (%s, %d bytes); read it inside a Skill script at /workspace/%s/%s",
								norm, f.ContentType, f.SizeBytes, box.Slug, norm)
						}
						data, rErr := fbSVC.ReadEntryBytes(c, f)
						if rErr != nil {
							return "", rErr
						}
						text := string(data)
						if p.StartLine > 0 || p.MaxLines > 0 {
							lines := strings.Split(text, "\n")
							start := p.StartLine - 1
							if start < 0 {
								start = 0
							}
							if start >= len(lines) {
								return "", nil
							}
							limit := p.MaxLines
							if limit <= 0 || limit > 1000 {
								limit = 200
							}
							end := start + limit
							if end > len(lines) {
								end = len(lines)
							}
							return strings.Join(lines[start:end], "\n"), nil
						}
						return text, nil
					}
					return "", fmt.Errorf("file %q not found in file library %q", norm, box.Slug)
				},
			}
		}
	}

	// 1. Bound Skills (Progressive Disclosure: Level 1 metadata in prompt, Level 2 load_skill, Level 3 read_skill_file & run_skill_script).
	if len(a.param.Skills) > 0 {
		skillSVC := crossskill.DefaultSVC()
		if skillSVC == nil {
			return nil, nil, nil, nil, fmt.Errorf("skill service is not initialized")
		}
		resolvedByKey := make(map[string]*skillsvc.ResolvedSkill)
		allowScriptsBySlug := make(map[string]bool)
		anyScriptsAllowed := false

		for _, ref := range a.param.Skills {
			if ref == nil || strings.TrimSpace(ref.SkillID) == "" {
				continue
			}
			sid, err := strconv.ParseInt(strings.TrimSpace(ref.SkillID), 10, 64)
			if err != nil || sid <= 0 {
				return nil, nil, nil, nil, fmt.Errorf("invalid skill_id %q", ref.SkillID)
			}
			resolved, err := skillSVC.ResolveSkillForAgent(ctx, spaceID, sid, ref.Version, isDraftRun)
			if err != nil {
				return nil, nil, nil, nil, fmt.Errorf("failed to resolve skill %d: %w", sid, err)
			}
			hasScripts := false
			for _, f := range resolved.Files {
				if strings.HasPrefix(f.Path, "scripts/") {
					hasScripts = true
					break
				}
			}
			skillsCatalog = append(skillsCatalog, SkillCatalogEntry{
				SkillID:      resolved.SkillID,
				Slug:         resolved.Slug,
				Name:         resolved.Name,
				Description:  resolved.Description,
				Version:      resolved.Version,
				AllowScripts: ref.AllowScripts,
				HasScripts:   hasScripts,
				FileCount:    len(resolved.Files),
			})
			resolvedByKey[resolved.Slug] = resolved
			resolvedByKey[strconv.FormatInt(resolved.SkillID, 10)] = resolved
			allowScriptsBySlug[resolved.Slug] = ref.AllowScripts
			if ref.AllowScripts && hasScripts {
				anyScriptsAllowed = true
			}
		}

		if len(skillsCatalog) > 0 {
			lookupSkill := func(key string) (*skillsvc.ResolvedSkill, error) {
				k := strings.TrimSpace(key)
				if r, ok := resolvedByKey[k]; ok {
					return r, nil
				}
				return nil, fmt.Errorf("skill %q is not bound to this Agent node", key)
			}

			// Level 2: load_skill
			toolsMap["load_skill"] = RuntimeTool{
				Name:     "load_skill",
				Category: ToolCategorySkill,
				Info: &einoschema.ToolInfo{
					Name: "load_skill",
					Desc: "Load the full SKILL.md instructions and file index for one of the bound Skills.",
					ParamsOneOf: einoschema.NewParamsOneOfByParams(map[string]*einoschema.ParameterInfo{
						"skill": {Type: einoschema.String, Desc: "Skill slug or ID from Available Skills", Required: true},
					}),
				},
				Execute: func(_ context.Context, arguments string) (string, error) {
					var p struct {
						Skill   string `json:"skill"`
						SkillID string `json:"skill_id"`
					}
					if err := json.Unmarshal([]byte(arguments), &p); err != nil {
						return "", fmt.Errorf("invalid arguments: %w", err)
					}
					key := p.Skill
					if key == "" {
						key = p.SkillID
					}
					r, err := lookupSkill(key)
					if err != nil {
						return "", err
					}
					var refFiles, scriptFiles, assetFiles []string
					for _, f := range r.Files {
						switch {
						case strings.HasPrefix(f.Path, "references/"):
							refFiles = append(refFiles, f.Path)
						case strings.HasPrefix(f.Path, "scripts/"):
							scriptFiles = append(scriptFiles, f.Path)
						case strings.HasPrefix(f.Path, "assets/"):
							assetFiles = append(assetFiles, f.Path)
						}
					}
					out := map[string]any{
						"skill_id":      strconv.FormatInt(r.SkillID, 10),
						"slug":          r.Slug,
						"name":          r.Name,
						"version":       r.Version,
						"skill_md":      r.SkillMD,
						"references":    refFiles,
						"scripts":       scriptFiles,
						"assets":        assetFiles,
						"allow_scripts": allowScriptsBySlug[r.Slug],
					}
					b, _ := json.Marshal(out)
					return string(b), nil
				},
			}

			// Level 3: read_skill_file
			toolsMap["read_skill_file"] = RuntimeTool{
				Name:     "read_skill_file",
				Category: ToolCategorySkill,
				Info: &einoschema.ToolInfo{
					Name: "read_skill_file",
					Desc: "Read a reference, asset, or script file inside a bound Skill directory.",
					ParamsOneOf: einoschema.NewParamsOneOfByParams(map[string]*einoschema.ParameterInfo{
						"skill": {Type: einoschema.String, Desc: "Skill slug or ID", Required: true},
						"path":  {Type: einoschema.String, Desc: "Relative file path (e.g. references/guide.md)", Required: true},
					}),
				},
				Execute: func(c context.Context, arguments string) (string, error) {
					var p struct {
						Skill   string `json:"skill"`
						SkillID string `json:"skill_id"`
						Path    string `json:"path"`
					}
					if err := json.Unmarshal([]byte(arguments), &p); err != nil {
						return "", fmt.Errorf("invalid arguments: %w", err)
					}
					key := p.Skill
					if key == "" {
						key = p.SkillID
					}
					r, err := lookupSkill(key)
					if err != nil {
						return "", err
					}
					norm, err := skillsvc.NormalizeFilePath(p.Path)
					if err != nil {
						return "", err
					}
					for _, f := range r.Files {
						if f.Path == norm {
							if f.IsBinary {
								return "", fmt.Errorf("file %q is binary and cannot be read as text", norm)
							}
							data, rErr := skillSVC.ReadFileBytes(c, f)
							if rErr != nil {
								return "", rErr
							}
							return string(data), nil
						}
					}
					return "", fmt.Errorf("file %q not found in skill %q", norm, r.Slug)
				},
			}

			// Level 3: run_skill_script (only registered when explicitly permitted and scripts exist; marked sensitive!)
			if anyScriptsAllowed {
				toolsMap["run_skill_script"] = RuntimeTool{
					Name:      "run_skill_script",
					Category:  ToolCategorySkill,
					Sensitive: true,
					Info: &einoschema.ToolInfo{
						Name: "run_skill_script",
						Desc: "Execute a helper script located under scripts/ of a bound Skill in an isolated temporary workspace.",
						ParamsOneOf: einoschema.NewParamsOneOfByParams(map[string]*einoschema.ParameterInfo{
							"skill": {Type: einoschema.String, Desc: "Skill slug or ID", Required: true},
							"path":  {Type: einoschema.String, Desc: "Script path under scripts/ (e.g. scripts/check.py)", Required: true},
							"args":  {Type: einoschema.Array, Desc: "Optional CLI arguments array", ElemInfo: &einoschema.ParameterInfo{Type: einoschema.String}},
							"input": {Type: einoschema.Object, Desc: "Optional JSON object passed via stdin and SKILL_ARGS"},
						}),
					},
					Execute: func(c context.Context, arguments string) (string, error) {
						var p struct {
							Skill   string   `json:"skill"`
							SkillID string   `json:"skill_id"`
							Path    string   `json:"path"`
							Args    []string `json:"args"`
							Input   any      `json:"input"`
						}
						if err := json.Unmarshal([]byte(arguments), &p); err != nil {
							return "", fmt.Errorf("invalid arguments: %w", err)
						}
						key := p.Skill
						if key == "" {
							key = p.SkillID
						}
						r, err := lookupSkill(key)
						if err != nil {
							return "", err
						}
						if !allowScriptsBySlug[r.Slug] {
							return "", fmt.Errorf("script execution is disabled for skill %q", r.Slug)
						}
						res, err := RunSkillScript(c, spaceID, r, resolvedFileBoxes, p.Path, p.Args, p.Input)
						if err != nil {
							return "", err
						}
						b, _ := json.Marshal(res)
						return string(b), nil
					},
				}
			}
		}
	}

	// 2. Bound Knowledge Bases (autonomous search_knowledge tool).
	if len(a.param.KnowledgeList) > 0 {
		allowedTargets := make(map[int64]knowledge.RetrieveTarget)
		for _, kb := range a.param.KnowledgeList {
			if kb == nil || strings.TrimSpace(kb.KnowledgeID) == "" {
				continue
			}
			kid, err := strconv.ParseInt(strings.TrimSpace(kb.KnowledgeID), 10, 64)
			if err != nil || kid <= 0 {
				return nil, nil, nil, nil, fmt.Errorf("invalid knowledge_id %q", kb.KnowledgeID)
			}
			ver := strings.TrimSpace(kb.Version)
			if ver == "" && isDraftRun {
				ver = "latest"
			}
			allowedTargets[kid] = knowledge.RetrieveTarget{KnowledgeID: kid, Version: ver}
			name := strings.TrimSpace(kb.Name)
			if name == "" {
				name = fmt.Sprintf("Knowledge-%d", kid)
			}
			knowledgeCatalog = append(knowledgeCatalog, KnowledgeCatalogEntry{
				KnowledgeID: kid,
				Version:     ver,
				Name:        name,
				Description: kb.Description,
			})
		}

		if len(allowedTargets) > 0 {
			setting := a.param.KnowledgeSetting
			defaultTopK := int64(5)
			minScore := 0.0
			searchStrategy := int64(0)
			enableRerank := false
			if setting != nil {
				if setting.TopK > 0 {
					defaultTopK = setting.TopK
				}
				minScore = setting.MinScore
				searchStrategy = setting.SearchStrategy
				enableRerank = setting.EnableRerank
			}

			toolsMap["search_knowledge"] = RuntimeTool{
				Name:     "search_knowledge",
				Category: ToolCategoryKnowledge,
				Info: &einoschema.ToolInfo{
					Name: "search_knowledge",
					Desc: "Autonomously search the bound workspace Knowledge Bases for relevant facts and documents.",
					ParamsOneOf: einoschema.NewParamsOneOfByParams(map[string]*einoschema.ParameterInfo{
						"query":         {Type: einoschema.String, Desc: "Search query text", Required: true},
						"knowledge_ids": {Type: einoschema.Array, Desc: "Optional subset of bound knowledge_id strings to search", ElemInfo: &einoschema.ParameterInfo{Type: einoschema.String}},
						"top_k":         {Type: einoschema.Integer, Desc: "Optional max results to return (default 5)"},
					}),
				},
				Execute: func(c context.Context, arguments string) (string, error) {
					var p struct {
						Query        string   `json:"query"`
						KnowledgeIDs []string `json:"knowledge_ids"`
						TopK         int64    `json:"top_k"`
					}
					if err := json.Unmarshal([]byte(arguments), &p); err != nil {
						return "", fmt.Errorf("invalid arguments: %w", err)
					}
					if strings.TrimSpace(p.Query) == "" {
						return "", fmt.Errorf("query is required")
					}
					var targets []knowledge.RetrieveTarget
					if len(p.KnowledgeIDs) > 0 {
						for _, rawID := range p.KnowledgeIDs {
							id, pErr := strconv.ParseInt(strings.TrimSpace(rawID), 10, 64)
							if pErr != nil {
								return "", fmt.Errorf("invalid knowledge_id %q", rawID)
							}
							t, ok := allowedTargets[id]
							if !ok {
								return "", fmt.Errorf("knowledge_id %d is not bound to this Agent node", id)
							}
							targets = append(targets, t)
						}
					} else {
						for _, t := range allowedTargets {
							targets = append(targets, t)
						}
					}
					topK := defaultTopK
					if p.TopK > 0 && p.TopK <= 20 {
						topK = p.TopK
					}
					strategy := &knowledge.RetrievalStrategy{
						TopK:         ptr.Of(topK),
						MinScore:     ptr.Of(minScore),
						SearchType:   knowledge.SearchType(searchStrategy),
						EnableRerank: enableRerank,
					}

					var draftTargets, relTargets []knowledge.RetrieveTarget
					for _, t := range targets {
						if t.Version == "draft" {
							if !isDraftRun {
								return "", fmt.Errorf("draft knowledge selector is not allowed in published workflow")
							}
							draftTargets = append(draftTargets, t)
						} else {
							relTargets = append(relTargets, t)
						}
					}

					var slicesFound []*knowledge.RetrieveSlice
					if len(draftTargets) > 0 {
						resp, rErr := crossknowledge.DefaultSVC().RetrieveDraft(c, &knowledge.RetrieveRequest{
							SpaceID: spaceID, Targets: draftTargets, Query: p.Query, Strategy: strategy,
						})
						if rErr != nil {
							return "", rErr
						}
						if resp != nil {
							slicesFound = append(slicesFound, resp.RetrieveSlices...)
						}
					}
					if len(relTargets) > 0 {
						resp, rErr := crossknowledge.DefaultSVC().Retrieve(c, &knowledge.RetrieveRequest{
							SpaceID: spaceID, Targets: relTargets, Query: p.Query, Strategy: strategy,
						})
						if rErr != nil {
							return "", rErr
						}
						if resp != nil {
							slicesFound = append(slicesFound, resp.RetrieveSlices...)
						}
					}
					sort.SliceStable(slicesFound, func(i, j int) bool {
						return slicesFound[i].Score > slicesFound[j].Score
					})
					if int64(len(slicesFound)) > topK {
						slicesFound = slicesFound[:topK]
					}
					type hit struct {
						Score   float64 `json:"score"`
						Content string  `json:"content"`
					}
					hits := make([]hit, 0, len(slicesFound))
					for _, s := range slicesFound {
						if s != nil && s.Slice != nil {
							hits = append(hits, hit{Score: s.Score, Content: s.Slice.GetSliceContent()})
						}
					}
					b, _ := json.Marshal(map[string]any{"hits": hits, "count": len(hits)})
					return string(b), nil
				},
			}
		}
	}

	// 3. Bound MCP Tools.
	if len(a.param.MCPTools) > 0 {
		serverTools := make(map[int64][]int64)
		approvalByToolID := make(map[int64]bool)
		for _, mt := range a.param.MCPTools {
			if mt == nil {
				continue
			}
			srvID, err := strconv.ParseInt(strings.TrimSpace(mt.ServerID), 10, 64)
			if err != nil || srvID <= 0 {
				return nil, nil, nil, nil, fmt.Errorf("invalid mcp server_id %q", mt.ServerID)
			}
			tID, err := strconv.ParseInt(strings.TrimSpace(mt.ToolID), 10, 64)
			if err != nil || tID <= 0 {
				return nil, nil, nil, nil, fmt.Errorf("invalid mcp tool_id %q", mt.ToolID)
			}
			serverTools[srvID] = append(serverTools[srvID], tID)
			if mt.RequireApproval {
				approvalByToolID[tID] = true
			}
		}
		for srvID, toolIDs := range serverTools {
			toolMap, err := wrapMCP.GetInvokableTools(ctx, srvID, toolIDs)
			if err != nil {
				return nil, nil, nil, nil, fmt.Errorf("failed to load mcp tools from server %d: %w", srvID, err)
			}
			for tID, invTool := range toolMap {
				info, infoErr := invTool.Info(ctx)
				if infoErr != nil {
					return nil, nil, nil, nil, infoErr
				}
				tName := uniqueToolName(toolsMap, info.Name)
				infoCopy := *info
				infoCopy.Name = tName
				capturedTool := invTool
				reqAppr := approvalByToolID[tID]
				toolsMap[tName] = RuntimeTool{
					Name:            tName,
					Category:        ToolCategoryMCP,
					Sensitive:       reqAppr,
					RequireApproval: reqAppr,
					Info:            &infoCopy,
					Execute: func(c context.Context, arguments string) (string, error) {
						var exeCfg workflowModel.ExecuteConfig
						if ec := execute.GetExeCtx(c); ec != nil {
							exeCfg = ec.ExeCfg
						}
						return capturedTool.Invoke(c, arguments, exeCfg)
					},
				}
			}
		}
	}

	return skillsCatalog, knowledgeCatalog, fileBoxCatalog, toolsMap, nil
}

func (a *AgentNode) formatOutput(ctx context.Context, res *RuntimeResult) (map[string]any, error) {
	content := ""
	reasoning := ""
	if res != nil {
		content = res.Content
		reasoning = res.Reasoning
	}

	if a.outputFormat == "json" && len(a.outputTypes) > 0 {
		extracted := nodes.ExtractJSONString(content)
		var parsed map[string]any
		if err := sonic.UnmarshalString(extracted, &parsed); err != nil {
			ctxcache.Store(ctx, fmt.Sprintf(rawOutputCacheFmt, a.nodeKey), content)
			ctxcache.Store(ctx, fmt.Sprintf(warningCacheFmt, a.nodeKey), vo.WrapWarn(errno.ErrLLMStructuredOutputParseFail, err))
			out := map[string]any{a.outputKey: content}
			if _, hasR := a.outputTypes[ReasoningOutputKey]; hasR {
				out[ReasoningOutputKey] = reasoning
			}
			return out, nil
		}
		converted, ws, err := nodes.ConvertInputs(ctx, parsed, a.outputTypes)
		if err != nil {
			return nil, vo.WrapError(errno.ErrLLMStructuredOutputParseFail, err)
		}
		if ws != nil {
			logs.CtxWarnf(ctx, "agent output convert warnings: %v", *ws)
		}
		if _, hasR := a.outputTypes[ReasoningOutputKey]; hasR && reasoning != "" {
			converted[ReasoningOutputKey] = reasoning
		}
		return converted, nil
	}

	out := map[string]any{
		a.outputKey: content,
	}
	if _, hasR := a.outputTypes[ReasoningOutputKey]; hasR {
		out[ReasoningOutputKey] = reasoning
	}
	return out, nil
}

func (a *AgentNode) ToCallbackInput(_ context.Context, in map[string]any) (*nodes.StructuredCallbackInput, error) {
	return &nodes.StructuredCallbackInput{
		Input: in,
	}, nil
}

func (a *AgentNode) ToCallbackOutput(ctx context.Context, output map[string]any) (*nodes.StructuredCallbackOutput, error) {
	rawOut := ""
	if v, ok := output[a.outputKey]; ok && v != nil {
		if s, ok := v.(string); ok {
			rawOut = s
		} else if b, err := sonic.MarshalString(v); err == nil {
			rawOut = b
		}
	}
	if cachedRaw, ok := ctxcache.Get[string](ctx, fmt.Sprintf(rawOutputCacheFmt, a.nodeKey)); ok && cachedRaw != "" {
		rawOut = cachedRaw
	}
	var warnErr vo.WorkflowError
	if cachedWarn, ok := ctxcache.Get[vo.WorkflowError](ctx, fmt.Sprintf(warningCacheFmt, a.nodeKey)); ok {
		warnErr = cachedWarn
	}

	extra := make(map[string]any)
	if r, ok := output[ReasoningOutputKey]; ok && r != nil && r != "" {
		extra[ReasoningOutputKey] = r
	}
	if trace, ok := ctxcache.Get[*AgentTrace](ctx, fmt.Sprintf(traceCacheKeyFmt, a.nodeKey)); ok && trace != nil {
		extra["agent_trace"] = trace
		// Also project tool calls into fc_called_detail so standard log views display them too.
		fcList := make([]map[string]any, 0)
		for _, st := range trace.Steps {
			for _, tc := range st.ToolCalls {
				fcList = append(fcList, map[string]any{
					"id":        tc.ID,
					"name":      tc.Name,
					"type":      tc.Category,
					"arguments": tc.Arguments,
					"output":    tc.Result,
					"error":     tc.Error,
				})
			}
		}
		if len(fcList) > 0 {
			extra["fc_called_detail"] = map[string]any{
				"fc_called_list": fcList,
			}
		}
	}

	return &nodes.StructuredCallbackOutput{
		Output:    output,
		RawOutput: ptr.Of(rawOut),
		Error:     warnErr,
		Extra:     extra,
	}, nil
}

func (a *AgentNode) resolveSources(ctx context.Context) map[string]*schema2.SourceInfo {
	var resolved map[string]*schema2.SourceInfo
	_ = compose.ProcessState(ctx, func(_ context.Context, state nodes.DynamicStreamContainer) error {
		if state != nil {
			resolved = state.GetFullSources(a.nodeKey)
		}
		return nil
	})
	if resolved != nil {
		return resolved
	}
	return a.fullSources
}

func callModelWithTokenCallbacks(ctx context.Context, m model.ToolCallingChatModel, msgs []*einoschema.Message) (*einoschema.Message, error) {
	if components.IsCallbacksEnabled(m) {
		cbCtx := callbacks.EnsureRunInfo(ctx, "AgentModel", components.ComponentOfChatModel)
		return m.Generate(cbCtx, msgs)
	}
	cbCtx := callbacks.EnsureRunInfo(ctx, "AgentModel", components.ComponentOfChatModel)
	cbCtx = callbacks.OnStart(cbCtx, &model.CallbackInput{Messages: msgs})
	resp, err := m.Generate(cbCtx, msgs)
	if err != nil {
		callbacks.OnError(cbCtx, err)
		return nil, err
	}
	var usage *model.TokenUsage
	if resp != nil && resp.ResponseMeta != nil && resp.ResponseMeta.Usage != nil {
		u := resp.ResponseMeta.Usage
		usage = &model.TokenUsage{
			PromptTokens:     u.PromptTokens,
			CompletionTokens: u.CompletionTokens,
			TotalTokens:      u.TotalTokens,
		}
	}
	callbacks.OnEnd(cbCtx, &model.CallbackOutput{Message: resp, TokenUsage: usage})
	return resp, nil
}

func parseApprovalDecision(raw string) ApprovalDecision {
	trimmed := strings.TrimSpace(raw)
	var d ApprovalDecision
	if strings.HasPrefix(trimmed, "{") {
		if err := json.Unmarshal([]byte(trimmed), &d); err == nil && d.Decision != "" {
			return d
		}
	}
	return ApprovalDecision{Decision: trimmed}
}

func uniqueToolName(existing map[string]RuntimeTool, base string) string {
	clean := strings.TrimSpace(base)
	if clean == "" {
		clean = "tool"
	}
	if _, ok := existing[clean]; !ok {
		return clean
	}
	for i := 2; i < 100; i++ {
		cand := fmt.Sprintf("%s_%d", clean, i)
		if _, ok := existing[cand]; !ok {
			return cand
		}
	}
	return clean
}

func parseAgentLLMParams(raw any) (*vo.LLMParams, error) {
	p := &vo.LLMParams{}
	if raw == nil {
		return p, nil
	}
	bs, err := sonic.Marshal(raw)
	if err != nil {
		return nil, err
	}
	// Support both standard vo.LLMParam ([]*vo.Param) and vo.SimpleLLMParam (object).
	var paramSlice vo.LLMParam
	if err := sonic.Unmarshal(bs, &paramSlice); err == nil && len(paramSlice) > 0 {
		for _, param := range paramSlice {
			if param == nil || param.Input == nil || param.Input.Value == nil || param.Input.Value.Content == nil {
				continue
			}
			content := param.Input.Value.Content
			strVal := fmt.Sprint(content)
			switch param.Name {
			case "temperature":
				if f, err := strconv.ParseFloat(strVal, 64); err == nil {
					p.Temperature = &f
				}
			case "topP":
				if f, err := strconv.ParseFloat(strVal, 64); err == nil {
					p.TopP = &f
				}
			case "maxTokens":
				if i, err := strconv.Atoi(strVal); err == nil {
					p.MaxTokens = i
				}
			case "responseFormat":
				if i, err := strconv.ParseInt(strVal, 10, 64); err == nil {
					p.ResponseFormat = vo.ResponseFormat(i)
				}
			case "modleName", "modelName":
				p.ModelName = strVal
			case "modelType":
				if i, err := strconv.ParseInt(strVal, 10, 64); err == nil {
					p.ModelType = i
				}
			case "prompt":
				p.Prompt = strVal
			case "systemPrompt":
				p.SystemPrompt = strVal
			case "enableChatHistory":
				if b, ok := content.(bool); ok {
					p.EnableChatHistory = b
				}
			case "chatHistoryRound":
				if i, err := strconv.ParseInt(strVal, 10, 64); err == nil {
					p.ChatHistoryRound = i
				}
			}
		}
		return p, nil
	}

	var simple vo.SimpleLLMParam
	if err := sonic.Unmarshal(bs, &simple); err == nil {
		p.ModelName = simple.ModelName
		p.ModelType = simple.ModelType
		if simple.Temperature != 0 {
			t := simple.Temperature
			p.Temperature = &t
		}
		if simple.TopP != 0 {
			tp := simple.TopP
			p.TopP = &tp
		}
		p.MaxTokens = simple.MaxTokens
		p.ResponseFormat = simple.ResponseFormat
		p.SystemPrompt = simple.SystemPrompt
	}
	return p, nil
}

func buildOutputSchemaPreview(types map[string]*vo.TypeInfo) map[string]any {
	props := make(map[string]any, len(types))
	for k, t := range types {
		if k == ReasoningOutputKey || t == nil {
			continue
		}
		props[k] = map[string]any{
			"type":        string(t.Type),
			"description": t.Desc,
		}
	}
	return map[string]any{
		"type":       "object",
		"properties": props,
	}
}

func extractChatHistoryMessages(history any, maxRounds int) []*einoschema.Message {
	// ConversationHistory is []*einoschema.Message on ExecuteConfig when populated by chatflow.
	msgs, ok := history.([]*einoschema.Message)
	if !ok || len(msgs) == 0 {
		return nil
	}
	limit := maxRounds * 2
	if limit > 0 && len(msgs) > limit {
		return msgs[len(msgs)-limit:]
	}
	return msgs
}
