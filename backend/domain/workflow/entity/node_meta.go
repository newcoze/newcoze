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

package entity

import (
	"fmt"
	"strconv"
)

type NodeType string

func (nt NodeType) IDStr() string {
	m := NodeMetaByNodeType(nt)
	if m == nil {
		return ""
	}
	return fmt.Sprintf("%d", m.ID)
}

func IDStrToNodeType(s string) NodeType {
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return ""
	}
	for _, m := range NodeTypeMetas {
		if m.ID == id {
			return m.Key
		}
	}
	return ""
}

type NodeTypeMeta struct {
	ID              int64
	Key             NodeType
	DisplayKey      string
	Name            string `json:"name"`
	Category        string `json:"category"`
	Color           string `json:"color"`
	Desc            string `json:"desc"`
	IconURI         string `json:"icon_uri"`
	SupportBatch    bool   `json:"support_batch"`
	Disabled        bool   `json:"disabled,omitempty"`
	EnUSName        string `json:"en_us_name,omitempty"`
	EnUSDescription string `json:"en_us_description,omitempty"`

	ExecutableMeta
}

func (ntm *NodeTypeMeta) GetDisplayKey() string {
	if len(ntm.DisplayKey) > 0 {
		return ntm.DisplayKey
	}

	return string(ntm.Key)
}

type Category struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	EnUSName string `json:"en_us_name"`
}

type ExecutableMeta struct {
	IsComposite      bool  `json:"is_composite,omitempty"`
	DefaultTimeoutMS int64 `json:"default_timeout_ms,omitempty"` // default timeout in milliseconds, 0 means no timeout
	PreFillZero      bool  `json:"pre_fill_zero,omitempty"`
	PostFillNil      bool  `json:"post_fill_nil,omitempty"`
	MayUseChatModel  bool  `json:"may_use_chat_model,omitempty"`
	InputSourceAware bool  `json:"input_source_aware,omitempty"` // whether this node needs to know the runtime status of its input sources

	// IncrementalOutput indicates that the node's output is intended for progressive, user-facing streaming.
	// This distinguishes nodes that actually stream text to the user (e.g., 'Exit', 'Output')
	//from those that are merely capable of streaming internally (defined by StreamingParadigms),
	// In essence, nodes with IncrementalOutput are a subset of those defined in StreamingParadigms.
	// When set to true, stream chunks from the node are persisted in real-time and can be fetched by get_process.
	IncrementalOutput bool `json:"incremental_output,omitempty"`

	// UseCtxCache indicates that the node would require a newly initialized ctx cache for each invocation.
	// example use cases:
	// - write warnings to the ctx cache during Invoke, and read from the ctx within Callback output converter
	UseCtxCache bool `json:"use_ctx_cache,omitempty"`

	// PersistInputOnInterrupt indicates that the workflow execution should persist this node's input
	// on interrupt, and restore the input on resume.
	// example use cases:
	// - NodeTypeQuestionAnswer stores input in checkpoint,
	//   so during resume it could access info such as user-defined extra prompt.
	// - NodeTypeBatch stores input in checkpoint,
	//   so during resume it could access the input arrays.
	PersistInputOnInterrupt bool `json:"persist_input_on_interrupt,omitempty"`

	// BlockEndStream indicates the node will block end stream until all stream chunks are received.
	// If not set and the node's output is stream, control will transfer to successor as
	// soon as the end stream itself is created.
	BlockEndStream bool `json:"block_end_stream,omitempty"`

	// UseDatabase indicates the node REQUIRES an external datasource connection to work,
	// and MUST have a non-empty vo.Node.Data.Inputs.DatasourceRef in Canvas.
	UseDatabase bool `json:"use_database,omitempty"`

	// UseKnowledge indicates the node REQUIRES a Knowledge dataset to work,
	// and MUST have non-empty config value of vo.Node.Data.Inputs.DatasetParam[0].
	// Newcoze will copy/move the specified Knowledge Dataset when copying/moving workflows.
	UseKnowledge bool `json:"use_knowledge,omitempty"`

	// UsePlugin indicates the node REQUIRES a Plugin to work,
	// and MUST have non-empty config value of vo.Node.Data.Inputs.PluginAPIParam.
	// Newcoze will copy/move the specified Plugin when copying/moving workflows.
	UsePlugin bool `json:"use_plugin,omitempty"`
}

type PluginNodeMeta struct {
	PluginID int64    `json:"plugin_id"`
	NodeType NodeType `json:"node_type"`
	Category string   `json:"category"`
	ApiID    int64    `json:"api_id"`
	ApiName  string   `json:"api_name"`
	Name     string   `json:"name"`
	Desc     string   `json:"desc"`
	IconURL  string   `json:"icon_url"`
}

