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
    title="基础设置"
    description="影响全站访问地址、文档入口与默认语言。"
    divided={false}
  >
    <AdminFieldGrid>
      <AdminField
        label="Server Host"
        hint="影响平台对外生成的回调地址、静态文件链接及分享链接的站点域名"
      >
        <Input
          className="w-full"
          value={settings.server_host}
          onChange={v => updateSettings({ server_host: v })}
          placeholder="https://newcoze.example.com"
        />
      </AdminField>
      <AdminField
        label="左下角「文档」链接地址"
        hint="控制左侧导航栏左下角「文档」入口的跳转地址，留空则隐藏该入口"
      >
        <Input
          className="w-full"
          value={settings.docs_url}
          onChange={v => updateSettings({ docs_url: v })}
          placeholder="https://docs.example.com（留空则隐藏按钮）"
        />
      </AdminField>
      <AdminField
        label="系统默认语言"
        hint="决定新用户首次访问及未单独配置个人语言时的界面默认展示语言"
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
      Toast.success('系统配置已保存并热重载');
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
      title="系统设置"
      description="配置站点访问地址、文档入口与系统默认语言。"
    >
      <BasicSettingsSection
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
