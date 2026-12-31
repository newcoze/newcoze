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
  Banner,
  Button,
  Card,
  Collapsible,
  Modal,
  Select,
  SideSheet,
  Table,
  Tag,
  Toast,
} from '@newcoze-arch/bot-semi';
import type { ReleaseInfo, ReleaseSliceItem, SliceDiffItem } from '@newcoze-arch/bot-api/knowledge';

const changeTag = (t?: number) => {
  if (t === 1) {
    return <Tag color="green">{tr('新增', 'Added')}</Tag>;
  }
  if (t === 2) {
    return <Tag color="red">{tr('删除', 'Removed')}</Tag>;
  }
  return <Tag color="yellow">{tr('修改', 'Modified')}</Tag>;
};

export interface DiffModalProps {
  visible: boolean;
  datasetId: string;
  releases: ReleaseInfo[];
  initialBaseId?: string;
  initialTargetId?: string;
  onClose: () => void;
}

export const DiffModal = ({
  visible,
  datasetId,
  releases,
  initialBaseId,
  initialTargetId,
  onClose,
}: DiffModalProps) => {
  const [baseId, setBaseId] = useState('0');
  const [targetId, setTargetId] = useState('0');
  const [loading, setLoading] = useState(false);
  const [changes, setChanges] = useState<SliceDiffItem[]>([]);
  const [total, setTotal] = useState(0);
  const [summary, setSummary] = useState<{
    added: number;
    modified: number;
    deleted: number;
  } | null>(null);
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});

  const query = useCallback(
    async (b: string, t: string) => {
      const base = b || '0';
      const target = t || '0';
      if (base === '0' && target === '0') {
        setChanges([]);
        setTotal(0);
        setSummary(null);
        return;
      }
      setLoading(true);
      try {
        const res = await KnowledgeApi.DiffRelease({
          dataset_id: datasetId,
          base_release_id: base,
          target_release_id: target,
          page: 1,
          size: 50,
        });
        if (res?.code !== 0) {
          Toast.error(res?.msg || tr('对比失败', 'Comparison failed'));
          return;
        }
        setChanges(res.changes ?? []);
        setTotal(Number(res.total || 0));
        const s = res.summary;
        setSummary({
          added: s?.added_count ?? 0,
          modified: s?.modified_count ?? 0,
          deleted: s?.deleted_count ?? 0,
        });
      } catch (e) {
        const err = e as { msg?: string; message?: string } | null;
        Toast.error(
          err?.msg ||
            err?.message ||
            tr('对比请求网络异常', 'Network error while comparing versions'),
        );
      } finally {
        setLoading(false);
      }
    },
    [datasetId],
  );

  useEffect(() => {
    if (!visible) {
      return;
    }
    const b = initialBaseId || '0';
    const t = initialTargetId || '0';
    setBaseId(b);
    setTargetId(t);
    setExpanded({});
    query(b, t);
  }, [visible, initialBaseId, initialTargetId, query]);

  const options = [
    { label: tr('当前草稿', 'Current Draft'), value: '0' },
    ...releases
      .filter(
        r =>
          r.status === 2 ||
          r.status === 3 ||
          Boolean(
            r.data_copied ??
              (r as ReleaseInfo & { dataCopied?: boolean }).dataCopied,
          ) ||
          r.gate_result?.status === 'failed',
      )
      .map(r => ({
        label: `${r.version || r.release_id || ''}${
          r.status === 3
            ? tr('（已下架）', ' (unlisted)')
            : r.status !== 2
              ? tr('（门禁候选）', ' (candidate)')
              : ''
        }`,
        value: r.release_id || '',
      })),
  ];

  return (
    <Modal
      visible={visible}
      onCancel={onClose}
      footer={null}
      title={tr('知识库版本内容对比', 'Compare Knowledge Base Versions')}
      width={960}
    >
      <div className="mb-[12px] flex items-center gap-[12px]">
        <div className="flex items-center gap-[6px]">
          <span className="text-sm">{tr('基准版本：', 'Base:')}</span>
          <Select
            style={{ width: 200 }}
            optionList={options}
            value={baseId}
            onChange={v => setBaseId(String(v))}
          />
        </div>
        <div className="flex items-center gap-[6px]">
          <span className="text-sm">{tr('对比版本：', 'Target:')}</span>
          <Select
            style={{ width: 200 }}
            optionList={options}
            value={targetId}
            onChange={v => setTargetId(String(v))}
          />
        </div>
        <Button
          type="primary"
          loading={loading}
          disabled={baseId === '0' && targetId === '0'}
          onClick={() => query(baseId, targetId)}
        >
          {tr('开始对比', 'Compare')}
        </Button>
        <span className="text-xs text-[var(--semi-color-text-2)]">
          {tr(
            '可在发版前核对草稿与线上版本的内容差异，避免误删或误改重要片段',
            'Review chunk-level changes between the draft and live versions before rollout',
          )}
        </span>
      </div>
      {baseId === '0' && targetId === '0' ? (
        <Banner
          type="warning"
          bordered={false}
          description={tr(
            '基准版本与对比版本不能同时选择「当前草稿」，请至少在一侧选择一个历史发布版本。',
            'Base and Target cannot both be "Current Draft". Select at least one published version.',
          )}
        />
      ) : null}
      {summary ? (
        <div className="mb-[12px] flex gap-[12px]">
          <Card bodyStyle={{ padding: 12 }} className="flex-1">
            <div className="text-xs text-[var(--semi-color-text-2)]">
              {tr('新增片段', 'Added Chunks')}
            </div>
            <div className="text-xl font-semibold text-green-600">
              +{summary.added}
            </div>
          </Card>
          <Card bodyStyle={{ padding: 12 }} className="flex-1">
            <div className="text-xs text-[var(--semi-color-text-2)]">
              {tr('修改片段', 'Modified Chunks')}
            </div>
            <div className="text-xl font-semibold text-orange-500">
              ~{summary.modified}
            </div>
          </Card>
          <Card bodyStyle={{ padding: 12 }} className="flex-1">
            <div className="text-xs text-[var(--semi-color-text-2)]">
              {tr('移除片段', 'Removed Chunks')}
            </div>
            <div className="text-xl font-semibold text-red-500">
              -{summary.deleted}
            </div>
          </Card>
          <Card bodyStyle={{ padding: 12 }} className="flex-1">
            <div className="text-xs text-[var(--semi-color-text-2)]">
              {tr(`变更总数 ${total}`, `Total Changes: ${total}`)}
            </div>
            <div className="text-sm text-[var(--semi-color-text-2)]">
              {tr(`展示前 ${changes.length} 条`, `Showing top ${changes.length}`)}
            </div>
          </Card>
        </div>
      ) : null}
      <div className="max-h-[460px] overflow-auto">
        {changes.map(c => {
          const key = c.slice_id || `${c.document_id}-${c.change_type}`;
          const open = !!expanded[key];
          return (
            <div
              key={key}
              className="mb-[8px] rounded-[4px] border border-solid border-[var(--semi-color-border)]"
            >
              <div
                className="flex cursor-pointer items-center justify-between px-[12px] py-[8px]"
                onClick={() =>
                  setExpanded(prev => ({ ...prev, [key]: !prev[key] }))
                }
              >
                <div className="flex items-center gap-[8px]">
                  {changeTag(c.change_type)}
                  <span className="font-medium">
                    {c.document_name || c.document_id}
                  </span>
                  <span className="text-xs text-[var(--semi-color-text-2)]">
                    #{c.slice_id}
                  </span>
                </div>
                <Button size="small" theme="borderless">
                  {open ? tr('收起', 'Collapse') : tr('展开对比', 'View Diff')}
                </Button>
              </div>
              <Collapsible isOpen={open}>
                <div className="grid grid-cols-2 gap-[8px] border-0 border-t border-solid border-[var(--semi-color-border)] p-[8px]">
                  <div className="max-h-[240px] overflow-auto whitespace-pre-wrap rounded-[4px] bg-[var(--semi-color-fill-0)] p-[8px] text-xs">
                    <div className="mb-[4px] font-medium text-red-500">
                      {tr('原内容', 'Before')}
                    </div>
                    {c.old_content || tr('(空)', '(Empty)')}
                  </div>
                  <div className="max-h-[240px] overflow-auto whitespace-pre-wrap rounded-[4px] bg-[var(--semi-color-fill-0)] p-[8px] text-xs">
                    <div className="mb-[4px] font-medium text-green-600">
                      {tr('新内容', 'After')}
                    </div>
                    {c.new_content || tr('(空)', '(Empty)')}
                  </div>
                </div>
              </Collapsible>
            </div>
          );
        })}
      </div>
    </Modal>
  );
};

