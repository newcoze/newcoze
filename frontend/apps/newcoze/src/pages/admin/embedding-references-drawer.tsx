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

import { tr } from '@newcoze-arch/i18n';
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

const getReleaseStatusMeta = (
  status: number,
): { text: string; color: 'amber' | 'green' | 'grey' } => {
  if (status === 1) {
    return { text: tr('构建中', 'Building'), color: 'amber' };
  }
  if (status === 2) {
    return { text: tr('线上生效', 'Live'), color: 'green' };
  }
  if (status === 3) {
    return { text: tr('已下架待清理', 'Retired'), color: 'grey' };
  }
  return { text: String(status), color: 'grey' };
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

const buildReferenceColumns = () => [
  {
    title: tr('工作空间', 'Workspace'),
    width: 150,
    render: (_: unknown, r: EmbeddingProfileRefKnowledge) => (
      <span className="text-[13px]">{r.space_name || r.space_id}</span>
    ),
  },
  {
    title: tr('知识库', 'Knowledge Base'),
    width: 170,
    render: (_: unknown, r: EmbeddingProfileRefKnowledge) => (
      <span className="font-medium coz-fg-plus">
        {r.knowledge_name || r.knowledge_id}
      </span>
    ),
  },
  {
    title: tr('草稿状态', 'Draft Binding'),
    width: 110,
    render: (_: unknown, r: EmbeddingProfileRefKnowledge) =>
      r.draft_bound ? (
        <Tag color="blue" size="small">
          {tr('当前绑定', 'Bound')}
        </Tag>
      ) : (
        <Tag color="grey" size="small">
          {tr('已切换新模型', 'Migrated')}
        </Tag>
      ),
  },
  {
    title: tr('关联发布版本', 'Published Versions'),
    render: (_: unknown, r: EmbeddingProfileRefKnowledge) => {
      if (!r.releases || r.releases.length === 0) {
        return (
          <span className="text-[12px] coz-fg-dim">
            {tr('无关联版本', 'No versions')}
          </span>
        );
      }
      return (
        <div className="flex flex-wrap gap-[6px]">
          {r.releases.map(rel => {
            const meta = getReleaseStatusMeta(rel.status);
            return (
              <Tag key={rel.release_id} size="small" color={meta.color}>
                {rel.version} · {meta.text}
                {rel.is_latest ? tr('（最新）', ' (latest)') : ''}
              </Tag>
            );
          })}
        </div>
      );
    },
  },
  {
    title: tr('关联流程', 'Flows'),
    width: 96,
    render: (_: unknown, r: EmbeddingProfileRefKnowledge) =>
      r.workflow_dep_count > 0 ? (
        <Tag color="orange" size="small">
          {tr(`${r.workflow_dep_count} 个`, `${r.workflow_dep_count}`)}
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
        profile
          ? tr(
              `「${getProfileDisplayName(profile)}」引用明细`,
              `References for "${getProfileDisplayName(profile)}"`,
            )
          : tr('引用明细', 'References')
      }
      width={780}
    >
      <div className="flex flex-col gap-[16px]">
        <div className="flex items-center gap-[10px]">
          <SummaryStat
            label={tr('绑定草稿数', 'Bound Drafts')}
            value={summary.knowledge_count}
            highlight
          />
          <SummaryStat
            label={tr('线上生效版本', 'Live Versions')}
            value={summary.active_release_count}
            highlight
          />
          <SummaryStat
            label={tr('构建中版本', 'Building Versions')}
            value={summary.building_release_count}
          />
          <SummaryStat
            label={tr('已下架待清理', 'Retired Versions')}
            value={summary.revoked_release_count}
          />
        </div>

        <Banner
          type="info"
          fullMode={false}
          closeIcon={null}
          description={tr(
            '切换全局默认向量模型后，前往下表知识库发布新版本即可平滑升级到新模型；待不再使用的旧版本下架并清理索引、所有引用数归零后，即可安全删除此旧向量模型。',
            'After switching the global default Embedding model, publish new versions for the knowledge bases below to migrate smoothly; once retired versions are cleaned up and all reference counts reach zero, this model can be safely deleted.',
          )}
        />

        <Table
          tableProps={{
            loading,
            dataSource: items,
            rowKey: 'knowledge_id',
            pagination: false,
            empty: (
              <div className="py-[24px] text-center text-[13px] coz-fg-secondary">
                {tr(
                  '当前未被任何知识库草稿或历史版本引用，可安全删除。',
                  'Not referenced by any knowledge draft or version—safe to delete.',
                )}
              </div>
            ),
            columns: buildReferenceColumns(),
          }}
        />
      </div>
    </SideSheet>
  );
};
