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
import { isEnLocale, tr } from '@newcoze-arch/i18n';
import {
  type ResourceIconKind,
  ResourceObjectIcon,
} from '@newcoze-arch/bot-icons';
import { IconCozStar, IconCozStarFill } from '@coze-arch/coze-design/icons';
import { Button, Table, Tag, Typography } from '@coze-arch/coze-design';

const toResourceIconKind = (kind?: string): ResourceIconKind => {
  switch (kind) {
    case 'chatflows':
    case 'workflows':
    case 'knowledge':
    case 'mcp':
    case 'skills':
    case 'files':
    case 'databases':
      return kind;
    default:
      return 'workflows';
  }
};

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
        ? tr(
            '当前为只读成员，无法修改空间收藏状态',
            'Read-only members cannot change workspace stars',
          )
        : isStarred
          ? tr(
              '取消收藏（全空间成员共享置顶）',
              'Remove star (shared across this workspace)',
            )
          : tr(
              '添加收藏（对空间内所有成员置顶显示）',
              'Star (pinned to top for everyone in this workspace)',
            )
    }
    onClick={e => {
      e.stopPropagation();
      onToggle();
    }}
    className={[
      'w-[24px] h-[24px] rounded-[6px] border-0 bg-transparent flex items-center justify-center text-[16px] transition-colors',
      disabled
        ? 'cursor-not-allowed opacity-40'
        : 'cursor-pointer hover:coz-mg-secondary-hovered',
      isStarred ? 'text-amber-500' : 'coz-fg-dim',
    ].join(' ')}
    data-testid="resource-star-toggle"
  >
    {isStarred ? <IconCozStarFill /> : <IconCozStar />}
  </button>
);

