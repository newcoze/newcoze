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

/* eslint-disable @newcoze-arch/max-line-per-function -- admin mcp server overview page */
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';

import { tr } from '@newcoze-arch/i18n';
import {
  Button,
  Input,
  Modal,
  TabPane,
  Table,
  Tabs,
  Tag,
  Toast,
} from '@coze-arch/coze-design';

import { adminFetch } from './api';
import { AdminFormSection, AdminPageShell } from './admin-form-ui';
import {
  API_KEY_PLACEHOLDER,
  buildClaudeCodeCommand,
  buildCurlVerifyCommand,
  buildMcpClientConfigJson,
  buildMcpEndpointUrl,
  copyTextToClipboard,
  type McpSelfTestResult,
  type McpServerStatus,
  type McpToolMeta,
  resolveMcpBaseUrl,
  TOOL_I18N_MAP,
} from './mcp-config-snippets';

const CATEGORY_LABELS: Record<string, { zh: string; en: string; color: string }> = {
  workflow: { zh: '工作流', en: 'Workflow', color: 'blue' },
  chatflow: { zh: '对话流', en: 'Chatflow', color: 'green' },
  knowledge: { zh: '知识库', en: 'Knowledge', color: 'orange' },
};

const handleCopy = async (text: string) => {
  const copied = await copyTextToClipboard(text);
  if (copied) {
    Toast.success(tr('已复制到剪贴板', 'Copied to clipboard'));
  } else {
    Toast.error(
      tr('复制失败，请手动选中文本复制', 'Copy failed. Please select and copy manually.'),
    );
  }
};

const CodeSnippetBox = ({ text }: { text: string }) => (
  <div className="relative rounded-[8px] border border-solid coz-stroke-primary bg-[#F7F8FA] dark:bg-black/20 px-[14px] py-[12px]">
    <pre className="m-0 overflow-x-auto text-[12px] leading-[20px] font-mono whitespace-pre-wrap break-all coz-fg-primary">
      {text}
    </pre>
  </div>
);

const SnippetPane = ({
  label,
  text,
}: {
  label: string;
  text: string;
}) => (
  <div className="flex flex-col gap-[10px] pt-[8px]">
    <div className="flex items-center justify-between">
      <span className="text-[12px] coz-fg-secondary">{label}</span>
      <Button size="small" color="secondary" onClick={() => void handleCopy(text)}>
        {tr('复制配置', 'Copy Config')}
      </Button>
    </div>
    <CodeSnippetBox text={text} />
  </div>
);

