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

import { tr } from '@newcoze-arch/i18n';
import {
  Button,
  Input,
  InputNumber,
  Select,
  Switch,
  Toast,
} from '@coze-arch/coze-design';

import { adminFetch, type SecuritySettings } from './api';
import {
  isValidCorsOrigin,
  isValidIPOrCIDR,
  splitListEntries,
} from './validators';
import {
  AdminField,
  AdminFieldGrid,
  AdminFormActions,
  AdminFormSection,
  AdminPageShell,
} from './admin-form-ui';

const DEFAULT_SESSION_TTL_DAYS = 30;

interface SecuritySectionProps {
  settings: SecuritySettings;
  updateSettings: (patch: Partial<SecuritySettings>) => void;
}

const SessionCorsSection = ({
  settings,
  updateSettings,
}: SecuritySectionProps) => (
  <AdminFormSection
    title={tr('控制台会话与浏览器跨域', 'Console Sessions & Browser CORS')}
    description={tr(
      '管理控制台成员的登录保持时长、Cookie 传输策略，以及允许直接从浏览器前端跨域调用平台接口的域名。',
      'Manage console login session duration, cookie transport security, and web frontend origins allowed to call platform endpoints across origins.',
    )}
  >
    <AdminFieldGrid>
      <AdminField
        label={tr('控制台登录保持时长（天）', 'Login Session Duration (Days)')}
        hint={tr(
          '成员登录控制台后的免密保持天数（1–90 天），到期后需重新登录',
          'Number of days a console login session stays valid (1–90 days) before requiring re-authentication',
        )}
      >
        <InputNumber
          className="w-full"
          min={1}
          max={90}
          value={settings.session_ttl_days}
          onChange={v =>
            updateSettings({
              session_ttl_days: Number(v) || DEFAULT_SESSION_TTL_DAYS,
            })
          }
        />
      </AdminField>
      <AdminField
        label="Cookie SameSite"
        hint={tr(
          '控制跨站页面跳转或嵌入时是否携带控制台登录态；设为 None 时必须启用 HTTPS',
          'Controls whether console login cookies are sent on cross-site requests; setting None requires HTTPS',
        )}
      >
        <Select
          className="w-full"
          value={settings.cookie_samesite || 'lax'}
          onChange={v =>
            updateSettings({
              cookie_samesite: String(v) as SecuritySettings['cookie_samesite'],
            })
          }
          optionList={[
            { label: tr('Lax（推荐）', 'Lax (Recommended)'), value: 'lax' },
            { label: tr('Strict（严格同站）', 'Strict'), value: 'strict' },
            {
              label: tr(
                'None（允许跨站嵌入，需 HTTPS）',
                'None (Cross-site, requires HTTPS)',
              ),
              value: 'none',
            },
          ]}
        />
      </AdminField>
      <AdminField
        label="Cookie Secure"
        hint={tr(
          '限制登录 Cookie 仅在加密 HTTPS 连接中传输；选择「自动」时按实际访问协议与反向代理头判定',
          'Restricts login cookies to HTTPS connections; "Auto" detects HTTPS automatically from connection and reverse-proxy headers',
        )}
      >
        <Select
          className="w-full"
          value={settings.cookie_secure || 'auto'}
          onChange={v =>
            updateSettings({
              cookie_secure: String(v) as SecuritySettings['cookie_secure'],
            })
          }
          optionList={[
            { label: tr('自动识别 (auto)', 'Auto (auto)'), value: 'auto' },
            { label: tr('始终开启 (true)', 'Always On (true)'), value: 'true' },
            {
              label: tr('始终关闭 (false)', 'Always Off (false)'),
              value: 'false',
            },
          ]}
        />
      </AdminField>
      <AdminField
        label={tr(
          '允许跨域调用的前端域名 (CORS)',
          'Allowed Web Origins (CORS)',
        )}
        hint={tr(
          '允许在浏览器中直接跨域调用平台接口的前端域名（逗号或换行分隔；业务后端使用 SDK 调用不受浏览器跨域限制）。留空表示不限制来源。',
          'Browser origins permitted to make cross-origin requests to platform endpoints (comma or newline separated; backend SDK calls are not subject to browser CORS). Leave blank to allow all origins.',
        )}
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
}: SecuritySectionProps) => (
  <>
    <AdminFormSection
      title={tr(
        '流程外部请求网络边界（防内网探测）',
        'Workflow Outbound Network Boundary (SSRF Protection)',
      )}
      description={tr(
        '限制工作流 HTTP 请求节点、MCP 服务及外部知识库连接可访问的内网范围，防止编排流程意外探测或访问未授权的内部服务。',
        'Restrict which internal addresses workflow HTTP nodes, MCP servers, and external knowledge connectors can reach, preventing flows from accessing unauthorized intranet services.',
      )}
    >
      <AdminFieldGrid>
        <AdminField
          label={tr(
            '允许请求全部内网地址',
            'Allow All Private Network Addresses',
          )}
          hint={tr(
            '开启后允许 HTTP 节点与外部工具连接任意内网服务；生产环境建议关闭并改用下方白名单按需放行',
            'When enabled, HTTP nodes and external connectors can reach any private network IP. In production, keep this off and allowlist specific hosts below.',
          )}
        >
          <Switch
            checked={settings.ssrf_allow_private_network}
            onChange={v => updateSettings({ ssrf_allow_private_network: v })}
          />
        </AdminField>
        <AdminField
          label={tr('放行的内网域名白名单', 'Allowed Internal Hostnames')}
          hint={tr(
            '在关闭全量内网访问时，单独允许流程调用的内部业务接口域名（逗号分隔）',
            'Specific internal service hostnames that workflows are allowed to call when full private-network access is off (comma-separated)',
          )}
        >
          <Input
            className="w-full"
            value={settings.ssrf_allow_hosts}
            onChange={v => updateSettings({ ssrf_allow_hosts: v })}
            placeholder="internal.svc,api.local"
          />
        </AdminField>
        <AdminField
          label={tr(
            '放行的内网网段白名单 (CIDR)',
            'Allowed Internal Subnets (CIDR)',
          )}
          hint={tr(
            '在关闭全量内网访问时，单独允许流程调用的内部 IP 网段（逗号分隔）',
            'Specific internal IP subnets that workflows are allowed to call (comma-separated CIDR blocks)',
          )}
        >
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
      title={tr(
        '外部业务数据库连接白名单',
        'External Database Network Allowlist',
      )}
      description={tr(
        '独立于上方 HTTP 出网策略，单独控制空间「数据库」模块连接内网业务数据库（PostgreSQL / MySQL / SQL Server / Oracle）的访问范围。',
        'Managed separately from HTTP outbound rules: controls which internal database hosts workspace Database connections (PostgreSQL / MySQL / SQL Server / Oracle) may reach.',
      )}
      divided={false}
    >
      <AdminFieldGrid>
        <AdminField
          label={tr(
            '允许直连全部内网数据库',
            'Allow All Private Network Databases',
          )}
          hint={tr(
            '控制工作空间数据库资源与工作流 SQL 节点是否可直连任意内网数据库地址',
            'Controls whether workspace database resources and SQL nodes can connect to any private-network database address',
          )}
        >
          <Switch
            checked={settings.ext_db_allow_private_network}
            onChange={v => updateSettings({ ext_db_allow_private_network: v })}
          />
        </AdminField>
        <AdminField
          label={tr('放行的数据库主机白名单', 'Allowed Database Hostnames')}
          hint={tr(
            '允许接入的特定内网数据库域名，支持通配符（逗号或换行分隔）',
            'Specific internal database hostnames permitted for connection; wildcards supported (comma or newline separated)',
          )}
        >
          <Input
            className="w-full"
            value={settings.ext_db_allow_hosts}
            onChange={v => updateSettings({ ext_db_allow_hosts: v })}
            placeholder="db.internal,*.pg.local"
          />
        </AdminField>
        <AdminField
          label={tr(
            '放行的数据库网段白名单 (CIDR)',
            'Allowed Database Subnets (CIDR)',
          )}
          hint={tr(
            '允许接入的特定内网数据库 IP 或网段（逗号或换行分隔）',
            'Specific internal database IPs or CIDR ranges permitted for connection (comma or newline separated)',
          )}
        >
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

export const AdminSecurityPage = () => {
  const [settings, setSettings] = useState<SecuritySettings | null>(null);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    adminFetch<SecuritySettings>('/api/admin/config/security')
      .then(setSettings)
      .catch(e => Toast.error((e as Error).message));
  }, []);

  const updateSettings = (patch: Partial<SecuritySettings>) => {
    setSettings(s => (s ? { ...s, ...patch } : s));
  };

  const handleSave = async () => {
    if (!settings) {
      return;
    }
    if (
      settings.cookie_samesite === 'none' &&
      settings.cookie_secure === 'false'
    ) {
      Toast.warning(
        tr(
          '当 Cookie SameSite 为 None 时，Secure 不能为关闭（false）',
          'Cookie Secure cannot be false when SameSite is None',
        ),
      );
      return;
    }
    for (const origin of splitListEntries(
      settings.cors_allowed_origins || '',
    )) {
      if (!isValidCorsOrigin(origin)) {
        Toast.warning(
          tr(
            `无效的跨域域名格式：${origin}（需为 * 或不含查询参数的 http(s):// 域名）`,
            `Invalid CORS origin: ${origin} (must be * or an http(s):// origin without query/fragment)`,
          ),
        );
        return;
      }
    }
    for (const cidr of splitListEntries(settings.ssrf_allow_cidrs || '')) {
      if (!isValidIPOrCIDR(cidr)) {
        Toast.warning(
          tr(
            `HTTP/工具内网白名单中包含无效 IP 或 CIDR：${cidr}`,
            `Invalid IP or CIDR in HTTP/tool allowlist: ${cidr}`,
          ),
        );
        return;
      }
    }
    for (const cidr of splitListEntries(settings.ext_db_allow_cidrs || '')) {
      if (!isValidIPOrCIDR(cidr)) {
        Toast.warning(
          tr(
            `外部数据库内网白名单中包含无效 IP 或 CIDR：${cidr}`,
            `Invalid IP or CIDR in external DB allowlist: ${cidr}`,
          ),
        );
        return;
      }
    }
    setSaving(true);
    try {
      await adminFetch('/api/admin/config/security', {
        method: 'POST',
        body: JSON.stringify(settings),
      });
      Toast.success(
        tr('安全设置已保存并立即生效', 'Security settings saved and applied'),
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
      title={tr('安全设置', 'Security')}
      description={tr(
        '管理控制台登录会话、允许跨域调用的前端域名，以及工作流节点和外部数据库访问内网服务的网络白名单。',
        'Manage console login sessions, allowed web origins for cross-origin calls, and internal network allowlists for workflow nodes and external database connections.',
      )}
    >
      <SessionCorsSection settings={settings} updateSettings={updateSettings} />
      <NetworkPolicySections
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
          {tr('保存安全设置', 'Save Security Settings')}
        </Button>
      </AdminFormActions>
    </AdminPageShell>
  );
};
