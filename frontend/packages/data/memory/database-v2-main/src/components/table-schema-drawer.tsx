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

import React, { useCallback, useEffect, useState } from 'react';

import { Banner, Button, SideSheet, Table, Tag } from '@coze-arch/coze-design';

import type { ColumnInfo, DatasourceTable } from '../types';
import { tr } from '../i18n';
import { datasourceApi } from '../api/datasource-api';

export interface TableSchemaDrawerProps {
  visible: boolean;
  tableId?: string;
  title?: string;
  onClose: () => void;
}

/**
 * Read-only drawer that introspects columns directly from the external database
 * in real time (no column schema snapshot is ever persisted).
 */
export const TableSchemaDrawer: React.FC<TableSchemaDrawerProps> = ({
  visible,
  tableId,
  title,
  onClose,
}) => {
  const [table, setTable] = useState<DatasourceTable | null>(null);
  const [columns, setColumns] = useState<ColumnInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');

  const load = useCallback(
    async (forceRefresh = false) => {
      if (!tableId) {
        return;
      }
      setLoading(true);
      setErrorMsg('');
      try {
        const resp = await datasourceApi.describeTable({
          table_id: tableId,
          force_refresh: forceRefresh,
        });
        setTable(resp.table);
        setColumns(resp.columns || []);
      } catch (e) {
        setErrorMsg((e as Error).message);
      } finally {
        setLoading(false);
      }
    },
    [tableId],
  );

  useEffect(() => {
    if (visible && tableId) {
      load(false);
    }
  }, [visible, tableId, load]);

  const headerTitle =
    title ||
    (table
      ? `${table.schema_name ? `${table.schema_name}.` : ''}${table.table_name}`
      : tr('表字段结构', 'Table Columns'));

  return (
    <SideSheet
      visible={visible}
      title={
        <div className="flex items-center justify-between w-full pr-[24px]">
          <span>
            {tr(
              `${headerTitle}（实时读取自业务库）`,
              `${headerTitle} (Live from external DB)`,
            )}
          </span>
          <Button
            color="primary"
            size="small"
            loading={loading}
            onClick={() => load(true)}
          >
            {tr('刷新', 'Refresh')}
          </Button>
        </div>
      }
      width={720}
      onCancel={onClose}
    >
      <div className="flex flex-col gap-[12px]">
        {errorMsg ? (
          <Banner
            type="danger"
            closeIcon={null}
            description={
              <div className="flex items-center justify-between gap-[12px]">
                <span>
                  {tr('获取实时表结构失败：', 'Failed to read live schema: ')}
                  {errorMsg}
                </span>
                <Button color="primary" size="small" onClick={() => load(true)}>
                  {tr('重试', 'Retry')}
                </Button>
              </div>
            }
          />
        ) : null}
        <Table
          tableProps={{
            size: 'small',
            loading,
            rowKey: 'name',
            pagination: false,
            dataSource: columns,
            columns: [
              {
                title: tr('字段名', 'Column'),
                dataIndex: 'name',
                render: (val: string, row: ColumnInfo) => (
                  <div className="flex items-center gap-[6px]">
                    <span className="font-mono text-[13px]">{val}</span>
                    {row.is_primary_key ? (
                      <Tag size="small" color="yellow">
                        PK
                      </Tag>
                    ) : null}
                  </div>
                ),
              },
              {
                title: tr('数据库原类型', 'DB Type'),
                dataIndex: 'raw_type',
                width: 150,
              },
              {
                title: tr('流程变量类型', 'Flow Type'),
                dataIndex: 'normalized_type',
                width: 120,
                render: (val: string) => <Tag size="small">{val}</Tag>,
              },
              {
                title: tr('可空', 'Nullable'),
                dataIndex: 'nullable',
                width: 72,
                render: (val: boolean) =>
                  val ? tr('是', 'Yes') : tr('否', 'No'),
              },
              {
                title: tr('说明', 'Comment'),
                dataIndex: 'comment',
                render: (val?: string) => vOrDash(val),
              },
            ],
          }}
        />
      </div>
    </SideSheet>
  );
};

const vOrDash = (val?: string) => val || '-';
