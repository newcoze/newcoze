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

  const handleTest = async () => {
    if (!endpoint.trim()) {
      Toast.warning('请先填写 MCP Endpoint URL');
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
        Toast.success(`连接成功，发现 ${res.tool_count} 个工具`);
      } else {
        Toast.error(res.error || '连接失败');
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
      Toast.warning('请填写 MCP 服务名称');
      return;
    }
    if (!endpoint.trim()) {
      Toast.warning('请填写 MCP Endpoint URL');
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
      Toast.success(`接入成功，已同步 ${res.tools.length} 个工具`);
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
      title="接入 MCP 服务"
      visible={visible}
      width={620}
      confirmLoading={submitting}
      onCancel={handleClose}
      onOk={handleCreate}
      okText="接入并同步工具"
    >
      <div className="flex flex-col gap-[12px] max-h-[68vh] overflow-y-auto pr-[4px]">
        <div>
          <div className="text-[13px] mb-[4px]">服务名称 *</div>
          <Input
            value={name}
            onChange={setName}
            placeholder="例如：订单中心 MCP / CRM 工具服务"
          />
        </div>

        <div>
          <div className="text-[13px] mb-[4px]">描述</div>
          <Input
            value={description}
            onChange={setDescription}
            placeholder="简要描述该 MCP 服务提供的业务能力"
          />
        </div>

        <div className="flex flex-col gap-[12px] p-[12px] rounded-[8px] border border-solid coz-stroke-primary coz-bg-plus">
          <div className="flex items-center justify-between">
            <span className="text-[13px] font-medium">远程连接配置</span>
            <Tag size="small" color="blue">
              MCP Remote Protocol
            </Tag>
          </div>

          <div>
            <div className="text-[13px] mb-[4px]">传输协议</div>
            <RadioGroup
              type="button"
              value={transport}
              onChange={e => {
                setTransport(e.target.value as MCPTransport);
                setTestResult(null);
              }}
            >
              <Radio value="streamable_http">Streamable HTTP（推荐）</Radio>
              <Radio value="sse">SSE（兼容旧版）</Radio>
            </RadioGroup>
          </div>

          <div>
            <div className="text-[13px] mb-[4px]">Endpoint URL *</div>
            <Input
              value={endpoint}
              onChange={v => {
                setEndpoint(v);
                setTestResult(null);
              }}
              placeholder={
                transport === 'sse'
                  ? '例如：https://mcp.example.com/sse'
                  : '例如：https://mcp.example.com/mcp'
              }
            />
          </div>

          <div>
            <div className="text-[13px] mb-[4px]">鉴权方式</div>
            <RadioGroup
              type="button"
              value={authType}
              onChange={e => setAuthType(e.target.value as MCPAuthType)}
            >
              <Radio value="none">无鉴权</Radio>
              <Radio value="bearer">Bearer Token</Radio>
              <Radio value="headers">自定义请求头</Radio>
            </RadioGroup>
          </div>

          {authType === 'bearer' ? (
            <div>
              <div className="text-[13px] mb-[4px]">Bearer Token</div>
              <Input
                mode="password"
                value={bearerToken}
                onChange={setBearerToken}
                placeholder="加密存储，请求时注入 Authorization: Bearer ..."
              />
            </div>
          ) : null}

          {authType === 'headers' ? (
            <div className="flex flex-col gap-[8px]">
              <div className="flex items-center justify-between">
                <span className="text-[13px]">自定义请求头（加密存储）</span>
                <Button
                  size="small"
                  theme="borderless"
                  onClick={() =>
                    setHeaderRows(prev => [...prev, { key: '', value: '' }])
                  }
                >
                  + 添加请求头
                </Button>
              </div>
              {headerRows.map((row, idx) => (
                <div key={idx} className="flex items-center gap-[8px]">
                  <Input
                    value={row.key}
                    placeholder="Header 名称，如 X-API-Key"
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
                    placeholder="Header 值"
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
                      size="small"
                      theme="borderless"
                      type="danger"
                      onClick={() =>
                        setHeaderRows(prev => prev.filter((_, i) => i !== idx))
                      }
                    >
                      删除
                    </Button>
                  ) : null}
                </div>
              ))}
            </div>
          ) : null}

          <div className="grid grid-cols-2 gap-[12px]">
            <div>
              <div className="text-[13px] mb-[4px]">请求超时（ms）</div>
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
              <div className="text-[13px] mb-[4px]">
                运行时透传请求头（逗号分隔，可选）
              </div>
              <Input
                value={passthroughRaw}
                onChange={setPassthroughRaw}
                placeholder="例如：X-End-User-Id, X-Tenant-Id"
              />
            </div>
          </div>

          <div className="flex items-center justify-between pt-[4px]">
            <Button loading={testing} onClick={handleTest}>
              测试连接并预览工具
            </Button>
            {testResult ? (
              <span
                className={`text-[12px] ${testResult.ok ? 'text-emerald-600' : 'text-red-500'}`}
              >
                {testResult.ok
                  ? `连接正常（${testResult.latency_ms}ms，发现 ${testResult.tool_count} 个工具）`
                  : `连接失败：${testResult.error || '未知错误'}`}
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
                  +{(testResult.tools?.length ?? 0) - 12} 个更多
                </Tag>
              ) : null}
            </div>
          ) : null}
        </div>
      </div>
    </Modal>
  );
};
