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
import { useLocation, useNavigate, useParams } from 'react-router-dom';

import { Avatar, Dropdown, Space, Typography } from '@coze-arch/coze-design';
import {
  IconCozCheckMarkFill,
  IconCozWorkspace,
} from '@coze-arch/coze-design/icons';
import { useSpaceStore } from '@newcoze-foundation/space-store';
import { localStorageService } from '@newcoze-foundation/local-storage';

const RESOURCE_SUB_ROUTES = new Set([
  'workflows',
  'chatflows',
  'knowledge',
  'plugins',
  'prompts',
  'databases',
]);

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
    if (!inited) {
      fetchSpaces(false).catch(() => undefined);
    }
  }, [inited, fetchSpaces]);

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
    } catch {
      // space list may be refreshing
    }
    localStorageService.setValue('workspace-spaceId', targetSpaceId);

    if (stayOnCurrentRoute || location.pathname.startsWith('/explore')) {
      return;
    }

    const parts = location.pathname.split('/').filter(Boolean);
    const maybeSub = parts[0] === 'space' && parts.length >= 3 ? parts[2] : '';
    const subRoute = RESOURCE_SUB_ROUTES.has(maybeSub) ? maybeSub : 'workflows';
    navigate(`/space/${targetSpaceId}/${subRoute}`);
  };

  if (spaceList.length === 0) {
    return (
      <div className="h-[48px] px-[8px] flex items-center gap-[8px] rounded-[8px] coz-fg-dim text-[13px]">
        <IconCozWorkspace />
        <span>未加入空间</span>
      </div>
    );
  }

  return (
    <Dropdown
      trigger="click"
      position="bottomLeft"
      visible={visible}
      onVisibleChange={setVisible}
      render={
        <Dropdown.Menu className="min-w-[208px] max-h-[320px] overflow-y-auto">
          <Dropdown.Title>切换空间</Dropdown.Title>
          {spaceList.map(item => {
            const id = item.id ?? '';
            const selected = id === activeSpace?.id;
            const roleLabel =
              (item as unknown as { role_type?: number }).role_type === 1
                ? '编辑'
                : '只读';
            return (
              <Dropdown.Item
                key={id}
                onClick={() => handleSelect(id)}
                className="flex items-center justify-between gap-[8px]"
              >
                <div className="flex items-center gap-[8px] min-w-0 flex-1">
                  <Avatar
                    className="w-[22px] h-[22px] rounded-[6px] shrink-0"
                    src={item.icon_url}
                  >
                    {(item.name || 'S').slice(0, 1).toUpperCase()}
                  </Avatar>
                  <Typography.Text
                    ellipsis={{ showTooltip: true, rows: 1 }}
                    className="flex-1 text-[13px]"
                  >
                    {item.name}
                  </Typography.Text>
                </div>
                <div className="flex items-center gap-[4px] shrink-0">
                  <span className="text-[11px] px-[6px] py-[1px] rounded coz-mg-secondary coz-fg-secondary">
                    {roleLabel}
                  </span>
                  {selected ? (
                    <IconCozCheckMarkFill className="text-[#2B5CFF] text-[14px]" />
                  ) : null}
                </div>
              </Dropdown.Item>
            );
          })}
        </Dropdown.Menu>
      }
    >
      <div
        className="cursor-pointer w-full"
        data-testid="workspace-space-switcher"
      >
        <Space
          className="h-[48px] px-[8px] w-full hover:coz-mg-secondary-hovered rounded-[8px] transition-colors"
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
            {activeSpace?.name || '选择空间'}
          </Typography.Text>
          <span className="text-[10px] coz-fg-dim shrink-0">▾</span>
        </Space>
      </div>
    </Dropdown>
  );
};
