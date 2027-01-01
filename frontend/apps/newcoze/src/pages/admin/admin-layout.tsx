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

import { Outlet, useLocation, useNavigate } from 'react-router-dom';
import { useEffect, type ReactNode } from 'react';

import { buildDefaultSpacePath } from '@newcoze-foundation/space-ui-adapter';
import { useSpaceStore } from '@newcoze-foundation/space-store';
import { userStoreService } from '@newcoze/user-store';
import { tr } from '@newcoze-arch/i18n';
import {
  IconCozCode,
  IconCozDatabase,
  IconCozKnowledge,
  IconCozLock,
  IconCozModel,
  IconCozSetting,
  IconCozTeam,
  IconCozWorkspace,
} from '@coze-arch/coze-design/icons';
import { Toast } from '@coze-arch/coze-design';

const SecurityShieldIcon = () => (
  <svg
    className="w-[16px] h-[16px]"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    strokeWidth="2"
    strokeLinecap="round"
    strokeLinejoin="round"
    aria-hidden="true"
  >
    <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
    <path d="m9 12 2 2 4-4" />
  </svg>
);

interface AdminNavItem {
  key: string;
  label: string;
  path: string;
  groupKey: 'org' | 'platform';
  icon: ReactNode;
}

export const getAdminNavItems = (): AdminNavItem[] => [
  {
    key: 'spaces',
    label: tr('工作空间', 'Workspaces'),
    path: '/admin/spaces',
    groupKey: 'org',
    icon: <IconCozWorkspace className="w-[16px] h-[16px]" />,
  },
  {
    key: 'users',
    label: tr('用户', 'Users'),
    path: '/admin/users',
    groupKey: 'org',
    icon: <IconCozTeam className="w-[16px] h-[16px]" />,
  },
  {
    key: 'api-keys',
    label: 'API Key',
    path: '/admin/api-keys',
    groupKey: 'org',
    icon: <IconCozLock className="w-[16px] h-[16px]" />,
  },
  {
    key: 'mcp-server',
    label: tr('MCP 服务', 'MCP Server'),
    path: '/admin/mcp-server',
    groupKey: 'org',
    icon: <IconCozCode className="w-[16px] h-[16px]" />,
  },
  {
    key: 'models',
    label: tr('模型', 'Models'),
    path: '/admin/models',
    groupKey: 'platform',
    icon: <IconCozModel className="w-[16px] h-[16px]" />,
  },
  {
    key: 'knowledge',
    label: tr('知识库检索', 'Knowledge & Retrieval'),
    path: '/admin/knowledge',
    groupKey: 'platform',
    icon: <IconCozKnowledge className="w-[16px] h-[16px]" />,
  },
  {
    key: 'storage',
    label: tr('对象存储', 'Object Storage'),
    path: '/admin/storage',
    groupKey: 'platform',
    icon: <IconCozDatabase className="w-[16px] h-[16px]" />,
  },
  {
    key: 'security',
    label: tr('安全设置', 'Security'),
    path: '/admin/security',
    groupKey: 'platform',
    icon: <SecurityShieldIcon />,
  },
  {
    key: 'sandbox',
    label: tr('代码沙箱', 'Code Sandbox'),
    path: '/admin/sandbox',
    groupKey: 'platform',
    icon: <IconCozCode className="w-[16px] h-[16px]" />,
  },
  {
    key: 'system',
    label: tr('系统设置', 'System Settings'),
    path: '/admin/system',
    groupKey: 'platform',
    icon: <IconCozSetting className="w-[16px] h-[16px]" />,
  },
];

export const AdminSubMenu = () => {
  const navigate = useNavigate();
  const location = useLocation();
  const navItems = getAdminNavItems();
  const groups: Array<{ key: 'org' | 'platform'; label: string }> = [
    { key: 'org', label: tr('组织与权限', 'Organization & Access') },
    { key: 'platform', label: tr('平台配置', 'Platform Settings') },
  ];

  return (
    <div className="w-full h-full flex flex-col gap-[16px]">
      <div className="px-[8px] pt-[6px] pb-[10px] border-0 border-b-[1px] border-solid coz-stroke-primary">
        <div className="text-[15px] font-semibold coz-fg-plus">
          {tr('管理', 'Admin')}
        </div>
        <div className="text-[11px] coz-fg-secondary mt-[2px]">
          {tr('空间隔离、密钥与基础设施', 'Workspaces, keys & infrastructure')}
        </div>
      </div>
      {groups.map(group => (
        <div key={group.key} className="flex flex-col gap-[4px]">
          <div className="px-[10px] pb-[2px] text-[12px] font-medium coz-fg-secondary">
            {group.label}
          </div>
          {navItems
            .filter(item => item.groupKey === group.key)
            .map(item => {
              const active =
                location.pathname === item.path ||
                (item.key === 'spaces' && location.pathname === '/admin');
              return (
                <div
                  key={item.key}
                  onClick={() => navigate(item.path)}
                  data-testid={`admin-menu-${item.key}`}
                  className={[
                    'h-[40px] px-[10px] rounded-[8px] flex items-center gap-[10px] text-[13px] cursor-pointer transition-colors',
                    active
                      ? 'bg-[#2B5CFF]/10 text-[#2B5CFF] font-medium'
                      : 'coz-fg-primary hover:coz-mg-secondary-hovered',
                  ].join(' ')}
                >
                  <span
                    className={[
                      'w-[18px] h-[18px] flex items-center justify-center shrink-0 text-[16px]',
                      active ? 'text-[#2B5CFF]' : 'coz-fg-secondary',
                    ].join(' ')}
                    data-testid={`admin-menu-icon-${item.key}`}
                  >
                    {item.icon}
                  </span>
                  <span className="flex-1 min-w-0 truncate">{item.label}</span>
                </div>
              );
            })}
        </div>
      ))}
    </div>
  );
};

export const AdminLayout = () => {
  const navigate = useNavigate();
  const isSettled = userStoreService.useIsSettled();
  const userInfo = userStoreService.useUserInfo() as {
    is_admin?: boolean;
  } | null;
  const firstSpaceId = useSpaceStore(state => state.spaceList[0]?.id);

  useEffect(() => {
    if (!isSettled) {
      return;
    }
    if (!userInfo) {
      navigate('/sign', { replace: true });
      return;
    }
    if (!userInfo.is_admin) {
      Toast.warning(
        tr(
          '仅系统管理员可访问管理后台',
          'Only system administrators can access the admin console',
        ),
      );
      navigate(firstSpaceId ? buildDefaultSpacePath(firstSpaceId) : '/space', {
        replace: true,
      });
    }
  }, [isSettled, userInfo, firstSpaceId, navigate]);

  if (!isSettled || !userInfo?.is_admin) {
    return null;
  }

  return (
    // Same page container as the other first-level pages (resources etc.):
    // plain background, 24px padding, no extra raised panel.
    <div className="h-full w-full overflow-y-auto px-[24px] py-[20px]">
      <Outlet />
    </div>
  );
};

export default AdminLayout;