export interface SlicesDrawerProps {
  visible: boolean;
  datasetId: string;
  releaseId?: string;
  versionLabel?: string;
  onClose: () => void;
}

export const SlicesDrawer = ({
  visible,
  datasetId,
  releaseId,
  versionLabel,
  onClose,
}: SlicesDrawerProps) => {
  const [loading, setLoading] = useState(false);
  const [list, setList] = useState<ReleaseSliceItem[]>([]);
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
        const res = await KnowledgeApi.ListReleaseSlices({
          dataset_id: datasetId,
          release_id: releaseId,
          page: p,
          size,
        });
        if (res?.code !== 0) {
          Toast.error(res?.msg || tr('加载内容片段失败', 'Failed to load chunks'));
          setList([]);
          return;
        }
        setList(res.slices ?? []);
        setTotal(Number(res.total || 0));
        setPage(p);
      } catch (e) {
        const err = e as { msg?: string; message?: string } | null;
        Toast.error(
          err?.msg ||
            err?.message ||
            tr('加载内容片段时网络异常', 'Network error while loading chunks'),
        );
      } finally {
        setLoading(false);
      }
    },
    [datasetId, releaseId],
  );

  useEffect(() => {
    if (visible && releaseId) {
      load(1);
    }
  }, [visible, releaseId, load]);

  return (
    <SideSheet
      visible={visible}
      onCancel={onClose}
      title={tr(
        `版本收录片段 · ${versionLabel || ''}`,
        `Version Chunks · ${versionLabel || ''}`,
      )}
      width={880}
    >
      <Table<ReleaseSliceItem>
        size="small"
        rowKey="slice_id"
        loading={loading}
        dataSource={list}
        columns={[
          { title: tr('所属文档', 'Document'), dataIndex: 'document_name', width: 180 },
          { title: tr('类型', 'Type'), dataIndex: 'block_type', width: 80 },
          { title: tr('字符数', 'Chars'), dataIndex: 'char_count', width: 80 },
          {
            title: tr('该版本锁定的线上检索文本', 'Indexed Content in This Version'),
            dataIndex: 'content',
            render: (text: string) => (
              <div className="max-h-[120px] overflow-auto whitespace-pre-wrap text-xs">
                {text}
              </div>
            ),
          },
        ]}
        pagination={{
          currentPage: page,
          pageSize: size,
          total,
          onPageChange: p => load(p),
        }}
      />
    </SideSheet>
  );
};
