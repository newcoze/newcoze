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

import { useRequest } from 'ahooks';
import { explore } from '@newcoze/api-schema';
import {
  PluginCard,
  type PluginCardProps,
  PluginCardSkeleton,
} from '@newcoze-community/components';
import { SearchInput, useUsageModal } from '@newcoze-community/components';
import { I18n } from '@newcoze-arch/i18n';
import { Button, Empty } from '@coze-arch/coze-design';
import { IconCozIllusAdd } from '@coze-arch/coze-design/illustrations';
import { ProductEntityType } from '@newcoze-arch/bot-api/product_api';

import {
  PageList,
  PluginCateTab,
  type TaskListServiceRes,
} from '../../components/plugin-page-list';

export const PluginPage = () => {
  const { node: usageInvokeModal, open: openUsageInvokeModal } = useUsageModal(
    {},
  );

  const { data: enableSaaSPlugin, loading } = useRequest(async () => {
    const res = await explore.PublicGetMarketPluginConfig({});
    return res.data?.enable_saas_plugin || false;
  });

  if (!loading && !enableSaaSPlugin) {
    return (
      <div className="h-full w-full flex flex-col">
        <h2 className="leading-[72px] text-[20px] m-[0] pl-[24px] pr-[24px]">
          {I18n.t('Plugins')}
        </h2>
        <div className="flex-1 flex items-center justify-center">
          <Empty
            image={<IconCozIllusAdd width="140" height="140" />}
            title="暂无可浏览的插件市场内容"
            description="管理员在「管理后台 → 插件市场配置」启用外部插件商店后，可在此浏览与添加插件。"
          />
        </div>
      </div>
    );
  }

  return (
    <>
      <PageList
        title={
          <div className="flex justify-between items-center">
            <h2 className="leading-[72px] text-[20px] m-[0] pl-[24px] pr-[24px]">
              {I18n.t('Plugins')}
            </h2>
            {enableSaaSPlugin && (
              <>
                <SearchInput border entityType={ProductEntityType.Plugin} />
                <Button
                  className="mx-[24px]"
                  onClick={() => openUsageInvokeModal()}
                >
                  用量查看
                </Button>
              </>
            )}
          </div>
        }
        type={PluginCateTab.Newcoze}
        getDataList={getPluginData}
        renderCard={data => <PluginCard {...(data as PluginCardProps)} />}
        renderCardSkeleton={() => <PluginCardSkeleton />}
      />
      {usageInvokeModal}
    </>
  );
};

const PAGE_SIZE = 20;

const getPluginData = async (
  _tab?: PluginCateTab,
  curData?: TaskListServiceRes,
): Promise<TaskListServiceRes> => {
  const reqPageNum = curData ? curData.page + 1 : 1;

  const res = await explore.PublicGetProductList({
    entity_type: ProductEntityType.SaasPlugin,
    sort_type: explore.product_common.SortType.Newest,
    page_num: reqPageNum,
    page_size: PAGE_SIZE,
  });
  const { products = [], has_more = false } = res.data || {};

  return {
    list: products,
    page: reqPageNum,
    has_more,
  };
};