export const AdminMcpServerPage = () => {
  const navigate = useNavigate();
  const [status, setStatus] = useState<McpServerStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [selfTesting, setSelfTesting] = useState(false);
  const [selfTestSummary, setSelfTestSummary] = useState<{
    ok: boolean;
    text: string;
  } | null>(null);
  const [previewKey, setPreviewKey] = useState('');
  const [activeTab, setActiveTab] = useState('json');
  const [schemaTool, setSchemaTool] = useState<McpToolMeta | null>(null);

  const loadStatus = useCallback(async () => {
    setLoading(true);
    setLoadError(null);
    try {
      const data = await adminFetch<McpServerStatus>('/api/admin/mcp_server/status');
      setStatus(data);
    } catch (e) {
      setLoadError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadStatus();
  }, [loadStatus]);

  const runSelfTest = async () => {
    setSelfTesting(true);
    try {
      const res = await adminFetch<McpSelfTestResult>('/api/admin/mcp_server/test', {
        method: 'POST',
      });
      const timeLabel = new Date().toLocaleTimeString();
      if (res.healthy) {
        setSelfTestSummary({
          ok: true,
          text: tr(
            `进程内协议自检通过 · ${res.protocol_version} · ${res.tool_count} 个工具 · ${res.latency_ms} ms（${timeLabel}）`,
            `In-process protocol check passed · ${res.protocol_version} · ${res.tool_count} tools · ${res.latency_ms} ms (${timeLabel})`,
          ),
        });
      } else {
        setSelfTestSummary({
          ok: false,
          text: tr(
            `协议自检未通过：${res.error || '未知错误'}（${timeLabel}）`,
            `Protocol check failed: ${res.error || 'unknown error'} (${timeLabel})`,
          ),
        });
      }
    } catch (e) {
      setSelfTestSummary({
        ok: false,
        text: e instanceof Error ? e.message : String(e),
      });
    } finally {
      setSelfTesting(false);
    }
  };

  const effectiveBaseUrl = useMemo(
    () =>
      resolveMcpBaseUrl(
        status
          ? {
              server_host: status.server_host,
              server_host_configured: status.server_host_configured,
            }
          : null,
        window.location.origin,
      ),
    [status],
  );
  const endpointUrl = buildMcpEndpointUrl(
    effectiveBaseUrl,
    status?.endpoint_path || '/mcp',
  );
  const keyOrPlaceholder = previewKey.trim() || API_KEY_PLACEHOLDER;

  const isRunning = status?.status !== 'degraded';
  const toolCount = status?.tool_count ?? 8;

  const columns = [
    {
      title: tr('工具名称', 'Tool Name'),
      dataIndex: 'name',
      width: 230,
      render: (_: unknown, r: McpToolMeta) => (
        <code className="text-[12px] font-mono coz-fg-plus bg-[#F2F3F5] dark:bg-white/10 px-[6px] py-[2px] rounded-[4px]">
          {r.name}
        </code>
      ),
    },
    {
      title: tr('分类', 'Category'),
      dataIndex: 'category',
      width: 110,
      render: (_: unknown, r: McpToolMeta) => {
        const cat = CATEGORY_LABELS[r.category];
        return (
          <Tag color={cat?.color || 'grey'} size="small">
            {cat ? tr(cat.zh, cat.en) : r.category}
          </Tag>
        );
      },
    },
    {
      title: tr('功能描述', 'Description'),
      dataIndex: 'description',
      render: (_: unknown, r: McpToolMeta) => {
        const localized = TOOL_I18N_MAP[r.name];
        return localized ? tr(localized.zh, localized.en) : r.description;
      },
    },
    {
      title: tr('所需权限 Scope', 'Required Scope'),
      dataIndex: 'required_scope',
      width: 165,
      render: (_: unknown, r: McpToolMeta) => (
        <code className="text-[12px] font-mono coz-fg-secondary">{r.required_scope}</code>
      ),
    },
    {
      title: tr('参数定义', 'Parameters'),
      dataIndex: 'input_schema',
      width: 125,
      render: (_: unknown, r: McpToolMeta) => (
        <Button size="small" color="secondary" onClick={() => setSchemaTool(r)}>
          {tr('查看 Schema', 'View Schema')}
        </Button>
      ),
    },
  ];

  return (
    <AdminPageShell
      title={tr('MCP 服务', 'MCP Server')}
      description={tr(
        '将 Newcoze 工作流、对话流与知识库以标准 MCP 协议对外提供调用，客户端可直接接入根路径 /mcp 端点。',
        'Expose Newcoze workflows, chatflows and knowledge bases via standard MCP at the /mcp endpoint.',
      )}
      extra={
        <Button onClick={() => void loadStatus()} loading={loading}>
          {tr('刷新状态', 'Refresh')}
        </Button>
      }
    >
      {/* Block 1: Status Banner */}
      <section className="rounded-[12px] border border-solid coz-stroke-primary coz-bg-max px-[20px] py-[18px] flex flex-col gap-[16px]">
        <div className="flex flex-wrap items-start justify-between gap-[16px]">
          <div className="flex items-start gap-[12px]">
            <span className="relative flex h-[12px] w-[12px] mt-[6px] shrink-0">
              {isRunning ? (
                <>
                  <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-emerald-400 opacity-75" />
                  <span className="relative inline-flex rounded-full h-[12px] w-[12px] bg-emerald-500" />
                </>
              ) : (
                <span className="relative inline-flex rounded-full h-[12px] w-[12px] bg-amber-500" />
              )}
            </span>
            <div className="flex flex-col gap-[6px]">
              <div className="text-[16px] font-semibold coz-fg-plus">
                {isRunning
                  ? tr('MCP 服务运行中', 'MCP Server Running')
                  : tr('MCP 依赖异常', 'MCP Dependency Degraded')}
              </div>
              <div className="text-[12px] leading-[18px] coz-fg-secondary">
                {tr(
                  '随主服务自动启动并常驻运行，与 OpenAPI 共用 sk- API Key 鉴权与工作空间隔离策略。',
                  'Starts with the main server and shares sk- API Key auth and workspace isolation with OpenAPI.',
                )}
              </div>
              {selfTestSummary ? (
                <div
                  className={`text-[12px] ${
                    selfTestSummary.ok ? 'text-emerald-600' : 'text-red-500'
                  }`}
                >
                  {selfTestSummary.text}
                </div>
              ) : null}
              {loadError ? (
                <div className="text-[12px] text-red-500">{loadError}</div>
              ) : null}
            </div>
          </div>
          <div className="flex items-center gap-[8px] shrink-0">
            <Button
              color="primary"
              loading={selfTesting}
              onClick={() => void runSelfTest()}
            >
              {tr('协议自检', 'Protocol Check')}
            </Button>
            <Button color="secondary" onClick={() => navigate('/admin/api-keys')}>
              {tr('管理 API Key', 'Manage API Keys')}
            </Button>
          </div>
        </div>

        <div className="grid grid-cols-2 md:grid-cols-4 gap-[12px]">
          <div className="rounded-[8px] bg-[#F7F8FA] dark:bg-white/5 px-[12px] py-[10px]">
            <div className="text-[11px] coz-fg-secondary">{tr('服务状态', 'Status')}</div>
            <div className="text-[13px] font-medium coz-fg-plus mt-[4px]">
              {isRunning ? tr('运行中（常驻）', 'Running (always-on)') : tr('依赖异常', 'Degraded')}
            </div>
          </div>
          <div className="rounded-[8px] bg-[#F7F8FA] dark:bg-white/5 px-[12px] py-[10px]">
            <div className="text-[11px] coz-fg-secondary">{tr('传输协议', 'Transport')}</div>
            <div className="text-[13px] font-medium coz-fg-plus mt-[4px]">
              Streamable HTTP (JSON-RPC 2.0)
            </div>
          </div>
          <div className="rounded-[8px] bg-[#F7F8FA] dark:bg-white/5 px-[12px] py-[10px]">
            <div className="text-[11px] coz-fg-secondary">{tr('协议版本', 'Protocol Version')}</div>
            <div className="text-[13px] font-medium coz-fg-plus mt-[4px]">
              {status?.protocol_version || '2025-06-18'}
              <span className="text-[11px] font-normal coz-fg-secondary ml-[4px]">
                (兼容 2025-03-26)
              </span>
            </div>
          </div>
          <div className="rounded-[8px] bg-[#F7F8FA] dark:bg-white/5 px-[12px] py-[10px]">
            <div className="text-[11px] coz-fg-secondary">{tr('已暴露工具', 'Exposed Tools')}</div>
            <div className="text-[13px] font-medium coz-fg-plus mt-[4px]">
              {tr(`${toolCount} 个（工作流 / 对话流 / 知识库）`, `${toolCount} tools`)}
            </div>
          </div>
        </div>
      </section>

      {/* Block 2: Connection Info & Snippets */}
      <AdminFormSection
        title={tr('连接信息与客户端配置', 'Connection & Client Configuration')}
        description={tr(
          '选择你的 MCP 客户端，复制对应配置模板后替换密钥即可使用。',
          'Copy the snippet for your MCP client and replace the API key placeholder.',
        )}
      >
        <div className="flex flex-col gap-[14px]">
          <div className="flex flex-col gap-[6px]">
            <div className="text-[13px] font-medium coz-fg-plus">
              {tr('MCP 端点地址（Endpoint URL）', 'MCP Endpoint URL')}
            </div>
            <div className="flex items-center gap-[8px]">
              <Input value={endpointUrl} readOnly />
              <Button color="secondary" onClick={() => void handleCopy(endpointUrl)}>
                {tr('复制地址', 'Copy URL')}
              </Button>
            </div>
            {status && !status.server_host_configured ? (
              <div className="rounded-[8px] bg-amber-50 text-amber-800 px-[12px] py-[8px] text-[12px] flex flex-wrap items-center justify-between gap-[8px]">
                <span>
                  {tr(
                    `尚未配置系统对外域名（Server Host），当前使用浏览器来源 ${window.location.origin}。若通过反向代理或域名对外提供服务，建议先配置正式域名。`,
                    `Server Host is not configured. Using browser origin ${window.location.origin}. Configure your public domain for remote clients.`,
                  )}
                </span>
                <button
                  type="button"
                  className="text-[#2B5CFF] underline cursor-pointer bg-transparent border-0 p-0"
                  onClick={() => navigate('/admin/system')}
                >
                  {tr('前往系统设置', 'System Settings')}
                </button>
              </div>
            ) : null}
          </div>

          <div className="rounded-[8px] bg-[#F7F8FA] dark:bg-white/5 px-[12px] py-[10px] text-[12px] leading-[20px] coz-fg-secondary">
            <div>
              <span className="font-medium coz-fg-plus">{tr('鉴权方式', 'Authentication')}：</span>
              <code className="font-mono ml-[6px] coz-fg-plus">
                Authorization: Bearer {keyOrPlaceholder}
              </code>
            </div>
            <div className="mt-[4px]">
              {tr(
                '直接复用 /admin/api-keys 签发的 sk- 密钥；密钥绑定的工作空间范围与 Scope 自动生效，调用 MCP 工具时无需额外传递 space_id。仅支持长期 API Key，Web 调试临时票据（nczweb_）不可用于 /mcp。',
                'Uses sk- keys issued in /admin/api-keys. Bound workspaces and scopes apply automatically. Temporary nczweb_ tokens are rejected.',
              )}
            </div>
          </div>

          <div className="flex flex-col gap-[6px]">
            <div className="text-[13px] font-medium coz-fg-plus">
              {tr('临时填入密钥预览配置', 'Preview with an API Key')}
            </div>
            <Input
              mode="password"
              value={previewKey}
              onChange={setPreviewKey}
              placeholder={tr(
                '粘贴 sk- 密钥后下方片段即时替换（仅本地浏览器内存拼接，不上传保存）',
                'Paste sk- key to substitute below (local memory only, never uploaded)',
              )}
            />
          </div>

          <div>
            <Tabs activeKey={activeTab} onChange={setActiveTab}>
              <TabPane tab="Cursor / Claude Desktop / Windsurf" itemKey="json">
                <SnippetPane
                  label="mcpServers JSON"
                  text={buildMcpClientConfigJson(endpointUrl, previewKey)}
                />
              </TabPane>
              <TabPane tab="Claude Code（CLI）" itemKey="claude">
                <SnippetPane
                  label={tr('终端命令', 'CLI command')}
                  text={buildClaudeCodeCommand(endpointUrl, previewKey)}
                />
              </TabPane>
              <TabPane tab={tr('cURL 全链路验证', 'cURL Verification')} itemKey="curl">
                <SnippetPane
                  label={tr('覆盖 Nginx + sk- 鉴权 + 协议分发', 'Tests Nginx + sk- auth + dispatcher')}
                  text={buildCurlVerifyCommand(endpointUrl, previewKey)}
                />
              </TabPane>
            </Tabs>
          </div>

          <div className="text-[12px] leading-[18px] coz-fg-secondary">
            {tr(
              '超时提示：服务端反向代理超时为 600s，但部分 MCP 客户端默认单次调用超时较短（如 60s）。调用耗时较长的 run_workflow / chat_with_workflow 时建议按客户端说明调大超时（例如 Claude Code 可设置环境变量 MCP_TIMEOUT）。',
              'Timeout note: server proxy timeout is 600s, while some MCP clients time out after ~60s by default. Increase client timeout (e.g. Claude Code MCP_TIMEOUT) for long-running run_workflow / chat_with_workflow calls.',
            )}
          </div>
        </div>
      </AdminFormSection>

      {/* Block 3: Read-only tools table */}
      <AdminFormSection
        title={tr('内置工具清单（只读）', 'Built-in Tools (Read-only)')}
        description={tr(
          '工具列表按 API Key 的 Scope 动态裁剪返回；此处展示全部内置工具及其所需权限。',
          'tools/list filters by API key scopes; all built-in tools are listed below.',
        )}
      >
        <Table
          tableProps={{
            loading,
            dataSource: status?.tools || [],
            rowKey: 'name',
            pagination: false,
            columns,
          }}
        />
      </AdminFormSection>

      <Modal
        title={schemaTool ? `${schemaTool.name} — inputSchema` : 'inputSchema'}
        visible={Boolean(schemaTool)}
        onCancel={() => setSchemaTool(null)}
        onOk={() => setSchemaTool(null)}
        okText={tr('关闭', 'Close')}
        cancelButtonProps={{ style: { display: 'none' } }}
        okButtonColor="brand"
        width={680}
      >
        <pre className="m-0 max-h-[60vh] overflow-auto text-[12px] leading-[20px] font-mono rounded-[8px] bg-[#F7F8FA] dark:bg-white/5 p-[12px] coz-fg-primary">
          {schemaTool ? JSON.stringify(schemaTool.input_schema, null, 2) : ''}
        </pre>
      </Modal>
    </AdminPageShell>
  );
};
