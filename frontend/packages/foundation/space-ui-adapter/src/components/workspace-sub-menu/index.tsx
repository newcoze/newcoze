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

import { useNavigate, useSearchParams } from 'react-router-dom';
import { useCallback, useState } from 'react';

import {
  WorkspaceSubMenu as BaseWorkspaceSubMenu,
  type IWorkspaceMenuGroup,
} from '@newcoze-foundation/space-ui-base';
import { useSpaceStore } from '@newcoze-foundation/space-store';
import { tr } from '@newcoze-arch/i18n';
import { useRouteConfig } from '@newcoze-arch/bot-hooks';
import {
  IconCozArchive,
  IconCozDocument,
  IconCozFolder,
  IconCozFolderFill,
  IconCozKnowledge,
  IconCozKnowledgeFill,
  IconCozLink,
  IconCozLinkFill,
  IconCozList,
  IconCozMore,
  IconCozPlus,
  IconCozStar,
  IconCozStarFill,
} from '@coze-arch/coze-design/icons';

import { getResourceKindTitle, SpaceSubModuleEnum } from '@/const';

import { SpaceSwitcher } from '../space-switcher';
import { ConfirmModal, GroupNameModal } from '../resource-group/modals';
import {
  type GroupableKind,
  type IResourceGroup,
  useResourceGroups,
} from '../resource-group/hooks';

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
): value is ResourceGroupFilter => value === RESOURCE_GROUP_FILTERS.UNGROUPED;

/** Resource types that expose a publish state filter. */
const KIND_HAS_PUBLISH_FILTER: GroupableKind[] = [
  'workflows',
  'chatflows',
  'knowledge',
  'skills',
];

/** Resource types that expose a source/sub-type filter. */
const KIND_HAS_SUB_TYPE_FILTER: GroupableKind[] = ['knowledge'];

const getKnowledgeSourceOptions = () => [
  {
    label: tr('自建知识库', 'Built-in'),
    value: 0,
    icon: <IconCozKnowledge />,
    activeIcon: <IconCozKnowledgeFill className="text-[#2B5CFF]" />,
  },
  {
    label: tr('外部知识库', 'External'),
    value: 1,
    icon: <IconCozLink />,
    activeIcon: <IconCozLinkFill className="text-[#2B5CFF]" />,
  },
];

const resolveActiveSubMenu = (
  currentKind: GroupableKind,
  searchParams: URLSearchParams,
): string => {
  const rawGroup = searchParams.get('group');
  if (isResourceGroupFilter(rawGroup) || rawGroup) {
    return `group:${rawGroup}`;
  }
  const rawSubType = searchParams.get('sub');
  const validSubType =
    KIND_HAS_SUB_TYPE_FILTER.includes(currentKind) &&
    getKnowledgeSourceOptions().some(
      option => String(option.value) === rawSubType,
    );
  if (validSubType && rawSubType !== null) {
    return `sub:${rawSubType}`;
  }
  const rawView = searchParams.get('view');
  const currentView = isResourceViewFilter(rawView)
    ? rawView
    : RESOURCE_VIEW_FILTERS.ALL;
  return `view:${currentView}`;
};

interface BuildMenuGroupsParams {
  currentKind: GroupableKind;
  kindTitle: string;
  customGroups: IResourceGroup[];
  canCreate: boolean;
  goTo: (params: Record<string, string>) => void;
  onCreateGroup: () => void;
  onRenameGroup: (group: IResourceGroup) => void;
}

const buildWorkspaceMenuGroups = ({
  currentKind,
  kindTitle,
  customGroups,
  canCreate,
  goTo,
  onCreateGroup,
  onRenameGroup,
}: BuildMenuGroupsParams): IWorkspaceMenuGroup[] => {
  const viewMenus = [
    {
      icon: <IconCozList />,
      activeIcon: <IconCozList className="text-[#2B5CFF]" />,
      title: () => tr(`所有${kindTitle}`, `All ${kindTitle}`),
      path: currentKind,
      activeKey: 'view:all',
      onClick: () => goTo({}),
      dataTestId: 'navigation_workspace_all',
    },
    {
      icon: <IconCozStar />,
      activeIcon: <IconCozStarFill className="text-[#2B5CFF]" />,
      title: () => tr('收藏', 'Starred'),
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
        title: () => tr('已发布', 'Published'),
        path: currentKind,
        activeKey: 'view:published',
        onClick: () => goTo({ view: 'published' }),
        dataTestId: 'navigation_workspace_published',
      },
      {
        icon: <IconCozDocument />,
        activeIcon: <IconCozDocument className="text-[#2B5CFF]" />,
        title: () => tr('未发布', 'Drafts'),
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
    title: () => tr('未分组', 'Ungrouped'),
    path: currentKind,
    activeKey: 'group:ungrouped',
    onClick: () => goTo({ group: 'ungrouped' }),
    dataTestId: 'navigation_workspace_ungrouped',
  });

  const groups: IWorkspaceMenuGroup[] = [
    {
      label: tr('筛选视图', 'Views'),
      menus: viewMenus,
    },
  ];

  if (KIND_HAS_SUB_TYPE_FILTER.includes(currentKind)) {
    groups.push({
      label: tr('来源类型', 'Source'),
      menus: getKnowledgeSourceOptions().map(option => ({
        icon: option.icon,
        activeIcon: option.activeIcon,
        title: () => option.label,
        path: currentKind,
        activeKey: `sub:${option.value}`,
        onClick: () => goTo({ sub: String(option.value) }),
        dataTestId: `navigation_workspace_sub-${option.value}`,
      })),
    });
  }

  groups.push({
    label: tr('自定义分组', 'Custom Groups'),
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
              onRenameGroup(g);
            }}
            className="w-[20px] h-[20px] rounded-[4px] flex items-center justify-center text-[14px] coz-fg-dim hover:coz-mg-secondary-hovered hover:coz-fg-primary cursor-pointer"
            data-testid={`navigation_workspace_group-action-${g.group_id}`}
            title={tr('修改分组', 'Edit group')}
          >
            <IconCozMore />
          </span>
        ),
      })),
      {
        icon: <IconCozPlus />,
        title: () => tr('新建分组', 'New Group'),
        path: currentKind,
        activeKey: 'action:create-group',
        disabled: !canCreate,
        onClick: onCreateGroup,
        dataTestId: 'navigation_workspace_create-group',
      },
    ],
  });

  return groups;
};

export const WorkspaceSubMenu = () => {
  const { subMenuKey } = useRouteConfig();
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const spaceId = useSpaceStore(state => state.space.id);

  const currentKind = (subMenuKey || DEFAULT_KIND) as GroupableKind;
  const kindTitle = getResourceKindTitle(currentKind);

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
  const currentSubMenu = resolveActiveSubMenu(currentKind, searchParams);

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

  const groups = buildWorkspaceMenuGroups({
    currentKind,
    kindTitle,
    customGroups,
    canCreate,
    goTo,
    onCreateGroup: () => setCreateOpen(true),
    onRenameGroup: setRenameTarget,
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
        title={tr('新建分组', 'New Group')}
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
        title={tr('修改分组', 'Edit Group')}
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
        title={tr(
          `确认删除「${deleteTarget?.name ?? ''}」？`,
          `Delete group "${deleteTarget?.name ?? ''}"?`,
        )}
        content={tr(
          '删除后该分组内的资源将恢复为未分组状态，资源本身与线上调用不受影响。',
          'Resources in this group will return to Ungrouped. The resources themselves and live integrations remain unaffected.',
        )}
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
