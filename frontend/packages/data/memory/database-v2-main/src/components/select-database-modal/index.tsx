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

/* eslint-disable max-lines */
import React, {
  useState,
  type FC,
  useRef,
  useEffect,
  type ReactNode,
} from 'react';

import { debounce } from 'lodash-es';
import classNames from 'classnames';
import { useInfiniteScroll } from 'ahooks';
import { IllustrationNoContent } from '@douyinfe/semi-illustrations';
import { IconSpin } from '@douyinfe/semi-icons';
import { I18n } from '@newcoze-arch/i18n';
import {
  RESOURCE_PICKER_CONDITIONS,
  UICompositionModal,
  UICompositionModalMain,
  UICompositionModalSider,
  UIResourcePickerSider,
  useResourcePickerFilterIds,
} from '@newcoze-arch/bot-semi';
import {
  type DatabaseInfo,
  TableType,
  SortDirection,
} from '@newcoze-arch/bot-api/memory';
import { MemoryApi } from '@newcoze-arch/bot-api';
import { Input, Spin, Empty } from '@coze-arch/coze-design';

import { DatabaseListItem } from './items';

import styles from './index.module.less';

interface SelectDatabaseModalProps {
  visible: boolean;
  onClose: () => void;
  onAddDatabase: (id: string, addCallback?: () => void) => void;
  onRemoveDatabase?: (id: string, removeCallback?: () => void) => void;
  onClickDatabase: (id: string) => void;
  enterFrom: string;
  botId?: string;
  workflowId?: string;
  spaceId: string;
  workflowAddList?: string[];
  projectID?: string;
  tips?: ReactNode;
}

interface GetDatabaseListData {
  list: DatabaseInfo[];
  nextOffset: number;
  total: number;
  hasMore: boolean | undefined;
}

