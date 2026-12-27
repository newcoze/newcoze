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

import { useEffect, useState } from 'react';

import { Banner, SideSheet, Table, Tag, Toast } from '@coze-arch/coze-design';

import { getProfileDisplayName } from './embedding-types';
import {
  adminFetch,
  type EmbeddingProfileRecord,
  type EmbeddingProfileReferencesResp,
  type EmbeddingProfileRefKnowledge,
} from './api';

interface EmbeddingReferencesDrawerProps {
  profile: EmbeddingProfileRecord | null;
  onClose: () => void;
}

const RELEASE_STATUS_LABEL: Record<
  number,
  { text: string; color: 'amber' | 'green' | 'grey' }
> = {
  1: { text: 'building', color: 'amber' },
  2: { text: 'active', color: 'green' },
  3: { text: 'revoked', color: 'grey' },
};

const SummaryStat = ({
  label,
  value,
  highlight,
}: {
  label: string;
  value: number;
  highlight?: boolean;
}) => (
  <div className="flex-1 rounded-[10px] border border-solid coz-stroke-primary coz-bg-max px-[14px] py-[10px]">
    <div className="text-[12px] coz-fg-secondary">{label}</div>
    <div
      className={`text-[20px] font-semibold mt-[2px] ${
        highlight && value > 0 ? 'text-[#2B5CFF]' : 'coz-fg-plus'
      }`}
    >
      {value}
    </div>
  </div>
);

const REFERENCE_COLUMNS = [
  {
    title: '工作空间',
    width: 150,
    render: (_: unknown, r: EmbeddingProfileRefKnowledge) => (
      <span className="text-[13px]">{r.space_name || r.space_id}</span>
    ),
  },
  {
    title: '知识库',
    width: 170,
    render: (_: unknown, r: EmbeddingProfileRefKnowledge) => (
      <span className="font-medium coz-fg-plus">
        {r.knowledge_name || r.knowledge_id}
      </span>
    ),
  },
  {
    title: '草稿绑定',
    width: 100,
    render: (_: unknown, r: EmbeddingProfileRefKnowledge) =>
      r.draft_bound ? (
        <Tag color="blue" size="small">
          当前绑定
        </Tag>
      ) : (
        <Tag color="grey" size="small">
          已迁出
        </Tag>
      ),
  },
  {
    title: '关联发布版本',
    render: (_: unknown, r: EmbeddingProfileRefKnowledge) => {
      if (!r.releases || r.releases.length === 0) {
        return <span className="text-[12px] coz-fg-dim">无历史版本</span>;
      }
      return (
        <div className="flex flex-wrap gap-[6px]">
          {r.releases.map(rel => {
            const meta = RELEASE_STATUS_LABEL[rel.status] || {
              text: String(rel.status),
              color: 'grey' as const,
            };
            return (
              <Tag key={rel.release_id} size="small" color={meta.color}>
                {rel.version} · {meta.text}
                {rel.is_latest ? ' (latest)' : ''}
              </Tag>
            );
          })}
        </div>
      );
    },
  },
  {
    title: '工作流依赖',
    width: 96,
    render: (_: unknown, r: EmbeddingProfileRefKnowledge) =>
      r.workflow_dep_count > 0 ? (
        <Tag color="orange" size="small">
          {r.workflow_dep_count} 个
        </Tag>
      ) : (
        <span className="text-[12px] coz-fg-dim">0</span>
      ),
  },
];

export const EmbeddingReferencesDrawer = ({
  profile,
  onClose,
}: EmbeddingReferencesDrawerProps) => {
  const [loading, setLoading] = useState(false);
  const [data, setData] = useState<EmbeddingProfileReferencesResp | null>(null);

  useEffect(() => {
    if (!profile) {
      setData(null);
      return;
    }
    let active = true;
    setLoading(true);
    adminFetch<EmbeddingProfileReferencesResp>(
      `/api/admin/config/embedding_profiles/${profile.profile_id}/references`,
    )
      .then(resp => {
        if (active) {
          setData(resp);
        }
      })
      .catch(e => {
        if (active) {
          Toast.error((e as Error).message);
        }
      })
      .finally(() => {
        if (active) {
          setLoading(false);
        }
      });
    return () => {
      active = false;
    };
  }, [profile]);

  const summary = data?.summary || {
    knowledge_count: profile?.knowledge_count || 0,
    active_release_count: profile?.active_release_count || 0,
    building_release_count: profile?.building_release_count || 0,
    revoked_release_count: profile?.revoked_release_count || 0,
  };
  const items = data?.items || [];

  return (
    <SideSheet
      visible={Boolean(profile)}
      onCancel={onClose}
      title={
        profile ? `「${getProfileDisplayName(profile)}」引用详情` : '引用详情'
      }
      width={780}
    >
      <div className="flex flex-col gap-[16px]">
        <div className="flex items-center gap-[10px]">
          <SummaryStat
            label="草稿绑定知识库"
            value={summary.knowledge_count}
            highlight
          />
          <SummaryStat
            label="生效版本 (active)"
            value={summary.active_release_count}
            highlight
          />
          <SummaryStat
            label="构建中 (building)"
            value={summary.building_release_count}
          />
          <SummaryStat
            label="已下架未清除 (revoked)"
            value={summary.revoked_release_count}
          />
        </div>

        <Banner
          type="info"
          fullMode={false}
          closeIcon={null}
          description="更换全局默认向量模型后，业务方只需对下表中的知识库发布新版本（系统将自动用新默认模型全量重建）并清除不再使用的旧版本；待引用全部归零后，即可安全删除此向量模型。"
        />

        <Table
          tableProps={{
            loading,
            dataSource: items,
            rowKey: 'knowledge_id',
            pagination: false,
            empty: (
              <div className="py-[24px] text-center text-[13px] coz-fg-secondary">
                当前未被任何知识库或历史发布版本引用，可安全删除。
              </div>
            ),
            columns: REFERENCE_COLUMNS,
          }}
        />
      </div>
    </SideSheet>
  );
};
