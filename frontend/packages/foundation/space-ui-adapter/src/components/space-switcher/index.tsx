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

import { useLocation, useNavigate, useParams } from 'react-router-dom';
import { useEffect, useState } from 'react';

import { DEFAULT_SPACE_SUB_MENU } from '@newcoze-foundation/space-ui-base';
import { useSpaceStore } from '@newcoze-foundation/space-store';
import { localStorageService } from '@newcoze-foundation/local-storage';
import { tr } from '@newcoze-arch/i18n';
import {
  IconCozArrowDown,
  IconCozWorkspace,
} from '@coze-arch/coze-design/icons';
import { Avatar, Dropdown, Space, Typography } from '@coze-arch/coze-design';

const RESOURCE_SUB_ROUTES = new Set([
  'workflows',
  'chatflows',
  'knowledge',
  'mcp',
  'skills',
  'files',
  'databases',
]);

const SPACE_SUB_ROUTE_MIN_SEGMENTS = 3;

const resolveTargetSubRoute = (pathname: string) => {
  const parts = pathname.split('/').filter(Boolean);
  const maybeSub =
    parts[0] === 'space' && parts.length >= SPACE_SUB_ROUTE_MIN_SEGMENTS
      ? parts[2]
      : '';
  return RESOURCE_SUB_ROUTES.has(maybeSub) ? maybeSub : DEFAULT_SPACE_SUB_MENU;
};

export const SpaceSwitcher = ({
  stayOnCurrentRoute = false,
}: {
  stayOnCurrentRoute?: boolean;
}) => {
  const navigate = useNavigate();
  const location = useLocation();
  const { space_id } = useParams();
  const [visible, setVisible] = useState(false);

  const space = useSpaceStore(state => state.space);
  const spaceList = useSpaceStore(state => state.spaceList);
  const inited = useSpaceStore(state => state.inited);
  const fetchSpaces = useSpaceStore(state => state.fetchSpaces);
  const setSpace = useSpaceStore(state => state.setSpace);

  useEffect(() => {
    if (!inited && !location.pathname.startsWith('/sign')) {
      fetchSpaces(false).catch(() => undefined);
    }
  }, [inited, fetchSpaces, location.pathname]);

  const activeSpace =
    spaceList.find(s => s.id === space_id) ||
    spaceList.find(s => s.id === space?.id) ||
    spaceList[0];

  const handleSelect = (targetSpaceId: string) => {
    setVisible(false);
    if (!targetSpaceId) {
      return;
    }
    try {
      setSpace(targetSpaceId);
    } catch (err) {
      // space list may be refreshing
      console.warn(err);
    }
    localStorageService.setValue('workspace-spaceId', targetSpaceId);

    if (stayOnCurrentRoute) {
      return;
    }

    const subRoute = resolveTargetSubRoute(location.pathname);
    navigate(`/space/${targetSpaceId}/${subRoute}`);
  };

  if (spaceList.length === 0) {
    return (
      <div className="h-[48px] px-[8px] flex items-center gap-[8px] rounded-[8px] coz-fg-dim text-[13px]">
        <IconCozWorkspace />
        <span>{tr('未加入工作空间', 'No workspace joined')}</span>
      </div>
    );
  }

  return (
    <Dropdown
      trigger="click"
      position="bottomLeft"
      visible={visible}
      onVisibleChange={setVisible}
      contentClassName="!p-0"
      render={
        <div className="w-[248px] py-[6px]">
          <div className="px-[12px] py-[6px] text-[12px] font-medium coz-fg-secondary">
            {tr('切换工作空间', 'Switch Workspace')}
          </div>
          <div className="max-h-[360px] overflow-y-auto overscroll-contain">
            {spaceList.map(item => {
              const id = item.id ?? '';
              const selected = id === activeSpace?.id;
              const roleLabel =
                (item as unknown as { role_type?: number }).role_type === 1
                  ? tr('编辑', 'Editor')
                  : tr('只读', 'Viewer');
              return (
                <div
                  key={id}
                  role="menuitem"
                  onClick={() => handleSelect(id)}
                  className={[
                    'mx-[4px] px-[8px] py-[7px] rounded-[6px] flex items-center gap-[8px] cursor-pointer',
                    selected
                      ? 'bg-[#2B5CFF]/10'
                      : 'hover:coz-mg-secondary-hovered',
                  ].join(' ')}
                >
                  <Avatar
                    className="w-[24px] h-[24px] rounded-[6px] shrink-0"
                    src={item.icon_url}
                  >
                    {(item.name || 'S').slice(0, 1).toUpperCase()}
                  </Avatar>
                  <span
                    className="flex-1 min-w-0 text-[13px] coz-fg-primary truncate"
                    title={item.name}
                  >
                    {item.name}
                  </span>
                  <span className="text-[11px] px-[6px] py-[1px] rounded shrink-0 coz-mg-secondary coz-fg-secondary">
                    {roleLabel}
                  </span>
                </div>
              );
            })}
          </div>
        </div>
      }
    >
      <div
        role="button"
        tabIndex={0}
        title={tr('切换工作空间', 'Switch Workspace')}
        className="cursor-pointer w-full group"
        data-testid="workspace-space-switcher"
      >
        <Space
          className={[
            'h-[48px] px-[10px] w-full rounded-[8px] border border-solid transition-all',
            visible
              ? 'coz-mg-secondary-hovered coz-stroke-primary'
              : 'coz-mg-secondary/50 border-transparent hover:coz-mg-secondary-hovered hover:coz-stroke-primary',
          ].join(' ')}
          spacing={8}
        >
          <Avatar
            className="w-[26px] h-[26px] rounded-[6px] shrink-0"
            src={activeSpace?.icon_url}
          >
            {(activeSpace?.name || 'S').slice(0, 1).toUpperCase()}
          </Avatar>
          <Typography.Text
            ellipsis={{ showTooltip: true, rows: 1 }}
            className="flex-1 coz-fg-primary text-[14px] font-[500]"
          >
            {activeSpace?.name || tr('选择工作空间', 'Select Workspace')}
          </Typography.Text>
          <IconCozArrowDown
            className={[
              'w-[16px] h-[16px] text-[16px] coz-fg-secondary group-hover:coz-fg-primary shrink-0 transition-transform duration-150',
              visible ? 'rotate-180 coz-fg-primary' : '',
            ].join(' ')}
          />
        </Space>
      </div>
    </Dropdown>
  );
};