type PluginCategoryMeta struct {
	PluginCategoryMeta int64    `json:"plugin_category_meta"`
	NodeType           NodeType `json:"node_type"`
	Category           string   `json:"category"`
	Name               string   `json:"name"`
	OnlyOfficial       bool     `json:"only_official"`
	IconURL            string   `json:"icon_url"`
}

const (
	NodeTypeVariableAggregator         NodeType = "VariableAggregator"
	NodeTypeIntentDetector             NodeType = "IntentDetector"
	NodeTypeTextProcessor              NodeType = "TextProcessor"
	NodeTypeHTTPRequester              NodeType = "HTTPRequester"
	NodeTypeLoop                       NodeType = "Loop"
	NodeTypeContinue                   NodeType = "Continue"
	NodeTypeBreak                      NodeType = "Break"
	NodeTypeVariableAssigner           NodeType = "VariableAssigner"
	NodeTypeVariableAssignerWithinLoop NodeType = "VariableAssignerWithinLoop"
	NodeTypeQuestionAnswer             NodeType = "QuestionAnswer"
	NodeTypeInputReceiver              NodeType = "InputReceiver"
	NodeTypeOutputEmitter              NodeType = "OutputEmitter"
	NodeTypeDatabaseCustomSQL          NodeType = "DatabaseCustomSQL"
	NodeTypeDatabaseQuery              NodeType = "DatabaseQuery"
	NodeTypeDatabaseInsert             NodeType = "DatabaseInsert"
	NodeTypeDatabaseDelete             NodeType = "DatabaseDelete"
	NodeTypeDatabaseUpdate             NodeType = "DatabaseUpdate"
	NodeTypeKnowledgeRetriever         NodeType = "KnowledgeRetriever"
	NodeTypeEntry                      NodeType = "Entry"
	NodeTypeExit                       NodeType = "Exit"
	NodeTypeCodeRunner                 NodeType = "CodeRunner"
	NodeTypePlugin                     NodeType = "Plugin"
	NodeTypeCreateConversation         NodeType = "CreateConversation"
	NodeTypeConversationList           NodeType = "ConversationList"
	NodeTypeMessageList                NodeType = "MessageList"
	NodeTypeCreateMessage              NodeType = "CreateMessage"
	NodeTypeEditMessage                NodeType = "EditMessage"
	NodeTypeDeleteMessage              NodeType = "DeleteMessage"
	NodeTypeLambda                     NodeType = "Lambda"
	NodeTypeLLM                        NodeType = "LLM"
	NodeTypeAgent                      NodeType = "Agent"
	NodeTypeSelector                   NodeType = "Selector"
	NodeTypeBatch                      NodeType = "Batch"
	NodeTypeSubWorkflow                NodeType = "SubWorkflow"
	NodeTypeJsonSerialization          NodeType = "JsonSerialization"
	NodeTypeJsonDeserialization        NodeType = "JsonDeserialization"
	NodeTypeConversationUpdate         NodeType = "ConversationUpdate"
	NodeTypeConversationDelete         NodeType = "ConversationDelete"
	NodeTypeClearConversationHistory   NodeType = "ClearConversationHistory"
	NodeTypeConversationHistory        NodeType = "ConversationHistory"
	NodeTypeComment                    NodeType = "Comment"
)

const (
	EntryNodeKey = "100001"
	ExitNodeKey  = "900001"
)

var Categories = []Category{
	{
		Key:      "", // this is the default category. some of the most important nodes belong here, such as LLM, plugin, sub-workflow
		Name:     "",
		EnUSName: "",
	},
	{
		Key:      "logic",
		Name:     "业务逻辑",
		EnUSName: "Logic",
	},
	{
		Key:      "input&output",
		Name:     "输入&输出",
		EnUSName: "Input&Output",
	},
	{
		Key:      "database",
		Name:     "数据库",
		EnUSName: "Database",
	},
	{
		Key:      "data",
		Name:     "知识库&数据",
		EnUSName: "Data",
	},
	{
		Key:      "image",
		Name:     "图像处理",
		EnUSName: "Image",
	},
	{
		Key:      "audio&video",
		Name:     "音视频处理",
		EnUSName: "Audio&Video",
	},
	{
		Key:      "utilities",
		Name:     "组件",
		EnUSName: "Utilities",
	},
	{
		Key:      "conversation_management",
		Name:     "会话管理",
		EnUSName: "Conversation management",
	},
	{
		Key:      "conversation_history",
		Name:     "会话历史",
		EnUSName: "Conversation history",
	},
	{
		Key:      "message",
		Name:     "消息",
		EnUSName: "Message",
	},
}

