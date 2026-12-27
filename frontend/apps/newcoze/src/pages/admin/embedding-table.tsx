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

import { Button, Popconfirm, Table, Tag } from '@coze-arch/coze-design';

import {
  EMBEDDING_PROVIDER_MAP,
  getProfileDisplayName,
  getTotalRefCount,
} from './embedding-types';
import type { EmbeddingProfileRecord } from './api';

interface EmbeddingProfilesTableProps {
  loading: boolean;
  profiles: EmbeddingProfileRecord[];
  onSetDefault: (p: EmbeddingProfileRecord) => void;
  onEdit: (p: EmbeddingProfileRecord) => void;
  onDelete: (p: EmbeddingProfileRecord) => void;
  onViewReferences: (p: EmbeddingProfileRecord) => void;
}

const renderRefCell = (
  p: EmbeddingProfileRecord,
  onViewReferences: (p: EmbeddingProfileRecord) => void,
) => {
  const total = getTotalRefCount(p);
  if (total === 0) {
    return (
      <Tag color="grey" size="small">
        未引用
      </Tag>
    );
  }
  const parts: string[] = [];
  if (p.knowledge_count > 0) {
    parts.push(`${p.knowledge_count} 知识库`);
  }
  if (p.active_release_count > 0) {
    parts.push(`${p.active_release_count} 生效版本`);
  }
  const otherRel =
    (p.building_release_count || 0) + (p.revoked_release_count || 0);
  if (otherRel > 0 && p.active_release_count === 0) {
    parts.push(`${otherRel} 历史版本`);
  }
  return (
    <Button
      size="small"
      theme="borderless"
      className="!px-0 !text-[#2B5CFF]"
      onClick={() => onViewReferences(p)}
    >
      {parts.join(' · ') || `${total} 处引用`}
    </Button>
  );
};

export const EmbeddingProfilesTable = ({
  loading,
  profiles,
  onSetDefault,
  onEdit,
  onDelete,
  onViewReferences,
}: EmbeddingProfilesTableProps) => (
  <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[12px]">
    <div className="px-[8px] pb-[12px] mb-[8px] border-0 border-b-[1px] border-solid coz-stroke-primary">
      <div className="text-[15px] font-semibold leading-[22px] coz-fg-plus">
        向量模型（Embedding）
      </div>
      <div className="text-[12px] leading-[18px] coz-fg-secondary mt-[4px]">
        全局仅有一个「全局默认」模型用于新建知识库及后续新版本发布；保留旧模型可确保依赖它的历史发布版本平稳运行，待引用归零后可安全删除。
      </div>
    </div>

    <Table
      tableProps={{
        loading,
        dataSource: profiles,
        rowKey: 'profile_id',
        pagination: false,
        empty: (
          <div className="py-[28px] text-center text-[13px] coz-fg-secondary">
            尚未配置向量模型，请点击右上角「新增向量模型」完成配置。
          </div>
        ),
        columns: [
          {
            title: '名称 / 模型标识',
            width: 300,
            render: (_: unknown, p: EmbeddingProfileRecord) => {
              const displayName = getProfileDisplayName(p);
              const showModelSub = p.model && p.model.trim() !== displayName;
              const baseUrl = p.config?.base_url || '';
              return (
                <div className="flex flex-col gap-[2px] min-w-0">
                  <div className="flex items-center gap-[6px] flex-wrap">
                    <span className="font-medium coz-fg-plus">
                      {displayName}
                    </span>
                    {p.is_default ? (
                      <Tag color="blue" size="small">
                        全局默认
                      </Tag>
                    ) : null}
                  </div>
                  {showModelSub ? (
                    <span className="text-[12px] coz-fg-secondary truncate">
                      {p.model}
                    </span>
                  ) : null}
                  {baseUrl ? (
                    <span className="text-[11px] coz-fg-dim truncate">
                      {baseUrl}
                    </span>
                  ) : null}
                </div>
              );
            },
          },
          {
            title: '接口协议',
            width: 130,
            render: (_: unknown, p: EmbeddingProfileRecord) => {
              const meta = EMBEDDING_PROVIDER_MAP[p.provider];
              return (
                <Tag color={meta?.tagColor || 'grey'} size="small">
                  {meta?.shortLabel || p.provider}
                </Tag>
              );
            },
          },
          {
            title: '维度',
            width: 90,
            render: (_: unknown, p: EmbeddingProfileRecord) => `${p.dim} 维`,
          },
          {
            title: 'API Key',
            width: 120,
            render: (_: unknown, p: EmbeddingProfileRecord) => {
              if (p.has_api_key) {
                return (
                  <span className="text-[12px] coz-fg-primary font-mono">
                    {p.api_key_masked || '已配置'}
                  </span>
                );
              }
              if (
                p.provider === 'ollama' ||
                p.provider === 'http' ||
                p.provider === 'openai'
              ) {
                return <span className="text-[12px] coz-fg-dim">未配置</span>;
              }
              return <span className="text-[12px] text-red-500">未配置</span>;
            },
          },
          {
            title: '引用状态',
            width: 170,
            render: (_: unknown, p: EmbeddingProfileRecord) =>
              renderRefCell(p, onViewReferences),
          },
          {
            title: '操作',
            align: 'left',
            width: 210,
            render: (_: unknown, p: EmbeddingProfileRecord) => (
              <div className="flex items-center gap-[8px]">
                {!p.is_default ? (
                  <Popconfirm
                    title={`将「${getProfileDisplayName(p)}」设为全局默认？`}
                    content="新建知识库及后续发布的知识库新版本将自动使用此模型，已发布的历史版本不受影响。"
                    okText="设为默认"
                    onConfirm={() => onSetDefault(p)}
                  >
                    <Button size="small">设为默认</Button>
                  </Popconfirm>
                ) : null}
                <Button size="small" onClick={() => onEdit(p)}>
                  编辑
                </Button>
                <Button
                  size="small"
                  theme="borderless"
                  type="danger"
                  onClick={() => onDelete(p)}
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
