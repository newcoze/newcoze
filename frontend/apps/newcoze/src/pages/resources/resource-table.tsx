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

/* eslint-disable @newcoze-arch/max-line-per-function */
import { Avatar, Button, Table, Tag, Typography } from '@coze-arch/coze-design';

export interface ResourceListItem {
  res_id: string;
  res_type: number;
  res_sub_type: number;
  space_id: string;
  name: string;
  description: string;
  icon_uri: string;
  icon_url: string;
  publish_status: number;
  biz_status: number;
  creator_id: string;
  creator_name: string;
  creator_avatar: string;
  is_starred: boolean;
  starred_at_ms: number;
  starred_by: string;
  group_id: string;
  group_name: string;
  db_type?: string;
  host?: string;
  port?: number;
  database_name?: string;
  table_count?: number;
  endpoint?: string;
  transport?: string;
  tool_count?: number;
  slug?: string;
  latest_version?: string;
  file_count?: number;
  used_bytes?: number;
  quota_bytes?: number;
  created_at: number;
  updated_at: number;
}

/** Star / favorite toggle used by every resource list. */
export const StarToggleButton = ({
  isStarred,
  disabled,
  onToggle,
}: {
  isStarred: boolean;
  disabled?: boolean;
  onToggle: () => void;
}) => (
  <button
    type="button"
    disabled={disabled}
    title={
      disabled
        ? '当前为只读成员，无法修改收藏状态'
        : isStarred
          ? '取消收藏（工作空间内共享）'
          : '添加收藏（置顶显示）'
    }
    onClick={e => {
      e.stopPropagation();
      onToggle();
    }}
    className={[
      'w-[28px] h-[28px] rounded-[6px] border-0 bg-transparent flex items-center justify-center text-[16px] transition-colors',
      disabled
        ? 'cursor-not-allowed opacity-40'
        : 'cursor-pointer hover:coz-mg-secondary-hovered',
      isStarred ? 'text-amber-500' : 'coz-fg-dim',
    ].join(' ')}
    data-testid="resource-star-toggle"
  >
    {isStarred ? '★' : '☆'}
  </button>
);

const formatUpdatedAt = (updatedAt: number) =>
  new Date(updatedAt > 1e12 ? updatedAt : updatedAt * 1000).toLocaleDateString(
    'zh-CN',
  );

export interface ResourceTableProps {
  items: ResourceListItem[];
  loading: boolean;
  page: number;
  pageSize: number;
  total: number;
  /** Whether the resource type has a publish state. */
  hasPublishFilter: boolean;
  canEdit: boolean;
  kind?: string;
  onPageChange: (page: number) => void;
  onOpenItem: (item: ResourceListItem) => void;
  onToggleStar: (item: ResourceListItem) => void;
  onOpenGroupPicker: (item: ResourceListItem) => void;
  onEdit?: (item: ResourceListItem) => void;
  onDelete: (item: ResourceListItem) => void;
}

/**
 * Table view of the resource list. One row per resource, with the group
 * badge, the publish state, the owner and the last update time, plus the
 * inline actions (favorite / delete). Clicking a row opens the resource.
 */
