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
  group: string;
  icon: ReactNode;
}

export const ADMIN_NAV_ITEMS: AdminNavItem[] = [
  {
    key: 'spaces',
    label: '工作空间',
    path: '/admin/spaces',
    group: '组织与权限',
    icon: <IconCozWorkspace className="w-[16px] h-[16px]" />,
  },
  {
    key: 'users',
    label: '用户',
    path: '/admin/users',
    group: '组织与权限',
    icon: <IconCozTeam className="w-[16px] h-[16px]" />,
  },
  {
    key: 'api-keys',
    label: 'API Key',
    path: '/admin/api-keys',
    group: '组织与权限',
    icon: <IconCozLock className="w-[16px] h-[16px]" />,
  },
  {
    key: 'models',
    label: '模型',
    path: '/admin/models',
    group: '平台配置',
    icon: <IconCozModel className="w-[16px] h-[16px]" />,
  },
  {
    key: 'knowledge',
    label: '知识库',
    path: '/admin/knowledge',
    group: '平台配置',
    icon: <IconCozKnowledge className="w-[16px] h-[16px]" />,
  },
  {
    key: 'storage',
    label: '对象存储',
    path: '/admin/storage',
    group: '平台配置',
    icon: <IconCozDatabase className="w-[16px] h-[16px]" />,
  },
  {
    key: 'sandbox',
    label: '代码沙箱',
    path: '/admin/sandbox',
    group: '平台配置',
    icon: <IconCozCode className="w-[16px] h-[16px]" />,
  },
  {
    key: 'system',
    label: '系统设置',
    path: '/admin/system',
    group: '平台配置',
    icon: <IconCozSetting className="w-[16px] h-[16px]" />,
  },
  {
    key: 'security',
    label: '安全设置',
    path: '/admin/security',
    group: '平台配置',
    icon: <SecurityShieldIcon />,
  },
];

export const AdminSubMenu = () => {
  const navigate = useNavigate();
  const location = useLocation();
  const groups = ['组织与权限', '平台配置'];

  return (
    <div className="w-full h-full flex flex-col gap-[16px]">
      <div className="px-[8px] pt-[6px] pb-[10px] border-0 border-b-[1px] border-solid coz-stroke-primary">
        <div className="text-[15px] font-semibold coz-fg-plus">管理</div>
        <div className="text-[11px] coz-fg-secondary mt-[2px]">
          平台全局设置
        </div>
      </div>
      {groups.map(group => (
        <div key={group} className="flex flex-col gap-[4px]">
          <div className="px-[10px] pb-[2px] text-[12px] font-medium coz-fg-secondary">
            {group}
          </div>
          {ADMIN_NAV_ITEMS.filter(item => item.group === group).map(item => {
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
      Toast.warning('仅系统管理员可访问管理页面');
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
    <div className="h-full w-full overflow-y-auto p-[24px]">
      <Outlet />
    </div>
  );
};

export default AdminLayout;
