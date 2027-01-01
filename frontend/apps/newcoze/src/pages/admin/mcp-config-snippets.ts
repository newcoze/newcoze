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

export type McpToolCategory = 'workflow' | 'chatflow' | 'knowledge';

export interface McpToolMeta {
  name: string;
  category: string;
  description: string;
  required_scope: string;
  input_schema: Record<string, unknown>;
}

export interface McpServerStatus {
  status: 'running' | 'degraded' | string;
  server_name: string;
  server_version: string;
  transport: string;
  protocol_version: string;
  supported_protocol_versions: string[];
  endpoint_path: string;
  server_host: string;
  server_host_configured: boolean;
  auth_type: string;
  tool_count: number;
  tools: McpToolMeta[];
}

export interface McpSelfTestResult {
  healthy: boolean;
  scope: string;
  protocol_version: string;
  tool_count: number;
  latency_ms: number;
  error?: string;
}

export const API_KEY_PLACEHOLDER = '<YOUR_NEWCOZE_API_KEY>';

const stripTrailingSlashes = (value: string): string => value.replace(/\/+$/, '');

/**
 * Resolve effective origin for the MCP endpoint.
 * Only uses server_host when server_host_configured === true and non-empty;
 * otherwise falls back to the browser origin (never the backend's 127.0.0.1 default).
 */
export const resolveMcpBaseUrl = (
  status: Pick<McpServerStatus, 'server_host' | 'server_host_configured'> | null | undefined,
  browserOrigin: string,
): string => {
  if (status?.server_host_configured && status.server_host?.trim()) {
    return stripTrailingSlashes(status.server_host.trim());
  }
  return stripTrailingSlashes(browserOrigin.trim());
};

export const buildMcpEndpointUrl = (
  baseUrl: string,
  endpointPath = '/mcp',
): string => {
  const base = stripTrailingSlashes(baseUrl.trim());
  const normalizedPath = endpointPath.startsWith('/')
    ? endpointPath
    : `/${endpointPath}`;
  return `${base}${normalizedPath}`;
};

export const buildMcpClientConfigObject = (
  endpointUrl: string,
  plainApiKey?: string | null,
): Record<string, unknown> => ({
  mcpServers: {
    newcoze: {
      type: 'http',
      url: endpointUrl,
      headers: {
        Authorization: `Bearer ${
          plainApiKey?.trim() ? plainApiKey.trim() : API_KEY_PLACEHOLDER
        }`,
      },
    },
  },
});

export const buildMcpClientConfigJson = (
  endpointUrl: string,
  plainApiKey?: string | null,
): string => JSON.stringify(buildMcpClientConfigObject(endpointUrl, plainApiKey), null, 2);

export const buildClaudeCodeCommand = (
  endpointUrl: string,
  plainApiKey?: string | null,
): string => {
  const key = plainApiKey?.trim() || API_KEY_PLACEHOLDER;
  return `claude mcp add --transport http newcoze ${endpointUrl} \\\n  --header "Authorization: Bearer ${key}"`;
};

export const buildCurlVerifyCommand = (
  endpointUrl: string,
  plainApiKey?: string | null,
): string => {
  const key = plainApiKey?.trim() || API_KEY_PLACEHOLDER;
  return [
    `curl -X POST ${endpointUrl} \\`,
    '  -H "Content-Type: application/json" \\',
    `  -H "Authorization: Bearer ${key}" \\`,
    '  -d \'{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}\'',
  ].join('\n');
};

export const TOOL_I18N_MAP: Record<string, { zh: string; en: string }> = {
  list_workflows: {
    zh: '列出当前密钥工作空间内的智能体工作流与对话流',
    en: 'List workflows and chatflows in the current API key workspace',
  },
  get_workflow_info: {
    zh: '获取工作流或对话流的元数据及输入/输出参数 Schema',
    en: 'Get workflow or chatflow metadata and input/output parameter schema',
  },
  run_workflow: {
    zh: '同步运行已发布的工作流',
    en: 'Run a published workflow synchronously',
  },
  chat_with_workflow: {
    zh: '与已发布的对话流对话（自动创建或复用会话 ID）',
    en: 'Chat with a published chatflow (auto-creates or reuses conversation_id)',
  },
  clear_chat_context: {
    zh: '清空对话流的会话上下文（生成新的会话分段 ID）',
    en: 'Clear conversation context for a chatflow by creating a new section_id',
  },
  list_datasets: {
    zh: '列出当前密钥工作空间内的知识库',
    en: 'List knowledge datasets in the current API key workspace',
  },
  list_dataset_versions: {
    zh: '列出知识库已生效的发布版本（仅返回有效 vX.Y.Z 版本）',
    en: 'List active released versions of a knowledge dataset',
  },
  retrieve_dataset: {
    zh: '按指定版本对知识库执行检索并返回相关片段',
    en: 'Retrieve relevant records from a knowledge dataset',
  },
};

const legacyCopyText = (text: string): boolean => {
  try {
    const textarea = document.createElement('textarea');
    textarea.value = text;
    textarea.setAttribute('readonly', '');
    textarea.style.position = 'fixed';
    textarea.style.top = '-9999px';
    textarea.style.left = '-9999px';
    document.body.appendChild(textarea);
    textarea.focus();
    textarea.select();
    const copied = document.execCommand('copy');
    document.body.removeChild(textarea);
    return copied;
  } catch {
    return false;
  }
};

export const copyTextToClipboard = async (text: string): Promise<boolean> => {
  if (navigator.clipboard && window.isSecureContext) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      return legacyCopyText(text);
    }
  }
  return legacyCopyText(text);
};