export const ResourceTable = ({
  items,
  loading,
  page,
  pageSize,
  total,
  hasPublishFilter,
  canEdit,
  kind,
  onPageChange,
  onOpenItem,
  onToggleStar,
  onOpenGroupPicker,
  onEdit,
  onDelete,
}: ResourceTableProps) => {
  const isDatabase = kind === 'databases';
  const isKnowledge = kind === 'knowledge';
  const isMCP = kind === 'mcp';
  const isSkill = kind === 'skills';
  const isFiles = kind === 'files';
  const formatBytes = (b?: number) => {
    const v = b ?? 0;
    if (v < 1024) {
      return `${v} B`;
    }
    if (v < 1024 * 1024) {
      return `${(v / 1024).toFixed(1)} KB`;
    }
    return `${(v / (1024 * 1024)).toFixed(1)} MB`;
  };
  const dbLabel = (t?: string) => {
    switch (t) {
      case 'postgres':
        return 'PostgreSQL';
      case 'mysql':
        return 'MySQL';
      case 'sqlserver':
        return 'SQL Server';
      case 'oracle':
        return 'Oracle';
      default:
        return t || '-';
    }
  };
  return (
    <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[12px]">
      <Table
        tableProps={{
          loading,
          dataSource: items,
          rowKey: 'res_id',
          pagination: {
            currentPage: page,
            pageSize,
            total,
            onPageChange,
          },
          onRow: (record: ResourceListItem) => ({
            onClick: () => onOpenItem(record),
            className: 'cursor-pointer',
          }),
          columns: [
            {
              title: '名称',
              render: (_: unknown, r: ResourceListItem) => (
                <div className="flex items-center gap-[10px] min-w-0">
                  <Avatar
                    src={r.icon_url}
                    className="w-[32px] h-[32px] rounded-[6px] shrink-0"
                  >
                    {(r.name || '?').slice(0, 1).toUpperCase()}
                  </Avatar>
                  <div className="min-w-0">
                    <Typography.Text
                      ellipsis={{ showTooltip: true, rows: 1 }}
                      className="font-medium block"
                    >
                      {r.name}
                      {isDatabase && r.db_type ? (
                        <Tag size="small" color="blue" className="ml-[6px]">
                          {dbLabel(r.db_type)}
                        </Tag>
                      ) : null}
                      {isKnowledge ? (
                        <Tag
                          size="small"
                          color={r.res_sub_type === 1 ? 'purple' : 'blue'}
                          className="ml-[6px]"
                        >
                          {r.res_sub_type === 1 ? '外部' : '自建'}
                        </Tag>
                      ) : null}
                      {isMCP ? (
                        <Tag size="small" color="blue" className="ml-[6px]">
                          {r.transport === 'sse' ? 'SSE' : 'Streamable HTTP'}
                        </Tag>
                      ) : null}
                      {isSkill && r.slug ? (
                        <Tag size="small" color="purple" className="ml-[6px]">
                          {r.slug}
                        </Tag>
                      ) : null}
                      {isSkill && r.latest_version ? (
                        <Tag size="small" color="cyan" className="ml-[4px]">
                          v{r.latest_version.replace(/^v/i, '')}
                        </Tag>
                      ) : null}
                      {isFiles && r.slug ? (
                        <Tag size="small" color="blue" className="ml-[6px]">
                          /workspace/{r.slug}
                        </Tag>
                      ) : null}
                    </Typography.Text>
                    <div className="text-[12px] coz-fg-dim truncate">
                      {isDatabase && r.host
                        ? `${r.host}:${r.port}/${r.database_name}`
                        : isMCP && r.endpoint
                          ? r.endpoint
                          : r.description || '暂无描述'}
                    </div>
                  </div>
                </div>
              ),
            },
            {
              title: '分组',
              width: 140,
              render: (_: unknown, r: ResourceListItem) => (
                <span
                  onClick={e => {
                    e.stopPropagation();
                    onOpenGroupPicker(r);
                  }}
                  className={[
                    'inline-block max-w-[120px] truncate px-[6px] py-[1px] rounded-[4px] cursor-pointer',
                    r.group_id && r.group_id !== '0'
                      ? 'bg-[#2B5CFF]/10 text-[#2B5CFF] hover:bg-[#2B5CFF]/20'
                      : 'coz-bg-secondary coz-fg-secondary hover:coz-mg-secondary-hovered',
                  ].join(' ')}
                  data-testid={`resource-group-badge-${r.res_id}`}
                  title={
                    r.group_id && r.group_id !== '0'
                      ? `分组：${r.group_name}（点击修改）`
                      : '未分组（点击加入分组）'
                  }
                >
                  {r.group_id && r.group_id !== '0' ? r.group_name : '未分组'}
                </span>
              ),
            },
            {
              title: isDatabase
                ? '已选表'
                : isMCP
                  ? '工具 / 状态'
                  : isSkill
                    ? '文件 / 状态'
                    : isFiles
                      ? '文件 / 用量'
                      : '状态',
              width: isMCP || isSkill || isFiles ? 160 : 90,
              render: (_: unknown, r: ResourceListItem) =>
                isDatabase ? (
                  <span className="text-[13px] coz-fg-secondary">
                    {r.table_count ?? r.biz_status ?? 0} 张
                  </span>
                ) : isMCP ? (
                  <div className="flex items-center gap-[6px]">
                    <span className="text-[13px] coz-fg-secondary">
                      {r.tool_count ?? 0} 个
                    </span>
                    <Tag
                      color={r.biz_status === 1 ? 'green' : 'grey'}
                      size="small"
                    >
                      {r.biz_status === 1 ? '已启用' : '已停用'}
                    </Tag>
                  </div>
                ) : isSkill ? (
                  <div className="flex items-center gap-[6px]">
                    <span className="text-[13px] coz-fg-secondary">
                      {r.file_count ?? 1} 文件
                    </span>
                    <Tag
                      color={
                        r.biz_status === 2
                          ? 'green'
                          : r.biz_status === 3
                            ? 'orange'
                            : 'grey'
                      }
                      size="small"
                    >
                      {r.biz_status === 2
                        ? '已发布'
                        : r.biz_status === 3
                          ? '已下架'
                          : '草稿'}
                    </Tag>
                  </div>
                ) : isFiles ? (
                  <div className="flex items-center gap-[6px]">
                    <span className="text-[13px] coz-fg-secondary">
                      {r.file_count ?? 0} 文件
                    </span>
                    <Tag color="grey" size="small">
                      {formatBytes(r.used_bytes)}
                    </Tag>
                  </div>
                ) : hasPublishFilter ? (
                  <Tag
                    color={r.publish_status === 2 ? 'green' : 'grey'}
                    size="small"
                  >
                    {r.publish_status === 2 ? '已发布' : '未发布'}
                  </Tag>
                ) : (
                  <span className="coz-fg-dim text-[12px]">—</span>
                ),
            },
            {
              title: '创建者',
              width: 130,
              render: (_: unknown, r: ResourceListItem) => (
                <span className="text-[13px]">
                  {r.creator_name || r.creator_id}
                </span>
              ),
            },
            {
              title: '更新时间',
              width: 120,
              render: (_: unknown, r: ResourceListItem) => (
                <span className="text-[13px] coz-fg-secondary">
                  {formatUpdatedAt(r.updated_at)}
                </span>
              ),
            },
            {
              title: '操作',
              align: 'left',
              width: isDatabase ? 160 : 120,
              render: (_: unknown, r: ResourceListItem) => (
                <div
                  className="flex items-center gap-[4px]"
                  onClick={e => e.stopPropagation()}
                >
                  <StarToggleButton
                    isStarred={r.is_starred}
                    disabled={!canEdit}
                    onToggle={() => onToggleStar(r)}
                  />
                  {isDatabase && canEdit && onEdit ? (
                    <Button
                      size="small"
                      theme="borderless"
                      onClick={() => onEdit(r)}
                    >
                      编辑
                    </Button>
                  ) : null}
                  {canEdit ? (
                    <Button
                      size="small"
                      theme="borderless"
                      type="danger"
                      onClick={() => onDelete(r)}
                    >
                      删除
                    </Button>
                  ) : null}
                </div>
              ),
            },
          ],
        }}
      />
    </div>
  );
};
