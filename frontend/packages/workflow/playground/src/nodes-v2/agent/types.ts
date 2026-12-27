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

import {
  type InputValueVO,
  type ViewVariableTreeNode,
} from '@newcoze-workflow/base';

import { type IModelValue, type NodeMeta } from '@/typing';

export interface AgentSkillRefDTO {
  skill_id: string;
  version?: string;
  allow_scripts?: boolean;
  // UI display cache
  name?: string;
  slug?: string;
}

export interface AgentMCPToolRefDTO {
  server_id: string;
  tool_id: string;
  server_name?: string;
  tool_name?: string;
  require_approval?: boolean;
}

export interface AgentWorkflowToolRefDTO {
  workflow_id: string;
  workflow_version?: string;
  workflow_name?: string;
  require_approval?: boolean;
}

export interface AgentHTTPToolRefDTO {
  name: string;
  description: string;
  method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
  url: string;
  headers?: Record<string, string>;
  input_schema?: Record<string, unknown>;
  timeout_ms?: number;
  require_approval?: boolean;
}

export interface AgentKnowledgeRefDTO {
  knowledge_id: string;
  version?: string;
  name?: string;
  description?: string;
}

export interface AgentKnowledgeStrategyDTO {
  top_k?: number;
  min_score?: number;
  search_strategy?: number;
  enable_rerank?: boolean;
}

export interface AgentExecutionControlDTO {
  max_iterations?: number;
  timeout_ms?: number;
  max_total_tokens?: number;
  tool_permission_mode?: 'allow_all' | 'allow_list' | 'deny_all';
  allowed_tools?: string[];
  approval_policy?: 'never' | 'sensitive_only' | 'always';
  approval_tools?: string[];
  on_max_iterations?: 'force_summary' | 'fail';
}

export interface AgentParamDTO {
  system_prompt?: string;
  task_prompt?: string;
  output_format?: 'text' | 'markdown' | 'json';
  skills?: AgentSkillRefDTO[];
  mcp_tools?: AgentMCPToolRefDTO[];
  workflows?: AgentWorkflowToolRefDTO[];
  http_tools?: AgentHTTPToolRefDTO[];
  knowledge_list?: AgentKnowledgeRefDTO[];
  knowledge_setting?: AgentKnowledgeStrategyDTO;
  control?: AgentExecutionControlDTO;
}

export interface AgentFormData {
  nodeMeta: NodeMeta;
  model: IModelValue;
  $$input_decorator$$: {
    inputParameters: InputValueVO[];
    chatHistorySetting?: {
      enableChatHistory?: boolean;
      chatHistoryRound?: number;
    };
  };
  $$prompt_decorator$$: {
    systemPrompt?: string;
    taskPrompt?: string;
  };
  agentParam: AgentParamDTO;
  outputs: ViewVariableTreeNode[];
}
