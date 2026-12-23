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

import { useSpaceStore } from '@newcoze-foundation/space-store';
import {
  type Int64,
  type public_api,
  type CommercialSetting,
} from '@newcoze-arch/bot-api/product_api';
import {
  type PluginInfoForPlayground,
  PluginType,
} from '@newcoze-arch/bot-api/plugin_develop';
// import { type PluginInfoForPlayground } from '@newcoze-arch/bot-api/developer_api';
import { PluginDevelopApi } from '@newcoze-arch/bot-api';

import { type RequestServiceResp } from '../types/plugin-modal-types';
import { type AuthMode } from '../types/auth-mode';
import { DEFAULT_PAGE_SIZE } from '../constants/plugin-modal-constants';

type ProductMetaInfo = public_api.ProductMetaInfo;
type PluginExtraInfo = public_api.PluginExtraInfo;

export type SimplifyProductInfo = Pick<
  ProductMetaInfo,
  | 'id'
  | 'category'
  | 'entity_type'
  | 'favorite_count'
  | 'heat'
  | 'is_favorited'
  | 'is_free'
  | 'status'
  | 'listed_at'
  | 'user_info'
> & { favorite_time: string; version_name?: string } & PluginExtraInfo &
  AuthMode;

export interface PluginContentListItem {
  productInfo?: SimplifyProductInfo;
  pluginInfo: PluginInfoForPlayground;
  belong_page?: number;
  isFromMarket?: boolean; //Where is the data obtained from?
  commercial_setting?: CommercialSetting;
}

const filterProductListParams = (key: string, value: unknown) => {
  const keyMap: {
    [K in keyof Pick<
      Required<public_api.GetProductListRequest>,
      'current_entity_id' | 'current_entity_version'
    >]: K;
  } = {
    current_entity_id: 'current_entity_id',
    current_entity_version: 'current_entity_version',
  };
  if (!(key in keyMap)) {
    return value;
  }
  // The keyMap key corresponds to the value stringifyNumber to filter out illegal values "'
  if (value === '') {
    return;
  }
  return value;
};

function getPluginFromMinOrTeam(
  // @ts-expect-error -- linter-disable-autofix
  queryParams,
  // @ts-expect-error -- linter-disable-autofix
  commParams,
): Promise<RequestServiceResp<PluginContentListItem> | undefined> {
  const { isMine, isTeam, isCreatorMine, isTemplate, nextPage } = commParams;
  const pluginTypes = [PluginType.PLUGIN, PluginType.APP, PluginType.LOCAL];

  const { search, orderByPublic, orderBy } = queryParams;
  const params = {
    page: nextPage || 1,
    size: DEFAULT_PAGE_SIZE,
    name: search || void 0,
    self_created: isMine || (isTeam && isCreatorMine) ? true : undefined,
    order_by: isTemplate ? orderByPublic : orderBy,
    plugin_types: pluginTypes,
    space_id: useSpaceStore.getState().getSpaceId(),
    channel_id: 1,
  };

  return PluginDevelopApi.GetPlaygroundPluginList(params).then(res => {
    const list =
      res.data?.plugin_list?.map(item => ({
        pluginInfo: item,
        isFromMarket: false,
        // The current data belongs to the data of the page, which is used for page data replacement
        // If you replace page + size with id + count later, you can remove this logic.
        belong_page: nextPage,
      })) || [];
    const hasMore =
      list.length > 0 && nextPage * DEFAULT_PAGE_SIZE < Number(res.data?.total);
    return {
      list,
      total: -1,
      hasMore,
    };
  });
}

async function getPluginFromProject(
  // @ts-expect-error -- linter-disable-autofix
  queryParams,
  // @ts-expect-error -- linter-disable-autofix
  commParams,
): Promise<RequestServiceResp<PluginContentListItem> | undefined> {
  const { nextPage } = commParams;
  const { search, projectId, devId, orderBy } = queryParams;
  const res = await PluginDevelopApi.GetDevPluginList({
    page: nextPage,
    size: DEFAULT_PAGE_SIZE,
    space_id: useSpaceStore.getState().getSpaceId(),
    name: search,
    dev_id: devId,
    project_id: projectId,
    order_by: orderBy,
  });
  const list = (res?.plugin_list || [])?.map(item => ({
    pluginInfo: item,
    isFromMarket: false,
    belong_page: nextPage,
  }));
  const hasMore =
    list.length > 0 && nextPage * DEFAULT_PAGE_SIZE < Number(res?.total);
  return {
    list,
    total: -1,
    hasMore,
  };
}

// @ts-expect-error -- linter-disable-autofix
export const fetchPlugin = (queryParams, commParams) => {
  const { isMine, isTeam, isFavorite, isProject } = commParams;
  if (isMine || isTeam) {
    return getPluginFromMinOrTeam(queryParams, commParams);
  } else if (isProject) {
    return getPluginFromProject(queryParams, commParams);
  }
  return getPluginFromMinOrTeam(queryParams, commParams);
};

// @ts-expect-error -- linter-disable-autofix
export const formatCacheKey = ({ query, isSearching, isTemplate, page }) => {
  const { orderBy, orderByPublic, type, mineActive } = query;
  if (isSearching) {
    return;
  }
  if (isTemplate) {
    return `plugin-${type}-${page}-${orderByPublic}`;
  }
  return `plugin-${type}-${page}-${orderBy}-${mineActive}`;
};
