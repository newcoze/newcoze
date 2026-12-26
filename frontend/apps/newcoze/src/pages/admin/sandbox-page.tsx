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

import { useEffect, useState } from 'react';

import { Button, InputNumber, Select, Toast } from '@coze-arch/coze-design';

import { adminFetch } from './api';
import {
  AdminField,
  AdminFieldGrid,
  AdminFormActions,
  AdminFormSection,
  AdminPageShell,
} from './admin-form-ui';

interface SandboxBasicConfiguration {
  code_runner_type?: number;
  sandbox_config?: {
    timeout_seconds?: number;
    memory_limit_mb?: number;
    [key: string]: unknown;
  };
  [key: string]: unknown;
}

interface BasicConfigResponse {
  configuration?: SandboxBasicConfiguration;
}

export const AdminSandboxPage = () => {
  const [rawCfg, setRawCfg] = useState<SandboxBasicConfiguration>({});
  const [runnerType, setRunnerType] = useState<number>(1);
  const [timeoutSec, setTimeoutSec] = useState<number>(30);
  const [memMB, setMemMB] = useState<number>(128);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    adminFetch<BasicConfigResponse>('/api/admin/config/basic/get')
      .then(data => {
        const cfg = data.configuration || {};
        setRawCfg(cfg);
        setRunnerType(cfg.code_runner_type ?? 1);
        setTimeoutSec(cfg.sandbox_config?.timeout_seconds ?? 30);
        setMemMB(cfg.sandbox_config?.memory_limit_mb ?? 128);
      })
      .catch(e => Toast.error((e as Error).message));
  }, []);

  const handleSave = async () => {
    setSaving(true);
    try {
      const next = {
        ...rawCfg,
        code_runner_type: runnerType,
        sandbox_config: {
          ...(rawCfg.sandbox_config || {}),
          timeout_seconds: timeoutSec,
          memory_limit_mb: memMB,
        },
      };
      await adminFetch('/api/admin/config/basic/save', {
        method: 'POST',
        body: JSON.stringify({ configuration: next }),
      });
      Toast.success('代码沙箱配置已保存并热重载');
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminPageShell
      title="代码沙箱"
      description="配置工作流代码节点的运行引擎及单次执行的超时与内存限制。"
    >
      <AdminFormSection
        title="执行引擎"
        description="决定代码节点中的脚本在何种隔离环境中运行。"
      >
        <AdminFieldGrid>
          <AdminField
            label="运行模式"
            hint="决定工作流代码节点脚本在本地进程还是 Deno 隔离沙箱中执行"
          >
            <Select
              value={runnerType}
              onChange={v => setRunnerType(Number(v))}
              optionList={[
                { label: '本地进程 (Local)', value: 0 },
                { label: 'Deno 沙箱 (推荐)', value: 1 },
              ]}
              className="w-full"
            />
          </AdminField>
        </AdminFieldGrid>
      </AdminFormSection>

      <AdminFormSection
        title="资源限制"
        description="限制单次代码执行的时长与内存占用，防止异常脚本拖垮服务。"
        divided={false}
      >
        <AdminFieldGrid>
          <AdminField
            label="执行超时（秒）"
            hint="工作流代码节点单次运行的最大耗时，超时将自动终止并报错"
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
            hint="工作流代码节点单次运行可占用的最大内存，防止异常脚本影响服务稳定"
          >
            <InputNumber
              className="w-full"
              min={32}
              max={4096}
              value={memMB}
              onChange={v => setMemMB(Number(v) || 128)}
            />
          </AdminField>
        </AdminFieldGrid>
      </AdminFormSection>

      <AdminFormActions>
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