// NodeTypeMetas holds the metadata for all available node types.
// It is initialized with built-in node types and potentially extended by loading from external sources.
var NodeTypeMetas = map[NodeType]*NodeTypeMeta{
	NodeTypeEntry: {
		ID:           1,
		Key:          NodeTypeEntry,
		DisplayKey:   "Start",
		Name:         "开始",
		Category:     "input&output",
		Desc:         "定义流程启动所需的输入参数，对应 SDK 与 OpenAPI 调用时传入的请求入参",
		Color:        "#5C62FF",
		IconURI:      "default_icon/workflow_icon/icon-start.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PostFillNil: true,
		},
		EnUSName:        "Start",
		EnUSDescription: "Defines the input parameters required to start the flow, matching the request parameters passed by SDK and OpenAPI callers.",
	},
	NodeTypeExit: {
		ID:           2,
		Key:          NodeTypeExit,
		DisplayKey:   "End",
		Name:         "结束",
		Category:     "input&output",
		Desc:         "定义流程执行完成后的返回数据或最终回复，作为 SDK 与 OpenAPI 调用的响应结果输出",
		Color:        "#5C62FF",
		IconURI:      "default_icon/workflow_icon/icon-end.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero:       true,
			InputSourceAware:  true,
			IncrementalOutput: true,
		},
		EnUSName:        "End",
		EnUSDescription: "Defines the structured output variables or final reply returned to SDK and OpenAPI callers when the flow finishes.",
	},
	NodeTypeLLM: {
		ID:           3,
		Key:          NodeTypeLLM,
		DisplayKey:   "LLM",
		Name:         "大模型",
		Category:     "",
		Desc:         "基于模型分组调用大语言模型，结合上下文变量与提示词完成文本生成、提取或推理",
		Color:        "#5C62FF",
		IconURI:      "default_icon/workflow_icon/icon-llm.jpg",
		SupportBatch: true,
		ExecutableMeta: ExecutableMeta{
			PreFillZero:      true,
			PostFillNil:      true,
			InputSourceAware: true,
			MayUseChatModel:  true,
			UseCtxCache:      true,
		},
		EnUSName:        "LLM",
		EnUSDescription: "Calls a large language model via a Model Group using variables and prompts for generation, extraction, or reasoning.",
	},
	NodeTypeAgent: {
		ID:           68,
		Key:          NodeTypeAgent,
		DisplayKey:   "Agent",
		Name:         "Agent",
		Category:     "",
		Desc:         "支持自主规划与多轮执行的智能体节点，可按需加载技能（Skills）、读取只读文件库、检索知识库并调用 MCP 工具完成复杂任务",
		Color:        "#7C3AED",
		IconURI:      "default_icon/workflow_icon/icon-agent.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero:             true,
			PostFillNil:             true,
			InputSourceAware:        true,
			MayUseChatModel:         true,
			UseCtxCache:             true,
			PersistInputOnInterrupt: true,
		},
		EnUSName:        "Agent",
		EnUSDescription: "Autonomous multi-turn agent node that plans steps and loads Skills, reads File Libraries, retrieves Knowledge Bases, and invokes MCP Tools on demand.",
	},
	NodeTypePlugin: {
		ID:           4,
		Key:          NodeTypePlugin,
		DisplayKey:   "Api",
		Name:         "MCP 工具",
		Category:     "",
		Desc:         "调用工作空间已接入的远程 MCP 服务工具，查询外部业务系统数据或执行特定操作",
		Color:        "#CA61FF",
		IconURI:      "default_icon/workflow_icon/icon-plugin.jpg",
		SupportBatch: true,
		ExecutableMeta: ExecutableMeta{
			PreFillZero: true,
			PostFillNil: true,
			UsePlugin:   true,
		},
		EnUSName:        "MCP Tool",
		EnUSDescription: "Invokes a tool from a connected remote MCP server in the workspace to query external systems or execute business actions.",
	},
	NodeTypeCodeRunner: {
		ID:           5,
		Key:          NodeTypeCodeRunner,
		DisplayKey:   "Code",
		Name:         "代码",
		Category:     "logic",
		Desc:         "在隔离沙箱中运行自定义 Python 或 JavaScript 代码，灵活转换、校验或计算流程变量",
		Color:        "#00B2B2",
		IconURI:      "default_icon/workflow_icon/icon-code.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero: true,
			PostFillNil: true,
			UseCtxCache: true,
		},
		EnUSName:        "Code",
		EnUSDescription: "Runs custom Python or JavaScript in an isolated sandbox to transform, validate, or compute workflow variables.",
	},
	NodeTypeKnowledgeRetriever: {
		ID:           6,
		Key:          NodeTypeKnowledgeRetriever,
		DisplayKey:   "Dataset",
		Name:         "知识库检索",
		Category:     "data",
		Desc:         "从已发布的内置知识库或外部知识库中召回与查询最相关的参考片段，供后续节点生成有据可依的回答",
		Color:        "#FF811A",
		IconURI:      "default_icon/workflow_icon/icon-knowledge-query.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero:  true,
			PostFillNil:  true,
			UseCtxCache:  true,
			UseKnowledge: true,
		},
		EnUSName:        "Knowledge retrieval",
		EnUSDescription: "Retrieves the most relevant passages from published built-in or external knowledge bases to ground downstream responses.",
	},
	NodeTypeSelector: {
		ID:              8,
		Key:             NodeTypeSelector,
		DisplayKey:      "If",
		Name:            "选择器",
		Category:        "logic",
		Desc:            "按条件规则判断流程走向，命中首个满足条件的分支执行；若均不满足则进入“否则”分支",
		Color:           "#00B2B2",
		IconURI:         "default_icon/workflow_icon/icon-condition.jpg",
		SupportBatch:    false,
		ExecutableMeta:  ExecutableMeta{},
		EnUSName:        "Condition",
		EnUSDescription: "Routes execution down the first branch whose conditions match, or falls back to the 'Else' branch if none match.",
	},
	NodeTypeSubWorkflow: {
		ID:           9,
		Key:          NodeTypeSubWorkflow,
		DisplayKey:   "SubWorkflow",
		Name:         "工作流",
		Category:     "",
		Desc:         "将空间内已发布的其他工作流作为子流程嵌入调用，便于跨场景复用通用业务逻辑",
		Color:        "#00B83E",
		IconURI:      "default_icon/workflow_icon/icon-workflow.jpg",
		SupportBatch: true,
		ExecutableMeta: ExecutableMeta{
			BlockEndStream: true,
		},
		EnUSName:        "Workflow",
		EnUSDescription: "Calls another published workflow in the workspace as a reusable sub-flow for modular business logic.",
	},
	NodeTypeDatabaseCustomSQL: {
		ID:           12,
		Key:          NodeTypeDatabaseCustomSQL,
		DisplayKey:   "Database",
		Name:         "SQL自定义",
		Category:     "database",
		Desc:         "在所选外部业务数据库连接上执行参数化 SQL 语句，支持复杂联表查询与数据读写",
		Color:        "#FF811A",
		IconURI:      "default_icon/workflow_icon/icon-database.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero:      true,
			PostFillNil:      true,
			UseDatabase:      true,
			DefaultTimeoutMS: 30000,
		},
		EnUSName:        "SQL Customization",
		EnUSDescription: "Executes parameterized SQL against a connected external business database for complex joins, queries, and writes.",
	},
	NodeTypeOutputEmitter: {
		ID:           13,
		Key:          NodeTypeOutputEmitter,
		DisplayKey:   "Message",
		Name:         "输出",
		Category:     "input&output",
		Desc:         "在流程运行中途向对话界面或 SDK 流式调用方即时推送阶段性回复、进度提示或状态消息",
		Color:        "#5C62FF",
		IconURI:      "default_icon/workflow_icon/icon-output.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero:       true,
			InputSourceAware:  true,
			IncrementalOutput: true,
			BlockEndStream:    true,
		},
		EnUSName:        "Output",
		EnUSDescription: "Emits intermediate replies or progress messages to chat or streaming SDK callers before the flow reaches the End node.",
	},
	NodeTypeTextProcessor: {
		ID:           15,
		Key:          NodeTypeTextProcessor,
		DisplayKey:   "Text",
		Name:         "文本处理",
		Category:     "utilities",
		Desc:         "对字符串变量进行拼接模板组装或按分隔符拆分，无需编写代码即可整理文本格式",
		Color:        "#3071F2",
		IconURI:      "default_icon/workflow_icon/icon-text.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero:      true,
			InputSourceAware: true,
		},
		EnUSName:        "Text Processing",
		EnUSDescription: "Concatenates string templates or splits text by delimiters to format string variables without writing code.",
	},
	NodeTypeQuestionAnswer: {
		ID:           18,
		Key:          NodeTypeQuestionAnswer,
		DisplayKey:   "Question",
		Name:         "问答",
		Category:     "utilities",
		Desc:         "在执行中途暂停流程并向调用方返回追问提示（支持选项或自由输入），待业务端回传用户回答后继续执行",
		Color:        "#3071F2",
		IconURI:      "default_icon/workflow_icon/icon-question.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero:             true,
			PostFillNil:             true,
			MayUseChatModel:         true,
			PersistInputOnInterrupt: true,
		},
		EnUSName:        "Question",
		EnUSDescription: "Pauses execution and sends a follow-up question interrupt (preset options or free text) for the caller to collect user input and resume.",
	},
	NodeTypeBreak: {
		ID:              19,
		Key:             NodeTypeBreak,
		DisplayKey:      "Break",
		Name:            "终止循环",
		Category:        "logic",
		Desc:            "在满足特定条件时立即跳出当前循环体，继续执行循环节点之后的流程",
		Color:           "#00B2B2",
		IconURI:         "default_icon/workflow_icon/icon-break.jpg",
		SupportBatch:    false,
		ExecutableMeta:  ExecutableMeta{},
		EnUSName:        "Break",
		EnUSDescription: "Exits the enclosing loop immediately so execution proceeds to nodes after the loop.",
	},
	NodeTypeVariableAssignerWithinLoop: {
		ID:              20,
		Key:             NodeTypeVariableAssignerWithinLoop,
		DisplayKey:      "LoopSetVariable",
		Name:            "设置变量",
		Category:        "logic",
		Desc:            "在循环体内更新循环中间变量的值，供下一轮迭代继续累积或传递状态",
		Color:           "#00B2B2",
		IconURI:         "default_icon/workflow_icon/icon-loop-set-variable.jpg",
		SupportBatch:    false,
		ExecutableMeta:  ExecutableMeta{},
		EnUSName:        "Set Variable",
		EnUSDescription: "Updates loop state variables inside an iteration so the next cycle receives the new values.",
	},
	NodeTypeLoop: {
		ID:           21,
		Key:          NodeTypeLoop,
		DisplayKey:   "Loop",
		Name:         "循环",
		Category:     "logic",
		Desc:         "按数组元素逐项遍历或按指定次数重复执行一组子任务，并支持在多轮迭代间累积状态",
		Color:        "#00B2B2",
		IconURI:      "default_icon/workflow_icon/icon-loop.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			IsComposite:             true,
			PreFillZero:             true,
			PostFillNil:             true,
			PersistInputOnInterrupt: true,
		},
		EnUSName:        "Loop",
		EnUSDescription: "Iterates sequentially over an array or for a set count while maintaining state across iterations.",
	},
	NodeTypeIntentDetector: {
		ID:           22,
		Key:          NodeTypeIntentDetector,
		DisplayKey:   "Intent",
		Name:         "意图识别",
		Category:     "logic",
		Desc:         "利用大模型理解用户输入的真实业务意图，并自动分流至对应的预设意图分支",
		Color:        "#00B2B2",
		IconURI:      "default_icon/workflow_icon/icon-intent.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero:     true,
			PostFillNil:     true,
			MayUseChatModel: true,
			UseCtxCache:     true,
		},
		EnUSName:        "Intent recognition",
		EnUSDescription: "Uses an LLM to classify user input against predefined business intents and routes to the matching branch.",
	},
	NodeTypeBatch: {
		ID:           28,
		Key:          NodeTypeBatch,
		DisplayKey:   "Batch",
		Name:         "批处理",
		Category:     "logic",
		Desc:         "对列表数据按指定并发度并行执行同一组子任务，并汇总所有批次的处理结果",
		Color:        "#00B2B2",
		IconURI:      "default_icon/workflow_icon/icon-batch.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			IsComposite:             true,
			PreFillZero:             true,
			PostFillNil:             true,
			PersistInputOnInterrupt: true,
		},
		EnUSName:        "Batch",
		EnUSDescription: "Processes array items concurrently using the embedded sub-flow and collects the batch results.",
	},
	NodeTypeContinue: {
		ID:              29,
		Key:             NodeTypeContinue,
		DisplayKey:      "Continue",
		Name:            "继续循环",
		Category:        "logic",
		Desc:            "跳过当前轮次的剩余步骤，直接进入循环的下一轮迭代",
		Color:           "#00B2B2",
		IconURI:         "default_icon/workflow_icon/icon-continue.jpg",
		SupportBatch:    false,
		ExecutableMeta:  ExecutableMeta{},
		EnUSName:        "Continue",
		EnUSDescription: "Skips the remaining steps of the current iteration and advances directly to the next loop cycle.",
	},
	NodeTypeInputReceiver: {
		ID:           30,
		Key:          NodeTypeInputReceiver,
		DisplayKey:   "Input",
		Name:         "输入",
		Category:     "input&output",
		Desc:         "暂停流程等待调用方补充结构化字段信息，待 SDK 或测试端提交补充数据后恢复运行",
		Color:        "#5C62FF",
		IconURI:      "default_icon/workflow_icon/icon_input.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PostFillNil: true,
		},
		EnUSName:        "Input",
		EnUSDescription: "Pauses execution and waits for the caller or SDK client to submit structured input fields before resuming.",
	},
	NodeTypeComment: {
		ID:           31,
		Key:          NodeTypeComment,
		Name:         "注释",
		Category:     "",             // Not found in cate_list
		Desc:         "comment_desc", // Placeholder from JSON
		Color:        "",
		SupportBatch: false, // supportBatch: 1
		EnUSName:     "Comment",
	},
	NodeTypeVariableAggregator: {
		ID:           32,
		Key:          NodeTypeVariableAggregator,
		Name:         "变量聚合",
		Category:     "logic",
		Desc:         "汇总多个互斥条件分支的输出变量，从中提取首个非空结果供下游统一引用",
		Color:        "#00B2B2",
		IconURI:      "default_icon/workflow_icon/icon-variable-merge.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PostFillNil:       true,
			InputSourceAware:  true,
			UseCtxCache:       true,
			IncrementalOutput: true,
		},
		EnUSName:        "Variable Merge",
		EnUSDescription: "Merges outputs from multiple conditional branches into a single unified variable for downstream nodes.",
	},
	NodeTypeMessageList: {
		ID:           37,
		Key:          NodeTypeMessageList,
		Name:         "查询消息列表",
		Category:     "message",
		Desc:         "按条件分页读取指定会话中的历史消息记录，供流程分析或展示上下文",
		Color:        "#F2B600",
		IconURI:      "default_icon/workflow_icon/icon-query-message-list.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero: true,
			PostFillNil: true,
		},
		EnUSName:        "Query message list",
		EnUSDescription: "Fetches historical messages from a target conversation for context inspection or downstream processing.",
	},
	NodeTypeClearConversationHistory: {
		ID:           38,
		Key:          NodeTypeClearConversationHistory,
		Name:         "清空会话历史",
		Category:     "conversation_history", // Mapped from cate_list
		Desc:         "清空指定对话流会话的上下文记忆，使后续轮次的大模型从全新上下文开始回复",
		Color:        "#F2B600",
		IconURI:      "default_icon/workflow_icon/icon-clear-context.jpg",
		SupportBatch: false, // supportBatch: 1
		ExecutableMeta: ExecutableMeta{
			PreFillZero: true,
			PostFillNil: true,
		},
		EnUSName:        "Clear conversation history",
		EnUSDescription: "Clears the context window of a conversation so subsequent LLM turns start with a clean history.",
	},
	NodeTypeCreateConversation: {
		ID:           39,
		Key:          NodeTypeCreateConversation,
		Name:         "创建会话",
		Category:     "conversation_management",
		Desc:         "为多轮对话场景创建或获取独立的会话上下文，用于隔离不同终端用户或话题的记忆",
		Color:        "#F2B600",
		IconURI:      "default_icon/workflow_icon/icon-create-conversation.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero: true,
			PostFillNil: true,
		},
		EnUSName:        "Create conversation",
		EnUSDescription: "Creates or retrieves an isolated conversation context to separate multi-turn memory across users or topics.",
	},
	NodeTypeVariableAssigner: {
		ID:              40,
		Key:             NodeTypeVariableAssigner,
		DisplayKey:      "AssignVariable",
		Name:            "变量赋值",
		Category:        "data",
		Desc:            "将节点计算结果写入会话级或应用级变量，在后续节点或跨轮次对话中持续保留状态",
		Color:           "#FF811A",
		IconURI:         "default_icon/workflow_icon/icon-variable-assign.jpg",
		SupportBatch:    false,
		ExecutableMeta:  ExecutableMeta{},
		EnUSName:        "Variable assign",
		EnUSDescription: "Writes computed values into writable workflow or user variables to persist state across steps or turns.",
	},
	NodeTypeDatabaseUpdate: {
		ID:           42,
		Key:          NodeTypeDatabaseUpdate,
		DisplayKey:   "DatabaseUpdate",
		Name:         "更新数据",
		Category:     "database",
		Desc:         "按筛选条件修改外部业务数据库表中的已有记录，无需手写 SQL",
		Color:        "#F2B600",
		IconURI:      "default_icon/workflow_icon/icon-database-update.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero:      true,
			UseDatabase:      true,
			DefaultTimeoutMS: 30000,
		},
		EnUSName:        "Update Data",
		EnUSDescription: "Updates matching rows in a connected external database table using visual filter conditions.",
	},
	NodeTypeDatabaseQuery: {
		ID:           43,
		Key:          NodeTypeDatabaseQuery,
		DisplayKey:   "DatabaseSelect",
		Name:         "查询数据",
		Category:     "database",
		Desc:         "通过可视化筛选、排序与字段选择从外部业务数据库表中读取记录",
		Color:        "#F2B600",
		IconURI:      "default_icon/workflow_icon/icon-database-query.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero:      true,
			UseDatabase:      true,
			DefaultTimeoutMS: 30000,
		},
		EnUSName:        "Query Data",
		EnUSDescription: "Queries rows from a connected external database table with visual filters, sorting, and column selection.",
	},
	NodeTypeDatabaseDelete: {
		ID:           44,
		Key:          NodeTypeDatabaseDelete,
		DisplayKey:   "DatabaseDelete",
		Name:         "删除数据",
		Category:     "database",
		Desc:         "按筛选条件从外部业务数据库表中删除匹配的记录",
		Color:        "#F2B600",
		IconURI:      "default_icon/workflow_icon/icon-database-delete.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero:      true,
			UseDatabase:      true,
			DefaultTimeoutMS: 30000,
		},
		EnUSName:        "Delete Data",
		EnUSDescription: "Deletes rows matching the configured filter conditions from a connected external database table.",
	},
	NodeTypeHTTPRequester: {
		ID:           45,
		Key:          NodeTypeHTTPRequester,
		DisplayKey:   "Http",
		Name:         "HTTP 请求",
		Category:     "utilities",
		Desc:         "向业务内部服务或第三方 REST 接口发起 HTTP 请求，并将响应数据传入后续节点",
		Color:        "#3071F2",
		IconURI:      "default_icon/workflow_icon/icon-http.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero: true,
			PostFillNil: true,
		},
		EnUSName:        "HTTP request",
		EnUSDescription: "Sends HTTP requests to internal microservices or third-party REST APIs and passes responses downstream.",
	},
	NodeTypeDatabaseInsert: {
		ID:           46,
		Key:          NodeTypeDatabaseInsert,
		DisplayKey:   "DatabaseInsert",
		Name:         "新增数据",
		Category:     "database",
		Desc:         "将流程产出的结构化字段写入外部业务数据库表中新增一行记录",
		Color:        "#F2B600",
		IconURI:      "default_icon/workflow_icon/icon-database-create.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero:      true,
			UseDatabase:      true,
			DefaultTimeoutMS: 30000,
		},
		EnUSName:        "Add Data",
		EnUSDescription: "Inserts a new row populated from workflow variables into a connected external database table.",
	},
	NodeTypeConversationUpdate: {
		ID:           51,
		Name:         "修改会话",
		Key:          NodeTypeConversationUpdate,
		Category:     "conversation_management",
		Desc:         "更新指定会话的名称或备注元数据，便于业务侧管理多会话列表",
		Color:        "#F2B600",
		IconURI:      "default_icon/workflow_icon/icon-update-conversation.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero: true,
			PostFillNil: true,
		},
		EnUSName:        "Edit Conversation",
		EnUSDescription: "Updates the display name or metadata of a conversation for multi-session management.",
	},

	NodeTypeConversationDelete: {
		ID:           52,
		Name:         "删除会话",
		Key:          NodeTypeConversationDelete,
		Category:     "conversation_management",
		Desc:         "移除不再需要的会话及其关联上下文记录",
		Color:        "#F2B600",
		IconURI:      "default_icon/workflow_icon/icon-delete-conversation.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero: true,
			PostFillNil: true,
		},
		EnUSName:        "Delete Conversation",
		EnUSDescription: "Deletes a conversation and its associated context history.",
	},
	NodeTypeConversationList: {
		ID:           53,
		Name:         "查询会话列表",
		Key:          NodeTypeConversationList,
		Category:     "conversation_management",
		Desc:         "查询当前应用下的会话列表，便于业务端展示或切换历史会话",
		Color:        "#F2B600",
		IconURI:      "default_icon/workflow_icon/icon-query-conversation-list.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PostFillNil: true,
		},
		EnUSName:        "Query Conversation List",
		EnUSDescription: "Lists existing conversations so callers can display or switch active sessions.",
	},
	NodeTypeConversationHistory: {
		ID:           54,
		Name:         "查询会话历史",
		Key:          NodeTypeConversationHistory,
		Category:     "conversation_history", // Mapped from cate_list
		Desc:         "读取指定会话中对大模型可见的上下文消息序列",
		Color:        "#F2B600",
		IconURI:      "default_icon/workflow_icon/icon-query-conversation-history.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero: true,
			PostFillNil: true,
		},
		EnUSName:        "Query Conversation History",
		EnUSDescription: "Retrieves the sequence of context messages visible to LLMs in a target conversation.",
	},
	NodeTypeCreateMessage: {
		ID:           55,
		Name:         "创建消息",
		Key:          NodeTypeCreateMessage,
		Category:     "message",
		Desc:         "向指定会话写入一条用户或助手消息记录，用于预置上下文或补录交互内容",
		Color:        "#F2B600",
		IconURI:      "default_icon/workflow_icon/icon-create-message.jpg",
		SupportBatch: false, // supportBatch: 1
		ExecutableMeta: ExecutableMeta{
			PreFillZero: true,
			PostFillNil: true,
		},
		EnUSName:        "Create message",
		EnUSDescription: "Appends a user or assistant message into a target conversation to seed or record context.",
	},
	NodeTypeEditMessage: {
		ID:           56,
		Name:         "修改消息",
		Key:          NodeTypeEditMessage,
		Category:     "message",
		Desc:         "修改指定会话中已存消息的文本内容",
		Color:        "#F2B600",
		IconURI:      "default_icon/workflow_icon/icon-update-message.jpg",
		SupportBatch: false, // supportBatch: 1
		ExecutableMeta: ExecutableMeta{
			PreFillZero: true,
			PostFillNil: true,
		},
		EnUSName:        "Edit message",
		EnUSDescription: "Edits the content of an existing message in a target conversation.",
	},
	NodeTypeDeleteMessage: {
		ID:           57,
		Name:         "删除消息",
		Key:          NodeTypeDeleteMessage,
		Category:     "message",
		Desc:         "从指定会话历史中移除单条消息记录",
		Color:        "#F2B600",
		IconURI:      "default_icon/workflow_icon/icon-delete-message.jpg",
		SupportBatch: false, // supportBatch: 1
		ExecutableMeta: ExecutableMeta{
			PreFillZero: true,
			PostFillNil: true,
		},
		EnUSName:        "Delete message",
		EnUSDescription: "Deletes a specific message record from a conversation's history.",
	},
	NodeTypeJsonSerialization: {
		// ID is the unique identifier of this node type. Used in various front-end APIs.
		ID: 58,

		// Key is the unique NodeType of this node. Used in backend code as well as saved in DB.
		Key: NodeTypeJsonSerialization,

		// DisplayKey is the string used in frontend to identify this node.
		// Example use cases:
		// - used during querying test-run results for nodes
		// - used in returned messages from streaming openAPI Runs.
		// If empty, will use Key as DisplayKey.
		DisplayKey: "ToJSON",

		// Name is the node in ZH_CN, will be displayed on Canvas.
		Name: "JSON 序列化",

		// Category is the category of this node, determines which category this node will be displayed in.
		Category: "utilities",

		// Desc is the desc in ZH_CN, will be displayed as tooltip on Canvas.
		Desc: "将对象或数组变量转换为标准 JSON 字符串，便于作为接口请求体或文本参数传递",

		// Color is the color of the upper edge of the node displayed on Canvas.
		Color: "F2B600",

		// IconURI is the resource identifier for the icon displayed on the Canvas. It's resolved into a full URL by the backend to support different deployment environments.
		IconURI: "default_icon/workflow_icon/icon-json-stringify.jpg",

		// SupportBatch indicates whether this node can set batch mode.
		// NOTE: ultimately it's frontend that decides which node can enable batch mode.
		SupportBatch: false,

		// ExecutableMeta configures certain common aspects of request-time behaviors for this node.
		ExecutableMeta: ExecutableMeta{
			// PreFillZero decides whether to pre-fill zero value for any missing fields in input.
			PreFillZero: true,
			// PostFillNil decides whether to post-fill nil value for any missing fields in output.
			PostFillNil: true,
		},
		// EnUSName is the name in EN_US, will be displayed on Canvas if language of Newcoze is set to EnUS.
		EnUSName: "JSON serialization",
		// EnUSDescription is the description in EN_US, will be displayed on Canvas if language of Newcoze is set to EnUS.
		EnUSDescription: "Serializes an object or array variable into a standard JSON string for API payloads or text fields.",
	},
	NodeTypeJsonDeserialization: {
		ID:           59,
		Key:          NodeTypeJsonDeserialization,
		DisplayKey:   "FromJSON",
		Name:         "JSON 反序列化",
		Category:     "utilities",
		Desc:         "将外部接口或模型返回的 JSON 字符串解析为结构化变量，供后续节点按字段提取使用",
		Color:        "F2B600",
		IconURI:      "default_icon/workflow_icon/icon-json-parser.jpg",
		SupportBatch: false,
		ExecutableMeta: ExecutableMeta{
			PreFillZero: true,
			PostFillNil: true,
			UseCtxCache: true,
		},
		EnUSName:        "JSON deserialization",
		EnUSDescription: "Parses a JSON string into typed structured fields that downstream nodes can reference directly.",
	},
	NodeTypeLambda: {
		ID:       1000,
		Key:      NodeTypeLambda,
		Name:     "Lambda",
		EnUSName: "Comment",
	},
}

// PluginNodeMetas holds metadata for specific plugin API entity.
var PluginNodeMetas []*PluginNodeMeta

// PluginCategoryMetas holds metadata for plugin category entity.
var PluginCategoryMetas []*PluginCategoryMeta

func NodeMetaByNodeType(t NodeType) *NodeTypeMeta {
	if m, ok := NodeTypeMetas[t]; ok {
		return m
	}

	return nil
}
