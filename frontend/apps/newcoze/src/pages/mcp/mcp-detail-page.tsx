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

/* eslint-disable @newcoze-arch/max-line-per-function, max-lines -- MCP server detail page with config, tools list, and live debug bench */
import { useNavigate, useParams } from 'react-router-dom';
import { useCallback, useEffect, useMemo, useState } from 'react';

import { type ReferencingWorkflow } from '@newcoze/workspace-base';
import {
  Button,
  Input,
  InputNumber,
  Radio,
  RadioGroup,
  Spin,
  Switch,
  Tag,
  TextArea,
  Toast,
} from '@coze-arch/coze-design';

import {
  mcpApi,
  type MCPAuthType,
  type MCPDebugResult,
  type MCPServerDTO,
  type MCPToolDTO,
  type MCPTransport,
} from './mcp-api';

const DEFAULT_TIMEOUT_MS = 30000;
const STATUS_ENABLED = 1;

interface HeaderRow {
  key: string;
  value: string;
}

const buildSampleArgs = (schema?: Record<string, unknown>): string => {
  const props = (schema?.properties ?? {}) as Record<
    string,
    { type?: string; default?: unknown }
  >;
  const obj: Record<string, unknown> = {};
  Object.entries(props).forEach(([k, v]) => {
    if (v.default !== undefined) {
      obj[k] = v.default;
      return;
    }
    switch (v.type) {
      case 'integer':
      case 'number':
        obj[k] = 0;
        break;
      case 'boolean':
        obj[k] = false;
        break;
      case 'array':
        obj[k] = [];
        break;
      case 'object':
        obj[k] = {};
        break;
      default:
        obj[k] = '';
    }
  });
  return JSON.stringify(obj, null, 2);
};

