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
  type ColumnInfo,
  datasourceApi,
  type DatasourceTable,
} from '@newcoze-data/database-v2';
import { I18n, tr } from '@newcoze-arch/i18n';
import { Banner, Button, Select, Tag } from '@coze-arch/coze-design';

import { ExpressionEditor } from '@/nodes-v2/components/expression-editor';
import { useCurrentDatasourceRef } from '@/hooks';
import { useField, withField } from '@/form';

import styles from './index.module.less';

const Sql = () => {
  const { value, onChange, readonly, errors } = useField<string>();
  const ref = useCurrentDatasourceRef();
  const [helperOpen, setHelperOpen] = useState(false);
  const [tables, setTables] = useState<DatasourceTable[]>([]);
  const [selectedTableId, setSelectedTableId] = useState<string>('');
  const [columns, setColumns] = useState<ColumnInfo[]>([]);
  const [loadingCols, setLoadingCols] = useState(false);
  const [colError, setColError] = useState('');

  useEffect(() => {
    if (!helperOpen || !ref?.connectionID) {
      return;
    }
    datasourceApi
      .listTables({ connection_id: ref.connectionID })
      .then(resp => setTables(resp.tables || []))
      .catch(() => setTables([]));
  }, [helperOpen, ref?.connectionID]);

  useEffect(() => {
    if (!helperOpen || !selectedTableId) {
      setColumns([]);
      return;
    }
    setLoadingCols(true);
    setColError('');
    datasourceApi
      .describeTable({ table_id: selectedTableId })
      .then(resp => setColumns(resp.columns || []))
      .catch(e => {
        setColumns([]);
        setColError((e as Error).message);
      })
      .finally(() => setLoadingCols(false));
  }, [helperOpen, selectedTableId]);

  const insertToken = (token: string) => {
    if (readonly) {
      return;
    }
    onChange(`${value || ''}${token}`);
  };

  return (
    <div className={styles.container}>
      {ref?.connectionID ? (
        <div className="mb-[8px] flex flex-col gap-[6px]">
          <div className="flex items-center justify-between">
            <Button
              size="small"
              theme="borderless"
              onClick={() => setHelperOpen(v => !v)}
            >
              {helperOpen
                ? tr('收起表结构速查', 'Hide Table Schema Reference')
                : tr(
                    '查看表结构与字段速查（点击列名可快捷插入）',
                    'Browse Table & Column Reference (Click Column to Insert)',
                  )}
            </Button>
          </div>
          {helperOpen ? (
            <div className="border border-solid coz-stroke-primary rounded-[6px] p-[8px] flex flex-col gap-[6px]">
              <Select
                size="small"
                placeholder={tr(
                  '选择已勾选的表查看字段名与类型...',
                  'Select an enabled table to inspect columns...',
                )}
                value={selectedTableId || undefined}
                onChange={v => setSelectedTableId(String(v || ''))}
                optionList={tables.map(t => ({
                  label: `${t.schema_name ? `${t.schema_name}.` : ''}${t.table_name}`,
                  value: t.id,
                }))}
                className="w-full"
              />
              {colError ? (
                <div className="text-[12px] text-red-500">{colError}</div>
              ) : null}
              {loadingCols ? (
                <div className="text-[12px] coz-fg-secondary">
                  {tr('加载列结构中...', 'Loading columns...')}
                </div>
              ) : columns.length > 0 ? (
                <div className="flex flex-wrap gap-[4px]">
                  {columns.map(c => (
                    <Tag
                      key={c.name}
                      size="small"
                      className="cursor-pointer font-mono"
                      onClick={() => insertToken(c.name)}
                    >
                      {c.name} ({c.raw_type})
                    </Tag>
                  ))}
                </div>
              ) : null}
            </div>
          ) : null}
        </div>
      ) : null}

      <ExpressionEditor
        value={value}
        onChange={e => onChange(e)}
        readonly={readonly}
        isError={Boolean(errors?.length)}
        placeholder={I18n.t('workflow_240218_12')}
        name={'/sql'}
      />

      <Banner
        className="mt-[8px]"
        type="info"
        closeIcon={null}
        description={tr(
          'SQL 中的 {{变量名}} 在执行时会自动转为数据库参数化绑定，防止拼接注入风险。自定义 SQL 可访问所选数据库连接账号权限范围内的任意表与视图。',
          'All {{variable}} references in SQL are bound as parameterized placeholders at runtime to prevent SQL injection. Custom SQL can access any table or view permitted by the database connection credentials.',
        )}
      />
    </div>
  );
};

export const SqlField = withField(Sql);
