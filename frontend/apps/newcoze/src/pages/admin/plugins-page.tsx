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
  Banner,
  Button,
  Input,
  Switch,
  Toast,
} from '@coze-arch/coze-design';

import { adminFetch, type SystemSettings } from './api';

export const AdminPluginsConfigPage = () => {
  const [settings, setSettings] = useState<SystemSettings | null>(null);
  const [token, setToken] = useState('');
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
        body: JSON.stringify({
          ...settings,
          ...(token ? { saas_plugin_api_token: token } : {}),
        }),
      });
      setToken('');
      Toast.success('插件市场配置已保存');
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
        <h2 className="text-[20px] font-semibold m-0">插件市场配置</h2>
        <p className="text-[13px] coz-fg-secondary mt-[4px] mb-0">
          可选对接外部 SaaS 插件商店。未启用时「探索 → 插件市场」保持空态，不会泄露任何空间的私有插件。
        </p>
      </div>
      <Banner
        type="info"
        description="API Token 使用主密钥加密存储，保存后留空保留原值。"
      />
      <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[20px] flex flex-col gap-[14px] max-w-[640px]">
        <div className="flex items-center gap-[10px]">
          <Switch
            checked={settings.saas_plugin_enabled}
            onChange={v =>
              setSettings(s => (s ? { ...s, saas_plugin_enabled: v } : s))
            }
          />
          <span className="text-[13px] font-medium">启用外部插件市场</span>
        </div>
        <div>
          <div className="text-[13px] mb-[4px]">API Base URL</div>
          <Input
            value={settings.saas_plugin_api_base_url}
            onChange={v =>
              setSettings(s =>
                s ? { ...s, saas_plugin_api_base_url: v } : s,
              )
            }
            placeholder="https://api.example.com"
          />
        </div>
        <div>
          <div className="text-[13px] mb-[4px]">
            API Token
            {settings.has_saas_plugin_token ? '（已配置，留空保留）' : ''}
          </div>
          <Input mode="password" value={token} onChange={setToken} />
        </div>
        <div>
          <Button
            color="hgltplus"
            className="!bg-[#2B5CFF]"
            loading={saving}
            onClick={handleSave}
          >
            保存配置
          </Button>
        </div>
      </div>
    </div>
  );
};
