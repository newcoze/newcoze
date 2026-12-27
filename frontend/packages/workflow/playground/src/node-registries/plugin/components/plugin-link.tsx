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

import { useSearchParams } from 'react-router-dom';
import React from 'react';

import { type ApiNodeIdentifier } from '@newcoze-workflow/nodes';
import { IconCozExit } from '@coze-arch/coze-design/icons';

import { usePluginNodeServiceStore } from '../hooks';

export const PluginLink = ({
  identifier,
}: {
  identifier: ApiNodeIdentifier;
}) => {
  const { getApiNodeDetail } = usePluginNodeServiceStore(state => ({
    getApiNodeDetail: state.getData,
  }));
  const [searchParams] = useSearchParams();
  const spaceIdFromUrl = searchParams.get('space_id');
  const apiNodeDetail = getApiNodeDetail(identifier);

  const spaceId = apiNodeDetail?.spaceID || spaceIdFromUrl || '';
  const serverId = apiNodeDetail?.pluginID || identifier.pluginID || '';

  if (!spaceId || !serverId) {
    return null;
  }

  const handleClick = (e: React.MouseEvent<HTMLSpanElement, MouseEvent>) => {
    window.open(`/space/${spaceId}/mcp/${serverId}`, '_blank');
    e.stopPropagation();
  };

  return (
    <span
      className="cursor-pointer flex items-center w-full justify-between"
      onClick={handleClick}
    >
      MCP 服务详情
      <IconCozExit className="text-xs" />
    </span>
  );
};

export const createPluginLink = (identifier: ApiNodeIdentifier) => (
  <PluginLink identifier={identifier} />
);
