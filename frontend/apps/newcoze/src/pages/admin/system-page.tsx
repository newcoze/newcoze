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
import {
  AdminField,
  AdminFieldGrid,
  AdminFormActions,
  AdminFormSection,
  AdminPageShell,
} from './admin-form-ui';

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
    <AdminPageShell
      title="系统与安全"
      description="管理站点域名、文档链接、默认语言、会话有效期与出网 SSRF 白名单策略。数据库 / Redis / 监听端口 / 加密主密钥等基础设施配置仍由环境变量管理。"
    >
      <AdminFormSection
        title="基础设置"
        description="影响全站访问地址、文档入口与默认语言。"
      >
        <AdminFieldGrid>
          <AdminField label="Server Host">
            <Input
              className="w-full"
              value={settings.server_host}
              onChange={v =>
                setSettings(s => (s ? { ...s, server_host: v } : s))
              }
              placeholder="https://newcoze.example.com"
            />
          </AdminField>
          <AdminField label="左下角「文档」链接地址">
            <Input
              className="w-full"
              value={settings.docs_url}
              onChange={v =>
                setSettings(s => (s ? { ...s, docs_url: v } : s))
              }
              placeholder="https://docs.example.com（留空则隐藏按钮）"
            />
          </AdminField>
          <AdminField label="系统默认语言">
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
          </AdminField>
          <AdminField label="登录会话有效期（天）">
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
          </AdminField>
        </AdminFieldGrid>
      </AdminFormSection>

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
              onChange={v =>
                setSettings(s =>
                  s ? { ...s, ssrf_allow_private_network: v } : s,
                )
              }
            />
          </AdminField>
          <AdminField label="允许的主机白名单（逗号分隔）">
            <Input
              className="w-full"
              value={settings.ssrf_allow_hosts}
              onChange={v =>
                setSettings(s => (s ? { ...s, ssrf_allow_hosts: v } : s))
              }
              placeholder="internal.svc,api.local"
            />
          </AdminField>
          <AdminField label="允许的 CIDR 白名单（逗号分隔）">
            <Input
              className="w-full"
              value={settings.ssrf_allow_cidrs}
              onChange={v =>
                setSettings(s => (s ? { ...s, ssrf_allow_cidrs: v } : s))
              }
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
              onChange={v =>
                setSettings(s =>
                  s ? { ...s, ext_db_allow_private_network: v } : s,
                )
              }
            />
          </AdminField>
          <AdminField label="允许的数据库主机（逗号或换行分隔）">
            <Input
              className="w-full"
              value={settings.ext_db_allow_hosts}
              onChange={v =>
                setSettings(s => (s ? { ...s, ext_db_allow_hosts: v } : s))
              }
              placeholder="db.internal,*.pg.local"
            />
          </AdminField>
          <AdminField label="允许的数据库 CIDR（逗号或换行分隔）">
            <Input
              className="w-full"
              value={settings.ext_db_allow_cidrs}
              onChange={v =>
                setSettings(s => (s ? { ...s, ext_db_allow_cidrs: v } : s))
              }
              placeholder="10.10.0.0/16,192.168.1.10/32"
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
          保存系统设置
        </Button>
      </AdminFormActions>
    </AdminPageShell>
  );
};