// eslint-disable-next-line @newcoze-arch/max-line-per-function, max-lines-per-function
export const useSelectDatabaseModal = ({
  visible,
  onClose,
  onAddDatabase,
  onRemoveDatabase,
  onClickDatabase,
  enterFrom,
  botId,
  spaceId,
  workflowAddList = [],
  projectID,
  tips,
}: SelectDatabaseModalProps) => {
  const scrollRef = useRef<HTMLDivElement>(null);

  // The picker navigation: condition groups (all / starred / published /
  // unpublished / ungrouped) and the custom groups of the space.
  const [pickerValue, setPickerValue] = useState<string>(
    RESOURCE_PICKER_CONDITIONS.ALL,
  );
  const { ids: filterIds } = useResourcePickerFilterIds({
    spaceId,
    kind: 'databases',
    value: pickerValue,
  });

  // whether there is a shadow on th bottom
  const [showBottomShadow, setShowBottomShadow] = useState(true);
  // search value
  const [keyword, setKeyword] = useState<string>('');

  const fetchDatabaseList = async (reqParams: {
    key_word: string;
    filter_creator: string;
    page_offset: number;
    sort_by: string;
  }) => {
    const { key_word, filter_creator, page_offset, sort_by } = reqParams;
    const res = await MemoryApi.ListDatabase({
      ...(projectID ? { project_id: projectID } : {}),
      bot_id: enterFrom === 'bot' ? botId : '0',
      space_id: spaceId,
      table_type:
        enterFrom === 'bot' ? TableType.DraftTable : TableType.OnlineTable,
      table_name: key_word,
      creator_id: filter_creator === 'all' ? '0' : filter_creator,
      // Do not do paging loading for the time being
      limit: 50,
      offset: page_offset,
      order_by: [
        {
          field: sort_by,
          direction: SortDirection.Desc,
        },
      ],
    });
    return {
      list: res.database_info_list || [],
      nextOffset: page_offset + 1,
      total: res.total_count as number,
      hasMore: res.has_more,
    };
  };

  const { loading, data, loadingMore, reload } = useInfiniteScroll(
    (newData?: GetDatabaseListData): Promise<GetDatabaseListData> =>
      fetchDatabaseList({
        key_word: keyword,
        filter_creator: 'all',
        page_offset: newData?.nextOffset || 0,
        sort_by: 'create_time',
      }),
    {
      manual: true,
      // true meas there is more data
      isNoMore: newData => Boolean(!newData?.total || !newData.hasMore),
      reloadDeps: [keyword, projectID],
      target: scrollRef,
    },
  );

  // onScroll Determines whether scrollRef bottoms out
  const handleScroll = () => {
    if (!scrollRef.current) {
      return;
    }

    const { scrollTop, scrollHeight, clientHeight } = scrollRef.current;
    const scrollBottom = scrollHeight - (scrollTop + clientHeight);

    if (scrollBottom < 1) {
      setShowBottomShadow(false);
    } else {
      setShowBottomShadow(true);
    }
  };

  const handleAddDatabase = (item: DatabaseInfo) => {
    if (onAddDatabase && item.id) {
      onAddDatabase?.(item.id, reload);
    }
  };

  const handleRemoveDatabase = (item: DatabaseInfo) => {
    if (onRemoveDatabase && item.id) {
      onRemoveDatabase?.(item.id, reload);
    }
  };

  const handleClickDatabase = (item: DatabaseInfo) => {
    if (onClickDatabase && item.id) {
      onClickDatabase?.(item.id);
    }
  };

  const renderInput = () => (
    <Input
      placeholder={I18n.t('db2_014')}
      className="w-full"
      value={keyword}
      onChange={debounce(v => {
        setKeyword(v);
      }, 500)}
    />
  );

  const renderFilter = () => (
    <div className="flex flex-row items-center w-full justify-between pr-[12px]">
      <div className="w-[260px]">{renderInput()}</div>
    </div>
  );
  const renderList = () => {
    const list = filterIds
      ? (data?.list ?? []).filter(
          item =>
            filterIds.includes(String(item.draft_id ?? '')) ||
            filterIds.includes(String(item.id ?? '')),
        )
      : (data?.list ?? []);

    return (
      <div
        className="overflow-y-auto relative h-full"
        ref={scrollRef}
        onScroll={handleScroll}
      >
        {/* FIXME: This needs to be rendered according to the actual situation. */}
        {list.map((item, index) => (
          <DatabaseListItem
            icon={item.icon_url}
          title={item.table_name}
          description={item.table_desc}
          isAdd={
            enterFrom === 'workflow'
              ? Boolean(
                  item.id &&
                    workflowAddList?.length &&
                    workflowAddList?.includes(item.id),
                )
              : Boolean(item.is_added_to_bot)
          }
          onClick={() => handleClickDatabase(item)}
          onAdd={() => handleAddDatabase(item)}
          onRemove={() => handleRemoveDatabase(item)}
          key={index}
        />
        ))}
        {loadingMore ? (
          <div className={styles['loading-more']}>
            <IconSpin spin style={{ marginRight: '4px' }} />
            <div>{I18n.t('Loading')}</div>
          </div>
        ) : null}
      </div>
    );
  };

  const renderEmpty = () => (
    <div className="overflow-y-auto relative w-full h-full flex justify-center items-center">
      <Empty
        image={<IllustrationNoContent style={{ width: 150, height: 150 }} />}
      />
    </div>
  );

  const handleClose = () => {
    onClose();
  };

  useEffect(() => {
    if (visible) {
      reload();
    }
  }, [visible]);

  const renderContent = () => (
    <>
      {tips}
      <Spin
        spinning={loading}
        wrapperClassName={classNames(['overflow-hidden', styles.list])}
      >
        {data?.list.length !== 0 ? renderList() : renderEmpty()}
      </Spin>
      {showBottomShadow ? (
        <div
          className={classNames(
            styles['bottom-shadow'],
            'w-full h-[80px] absolute left-0 bottom-0',
            'pointer-events-none',
          )}
        ></div>
      ) : null}
    </>
  );

  const renderDatabase = () => (
    <React.Fragment>
      <UICompositionModal
        closable
        visible={visible}
        onCancel={handleClose}
        header={I18n.t('db2_025')}
        filter={renderFilter()}
        sider={
          <UICompositionModalSider className="!pt-[16px]">
            <UICompositionModalSider.Content>
              <UIResourcePickerSider
                spaceId={spaceId}
                kind="databases"
                value={pickerValue}
                onChange={setPickerValue}
              />
            </UICompositionModalSider.Content>
          </UICompositionModalSider>
        }
        content={
          <UICompositionModalMain className="relative px-[12px] gap-[16px]">
            {renderContent()}
          </UICompositionModalMain>
        }
      ></UICompositionModal>
    </React.Fragment>
  );

  return { renderDatabase, renderContent, renderInput, renderFilter };
};

export const SelectDatabaseModal: FC<SelectDatabaseModalProps> = props => {
  const { renderDatabase } = useSelectDatabaseModal(props);

  return <>{renderDatabase()}</>;
};