export const MCPDetailPage = () => {
  const { space_id = '', server_id = '' } = useParams();
  const navigate = useNavigate();

  const [loading, setLoading] = useState(true);
  const [server, setServer] = useState<MCPServerDTO | null>(null);
  const [tools, setTools] = useState<MCPToolDTO[]>([]);
  const [refs, setRefs] = useState<ReferencingWorkflow[]>([]);
  const [canEdit, setCanEdit] = useState(false);

  // Editable config fields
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

  const [saving, setSaving] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [testing, setTesting] = useState(false);

  // Tool debug bench state
  const [selectedToolId, setSelectedToolId] = useState<string>('');
  const [argsText, setArgsText] = useState('{}');
  const [debugging, setDebugging] = useState(false);
  const [debugResult, setDebugResult] = useState<MCPDebugResult | null>(null);

  const selectedTool = useMemo(
    () => tools.find(t => t.id === selectedToolId) ?? tools[0] ?? null,
    [tools, selectedToolId],
  );

  const loadDetail = useCallback(async () => {
    if (!server_id) {
      return;
    }
    setLoading(true);
    try {
      const data = await mcpApi.getDetail(server_id);
      setServer(data.server);
      setTools(data.tools || []);
      setRefs(data.referencing_workflows || []);
      setCanEdit(Boolean(data.can_edit));

      setName(data.server.name);
      setDescription(data.server.description || '');
      setEndpoint(data.server.endpoint);
      setTransport(data.server.transport);
      setAuthType(data.server.auth_type);
      setBearerToken('');
      setHeaderRows(
        (data.server.header_keys?.length ?? 0) > 0
          ? (data.server.header_keys || []).map(k => ({ key: k, value: '' }))
          : [{ key: '', value: '' }],
      );
      setPassthroughRaw((data.server.passthrough_headers || []).join(', '));
      setTimeoutMs(data.server.timeout_ms || DEFAULT_TIMEOUT_MS);

      if (data.tools?.length > 0 && !selectedToolId) {
        setSelectedToolId(data.tools[0].id);
        setArgsText(buildSampleArgs(data.tools[0].input_schema));
      }
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [server_id]);

  useEffect(() => {
    loadDetail();
  }, [loadDetail]);

  const handleSelectTool = (tool: MCPToolDTO) => {
    setSelectedToolId(tool.id);
    setArgsText(buildSampleArgs(tool.input_schema));
    setDebugResult(null);
  };

  const handleSave = async () => {
    if (!server) {
      return;
    }
    setSaving(true);
    try {
      const headers: Record<string, string> = {};
      if (authType === 'headers') {
        headerRows.forEach(r => {
          const k = r.key.trim();
          if (k && r.value.trim()) {
            headers[k] = r.value;
          }
        });
      }
      await mcpApi.updateServer({
        server_id: server.id,
        name: name.trim(),
        description: description.trim(),
        endpoint: endpoint.trim(),
        transport,
        auth_type: authType,
        bearer_token: authType === 'bearer' ? bearerToken.trim() : '',
        headers: Object.keys(headers).length > 0 ? headers : undefined,
        passthrough_headers: passthroughRaw
          .split(/[,\n]/)
          .map(s => s.trim())
          .filter(Boolean),
        timeout_ms: timeoutMs || DEFAULT_TIMEOUT_MS,
      });
      Toast.success('配置已保存');
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const handleToggleServer = async (checked: boolean) => {
    if (!server) {
      return;
    }
    try {
      const res = await mcpApi.toggleServer(server.id, checked);
      setServer(res.server);
      Toast.success(checked ? '已启用 MCP 服务' : '已停用 MCP 服务');
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const handleSyncTools = async () => {
    if (!server) {
      return;
    }
    setSyncing(true);
    try {
      const res = await mcpApi.syncTools(server.id);
      setTools(res.tools || []);
      Toast.success(
        `同步完成：新增 ${res.added}，更新 ${res.updated}，移除 ${res.removed}（共 ${res.total} 个工具）`,
      );
      if (res.warnings?.length) {
        res.warnings.forEach(w => Toast.warning(w));
      }
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSyncing(false);
    }
  };

  const handleTest = async () => {
    if (!server) {
      return;
    }
    setTesting(true);
    try {
      const res = await mcpApi.testServer({
        server_id: server.id,
        endpoint: endpoint.trim(),
        transport,
        auth_type: authType,
        bearer_token: authType === 'bearer' ? bearerToken.trim() : '',
        timeout_ms: timeoutMs || DEFAULT_TIMEOUT_MS,
      });
      if (res.ok) {
        Toast.success(
          `连接正常（${res.latency_ms}ms，发现 ${res.tool_count} 个工具）`,
        );
      } else {
        Toast.error(res.error || '连接失败');
      }
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setTesting(false);
    }
  };

  const handleToggleTool = async (tool: MCPToolDTO, checked: boolean) => {
    try {
      const res = await mcpApi.toggleTool(tool.id, checked);
      setTools(prev => prev.map(t => (t.id === tool.id ? res.tool : t)));
      Toast.success(checked ? `已启用 ${tool.name}` : `已停用 ${tool.name}`);
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const handleRunDebug = async () => {
    if (!selectedTool) {
      return;
    }
    let parsed: Record<string, unknown> = {};
    try {
      const raw = argsText.trim();
      parsed = raw ? JSON.parse(raw) : {};
    } catch {
      Toast.warning('参数 JSON 格式不正确');
      return;
    }
    setDebugging(true);
    setDebugResult(null);
    try {
      const res = await mcpApi.debugTool(selectedTool.id, parsed);
      setDebugResult(res);
    } catch (e) {
      setDebugResult({ ok: false, error: (e as Error).message });
    } finally {
      setDebugging(false);
    }
  };

  if (loading) {
    return (
      <div className="h-full w-full flex items-center justify-center">
        <Spin size="large" />
      </div>
    );
  }
  if (!server) {
    return (
      <div className="h-full w-full flex flex-col items-center justify-center gap-[12px]">
        <div className="text-[14px] coz-fg-secondary">未找到该 MCP 服务</div>
        <Button onClick={() => navigate(`/space/${space_id}/mcp`)}>
          返回 MCP 列表
        </Button>
      </div>
    );
  }

  const enabled = server.status === STATUS_ENABLED;

  return (
    <div className="h-full w-full overflow-y-auto p-[24px] flex flex-col gap-[20px] max-w-[1320px] mx-auto">
      <div className="flex items-center justify-between gap-[16px] flex-wrap">
        <div className="flex items-center gap-[10px] min-w-0">
          <Button
            theme="borderless"
            onClick={() => navigate(`/space/${space_id}/mcp`)}
          >
            ← 返回 MCP
          </Button>
          <h1 className="text-[20px] font-semibold coz-fg-plus m-0 truncate">
            {server.name}
          </h1>
          <Tag color="blue">
            {server.transport === 'sse' ? 'SSE' : 'Streamable HTTP'}
          </Tag>
          <Tag color={enabled ? 'green' : 'red'}>
            {enabled ? '已启用' : '已停用'}
          </Tag>
        </div>

        <div className="flex items-center gap-[12px]">
          <div className="flex items-center gap-[6px] text-[13px]">
            <span>启用</span>
            <Switch
              checked={enabled}
              disabled={!canEdit}
              onChange={handleToggleServer}
            />
          </div>
          {canEdit ? (
            <>
              <Button loading={syncing} onClick={handleSyncTools}>
                同步工具
              </Button>
              <Button
                color="hgltplus"
                className="!bg-[#2B5CFF]"
                loading={saving}
                onClick={handleSave}
              >
                保存配置
              </Button>
            </>
          ) : null}
        </div>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-[20px]">
        {/* Left column: connection config + workflow references */}
        <div className="lg:col-span-5 flex flex-col gap-[16px]">
          <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[20px] flex flex-col gap-[14px]">
            <div className="flex items-center justify-between">
              <span className="text-[15px] font-semibold">连接与鉴权配置</span>
              <Button size="small" loading={testing} onClick={handleTest}>
                测试连接
              </Button>
            </div>

            <div>
              <div className="text-[13px] mb-[4px]">服务名称 *</div>
              <Input value={name} disabled={!canEdit} onChange={setName} />
            </div>

            <div>
              <div className="text-[13px] mb-[4px]">描述</div>
              <Input
                value={description}
                disabled={!canEdit}
                onChange={setDescription}
              />
            </div>

            <div>
              <div className="text-[13px] mb-[4px]">传输协议</div>
              <RadioGroup
                type="button"
                disabled={!canEdit}
                value={transport}
                onChange={e => setTransport(e.target.value as MCPTransport)}
              >
                <Radio value="streamable_http">Streamable HTTP</Radio>
                <Radio value="sse">SSE</Radio>
              </RadioGroup>
            </div>

            <div>
              <div className="text-[13px] mb-[4px]">Endpoint URL *</div>
              <Input
                value={endpoint}
                disabled={!canEdit}
                onChange={setEndpoint}
              />
            </div>

            <div>
              <div className="text-[13px] mb-[4px]">鉴权方式</div>
              <RadioGroup
                type="button"
                disabled={!canEdit}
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
                <div className="text-[13px] mb-[4px]">
                  Bearer Token{' '}
                  {server.has_secret && server.bearer_masked ? (
                    <span className="text-[12px] coz-fg-dim">
                      （当前：{server.bearer_masked}，留空保留原值）
                    </span>
                  ) : null}
                </div>
                <Input
                  mode="password"
                  disabled={!canEdit}
                  value={bearerToken}
                  onChange={setBearerToken}
                  placeholder="输入新 Token 以替换，留空保持不变"
                />
              </div>
            ) : null}

            {authType === 'headers' ? (
              <div className="flex flex-col gap-[8px]">
                <div className="flex items-center justify-between">
                  <span className="text-[13px]">
                    自定义请求头（留空值则保持原加密凭据）
                  </span>
                  {canEdit ? (
                    <Button
                      size="small"
                      theme="borderless"
                      onClick={() =>
                        setHeaderRows(prev => [...prev, { key: '', value: '' }])
                      }
                    >
                      + 添加
                    </Button>
                  ) : null}
                </div>
                {headerRows.map((row, idx) => (
                  <div key={idx} className="flex items-center gap-[8px]">
                    <Input
                      disabled={!canEdit}
                      value={row.key}
                      placeholder="Header 名称"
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
                      disabled={!canEdit}
                      value={row.value}
                      placeholder="输入新值"
                      onChange={v =>
                        setHeaderRows(prev =>
                          prev.map((item, i) =>
                            i === idx ? { ...item, value: v } : item,
                          ),
                        )
                      }
                    />
                  </div>
                ))}
              </div>
            ) : null}

            <div className="grid grid-cols-2 gap-[12px]">
              <div>
                <div className="text-[13px] mb-[4px]">超时（ms）</div>
                <InputNumber
                  disabled={!canEdit}
                  value={timeoutMs}
                  min={1000}
                  max={120000}
                  step={1000}
                  onChange={v => setTimeoutMs(Number(v) || DEFAULT_TIMEOUT_MS)}
                  className="w-full"
                />
              </div>
              <div>
                <div className="text-[13px] mb-[4px]">透传请求头白名单</div>
                <Input
                  disabled={!canEdit}
                  value={passthroughRaw}
                  onChange={setPassthroughRaw}
                  placeholder="逗号分隔"
                />
              </div>
            </div>

            {server.last_sync_error ? (
              <div className="text-[12px] text-red-500">
                最近同步异常：{server.last_sync_error}
              </div>
            ) : server.last_synced_at > 0 ? (
              <div className="text-[12px] coz-fg-dim">
                最近同步时间：
                {new Date(server.last_synced_at).toLocaleString('zh-CN')}
              </div>
            ) : null}
          </div>

          <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[20px] flex flex-col gap-[10px]">
            <div className="text-[15px] font-semibold">
              引用该 MCP 的工作流（{refs.length}）
            </div>
            {refs.length === 0 ? (
              <div className="text-[13px] coz-fg-dim">
                暂无工作流或对话流引用该 MCP 服务。
              </div>
            ) : (
              <div className="flex flex-col gap-[8px]">
                {refs.map(wf => (
                  <div
                    key={wf.workflow_id}
                    className="flex items-center justify-between text-[13px] py-[6px] px-[10px] rounded-[6px] coz-bg-plus cursor-pointer hover:coz-mg-secondary-hovered"
                    onClick={() =>
                      navigate(
                        `/work_flow?space_id=${space_id}&workflow_id=${wf.workflow_id}`,
                      )
                    }
                  >
                    <span className="truncate font-medium">
                      {wf.workflow_name || wf.workflow_id}
                    </span>
                    <Tag size="small" color="blue">
                      打开工作流
                    </Tag>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>

        {/* Right column: synced tools + live tool debug bench */}
        <div className="lg:col-span-7 flex flex-col gap-[16px]">
          <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[20px] flex flex-col gap-[12px]">
            <div className="flex items-center justify-between">
              <span className="text-[15px] font-semibold">
                已同步工具（{tools.length}）
              </span>
              <span className="text-[12px] coz-fg-dim">
                点击任意工具可在下方调试台直接调用
              </span>
            </div>

            {tools.length === 0 ? (
              <div className="text-[13px] coz-fg-dim py-[20px] text-center">
                暂未发现可用工具，请点击右上角「同步工具」。
              </div>
            ) : (
              <div className="flex flex-col gap-[8px] max-h-[340px] overflow-y-auto pr-[4px]">
                {tools.map(t => {
                  const isSelected = selectedTool?.id === t.id;
                  const hasOutputSchema =
                    Object.keys(
                      (t.output_schema?.properties as Record<
                        string,
                        unknown
                      >) || {},
                    ).length > 0;
                  return (
                    <div
                      key={t.id}
                      onClick={() => handleSelectTool(t)}
                      className={[
                        'rounded-[8px] border border-solid p-[12px] cursor-pointer transition-colors',
                        isSelected
                          ? 'border-[#2B5CFF] bg-[#2B5CFF]/5'
                          : 'coz-stroke-primary hover:coz-mg-secondary-hovered',
                      ].join(' ')}
                    >
                      <div className="flex items-center justify-between gap-[12px]">
                        <div className="flex items-center gap-[8px] min-w-0">
                          <span className="font-mono text-[13px] font-semibold truncate">
                            {t.name}
                          </span>
                          {hasOutputSchema ? (
                            <Tag size="small" color="cyan">
                              结构化出参
                            </Tag>
                          ) : null}
                        </div>
                        <div
                          className="flex items-center gap-[6px] shrink-0"
                          onClick={e => e.stopPropagation()}
                        >
                          <Switch
                            size="small"
                            checked={t.enabled}
                            disabled={!canEdit}
                            onChange={checked => handleToggleTool(t, checked)}
                          />
                        </div>
                      </div>
                      <div className="text-[12px] coz-fg-secondary mt-[4px]">
                        {t.description || '暂无工具描述'}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          {/* Live Debug Bench */}
          <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[20px] flex flex-col gap-[12px]">
            <div className="flex items-center justify-between">
              <span className="text-[15px] font-semibold">
                在线调试台
                {selectedTool ? ` · ${selectedTool.name}` : ''}
              </span>
              <Button
                color="hgltplus"
                className="!bg-[#2B5CFF]"
                disabled={!selectedTool}
                loading={debugging}
                onClick={handleRunDebug}
              >
                执行调用
              </Button>
            </div>

            {selectedTool ? (
              <>
                <div className="text-[12px] coz-fg-dim">
                  入参 JSON（自动根据 MCP inputSchema 生成模板）
                </div>
                <TextArea
                  rows={5}
                  value={argsText}
                  onChange={setArgsText}
                  className="font-mono text-[12px]"
                />
                {debugResult ? (
                  <div className="rounded-[8px] border border-solid coz-stroke-primary coz-bg-plus p-[12px] flex flex-col gap-[8px]">
                    <div className="flex items-center justify-between text-[12px]">
                      <Tag
                        color={debugResult.ok ? 'green' : 'red'}
                        size="small"
                      >
                        {debugResult.ok ? '调用成功' : '调用失败'}
                      </Tag>
                      {typeof debugResult.latency_ms === 'number' ? (
                        <span className="coz-fg-dim">
                          耗时 {debugResult.latency_ms}ms
                        </span>
                      ) : null}
                    </div>
                    <pre className="m-0 text-[12px] font-mono whitespace-pre-wrap break-all max-h-[260px] overflow-y-auto">
                      {debugResult.error
                        ? debugResult.error
                        : debugResult.structured_content
                          ? JSON.stringify(
                              debugResult.structured_content,
                              null,
                              2,
                            )
                          : debugResult.text || '(空响应)'}
                    </pre>
                  </div>
                ) : null}
              </>
            ) : (
              <div className="text-[13px] coz-fg-dim">
                请先在上方选择一个工具进行调试。
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
};
