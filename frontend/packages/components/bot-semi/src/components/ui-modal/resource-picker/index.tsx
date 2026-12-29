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

import {
  type FC,
  type ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useState,
} from 'react';

import classNames from 'classnames';
import { tr } from '@newcoze-arch/i18n';
import {
  IconArchive,
  IconBook,
  IconBookStroked,
  IconFolder,
  IconFolderOpen,
  IconGlobe,
  IconGlobeStroked,
  IconList,
  IconStar,
} from '@douyinfe/semi-icons';

/**
 * Shared building blocks for the resource pickers (workflow / chatflow /
 * plugin / knowledge / database).
 *
 * The left navigation of a picker is a strict mirror of the secondary
 * navigation of the resource page in the workspace:
 *   - 筛选视图: 所有{资源类型} / 收藏 / 已发布 / 未发布 / 未分组
 *   - 来源类型: 自建知识库 / 外部知识库 (knowledge only)
 *   - 自定义分组: the user defined groups of the current resource type
 *
 * The top of the picker only carries a search box, there is no create entry
 * inside a picker anymore.
 */

export const RESOURCE_PICKER_CONDITIONS = {
  ALL: 'all',
  STARRED: 'starred',
  PUBLISHED: 'published',
  UNPUBLISHED: 'unpublished',
  UNGROUPED: 'ungrouped',
} as const;

export type ResourcePickerCondition =
  (typeof RESOURCE_PICKER_CONDITIONS)[keyof typeof RESOURCE_PICKER_CONDITIONS];

/** The value of a custom group, e.g. `group:1001`. */
export const RESOURCE_PICKER_GROUP_PREFIX = 'group:';

/** The value of a knowledge sub type, e.g. `sub:1`. */
export const RESOURCE_PICKER_SUB_PREFIX = 'sub:';

export const isResourcePickerGroup = (value: string): boolean =>
  value.startsWith(RESOURCE_PICKER_GROUP_PREFIX);

export const isResourcePickerSubType = (value: string): boolean =>
  value.startsWith(RESOURCE_PICKER_SUB_PREFIX);

export const buildResourcePickerGroupValue = (groupId: string): string =>
  `${RESOURCE_PICKER_GROUP_PREFIX}${groupId}`;

export const buildResourcePickerSubTypeValue = (subType: number): string =>
  `${RESOURCE_PICKER_SUB_PREFIX}${subType}`;

/**
 * res_type values used by the resource group API. Workflow and chatflow
 * share the same value, so a resource keeps its group when it is converted
 * from one kind into the other.
 */
export const RESOURCE_PICKER_RES_TYPE = {
  mcp: 1,
  workflows: 2,
  chatflows: 2,
  knowledge: 4,
  databases: 6,
  skills: 7,
} as const;

export type ResourcePickerKind = keyof typeof RESOURCE_PICKER_RES_TYPE;

/** Human readable title of every resource type, mirrors the workspace. */
export const RESOURCE_PICKER_KIND_TITLES: Record<ResourcePickerKind, string> = {
  workflows: '工作流',
  chatflows: '对话流',
  knowledge: '知识库',
  mcp: 'MCP',
  skills: 'Skills',
  databases: '数据库',
};

/**
 * Resource types that expose a publish state filter. Mirrors the secondary
 * navigation of the workspace.
 */
const KIND_HAS_PUBLISH_FILTER: ResourcePickerKind[] = [
  'workflows',
  'chatflows',
  'knowledge',
  'skills',
];

/**
 * Resource types that expose a source/sub-type filter. Mirrors the secondary
 * navigation of the workspace: knowledge bases are split into built-in and
 * external sources.
 */
const KIND_HAS_SUB_TYPE_FILTER: ResourcePickerKind[] = ['knowledge'];

const getPickerKindTitle = (kind: ResourcePickerKind): string => {
  switch (kind) {
    case 'workflows':
      return tr('工作流', 'Workflows');
    case 'chatflows':
      return tr('对话流', 'Chatflows');
    case 'knowledge':
      return tr('知识库', 'Knowledge Bases');
    case 'mcp':
      return 'MCP';
    case 'skills':
      return 'Skills';
    case 'databases':
      return tr('数据库', 'Databases');
    default:
      return tr('资源', 'Resources');
  }
};

const getKnowledgeSourceOptions = () => [
  {
    label: tr('自建知识库', 'Built-in'),
    value: 0,
    icon: <IconBookStroked />,
    activeIcon: <IconBook />,
  },
  {
    label: tr('外部知识库', 'External'),
    value: 1,
    icon: <IconGlobeStroked />,
    activeIcon: <IconGlobe />,
  },
];

export interface ResourcePickerGroup {
  group_id: string;
  name: string;
  resource_count?: number;
}

interface IApiResult<T> {
  code: number;
  msg: string;
  data?: T;
}

