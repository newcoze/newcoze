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
import { Button, Popconfirm, Table, Tag } from '@coze-arch/coze-design';

import {
  getEmbeddingProviderMap,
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
        {tr('未被引用', 'Unused')}
      </Tag>
    );
  }
  const parts: string[] = [];
  if (p.knowledge_count > 0) {
    parts.push(tr(`${p.knowledge_count} 知识库`, `${p.knowledge_count} KBs`));
  }
  if (p.active_release_count > 0) {
    parts.push(
      tr(
        `${p.active_release_count} 线上版本`,
        `${p.active_release_count} live`,
      ),
    );
  }
  const otherRel =
    (p.building_release_count || 0) + (p.revoked_release_count || 0);
  if (otherRel > 0 && p.active_release_count === 0) {
    parts.push(tr(`${otherRel} 历史版本`, `${otherRel} historical`));
  }
  return (
    <button
      type="button"
      className="inline-flex items-center bg-transparent border-0 p-0 text-[13px] leading-[20px] font-medium text-[#2B5CFF] hover:text-[#1D4ED8] hover:underline cursor-pointer"
      onClick={() => onViewReferences(p)}
    >
      {parts.join(' · ') || tr(`${total} 处引用`, `${total} references`)}
    </button>
  );
};

export const EmbeddingProfilesTable = ({
  loading,
  profiles,
  onSetDefault,
  onEdit,
  onDelete,
  onViewReferences,
}: EmbeddingProfilesTableProps) => {
  const providerMap = getEmbeddingProviderMap();
  return (
    <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[12px]">
      <div className="px-[8px] pb-[12px] mb-[8px] border-0 border-b-[1px] border-solid coz-stroke-primary">
        <div className="text-[15px] font-semibold leading-[22px] coz-fg-plus">
          {tr('语义向量模型（Embedding）', 'Semantic Embedding Models')}
        </div>
        <div className="text-[12px] leading-[18px] coz-fg-secondary mt-[4px]">
          {tr(
            '将知识库文档与用户提问转化为语义向量，支撑工作流与 SDK 的语义及混合检索。全局仅设一个「全局默认」模型用于新建知识库与新版本发布；保留旧模型可确保依赖它的线上版本持续稳定检索，待引用归零后即可安全删除。',
            'Converts knowledge documents and queries into vectors to power semantic and hybrid retrieval in workflows and SDK calls. Only one Global Default model is used for new knowledge bases and newly published versions; keeping older models ensures live versions continue running until retired.',
          )}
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
              {tr(
                '尚未接入向量模型，请点击右上角「新增向量模型」完成配置。',
                'No Embedding model configured yet. Click "New Embedding Model" in the top right to add one.',
              )}
            </div>
          ),
          columns: [
            {
              title: tr('名称 / 模型标识', 'Name / Model ID'),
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
                          {tr('全局默认', 'Global Default')}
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
              title: tr('接口格式', 'API Format'),
              width: 140,
              render: (_: unknown, p: EmbeddingProfileRecord) => {
                const meta = providerMap[p.provider];
                return (
                  <Tag color={meta?.tagColor || 'grey'} size="small">
                    {meta?.shortLabel || p.provider}
                  </Tag>
                );
              },
            },
            {
              title: tr('向量维度', 'Dimension'),
              width: 95,
              render: (_: unknown, p: EmbeddingProfileRecord) =>
                tr(`${p.dim} 维`, `${p.dim}d`),
            },
            {
              title: 'API Key',
              width: 120,
              render: (_: unknown, p: EmbeddingProfileRecord) => {
                if (p.has_api_key) {
                  return (
                    <span className="text-[12px] coz-fg-primary font-mono">
                      {p.api_key_masked || tr('已配置', 'Configured')}
                    </span>
                  );
                }
                if (
                  p.provider === 'ollama' ||
                  p.provider === 'http' ||
                  p.provider === 'openai'
                ) {
                  return (
                    <span className="text-[12px] coz-fg-dim">
                      {tr('未配置', 'Not set')}
                    </span>
                  );
                }
                return (
                  <span className="text-[12px] text-red-500">
                    {tr('未配置', 'Not set')}
                  </span>
                );
              },
            },
            {
              title: tr('引用状态', 'References'),
              width: 175,
              render: (_: unknown, p: EmbeddingProfileRecord) =>
                renderRefCell(p, onViewReferences),
            },
            {
              title: tr('操作', 'Actions'),
              align: 'left',
              width: 230,
              render: (_: unknown, p: EmbeddingProfileRecord) => (
                <div className="flex items-center gap-[8px]">
                  {!p.is_default ? (
                    <Popconfirm
                      title={tr(
                        `将「${getProfileDisplayName(p)}」设为全局默认？`,
                        `Set "${getProfileDisplayName(p)}" as global default?`,
                      )}
                      content={tr(
                        '新建知识库及后续新发布的知识库版本将自动采用此模型，线上已发布版本不受影响。',
                        'New knowledge bases and future published versions will use this model; live published versions remain unaffected.',
                      )}
                      okText={tr('设为默认', 'Set Default')}
                      cancelText={tr('取消', 'Cancel')}
                      onConfirm={() => onSetDefault(p)}
                    >
                      <Button color="primary" size="small">
                        {tr('设为默认', 'Set Default')}
                      </Button>
                    </Popconfirm>
                  ) : null}
                  <Button
                    color="primary"
                    size="small"
                    onClick={() => onEdit(p)}
                  >
                    {tr('编辑', 'Edit')}
                  </Button>
                  <Button
                    color="redhglt"
                    size="small"
                    onClick={() => onDelete(p)}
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
};
