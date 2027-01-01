/*
 * Copyright 2025 coze-dev Authors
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

package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/knowledgeref"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"
	callbacks2 "github.com/cloudwego/eino/utils/callbacks"
	"golang.org/x/exp/maps"

	"github.com/newcoze/newcoze/backend/bizpkg/config/modelmgr"
	"github.com/newcoze/newcoze/backend/bizpkg/llm/modelbuilder"
	crossknowledge "github.com/newcoze/newcoze/backend/crossdomain/knowledge"
	knowledge "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	crossmessage "github.com/newcoze/newcoze/backend/crossdomain/message"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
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
	"github.com/newcoze/newcoze/backend/pkg/safego"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type contextKey string

const chatHistoryKey contextKey = "chatHistory"

type Format int

const (
	FormatText Format = iota
	FormatMarkdown
	FormatJSON
)

const (
	jsonPromptFormat = `
Strictly reply in valid JSON format.
- Ensure the output strictly conforms to the JSON schema below
- Do not include explanations, comments, or any text outside the JSON.

Here is the output JSON schema:
'''
%s
'''
`
	markdownPrompt = `
Strictly reply in valid Markdown format.
- For headings, use number signs (#).
- For list items, start with dashes (-).
- To emphasize text, wrap it with asterisks (*).
- For code or commands, surround them with backticks (` + "`" + `).
- For quoted text, use greater than signs (>).
- For links, wrap the text in square brackets [], followed by the URL in parentheses ().
- For images, use square brackets [] for the alt text, followed by the image URL in parentheses ().

`
)

const (
	ReasoningOutputKey = "reasoning_content"
)

const knowledgeUserPromptTemplate = `根据引用的内容回答问题:
 1.如果引用的内容里面包含 <img src=""> 的标签, 标签里的 src 字段表示图片地址, 需要在回答问题的时候展示出去, 输出格式为"![图片名称](图片地址)" 。
 2.如果引用的内容不包含 <img src=""> 的标签, 你回答问题时不需要展示图片 。
you can refer to the following content:
---
%s

`

const (
	knowledgeLambdaKey             = "knowledge_lambda"
	knowledgeUserPromptTemplateKey = "knowledge_user_prompt_prefix"
	templateNodeKey                = "template"
	llmNodeKey                     = "llm"
	reactGraphName                 = "workflow_llm_react_agent"
	outputConvertNodeKey           = "output_convert"
)

type NoReCallReplyMode int64

const (
	NoReCallReplyModeOfDefault   NoReCallReplyMode = 0
	NoReCallReplyModeOfCustomize NoReCallReplyMode = 1
)

type RetrievalStrategy struct {
	RetrievalStrategy            *knowledge.RetrievalStrategy
	NoReCallReplyMode            NoReCallReplyMode
	NoReCallReplyCustomizePrompt string
}

type KnowledgeRecallConfig struct {
	Targets           []knowledge.RetrieveTarget
	RetrievalStrategy *RetrievalStrategy
	AssociateKeys     []string
}

type Config struct {
	SystemPrompt                      string
	UserPrompt                        string
	OutputFormat                      Format
	LLMParams                         *vo.LLMParams
	FCParam                           *vo.FCParam
	BackupLLMParams                   *vo.LLMParams
	ChatHistorySetting                *vo.ChatHistorySetting
	AssociateStartNodeUserInputFields map[string]struct{}
}

func (c *Config) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema2.NodeSchema, error) {
	if n == nil || n.Data == nil {
		return nil, fmt.Errorf("llm node is empty")
	}
	if n.Data.Meta == nil {
		return nil, fmt.Errorf("llm node's nodeMeta is nil")
	}
	if n.Data.Inputs == nil {
		return nil, fmt.Errorf("llm node's inputs is nil")
	}

	ns := &schema2.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeLLM,
		Name:    n.Data.Meta.Title,
		Configs: c,
	}

	param := n.Data.Inputs.LLMParam
	// A freshly added LLM node may not carry any param yet. That is not an
	// error, the user fills the model / prompt in afterwards.

	bs, _ := sonic.Marshal(param)
	llmParam := make(vo.LLMParam, 0)
	if err := sonic.Unmarshal(bs, &llmParam); err != nil {
		return nil, err
	}
	convertedLLMParam, err := llmParamsToLLMParam(llmParam)
	if err != nil {
		return nil, err
	}

	c.LLMParams = convertedLLMParam
	c.SystemPrompt = convertedLLMParam.SystemPrompt
	c.UserPrompt = convertedLLMParam.Prompt

	if convertedLLMParam.EnableChatHistory {
		c.ChatHistorySetting = &vo.ChatHistorySetting{
			EnableChatHistory: true,
			ChatHistoryRound:  convertedLLMParam.ChatHistoryRound,
		}
	}

	var resFormat Format
	switch convertedLLMParam.ResponseFormat {
	case vo.ResponseFormatText:
		resFormat = FormatText
	case vo.ResponseFormatMarkdown:
		resFormat = FormatMarkdown
	case vo.ResponseFormatJSON:
		resFormat = FormatJSON
	default:
		return nil, fmt.Errorf("unsupported response format: %d", convertedLLMParam.ResponseFormat)
	}

	c.OutputFormat = resFormat

	if err = convert.SetInputsForNodeSchema(n, ns); err != nil {
		return nil, err
	}

	if err = convert.SetOutputTypesForNodeSchema(n, ns); err != nil {
		return nil, err
	}

	if resFormat == FormatJSON {
		if len(ns.OutputTypes) == 1 {
			for _, v := range ns.OutputTypes {
				if v.Type == vo.DataTypeString {
					resFormat = FormatText
					break
				}
			}
		} else if len(ns.OutputTypes) == 2 {
			if _, ok := ns.OutputTypes[ReasoningOutputKey]; ok {
				for k, v := range ns.OutputTypes {
					if k != ReasoningOutputKey && v.Type == vo.DataTypeString {
						resFormat = FormatText
						break
					}
				}
			}
		}
	}

	if resFormat == FormatJSON {
		ns.StreamConfigs = &schema2.StreamConfig{
			CanGeneratesStream: false,
		}
	} else {
		ns.StreamConfigs = &schema2.StreamConfig{
			CanGeneratesStream: true,
		}
	}

	if n.Data.Inputs.LLM != nil && n.Data.Inputs.FCParam != nil {
		c.FCParam = n.Data.Inputs.FCParam
	}

	if se := n.Data.Inputs.SettingOnError; se != nil {
		if se.Ext != nil && len(se.Ext.BackupLLMParam) > 0 {
			backupModel, bErr := parseBackupLLMParamString(se.Ext.BackupLLMParam)
			if bErr != nil {
				logs.Warnf("invalid backupLLMParam in settingOnError.ext, ignore it: %v", bErr)
			} else {
				c.BackupLLMParams = backupModel
			}
		}
	}

	c.AssociateStartNodeUserInputFields = make(map[string]struct{})
	for _, info := range ns.InputSources {
		if len(info.Path) == 1 && info.Source.Ref != nil && info.Source.Ref.FromNodeKey == entity.EntryNodeKey {
			if compose.FromFieldPath(info.Source.Ref.FromPath).Equals(compose.FromField(vo.UserInputKey)) {
				c.AssociateStartNodeUserInputFields[info.Path[0]] = struct{}{}
			}
		}
	}

	return ns, nil
}

// llmParamContent safely reads the content of a LLM param.
//
// A freshly added LLM node has no `input` / `value` at all, so every level of
// the chain has to be checked before the value is used. The previous code
// dereferenced `param.Input.Value.Content` directly, which crashed the whole
// workflow save with a nil pointer dereference.
func llmParamContent(param *vo.Param) (any, bool) {
	if param == nil || param.Input == nil || param.Input.Value == nil {
		return nil, false
	}
	return param.Input.Value.Content, true
}

// llmParamString reads a LLM param that is expected to hold a string.
func llmParamString(param *vo.Param) (string, bool) {
	content, ok := llmParamContent(param)
	if !ok || content == nil {
		return "", false
	}
	switch v := content.(type) {
	case string:
		return v, true
	case int:
		return strconv.Itoa(v), true
	case int64:
		return strconv.FormatInt(v, 10), true
	case float64:
		if v == float64(int64(v)) {
			return strconv.FormatInt(int64(v), 10), true
		}
		return strconv.FormatFloat(v, 'f', -1, 64), true
	case json.Number:
		return v.String(), true
	default:
		return "", false
	}
}

func llmParamsToLLMParam(params vo.LLMParam) (*vo.LLMParams, error) {
	p := &vo.LLMParams{}
	for _, param := range params {
		switch param.Name {
		case "temperature":
			strVal, ok := llmParamString(param)
			if !ok {
				logs.Warnf("llm param %s has no value yet, skip it", param.Name)
				continue
			}
			floatVal, err := strconv.ParseFloat(strVal, 64)
			if err != nil {
				return nil, err
			}
			p.Temperature = &floatVal
		case "maxTokens":
			strVal, ok := llmParamString(param)
			if !ok {
				logs.Warnf("llm param %s has no value yet, skip it", param.Name)
				continue
			}
			intVal, err := strconv.Atoi(strVal)
			if err != nil {
				return nil, err
			}
			p.MaxTokens = intVal
		case "responseFormat":
			strVal, ok := llmParamString(param)
			if !ok {
				logs.Warnf("llm param %s has no value yet, skip it", param.Name)
				continue
			}
			int64Val, err := strconv.ParseInt(strVal, 10, 64)
			if err != nil {
				return nil, err
			}
			p.ResponseFormat = vo.ResponseFormat(int64Val)
		case "modleName":
			strVal, ok := llmParamString(param)
			if !ok {
				logs.Warnf("llm param %s has no value yet, skip it", param.Name)
				continue
			}
			p.ModelName = strVal
		case "modelType":
			strVal, ok := llmParamString(param)
			if !ok {
				logs.Warnf("llm param %s has no value yet, skip it", param.Name)
				continue
			}
			int64Val, err := strconv.ParseInt(strVal, 10, 64)
			if err != nil {
				return nil, err
			}
			p.ModelType = int64Val
		case "prompt":
			strVal, ok := llmParamString(param)
			if !ok {
				logs.Warnf("llm param %s has no value yet, skip it", param.Name)
				continue
			}
			p.Prompt = strVal
		case "enableChatHistory":
			content, ok := llmParamContent(param)
			if !ok {
				logs.Warnf("llm param %s has no value yet, skip it", param.Name)
				continue
			}
			boolVar, ok := content.(bool)
			if !ok {
				logs.Warnf("llm param %s has an unexpected value type, skip it", param.Name)
				continue
			}
			p.EnableChatHistory = boolVar
		case "systemPrompt":
			strVal, ok := llmParamString(param)
			if !ok {
				logs.Warnf("llm param %s has no value yet, skip it", param.Name)
				continue
			}
			p.SystemPrompt = strVal
		case "chatHistoryRound":
			strVal, ok := llmParamString(param)
			if !ok {
				logs.Warnf("llm param %s has no value yet, skip it", param.Name)
				continue
			}
			int64Val, err := strconv.ParseInt(strVal, 10, 64)
			if err != nil {
				return nil, err
			}
			p.ChatHistoryRound = int64Val
		case "generationDiversity", "frequencyPenalty", "presencePenalty":
		// do nothing
		case "topP":
			strVal, ok := llmParamString(param)
			if !ok {
				logs.Warnf("llm param %s has no value yet, skip it", param.Name)
				continue
			}
			floatVar, err := strconv.ParseFloat(strVal, 64)
			if err != nil {
				return nil, err
			}
			p.TopP = &floatVar
		default:
			content, _ := llmParamContent(param)
			logs.Warnf("encountered unknown param when converting LLM Params, name= %s, "+
				"value= %v", param.Name, content)
		}
	}

	return p, nil
}

func flexibleInt64(v any) (int64, error) {
	switch val := v.(type) {
	case int:
		return int64(val), nil
	case int64:
		return val, nil
	case float64:
		return int64(val), nil
	case json.Number:
		return val.Int64()
	case string:
		return strconv.ParseInt(strings.TrimSpace(val), 10, 64)
	default:
		return 0, fmt.Errorf("cannot convert %T to int64", v)
	}
}

func parseBackupLLMParamString(raw string) (*vo.LLMParams, error) {
	var m map[string]any
	if err := sonic.UnmarshalString(raw, &m); err == nil && m != nil {
		if mt, ok := m["modelType"]; ok && mt != nil {
			id, err := flexibleInt64(mt)
			if err != nil {
				return nil, fmt.Errorf("invalid backupLLMParam modelType: %w", err)
			}
			m["modelType"] = id
		}
		bs, err := sonic.Marshal(m)
		if err != nil {
			return nil, err
		}
		var simple vo.SimpleLLMParam
		if err := sonic.Unmarshal(bs, &simple); err == nil && simple.ModelType != 0 {
			return simpleLLMParamsToLLMParams(simple)
		}
	}
	var listParam vo.LLMParam
	if err := sonic.UnmarshalString(raw, &listParam); err == nil && len(listParam) > 0 {
		return llmParamsToLLMParam(listParam)
	}
	return nil, errors.New("backupLLMParam has no valid modelType")
}

type unavailableModel struct {
	err error
}

func (u *unavailableModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, u.err
}

func (u *unavailableModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, u.err
}

func (u *unavailableModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return u, nil
}

func hasDefaultDataOnError(ns *schema2.NodeSchema) bool {
	return ns != nil && ns.ExceptionConfigs != nil &&
		ns.ExceptionConfigs.ProcessType != nil &&
		*ns.ExceptionConfigs.ProcessType == vo.ErrorProcessTypeReturnDefaultData &&
		strings.TrimSpace(ns.ExceptionConfigs.DataOnErr) != ""
}

func simpleLLMParamsToLLMParams(params vo.SimpleLLMParam) (*vo.LLMParams, error) {
	p := &vo.LLMParams{}
	p.ModelName = params.ModelName
	p.ModelType = params.ModelType
	p.Temperature = &params.Temperature
	p.MaxTokens = params.MaxTokens
	p.TopP = &params.TopP
	p.ResponseFormat = params.ResponseFormat
	p.SystemPrompt = params.SystemPrompt
	return p, nil
}

func getReasoningContent(message *schema.Message) string {
	return message.ReasoningContent
}

func (c *Config) Build(ctx context.Context, ns *schema2.NodeSchema, _ ...schema2.BuildOption) (any, error) {
	var (
		err                   error
		chatModel, fallbackM  modelbuilder.BaseChatModel
		info, fallbackI       *modelmgr.Model
		modelWithInfo         ModelWithInfo
		tools                 []tool.BaseTool
		toolsReturnDirectly   map[string]bool
		knowledgeRecallConfig *KnowledgeRecallConfig
	)

	if c.LLMParams == nil {
		return nil, errors.New("llm params is nil")
	}
	effectiveBackup := c.BackupLLMParams
	chatModel, info, err = modelbuilder.BuildModelByID(ctx, c.LLMParams.ModelType, c.LLMParams.ToModelBuilderLLMParams())
	if err != nil {
		primaryErr := err
		recoveredByBackup := false
		if effectiveBackup != nil && effectiveBackup.ModelType > 0 {
			bm, bi, berr := modelbuilder.BuildModelByID(ctx, effectiveBackup.ModelType, effectiveBackup.ToModelBuilderLLMParams())
			if berr == nil {
				logs.CtxWarnf(ctx, "primary model %d unavailable at build time (%v), fallback to backup model %d", c.LLMParams.ModelType, primaryErr, effectiveBackup.ModelType)
				chatModel, info = bm, bi
				recoveredByBackup = true
			} else {
				logs.CtxWarnf(ctx, "backup model %d also failed to build at build time: %v", effectiveBackup.ModelType, berr)
			}
		}

		if recoveredByBackup {
			effectiveBackup = nil
		} else if hasDefaultDataOnError(ns) {
			logs.CtxWarnf(ctx, "primary model unavailable at build time, defer to settingOnError at runtime: %v", primaryErr)
			chatModel = &unavailableModel{err: errors.New("primary model unavailable, fallback to settingOnError")}
			info = nil
			effectiveBackup = nil
		} else {
			return nil, primaryErr
		}
	}

	exceptionConf := ns.ExceptionConfigs
	if exceptionConf != nil && exceptionConf.MaxRetry > 0 {
		if effectiveBackup != nil {
			fallbackM, fallbackI, err = modelbuilder.BuildModelByID(ctx, effectiveBackup.ModelType, effectiveBackup.ToModelBuilderLLMParams())
			if err != nil {
				return nil, err
			}
		}
	}

	if fallbackM == nil {
		modelWithInfo = NewModel(chatModel, info)
	} else {
		modelWithInfo = NewModelWithFallback(chatModel, fallbackM, info, fallbackI)
	}

	fcParams := c.FCParam
	if fcParams != nil {
		if fcParams.WorkflowFCParam != nil {
			for _, wf := range fcParams.WorkflowFCParam.WorkflowList {
				wfIDStr := wf.WorkflowID
				wfID, err := strconv.ParseInt(wfIDStr, 10, 64)
				if err != nil {
					return nil, fmt.Errorf("invalid workflow id: %s", wfIDStr)
				}

				workflowToolConfig := vo.WorkflowToolConfig{}
				if wf.FCSetting != nil {
					workflowToolConfig.InputParametersConfig = wf.FCSetting.RequestParameters
					workflowToolConfig.OutputParametersConfig = wf.FCSetting.ResponseParameters
				}

				locator := workflowModel.FromDraft
				if wf.WorkflowVersion != "" {
					locator = workflowModel.FromSpecificVersion
				}

				wfTool, err := workflow.GetRepository().WorkflowAsTool(ctx, vo.GetPolicy{
					ID:      wfID,
					QType:   locator,
					Version: wf.WorkflowVersion,
				}, workflowToolConfig)
				if err != nil {
					return nil, err
				}
				tools = append(tools, wfTool)
				if wfTool.TerminatePlan() == vo.UseAnswerContent {
					if toolsReturnDirectly == nil {
						toolsReturnDirectly = make(map[string]bool)
					}
					toolInfo, err := wfTool.Info(ctx)
					if err != nil {
						return nil, err
					}
					toolsReturnDirectly[toolInfo.Name] = true
				}
			}
		}

		if fcParams.PluginFCParam != nil {
			serverToolIDs := make(map[int64][]int64)
			for _, p := range fcParams.PluginFCParam.PluginList {
				serverID, err := strconv.ParseInt(p.PluginID, 10, 64)
				if err != nil {
					return nil, fmt.Errorf("invalid mcp server id: %s", p.PluginID)
				}
				toolID, err := strconv.ParseInt(p.ApiId, 10, 64)
				if err != nil {
					return nil, fmt.Errorf("invalid mcp tool id: %s", p.ApiId)
				}
				serverToolIDs[serverID] = append(serverToolIDs[serverID], toolID)
			}
			inInvokableTools := make([]tool.BaseTool, 0, len(fcParams.PluginFCParam.PluginList))
			for serverID, toolIDs := range serverToolIDs {
				toolMap, err := wrapMCP.GetInvokableTools(ctx, serverID, toolIDs)
				if err != nil {
					return nil, err
				}
				for _, t := range toolMap {
					inInvokableTools = append(inInvokableTools, newInvokableTool(t))
				}
			}
			if len(inInvokableTools) > 0 {
				tools = append(tools, inInvokableTools...)
			}
		}

		if fcParams.KnowledgeFCParam != nil && len(fcParams.KnowledgeFCParam.KnowledgeList) > 0 {
			setting := fcParams.KnowledgeFCParam.GlobalSetting
			var (
				searchMode   int64
				topK         int64 = 5
				minScore     float64
				useRewrite   bool
				useRerank    bool
				noRecallMode int64
				noRecallText string
			)
			if setting != nil {
				if setting.UseNL2SQL {
					return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "use_nl2sql has been removed"))
				}
				searchMode = setting.SearchMode
				if setting.TopK > 0 {
					topK = setting.TopK
				}
				minScore = setting.MinScore
				useRewrite = setting.UseRewrite
				useRerank = setting.UseRerank
				noRecallMode = setting.NoRecallReplyMode
				noRecallText = setting.NoRecallReplyCustomizePrompt
			}
			searchType, err := toRetrievalSearchType(searchMode)
			if err != nil {
				return nil, err
			}
			refs, err := knowledgeref.ParseFromFCParam(fcParams)
			if err != nil {
				return nil, err
			}
			targets := make([]knowledge.RetrieveTarget, 0, len(refs))
			for _, ref := range refs {
				targets = append(targets, knowledge.RetrieveTarget{KnowledgeID: ref.ID, Version: ref.Version})
			}
			assocKeys := make([]string, 0, len(c.AssociateStartNodeUserInputFields))
			for ak := range c.AssociateStartNodeUserInputFields {
				assocKeys = append(assocKeys, ak)
			}
			sort.Strings(assocKeys)
			knowledgeRecallConfig = &KnowledgeRecallConfig{
				Targets:       targets,
				AssociateKeys: assocKeys,
				RetrievalStrategy: &RetrievalStrategy{
					RetrievalStrategy: &knowledge.RetrievalStrategy{
						TopK:               ptr.Of(topK),
						MinScore:           ptr.Of(minScore),
						SearchType:         searchType,
						EnableQueryRewrite: useRewrite,
						EnableRerank:       useRerank,
					},
					NoReCallReplyMode:            NoReCallReplyMode(noRecallMode),
					NoReCallReplyCustomizePrompt: noRecallText,
				},
			}
		}
	}

	g := compose.NewGraph[map[string]any, map[string]any](
		compose.WithGenLocalState(func(ctx context.Context) (state llmState) {
			return llmState{}
		}))

	var hasReasoning bool

	format := c.OutputFormat
	if format == FormatJSON {
		if len(ns.OutputTypes) == 1 {
			for _, v := range ns.OutputTypes {
				if v.Type == vo.DataTypeString {
					format = FormatText
					break
				}
			}
		} else if len(ns.OutputTypes) == 2 {
			if _, ok := ns.OutputTypes[ReasoningOutputKey]; ok {
				for k, v := range ns.OutputTypes {
					if k != ReasoningOutputKey && v.Type == vo.DataTypeString {
						format = FormatText
						break
					}
				}
			}
		}
	}

	userPrompt := c.UserPrompt
	switch format {
	case FormatJSON:
		jsonSchema, err := vo.TypeInfoToJSONSchema(ns.OutputTypes, nil)
		if err != nil {
			return nil, err
		}

		jsonPrompt := fmt.Sprintf(jsonPromptFormat, jsonSchema)
		userPrompt = userPrompt + jsonPrompt
	case FormatMarkdown:
		userPrompt = userPrompt + markdownPrompt
	case FormatText:
	}

	if knowledgeRecallConfig != nil {
		err := injectKnowledgeRetrieve(g, knowledgeRecallConfig)
		if err != nil {
			return nil, err
		}
		userPrompt = fmt.Sprintf("{{%s}}%s", knowledgeUserPromptTemplateKey, userPrompt)

		inputs := maps.Clone(ns.InputTypes)
		inputs[knowledgeUserPromptTemplateKey] = &vo.TypeInfo{
			Type: vo.DataTypeString,
		}
		sp := newPromptTpl(schema.System, c.SystemPrompt, inputs)
		up := newPromptTpl(schema.User, userPrompt, inputs, withReservedKeys([]string{knowledgeUserPromptTemplateKey}), withAssociateUserInputFields(c.AssociateStartNodeUserInputFields))
		template := newPrompts(sp, up, modelWithInfo)
		templateWithChatHistory := newPromptsWithChatHistory(template, c.ChatHistorySetting, modelWithInfo)

		_ = g.AddChatTemplateNode(templateNodeKey, templateWithChatHistory,
			compose.WithStatePreHandler(func(ctx context.Context, in map[string]any, state llmState) (map[string]any, error) {
				for k, v := range state {
					in[k] = v
				}
				return in, nil
			}))
		_ = g.AddEdge(knowledgeLambdaKey, templateNodeKey)

	} else {
		sp := newPromptTpl(schema.System, c.SystemPrompt, ns.InputTypes)
		up := newPromptTpl(schema.User, userPrompt, ns.InputTypes, withAssociateUserInputFields(c.AssociateStartNodeUserInputFields))
		template := newPrompts(sp, up, modelWithInfo)
		templateWithChatHistory := newPromptsWithChatHistory(template, c.ChatHistorySetting, modelWithInfo)

		_ = g.AddChatTemplateNode(templateNodeKey, templateWithChatHistory)

		_ = g.AddEdge(compose.START, templateNodeKey)
	}

	if len(tools) > 0 {
		m, ok := modelWithInfo.(model.ToolCallingChatModel)
		if !ok {
			return nil, errors.New("requires a ToolCallingChatModel to use with tools")
		}
		reactConfig := react.AgentConfig{
			ToolCallingModel: m,
			ToolsConfig:      compose.ToolsNodeConfig{Tools: tools},
			ModelNodeName:    agentModelName,
			GraphName:        reactGraphName,
		}

		if len(toolsReturnDirectly) > 0 {
			reactConfig.ToolReturnDirectly = make(map[string]struct{}, len(toolsReturnDirectly))
			for k := range toolsReturnDirectly {
				reactConfig.ToolReturnDirectly[k] = struct{}{}
			}
		}

		reactAgent, err := react.NewAgent(ctx, &reactConfig)
		if err != nil {
			return nil, err
		}

		agentNode, opts := reactAgent.ExportGraph()
		opts = append(opts, compose.WithNodeName(reactGraphName))
		_ = g.AddGraphNode(llmNodeKey, agentNode, opts...)
	} else {
		_ = g.AddChatModelNode(llmNodeKey, modelWithInfo)
	}

	_ = g.AddEdge(templateNodeKey, llmNodeKey)

	var outputKey string
	if format == FormatJSON {
		iConvert := func(ctx context.Context, msg *schema.Message) (map[string]any, error) {
			return jsonParse(ctx, msg.Content, ns.OutputTypes)
		}

		convertNode := compose.InvokableLambda(iConvert)

		_ = g.AddLambdaNode(outputConvertNodeKey, convertNode)
	} else {
		if len(ns.OutputTypes) != 1 && len(ns.OutputTypes) != 2 {
			panic("impossible")
		}

		for k, v := range ns.OutputTypes {
			if v.Type != vo.DataTypeString {
				panic("impossible")
			}

			if k == ReasoningOutputKey {
				hasReasoning = true
			} else {
				outputKey = k
			}
		}

		iConvert := func(_ context.Context, msg *schema.Message, _ ...struct{}) (map[string]any, error) {
			out := map[string]any{outputKey: msg.Content}
			if hasReasoning {
				out[ReasoningOutputKey] = getReasoningContent(msg)
			}
			return out, nil
		}

		tConvert := func(_ context.Context, s *schema.StreamReader[*schema.Message], _ ...struct{}) (*schema.StreamReader[map[string]any], error) {
			sr, sw := schema.Pipe[map[string]any](0)

			safego.Go(ctx, func() {
				reasoningDone := false
				for {
					msg, err := s.Recv()
					if err != nil {
						if err == io.EOF {
							sw.Send(map[string]any{
								outputKey: nodes.KeyIsFinished,
							}, nil)
							sw.Close()
							return
						}

						sw.Send(nil, err)
						sw.Close()
						return
					}

					if hasReasoning {
						reasoning := getReasoningContent(msg)
						if len(reasoning) > 0 {
							sw.Send(map[string]any{ReasoningOutputKey: reasoning}, nil)
						}
					}

					if len(msg.Content) > 0 {
						if !reasoningDone && hasReasoning {
							reasoningDone = true
							sw.Send(map[string]any{
								ReasoningOutputKey: nodes.KeyIsFinished,
							}, nil)
						}
						sw.Send(map[string]any{outputKey: msg.Content}, nil)
					}
				}
			})

			return sr, nil
		}

		convertNode, err := compose.AnyLambda(iConvert, nil, nil, tConvert)
		if err != nil {
			return nil, err
		}

		_ = g.AddLambdaNode(outputConvertNodeKey, convertNode)
	}

	_ = g.AddEdge(llmNodeKey, outputConvertNodeKey)
	_ = g.AddEdge(outputConvertNodeKey, compose.END)

	requireCheckpoint := c.RequireCheckpoint()

	var compileOpts []compose.GraphCompileOption
	if requireCheckpoint {
		compileOpts = append(compileOpts, compose.WithCheckPointStore(workflow.GetRepository()))
	}
	compileOpts = append(compileOpts, compose.WithGraphName("workflow_llm_node_graph"))

	r, err := g.Compile(ctx, compileOpts...)
	if err != nil {
		return nil, err
	}

	llm := &LLM{
		r:                  r,
		outputFormat:       format,
		requireCheckpoint:  requireCheckpoint,
		fullSources:        ns.FullSources,
		chatHistorySetting: c.ChatHistorySetting,
		nodeKey:            ns.Key,
		outputKey:          outputKey,
	}

	return llm, nil
}

func (c *Config) RequireCheckpoint() bool {
	if c.FCParam != nil {
		if c.FCParam.WorkflowFCParam != nil {
			if len(c.FCParam.WorkflowFCParam.WorkflowList) > 0 {
				return true
			}
		}

		if c.FCParam.PluginFCParam != nil {
			if len(c.FCParam.PluginFCParam.PluginList) > 0 {
				return true
			}
		}
	}

	return false
}

func (c *Config) FieldStreamType(path compose.FieldPath, ns *schema2.NodeSchema,
	sc *schema2.WorkflowSchema) (schema2.FieldStreamType, error) {
	if !sc.RequireStreaming() {
		return schema2.FieldNotStream, nil
	}

	if len(path) != 1 {
		return schema2.FieldNotStream, nil
	}

	outputs := ns.OutputTypes
	if len(outputs) != 1 && len(outputs) != 2 {
		return schema2.FieldNotStream, nil
	}

	var outputKey string
	for key, output := range outputs {
		if output.Type != vo.DataTypeString {
			return schema2.FieldNotStream, nil
		}

		if key != ReasoningOutputKey {
			if len(outputKey) > 0 {
				return schema2.FieldNotStream, nil
			}
			outputKey = key
		}
	}

	field := path[0]
	if field == ReasoningOutputKey || field == outputKey {
		return schema2.FieldIsStream, nil
	}

	return schema2.FieldNotStream, nil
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

func toRetrievalSearchType(s int64) (knowledge.SearchType, error) {
	switch s {
	case 0:
		return knowledge.SearchTypeSemantic, nil
	case 1:
		return knowledge.SearchTypeHybrid, nil
	case 20:
		return knowledge.SearchTypeFullText, nil
	default:
		return 0, fmt.Errorf("invalid retrieval search type %v", s)
	}
}

type LLM struct {
	r                  compose.Runnable[map[string]any, map[string]any]
	outputFormat       Format
	requireCheckpoint  bool
	fullSources        map[string]*schema2.SourceInfo
	chatHistorySetting *vo.ChatHistorySetting
	nodeKey            vo.NodeKey
	outputKey          string
}

const (
	rawOutputKey = "llm_raw_output_%s"
	warningKey   = "llm_warning_%s"
)

func jsonParse(ctx context.Context, data string, schema_ map[string]*vo.TypeInfo) (map[string]any, error) {
	data = nodes.ExtractJSONString(data)

	var result map[string]any

	err := sonic.UnmarshalString(data, &result)
	if err != nil {
		c := execute.GetExeCtx(ctx)
		if c != nil {
			logs.CtxErrorf(ctx, "failed to parse json: %v, data: %s", err, data)
			rawOutputK := fmt.Sprintf(rawOutputKey, c.NodeCtx.NodeKey)
			warningK := fmt.Sprintf(warningKey, c.NodeCtx.NodeKey)
			ctxcache.Store(ctx, rawOutputK, data)
			ctxcache.Store(ctx, warningK, vo.WrapWarn(errno.ErrLLMStructuredOutputParseFail, err))
			return map[string]any{}, nil
		}

		return nil, err
	}

	r, ws, err := nodes.ConvertInputs(ctx, result, schema_)
	if err != nil {
		return nil, vo.WrapError(errno.ErrLLMStructuredOutputParseFail, err)
	}

	if ws != nil {
		logs.CtxWarnf(ctx, "convert inputs warnings: %v", *ws)
	}

	return r, nil
}

type llmOptions struct {
	toolWorkflowContainer *execute.StreamContainer
}

func WithToolWorkflowStreamContainer(container *execute.StreamContainer) nodes.NodeOption {
	return nodes.WrapImplSpecificOptFn(func(o *llmOptions) {
		o.toolWorkflowContainer = container
	})
}

type llmState = map[string]any

const agentModelName = "agent_model"

func (l *LLM) prepare(ctx context.Context, _ map[string]any, opts ...nodes.NodeOption) (
	composeOpts []compose.Option, resumingEvent *entity.InterruptEvent, err error) {
	c := execute.GetExeCtx(ctx)
	if c != nil {
		resumingEvent = c.NodeCtx.ResumingEvent
	}

	if c != nil && c.RootCtx.ResumeEvent != nil {
		// check if we are not resuming, but previously interrupted. Interrupt immediately.
		if resumingEvent == nil {
			var previouslyInterrupted bool
			err = compose.ProcessState(ctx, func(ctx context.Context, state nodes.IntermediateResultStore) error {
				previousToolES := state.GetIntermediateResult(c.NodeKey)
				previouslyInterrupted = len(previousToolES) > 0
				return nil
			})
			if err != nil {
				return
			}

			if previouslyInterrupted {
				err = compose.InterruptAndRerun
				return
			}
		}
	}

	if l.requireCheckpoint && c != nil {
		checkpointID := fmt.Sprintf("%d_%s", c.RootCtx.RootExecuteID, c.NodeCtx.NodeKey)
		composeOpts = append(composeOpts, compose.WithCheckPointID(checkpointID))
	}

	options := nodes.GetCommonOptions(&nodes.NodeOptions{}, opts...)

	composeOpts = append(composeOpts, options.GetOptsForNested()...)

	if resumingEvent != nil {
		var (
			resumeData string
			allIEs     map[string]int64
		)

		_ = compose.ProcessState(ctx, func(_ context.Context, state nodes.IntermediateResultStore) error {
			existingIEs := state.GetIntermediateResult(l.nodeKey)
			allIEs = make(map[string]int64, len(existingIEs))
			for toolCallID, exeID := range existingIEs {
				allIEs[toolCallID] = exeID.(int64)
			}
			delete(existingIEs, resumingEvent.ToolInterruptEvent.ToolCallID)
			state.SetIntermediateResult(l.nodeKey, existingIEs)
			return nil
		})
		_ = compose.ProcessState(ctx, func(ctx context.Context, state nodes.InterruptEventStore) error {
			resumeData, _ = state.GetAndClearResumeData(c.NodeKey)
			return nil
		})

		composeOpts = append(composeOpts, compose.WithToolsNodeOption(
			compose.WithToolOption(
				execute.WithResume(&entity.ResumeRequest{
					ExecuteID:  resumingEvent.ToolInterruptEvent.ExecuteID,
					EventID:    resumingEvent.ToolInterruptEvent.ID,
					ResumeData: resumeData,
				}, allIEs))))

		chatModelHandler := callbacks2.NewHandlerHelper().ChatModel(&callbacks2.ModelCallbackHandler{
			OnStart: func(ctx context.Context, runInfo *callbacks.RunInfo, input *model.CallbackInput) context.Context {
				if runInfo.Name != agentModelName {
					return ctx
				}

				// react agent loops back to chat model after resuming,
				// pop the previous interrupt event immediately
				ie, deleted, e := workflow.GetRepository().PopFirstInterruptEvent(ctx, c.RootExecuteID)
				if e != nil {
					logs.CtxErrorf(ctx, "failed to pop first interrupt event on react agent chatmodel start: %v", err)
					return ctx
				}

				if !deleted {
					logs.CtxErrorf(ctx, "failed to pop first interrupt event on react agent chatmodel start: not deleted")
					return ctx
				}

				if ie.ID != resumingEvent.ID {
					logs.CtxErrorf(ctx, "failed to pop first interrupt event on react agent chatmodel start, "+
						"deleted ID: %d, resumingEvent ID: %d", ie.ID, resumingEvent.ID)
					return ctx
				}

				c.RootCtx.ResumeEvent.Popped = true

				return ctx
			},
		}).Handler()

		composeOpts = append(composeOpts, compose.WithCallbacks(chatModelHandler))
	}

	if c != nil {
		exeCfg := c.ExeCfg
		composeOpts = append(composeOpts, compose.WithToolsNodeOption(compose.WithToolOption(execute.WithExecuteConfig(exeCfg))))
	}

	llmOpts := nodes.GetImplSpecificOptions(&llmOptions{}, opts...)
	if container := llmOpts.toolWorkflowContainer; container != nil {
		composeOpts = append(composeOpts, compose.WithToolsNodeOption(compose.WithToolOption(
			execute.WithParentStreamContainer(container))))
	}

	var resolvedSources map[string]*schema2.SourceInfo
	err = compose.ProcessState(ctx, func(_ context.Context, state nodes.DynamicStreamContainer) error {
		resolvedSources = state.GetFullSources(l.nodeKey)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	var nodeKey vo.NodeKey
	if c != nil && c.NodeCtx != nil {
		nodeKey = c.NodeCtx.NodeKey
	}
	ctxcache.Store(ctx, fmt.Sprintf(sourceKey, nodeKey), resolvedSources)

	return composeOpts, resumingEvent, nil
}

func (l *LLM) handleInterrupt(ctx context.Context, err error, resumingEvent *entity.InterruptEvent) error {
	info, ok := compose.ExtractInterruptInfo(err)
	if !ok {
		return err
	}

	info = info.SubGraphs["llm"] // 'llm' is the node key of the react agent
	var extra any
	for i := range info.RerunNodesExtra {
		extra = info.RerunNodesExtra[i]
		break
	}

	toolsNodeExtra, ok := extra.(*compose.ToolsInterruptAndRerunExtra)
	if !ok {
		return fmt.Errorf("llm rerun node extra type expected to be ToolsInterruptAndRerunExtra, actual: %T", extra)
	}
	id, err := workflow.GetRepository().GenID(ctx)
	if err != nil {
		return err
	}

	var (
		previousInterruptedCallID string
		highPriorityEvent         *entity.ToolInterruptEvent
	)
	if resumingEvent != nil {
		previousInterruptedCallID = resumingEvent.ToolInterruptEvent.ToolCallID
	}

	c := execute.GetExeCtx(ctx)

	toolIEs := make([]*entity.ToolInterruptEvent, 0, len(toolsNodeExtra.RerunExtraMap))
	for callID := range toolsNodeExtra.RerunExtraMap {
		subIE, ok := toolsNodeExtra.RerunExtraMap[callID].(*entity.ToolInterruptEvent)
		if !ok {
			return fmt.Errorf("llm rerun node extra type expected to be ToolInterruptEvent, actual: %T", extra)
		}

		if subIE.ExecuteID == 0 {
			subIE.ExecuteID = c.RootExecuteID
		}

		toolIEs = append(toolIEs, subIE)
		if subIE.ToolCallID == previousInterruptedCallID {
			highPriorityEvent = subIE
		}
	}

	ie := &entity.InterruptEvent{
		ID:        id,
		NodeKey:   c.NodeKey,
		NodeType:  entity.NodeTypeLLM,
		NodeTitle: c.NodeName,
		NodeIcon:  entity.NodeMetaByNodeType(entity.NodeTypeLLM).IconURI,
		EventType: entity.InterruptEventLLM,
	}

	if highPriorityEvent != nil {
		ie.ToolInterruptEvent = highPriorityEvent
	} else {
		ie.ToolInterruptEvent = toolIEs[0]
	}

	callID2ExeID := make(map[string]any, len(toolIEs))
	for i := range toolIEs {
		callID2ExeID[toolIEs[i].ToolCallID] = toolIEs[i].ExecuteID
	}
	_ = compose.ProcessState(ctx, func(ctx context.Context, state nodes.IntermediateResultStore) error {
		previous := state.GetIntermediateResult(l.nodeKey)
		for k, v := range previous {
			if _, ok := callID2ExeID[k]; !ok {
				callID2ExeID[k] = v
			}
		}
		state.SetIntermediateResult(l.nodeKey, callID2ExeID)
		return nil
	})

	return compose.NewInterruptAndRerunErr(ie)
}

func (l *LLM) Invoke(ctx context.Context, in map[string]any, opts ...nodes.NodeOption) (out map[string]any, err error) {
	composeOpts, resumingEvent, err := l.prepare(ctx, in, opts...)
	if err != nil {
		return nil, err
	}

	out, err = l.r.Invoke(ctx, in, composeOpts...)
	if err != nil {
		err = l.handleInterrupt(ctx, err, resumingEvent)
		return nil, err
	}

	return out, nil
}

func (l *LLM) Stream(ctx context.Context, in map[string]any, opts ...nodes.NodeOption) (out *schema.StreamReader[map[string]any], err error) {
	composeOpts, resumingEvent, err := l.prepare(ctx, in, opts...)
	if err != nil {
		return nil, err
	}

	out, err = l.r.Stream(ctx, in, composeOpts...)
	if err != nil {
		err = l.handleInterrupt(ctx, err, resumingEvent)
		return nil, err
	}

	return out, nil
}

func (l *LLM) ToCallbackInput(ctx context.Context, input map[string]any) (
	*nodes.StructuredCallbackInput, error) {
	if l.chatHistorySetting == nil || !l.chatHistorySetting.EnableChatHistory {
		return &nodes.StructuredCallbackInput{Input: input, Extra: knowledgeCallbackExtra(ctx)}, nil
	}

	var messages []*crossmessage.WfMessage
	var scMessages []*schema.Message
	var sectionID *int64
	execCtx := execute.GetExeCtx(ctx)
	if execCtx != nil {
		messages = execCtx.ExeCfg.ConversationHistory
		scMessages = execCtx.ExeCfg.ConversationHistorySchemaMessages
		sectionID = execCtx.ExeCfg.SectionID
	}

	ret := map[string]any{
		"chatHistory": []any{},
	}
	maps.Copy(ret, input)

	if len(messages) == 0 {
		return &nodes.StructuredCallbackInput{Input: ret, Extra: knowledgeCallbackExtra(ctx)}, nil
	}

	if sectionID != nil {
		sectionIDVal := atomic.LoadInt64(sectionID)
		if sectionIDVal != 0 && messages[0] != nil && messages[0].SectionID != 0 && messages[0].SectionID != sectionIDVal {
			return &nodes.StructuredCallbackInput{Input: ret, Extra: knowledgeCallbackExtra(ctx)}, nil
		}
	}

	maxRounds := int(l.chatHistorySetting.ChatHistoryRound)
	if execCtx != nil && execCtx.ExeCfg.MaxHistoryRounds != nil && *execCtx.ExeCfg.MaxHistoryRounds > 0 {
		if maxRounds <= 0 || int(*execCtx.ExeCfg.MaxHistoryRounds) < maxRounds {
			maxRounds = int(*execCtx.ExeCfg.MaxHistoryRounds)
		}
	}
	count := 0
	startIdx := 0
	if maxRounds > 0 {
		for i := len(messages) - 1; i >= 0; i-- {
			if messages[i].Role == schema.User {
				count++
			}
			if count >= maxRounds {
				startIdx = i
				break
			}
		}
	}

	var historyMessages []any
	for _, msg := range messages[startIdx:] {
		content, err := nodes.ConvertMessageToString(ctx, msg)
		if err != nil {
			logs.CtxWarnf(ctx, "failed to convert message to string: %v", err)
			continue
		}
		historyMessages = append(historyMessages, map[string]any{
			"role":    string(msg.Role),
			"content": content,
		})
	}
	scStartIdx := startIdx
	if scStartIdx > len(scMessages) {
		scStartIdx = len(scMessages)
	}
	ctxcache.Store(ctx, chatHistoryKey, scMessages[scStartIdx:])

	ret["chatHistory"] = historyMessages
	return &nodes.StructuredCallbackInput{Input: ret, Extra: knowledgeCallbackExtra(ctx)}, nil
}

func (l *LLM) ToCallbackOutput(ctx context.Context, output map[string]any) (*nodes.StructuredCallbackOutput, error) {
	c := execute.GetExeCtx(ctx)
	if c == nil {
		return &nodes.StructuredCallbackOutput{
			Output:    output,
			RawOutput: ptr.Of(output[l.outputKey].(string)),
		}, nil
	}
	rawOutputK := fmt.Sprintf(rawOutputKey, c.NodeKey)
	warningK := fmt.Sprintf(warningKey, c.NodeKey)
	rawOutput, found := ctxcache.Get[string](ctx, rawOutputK)
	if !found {
		structuredOut := &nodes.StructuredCallbackOutput{
			Output: output,
		}

		if _, ok := output[l.outputKey]; ok {
			structuredOut.RawOutput = ptr.Of(output[l.outputKey].(string))
		}

		return structuredOut, nil
	}

	warning, found := ctxcache.Get[vo.WorkflowError](ctx, warningK)
	if !found {
		return &nodes.StructuredCallbackOutput{
			Output:    output,
			RawOutput: ptr.Of(rawOutput),
		}, nil
	}

	structuredOut := &nodes.StructuredCallbackOutput{
		Output:    output,
		RawOutput: ptr.Of(rawOutput),
		Error:     warning,
	}

	reasoning, ok := output[ReasoningOutputKey]
	if ok {
		structuredOut.Extra = map[string]any{
			ReasoningOutputKey: reasoning,
		}
	}

	return structuredOut, nil
}

func injectKnowledgeRetrieve(g *compose.Graph[map[string]any, map[string]any], cfg *KnowledgeRecallConfig) error {
	_ = g.AddLambdaNode(knowledgeLambdaKey, compose.InvokableLambda(func(ctx context.Context, in map[string]any) (map[string]any, error) {
		execCtx := execute.GetExeCtx(ctx)
		if execCtx == nil || execCtx.ExeCfg.SpaceID <= 0 {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "missing execute context or space_id in LLM knowledge retrieval"))
		}
		query := resolveKnowledgeQuery(ctx, in, cfg.AssociateKeys)
		if strings.TrimSpace(query) == "" {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "resolved knowledge retrieval query is empty"))
		}

		var strategy *knowledge.RetrievalStrategy
		noRecallMode := NoReCallReplyModeOfDefault
		var noRecallPrompt string
		if cfg.RetrievalStrategy != nil {
			strategy = cfg.RetrievalStrategy.RetrievalStrategy
			noRecallMode = cfg.RetrievalStrategy.NoReCallReplyMode
			noRecallPrompt = cfg.RetrievalStrategy.NoReCallReplyCustomizePrompt
		}

		isDraftRun := execCtx.ExeCfg.From == workflowModel.FromDraft
		var draftTargets, relTargets []knowledge.RetrieveTarget
		for _, t := range cfg.Targets {
			if t.Version == "draft" {
				if !isDraftRun {
					return nil, errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg", "draft knowledge selector is not allowed in published workflow"))
				}
				draftTargets = append(draftTargets, t)
			} else {
				if !isDraftRun && (t.Version == "" || t.Version == "latest") {
					return nil, errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg", "unresolved knowledge selector in published LLM node"))
				}
				relTargets = append(relTargets, t)
			}
		}

		var slicesFound []*knowledge.RetrieveSlice
		var traceItems []map[string]any
		collect := func(resp *knowledge.RetrieveResponse, mode string) {
			if resp == nil {
				return
			}
			for _, rs := range resp.RetrieveSlices {
				if rs != nil && rs.Slice != nil {
					slicesFound = append(slicesFound, rs)
				}
			}
			for _, rt := range resp.Resolved {
				traceItems = append(traceItems, map[string]any{
					"knowledge_id": strconv.FormatInt(rt.KnowledgeID, 10), "version": rt.Version,
					"release_id": strconv.FormatInt(rt.ReleaseID, 10), "manifest_hash": rt.ManifestHash, "mode": mode,
				})
			}
		}
		if len(draftTargets) > 0 {
			r, err := crossknowledge.DefaultSVC().RetrieveDraft(ctx, &knowledge.RetrieveRequest{
				SpaceID: execCtx.ExeCfg.SpaceID, Targets: draftTargets, Query: query, Strategy: strategy,
			})
			if err != nil {
				return nil, err
			}
			collect(r, "draft")
		}
		if len(relTargets) > 0 {
			r, err := crossknowledge.DefaultSVC().Retrieve(ctx, &knowledge.RetrieveRequest{
				SpaceID: execCtx.ExeCfg.SpaceID, Targets: relTargets, Query: query, Strategy: strategy,
			})
			if err != nil {
				return nil, err
			}
			collect(r, "release")
		}

		// 跨 draft/release 合并后按 Score 稳定排序并截断到 TopK（TopK 语义与检索节点一致）
		topK := int64(5)
		if cfg.RetrievalStrategy != nil && cfg.RetrievalStrategy.RetrievalStrategy != nil && cfg.RetrievalStrategy.RetrievalStrategy.TopK != nil {
			topK = *cfg.RetrievalStrategy.RetrievalStrategy.TopK
		}
		sort.SliceStable(slicesFound, func(i, j int) bool {
			if slicesFound[i].Score != slicesFound[j].Score {
				return slicesFound[i].Score > slicesFound[j].Score
			}
			return slicesFound[i].Slice.ID < slicesFound[j].Slice.ID
		})
		if int64(len(slicesFound)) > topK {
			slicesFound = slicesFound[:topK]
		}

		if len(slicesFound) == 0 && noRecallMode == NoReCallReplyModeOfDefault {
			ctxcache.Store(ctx, llmKnowledgeTraceKey, map[string]any{"query": query, "resolved": traceItems, "hit_count": 0, "slice_ids": []int64{}})
			return map[string]any{knowledgeUserPromptTemplateKey: ""}, nil
		}

		var sb strings.Builder
		if len(slicesFound) == 0 && noRecallMode == NoReCallReplyModeOfCustomize {
			sb.WriteString("recall slice 1: \n")
			sb.WriteString(noRecallPrompt + "\n")
		}
		sids := make([]int64, 0, len(slicesFound))
		for idx, m := range slicesFound {
			sids = append(sids, m.Slice.ID)
			// 送 LLM 用 ContextContent（含标题路径与上下文邻窗）+ Content（含 <img>），表格类内容优先完整 ContextContent
			body := m.ContextContent
			if body == "" {
				body = m.Content
			}
			sb.WriteString(fmt.Sprintf("recall slice %d:\n%s\n", idx+1, body))
		}
		ctxcache.Store(ctx, llmKnowledgeTraceKey, map[string]any{"query": query, "resolved": traceItems, "hit_count": len(slicesFound), "slice_ids": sids})
		return map[string]any{
			knowledgeUserPromptTemplateKey: fmt.Sprintf(knowledgeUserPromptTemplate, sb.String()),
		}, nil
	}))
	return g.AddEdge(compose.START, knowledgeLambdaKey)
}

const llmKnowledgeTraceKey = "llm_knowledge_trace"

func resolveKnowledgeQuery(ctx context.Context, in map[string]any, associateKeys []string) string {
	if execCtx := execute.GetExeCtx(ctx); execCtx != nil {
		if execCtx.ExeCfg.UserMessage != nil && strings.TrimSpace(execCtx.ExeCfg.UserMessage.Content) != "" {
			return strings.TrimSpace(execCtx.ExeCfg.UserMessage.Content)
		}
		for i := len(execCtx.ExeCfg.ConversationHistory) - 1; i >= 0; i-- {
			m := execCtx.ExeCfg.ConversationHistory[i]
			if m != nil && m.Role == schema.User { // llm.go 的 schema 即 eino schema 包，schema.User 在第 1357 行已用
				if s, err := nodes.ConvertMessageToString(ctx, m); err == nil && strings.TrimSpace(s) != "" {
					return strings.TrimSpace(s)
				}
			}
		}
	}
	// 非 ChatFlow（普通 Workflow）：按 AssociateStartNodeUserInputFields 排序键依次找字符串输入
	for _, k := range associateKeys {
		if s, ok := in[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	for _, key := range []string{"query", "Query", "input", "question"} {
		if s, ok := in[key].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	// 最后兜底：in 中所有非保留字符串键排序后的第一个非空值（排除 prompt/template 长文本键）
	keys := make([]string, 0, len(in))
	for k := range in {
		if k != knowledgeUserPromptTemplateKey {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		if s, ok := in[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func knowledgeCallbackExtra(ctx context.Context) map[string]any {
	if trace, ok := ctxcache.Get[map[string]any](ctx, llmKnowledgeTraceKey); ok {
		return map[string]any{"knowledge_trace": trace}
	}
	return nil
}
