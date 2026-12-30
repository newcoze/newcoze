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

import React, { useEffect, useState } from 'react';

import {
  Button,
  Empty,
  Input,
  Modal,
  Table,
  Tag,
  Toast,
} from '@coze-arch/coze-design';

import {
  DB_TYPE_META,
  type DatasourceConnection,
  type DatasourceRef,
  type DatasourceTable,
} from '../types';
import { datasourceApi } from '../api/datasource-api';
import { tr } from '../i18n';

export interface DatasourcePickerModalProps {
  visible: boolean;
  spaceId: string;
  mode: 'connection' | 'table';
  initialRef?: DatasourceRef;
  onClose: () => void;
  onSelect: (ref: DatasourceRef) => void;
}

/**
 * Cascading picker modal used by workflow database nodes:
 * - mode="connection": CustomSQL picks an external connection directly.
 * - mode="table": Query/Insert/Update/Delete picks a connection, then a selected table.
 */
export const DatasourcePickerModal: React.FC<DatasourcePickerModalProps> = ({
  visible,
  spaceId,
  mode,
  initialRef,
  onClose,
  onSelect,
}) => {
  const [keyword, setKeyword] = useState('');
  const [connections, setConnections] = useState<DatasourceConnection[]>([]);
  const [selectedConnId, setSelectedConnId] = useState<string>('');
  const [tables, setTables] = useState<DatasourceTable[]>([]);
  const [loadingConns, setLoadingConns] = useState(false);
  const [loadingTables, setLoadingTables] = useState(false);

  useEffect(() => {
    if (!visible || !spaceId) {
      return;
    }
    setLoadingConns(true);
    datasourceApi
      .listConnections({
        space_id: spaceId,
        keyword: keyword.trim(),
        page_size: 100,
      })
      .then(resp => {
        setConnections(resp.list || []);
        if (initialRef?.connectionID) {
          setSelectedConnId(initialRef.connectionID);
        }
      })
      .catch(e => Toast.error((e as Error).message))
      .finally(() => setLoadingConns(false));
  }, [visible, spaceId, keyword, initialRef?.connectionID]);

  useEffect(() => {
    if (!visible || mode !== 'table' || !selectedConnId) {
      setTables([]);
      return;
    }
    setLoadingTables(true);
    datasourceApi
      .listTables({ connection_id: selectedConnId })
      .then(resp => setTables(resp.tables || []))
      .catch(e => Toast.error((e as Error).message))
      .finally(() => setLoadingTables(false));
  }, [visible, mode, selectedConnId]);

  return (
    <Modal
      visible={visible}
      title={
        mode === 'connection'
          ? tr('选择业务数据库连接', 'Select Database Connection')
          : tr(
              '选择数据库连接与已授权表',
              'Select Connection & Authorized Table',
            )
      }
      width={mode === 'table' ? 820 : 620}
      onCancel={onClose}
      footer={
        <Button color="primary" onClick={onClose}>
          {tr('关闭', 'Close')}
        </Button>
      }
    >
      <div className="flex flex-col gap-[12px]">
        <Input
          value={keyword}
          onChange={setKeyword}
          placeholder={tr('搜索连接名称...', 'Search connection name...')}
          showClear
        />
        <div
          className={
            mode === 'table' ? 'grid grid-cols-2 gap-[12px]' : 'flex flex-col'
          }
        >
          <div className="border border-solid coz-stroke-primary rounded-[8px] p-[8px]">
            <div className="text-[12px] font-medium coz-fg-secondary mb-[6px]">
              {tr('第一步：选择数据库连接', 'Step 1: Select Connection')}
            </div>
            <Table
              tableProps={{
                size: 'small',
                loading: loadingConns,
                rowKey: 'id',
                pagination: false,
                dataSource: connections,
                onRow: (c: DatasourceConnection) => ({
                  onClick: () => {
                    setSelectedConnId(c.id);
                    if (mode === 'connection') {
                      onSelect({ connectionID: c.id });
                      onClose();
                    }
                  },
                  className: `cursor-pointer ${
                    selectedConnId === c.id ? 'bg-[#2B5CFF]/10' : ''
                  }`,
                }),
                columns: [
                  {
                    title: tr('连接', 'Connection'),
                    render: (_: unknown, c: DatasourceConnection) => {
                      const meta = DB_TYPE_META[c.db_type];
                      return (
                        <div className="flex flex-col gap-[2px]">
                          <div className="flex items-center gap-[6px]">
                            <span className="font-medium text-[13px]">
                              {c.name}
                            </span>
                            <Tag size="small" color={meta.color as 'blue'}>
                              {meta.label}
                            </Tag>
                          </div>
                          <span className="text-[11px] font-mono coz-fg-secondary">
                            {c.host}:{c.port}/{c.database_name}
                          </span>
                        </div>
                      );
                    },
                  },
                  ...(mode === 'connection'
                    ? [
                        {
                          title: '',
                          width: 72,
                          render: (_: unknown, c: DatasourceConnection) => (
                            <Button
                              size="small"
                              color="hgltplus"
                              onClick={e => {
                                e.stopPropagation();
                                onSelect({ connectionID: c.id });
                                onClose();
                              }}
                            >
                              {tr('选择', 'Select')}
                            </Button>
                          ),
                        },
                      ]
                    : []),
                ],
              }}
            />
          </div>

          {mode === 'table' ? (
            <div className="border border-solid coz-stroke-primary rounded-[8px] p-[8px]">
              <div className="text-[12px] font-medium coz-fg-secondary mb-[6px]">
                {tr(
                  '第二步：选择已授权的数据表',
                  'Step 2: Select Authorized Table',
                )}
              </div>
              {!selectedConnId ? (
                <Empty
                  title={tr(
                    '请先在左侧选择数据库连接',
                    'Select a database connection on the left first',
                  )}
                />
              ) : tables.length === 0 && !loadingTables ? (
                <Empty
                  title={tr(
                    '该连接下暂无已授权的表',
                    'No authorized tables in this connection',
                  )}
                  description={tr(
                    '请先前往空间「数据库」页面进入该连接，点击「授权数据表」勾选允许流程访问的表。',
                    'Go to Databases in this workspace, open the connection, and click "Authorize Tables" first.',
                  )}
                />
              ) : (
                <Table
                  tableProps={{
                    size: 'small',
                    loading: loadingTables,
                    rowKey: 'id',
                    pagination: false,
                    dataSource: tables,
                    columns: [
                      {
                        title: tr('表名', 'Table'),
                        render: (_: unknown, t: DatasourceTable) => (
                          <span className="font-mono text-[13px]">
                            {t.schema_name ? `${t.schema_name}.` : ''}
                            {t.table_name}
                          </span>
                        ),
                      },
                      {
                        title: '',
                        width: 72,
                        render: (_: unknown, t: DatasourceTable) => (
                          <Button
                            size="small"
                            color="hgltplus"
                            onClick={() => {
                              onSelect({
                                connectionID: t.connection_id,
                                tableID: t.id,
                              });
                              onClose();
                            }}
                          >
                            {tr('选择', 'Select')}
                          </Button>
                        ),
                      },
                    ],
                  }}
                />
              )}
            </div>
          ) : null}
        </div>
      </div>
    </Modal>
  );
};
