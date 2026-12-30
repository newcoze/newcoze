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

/* eslint-disable @newcoze-arch/max-line-per-function */
import { useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import {
  Button,
  Input,
  InputNumber,
  Modal,
  Radio,
  RadioGroup,
  Tag,
  Toast,
} from '@coze-arch/coze-design';

import {
  mcpApi,
  type MCPAuthType,
  type MCPTestResult,
  type MCPTransport,
} from './mcp-api';

const DEFAULT_TIMEOUT_MS = 30000;
const MIN_TIMEOUT_MS = 1000;
const MAX_TIMEOUT_MS = 120000;

interface HeaderRow {
  key: string;
  value: string;
}

export interface CreateMCPServerModalProps {
  visible: boolean;
  spaceId: string;
  onCancel: () => void;
  onCreated: (serverId: string) => void;
}

const parsePassthroughList = (raw: string): string[] =>
  raw
    .split(/[,\n]/)
    .map(s => s.trim())
    .filter(Boolean);

const headersToMap = (rows: HeaderRow[]): Record<string, string> => {
  const out: Record<string, string> = {};
  rows.forEach(r => {
    const k = r.key.trim();
    if (k) {
      out[k] = r.value;
    }
  });
  return out;
};

export const CreateMCPServerModal = ({
  visible,
  spaceId,
  onCancel,
  onCreated,
}: CreateMCPServerModalProps) => {
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [endpoint, setEndpoint] = useState('');
  const [transport, setTransport] = useState<MCPTransport>('streamable_http');
  const [authType, setAuthType] = useState<MCPAuthType>('none');
  const [bearerToken, setBearerToken] = useState('');
  const [headerRows, setHeaderRows] = useState<HeaderRow[]>([
    { key: '', value: '' },
  ]);
  const [passthroughRaw, setPassthroughRaw] = useState('');
  const [timeoutMs, setTimeoutMs] = useState(DEFAULT_TIMEOUT_MS);

  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<MCPTestResult | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const reset = () => {
    setName('');
    setDescription('');
    setEndpoint('');
    setTransport('streamable_http');
    setAuthType('none');
    setBearerToken('');
    setHeaderRows([{ key: '', value: '' }]);
    setPassthroughRaw('');
    setTimeoutMs(DEFAULT_TIMEOUT_MS);
    setTestResult(null);
  };

  const handleClose = () => {
    reset();
    onCancel();
  };

  const validateEndpoint = (): string | null => {
    const ep = endpoint.trim();
    if (!ep) {
      return tr(
        '请填写 MCP 服务地址 (Endpoint URL)',
        'Please enter the MCP Endpoint URL',
      );
    }
    try {
      const u = new URL(ep);
      if ((u.protocol !== 'http:' && u.protocol !== 'https:') || !u.host) {
        return tr(
          'MCP 服务地址格式不正确，需以 http:// 或 https:// 开头',
          'MCP Endpoint URL must be a valid http:// or https:// URL',
        );
      }
    } catch {
      return tr(
        'MCP 服务地址格式不正确，需以 http:// 或 https:// 开头',
        'MCP Endpoint URL must be a valid http:// or https:// URL',
      );
    }
    return null;
  };

  const handleTest = async () => {
    const epErr = validateEndpoint();
    if (epErr) {
      Toast.warning(epErr);
      return;
    }
    setTesting(true);
    setTestResult(null);
    try {
      const res = await mcpApi.testServer({
        space_id: spaceId,
        endpoint: endpoint.trim(),
        transport,
        auth_type: authType,
        bearer_token: authType === 'bearer' ? bearerToken.trim() : '',
        headers: authType === 'headers' ? headersToMap(headerRows) : undefined,
        passthrough_headers: parsePassthroughList(passthroughRaw),
        timeout_ms: timeoutMs || DEFAULT_TIMEOUT_MS,
      });
      setTestResult(res);
      if (res.ok) {
        Toast.success(
          tr(
            `连接成功，发现 ${res.tool_count} 个业务工具`,
            `Connected: ${res.tool_count} tools discovered`,
          ),
        );
      } else {
        Toast.error(res.error || tr('连接失败', 'Connection failed'));
      }
    } catch (e) {
      const msg = (e as Error).message;
      setTestResult({ ok: false, latency_ms: 0, tool_count: 0, error: msg });
      Toast.error(msg);
    } finally {
      setTesting(false);
    }
  };

  const handleCreate = async () => {
    if (!name.trim()) {
      Toast.warning(tr('请填写 MCP 服务名称', 'Please enter a service name'));
      return;
    }
    const epErr = validateEndpoint();
    if (epErr) {
      Toast.warning(epErr);
      return;
    }
    setSubmitting(true);
    try {
      const res = await mcpApi.createServer({
        space_id: spaceId,
        name: name.trim(),
        description: description.trim(),
        endpoint: endpoint.trim(),
        transport,
        auth_type: authType,
        bearer_token: authType === 'bearer' ? bearerToken.trim() : '',
        headers: authType === 'headers' ? headersToMap(headerRows) : undefined,
        passthrough_headers: parsePassthroughList(passthroughRaw),
        timeout_ms: timeoutMs || DEFAULT_TIMEOUT_MS,
      });
      Toast.success(
        tr(
          `接入成功，已同步 ${res.tools.length} 个可用工具`,
          `Connected and synced ${res.tools.length} tools`,
        ),
      );
      const serverId = res.server?.id || '';
      reset();
      onCreated(serverId);
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={tr('接入业务 MCP 服务', 'Connect MCP Service')}
      visible={visible}
      width={560}
      confirmLoading={submitting}
      onCancel={handleClose}
      onOk={handleCreate}
      okText={tr('接入并同步工具', 'Connect & Sync Tools')}
      cancelText={tr('取消', 'Cancel')}
      okButtonColor="brand"
    >
      <div className="flex flex-col gap-[14px]">
        <div className="text-[12px] coz-fg-secondary">
          {tr(
            '将企业内部业务接口或第三方系统暴露的 MCP 服务接入当前空间，同步后即可在工作流和 Agent 节点中直接调用其业务工具。',
            'Connect an internal business API or third-party MCP server to this workspace so workflows and Agents can invoke its tools directly.',
          )}
        </div>
        <div>
          <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
            {tr('服务名称 *', 'Service Name *')}
          </div>
          <Input
            value={name}
            onChange={setName}
            placeholder={tr(
              '例如：订单中心工具集 / CRM 客户服务',
              'e.g. Order Center Tools / CRM Service',
            )}
          />
        </div>

        <div>
          <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
            {tr('业务能力说明', 'Business Capabilities')}
          </div>
          <Input
            value={description}
            onChange={setDescription}
            placeholder={tr(
              '说明该服务涵盖的业务系统与操作范围，方便团队在编排时选择',
              'Describe what business systems and actions this service provides',
            )}
          />
        </div>

        <div className="flex flex-col gap-[12px] p-[12px] rounded-[8px] border border-solid coz-stroke-primary coz-bg-plus">
          <div className="flex items-center justify-between">
            <span className="text-[13px] font-medium">
              {tr('服务端连接与鉴权', 'Connection & Authentication')}
            </span>
            <Tag size="small" color="blue">
              MCP
            </Tag>
          </div>

          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('通信方式', 'Transport Protocol')}
            </div>
            <RadioGroup
              type="button"
              value={transport}
              onChange={e => {
                setTransport(e.target.value as MCPTransport);
                setTestResult(null);
              }}
            >
              <Radio value="streamable_http">
                {tr('Streamable HTTP（推荐）', 'Streamable HTTP (Recommended)')}
              </Radio>
              <Radio value="sse">
                {tr('SSE（兼容旧版服务）', 'SSE (Legacy compatibility)')}
              </Radio>
            </RadioGroup>
          </div>

          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('服务地址 (Endpoint URL) *', 'Endpoint URL *')}
            </div>
            <Input
              value={endpoint}
              onChange={v => {
                setEndpoint(v);
                setTestResult(null);
              }}
              placeholder={
                transport === 'sse'
                  ? tr(
                      '例如：https://mcp.example.com/sse',
                      'e.g. https://mcp.example.com/sse',
                    )
                  : tr(
                      '例如：https://mcp.example.com/mcp',
                      'e.g. https://mcp.example.com/mcp',
                    )
              }
            />
          </div>

          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('访问鉴权', 'Authentication')}
            </div>
            <RadioGroup
              type="button"
              value={authType}
              onChange={e => setAuthType(e.target.value as MCPAuthType)}
            >
              <Radio value="none">{tr('免鉴权', 'None')}</Radio>
              <Radio value="bearer">Bearer Token</Radio>
              <Radio value="headers">
                {tr('自定义请求头', 'Custom Headers')}
              </Radio>
            </RadioGroup>
          </div>

          {authType === 'bearer' ? (
            <div>
              <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
                Bearer Token
              </div>
              <Input
                mode="password"
                value={bearerToken}
                onChange={setBearerToken}
                placeholder={tr(
                  '服务端加密保存，调用业务工具时自动附带 Authorization 请求头',
                  'Stored encrypted; sent automatically as Authorization: Bearer ...',
                )}
              />
            </div>
          ) : null}

          {authType === 'headers' ? (
            <div className="flex flex-col gap-[8px]">
              <div className="flex items-center justify-between">
                <span className="text-[13px]">
                  {tr(
                    '固定鉴权请求头（服务端加密保存）',
                    'Static Auth Headers (stored encrypted)',
                  )}
                </span>
                <Button
                  color="secondary"
                  size="small"
                  theme="borderless"
                  onClick={() =>
                    setHeaderRows(prev => [...prev, { key: '', value: '' }])
                  }
                >
                  {tr('+ 添加请求头', '+ Add Header')}
                </Button>
              </div>
              {headerRows.map((row, idx) => (
                <div key={idx} className="flex items-center gap-[8px]">
                  <Input
                    value={row.key}
                    placeholder={tr(
                      '请求头名称，如 X-API-Key',
                      'Header name, e.g. X-API-Key',
                    )}
                    onChange={v =>
                      setHeaderRows(prev =>
                        prev.map((item, i) =>
                          i === idx ? { ...item, key: v } : item,
                        ),
                      )
                    }
                  />
                  <Input
                    mode="password"
                    value={row.value}
                    placeholder={tr('请求头密钥值', 'Header secret value')}
                    onChange={v =>
                      setHeaderRows(prev =>
                        prev.map((item, i) =>
                          i === idx ? { ...item, value: v } : item,
                        ),
                      )
                    }
                  />
                  {headerRows.length > 1 ? (
                    <Button
                      color="redhglt"
                      size="small"
                      onClick={() =>
                        setHeaderRows(prev => prev.filter((_, i) => i !== idx))
                      }
                    >
                      {tr('删除', 'Remove')}
                    </Button>
                  ) : null}
                </div>
              ))}
            </div>
          ) : null}

          <div className="grid grid-cols-2 gap-[12px]">
            <div>
              <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
                {tr('单次调用超时（ms）', 'Call Timeout (ms)')}
              </div>
              <InputNumber
                value={timeoutMs}
                min={MIN_TIMEOUT_MS}
                max={MAX_TIMEOUT_MS}
                step={1000}
                onChange={v => setTimeoutMs(Number(v) || DEFAULT_TIMEOUT_MS)}
                className="w-full"
              />
            </div>
            <div>
              <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
                {tr(
                  'SDK 调用请求头透传（可选）',
                  'Forward SDK Caller Headers (Optional)',
                )}
              </div>
              <Input
                value={passthroughRaw}
                onChange={setPassthroughRaw}
                placeholder={tr(
                  '例如：X-End-User-Id, X-Tenant-Id',
                  'e.g. X-End-User-Id, X-Tenant-Id',
                )}
              />
            </div>
          </div>
          <div className="text-[12px] coz-fg-secondary">
            {tr(
              '填写透传请求头名称（逗号分隔）后，业务端通过 SDK 调用流程时携带的同名请求头会一并转发给该 MCP 服务，便于下游识别终端用户或租户身份。',
              'Specify comma-separated header names to forward matching HTTP headers from incoming SDK calls directly to this MCP service (for example, end-user or tenant context).',
            )}
          </div>

          <div className="flex items-center justify-between pt-[4px]">
            <Button color="primary" loading={testing} onClick={handleTest}>
              {tr('测试连接并预览工具', 'Test Connection & Preview Tools')}
            </Button>
            {testResult ? (
              <span
                className={`text-[12px] ${testResult.ok ? 'text-emerald-600' : 'text-red-500'}`}
              >
                {testResult.ok
                  ? tr(
                      `连接正常（${testResult.latency_ms}ms，发现 ${testResult.tool_count} 个工具）`,
                      `Connected (${testResult.latency_ms}ms, ${testResult.tool_count} tools discovered)`,
                    )
                  : tr(
                      `连接失败：${testResult.error || '未知错误'}`,
                      `Connection failed: ${testResult.error || 'Unknown error'}`,
                    )}
              </span>
            ) : null}
          </div>

          {testResult?.ok && (testResult.tools?.length ?? 0) > 0 ? (
            <div className="flex flex-wrap gap-[6px] pt-[4px]">
              {testResult.tools?.slice(0, 12).map(t => (
                <Tag key={t.name} size="small" color="cyan">
                  {t.name}
                </Tag>
              ))}
              {(testResult.tools?.length ?? 0) > 12 ? (
                <Tag size="small" color="grey">
                  {tr(
                    `+${(testResult.tools?.length ?? 0) - 12} 个更多`,
                    `+${(testResult.tools?.length ?? 0) - 12} more`,
                  )}
                </Tag>
              ) : null}
            </div>
          ) : null}
        </div>
      </div>
    </Modal>
  );
};
