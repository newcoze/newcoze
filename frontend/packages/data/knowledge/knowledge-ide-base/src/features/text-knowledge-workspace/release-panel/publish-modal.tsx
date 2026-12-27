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

/* eslint-disable @newcoze-arch/max-line-per-function -- publish modal form */
import { useCallback, useEffect, useState } from 'react';

import {
  Banner,
  Button,
  Collapsible,
  Modal,
  Switch,
  TextArea,
  Toast,
  UIInput,
} from '@newcoze-arch/bot-semi';
import type {
  DiffSummary,
  SliceDiffItem,
} from '@newcoze-arch/bot-api/knowledge';
import { KnowledgeApi } from '@newcoze-arch/bot-api';

const SEMVER_RE = /^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;

export interface PublishModalProps {
  visible: boolean;
  datasetId: string;
  needsReembed?: boolean;
  embeddingProfileDeleted?: boolean;
  currentProfileName?: string;
  defaultProfileName?: string;
  defaultEmbeddingDim?: number;
  onClose: () => void;
  onCreated: (releaseId: string) => void;
  onBuildingConflict: () => void;
}

export const PublishModal = ({
  visible,
  datasetId,
  needsReembed,
  embeddingProfileDeleted,
  currentProfileName,
  defaultProfileName,
  defaultEmbeddingDim,
  onClose,
  onCreated,
  onBuildingConflict,
}: PublishModalProps) => {
  const [version, setVersion] = useState('');
  const [forceGate, setForceGate] = useState(false);
  const [forceReason, setForceReason] = useState('');
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const [loadingDiff, setLoadingDiff] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [baseId, setBaseId] = useState<string | null>(null);
  const [summary, setSummary] = useState<DiffSummary | null>(null);
  const [changes, setChanges] = useState<SliceDiffItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  const [hasProcessingDocs, setHasProcessingDocs] = useState(false);

  const loadDiff = useCallback(
    async (base: string, p: number, append: boolean) => {
      setLoadingDiff(true);
      try {
        const res = await KnowledgeApi.DiffRelease({
          dataset_id: datasetId,
          base_release_id: base,
          target_release_id: '0',
          page: p,
          size: 50,
        });
        if (res?.code !== 0) {
          Toast.error(res?.msg || '加载 Diff 失败');
          return;
        }
        setChanges(prev =>
          append ? [...prev, ...(res.changes ?? [])] : (res.changes ?? []),
        );
        setTotal(Number(res.total || 0));
        setPage(p);
        if (!append) {
          setSummary(res.summary ?? null);
        }
      } catch (e) {
        Toast.error('加载 Diff 网络异常');
      } finally {
        setLoadingDiff(false);
      }
    },
    [datasetId],
  );

  useEffect(() => {
    if (!visible || !datasetId) {
      return;
    }
    setVersion('');
    setForceGate(false);
    setForceReason('');
    setAdvancedOpen(false);
    setSummary(null);
    setChanges([]);
    setTotal(0);
    setPage(1);
    setExpanded({});

    (async () => {
      try {
        const rel = await KnowledgeApi.ListRelease({
          dataset_id: datasetId,
          status: 2,
          page: 1,
          size: 100,
        });
        const active = (rel?.releases ?? []).filter(r => r.status === 2);
        // 优先取 is_latest === true 的 active 行，而不是假定发布时间最新的行
        const base =
          active.find(r => r.is_latest === true) || active[0] || undefined;
        if (base?.release_id) {
          setBaseId(base.release_id);
          await loadDiff(base.release_id, 1, false);
        } else {
          // 首次发布：不发起 DiffRelease 请求
          setBaseId(null);
        }
      } catch (e) {
        Toast.error('查询当前发布版本异常');
      }
      try {
        const docs = await KnowledgeApi.ListDocument({
          dataset_id: datasetId,
          page: 1,
          size: 100,
        });
        const list = docs?.document_infos ?? [];
        setHasProcessingDocs(list.some(d => d.status === 4));
      } catch (e) {
        setHasProcessingDocs(false);
      }
    })();
  }, [visible, datasetId, loadDiff]);

  const trimmedVersion = version.trim();
  const versionInvalid = !!trimmedVersion && !SEMVER_RE.test(trimmedVersion);
  const forceLen = forceReason.trim().length;
  const forceInvalid =
    forceGate && (forceLen < 6 || forceLen > 500 || !forceReason.trim());

  const handleSubmit = async () => {
    if (versionInvalid || forceInvalid) {
      return;
    }
    setSubmitting(true);
    try {
      const res = await KnowledgeApi.CreateRelease({
        dataset_id: datasetId,
        version: trimmedVersion || undefined,
        force_gate: forceGate || undefined,
        force_reason: forceGate ? forceReason.trim() : undefined,
      });
      if (res?.code === 0 && res.release_id) {
        Toast.success(`已开始发布版本 ${res.version || ''}`);
        onClose();
        onCreated(res.release_id);
        return;
      }
      if (res?.code === 105000042) {
        Toast.warning('已有版本正在发布中');
        onClose();
        onBuildingConflict();
        return;
      }
      if (res?.code === 105000040) {
        Toast.error(
          '未清除（非 purged）的历史版本已达 50 个上限，请清除不再使用的 revoked 版本后重试',
        );
        return;
      }
      Toast.error(res?.msg || '创建发布失败');
    } catch (e) {
      Toast.error('发布请求网络异常，请稍后重试');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      visible={visible}
      onCancel={onClose}
      title="发布新版本（锁定 Draft 快照）"
      width={900}
      okText="确认发布"
      cancelText="取消"
      confirmLoading={submitting}
      okButtonProps={{
        loading: submitting,
        disabled: versionInvalid || forceInvalid,
      }}
      onOk={handleSubmit}
    >
      {embeddingProfileDeleted ? (
        <Banner
          className="mb-[12px]"
          type="warning"
          description={
            defaultProfileName
              ? `当前知识库原绑定的向量模型已被管理员移除。本次发布将自动切换至平台默认向量模型「${defaultProfileName}${
                  defaultEmbeddingDim ? ` · ${defaultEmbeddingDim}维` : ''
                }」并全量重建切片向量，构建耗时相对较长。`
              : '当前知识库原绑定的向量模型已被管理员移除，且平台未配置新的默认向量模型，本次发布将失败，请联系管理员处理。'
          }
        />
      ) : needsReembed ? (
        <Banner
          className="mb-[12px]"
          type="info"
          description={`平台默认向量模型已更新为「${defaultProfileName || '新默认模型'}${
            defaultEmbeddingDim ? ` · ${defaultEmbeddingDim}维` : ''
          }」（当前知识库使用「${currentProfileName || '旧模型'}」）。本次发布将先全量重建向量再构建新版本，耗时相对较长；原有已发布版本不受影响。`}
        />
      ) : null}

      {hasProcessingDocs && !needsReembed && !embeddingProfileDeleted ? (
        <Banner
          className="mb-[12px]"
          type="warning"
          description="部分文档正在生成向量，发布将失败，请等待文档状态就绪后再发布"
        />
      ) : null}

      <div className="mb-[12px] flex flex-col gap-[6px]">
        <span className="text-sm font-medium">版本号（SemVer，严格递增）</span>
        <UIInput
          value={version}
          onChange={v => setVersion(v)}
          placeholder="自动递增 Patch，如 v1.0.3"
          showClear
        />
        {versionInvalid ? (
          <span className="text-xs text-red-500">
            版本号格式须为 vX.Y.Z（例如 v1.0.3，数字段不能以 0 开头）
          </span>
        ) : null}
      </div>

      <div className="mb-[12px] rounded-[6px] border border-solid border-[var(--semi-color-border)] p-[12px]">
        <div className="mb-[8px] flex items-center justify-between">
          <span className="text-sm font-medium">与当前 Draft 的变更预览</span>
          <span className="text-xs text-[var(--semi-color-text-2)]">
            {baseId
              ? `基准 Release: ${baseId} → 目标: 当前 Draft`
              : '首次发布基准: 无 active Release'}
          </span>
        </div>
        {baseId === null ? (
          <div className="py-[12px] text-sm text-[var(--semi-color-text-2)]">
            首次发布，全部内容为新增
          </div>
        ) : null}
        {summary ? (
          <div className="mb-[10px] flex gap-[8px] text-xs">
            <span className="rounded bg-green-50 px-[8px] py-[2px] text-green-700">
              +新增 {summary.added_count ?? 0}
            </span>
            <span className="rounded bg-orange-50 px-[8px] py-[2px] text-orange-600">
              修改 {summary.modified_count ?? 0}
            </span>
            <span className="rounded bg-red-50 px-[8px] py-[2px] text-red-600">
              -删除 {summary.deleted_count ?? 0}
            </span>
            <span className="rounded bg-[var(--semi-color-fill-0)] px-[8px] py-[2px] text-[var(--semi-color-text-1)]">
              文档 +{summary.doc_added_count ?? 0} / -
              {summary.doc_deleted_count ?? 0}
            </span>
          </div>
        ) : null}
        <div className="max-h-[260px] overflow-auto">
          {changes.map((c, idx) => {
            const key = `${c.slice_id || idx}`;
            const open = !!expanded[key];
            return (
              <div
                key={key}
                className="mb-[4px] rounded border border-solid border-[var(--semi-color-border)]"
              >
                <div
                  className="flex cursor-pointer items-center justify-between px-[8px] py-[4px] text-xs"
                  onClick={() =>
                    setExpanded(prev => ({ ...prev, [key]: !prev[key] }))
                  }
                >
                  <span>
                    {c.change_type === 1
                      ? '[新增]'
                      : c.change_type === 2
                        ? '[删除]'
                        : '[修改]'}{' '}
                    {c.document_name || c.document_id} · {c.slice_id}
                  </span>
                  <Button size="small" theme="borderless">
                    {open ? '收起' : '详情'}
                  </Button>
                </div>
                <Collapsible isOpen={open}>
                  <div className="grid grid-cols-2 gap-[8px] p-[8px] text-xs">
                    <div className="max-h-[180px] overflow-auto whitespace-pre-wrap rounded bg-[var(--semi-color-fill-0)] p-[6px]">
                      {c.old_content || '(空)'}
                    </div>
                    <div className="max-h-[180px] overflow-auto whitespace-pre-wrap rounded bg-[var(--semi-color-fill-0)] p-[6px]">
                      {c.new_content || '(空)'}
                    </div>
                  </div>
                </Collapsible>
              </div>
            );
          })}
        </div>
        {changes.length < total ? (
          <div className="mt-[8px] text-center">
            <Button
              size="small"
              loading={loadingDiff}
              onClick={() => {
                if (baseId) {
                  loadDiff(baseId, page + 1, true);
                }
              }}
            >
              加载更多（已显示 {changes.length} / {total}）
            </Button>
          </div>
        ) : null}
      </div>

      <Button
        size="small"
        theme="borderless"
        onClick={() => setAdvancedOpen(o => !o)}
      >
        {advancedOpen ? '收起高级选项 ▲' : '高级选项（门禁设置）▼'}
      </Button>
      <Collapsible isOpen={advancedOpen}>
        <div className="mt-[8px] rounded-[6px] bg-[var(--semi-color-fill-0)] p-[12px]">
          <div className="flex items-center justify-between">
            <span className="text-xs">
              创建时预先声明跳过门禁（force_gate，默认关闭）
            </span>
            <Switch checked={forceGate} onChange={v => setForceGate(v)} />
          </div>
          {forceGate ? (
            <div className="mt-[8px]">
              <TextArea
                value={forceReason}
                onChange={v => setForceReason(v)}
                rows={3}
                placeholder="请填写强制跳过门禁原因（6~500 字）"
              />
              <div
                className={`mt-[4px] text-xs ${
                  forceInvalid
                    ? 'text-red-500'
                    : 'text-[var(--semi-color-text-2)]'
                }`}
              >
                已输入 {forceLen} 字（要求 6..500 字）
              </div>
            </div>
          ) : null}
        </div>
      </Collapsible>
    </Modal>
  );
};
