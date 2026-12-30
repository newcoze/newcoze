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

import { tr } from '@newcoze-arch/i18n';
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

const computeNextKnowledgeVersion = (
  releases: Array<{ version?: string }>,
): string => {
  let best: [number, number, number] | null = null;
  for (const r of releases) {
    const m = SEMVER_RE.exec((r.version || '').trim());
    if (!m) {
      continue;
    }
    const tuple: [number, number, number] = [
      Number(m[1]),
      Number(m[2]),
      Number(m[3]),
    ];
    if (
      !best ||
      tuple[0] > best[0] ||
      (tuple[0] === best[0] && tuple[1] > best[1]) ||
      (tuple[0] === best[0] && tuple[1] === best[1] && tuple[2] > best[2])
    ) {
      best = tuple;
    }
  }
  if (!best) {
    return 'v1.0.0';
  }
  return `v${best[0]}.${best[1]}.${best[2] + 1}`;
};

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
          Toast.error(
            res?.msg || tr('加载变更差异失败', 'Failed to load version diff'),
          );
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
        Toast.error(
          tr('加载变更差异时网络异常', 'Network error while loading diff'),
        );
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
          status: 0,
          page: 1,
          size: 100,
        });
        const allReleases = rel?.releases ?? [];
        setVersion(computeNextKnowledgeVersion(allReleases));
        const active = allReleases.filter(r => r.status === 2);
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
        Toast.error(
          tr(
            '查询当前线上版本失败',
            'Failed to query current published version',
          ),
        );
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
        Toast.success(
          tr(
            `已开始构建并发布版本 ${res.version || ''}`,
            `Started building release ${res.version || ''}`,
          ),
        );
        onClose();
        onCreated(res.release_id);
        return;
      }
      if (res?.code === 105000042) {
        Toast.warning(
          tr(
            '当前已有版本正在发布中，请等待其完成',
            'Another version is currently publishing; please wait for it to finish',
          ),
        );
        onClose();
        onBuildingConflict();
        return;
      }
      if (res?.code === 105000040) {
        Toast.error(
          tr(
            '保留的历史版本已达 50 个上限，请先彻底清除不再使用的已下架版本后重试',
            'Reached the 50-version retention limit. Purge unused unlisted versions and try again.',
          ),
        );
        return;
      }
      Toast.error(
        res?.msg || tr('创建发布任务失败', 'Failed to create release'),
      );
    } catch (e) {
      Toast.error(
        tr(
          '发布请求网络异常，请稍后重试',
          'Network error while submitting release',
        ),
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      visible={visible}
      onCancel={onClose}
      title={tr(
        '发布知识库新版本（上线供工作流与 SDK 检索）',
        'Publish New Knowledge Base Version',
      )}
      width={900}
      okText={tr('确认发布', 'Publish')}
      cancelText={tr('取消', 'Cancel')}
      confirmLoading={submitting}
      okButtonProps={{
        loading: submitting,
        disabled: versionInvalid || forceInvalid,
      }}
      onOk={handleSubmit}
    >
      <div className="mb-[12px] text-xs text-[var(--semi-color-text-2)]">
        {tr(
          '发布会将当前草稿内容生成独立线上版本：未指定版本号的 SDK 检索请求与工作流将自动切到最新线上版本，已锁定历史版本号的线上业务不受影响。',
          'Publishing turns the current draft into an isolated live version: SDK retrieval calls and flows tracking "latest" switch to it once ready, while callers pinned to an older version remain unaffected.',
        )}
      </div>

      {embeddingProfileDeleted ? (
        <Banner
          className="mb-[12px]"
          type="warning"
          description={
            defaultProfileName
              ? tr(
                  `当前知识库原使用的向量模型已被管理员移除。本次发布将自动切换至平台默认模型「${defaultProfileName}${
                    defaultEmbeddingDim ? ` · ${defaultEmbeddingDim}维` : ''
                  }」并重新生成全部文档索引，耗时相对较长。`,
                  `The previous embedding model was removed by an admin. This release will rebuild all document indexes with the platform default "${defaultProfileName}${
                    defaultEmbeddingDim ? ` · ${defaultEmbeddingDim}d` : ''
                  }", which may take longer.`,
                )
              : tr(
                  '当前知识库原使用的向量模型已被管理员移除，且平台尚未配置新的默认向量模型，请联系管理员先完成配置后再发布。',
                  'The previous embedding model was removed and no platform default embedding model is configured. Contact an admin before publishing.',
                )
          }
        />
      ) : needsReembed ? (
        <Banner
          className="mb-[12px]"
          type="info"
          description={tr(
            `平台默认向量模型已更新为「${defaultProfileName || '新默认模型'}${
              defaultEmbeddingDim ? ` · ${defaultEmbeddingDim}维` : ''
            }」（当前草稿使用「${currentProfileName || '旧模型'}」）。本次发布将用新模型重新构建索引，耗时相对较长；已在线上运行的历史版本不受影响。`,
            `Platform default embedding model is now "${defaultProfileName || 'new default'}${
              defaultEmbeddingDim ? ` · ${defaultEmbeddingDim}d` : ''
            }" (draft currently uses "${currentProfileName || 'previous model'}"). This release will rebuild indexes with the new model while existing live versions continue running unaffected.`,
          )}
        />
      ) : null}

      {hasProcessingDocs && !needsReembed && !embeddingProfileDeleted ? (
        <Banner
          className="mb-[12px]"
          type="warning"
          description={tr(
            '仍有文档正在解析和建立索引中，请等待所有文档处理就绪后再发布，以免线上内容缺失。',
            'Some documents are still being parsed and indexed. Wait until processing finishes before publishing so no content is missed.',
          )}
        />
      ) : null}

      <div className="mb-[12px] flex flex-col gap-[6px]">
        <span className="text-sm font-medium">
          {tr(
            '版本号（递增语义化版本号，留空自动递增）',
            'Version (SemVer, leave blank to auto-increment)',
          )}
        </span>
        <UIInput
          value={version}
          onChange={v => setVersion(v)}
          placeholder={tr(
            '留空自动递增修订号，例如 v1.0.3（SDK 调用时可按此版本号锁定检索）',
            'Auto-increments patch version if blank, e.g. v1.0.3 (SDK callers can pin this version)',
          )}
          showClear
        />
        {versionInvalid ? (
          <span className="text-xs text-red-500">
            {tr(
              '版本号格式须为 vX.Y.Z（例如 v1.0.3，数字段不能以 0 开头）',
              'Version must follow vX.Y.Z format (e.g. v1.0.3, without leading zeros)',
            )}
          </span>
        ) : null}
      </div>

      <div className="mb-[12px] rounded-[6px] border border-solid border-[var(--semi-color-border)] p-[12px]">
        <div className="mb-[8px] flex items-center justify-between">
          <span className="text-sm font-medium">
            {tr(
              '本次上线内容变更预览',
              'Pending Content Changes vs. Live Version',
            )}
          </span>
          <span className="text-xs text-[var(--semi-color-text-2)]">
            {baseId
              ? tr(
                  '对比当前线上最新版本与待发布草稿',
                  'Comparing current live version against draft',
                )
              : tr('首次发布上线', 'Initial release')}
          </span>
        </div>
        {baseId === null ? (
          <div className="py-[12px] text-sm text-[var(--semi-color-text-2)]">
            {tr(
              '首次发布，当前草稿中的全部文档片段将作为首个线上版本生效',
              'First release—all document chunks in the draft will go live',
            )}
          </div>
        ) : null}
        {summary ? (
          <div className="mb-[10px] flex gap-[8px] text-xs">
            <span className="rounded bg-green-50 px-[8px] py-[2px] text-green-700">
              {tr(
                `+新增片段 ${summary.added_count ?? 0}`,
                `+${summary.added_count ?? 0} added`,
              )}
            </span>
            <span className="rounded bg-orange-50 px-[8px] py-[2px] text-orange-600">
              {tr(
                `修改片段 ${summary.modified_count ?? 0}`,
                `${summary.modified_count ?? 0} modified`,
              )}
            </span>
            <span className="rounded bg-red-50 px-[8px] py-[2px] text-red-600">
              {tr(
                `-移除片段 ${summary.deleted_count ?? 0}`,
                `-${summary.deleted_count ?? 0} removed`,
              )}
            </span>
            <span className="rounded bg-[var(--semi-color-fill-0)] px-[8px] py-[2px] text-[var(--semi-color-text-1)]">
              {tr(
                `文档 +${summary.doc_added_count ?? 0} / -${summary.doc_deleted_count ?? 0}`,
                `Docs +${summary.doc_added_count ?? 0} / -${summary.doc_deleted_count ?? 0}`,
              )}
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
                      ? tr('[新增]', '[Added]')
                      : c.change_type === 2
                        ? tr('[删除]', '[Removed]')
                        : tr('[修改]', '[Modified]')}{' '}
                    {c.document_name || c.document_id} · {c.slice_id}
                  </span>
                  <Button size="small" theme="borderless">
                    {open ? tr('收起', 'Collapse') : tr('查看差异', 'Details')}
                  </Button>
                </div>
                <Collapsible isOpen={open}>
                  <div className="grid grid-cols-2 gap-[8px] p-[8px] text-xs">
                    <div className="max-h-[180px] overflow-auto whitespace-pre-wrap rounded bg-[var(--semi-color-fill-0)] p-[6px]">
                      {c.old_content || tr('(空)', '(Empty)')}
                    </div>
                    <div className="max-h-[180px] overflow-auto whitespace-pre-wrap rounded bg-[var(--semi-color-fill-0)] p-[6px]">
                      {c.new_content || tr('(空)', '(Empty)')}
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
              {tr(
                `加载更多（已显示 ${changes.length} / ${total}）`,
                `Load more (${changes.length} / ${total} shown)`,
              )}
            </Button>
          </div>
        ) : null}
      </div>

      <Button
        size="small"
        theme="borderless"
        onClick={() => setAdvancedOpen(o => !o)}
      >
        {advancedOpen
          ? tr('收起高级选项 ▲', 'Hide Advanced Options ▲')
          : tr('高级选项（质量门禁）▼', 'Advanced Options (Quality Gate) ▼')}
      </Button>
      <Collapsible isOpen={advancedOpen}>
        <div className="mt-[8px] rounded-[6px] bg-[var(--semi-color-fill-0)] p-[12px]">
          <div className="flex items-center justify-between">
            <span className="text-xs">
              {tr(
                '本次发布跳过召回质量门禁检查（默认关闭，仅在紧急发版时开启）',
                'Bypass retrieval quality gate for this release (off by default; use only for urgent rollouts)',
              )}
            </span>
            <Switch checked={forceGate} onChange={v => setForceGate(v)} />
          </div>
          {forceGate ? (
            <div className="mt-[8px]">
              <TextArea
                value={forceReason}
                onChange={v => setForceReason(v)}
                rows={3}
                placeholder={tr(
                  '请填写跳过质量门禁的业务原因（6~500 字，将记录在版本审计信息中）',
                  'Explain why the quality gate is bypassed (6–500 characters, recorded in release history)',
                )}
              />
              <div
                className={`mt-[4px] text-xs ${
                  forceInvalid
                    ? 'text-red-500'
                    : 'text-[var(--semi-color-text-2)]'
                }`}
              >
                {tr(
                  `已输入 ${forceLen} 字（要求 6~500 字）`,
                  `${forceLen} / 500 characters (minimum 6)`,
                )}
              </div>
            </div>
          ) : null}
        </div>
      </Collapsible>
    </Modal>
  );
};
