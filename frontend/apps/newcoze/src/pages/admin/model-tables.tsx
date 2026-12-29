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

import { tr } from '@newcoze-arch/i18n';
import { Button, Table, Tag } from '@coze-arch/coze-design';

import type { ModelGroupRecord, ModelRecord } from './model-types';

export const ModelGroupsTable = ({
  loading,
  groups,
  onEdit,
  onDelete,
}: {
  loading: boolean;
  groups: ModelGroupRecord[];
  onEdit: (g: ModelGroupRecord) => void;
  onDelete: (g: ModelGroupRecord) => void;
}) => (
  <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[12px]">
    <Table
      tableProps={{
        loading,
        dataSource: groups,
        rowKey: 'id',
        pagination: false,
        columns: [
          {
            title: tr('分组名称', 'Group Name'),
            width: 240,
            render: (_: unknown, g: ModelGroupRecord) => (
              <div className="flex flex-col gap-[2px]">
                <span className="font-medium coz-fg-plus">{g.name}</span>
                {g.description ? (
                  <span className="text-[12px] coz-fg-secondary">
                    {g.description}
                  </span>
                ) : null}
              </div>
            ),
          },
          {
            title: tr(
              '主备调用顺序（限流 / 故障自动切换）',
              'Failover Order (Auto-Switch on Rate Limit / Failure)',
            ),
            render: (_: unknown, g: ModelGroupRecord) => (
              <div className="flex flex-wrap items-center gap-[6px]">
                {(g.models || []).map((m, idx) => (
                  <div
                    key={`${g.id}-${m.id}-${idx}`}
                    className="flex items-center gap-[6px]"
                  >
                    {idx > 0 ? (
                      <span className="text-[12px] coz-fg-dim">→</span>
                    ) : null}
                    <Tag
                      color={m.deleted ? 'red' : idx === 0 ? 'blue' : 'grey'}
                      size="small"
                    >
                      {idx === 0
                        ? tr('主', 'Primary')
                        : tr(`备${idx}`, `Backup ${idx}`)}{' '}
                      · {m.name}
                      {m.deleted ? tr(' (已删除)', ' (deleted)') : ''}
                    </Tag>
                  </div>
                ))}
              </div>
            ),
          },
          {
            title: tr('模型数', 'Models'),
            width: 100,
            render: (_: unknown, g: ModelGroupRecord) =>
              tr(
                `${g.model_ids?.length || 0} 个`,
                `${g.model_ids?.length || 0}`,
              ),
          },
          {
            title: tr('操作', 'Actions'),
            align: 'left',
            width: 160,
            render: (_: unknown, g: ModelGroupRecord) => (
              <div className="flex items-center gap-[8px]">
                <Button size="small" onClick={() => onEdit(g)}>
                  {tr('编辑', 'Edit')}
                </Button>
                <Button
                  size="small"
                  theme="borderless"
                  type="danger"
                  onClick={() => onDelete(g)}
                >
                  {tr('删除', 'Delete')}
                </Button>
              </div>
            ),
          },
        ],
      }}
    />
  </div>
);

export const UnderlyingModelsTable = ({
  loading,
  rows,
  groupsByModelId,
  onEdit,
  onDelete,
}: {
  loading: boolean;
  rows: ModelRecord[];
  groupsByModelId: Map<string, string[]>;
  onEdit: (m: ModelRecord) => void;
  onDelete: (m: ModelRecord) => void;
}) => (
  <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[12px]">
    <Table
      tableProps={{
        loading,
        dataSource: rows,
        rowKey: 'id',
        pagination: false,
        columns: [
          { title: tr('显示名称', 'Display Name'), dataIndex: 'name' },
          {
            title: tr('接口格式', 'API Format'),
            render: (_: unknown, r: ModelRecord) => (
              <Tag color="blue" size="small">
                {r.display_name || `Class ${r.model_class}`}
              </Tag>
            ),
          },
          {
            title: tr('模型 ID', 'Model ID'),
            render: (_: unknown, r: ModelRecord) =>
              r.connection?.base_conn_info?.model || '-',
          },
          {
            title: 'Base URL',
            render: (_: unknown, r: ModelRecord) =>
              r.connection?.base_conn_info?.base_url || '-',
          },
          {
            title: tr('所属分组', 'Model Groups'),
            render: (_: unknown, r: ModelRecord) => {
              const names = groupsByModelId.get(r.id) || [];
              if (names.length === 0) {
                return (
                  <span className="text-[12px] coz-fg-dim">
                    {tr('未加入分组', 'Ungrouped')}
                  </span>
                );
              }
              return (
                <div className="flex flex-wrap gap-[4px]">
                  {names.map(n => (
                    <Tag key={n} size="small" color="cyan">
                      {n}
                    </Tag>
                  ))}
                </div>
              );
            },
          },
          {
            title: tr('操作', 'Actions'),
            align: 'left',
            width: 160,
            render: (_: unknown, r: ModelRecord) => (
              <div className="flex items-center gap-[8px]">
                <Button size="small" onClick={() => onEdit(r)}>
                  {tr('编辑', 'Edit')}
                </Button>
                <Button
                  size="small"
                  theme="borderless"
                  type="danger"
                  onClick={() => onDelete(r)}
                >
                  {tr('删除', 'Delete')}
                </Button>
              </div>
            ),
          },
        ],
      }}
    />
  </div>
);
