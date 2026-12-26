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

import { useCommonConfigStore } from '@newcoze-foundation/global-store';
import {
  Button,
  Input,
  InputNumber,
  Select,
  Switch,
  Toast,
} from '@coze-arch/coze-design';

import { adminFetch, type SystemSettings } from './api';
import {
  AdminField,
  AdminFieldGrid,
  AdminFormActions,
  AdminFormSection,
  AdminPageShell,
} from './admin-form-ui';

interface SystemSectionProps {
  settings: SystemSettings;
  updateSettings: (patch: Partial<SystemSettings>) => void;
}

const BasicSettingsSection = ({
  settings,
  updateSettings,
}: SystemSectionProps) => (
  <AdminFormSection
    title="基础设置"
    description="影响全站访问地址、文档入口与默认语言。"
  >
    <AdminFieldGrid>
      <AdminField label="Server Host">
        <Input
          className="w-full"
          value={settings.server_host}
          onChange={v => updateSettings({ server_host: v })}
          placeholder="https://newcoze.example.com"
        />
      </AdminField>
      <AdminField label="左下角「文档」链接地址">
        <Input
          className="w-full"
          value={settings.docs_url}
          onChange={v => updateSettings({ docs_url: v })}
          placeholder="https://docs.example.com（留空则隐藏按钮）"
        />
      </AdminField>
      <AdminField label="系统默认语言">
        <Select
          className="w-full"
          value={settings.default_locale}
          onChange={v => updateSettings({ default_locale: String(v) })}
          optionList={[
            { label: '中文 (zh-CN)', value: 'zh-CN' },
            { label: 'English (en-US)', value: 'en-US' },
          ]}
        />
      </AdminField>
      <AdminField label="登录会话有效期（天）">
        <InputNumber
          className="w-full"
          min={1}
          max={90}
          value={settings.session_ttl_days}
          onChange={v => updateSettings({ session_ttl_days: Number(v) || 7 })}
        />
      </AdminField>
      <AdminField
        label="Cookie SameSite"
        hint="设为 none 时浏览器要求同时启用 Secure（HTTPS）"
      >
        <Select
          className="w-full"
          value={settings.cookie_samesite || 'lax'}
          onChange={v =>
            updateSettings({
              cookie_samesite: String(v) as SystemSettings['cookie_samesite'],
            })
          }
          optionList={[
            { label: 'Lax（推荐）', value: 'lax' },
            { label: 'Strict（严格）', value: 'strict' },
            { label: 'None（跨站，需 HTTPS）', value: 'none' },
          ]}
        />
      </AdminField>
      <AdminField
        label="Cookie Secure"
        hint="auto 将根据 USE_SSL 与 X-Forwarded-Proto 自动判定"
      >
        <Select
          className="w-full"
          value={settings.cookie_secure || 'auto'}
          onChange={v =>
            updateSettings({
              cookie_secure: String(v) as SystemSettings['cookie_secure'],
            })
          }
          optionList={[
            { label: '自动 (auto)', value: 'auto' },
            { label: '始终开启 (true)', value: 'true' },
            { label: '始终关闭 (false)', value: 'false' },
          ]}
        />
      </AdminField>
      <AdminField
        label="CORS 允许的来源"
        hint="逗号或换行分隔完整 http(s) 域名（留空则允许所有来源）"
      >
        <Input
          className="w-full"
          value={settings.cors_allow_origins || ''}
          onChange={v => updateSettings({ cors_allow_origins: v })}
          placeholder="https://app.example.com,https://admin.example.com"
        />
      </AdminField>
    </AdminFieldGrid>
  </AdminFormSection>
);

const NetworkPolicySections = ({
  settings,
  updateSettings,
}: SystemSectionProps) => (
  <>
    <AdminFormSection
      title="出网 SSRF 安全策略"
      description="限制工作流 HTTP 请求、插件等能力访问内网与特殊地址。"
    >
      <AdminFieldGrid>
        <AdminField
          label="允许访问内网地址"
          hint="云元数据 169.254.169.254 始终拦截"
        >
          <Switch
            checked={settings.ssrf_allow_private_network}
            onChange={v => updateSettings({ ssrf_allow_private_network: v })}
          />
        </AdminField>
        <AdminField label="允许的主机白名单（逗号分隔）">
          <Input
            className="w-full"
            value={settings.ssrf_allow_hosts}
            onChange={v => updateSettings({ ssrf_allow_hosts: v })}
            placeholder="internal.svc,api.local"
          />
        </AdminField>
        <AdminField label="允许的 CIDR 白名单（逗号分隔）">
          <Input
            className="w-full"
            value={settings.ssrf_allow_cidrs}
            onChange={v => updateSettings({ ssrf_allow_cidrs: v })}
            placeholder="10.0.0.0/8,172.16.0.0/12"
          />
        </AdminField>
      </AdminFieldGrid>
    </AdminFormSection>

    <AdminFormSection
      title="外部数据库连接内网白名单"
      description="独立于 HTTP/插件 SSRF 策略，专门控制外部关系型数据库（PostgreSQL / MySQL / SQL Server / Oracle）连接是否允许访问内网地址。"
      divided={false}
    >
      <AdminFieldGrid>
        <AdminField
          label="允许连接内网数据库"
          hint="云元数据地址（如 169.254.169.254）无条件拦截，不可通过白名单放行"
        >
          <Switch
            checked={settings.ext_db_allow_private_network}
            onChange={v => updateSettings({ ext_db_allow_private_network: v })}
          />
        </AdminField>
        <AdminField label="允许的数据库主机（逗号或换行分隔）">
          <Input
            className="w-full"
            value={settings.ext_db_allow_hosts}
            onChange={v => updateSettings({ ext_db_allow_hosts: v })}
            placeholder="db.internal,*.pg.local"
          />
        </AdminField>
        <AdminField label="允许的数据库 CIDR（逗号或换行分隔）">
          <Input
            className="w-full"
            value={settings.ext_db_allow_cidrs}
            onChange={v => updateSettings({ ext_db_allow_cidrs: v })}
            placeholder="10.10.0.0/16,192.168.1.10/32"
          />
        </AdminField>
      </AdminFieldGrid>
    </AdminFormSection>
  </>
);

export const AdminSystemPage = () => {
  const [settings, setSettings] = useState<SystemSettings | null>(null);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    adminFetch<SystemSettings>('/api/admin/config/system')
      .then(setSettings)
      .catch(e => Toast.error((e as Error).message));
  }, []);

  const updateSettings = (patch: Partial<SystemSettings>) => {
    setSettings(s => (s ? { ...s, ...patch } : s));
  };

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
    <AdminPageShell
      title="系统与安全"
      description="管理站点域名、文档链接、默认语言、会话 Cookie、CORS 白名单与出网 SSRF 策略。数据库 / Redis / 监听端口 / 加密主密钥等基础设施配置仍由环境变量管理。"
    >
      <BasicSettingsSection
        settings={settings}
        updateSettings={updateSettings}
      />
      <NetworkPolicySections
        settings={settings}
        updateSettings={updateSettings}
      />

      <AdminFormActions>
        <Button
          color="hgltplus"
          className="!bg-[#2B5CFF]"
          loading={saving}
          onClick={handleSave}
        >
          保存系统设置
        </Button>
      </AdminFormActions>
    </AdminPageShell>
  );
};
