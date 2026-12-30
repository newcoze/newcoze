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

import {
  type ResourceIconKind,
  resolveResourceIconUrl,
} from '@newcoze-arch/bot-icons';
import { WorkflowMode } from '@newcoze-workflow/base';

import { useSpaceId } from '@/hooks/use-space-id';
import { getApiNodeIdentifier } from '@/node-registries/plugin/utils';

interface SpaceObjectIds {
  mcpIds: Set<string>;
  chatflowIds: Set<string>;
}

const objectIdsCache = new Map<string, SpaceObjectIds>();
const pendingCache = new Map<string, Promise<SpaceObjectIds>>();
const allMcpIds = new Set<string>();
const allChatflowIds = new Set<string>();

const loadSpaceObjectIds = (spaceId: string): Promise<SpaceObjectIds> => {
  const cached = objectIdsCache.get(spaceId);
  if (cached) {
    return Promise.resolve(cached);
  }
  const pending = pendingCache.get(spaceId);
  if (pending) {
    return pending;
  }

  const post = async (url: string, body: Record<string, unknown>) => {
    const res = await fetch(url, {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    const json = await res.json();
    return res.ok && json.code === 0 ? json.data?.list || [] : [];
  };

  const task = Promise.all([
    post('/api/mcp/server/list', {
      space_id: spaceId,
      keyword: '',
      enabled_only: false,
    }),
    post('/api/resources/list', {
      space_id: spaceId,
      kind: 'chatflows',
      keyword: '',
      publish_status: 0,
      starred_only: false,
      group_id: '',
      page: 1,
      page_size: 200,
    }),
  ])
    .then(([mcpList, chatflowList]) => {
      const mcpIds = new Set<string>(
        mcpList.map((s: { id?: unknown }) => String(s.id ?? '')),
      );
      const chatflowIds = new Set<string>(
        chatflowList.map((w: { res_id?: unknown }) => String(w.res_id ?? '')),
      );
      mcpIds.forEach(id => allMcpIds.add(id));
      chatflowIds.forEach(id => allChatflowIds.add(id));
      const value: SpaceObjectIds = { mcpIds, chatflowIds };
      objectIdsCache.set(spaceId, value);
      pendingCache.delete(spaceId);
      return value;
    })
    .catch(() => ({ mcpIds: new Set(), chatflowIds: new Set() }));

  pendingCache.set(spaceId, task);
  return task;
};

const literalString = (value: unknown): string => {
  if (typeof value === 'string' || typeof value === 'number') {
    return String(value);
  }
  return '';
};

/**
 * Pure override resolver shared by hooks and non-hook callbacks. Only nodes
 * positively bound to an MCP server or a chatflow are overridden, so LLM CPU
 * icons, ordinary plugins and ordinary workflow nodes keep their icons.
 */
export const resolveObjectNodeIconSync = (
  nodeData: Record<string, unknown> | undefined,
): string | undefined => {
  if (!nodeData) {
    return undefined;
  }

  const apiParam = (nodeData.inputs as { apiParam?: [] } | undefined)?.apiParam;
  const fromApiParam =
    Array.isArray(apiParam) && apiParam.length
      ? getApiNodeIdentifier(apiParam)?.pluginID
      : undefined;
  const pluginId =
    literalString(nodeData.pluginID) ||
    literalString(nodeData.plugin_id) ||
    literalString(fromApiParam);

  if (pluginId && allMcpIds.has(String(pluginId))) {
    return resolveResourceIconUrl('mcp', nodeData.icon as string);
  }

  const inputs = nodeData.inputs as
    { workflowId?: unknown; workflow_id?: unknown } | undefined;
  const workflowId =
    literalString(nodeData.workflowId) ||
    literalString(nodeData.workflow_id) ||
    literalString(inputs?.workflowId) ||
    literalString(inputs?.workflow_id);

  const isChatflowNode =
    Number(nodeData.flow_mode) === WorkflowMode.ChatFlow ||
    Boolean(workflowId && allChatflowIds.has(workflowId));

  if (isChatflowNode) {
    return resolveResourceIconUrl('chatflows', nodeData.icon as string);
  }

  return undefined;
};

/**
 * Subscribes to object icon resolution for canvas nodes, node property headers
 * and variable selectors.
 */
export const useObjectNodeIconUrl = (
  nodeData: Record<string, unknown> | undefined,
): string | undefined => {
  const spaceId = useSpaceId();
  const [, setVersion] = useState(0);

  useEffect(() => {
    if (!spaceId) {
      return;
    }
    let active = true;
    loadSpaceObjectIds(spaceId).then(() => {
      if (active) {
        setVersion(v => v + 1);
      }
    });
    return () => {
      active = false;
    };
  }, [spaceId]);

  return resolveObjectNodeIconSync(nodeData);
};

export const objectKindForWorkflowMode = (
  flowMode?: unknown,
): ResourceIconKind =>
  Number(flowMode) === WorkflowMode.ChatFlow ? 'chatflows' : 'workflows';
