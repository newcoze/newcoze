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

import { useState } from 'react';

import { type DatasourceRef } from '@newcoze-workflow/base';
import {
  DatasourcePickerModal,
  DB_TYPE_META,
  type DBType,
} from '@newcoze-data/database-v2';
import { tr } from '@newcoze-arch/i18n';
import { Banner, Button, Tag } from '@coze-arch/coze-design';

import { useCurrentDatabaseQuery, useGlobalState } from '@/hooks';
import { useOpenDatabaseDetail } from '@/components/database-detail-modal';

interface DatabaseSelectProps {
  value?: DatasourceRef;
  onChange?: (newValue?: DatasourceRef) => void;
  readonly?: boolean;
  mode?: 'connection' | 'table';
  addButtonTestID?: string;
  libraryCardTestID?: string;
}

export const DatabaseSelect = ({
  value,
  onChange,
  readonly = false,
  mode = 'table',
  addButtonTestID,
  libraryCardTestID,
}: DatabaseSelectProps) => {
  const { spaceId } = useGlobalState();
  const [pickerOpen, setPickerOpen] = useState(false);
  const { data: currentDB, isLoading, error, refresh } =
    useCurrentDatabaseQuery();
  const { openDatabaseDetail } = useOpenDatabaseDetail();

  const dbTypeMeta = currentDB?.dbType
    ? DB_TYPE_META[currentDB.dbType as DBType]
    : undefined;
  const tableLabel = currentDB?.tableName
    ? `${currentDB.schemaName ? `${currentDB.schemaName}.` : ''}${currentDB.tableName}`
    : value?.tableID
      ? tr(`表 #${value.tableID}`, `Table #${value.tableID}`)
      : '';

  return (
    <div className="flex flex-col gap-[8px]">
      {!value?.connectionID ? (
        <Button
          data-testid={addButtonTestID}
          disabled={readonly}
          onClick={() => setPickerOpen(true)}
          className="w-full"
        >
          {mode === 'connection'
            ? tr('选择外部数据库连接', 'Select External Database Connection')
            : tr('选择数据库连接与已授权业务表', 'Select Database Connection & Table')}
        </Button>
      ) : (
        <div
          data-testid={libraryCardTestID}
          className="border border-solid coz-stroke-primary rounded-[8px] p-[10px] flex flex-col gap-[6px]"
        >
          <div className="flex items-center justify-between gap-[8px]">
            <div className="min-w-0 flex flex-col gap-[2px]">
              <div className="flex items-center gap-[6px]">
                <span className="font-medium text-[13px] truncate">
                  {currentDB?.connectionName ||
                    tr(
                      `连接 #${value.connectionID}`,
                      `Connection #${value.connectionID}`,
                    )}
                </span>
                {dbTypeMeta ? (
                  <Tag size="small" color={dbTypeMeta.color as 'blue'}>
                    {dbTypeMeta.label}
                  </Tag>
                ) : null}
              </div>
              {mode === 'table' ? (
                <span className="font-mono text-[12px] coz-fg-secondary truncate">
                  {tableLabel}
                </span>
              ) : null}
            </div>

            <div className="flex items-center gap-[4px] shrink-0">
              {mode === 'table' && value.tableID ? (
                <Button
                  size="small"
                  theme="borderless"
                  onClick={() =>
                    openDatabaseDetail({
                      databaseID: value.connectionID,
                      tableID: value.tableID,
                    })
                  }
                >
                  {tr('列结构', 'Columns')}
                </Button>
              ) : null}
              {!readonly ? (
                <Button
                  size="small"
                  theme="borderless"
                  onClick={() => setPickerOpen(true)}
                >
                  {tr('更换', 'Change')}
                </Button>
              ) : null}
              {!readonly ? (
                <Button
                  size="small"
                  theme="borderless"
                  type="danger"
                  onClick={() => onChange?.(undefined)}
                >
                  {tr('移除', 'Remove')}
                </Button>
              ) : null}
            </div>
          </div>

          {error ? (
            <Banner
              type="warning"
              closeIcon={null}
              description={
                <div className="flex items-center justify-between gap-[8px] text-[12px]">
                  <span>
                    {tr(
                      `获取实时表结构失败（已保留现有字段映射）：${error}`,
                      `Failed to fetch live table schema (existing field mappings preserved): ${error}`,
                    )}
                  </span>
                  <Button
                    size="small"
                    loading={isLoading}
                    onClick={() => refresh(true)}
                  >
                    {tr('重试', 'Retry')}
                  </Button>
                </div>
              }
            />
          ) : mode === 'table' && value.tableID ? (
            <div className="flex items-center justify-end">
              <Button
                size="small"
                theme="borderless"
                loading={isLoading}
                onClick={() => refresh(true)}
              >
                {tr('刷新列结构', 'Refresh Columns')}
              </Button>
            </div>
          ) : null}
        </div>
      )}

      <DatasourcePickerModal
        visible={pickerOpen}
        spaceId={spaceId}
        mode={mode}
        initialRef={value}
        onClose={() => setPickerOpen(false)}
        onSelect={nextRef => {
          onChange?.(nextRef);
          setPickerOpen(false);
        }}
      />
    </div>
  );
};
