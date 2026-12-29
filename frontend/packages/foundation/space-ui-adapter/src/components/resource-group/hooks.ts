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

import { useCallback, useEffect, useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import { Toast } from '@coze-arch/coze-design';

/** Resource kinds that can own custom groups. Mirrors SpaceSubModuleEnum. */
export type GroupableKind =
  | 'workflows'
  | 'chatflows'
  | 'knowledge'
  | 'mcp'
  | 'skills'
  | 'files'
  | 'databases';

/**
 * res_type values used by the backend. Workflow and chatflow intentionally
 * share the same value so switching a workflow to a chatflow keeps its group.
 */
export const KIND_RES_TYPE: Record<GroupableKind, number> = {
  mcp: 1,
  workflows: 2,
  chatflows: 2,
  knowledge: 4,
  databases: 6,
  skills: 7,
  files: 8,
};

export interface IResourceGroup {
  group_id: string;
  space_id: string;
  name: string;
  creator_id: string;
  creator_name: string;
  created_at: number;
  updated_at: number;
  /** Number of resources of the queried type inside this group. */
  resource_count: number;
}

/** Maximum number of custom groups a single (space, res_type) scope may own. */
export const MAX_GROUPS_PER_SCOPE = 10;

/** Maximum number of characters a custom group name may have. */
export const MAX_GROUP_NAME_LENGTH = 10;

interface IApiResult<T> {
  code: number;
  msg: string;
  data?: T;
}

const post = async <T>(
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

export const fetchGroups = async (
  spaceId: string,
  resType: number,
): Promise<IResourceGroup[]> => {
  const data = await post<{ list?: IResourceGroup[] }>('/api/resource/groups', {
    space_id: spaceId,
    res_type: resType,
  });
  return data?.list ?? [];
};

export const createGroup = async (
  spaceId: string,
  resType: number,
  name: string,
): Promise<void> => {
  await post('/api/resource/group/create', {
    space_id: spaceId,
    res_type: resType,
    name,
  });
};

export const renameGroup = async ({
  spaceId,
  resType,
  groupId,
  name,
}: {
  spaceId: string;
  resType: number;
  groupId: string;
  name: string;
}): Promise<void> => {
  await post('/api/resource/group/update', {
    space_id: spaceId,
    res_type: resType,
    group_id: groupId,
    name,
  });
};

export const deleteGroup = async (
  spaceId: string,
  resType: number,
  groupId: string,
): Promise<void> => {
  await post('/api/resource/group/delete', {
    space_id: spaceId,
    res_type: resType,
    group_id: groupId,
  });
};

/**
 * Assigns a resource to a group. Passing an empty groupId removes the
 * resource from whatever group it currently belongs to.
 */
export const assignGroup = async ({
  spaceId,
  resType,
  resId,
  groupId,
}: {
  spaceId: string;
  resType: number;
  resId: string;
  groupId: string;
}): Promise<void> => {
  await post('/api/resource/group/assign', {
    space_id: spaceId,
    res_type: resType,
    res_id: resId,
    group_id: groupId,
  });
};

const scopeKey = (spaceId: string, resType: number) => `${spaceId}:${resType}`;

/**
 * Groups are shared between the secondary navigation and the resource list
 * page, so the loaded data is cached per (space, res_type) scope and every
 * subscriber is notified when it changes.
 */
const cache = new Map<string, IResourceGroup[]>();
const listeners = new Map<string, Set<() => void>>();
const inflight = new Map<string, Promise<void>>();

const notify = (key: string) => {
  listeners.get(key)?.forEach(listener => listener());
};

const setCached = (key: string, groups: IResourceGroup[]) => {
  cache.set(key, groups);
  notify(key);
};

const subscribe = (key: string, listener: () => void) => {
  const set = listeners.get(key) ?? new Set<() => void>();
  set.add(listener);
  listeners.set(key, set);
  return () => {
    set.delete(listener);
  };
};

const loadGroups = async (spaceId: string, resType: number): Promise<void> => {
  const key = scopeKey(spaceId, resType);
  if (inflight.has(key)) {
    return inflight.get(key);
  }
  const promise = (async () => {
    try {
      setCached(key, await fetchGroups(spaceId, resType));
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      inflight.delete(key);
    }
  })();
  inflight.set(key, promise);
  return promise;
};

export interface IUseResourceGroups {
  groups: IResourceGroup[];
  loading: boolean;
  refresh: () => Promise<void>;
  create: (name: string) => Promise<boolean>;
  rename: (groupId: string, name: string) => Promise<boolean>;
  remove: (groupId: string) => Promise<boolean>;
  canCreate: boolean;
}

/**
 * Loads the custom groups of a (space, res_type) scope and exposes the
 * mutations that operate on them.
 */
export const useResourceGroups = (
  spaceId: string,
  kind: GroupableKind,
): IUseResourceGroups => {
  const resType = KIND_RES_TYPE[kind];
  const key = scopeKey(spaceId, resType);
  const [groups, setGroups] = useState<IResourceGroup[]>(
    () => cache.get(key) ?? [],
  );
  const [loading, setLoading] = useState(false);

  // Keep this component in sync with the shared cache.
  useEffect(() => {
    if (!spaceId) {
      setGroups([]);
      return;
    }
    setGroups(cache.get(key) ?? []);
    const unsubscribe = subscribe(key, () => {
      setGroups(cache.get(key) ?? []);
    });
    return unsubscribe;
  }, [key, spaceId]);

  const refresh = useCallback(async () => {
    if (!spaceId) {
      setCached(key, []);
      return;
    }
    setLoading(true);
    try {
      await loadGroups(spaceId, resType);
    } finally {
      setLoading(false);
    }
  }, [key, spaceId, resType]);

  useEffect(() => {
    refresh();
  }, [refresh]);

  const create = useCallback(
    async (name: string) => {
      const trimmed = name.trim();
      if (!trimmed) {
        Toast.warning(tr('请填写分组名称', 'Please enter a group name'));
        return false;
      }
      if (trimmed.length > MAX_GROUP_NAME_LENGTH) {
        Toast.warning(
          tr(
            `分组名称最多 ${MAX_GROUP_NAME_LENGTH} 个字符`,
            `Group name cannot exceed ${MAX_GROUP_NAME_LENGTH} characters`,
          ),
        );
        return false;
      }
      if ((cache.get(key)?.length ?? 0) >= MAX_GROUPS_PER_SCOPE) {
        Toast.warning(
          tr(
            `最多只能创建 ${MAX_GROUPS_PER_SCOPE} 个分组`,
            `You can create up to ${MAX_GROUPS_PER_SCOPE} groups`,
          ),
        );
        return false;
      }
      try {
        await createGroup(spaceId, resType, trimmed);
        Toast.success(tr('分组已创建', 'Group created'));
        await loadGroups(spaceId, resType);
        return true;
      } catch (e) {
        Toast.error((e as Error).message);
        return false;
      }
    },
    [key, spaceId, resType],
  );

  const rename = useCallback(
    async (groupId: string, name: string) => {
      const trimmed = name.trim();
      if (!trimmed) {
        Toast.warning(tr('请填写分组名称', 'Please enter a group name'));
        return false;
      }
      if (trimmed.length > MAX_GROUP_NAME_LENGTH) {
        Toast.warning(
          tr(
            `分组名称最多 ${MAX_GROUP_NAME_LENGTH} 个字符`,
            `Group name cannot exceed ${MAX_GROUP_NAME_LENGTH} characters`,
          ),
        );
        return false;
      }
      try {
        await renameGroup({ spaceId, resType, groupId, name: trimmed });
        Toast.success(tr('分组已更新', 'Group updated'));
        await loadGroups(spaceId, resType);
        return true;
      } catch (e) {
        Toast.error((e as Error).message);
        return false;
      }
    },
    [spaceId, resType],
  );

  const remove = useCallback(
    async (groupId: string) => {
      try {
        await deleteGroup(spaceId, resType, groupId);
        Toast.success(tr('分组已删除', 'Group deleted'));
        await loadGroups(spaceId, resType);
        return true;
      } catch (e) {
        Toast.error((e as Error).message);
        return false;
      }
    },
    [spaceId, resType],
  );

  return {
    groups,
    loading,
    refresh,
    create,
    rename,
    remove,
    canCreate: groups.length < MAX_GROUPS_PER_SCOPE,
  };
};
