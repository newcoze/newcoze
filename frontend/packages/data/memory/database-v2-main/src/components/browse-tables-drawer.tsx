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

import React, { useCallback, useEffect, useMemo, useState } from 'react';

import {
  Banner,
  Button,
  Input,
  SideSheet,
  Table,
  Tag,
  Toast,
} from '@coze-arch/coze-design';

import type { BrowseTableItem } from '../types';
import { datasourceApi } from '../api/datasource-api';
import { tr } from '../i18n';

export interface BrowseTablesDrawerProps {
  visible: boolean;
  connectionId: string;
  defaultSchema?: string;
  onClose: () => void;
  onAdded: () => void;
}

export const BrowseTablesDrawer: React.FC<BrowseTablesDrawerProps> = ({
  visible,
  connectionId,
  defaultSchema = '',
  onClose,
  onAdded,
}) => {
  const [schema, setSchema] = useState(defaultSchema);
  const [keyword, setKeyword] = useState('');
  const [tables, setTables] = useState<BrowseTableItem[]>([]);
  const [selectedKeys, setSelectedKeys] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');

  const load = useCallback(async () => {
    if (!connectionId) {
      return;
    }
    setLoading(true);
    setErrorMsg('');
    try {
      const resp = await datasourceApi.browseTables({
        connection_id: connectionId,
        schema_name: schema.trim() || undefined,
      });
      setTables(resp.tables || []);
      setSelectedKeys([]);
    } catch (e) {
      setErrorMsg((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [connectionId, schema]);

  useEffect(() => {
    if (visible) {
      setSchema(defaultSchema);
      setKeyword('');
      load();
    }
  }, [visible, defaultSchema, load]);

  const filtered = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    if (!kw) {
      return tables;
    }
    return tables.filter(
      t =>
        t.table_name.toLowerCase().includes(kw) ||
        t.schema_name.toLowerCase().includes(kw),
    );
  }, [tables, keyword]);

  const rowKey = (t: BrowseTableItem) => `${t.schema_name}.${t.table_name}`;

  const handleConfirm = async () => {
    if (selectedKeys.length === 0) {
      onClose();
      return;
    }
    const chosen = tables.filter(
      t => !t.is_selected && selectedKeys.includes(rowKey(t)),
    );
    if (chosen.length === 0) {
      onClose();
      return;
    }
    setSubmitting(true);
    try {
      await datasourceApi.selectTables({
        connection_id: connectionId,
        tables: chosen.map(t => ({
          schema_name: t.schema_name,
          table_name: t.table_name,
          description: t.comment || '',
        })),
      });
      Toast.success(
        tr(
          `已授权 ${chosen.length} 张表`,
          `Authorized ${chosen.length} tables`,
        ),
      );
      onAdded();
      onClose();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <SideSheet
      visible={visible}
      title={tr(
        '从业务库勾选授权表 / 视图',
        'Authorize Tables / Views from External DB',
      )}
      width={720}
      onCancel={onClose}
      footer={
        <div className="flex items-center justify-end gap-[8px]">
          <Button color="primary" onClick={onClose}>
            {tr('取消', 'Cancel')}
          </Button>
          <Button
            color="hgltplus"
            className="nc-btn-primary"
            loading={submitting}
            disabled={selectedKeys.length === 0}
            onClick={handleConfirm}
          >
            {tr('确认授权', 'Authorize')}
            {selectedKeys.length > 0 ? ` (${selectedKeys.length})` : ''}
          </Button>
        </div>
      }
    >
      <div className="flex flex-col gap-[12px]">
        <div className="flex items-center gap-[8px]">
          <Input
            value={schema}
            onChange={setSchema}
            placeholder={tr(
              'Schema（留空使用默认）',
              'Schema (blank for default)',
            )}
            className="w-[200px]"
          />
          <Button color="primary" loading={loading} onClick={load}>
            {tr('读取表列表', 'Load Tables')}
          </Button>
          <Input
            value={keyword}
            onChange={setKeyword}
            placeholder={tr('按表名过滤...', 'Filter table names...')}
            className="flex-1"
            showClear
          />
        </div>

        {errorMsg ? (
          <Banner type="danger" closeIcon={null} description={errorMsg} />
        ) : null}

        <Table
          tableProps={{
            size: 'small',
            loading,
            rowKey: (r: BrowseTableItem) => rowKey(r),
            dataSource: filtered,
            pagination: { pageSize: 20 },
            rowSelection: {
              selectedRowKeys: selectedKeys,
              onChange: keys => setSelectedKeys((keys || []).map(String)),
              getCheckboxProps: (r: BrowseTableItem) => ({
                disabled: r.is_selected,
              }),
            },
            columns: [
              {
                title: tr('表名', 'Table'),
                render: (_: unknown, r: BrowseTableItem) => (
                  <div className="flex items-center gap-[8px]">
                    <span className="font-mono text-[13px]">
                      {r.schema_name ? `${r.schema_name}.` : ''}
                      {r.table_name}
                    </span>
                    <Tag size="small">{r.table_type}</Tag>
                    {r.is_selected ? (
                      <Tag size="small" color="green">
                        {tr('已授权', 'Authorized')}
                      </Tag>
                    ) : null}
                  </div>
                ),
              },
              {
                title: tr('备注', 'Comment'),
                dataIndex: 'comment',
                render: (v?: string) => v || '-',
              },
            ],
          }}
        />
      </div>
    </SideSheet>
  );
};