const formatUpdatedAt = (updatedAt: number) =>
  new Date(updatedAt > 1e12 ? updatedAt : updatedAt * 1000).toLocaleDateString(
    isEnLocale() ? 'en-US' : 'zh-CN',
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
    <div className="nc-resource-table coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[12px]">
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
              title: tr('名称', 'Name'),
              render: (_: unknown, r: ResourceListItem) => (
                <div className="flex items-center gap-[10px] min-w-0">
                  <ResourceObjectIcon
                    kind={toResourceIconKind(kind)}
                    iconUri={r.icon_uri}
                    iconUrl={r.icon_url}
                    size={32}
                    alt={r.name}
                  />
                  <div className="min-w-0">
                    <div className="flex items-center min-w-0">
                      <Typography.Text
                        ellipsis={{ showTooltip: true, rows: 1 }}
                        className="font-medium text-[13px] leading-[20px] coz-fg-plus min-w-0"
                      >
                        {r.name}
                      </Typography.Text>
                      {isDatabase && r.db_type ? (
                        <Tag
                          size="small"
                          color="blue"
                          className="ml-[6px] shrink-0"
                        >
                          {dbLabel(r.db_type)}
                        </Tag>
                      ) : null}
                      {isKnowledge ? (
                        <Tag
                          size="small"
                          color={r.res_sub_type === 1 ? 'purple' : 'blue'}
                          className="ml-[6px] shrink-0"
                        >
                          {r.res_sub_type === 1
                            ? tr('外部', 'External')
                            : tr('自建', 'Built-in')}
                        </Tag>
                      ) : null}
                      {isMCP ? (
                        <Tag
                          size="small"
                          color="blue"
                          className="ml-[6px] shrink-0"
                        >
                          {r.transport === 'sse' ? 'SSE' : 'Streamable HTTP'}
                        </Tag>
                      ) : null}
                      {isSkill && r.slug ? (
                        <Tag
                          size="small"
                          color="purple"
                          className="ml-[6px] shrink-0"
                        >
                          {r.slug}
                        </Tag>
                      ) : null}
                      {isSkill && r.latest_version ? (
                        <Tag
                          size="small"
                          color="cyan"
                          className="ml-[4px] shrink-0"
                        >
                          v{r.latest_version.replace(/^v/i, '')}
                        </Tag>
                      ) : null}
                      {isFiles && r.slug ? (
                        <Tag
                          size="small"
                          color="blue"
                          className="ml-[6px] shrink-0"
                        >
                          /workspace/{r.slug}
                        </Tag>
                      ) : null}
                    </div>
                    {isSkill ? (
                      <div
                        className="flex items-center flex-wrap gap-[10px] text-[12px] leading-[18px] mt-[4px] coz-fg-secondary"
                        data-testid={`skill-slug-version-${r.res_id}`}
                      >
                        {r.slug ? (
                          <span className="font-mono select-all">
                            slug: {r.slug}
                          </span>
                        ) : null}
                        {r.latest_version ? (
                          <span>
                            {tr('版本', 'Version')}: v
                            {r.latest_version.replace(/^v/i, '')}
                          </span>
                        ) : null}
                        <span>
                          {r.biz_status === 2
                            ? tr('已发布', 'Published')
                            : r.biz_status === 3
                              ? tr('已下线', 'Offline')
                              : tr('草稿', 'Draft')}
                        </span>
                      </div>
                    ) : null}
                    <div className="text-[12px] leading-[18px] font-normal coz-fg-dim truncate mt-[2px]">
                      {isDatabase && r.host
                        ? `${r.host}:${r.port}/${r.database_name}`
                        : isMCP && r.endpoint
                          ? r.endpoint
                          : r.description || tr('暂无描述', 'No description')}
                    </div>
                  </div>
                </div>
              ),
            },
            {
              title: tr('分组', 'Group'),
              width: 140,
              render: (_: unknown, r: ResourceListItem) => (
                <span
                  onClick={e => {
                    e.stopPropagation();
                    onOpenGroupPicker(r);
                  }}
                  className={[
                    'inline-flex items-center max-w-[120px] truncate h-[22px] px-[8px] text-[12px] font-normal rounded-[4px] cursor-pointer',
                    r.group_id && r.group_id !== '0'
                      ? 'bg-[#2B5CFF]/10 text-[#2B5CFF] hover:bg-[#2B5CFF]/20'
                      : 'coz-bg-secondary coz-fg-secondary hover:coz-mg-secondary-hovered',
                  ].join(' ')}
                  data-testid={`resource-group-badge-${r.res_id}`}
                  title={
                    r.group_id && r.group_id !== '0'
                      ? tr(
                          `分组：${r.group_name}（点击修改）`,
                          `Group: ${r.group_name} (click to change)`,
                        )
                      : tr(
                          '未分组（点击加入分组）',
                          'Ungrouped (click to assign)',
                        )
                  }
                >
                  {r.group_id && r.group_id !== '0'
                    ? r.group_name
                    : tr('未分组', 'Ungrouped')}
                </span>
              ),
            },
            {
              title: isDatabase
                ? tr('已授权表', 'Authorized Tables')
                : isMCP
                  ? tr('工具 / 状态', 'Tools / Status')
                  : isSkill
                    ? tr('文件 / 状态', 'Files / Status')
                    : isFiles
                      ? tr('文件 / 用量', 'Files / Usage')
                      : tr('线上状态', 'Status'),
              width: isMCP || isSkill || isFiles ? 160 : 110,
              render: (_: unknown, r: ResourceListItem) =>
                isDatabase ? (
                  <span className="text-[13px] coz-fg-secondary">
                    {tr(
                      `${r.table_count ?? r.biz_status ?? 0} 张`,
                      `${r.table_count ?? r.biz_status ?? 0}`,
                    )}
                  </span>
                ) : isMCP ? (
                  <div className="flex items-center gap-[6px]">
                    <span className="text-[13px] coz-fg-secondary">
                      {tr(
                        `${r.tool_count ?? 0} 个`,
                        `${r.tool_count ?? 0} tools`,
                      )}
                    </span>
                    <Tag
                      color={r.biz_status === 1 ? 'green' : 'grey'}
                      size="small"
                    >
                      {r.biz_status === 1
                        ? tr('已启用', 'Enabled')
                        : tr('已停用', 'Disabled')}
                    </Tag>
                  </div>
                ) : isSkill ? (
                  <div className="flex items-center gap-[6px]">
                    <span className="text-[13px] coz-fg-secondary">
                      {tr(
                        `${r.file_count ?? 1} 文件`,
                        `${r.file_count ?? 1} files`,
                      )}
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
                        ? tr('已发布', 'Published')
                        : r.biz_status === 3
                          ? tr('已下架', 'Unlisted')
                          : tr('草稿', 'Draft')}
                    </Tag>
                  </div>
                ) : isFiles ? (
                  <div className="flex items-center gap-[6px]">
                    <span className="text-[13px] coz-fg-secondary">
                      {tr(
                        `${r.file_count ?? 0} 文件`,
                        `${r.file_count ?? 0} files`,
                      )}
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
                    {r.publish_status === 2
                      ? tr('已发布', 'Published')
                      : tr('未发布', 'Draft')}
                  </Tag>
                ) : (
                  <span className="coz-fg-dim text-[12px]">—</span>
                ),
            },
            {
              title: tr('创建者', 'Creator'),
              width: 130,
              render: (_: unknown, r: ResourceListItem) => (
                <span className="text-[13px] font-normal coz-fg-secondary">
                  {r.creator_name || r.creator_id}
                </span>
              ),
            },
            {
              title: tr('更新时间', 'Updated'),
              width: 120,
              render: (_: unknown, r: ResourceListItem) => (
                <span className="text-[13px] coz-fg-secondary">
                  {formatUpdatedAt(r.updated_at)}
                </span>
              ),
            },
            {
              title: tr('操作', 'Actions'),
              align: 'left',
              width: isDatabase ? 160 : 120,
              render: (_: unknown, r: ResourceListItem) => (
                <div
                  className="flex items-center gap-[6px]"
                  onClick={e => e.stopPropagation()}
                >
                  <StarToggleButton
                    isStarred={r.is_starred}
                    disabled={!canEdit}
                    onToggle={() => onToggleStar(r)}
                  />
                  {isDatabase && canEdit && onEdit ? (
                    <Button
                      color="secondary"
                      size="small"
                      theme="borderless"
                      onClick={() => onEdit(r)}
                    >
                      {tr('编辑', 'Edit')}
                    </Button>
                  ) : null}
                  {canEdit ? (
                    <Button
                      size="small"
                      color="redhglt"
                      onClick={() => onDelete(r)}
                    >
                      {tr('删除', 'Delete')}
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
