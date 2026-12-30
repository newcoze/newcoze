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
import { tr } from '@newcoze-arch/i18n';
import { Button, Input, Select, Toast } from '@coze-arch/coze-design';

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
    title={tr('站点与界面设置', 'Site & UI Defaults')}
    description={tr(
      '控制对外链接拼装域名、控制台帮助文档入口及新成员默认界面语言。',
      'Controls the base URL used in external links, the sidebar documentation link, and the default UI language for new console members.',
    )}
    divided={false}
  >
    <AdminFieldGrid>
      <AdminField
        label={tr(
          '站点外部访问地址 (Server Host)',
          'Public Server URL (Server Host)',
        )}
        hint={tr(
          '平台对外可访问的完整站点地址（含协议）。用于拼装 SDK 响应中返回的文件下载链接、排障调试链接（debug_url）及回调地址。',
          'Publicly reachable base URL of this platform (including scheme). Used to build file download URLs, troubleshooting links (debug_url) returned in SDK responses, and callback URLs.',
        )}
      >
        <Input
          className="w-full"
          value={settings.server_host}
          onChange={v => updateSettings({ server_host: v })}
          placeholder="https://newcoze.example.com"
        />
      </AdminField>
      <AdminField
        label={tr('导航栏「文档」链接地址', 'Sidebar Documentation URL')}
        hint={tr(
          '点击左侧主导航栏左下角「文档」图标时打开的团队接入指南或帮助站点地址；留空则恢复默认文档地址',
          'URL opened from the "Docs" shortcut in the bottom-left sidebar (such as your internal SDK onboarding guide); leave blank to restore the default docs URL',
        )}
      >
        <Input
          className="w-full"
          value={settings.docs_url}
          onChange={v => updateSettings({ docs_url: v })}
          placeholder={tr(
            'https://docs.example.com（留空则使用默认文档地址）',
            'https://docs.example.com (leave blank for default docs URL)',
          )}
        />
      </AdminField>
      <AdminField
        label={tr('系统默认界面语言', 'Default UI Language')}
        hint={tr(
          '新成员首次登录且未在个人资料中单独切换语言时的默认控制台语言',
          'Default console language for new users before they set a personal language preference',
        )}
      >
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
    </AdminFieldGrid>
  </AdminFormSection>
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
      Toast.success(
        tr('系统设置已保存并立即生效', 'System settings saved and applied'),
      );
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
      title={tr('系统设置', 'System Settings')}
      description={tr(
        '配置平台对外访问域名、导航栏帮助文档入口及新成员默认界面语言。',
        'Configure the public platform URL, sidebar documentation entry, and default UI language for console members.',
      )}
    >
      <BasicSettingsSection
        settings={settings}
        updateSettings={updateSettings}
      />

      <AdminFormActions>
        <Button
          color="hgltplus"
          className="nc-btn-primary"
          loading={saving}
          onClick={handleSave}
        >
          {tr('保存系统设置', 'Save System Settings')}
        </Button>
      </AdminFormActions>
    </AdminPageShell>
  );
};
