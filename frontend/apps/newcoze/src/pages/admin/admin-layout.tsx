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

import { useEffect } from 'react';
import { Outlet, useLocation, useNavigate } from 'react-router-dom';

import { Toast } from '@coze-arch/coze-design';
import { userStoreService } from '@newcoze/user-store';
import { useSpaceStore } from '@newcoze-foundation/space-store';

export const ADMIN_NAV_ITEMS = [
  { key: 'users', label: '用户管理', path: '/admin/users', group: '组织与权限' },
  { key: 'spaces', label: '空间与成员', path: '/admin/spaces', group: '组织与权限' },
  { key: 'api-keys', label: '空间 API Key', path: '/admin/api-keys', group: '组织与权限' },
  { key: 'models', label: '模型管理', path: '/admin/models', group: '平台配置' },
  { key: 'knowledge', label: '知识库配置', path: '/admin/knowledge', group: '平台配置' },
  { key: 'storage', label: '对象存储', path: '/admin/storage', group: '平台配置' },
  { key: 'sandbox', label: '代码沙箱', path: '/admin/sandbox', group: '平台配置' },
  { key: 'plugins', label: '插件市场配置', path: '/admin/plugins', group: '平台配置' },
  { key: 'system', label: '系统与安全', path: '/admin/system', group: '平台配置' },
] as const;

export const AdminSubMenu = () => {
  const navigate = useNavigate();
  const location = useLocation();
  const groups = ['组织与权限', '平台配置'];

  return (
    <div className="w-full h-full flex flex-col gap-[12px]">
      <div className="px-[8px] pt-[6px] pb-[4px] border-0 border-b-[1px] border-solid coz-stroke-primary">
        <div className="text-[15px] font-semibold coz-fg-plus">管理后台</div>
        <div className="text-[11px] coz-fg-dim mt-[2px]">平台全局设置</div>
      </div>
      {groups.map(group => (
        <div key={group} className="flex flex-col gap-[4px]">
          <div className="px-[8px] text-[11px] font-medium coz-fg-dim">
            {group}
          </div>
          {ADMIN_NAV_ITEMS.filter(item => item.group === group).map(item => {
            const active =
              location.pathname === item.path ||
              (item.key === 'users' && location.pathname === '/admin');
            return (
              <div
                key={item.key}
                onClick={() => navigate(item.path)}
                data-testid={`admin-menu-${item.key}`}
                className={[
                  'h-[34px] px-[10px] rounded-[8px] flex items-center text-[13px] cursor-pointer transition-colors',
                  active
                    ? 'bg-[#2B5CFF]/10 text-[#2B5CFF] font-medium'
                    : 'coz-fg-primary hover:coz-mg-secondary-hovered',
                ].join(' ')}
              >
                {item.label}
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
      Toast.warning('仅系统管理员可访问管理后台');
      navigate(firstSpaceId ? `/space/${firstSpaceId}/workflows` : '/space', {
        replace: true,
      });
    }
  }, [isSettled, userInfo, firstSpaceId, navigate]);

  if (!isSettled || !userInfo?.is_admin) {
    return null;
  }

  return (
    <div className="h-full w-full overflow-y-auto bg-[var(--coz-bg-primary,#f7f8fa)] p-[24px]">
      <div className="max-w-[1200px] mx-auto">
        <Outlet />
      </div>
    </div>
  );
};

export default AdminLayout;
