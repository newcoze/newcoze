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

import { isEnLocale, tr } from '@newcoze-arch/i18n';
import { ResourceObjectIcon } from '@newcoze-arch/bot-icons';
import { type ReferencingWorkflow } from '@newcoze/workspace-base';
import {
  IconCozArrowLeft,
  IconCozInfoCircle,
} from '@coze-arch/coze-design/icons';
import {
  Button,
  IconButton,
  Input,
  InputNumber,
  Radio,
  RadioGroup,
  Spin,
  Switch,
  Tag,
  TextArea,
  Toast,
  Tooltip,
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
  const isServerDisabled = server ? server.status !== STATUS_ENABLED : false;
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

  const validateEndpointUrl = (): string | null => {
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

  const buildHeadersMap = (): Record<string, string> | undefined => {
    if (authType !== 'headers') {
      return undefined;
    }
    const headers: Record<string, string> = {};
    headerRows.forEach(r => {
      const k = r.key.trim();
      if (k && r.value.trim()) {
        headers[k] = r.value;
      }
    });
    return Object.keys(headers).length > 0 ? headers : undefined;
  };

  const handleSave = async () => {
    if (!server) {
      return;
    }
    if (!name.trim()) {
      Toast.warning(tr('请填写 MCP 服务名称', 'Please enter a service name'));
      return;
    }
    const epErr = validateEndpointUrl();
    if (epErr) {
      Toast.warning(epErr);
      return;
    }
    setSaving(true);
    try {
      await mcpApi.updateServer({
        server_id: server.id,
        name: name.trim(),
        description: description.trim(),
        endpoint: endpoint.trim(),
        transport,
        auth_type: authType,
        bearer_token: authType === 'bearer' ? bearerToken.trim() : '',
        headers: buildHeadersMap(),
        passthrough_headers: passthroughRaw
          .split(/[,\n]/)
          .map(s => s.trim())
          .filter(Boolean),
        timeout_ms: timeoutMs || DEFAULT_TIMEOUT_MS,
      });
      Toast.success(tr('配置已保存', 'Configuration saved'));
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
      Toast.success(
        checked
          ? tr(
              '已启用 MCP 服务，关联流程现可正常调用',
              'MCP service enabled for referencing flows',
            )
          : tr(
              '已停用 MCP 服务，关联流程调用时将跳过或报错',
              'MCP service disabled',
            ),
      );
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
        tr(
          `同步完成：新增 ${res.added}，更新 ${res.updated}，移除 ${res.removed}（共 ${res.total} 个工具）`,
          `Sync complete: +${res.added} added, ${res.updated} updated, -${res.removed} removed (${res.total} tools total)`,
        ),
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
    const epErr = validateEndpointUrl();
    if (epErr) {
      Toast.warning(epErr);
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
        headers: buildHeadersMap(),
        timeout_ms: timeoutMs || DEFAULT_TIMEOUT_MS,
      });
      if (res.ok) {
        Toast.success(
          tr(
            `连接正常（${res.latency_ms}ms，发现 ${res.tool_count} 个工具）`,
            `Connected (${res.latency_ms}ms, ${res.tool_count} tools discovered)`,
          ),
        );
      } else {
        Toast.error(res.error || tr('连接失败', 'Connection failed'));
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
      Toast.success(
        checked
          ? tr(`已启用 ${tool.name}`, `Enabled ${tool.name}`)
          : tr(`已停用 ${tool.name}`, `Disabled ${tool.name}`),
      );
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const handleRunDebug = async () => {
    if (!selectedTool) {
      return;
    }
    if (isServerDisabled) {
      Toast.warning(
        tr('服务已停用，请先启用服务后再调试', 'Server is disabled, please enable it before debugging'),
      );
      return;
    }
    let parsed: Record<string, unknown> = {};
    try {
      const raw = argsText.trim();
      const val = raw ? JSON.parse(raw) : {};
      if (typeof val !== 'object' || val === null || Array.isArray(val)) {
        Toast.warning(
          tr(
            '参数必须是 JSON 对象格式（如 {"key": "value"}）',
            'Arguments must be a JSON object (e.g. {"key": "value"})',
          ),
        );
        return;
      }
      parsed = val as Record<string, unknown>;
    } catch {
      Toast.warning(
        tr(
          '参数 JSON 格式不正确，请检查语法',
          'Invalid JSON format in arguments',
        ),
      );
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
        <div className="text-[14px] coz-fg-secondary">
          {tr('未找到该 MCP 服务', 'MCP service not found')}
        </div>
        <Button
          color="primary"
          onClick={() => navigate(`/space/${space_id}/mcp`)}
        >
          {tr('返回 MCP 列表', 'Back to MCP List')}
        </Button>
      </div>
    );
  }

  const enabled = server.status === STATUS_ENABLED;
  const updatedTimeLabel = server.updated_at
    ? new Date(
        server.updated_at > 1e12 ? server.updated_at : server.updated_at * 1000,
      ).toLocaleString()
    : '';

  return (
    <div className="h-full w-full flex flex-col coz-bg-primary overflow-hidden">
      {/* Unified Top Header */}
      <div className="nc-detail-header h-[64px] px-[24px] border-b border-solid coz-stroke-primary coz-bg-max flex items-center justify-between gap-[16px] shrink-0">
        <div className="flex items-center gap-[8px] min-w-0">
          <IconButton
            icon={<IconCozArrowLeft />}
            color="secondary"
            onClick={() => navigate(`/space/${space_id}/mcp`)}
          />
          <ResourceObjectIcon
            kind="mcp"
            iconUri={server.icon_uri}
            iconUrl={server.icon_url}
            size={36}
            alt={server.name}
          />
          <div className="min-w-0 flex flex-col justify-center gap-[4px] pl-[2px]">
            <div className="flex items-center gap-[6px] min-w-0">
              <span className="text-[16px] leading-[22px] font-semibold coz-fg-plus truncate max-w-[300px]">
                {server.name}
              </span>
              {server.description ? (
                <Tooltip content={server.description}>
                  <IconButton
                    icon={<IconCozInfoCircle />}
                    color="secondary"
                    size="mini"
                    className="!w-[20px] !h-[20px] shrink-0"
                  />
                </Tooltip>
              ) : null}
              <Tag size="small" color={enabled ? 'green' : 'red'}>
                {enabled ? tr('已启用', 'Enabled') : tr('已停用', 'Disabled')}
              </Tag>
            </div>
            <div className="flex items-center gap-[6px] flex-nowrap">
              <Tag size="small" color="blue">
                {server.transport === 'sse' ? 'SSE' : 'Streamable HTTP'}
              </Tag>
              <Tag size="small" color="primary">
                {tr(
                  `${server.tool_count ?? tools.length} 个工具`,
                  `${server.tool_count ?? tools.length} tools`,
                )}
              </Tag>
              {updatedTimeLabel ? (
                <Tag size="small" color="primary">
                  {tr('更新于 ', 'Updated ')}
                  {updatedTimeLabel}
                </Tag>
              ) : null}
            </div>
          </div>
        </div>

        <div className="flex items-center gap-[8px] shrink-0">
          <div className="flex items-center gap-[8px] text-[14px] coz-fg-secondary mr-[4px]">
            <span>{tr('启用服务', 'Enabled')}</span>
            <Switch
              checked={enabled}
              disabled={!canEdit}
              onChange={handleToggleServer}
            />
          </div>
          {canEdit ? (
            <>
              <Button
                size="default"
                color="primary"
                loading={syncing}
                onClick={handleSyncTools}
              >
                {tr('同步工具列表', 'Sync Tools')}
              </Button>
              <Button
                size="default"
                color="hgltplus"
                className="nc-btn-primary"
                loading={saving}
                onClick={handleSave}
              >
                {tr('保存配置', 'Save Changes')}
              </Button>
            </>
          ) : null}
        </div>
      </div>

      <div className="flex-1 overflow-y-auto">
        <div className="p-[24px] flex flex-col gap-[20px] max-w-[1600px]">
          <div className="grid grid-cols-1 lg:grid-cols-12 gap-[20px]">
            {/* Left column: connection config + workflow references */}
            <div className="lg:col-span-5 flex flex-col gap-[16px]">
              <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[20px] flex flex-col gap-[14px]">
                <div className="flex items-center justify-between">
                  <span className="text-[15px] font-semibold">
                    {tr('服务连接与鉴权', 'Connection & Authentication')}
                  </span>
                  <Button
                    color="primary"
                    size="small"
                    loading={testing}
                    onClick={handleTest}
                  >
                    {tr('测试连接', 'Test Connection')}
                  </Button>
                </div>

                <div>
                  <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
                    {tr('服务名称 *', 'Service Name *')}
                  </div>
                  <Input value={name} disabled={!canEdit} onChange={setName} />
                </div>

                <div>
                  <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
                    {tr('业务能力说明', 'Business Capabilities')}
                  </div>
                  <Input
                    value={description}
                    disabled={!canEdit}
                    onChange={setDescription}
                    placeholder={tr(
                      '说明该服务涵盖的业务系统与操作范围，便于编排时识别',
                      'Describe what business systems or operations this service exposes',
                    )}
                  />
                </div>

                <div>
                  <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
                    {tr('通信方式', 'Transport Protocol')}
                  </div>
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
                  <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
                    {tr('服务地址 (Endpoint URL) *', 'Endpoint URL *')}
                  </div>
                  <Input
                    value={endpoint}
                    disabled={!canEdit}
                    onChange={setEndpoint}
                  />
                </div>

                <div>
                  <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
                    {tr('访问鉴权', 'Authentication')}
                  </div>
                  <RadioGroup
                    type="button"
                    disabled={!canEdit}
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
                      Bearer Token{' '}
                      {server.has_secret && server.bearer_masked ? (
                        <span className="text-[12px] coz-fg-dim">
                          {tr(
                            `（当前：${server.bearer_masked}，留空保留原值）`,
                            `(Saved: ${server.bearer_masked}; leave blank to keep)`,
                          )}
                        </span>
                      ) : null}
                    </div>
                    <Input
                      mode="password"
                      disabled={!canEdit}
                      value={bearerToken}
                      onChange={setBearerToken}
                      placeholder={tr(
                        '填写新密钥后保存即替换，留空保持不变',
                        'Enter a new token to rotate, or leave blank to keep existing',
                      )}
                    />
                  </div>
                ) : null}

                {authType === 'headers' ? (
                  <div className="flex flex-col gap-[8px]">
                    <div className="flex items-center justify-between">
                      <span className="text-[13px]">
                        {tr(
                          '固定鉴权请求头（值留空则保留原加密凭据）',
                          'Static Auth Headers (leave value blank to keep saved secret)',
                        )}
                      </span>
                      {canEdit ? (
                        <Button
                          color="secondary"
                          size="small"
                          theme="borderless"
                          onClick={() =>
                            setHeaderRows(prev => [
                              ...prev,
                              { key: '', value: '' },
                            ])
                          }
                        >
                          {tr('+ 添加', '+ Add')}
                        </Button>
                      ) : null}
                    </div>
                    {headerRows.map((row, idx) => (
                      <div key={idx} className="flex items-center gap-[8px]">
                        <Input
                          disabled={!canEdit}
                          value={row.key}
                          placeholder={tr('请求头名称', 'Header name')}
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
                          placeholder={tr('输入新值', 'New secret value')}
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
                    <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
                      {tr('单次调用超时（ms）', 'Call Timeout (ms)')}
                    </div>
                    <InputNumber
                      disabled={!canEdit}
                      value={timeoutMs}
                      min={1000}
                      max={120000}
                      step={1000}
                      onChange={v =>
                        setTimeoutMs(Number(v) || DEFAULT_TIMEOUT_MS)
                      }
                      className="w-full"
                    />
                  </div>
                  <div>
                    <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
                      {tr('SDK 调用请求头透传', 'Forward SDK Caller Headers')}
                    </div>
                    <Input
                      disabled={!canEdit}
                      value={passthroughRaw}
                      onChange={setPassthroughRaw}
                      placeholder={tr(
                        '如 X-End-User-Id, X-Tenant-Id',
                        'e.g. X-End-User-Id, X-Tenant-Id',
                      )}
                    />
                  </div>
                </div>
                <div className="text-[12px] coz-fg-secondary">
                  {tr(
                    '提示：配置「SDK 调用请求头透传」后，业务系统通过 SDK 调用工作流/对话流时附带的指定请求头（如终端用户 ID、租户标识）将原样转发给此 MCP 服务，方便下游业务接口识别当前请求上下文。',
                    'Tip: Headers listed in "Forward SDK Caller Headers" (such as end-user or tenant IDs sent by your application when calling the SDK) are forwarded verbatim to this MCP service so downstream APIs know who initiated the request.',
                  )}
                </div>

                {server.last_sync_error ? (
                  <div className="text-[12px] text-red-500">
                    {tr('最近同步异常：', 'Last sync error: ')}
                    {server.last_sync_error}
                  </div>
                ) : server.last_synced_at > 0 ? (
                  <div className="text-[12px] coz-fg-dim">
                    {tr('最近同步时间：', 'Last synced: ')}
                    {new Date(server.last_synced_at).toLocaleString(
                      isEnLocale() ? 'en-US' : 'zh-CN',
                    )}
                  </div>
                ) : null}
              </div>

              <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[20px] flex flex-col gap-[10px]">
                <div className="text-[15px] font-semibold">
                  {tr(
                    `正在引用此服务的流程（${refs.length}）`,
                    `Referencing Flows (${refs.length})`,
                  )}
                </div>
                {refs.length === 0 ? (
                  <div className="text-[13px] coz-fg-dim">
                    {tr(
                      '暂无工作流或对话流引用该 MCP 服务。',
                      'No workflows or chatflows reference this MCP service yet.',
                    )}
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
                          {tr('查看流程', 'Open Flow')}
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
                    {tr(
                      `可用业务工具（${tools.length}）`,
                      `Synced Tools (${tools.length})`,
                    )}
                  </span>
                  <span className="text-[12px] coz-fg-dim">
                    {tr(
                      '可按需启停单个工具；点击工具即可在下方调试台模拟真实入参试调',
                      'Toggle individual tools on or off; click any tool to test it with sample inputs below',
                    )}
                  </span>
                </div>

                {tools.length === 0 ? (
                  <div className="text-[13px] coz-fg-dim py-[20px] text-center">
                    {tr(
                      '暂未同步到工具，请点击右上角「同步工具列表」从业务服务端拉取。',
                      'No tools synced yet. Click "Sync Tools" in the top right to fetch tools from the server.',
                    )}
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
                                  {tr('结构化返回', 'Structured Output')}
                                </Tag>
                              ) : null}
                            </div>
                            <div
                              className="flex items-center gap-[6px] shrink-0"
                              onClick={e => e.stopPropagation()}
                            >
                              {isServerDisabled ? (
                                <Tag
                                  size="small"
                                  color="yellow"
                                  style={{
                                    color: '#ad4e00',
                                    backgroundColor: '#fff7e8',
                                    borderColor: '#ffd591',
                                  }}
                                >
                                  {tr('所属服务已停用', 'Server Disabled')}
                                </Tag>
                              ) : null}
                              <Switch
                                size="small"
                                checked={t.enabled}
                                disabled={!canEdit}
                                onChange={checked =>
                                  handleToggleTool(t, checked)
                                }
                              />
                            </div>
                          </div>
                          <div className="text-[12px] coz-fg-secondary mt-[4px]">
                            {t.description ||
                              tr(
                                '服务端未提供描述（建议在服务端补充描述，便于模型准确判断调用时机）',
                                'No description provided by server (adding one helps models decide when to invoke this tool)',
                              )}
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
                    {tr('工具联调测试台', 'Live Tool Test Bench')}
                    {selectedTool ? ` · ${selectedTool.name}` : ''}
                  </span>
                  {isServerDisabled ? (
                    <Tooltip
                      content={tr(
                        '服务已停用，请先启用服务后再调试',
                        'Server is disabled. Please enable the server before debugging.',
                      )}
                    >
                      <span className="inline-flex">
                        <Button
                          color="hgltplus"
                          className="nc-btn-primary"
                          disabled
                          onClick={handleRunDebug}
                        >
                          {tr('发起测试调用', 'Run Tool Call')}
                        </Button>
                      </span>
                    </Tooltip>
                  ) : (
                    <Button
                      color="hgltplus"
                      className="nc-btn-primary"
                      disabled={!selectedTool}
                      loading={debugging}
                      onClick={handleRunDebug}
                    >
                      {tr('发起测试调用', 'Run Tool Call')}
                    </Button>
                  )}
                </div>

                {selectedTool ? (
                  <>
                    <div className="text-[12px] coz-fg-dim">
                      {tr(
                        '请求入参 JSON（已按该工具的参数定义自动生成示例结构，可直接修改验证下游接口返回）',
                        'Input JSON (pre-filled from the tool schema—edit values to verify downstream API responses before wiring into flows)',
                      )}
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
                            {debugResult.ok
                              ? tr('调用成功', 'Succeeded')
                              : tr('调用失败', 'Failed')}
                          </Tag>
                          {typeof debugResult.latency_ms === 'number' ? (
                            <span className="coz-fg-dim">
                              {tr(
                                `耗时 ${debugResult.latency_ms}ms`,
                                `${debugResult.latency_ms}ms`,
                              )}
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
                              : debugResult.text ||
                                tr('(空响应)', '(Empty response)')}
                        </pre>
                      </div>
                    ) : null}
                  </>
                ) : (
                  <div className="text-[13px] coz-fg-dim">
                    {tr(
                      '请先在上方列表中选择一个工具进行联调验证。',
                      'Select a tool from the list above to test it.',
                    )}
                  </div>
                )}
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};
