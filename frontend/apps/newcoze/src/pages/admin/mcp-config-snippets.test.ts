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

import { describe, expect, it } from 'vitest';

import {
  buildClaudeCodeCommand,
  buildCurlVerifyCommand,
  buildMcpClientConfigJson,
  buildMcpEndpointUrl,
  resolveMcpBaseUrl,
  TOOL_I18N_MAP,
} from './mcp-config-snippets';

describe('mcp-config-snippets', () => {
  it('uses server_host only when configured, else browser origin', () => {
    expect(
      resolveMcpBaseUrl(
        { server_host: 'https://mcp.example.com/', server_host_configured: true },
        'http://localhost:8888',
      ),
    ).toBe('https://mcp.example.com');

    expect(
      resolveMcpBaseUrl(
        { server_host: '', server_host_configured: false },
        'http://localhost:8888/',
      ),
    ).toBe('http://localhost:8888');

    expect(
      resolveMcpBaseUrl(
        { server_host: 'http://127.0.0.1:8888', server_host_configured: false },
        'https://console.example.com',
      ),
    ).toBe('https://console.example.com');
  });

  it('builds endpoint and snippets with placeholder or plain key', () => {
    const endpoint = buildMcpEndpointUrl('https://example.com/', '/mcp');
    expect(endpoint).toBe('https://example.com/mcp');

    const jsonPlaceholder = buildMcpClientConfigJson(endpoint);
    const parsed = JSON.parse(jsonPlaceholder) as {
      mcpServers: { newcoze: { type: string; url: string; headers: Record<string, string> } };
    };
    expect(parsed.mcpServers.newcoze.type).toBe('http');
    expect(parsed.mcpServers.newcoze.url).toBe('https://example.com/mcp');
    expect(parsed.mcpServers.newcoze.headers.Authorization).toBe(
      'Bearer <YOUR_NEWCOZE_API_KEY>',
    );

    const jsonReal = buildMcpClientConfigJson(endpoint, ' sk-abc123 ');
    expect(jsonReal).toContain('Bearer sk-abc123');
    expect(buildClaudeCodeCommand(endpoint, 'sk-abc123')).toContain(
      'claude mcp add --transport http newcoze https://example.com/mcp',
    );
    expect(buildClaudeCodeCommand(endpoint, 'sk-abc123')).toContain(
      '--header "Authorization: Bearer sk-abc123"',
    );
    expect(buildCurlVerifyCommand(endpoint, 'sk-abc123')).toContain(
      '"method":"tools/list"',
    );
  });

  it('contains i18n descriptions for all 8 built-in tools', () => {
    expect(Object.keys(TOOL_I18N_MAP)).toHaveLength(8);
    for (const key of [
      'list_workflows',
      'get_workflow_info',
      'run_workflow',
      'chat_with_workflow',
      'clear_chat_context',
      'list_datasets',
      'list_dataset_versions',
      'retrieve_dataset',
    ]) {
      expect(TOOL_I18N_MAP[key]?.zh).toBeTruthy();
      expect(TOOL_I18N_MAP[key]?.en).toBeTruthy();
    }
  });
});
