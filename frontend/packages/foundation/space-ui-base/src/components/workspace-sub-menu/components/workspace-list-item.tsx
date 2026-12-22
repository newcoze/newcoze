/*
 * Copyright 2025 coze-dev Authors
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

import { useNavigate } from 'react-router-dom';
import { type ReactNode, type FC } from 'react';

import { useShallow } from 'zustand/react/shallow';
import classNames from 'classnames';
import { useSpaceStore } from '@newcoze-foundation/space-store';
import { localStorageService } from '@newcoze-foundation/local-storage';
import { EVENT_NAMES, sendTeaEvent } from '@newcoze-arch/bot-tea';

export interface IWorkspaceListItem {
  icon?: ReactNode;
  activeIcon?: ReactNode;
  title?: () => string;
  path?: string;
  dataTestId?: string;
  /** Custom key used to decide the active/highlighted item. Defaults to `path`. */
  activeKey?: string;
  /** Extra query string appended to the navigation target (e.g. `view=mine`). */
  query?: string;
  /** Clicking the item runs this instead of navigating. */
  onClick?: () => void;
  /** Trailing content rendered after the title (e.g. a count or an action button). */
  trailing?: ReactNode;
  /** Dim the item and block interaction. */
  disabled?: boolean;
}

interface IWorkspaceListItemProps extends IWorkspaceListItem {
  currentSubMenu?: string;
}

export const WorkspaceListItem: FC<IWorkspaceListItemProps> = ({
  icon,
  activeIcon,
  title,
  path,
  currentSubMenu,
  dataTestId,
  activeKey,
  query,
  onClick,
  trailing,
  disabled,
}) => {
  const navigate = useNavigate();
  const { spaceId } = useSpaceStore(
    useShallow(store => ({
      spaceId: store.space.id,
    })),
  );
  const isActive = (activeKey ?? path) === currentSubMenu;
  const targetPath = query ? `${path}?${query}` : path;
  return spaceId ? (
    <div
      onClick={() => {
        if (disabled) {
          return;
        }
        if (onClick) {
          onClick();
          return;
        }
        sendTeaEvent(EVENT_NAMES.newcoze_space_sidenavi_ck, {
          item: title?.() || 'unknown-workspace-submenu',
          navi_type: 'second',
          need_login: true,
          have_access: true,
        });
        // Only persist the plain resource path; query is a transient view filter.
        localStorageService.setValue('workspace-subMenu', path);
        navigate(`/space/${spaceId}/${targetPath}`);
      }}
      className={classNames(
        'flex items-center gap-[8px]',
        'transition-colors',
        'rounded-[8px]',
        'h-[32px] w-full',
        'px-[8px]',
        'group',
        {
          'cursor-pointer hover:coz-mg-secondary-hovered': !disabled,
          'cursor-not-allowed opacity-50': disabled,
          'coz-bg-primary': isActive,
          'coz-fg-plus': isActive,
          'coz-fg-primary': !isActive,
        },
      )}
      id={`workspace-submenu-${activeKey ?? path}`}
      data-testid={dataTestId}
    >
      <div className="text-[14px]">
        <div className="w-[16px] h-[16px]">
          {isActive ? activeIcon : icon}
        </div>
      </div>
      <div
        className={classNames(
          'flex-1 min-w-0 truncate',
          'text-[14px]',
          'leading-[20px]',
          'font-[500]',
        )}
      >
        {title?.()}
      </div>
      {trailing ? (
        <div className="shrink-0 flex items-center gap-[4px]">{trailing}</div>
      ) : null}
    </div>
  ) : null;
};
