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

import { useCallback, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';

import {
  IconCozArchive,
  IconCozDocument,
  IconCozFolder,
  IconCozFolderFill,
  IconCozList,
  IconCozMore,
  IconCozPlus,
  IconCozStar,
  IconCozStarFill,
} from '@coze-arch/coze-design/icons';
import {
  WorkspaceSubMenu as BaseWorkspaceSubMenu,
  type IWorkspaceMenuGroup,
} from '@newcoze-foundation/space-ui-base';
import { useRouteConfig } from '@newcoze-arch/bot-hooks';
import { useSpaceStore } from '@newcoze-foundation/space-store';

import { SpaceSwitcher } from '../space-switcher';
import {
  RESOURCE_KIND_TITLES,
  SpaceSubModuleEnum,
} from '@/const';
import {
  type GroupableKind,
  type IResourceGroup,
  useResourceGroups,
} from '../resource-group/hooks';
import {
  ConfirmModal,
  GroupNameModal,
} from '../resource-group/modals';

const DEFAULT_KIND = SpaceSubModuleEnum.CHATFLOWS;

// Secondary navigation is a set of view filters applied to the current
// resource type (selected in the primary navigation). The active view is
// driven by the `view` query param so it stays in sync with the list page.
//
// On top of the built-in filters the user can create up to 10 custom groups
// per resource type. A resource belongs to at most one group, so a group is
// selected through the `group` query param.
export const RESOURCE_VIEW_FILTERS = {
  ALL: 'all',
  STARRED: 'starred',
  PUBLISHED: 'published',
  UNPUBLISHED: 'unpublished',
} as const;

export type ResourceViewFilter =
  (typeof RESOURCE_VIEW_FILTERS)[keyof typeof RESOURCE_VIEW_FILTERS];

/** Group-scoped filters: the ones without a group. */
export const RESOURCE_GROUP_FILTERS = {
  UNGROUPED: 'ungrouped',
} as const;

export type ResourceGroupFilter =
  (typeof RESOURCE_GROUP_FILTERS)[keyof typeof RESOURCE_GROUP_FILTERS];

export const isResourceViewFilter = (
  value: string | null,
): value is ResourceViewFilter =>
  value === RESOURCE_VIEW_FILTERS.ALL ||
  value === RESOURCE_VIEW_FILTERS.STARRED ||
  value === RESOURCE_VIEW_FILTERS.PUBLISHED ||
  value === RESOURCE_VIEW_FILTERS.UNPUBLISHED;

export const isResourceGroupFilter = (
  value: string | null,
): value is ResourceGroupFilter =>
  value === RESOURCE_GROUP_FILTERS.UNGROUPED;

/** Resource types that expose a publish state filter. */
const KIND_HAS_PUBLISH_FILTER: GroupableKind[] = [
  'workflows',
  'chatflows',
  'plugins',
  'databases',
];

/** Resource types that expose a sub type filter. */
const KIND_HAS_SUB_TYPE_FILTER: GroupableKind[] = ['knowledge'];

const SUB_TYPE_OPTIONS = [
  { label: '文本', value: 0 },
  { label: '表格', value: 1 },
  { label: '图片', value: 2 },
];

export const WorkspaceSubMenu = () => {
  const { subMenuKey } = useRouteConfig();
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const spaceId = useSpaceStore(state => state.space.id);

  const currentKind = (subMenuKey || DEFAULT_KIND) as GroupableKind;
  const rawView = searchParams.get('view');
  const rawGroup = searchParams.get('group');
  const rawSubType = searchParams.get('sub');

  const currentView = isResourceViewFilter(rawView)
    ? rawView
    : RESOURCE_VIEW_FILTERS.ALL;
  const currentGroupFilter = isResourceGroupFilter(rawGroup) ? rawGroup : '';
  const kindTitle = RESOURCE_KIND_TITLES[currentKind] ?? '资源';

  const {
    groups: customGroups,
    create,
    rename,
    remove,
    canCreate,
  } = useResourceGroups(spaceId, currentKind);

  const [createOpen, setCreateOpen] = useState(false);
  const [renameTarget, setRenameTarget] = useState<IResourceGroup | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<IResourceGroup | null>(null);

  // The active secondary-nav item is either a view filter, a group-scoped
  // filter, a sub type filter or one of the custom groups.
  const currentSubMenu = currentGroupFilter
    ? `group:${currentGroupFilter}`
    : rawGroup
      ? `group:${rawGroup}`
      : rawSubType !== null
        ? `sub:${rawSubType}`
        : `view:${currentView}`;

  const goTo = useCallback(
    (params: Record<string, string>) => {
      const next = new URLSearchParams(searchParams);
      next.delete('view');
      next.delete('group');
      next.delete('sub');
      Object.entries(params).forEach(([key, value]) => {
        if (value) {
          next.set(key, value);
        }
      });
      navigate(`/space/${spaceId}/${currentKind}?${next.toString()}`);
    },
    [searchParams, navigate, spaceId, currentKind],
  );

  const viewMenus = [
    {
      icon: <IconCozList />,
      activeIcon: <IconCozList className="text-[#2B5CFF]" />,
      title: () => `所有${kindTitle}`,
      path: currentKind,
      activeKey: 'view:all',
      onClick: () => goTo({}),
      dataTestId: 'navigation_workspace_all',
    },
    {
      icon: <IconCozStar />,
      activeIcon: <IconCozStarFill className="text-[#2B5CFF]" />,
      title: () => '收藏',
      path: currentKind,
      activeKey: 'view:starred',
      onClick: () => goTo({ view: 'starred' }),
      dataTestId: 'navigation_workspace_starred',
    },
  ];

  if (KIND_HAS_PUBLISH_FILTER.includes(currentKind)) {
    viewMenus.push(
      {
        icon: <IconCozArchive />,
        activeIcon: <IconCozArchive className="text-[#2B5CFF]" />,
        title: () => '已发布',
        path: currentKind,
        activeKey: 'view:published',
        onClick: () => goTo({ view: 'published' }),
        dataTestId: 'navigation_workspace_published',
      },
      {
        icon: <IconCozDocument />,
        activeIcon: <IconCozDocument className="text-[#2B5CFF]" />,
        title: () => '未发布',
        path: currentKind,
        activeKey: 'view:unpublished',
        onClick: () => goTo({ view: 'unpublished' }),
        dataTestId: 'navigation_workspace_unpublished',
      },
    );
  }

  viewMenus.push({
    icon: <IconCozFolder />,
    activeIcon: <IconCozFolderFill className="text-[#2B5CFF]" />,
    title: () => '未分组',
    path: currentKind,
    activeKey: 'group:ungrouped',
    onClick: () => goTo({ group: 'ungrouped' }),
    dataTestId: 'navigation_workspace_ungrouped',
  });

  const groups: IWorkspaceMenuGroup[] = [
    {
      label: '筛选视图',
      menus: viewMenus,
    },
  ];

  if (KIND_HAS_SUB_TYPE_FILTER.includes(currentKind)) {
    groups.push({
      label: '资源类型',
      menus: SUB_TYPE_OPTIONS.map(option => ({
        icon: <IconCozFolder />,
        activeIcon: <IconCozFolderFill className="text-[#2B5CFF]" />,
        title: () => option.label,
        path: currentKind,
        activeKey: `sub:${option.value}`,
        onClick: () => goTo({ sub: String(option.value) }),
        dataTestId: `navigation_workspace_sub-${option.value}`,
      })),
    });
  }

  groups.push({
    label: '自定义分组',
    menus: [
      ...customGroups.map(g => ({
        icon: <IconCozFolder />,
        activeIcon: <IconCozFolderFill className="text-[#2B5CFF]" />,
        title: () => g.name,
        path: currentKind,
        activeKey: `group:${g.group_id}`,
        onClick: () => goTo({ group: g.group_id }),
        dataTestId: `navigation_workspace_group-${g.group_id}`,
        trailing: (
          <span
            onClick={e => {
              e.stopPropagation();
              setRenameTarget(g);
            }}
            className="w-[20px] h-[20px] rounded-[4px] flex items-center justify-center text-[14px] coz-fg-dim hover:coz-mg-secondary-hovered hover:coz-fg-primary cursor-pointer"
            data-testid={`navigation_workspace_group-action-${g.group_id}`}
            title="修改分组"
          >
            <IconCozMore />
          </span>
        ),
      })),
      {
        icon: <IconCozPlus />,
        title: () => '新建分组',
        path: currentKind,
        activeKey: 'action:create-group',
        disabled: !canCreate,
        onClick: () => setCreateOpen(true),
        dataTestId: 'navigation_workspace_create-group',
      },
    ],
  });

  return (
    <>
      <BaseWorkspaceSubMenu
        header={<SpaceSwitcher />}
        groups={groups}
        currentSubMenu={currentSubMenu}
      />
      <GroupNameModal
        visible={createOpen}
        title="新建分组"
        onCancel={() => setCreateOpen(false)}
        onOk={async name => {
          const ok = await create(name);
          if (ok) {
            setCreateOpen(false);
          }
          return ok;
        }}
      />
      <GroupNameModal
        visible={Boolean(renameTarget)}
        title="修改分组"
        initialName={renameTarget?.name ?? ''}
        onCancel={() => setRenameTarget(null)}
        onOk={async name => {
          if (!renameTarget) {
            return false;
          }
          const ok = await rename(renameTarget.group_id, name);
          if (ok) {
            setRenameTarget(null);
          }
          return ok;
        }}
        onDelete={() => {
          const target = renameTarget;
          setRenameTarget(null);
          if (target) {
            setDeleteTarget(target);
          }
        }}
      />
      <ConfirmModal
        visible={Boolean(deleteTarget)}
        title={`确认删除「${deleteTarget?.name ?? ''}」？`}
        content="删除后该分组内的资源将变为未分组，资源本身不会被删除。"
        onCancel={() => setDeleteTarget(null)}
        onOk={async () => {
          if (!deleteTarget) {
            return false;
          }
          const ok = await remove(deleteTarget.group_id);
          if (ok) {
            setDeleteTarget(null);
          }
          return ok;
        }}
      />
    </>
  );
};
