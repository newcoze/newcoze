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
            title: '分组名称',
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
            title: '主备调用顺序（失败自动接力）',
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
                      {idx === 0 ? '主' : `备${idx}`} · {m.name}
                      {m.deleted ? ' (已删除)' : ''}
                    </Tag>
                  </div>
                ))}
              </div>
            ),
          },
          {
            title: '模型数',
            width: 90,
            render: (_: unknown, g: ModelGroupRecord) =>
              `${g.model_ids?.length || 0} 个`,
          },
          {
            title: '操作',
            align: 'left',
            width: 150,
            render: (_: unknown, g: ModelGroupRecord) => (
              <div className="flex items-center gap-[8px]">
                <Button size="small" onClick={() => onEdit(g)}>
                  编辑
                </Button>
                <Button
                  size="small"
                  theme="borderless"
                  type="danger"
                  onClick={() => onDelete(g)}
                >
                  删除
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
          { title: '名称', dataIndex: 'name' },
          {
            title: '接口协议',
            render: (_: unknown, r: ModelRecord) => (
              <Tag color="blue" size="small">
                {r.display_name || `Class ${r.model_class}`}
              </Tag>
            ),
          },
          {
            title: '模型 ID',
            render: (_: unknown, r: ModelRecord) =>
              r.connection?.base_conn_info?.model || '-',
          },
          {
            title: 'Base URL',
            render: (_: unknown, r: ModelRecord) =>
              r.connection?.base_conn_info?.base_url || '-',
          },
          {
            title: '所属分组',
            render: (_: unknown, r: ModelRecord) => {
              const names = groupsByModelId.get(r.id) || [];
              if (names.length === 0) {
                return <span className="text-[12px] coz-fg-dim">未分组</span>;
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
            title: '操作',
            align: 'left',
            width: 150,
            render: (_: unknown, r: ModelRecord) => (
              <div className="flex items-center gap-[8px]">
                <Button size="small" onClick={() => onEdit(r)}>
                  编辑
                </Button>
                <Button
                  size="small"
                  theme="borderless"
                  type="danger"
                  onClick={() => onDelete(r)}
                >
                  删除
                </Button>
              </div>
            ),
          },
        ],
      }}
    />
  </div>
);
