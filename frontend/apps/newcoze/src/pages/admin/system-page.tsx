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

import {
  Button,
  Input,
  InputNumber,
  Select,
  Switch,
  Toast,
} from '@coze-arch/coze-design';
import { useCommonConfigStore } from '@newcoze-foundation/global-store';

import { adminFetch, type SystemSettings } from './api';

export const AdminSystemPage = () => {
  const [settings, setSettings] = useState<SystemSettings | null>(null);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    adminFetch<SystemSettings>('/api/admin/config/system')
      .then(setSettings)
      .catch(e => Toast.error((e as Error).message));
  }, []);

  const handleSave = async () => {
    if (!settings) {
      return;
    }
    setSaving(true);
    try {
      await adminFetch('/api/admin/config/system', {
        method: 'POST',
        body: JSON.stringify(settings),
      });
      const store = useCommonConfigStore.getState();
      store.updateCommonConfigs({
        ...store.commonConfigs,
        docsUrl: settings.docs_url,
        defaultLocale: settings.default_locale,
      });
      Toast.success('系统与安全配置已保存并热重载');
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  if (!settings) {
    return null;
  }

  return (
    <div className="flex flex-col gap-[16px]">
      <div>
        <h2 className="text-[20px] font-semibold m-0">系统与安全</h2>
        <p className="text-[13px] coz-fg-secondary mt-[4px] mb-0">
          管理站点域名、文档链接、默认语言、会话有效期与出网 SSRF 白名单策略。数据库 / Redis / 监听端口 / 加密主密钥等基础设施配置仍由环境变量管理。
        </p>
      </div>
      <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[20px] flex flex-col gap-[14px] max-w-[680px]">
        <div>
          <div className="text-[13px] mb-[4px]">Server Host</div>
          <Input
            className="w-full"
            value={settings.server_host}
            onChange={v =>
              setSettings(s => (s ? { ...s, server_host: v } : s))
            }
            placeholder="https://newcoze.example.com"
          />
        </div>
        <div>
          <div className="text-[13px] mb-[4px]">左下角「文档」链接地址</div>
          <Input
            className="w-full"
            value={settings.docs_url}
            onChange={v => setSettings(s => (s ? { ...s, docs_url: v } : s))}
            placeholder="https://docs.example.com（留空则隐藏按钮）"
          />
        </div>
        <div className="flex gap-[16px]">
          <div className="flex-1 min-w-0">
            <div className="text-[13px] mb-[4px]">系统默认语言</div>
            <Select
              className="w-full"
              value={settings.default_locale}
              onChange={v =>
                setSettings(s => (s ? { ...s, default_locale: String(v) } : s))
              }
              optionList={[
                { label: '中文 (zh-CN)', value: 'zh-CN' },
                { label: 'English (en-US)', value: 'en-US' },
              ]}
            />
          </div>
          <div className="flex-1 min-w-0">
            <div className="text-[13px] mb-[4px]">登录会话有效期（天）</div>
            <InputNumber
              className="w-full"
              min={1}
              max={90}
              value={settings.session_ttl_days}
              onChange={v =>
                setSettings(s =>
                  s ? { ...s, session_ttl_days: Number(v) || 7 } : s,
                )
              }
            />
          </div>
        </div>

        <div className="border-0 border-t-[1px] border-solid coz-stroke-primary pt-[14px] mt-[4px] flex flex-col gap-[12px]">
          <div className="text-[14px] font-medium">出网 SSRF 安全策略</div>
          <div className="flex items-center gap-[8px]">
            <Switch
              checked={settings.ssrf_allow_private_network}
              onChange={v =>
                setSettings(s =>
                  s ? { ...s, ssrf_allow_private_network: v } : s,
                )
              }
            />
            <span className="text-[13px]">
              允许访问内网地址（云元数据 169.254.169.254 始终拦截）
            </span>
          </div>
          <div>
            <div className="text-[13px] mb-[4px]">允许的主机白名单（逗号分隔）</div>
            <Input
              className="w-full"
              value={settings.ssrf_allow_hosts}
              onChange={v =>
                setSettings(s => (s ? { ...s, ssrf_allow_hosts: v } : s))
              }
              placeholder="internal.svc,api.local"
            />
          </div>
          <div>
            <div className="text-[13px] mb-[4px]">允许的 CIDR 白名单（逗号分隔）</div>
            <Input
              className="w-full"
              value={settings.ssrf_allow_cidrs}
              onChange={v =>
                setSettings(s => (s ? { ...s, ssrf_allow_cidrs: v } : s))
              }
              placeholder="10.0.0.0/8,172.16.0.0/12"
            />
          </div>
        </div>

        <div>
          <Button
            color="hgltplus"
            className="!bg-[#2B5CFF]"
            loading={saving}
            onClick={handleSave}
          >
            保存系统设置
          </Button>
        </div>
      </div>
    </div>
  );
};
