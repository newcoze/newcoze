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

  const handleTest = async () => {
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
        Toast.success(`全部 ${res.total_count} 个沙箱节点健康可用`);
      } else {
        Toast.warning(
          `${res.healthy_count}/${res.total_count} 个沙箱节点可用，请检查异常节点`,
        );
      }
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setTesting(false);
    }
  };

  const handleSave = async () => {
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
      Toast.success('独立沙箱集群配置已保存并热重载');
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminPageShell
      title="代码沙箱"
      description="配置独立的沙箱服务集群（newcoze-sandbox），用于执行工作流的 Python / JavaScript 代码节点与 Agent Skill 脚本，并挂载只读文件库。代码不在主服务进程内执行。"
    >
      <AdminFormSection
        title="独立沙箱集群"
        description="可配置一个或多个沙箱节点，用逗号或换行分隔。请求按工作空间 ID 做一致性哈希路由到固定节点，以提高只读文件缓存命中率；节点繁忙或不可用时自动切换到其他节点。"
      >
        <AdminFieldGrid cols={1}>
          <AdminField
            label="沙箱节点地址列表"
            hint="例如 http://newcoze-sandbox:9000；多机扩容时用逗号或换行填写多个节点地址"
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
            label="沙箱认证令牌（可选）"
            hint={
              hasAuthToken
                ? '已配置令牌（留空保存将保留原值）'
                : '需与沙箱容器的环境变量 SANDBOX_AUTH_TOKEN 保持一致；多节点部署时建议配置'
            }
          >
            <Input
              mode="password"
              value={authToken}
              onChange={setAuthToken}
              placeholder={hasAuthToken ? '••••••••（留空保持不变）' : '未设置'}
            />
          </AdminField>
          <AdminField
            label="内部只读文件回调地址"
            hint="沙箱节点拉取签名只读文件库对象时访问的主服务内网地址（如 http://newcoze-server:8888）"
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
                    {item.healthy ? '健康' : '异常'}
                  </Tag>
                  <span className="font-mono text-[12px] truncate">
                    {item.endpoint}
                  </span>
                </div>
                {item.healthy && item.info ? (
                  <div className="flex items-center gap-[6px] flex-wrap text-[12px] coz-fg-secondary">
                    <Tag size="small" color="blue">
                      隔离: {item.info.isolation_mode}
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
                      并发 {item.info.active_runs}/{item.info.max_concurrency}
                    </span>
                    <span>
                      缓存 {item.info.cache_blobs} 文件 (
                      {formatBytes(item.info.cache_bytes)})
                    </span>
                  </div>
                ) : (
                  <span className="text-[12px] text-red-500">
                    {item.error || '连接失败'}
                  </span>
                )}
              </div>
            ))}
          </div>
        ) : null}
      </AdminFormSection>

      <AdminFormSection
        title="资源与网络隔离"
        description="限制单次代码/脚本执行的时长、内存、输出大小与网络出站权限。"
        divided={false}
      >
        <AdminFieldGrid>
          <AdminField
            label="执行超时（秒）"
            hint="单次运行最大耗时（1–300 秒），超时将立即终止整个进程组"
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
            label="内存上限（MB）"
            hint="单次运行可占用的最大内存（64–4096 MB），超限将被强制回收"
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
            label="输出截断上限（KB）"
            hint="单次执行的 stdout / stderr 最大采集大小（16–4096 KB）"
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
            label="允许沙箱内脚本访问网络"
            hint="默认关闭。关闭时沙箱在独立网络命名空间中运行，无法访问内网数据库与外部网络。"
          >
            <div className="pt-[6px]">
              <Switch checked={allowNet} onChange={setAllowNet} />
            </div>
          </AdminField>
        </AdminFieldGrid>
      </AdminFormSection>

      <AdminFormActions>
        <Button loading={testing} onClick={handleTest}>
          检测节点连通性
        </Button>
        <Button
          color="hgltplus"
          className="!bg-[#2B5CFF]"
          loading={saving}
          onClick={handleSave}
        >
          保存配置
        </Button>
      </AdminFormActions>
    </AdminPageShell>
  );
};
