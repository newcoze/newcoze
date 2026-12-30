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

/* eslint-disable @newcoze-arch/max-line-per-function -- admin form page */
import { useEffect, useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import {
  Button,
  Input,
  InputNumber,
  Switch,
  Tag,
  TextArea,
  Toast,
} from '@coze-arch/coze-design';

import { adminFetch } from './api';
import { isValidHttpUrl, splitListEntries } from './validators';
import {
  AdminField,
  AdminFieldGrid,
  AdminFormActions,
  AdminFormSection,
  AdminPageShell,
} from './admin-form-ui';

interface SandboxConfigResponse {
  endpoints?: string;
  has_auth_token?: boolean;
  auth_token_masked?: string;
  callback_base_url?: string;
  timeout_seconds?: number;
  memory_limit_mb?: number;
  max_output_kb?: number;
  allow_net?: boolean;
}

interface SandboxHealthInfo {
  status: string;
  isolation_mode: string;
  bwrap_available: boolean;
  python_available: boolean;
  node_available: boolean;
  active_runs: number;
  max_concurrency: number;
  cache_blobs: number;
  cache_bytes: number;
}

interface EndpointHealthResult {
  endpoint: string;
  healthy: boolean;
  error?: string;
  info?: SandboxHealthInfo;
}

interface SandboxTestResponse {
  healthy_count: number;
  total_count: number;
  endpoints: EndpointHealthResult[];
}

const formatBytes = (bytes: number) => {
  if (bytes < 1024) {
    return `${bytes} B`;
  }
  if (bytes < 1024 * 1024) {
    return `${(bytes / 1024).toFixed(1)} KB`;
  }
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
};

export const AdminSandboxPage = () => {
  const [endpoints, setEndpoints] = useState('http://newcoze-sandbox:9000');
  const [authToken, setAuthToken] = useState('');
  const [hasAuthToken, setHasAuthToken] = useState(false);
  const [callbackBaseUrl, setCallbackBaseUrl] = useState(
    'http://newcoze-server:8888',
  );
  const [timeoutSec, setTimeoutSec] = useState<number>(30);
  const [memMB, setMemMB] = useState<number>(256);
  const [maxOutputKB, setMaxOutputKB] = useState<number>(64);
  const [allowNet, setAllowNet] = useState<boolean>(false);

  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [healthResults, setHealthResults] = useState<EndpointHealthResult[]>(
    [],
  );

  useEffect(() => {
    adminFetch<SandboxConfigResponse>('/api/admin/config/sandbox')
      .then(cfg => {
        if (cfg.endpoints) {
          setEndpoints(cfg.endpoints);
        }
        setHasAuthToken(Boolean(cfg.has_auth_token));
        if (cfg.callback_base_url) {
          setCallbackBaseUrl(cfg.callback_base_url);
        }
        setTimeoutSec(cfg.timeout_seconds ?? 30);
        setMemMB(cfg.memory_limit_mb ?? 256);
        setMaxOutputKB(cfg.max_output_kb ?? 64);
        setAllowNet(Boolean(cfg.allow_net));
      })
      .catch(e => Toast.error((e as Error).message));
  }, []);

  const buildPayload = () => {
    const payload: Record<string, unknown> = {
      endpoints: endpoints.trim(),
      callback_base_url: callbackBaseUrl.trim(),
      timeout_seconds: timeoutSec,
      memory_limit_mb: memMB,
      max_output_kb: maxOutputKB,
      allow_net: allowNet,
    };
    if (authToken.trim() !== '') {
      payload.auth_token = authToken.trim();
    }
    return payload;
  };

  const validateSandboxForm = (): string | null => {
    const eps = splitListEntries(endpoints);
    if (eps.length === 0) {
      return tr(
        '请至少填写一个代码沙箱节点地址',
        'Please enter at least one sandbox node URL',
      );
    }
    for (const ep of eps) {
      if (!isValidHttpUrl(ep)) {
        return tr(
          `无效的沙箱节点地址：${ep}（需以 http:// 或 https:// 开头）`,
          `Invalid sandbox endpoint URL: ${ep} (must start with http:// or https://)`,
        );
      }
    }
    if (callbackBaseUrl.trim() && !isValidHttpUrl(callbackBaseUrl)) {
      return tr(
        '回调基础地址格式不正确，需以 http:// 或 https:// 开头',
        'Callback base URL must be a valid http:// or https:// URL',
      );
    }
    return null;
  };

  const handleTest = async () => {
    const validationErr = validateSandboxForm();
    if (validationErr) {
      Toast.warning(validationErr);
      return;
    }
    setTesting(true);
    try {
      const res = await adminFetch<SandboxTestResponse>(
        '/api/admin/config/sandbox/test',
        {
          method: 'POST',
          body: JSON.stringify(buildPayload()),
        },
      );
      setHealthResults(res.endpoints ?? []);
      if (res.healthy_count === res.total_count && res.total_count > 0) {
        Toast.success(
          tr(
            `全部 ${res.total_count} 个沙箱节点健康可用`,
            `All ${res.total_count} sandbox nodes are healthy`,
          ),
        );
      } else {
        Toast.warning(
          tr(
            `${res.healthy_count}/${res.total_count} 个沙箱节点可用，请检查异常节点`,
            `${res.healthy_count}/${res.total_count} sandbox nodes healthy—please inspect failing nodes`,
          ),
        );
      }
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setTesting(false);
    }
  };

  const handleSave = async () => {
    const validationErr = validateSandboxForm();
    if (validationErr) {
      Toast.warning(validationErr);
      return;
    }
    setSaving(true);
    try {
      const res = await adminFetch<SandboxConfigResponse>(
        '/api/admin/config/sandbox',
        {
          method: 'POST',
          body: JSON.stringify(buildPayload()),
        },
      );
      setHasAuthToken(Boolean(res.has_auth_token));
      setAuthToken('');
      Toast.success(
        tr(
          '代码沙箱集群配置已保存并立即生效',
          'Sandbox cluster settings saved and applied',
        ),
      );
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminPageShell
      title={tr('代码沙箱', 'Code Sandbox')}
      description={tr(
        '管理独立隔离的代码执行集群（newcoze-sandbox），用于安全运行工作流中的 Python / JavaScript 代码节点与智能体技能脚本，并按只读方式挂载空间文件库，避免自定义脚本异常影响主服务。',
        'Manage the isolated code execution cluster (newcoze-sandbox) that safely runs workflow Python / JavaScript code nodes and Agent skill scripts with read-only workspace file libraries mounted—protecting the main platform service.',
      )}
    >
      <AdminFormSection
        title={tr('沙箱节点与调度', 'Sandbox Cluster & Routing')}
        description={tr(
          '可填写一个或多个沙箱节点地址（逗号或换行分隔）。同一工作空间的执行请求会优先分配到同一节点以复用已缓存的文件库资源、降低执行延迟；当节点繁忙或不可达时自动切换至其他健康节点。',
          'Enter one or more sandbox node URLs (comma or newline separated). Executions from the same workspace prefer the same node to reuse cached file-library assets and reduce latency, automatically failing over to healthy nodes when busy or unreachable.',
        )}
      >
        <AdminFieldGrid cols={1}>
          <AdminField
            label={tr('沙箱节点地址列表', 'Sandbox Node Endpoints')}
            hint={tr(
              '例如 http://newcoze-sandbox:9000；多机横向扩容时用逗号或换行填写多个节点地址',
              'e.g. http://newcoze-sandbox:9000; list multiple endpoints separated by commas or newlines to scale horizontally',
            )}
          >
            <TextArea
              autosize={{ minRows: 2, maxRows: 5 }}
              value={endpoints}
              onChange={setEndpoints}
              placeholder="http://newcoze-sandbox:9000"
            />
          </AdminField>
        </AdminFieldGrid>

        <AdminFieldGrid>
          <AdminField
            label={tr(
              '节点调用认证令牌（可选）',
              'Sandbox Auth Token (Optional)',
            )}
            hint={
              hasAuthToken
                ? tr(
                    '已配置令牌（留空保存将保留原值）',
                    'Configured (leave blank to keep current token)',
                  )
                : tr(
                    '需与沙箱服务环境变量 SANDBOX_AUTH_TOKEN 一致；跨机器部署时建议开启以防未授权调用',
                    'Must match SANDBOX_AUTH_TOKEN on sandbox containers; recommended for multi-host deployments',
                  )
            }
          >
            <Input
              mode="password"
              value={authToken}
              onChange={setAuthToken}
              placeholder={
                hasAuthToken
                  ? tr(
                      '••••••••（留空保持不变）',
                      '•••••••• (leave blank to keep)',
                    )
                  : tr('未设置', 'Not set')
              }
            />
          </AdminField>
          <AdminField
            label={tr('文件库拉取回调地址', 'Internal File Callback URL')}
            hint={tr(
              '沙箱运行脚本前按需拉取空间只读文件库时访问的主服务内网地址（如 http://newcoze-server:8888）',
              'Internal server URL used by sandbox nodes to fetch read-only file library assets before execution (e.g. http://newcoze-server:8888)',
            )}
          >
            <Input
              value={callbackBaseUrl}
              onChange={setCallbackBaseUrl}
              placeholder="http://newcoze-server:8888"
            />
          </AdminField>
        </AdminFieldGrid>

        {healthResults.length > 0 ? (
          <div className="mt-[12px] flex flex-col gap-[8px]">
            {healthResults.map(item => (
              <div
                key={item.endpoint}
                className="p-[10px] rounded-[8px] border border-solid coz-stroke-primary coz-bg-max flex items-center justify-between gap-[12px] flex-wrap"
              >
                <div className="flex items-center gap-[8px] min-w-0">
                  <Tag color={item.healthy ? 'green' : 'red'} size="small">
                    {item.healthy
                      ? tr('健康', 'Healthy')
                      : tr('异常', 'Unhealthy')}
                  </Tag>
                  <span className="font-mono text-[12px] truncate">
                    {item.endpoint}
                  </span>
                </div>
                {item.healthy && item.info ? (
                  <div className="flex items-center gap-[6px] flex-wrap text-[12px] coz-fg-secondary">
                    <Tag size="small" color="blue">
                      {tr('隔离', 'Isolation')}: {item.info.isolation_mode}
                    </Tag>
                    <Tag
                      size="small"
                      color={item.info.python_available ? 'cyan' : 'grey'}
                    >
                      Python {item.info.python_available ? '✓' : '✗'}
                    </Tag>
                    <Tag
                      size="small"
                      color={item.info.node_available ? 'cyan' : 'grey'}
                    >
                      Node.js {item.info.node_available ? '✓' : '✗'}
                    </Tag>
                    <span>
                      {tr('并发', 'Active')} {item.info.active_runs}/
                      {item.info.max_concurrency}
                    </span>
                    <span>
                      {tr(
                        `缓存 ${item.info.cache_blobs} 文件 (${formatBytes(item.info.cache_bytes)})`,
                        `Cached ${item.info.cache_blobs} files (${formatBytes(item.info.cache_bytes)})`,
                      )}
                    </span>
                  </div>
                ) : (
                  <span className="text-[12px] text-red-500">
                    {item.error || tr('连接失败', 'Connection failed')}
                  </span>
                )}
              </div>
            ))}
          </div>
        ) : null}
      </AdminFormSection>

      <AdminFormSection
        title={tr('运行配额与网络边界', 'Execution Quotas & Network Isolation')}
        description={tr(
          '控制单次代码节点或技能脚本执行的超时时间、内存上限与网络访问边界，保障线上并发稳定。',
          'Bound per-execution runtime, memory, output size, and network access for code nodes and skill scripts to keep live workloads predictable.',
        )}
        divided={false}
      >
        <AdminFieldGrid>
          <AdminField
            label={tr('单次执行超时（秒）', 'Execution Timeout (sec)')}
            hint={tr(
              '单次脚本允许运行的最长时间（1–300 秒），超时后立即终止该次调用',
              'Maximum duration per script run (1–300 sec); timed-out runs are terminated immediately',
            )}
          >
            <InputNumber
              className="w-full"
              min={1}
              max={300}
              value={timeoutSec}
              onChange={v => setTimeoutSec(Number(v) || 30)}
            />
          </AdminField>
          <AdminField
            label={tr('单次内存上限（MB）', 'Memory Limit (MB)')}
            hint={tr(
              '单次脚本运行可使用的最大内存（64–4096 MB），防止大文件处理耗尽节点资源',
              'Maximum memory per script execution (64–4096 MB) to prevent runaway tasks from exhausting node memory',
            )}
          >
            <InputNumber
              className="w-full"
              min={64}
              max={4096}
              value={memMB}
              onChange={v => setMemMB(Number(v) || 256)}
            />
          </AdminField>
          <AdminField
            label={tr('返回输出大小上限（KB）', 'Max Output Size (KB)')}
            hint={tr(
              '单次执行可返回给后续节点的标准输出与日志上限（16–4096 KB），超出部分自动截断',
              'Maximum stdout/stderr size returned to downstream workflow nodes (16–4096 KB); excess output is truncated',
            )}
          >
            <InputNumber
              className="w-full"
              min={16}
              max={4096}
              value={maxOutputKB}
              onChange={v => setMaxOutputKB(Number(v) || 64)}
            />
          </AdminField>
          <AdminField
            label={tr(
              '允许沙箱脚本访问网络',
              'Allow Outbound Network in Scripts',
            )}
            hint={tr(
              '默认关闭。关闭后脚本仅能处理传入参数与只读文件库，无法连接内网数据库或请求外部接口；生产环境建议保持关闭（外部调用请改用 HTTP 节点或 MCP 工具）。',
              'Disabled by default. When off, scripts can only process input parameters and mounted read-only files and cannot reach internal databases or external APIs—recommended for production (use HTTP nodes or MCP tools for external requests).',
            )}
          >
            <div className="pt-[6px]">
              <Switch checked={allowNet} onChange={setAllowNet} />
            </div>
          </AdminField>
        </AdminFieldGrid>
      </AdminFormSection>

      <AdminFormActions>
        <Button color="primary" loading={testing} onClick={handleTest}>
          {tr('检测节点连通性', 'Check Node Health')}
        </Button>
        <Button
          color="hgltplus"
          className="nc-btn-primary"
          loading={saving}
          onClick={handleSave}
        >
          {tr('保存配置', 'Save Settings')}
        </Button>
      </AdminFormActions>
    </AdminPageShell>
  );
};
