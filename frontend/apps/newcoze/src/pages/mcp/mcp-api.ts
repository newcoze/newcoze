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

import { type ReferencingWorkflow } from '@newcoze/workspace-base';
import { tr } from '@newcoze-arch/i18n';

export const MCP_IN_USE_CODE = 109000003;

export type MCPTransport = 'streamable_http' | 'sse';
export type MCPAuthType = 'none' | 'bearer' | 'headers';

export interface MCPServerDTO {
  id: string;
  space_id: string;
  name: string;
  description: string;
  icon_uri: string;
  icon_url: string;
  endpoint: string;
  transport: MCPTransport;
  auth_type: MCPAuthType;
  has_secret: boolean;
  bearer_masked?: string;
  header_keys?: string[];
  passthrough_headers: string[];
  timeout_ms: number;
  status: number; // 1 enabled, 3 disabled
  tool_count: number;
  last_synced_at: number;
  last_sync_error: string;
  creator_id: string;
  created_at: number;
  updated_at: number;
}

export interface MCPToolDTO {
  id: string;
  server_id: string;
  space_id: string;
  name: string;
  description: string;
  input_schema: Record<string, unknown>;
  output_schema: Record<string, unknown>;
  enabled: boolean;
  created_at: number;
  updated_at: number;
}

export interface MCPTestResult {
  ok: boolean;
  latency_ms: number;
  server_info?: {
    name?: string;
    version?: string;
    protocolVersion?: string;
  };
  tool_count: number;
  tools?: Array<{
    name: string;
    description?: string;
  }>;
  error?: string;
}

export interface MCPSyncResult {
  added: number;
  updated: number;
  removed: number;
  total: number;
  warnings?: string[];
  tools: MCPToolDTO[];
}

export interface MCPDebugResult {
  ok: boolean;
  is_error?: boolean;
  latency_ms?: number;
  text?: string;
  structured_content?: Record<string, unknown>;
  error?: string;
}

export class MCPInUseError extends Error {
  referencingWorkflows: ReferencingWorkflow[];

  constructor(message: string, refs: ReferencingWorkflow[]) {
    super(message);
    this.name = 'MCPInUseError';
    this.referencingWorkflows = refs;
  }
}

async function postJSON<T>(
  url: string,
  body: Record<string, unknown>,
): Promise<T> {
  const res = await fetch(url, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const json = await res.json();
  if (json.code === MCP_IN_USE_CODE) {
    throw new MCPInUseError(
      json.msg ||
        tr(
          'MCP 服务仍被工作流引用，无法删除',
          'MCP server is still referenced by workflows and cannot be deleted',
        ),
      json.data?.referencing_workflows || [],
    );
  }
  if (!res.ok || (typeof json.code === 'number' && json.code !== 0)) {
    throw new Error(
      json.msg ||
        tr(`请求失败 (${res.status})`, `Request failed (${res.status})`),
    );
  }
  return (json.data ?? json) as T;
}

export const mcpApi = {
  createServer: (payload: Record<string, unknown>) =>
    postJSON<{ server: MCPServerDTO; tools: MCPToolDTO[] }>(
      '/api/mcp/server/create',
      payload,
    ),
  updateServer: (payload: Record<string, unknown>) =>
    postJSON<{ server: MCPServerDTO }>('/api/mcp/server/update', payload),
  deleteServer: (serverId: string) =>
    postJSON<{ deleted: boolean }>('/api/mcp/server/delete', {
      server_id: serverId,
    }),
  getDetail: (serverId: string) =>
    postJSON<{
      server: MCPServerDTO;
      tools: MCPToolDTO[];
      referencing_workflows: ReferencingWorkflow[];
      can_edit: boolean;
    }>('/api/mcp/server/detail', { server_id: serverId }),
  testServer: (payload: Record<string, unknown>) =>
    postJSON<MCPTestResult>('/api/mcp/server/test', payload),
  syncTools: (serverId: string) =>
    postJSON<MCPSyncResult>('/api/mcp/server/sync', { server_id: serverId }),
  toggleServer: (serverId: string, enabled: boolean) =>
    postJSON<{ server: MCPServerDTO }>('/api/mcp/server/toggle', {
      server_id: serverId,
      enabled,
    }),
  toggleTool: (toolId: string, enabled: boolean) =>
    postJSON<{ tool: MCPToolDTO }>('/api/mcp/tool/toggle', {
      tool_id: toolId,
      enabled,
    }),
  debugTool: (
    toolId: string,
    argumentsObj: Record<string, unknown>,
    extraHeaders?: Record<string, string>,
  ) =>
    postJSON<MCPDebugResult>('/api/mcp/tool/debug', {
      tool_id: toolId,
      arguments: argumentsObj,
      extra_headers: extraHeaders,
    }),
};
