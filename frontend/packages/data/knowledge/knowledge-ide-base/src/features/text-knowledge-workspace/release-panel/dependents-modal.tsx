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

import { useCallback, useEffect, useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import { KnowledgeApi } from '@newcoze-arch/bot-api';
import {
  Modal,
  Table,
  Tag,
  Toast,
  Typography,
} from '@newcoze-arch/bot-semi';
import type { DependentItem } from '@newcoze-arch/bot-api/knowledge';

export const formatTs = (ms?: string | number): string => {
  const n = Number(ms || 0);
  if (!n || Number.isNaN(n)) {
    return '-';
  }
  const d = new Date(n);
  return Number.isNaN(d.getTime()) ? '-' : d.toLocaleString();
};

export interface DependentsModalProps {
  visible: boolean;
  datasetId: string;
  releaseId?: string;
  versionLabel?: string;
  onClose: () => void;
}

export const DependentsModal = ({
  visible,
  datasetId,
  releaseId,
  versionLabel,
  onClose,
}: DependentsModalProps) => {
  const [loading, setLoading] = useState(false);
  const [items, setItems] = useState<DependentItem[]>([]);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const size = 20;

  const load = useCallback(
    async (p: number) => {
      if (!datasetId || !releaseId) {
        return;
      }
      setLoading(true);
      try {
        const res = await KnowledgeApi.ListKnowledgeDependents({
          dataset_id: datasetId,
          release_id: releaseId,
          page: p,
          size,
        });
        if (res?.code !== 0) {
          Toast.error(res?.msg || tr('查询引用失败', 'Failed to query dependents'));
          setItems([]);
          setTotal(0);
          return;
        }
        setItems(res.dependents ?? []);
        setTotal(Number(res.total || 0));
        setPage(p);
      } catch (e) {
        Toast.error(tr('查询引用网络异常', 'Network error while querying dependents'));
      } finally {
        setLoading(false);
      }
    },
    [datasetId, releaseId],
  );

  useEffect(() => {
    if (visible && releaseId) {
      setPage(1);
      load(1);
    }
  }, [visible, releaseId, load]);

  return (
    <Modal
      visible={visible}
      onCancel={onClose}
      footer={null}
      title={tr(
        `线上流程引用明细 · ${versionLabel || releaseId || ''}`,
        `Referencing Live Flows · ${versionLabel || releaseId || ''}`,
      )}
      width={760}
    >
      <div className="mb-[8px] text-xs text-[var(--semi-color-text-2)]">
        {tr(
          '以下已发布的线上流程版本依赖该知识库版本；下架或彻底清除前，请先将这些流程切换至新版本并重新发布，以免线上 SDK 调用失败。',
          'The following published flow versions depend on this knowledge release. Before unlisting or purging it, point those flows to a newer version and republish so live SDK calls are not disrupted.',
        )}
      </div>
      <Table<DependentItem>
        size="small"
        rowKey={(r?: DependentItem) =>
          `${r?.workflow_id || ''}-${r?.workflow_version || ''}`
        }
        loading={loading}
        dataSource={items}
        columns={[
          {
            title: tr('流程名称', 'Flow Name'),
            dataIndex: 'workflow_name',
            render: (text: string, r: DependentItem) => (
              <Typography.Text>
                {text || r.workflow_id || '-'}
                <Tag className="ml-[6px]" size="small">
                  {r.workflow_id}
                </Tag>
              </Typography.Text>
            ),
          },
          { title: tr('流程发布版本', 'Flow Version'), dataIndex: 'workflow_version' },
          { title: tr('绑定的知识库版本', 'Bound Knowledge Version'), dataIndex: 'resource_version' },
        ]}
        pagination={{
          currentPage: page,
          pageSize: size,
          total,
          onPageChange: p => load(p),
        }}
      />
    </Modal>
  );
};