const post = async <T,>(
  url: string,
  body: Record<string, unknown>,
): Promise<T> => {
  const res = await fetch(url, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const json = (await res.json()) as IApiResult<T>;
  if (!res.ok || json.code !== 0) {
    throw new Error(
      json.msg || tr(`请求失败 (${res.status})`, `Request failed (${res.status})`),
    );
  }
  return json.data as T;
};

/**
 * Loads the custom groups of a (space, res_type) scope.
 */
export const useResourcePickerGroups = (
  spaceId: string,
  kind: ResourcePickerKind,
): {
  groups: ResourcePickerGroup[];
  loading: boolean;
} => {
  const [groups, setGroups] = useState<ResourcePickerGroup[]>([]);
  const [loading, setLoading] = useState(false);

  const resType = RESOURCE_PICKER_RES_TYPE[kind];

  useEffect(() => {
    let cancelled = false;
    if (!spaceId) {
      setGroups([]);
      return;
    }
    setLoading(true);
    post<{ list?: ResourcePickerGroup[] }>('/api/resource/groups', {
      space_id: spaceId,
      res_type: resType,
    })
      .then(data => {
        if (!cancelled) {
          setGroups(data?.list ?? []);
        }
      })
      .catch(() => {
        if (!cancelled) {
          setGroups([]);
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [spaceId, resType]);

  return { groups, loading };
};

interface ResourcePickerFilterParams {
  spaceId: string;
  kind: ResourcePickerKind | ResourcePickerKind[];
  /** The selected condition or custom group. */
  value: string;
}

/**
 * Resolves the ids of the resources matching the selected condition or
 * custom group.
 *
 * The picker lists are served by their own (legacy) APIs, which do not know
 * about groups. The resource list API does, so it is used as the single
 * source of truth for the filter and the picker list is narrowed down to
 * the returned ids.
 */
export const fetchResourcePickerFilterIds = async ({
  spaceId,
  kind,
  value,
}: ResourcePickerFilterParams): Promise<string[] | null> => {
  if (!spaceId || !value || value === RESOURCE_PICKER_CONDITIONS.ALL) {
    return null;
  }

  const kinds = Array.isArray(kind) ? kind : [kind];

  const ids: string[] = [];
  for (const targetKind of kinds) {
    const body: Record<string, unknown> = {
      space_id: spaceId,
      kind: targetKind,
      page: 1,
      page_size: 100,
    };

    if (isResourcePickerGroup(value)) {
      body.group_id = value.slice(RESOURCE_PICKER_GROUP_PREFIX.length);
    } else if (isResourcePickerSubType(value)) {
      const subType = Number(value.slice(RESOURCE_PICKER_SUB_PREFIX.length));
      if (!Number.isInteger(subType) || subType < 0) {
        return null;
      }
      body.sub_type = subType;
    } else {
      switch (value) {
        case RESOURCE_PICKER_CONDITIONS.STARRED:
          body.starred_only = true;
          break;
        case RESOURCE_PICKER_CONDITIONS.PUBLISHED:
          body.publish_status = 2;
          break;
        case RESOURCE_PICKER_CONDITIONS.UNPUBLISHED:
          body.publish_status = 1;
          break;
        case RESOURCE_PICKER_CONDITIONS.UNGROUPED:
          body.group_id = 'ungrouped';
          break;
        default:
          return null;
      }
    }

    const data = await post<{ list?: { res_id?: string }[] }>(
      '/api/resources/list',
      body,
    );

    ids.push(...(data?.list ?? []).map(item => String(item.res_id ?? '')));
  }

  return ids;
};

/**
 * Keeps the ids of the currently selected condition / custom group in sync.
 */
export const useResourcePickerFilterIds = ({
  spaceId,
  kind,
  value,
}: ResourcePickerFilterParams): {
  ids: string[] | null;
  loading: boolean;
} => {
  const [ids, setIds] = useState<string[] | null>(null);
  const [loading, setLoading] = useState(false);

  // The kind can be a list, so it is flattened into a stable key to keep the
  // effect below from running on every single render.
  const kindKey = Array.isArray(kind) ? kind.join(',') : kind;

  const refresh = useCallback(async () => {
    if (!spaceId || !value || value === RESOURCE_PICKER_CONDITIONS.ALL) {
      setIds(null);
      return;
    }
    setLoading(true);
    try {
      const kinds = kindKey.split(',') as ResourcePickerKind[];
      setIds(
        await fetchResourcePickerFilterIds({ spaceId, kind: kinds, value }),
      );
    } catch {
      setIds(null);
    } finally {
      setLoading(false);
    }
  }, [spaceId, kindKey, value]);

  useEffect(() => {
    refresh();
  }, [refresh]);

  return { ids, loading };
};

const groupLabelClass =
  'px-[10px] pb-[4px] text-[12px] font-medium coz-fg-secondary';

const itemClass =
  'flex items-center gap-[8px] mx-[4px] px-[8px] py-[7px] rounded-[6px] text-[13px] cursor-pointer transition-colors';

const itemActiveClass = 'bg-[#2B5CFF]/10 text-[#2B5CFF]';

const itemIdleClass = 'coz-fg-primary hover:coz-mg-secondary-hovered';

interface PickerNavItem {
  key: string;
  label: string;
  icon: ReactNode;
  activeIcon: ReactNode;
}

const ALL_ICON = <IconList />;
const STAR_ICON = <IconStar />;
const PUBLISHED_ICON = <IconArchive />;
const UNPUBLISHED_ICON = <IconArchive />;
const UNGROUPED_ICON = <IconFolder />;

/**
 * The left navigation of a resource picker. It mirrors the secondary
 * navigation of the resource page in the workspace, so a group that is
 * visible here behaves exactly like the same group on the page itself.
 */
export const UIResourcePickerSider: FC<{
  spaceId: string;
  kind: ResourcePickerKind;
  value: string;
  onChange: (value: string) => void;
}> = ({ spaceId, kind, value, onChange }) => {
  const { groups } = useResourcePickerGroups(spaceId, kind);

  const viewMenus = useMemo<PickerNavItem[]>(() => {
    const kindTitle = getPickerKindTitle(kind);
    const menus: PickerNavItem[] = [
      {
        key: RESOURCE_PICKER_CONDITIONS.ALL,
        label: tr(`所有${kindTitle}`, `All ${kindTitle}`),
        icon: ALL_ICON,
        activeIcon: ALL_ICON,
      },
      {
        key: RESOURCE_PICKER_CONDITIONS.STARRED,
        label: tr('收藏', 'Starred'),
        icon: STAR_ICON,
        activeIcon: STAR_ICON,
      },
    ];

    if (KIND_HAS_PUBLISH_FILTER.includes(kind)) {
      menus.push(
        {
          key: RESOURCE_PICKER_CONDITIONS.PUBLISHED,
          label: tr('已发布', 'Published'),
          icon: PUBLISHED_ICON,
          activeIcon: PUBLISHED_ICON,
        },
        {
          key: RESOURCE_PICKER_CONDITIONS.UNPUBLISHED,
          label: tr('未发布', 'Drafts'),
          icon: UNPUBLISHED_ICON,
          activeIcon: UNPUBLISHED_ICON,
        },
      );
    }

    menus.push({
      key: RESOURCE_PICKER_CONDITIONS.UNGROUPED,
      label: tr('未分组', 'Ungrouped'),
      icon: UNGROUPED_ICON,
      activeIcon: <IconFolderOpen />,
    });

    return menus;
  }, [kind]);

  const subTypeMenus = useMemo<PickerNavItem[]>(() => {
    if (!KIND_HAS_SUB_TYPE_FILTER.includes(kind)) {
      return [];
    }
    return getKnowledgeSourceOptions().map(option => ({
      key: buildResourcePickerSubTypeValue(option.value),
      label: option.label,
      icon: option.icon,
      activeIcon: option.activeIcon,
    }));
  }, [kind]);

  const renderItem = (item: PickerNavItem) => {
    const active = value === item.key;
    return (
      <div
        key={item.key}
        className={classNames(
          itemClass,
          active ? itemActiveClass : itemIdleClass,
        )}
        onClick={() => onChange(item.key)}
        data-testid={`resource-picker-condition-${item.key}`}
      >
        {active ? item.activeIcon : item.icon}
        <span className="truncate">{item.label}</span>
      </div>
    );
  };

  return (
    <div className="flex flex-col gap-[12px]">
      <div>
        <div className={groupLabelClass}>{tr('筛选视图', 'Views')}</div>
        {viewMenus.map(renderItem)}
      </div>
      {subTypeMenus.length > 0 ? (
        <div>
          <div className={groupLabelClass}>{tr('来源类型', 'Source')}</div>
          {subTypeMenus.map(renderItem)}
        </div>
      ) : null}
      <div>
        <div className={groupLabelClass}>
          {tr('自定义分组', 'Custom Groups')}
        </div>
        {groups.length === 0 ? (
          <div className="mx-[4px] px-[8px] py-[7px] text-[13px] coz-fg-dim">
            {tr('暂无自定义分组', 'No custom groups yet')}
          </div>
        ) : (
          groups.map(group => {
            const groupValue = buildResourcePickerGroupValue(group.group_id);
            const active = value === groupValue;
            return (
              <div
                key={group.group_id}
                className={classNames(
                  itemClass,
                  active ? itemActiveClass : itemIdleClass,
                )}
                onClick={() => onChange(groupValue)}
                data-testid={`resource-picker-group-${group.group_id}`}
              >
                {active ? <IconFolderOpen /> : <IconFolder />}
                <span className="truncate">{group.name}</span>
              </div>
            );
          })
        )}
      </div>
    </div>
  );
};
