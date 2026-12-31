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

/* eslint-disable @newcoze-arch/max-line-per-function, max-lines -- release panel aggregates sub-drawers */
import { useCallback, useEffect, useState } from 'react';

import {
  useKnowledgeParams,
  useKnowledgeStore,
} from '@newcoze-data/knowledge-stores';
import { tr } from '@newcoze-arch/i18n';
import {
  Banner,
  Button,
  Checkbox,
  InputNumber,
  Modal,
  Popconfirm,
  Radio,
  RadioGroup,
  Select,
  SideSheet,
  Space,
  Switch,
  Table,
  Tag,
  TextArea,
  Toast,
  Tooltip,
  Typography,
  UIInput,
} from '@newcoze-arch/bot-semi';
import type {
  EvalCaseInfo,
  ReleaseGateResult,
  ReleaseInfo,
  RetrieveTestSlice,
} from '@newcoze-arch/bot-api/knowledge';
import { KnowledgeApi } from '@newcoze-arch/bot-api';

import { PublishModal } from './publish-modal';
import { DiffModal, SlicesDrawer } from './diff-modal';
import { DependentsModal, formatTs } from './dependents-modal';

const getBuildingStageLabel = (stage: number): string => {
  switch (stage) {
    case 0:
      return tr('向量索引重建中 (0/3)', 'Rebuilding Embeddings (0/3)');
    case 1:
      return tr('线上内容生成中 (1/3)', 'Snapshotting Content (1/3)');
    case 2:
      return tr('检索索引构建中 (2/3)', 'Building Search Index (2/3)');
    case 3:
      return tr('召回质量检验中 (3/3)', 'Running Quality Gate (3/3)');
    default:
      return tr(`构建中 (${stage})`, `Building (${stage})`);
  }
};

const statusTag = (r: ReleaseInfo) => {
  switch (r.status) {
    case 1: {
      const stage = r.stage ?? 0;
      const stageLabel = getBuildingStageLabel(stage);
      return (
        <Tooltip content={r.last_error || stageLabel}>
          <Tag color="amber" type="light">
            {stageLabel}
          </Tag>
        </Tooltip>
      );
    }
    case 2:
      return (
        <Tag color="green" type="light">
          {tr('线上生效', 'Live')}
        </Tag>
      );
    case 3:
      return (
        <Tooltip content={r.revoked_reason || tr('已下架', 'Unlisted')}>
          <Tag color="grey" type="light">
            {tr('已下架', 'Unlisted')}
          </Tag>
        </Tooltip>
      );
    default:
      return (
        <Tag color="grey" type="solid">
          {tr('已清除', 'Purged')}
        </Tag>
      );
  }
};

const gateTag = (
  g?: ReleaseGateResult,
  onOpenDetail?: (g: ReleaseGateResult) => void,
) => {
  if (!g) {
    return <span className="text-xs">-</span>;
  }
  switch (g.status) {
    case 'passed':
      return <Tag color="green">{tr('通过', 'Passed')}</Tag>;
    case 'forced':
      return <Tag color="purple">{tr('人工放行', 'Forced')}</Tag>;
    case 'warn':
      return <Tag color="orange">{tr('告警放行', 'Warning')}</Tag>;
    case 'skipped':
      return (
        <Tooltip
          content={
            g.reason ||
            tr('未配置评测用例，自动跳过', 'Skipped (no eval cases)')
          }
        >
          <Tag color="blue">{tr('跳过', 'Skipped')}</Tag>
        </Tooltip>
      );
    case 'failed':
      return (
        <Tag
          color="red"
          className="cursor-pointer"
          onClick={() => onOpenDetail?.(g)}
        >
          {tr('未通过（点击查看）', 'Failed (View)')}
        </Tag>
      );
    default:
      return <Tag>{g.status || '-'}</Tag>;
  }
};

const parseGateConfig = (raw?: string) => {
  const fallback = {
    mode: 'block',
    top_k: 10,
    max_hit_rate_drop: 0.05,
    max_mrr_drop: 0.05,
  };
  if (!raw) {
    return fallback;
  }
  try {
    const obj = JSON.parse(raw);
    if (obj && typeof obj === 'object') {
      return { ...fallback, ...obj };
    }
  } catch {
    return fallback;
  }
  return fallback;
};

export const ReleasePanel = () => {
  const params = useKnowledgeParams();
  const dataSetDetail = useKnowledgeStore(s => s.dataSetDetail);
  const canEdit = useKnowledgeStore(s => s.canEdit);
  const setDataSetDetail = useKnowledgeStore(s => s.setDataSetDetail);

  const datasetId = dataSetDetail?.dataset_id || params.datasetID || '';
  const spaceId = String(dataSetDetail?.space_id || params.spaceID || '');

  const [loading, setLoading] = useState(false);
  const [releases, setReleases] = useState<ReleaseInfo[]>([]);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [latestLabel, setLatestLabel] = useState<string>(() =>
    tr('未发布', 'Unpublished'),
  );
  const [trackedReleaseId, setTrackedReleaseId] = useState<string>('');
  const [publishOpen, setPublishOpen] = useState(false);
  const [evalOpen, setEvalOpen] = useState(false);
  const [gateCfgOpen, setGateCfgOpen] = useState(false);
  const [dependentsFor, setDependentsFor] = useState<ReleaseInfo | null>(null);
  const [slicesFor, setSlicesFor] = useState<ReleaseInfo | null>(null);
  const [diffState, setDiffState] = useState<{
    open: boolean;
    baseId?: string;
    targetId?: string;
  }>({ open: false });
  const [forcePassFor, setForcePassFor] = useState<ReleaseInfo | null>(null);
  const [forceReason, setForceReason] = useState('');
  const [gateDetail, setGateDetail] = useState<ReleaseGateResult | null>(null);
  const [purgeTarget, setPurgeTarget] = useState<ReleaseInfo | null>(null);
  const [purgeInUse, setPurgeInUse] = useState(0);
  const [purgeAck, setPurgeAck] = useState(false);
  const [purgeSubmitting, setPurgeSubmitting] = useState(false);
  const [revokeStep2Target, setRevokeStep2Target] = useState<{
    release: ReleaseInfo;
    dependents: Array<{
      workflow_id?: string;
      workflow_name?: string;
      workflow_version?: string;
    }>;
  } | null>(null);
  const [revokeSubmitting, setRevokeSubmitting] = useState(false);

  const handleClickRevoke = useCallback(
    (r: ReleaseInfo) => {
      Modal.confirm({
        title: tr(
          `确认下架版本 ${r.version || ''}？`,
          `Unlist Version ${r.version || ''}?`,
        ),
        content: tr(
          '下架操作不可逆。下架后该版本将无法再被工作流、对话流或 SDK 检索调用。',
          'This action is irreversible. Once unlisted, this version can no longer be invoked by workflows, chatflows, or SDK retrieval calls.',
        ),
        okText: tr('确认下架', 'Unlist'),
        cancelText: tr('取消', 'Cancel'),
        okButtonProps: { type: 'danger' },
        onOk: async () => {
          try {
            const depRes = await KnowledgeApi.ListKnowledgeDependents({
              dataset_id: datasetId,
              release_id: r.release_id || '',
              page: 1,
              size: 50,
            });
            const dependents = depRes?.dependents ?? [];
            if (dependents.length > 0) {
              setRevokeStep2Target({ release: r, dependents });
              return;
            }
            await runSimpleAction(
              () =>
                KnowledgeApi.RevokeRelease({
                  dataset_id: datasetId,
                  release_id: r.release_id || '',
                  reason: 'manual revoke from console',
                }),
              tr('版本已下架', 'Version unlisted'),
            );
          } catch (e) {
            Toast.error(
              tr('检查引用关系失败', 'Failed to check referencing flows'),
            );
          }
        },
      });
    },
    [datasetId],
  );

  const handleConfirmRevokeStep2 = useCallback(async () => {
    if (!revokeStep2Target) {
      return;
    }
    setRevokeSubmitting(true);
    try {
      await runSimpleAction(
        () =>
          KnowledgeApi.RevokeRelease({
            dataset_id: datasetId,
            release_id: revokeStep2Target.release.release_id || '',
            reason: 'manual revoke from console (confirmed with dependents)',
          }),
        tr('版本已下架', 'Version unlisted'),
      );
      setRevokeStep2Target(null);
    } finally {
      setRevokeSubmitting(false);
    }
  }, [datasetId, revokeStep2Target]);

  const size = 20;

  const loadList = useCallback(
    async (p = page) => {
      if (!datasetId) {
        return;
      }
      setLoading(true);
      try {
        const [listRes, latestRes] = await Promise.all([
          KnowledgeApi.ListRelease({
            dataset_id: datasetId,
            page: p,
            size,
            status: 0,
          }),
          KnowledgeApi.ListRelease({
            dataset_id: datasetId,
            status: 2,
            page: 1,
            size: 100,
          }),
        ]);
        if (listRes?.code === 0) {
          const rows = listRes.releases ?? [];
          setReleases(rows);
          setTotal(Number(listRes.total || 0));
          setPage(p);
          const building = rows.find(r => r.status === 1);
          if (building?.release_id) {
            setTrackedReleaseId(prev =>
              prev || building.release_id
                ? prev || building.release_id || ''
                : '',
            );
          }
        } else {
          Toast.error(
            listRes?.msg || tr('加载版本列表失败', 'Failed to load versions'),
          );
        }
        if (latestRes?.code === 0) {
          const actives = latestRes.releases ?? [];
          const cur = actives.find(r => r.is_latest === true);
          setLatestLabel(
            cur?.version ||
              dataSetDetail?.latest_version ||
              tr('未发布', 'Unpublished'),
          );
        }
      } catch {
        Toast.error(
          tr('加载版本列表网络异常', 'Network error while loading versions'),
        );
      } finally {
        setLoading(false);
      }
    },
    [datasetId, page, dataSetDetail?.latest_version],
  );

  useEffect(() => {
    if (datasetId) {
      loadList(1);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [datasetId]);

  // 11.4.3 发布状态轮询：1500ms；document.hidden 暂停并在恢复可见时立即拉一次；
  // 停止条件：status!==1、gate failed、连续 10 次网络层异常、30 分钟兜底。
  useEffect(() => {
    if (!trackedReleaseId || !datasetId) {
      return;
    }
    let stopped = false;
    let netErrors = 0;
    const startedAt = Date.now();

    const stop = () => {
      if (stopped) {
        return;
      }
      stopped = true;
      window.clearInterval(timer);
      document.removeEventListener('visibilitychange', onVis);
      setTrackedReleaseId('');
    };

    const updateRow = (rel: ReleaseInfo) => {
      setReleases(prev =>
        prev.map(item =>
          item.release_id === rel.release_id ? { ...item, ...rel } : item,
        ),
      );
    };

    const tick = async () => {
      if (stopped || document.hidden) {
        return;
      }
      if (Date.now() - startedAt > 30 * 60 * 1000) {
        stop();
        Toast.warning(
          tr(
            '版本构建耗时超过 30 分钟，已暂停自动刷新，请手动刷新查看进度',
            'Release build exceeded 30 minutes; auto-polling paused. Refresh manually to check progress.',
          ),
        );
        return;
      }
      try {
        const res = await KnowledgeApi.GetReleaseDetail({
          dataset_id: datasetId,
          release_id: trackedReleaseId,
        });
        if (res?.code !== 0 || !res.release) {
          return;
        }
        netErrors = 0;
        const rel = res.release;
        updateRow(rel);
        if (rel.status !== 1 || rel.gate_result?.status === 'failed') {
          stop();
          await loadList();
          if (rel.status === 2) {
            Toast.success(
              tr(
                `版本 ${rel.version || ''} 已上线生效，SDK 与工作流现可检索`,
                `Version ${rel.version || ''} is now live for SDK and workflow queries`,
              ),
            );
            KnowledgeApi.DatasetDetail({
              dataset_ids: [datasetId],
              space_id: spaceId || undefined,
            })
              .then(detailRes => {
                const updated = detailRes?.dataset_details?.[datasetId];
                if (updated) {
                  setDataSetDetail(updated);
                }
              })
              .catch(() => undefined);
          } else if (rel.gate_result?.status === 'failed') {
            Toast.warning(
              tr(
                '召回质量门禁未通过，新版本暂未切流上线',
                'Quality gate check did not pass; live traffic remains on the previous version',
              ),
            );
          }
        }
      } catch {
        netErrors += 1;
        if (netErrors >= 10) {
          stop();
          Toast.error(
            tr(
              '网络连续异常，已暂停自动刷新，请手动刷新页面',
              'Repeated network errors; auto-polling paused. Refresh the page manually.',
            ),
          );
        }
      }
    };

    const onVis = () => {
      if (!document.hidden) {
        tick();
      }
    };

    const timer = window.setInterval(tick, 1500);
    document.addEventListener('visibilitychange', onVis);
    return () => {
      stopped = true;
      window.clearInterval(timer);
      document.removeEventListener('visibilitychange', onVis);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [trackedReleaseId, datasetId]);

  const runSimpleAction = async (
    fn: () => Promise<{ code: number; msg: string }>,
    okMsg: string,
  ) => {
    try {
      const res = await fn();
      if (res?.code === 0) {
        Toast.success(okMsg);
        loadList();
      } else {
        Toast.error(res?.msg || tr('操作失败', 'Action failed'));
      }
    } catch {
      Toast.error(tr('请求网络异常', 'Network error'));
    }
  };

  const openPurge = async (r: ReleaseInfo) => {
    let inUse = 0;
    try {
      const dep = await KnowledgeApi.ListKnowledgeDependents({
        dataset_id: datasetId,
        release_id: r.release_id || '',
        page: 1,
        size: 1,
      });
      if (dep?.code === 0) {
        inUse = Number(dep.total || 0);
      } else {
        const detail = await KnowledgeApi.GetReleaseDetail({
          dataset_id: datasetId,
          release_id: r.release_id || '',
        });
        inUse = Number(detail?.release?.in_use_count || 0);
      }
    } catch {
      inUse = 0;
    }
    setPurgeInUse(inUse);
    setPurgeAck(false);
    setPurgeTarget(r);
  };

  const doPurge = async (confirmInUse: boolean) => {
    if (!purgeTarget?.release_id) {
      return;
    }
    setPurgeSubmitting(true);
    try {
      const res = await KnowledgeApi.PurgeRelease({
        dataset_id: datasetId,
        release_id: purgeTarget.release_id,
        confirm_in_use: confirmInUse,
      });
      if (res?.code === 0) {
        Toast.success(tr('已彻底清除该历史版本', 'Historical version purged'));
        setPurgeTarget(null);
        loadList();
      } else if (res?.code === 105000039) {
        // 兜底：后端判定仍有引用时进入强制确认态
        setPurgeInUse(prev => (prev > 0 ? prev : 1));
        setPurgeAck(false);
        Toast.warning(
          res.msg ||
            tr(
              '该版本仍被线上已发布流程引用，需勾选风险确认后才可强制清除',
              'This version is still referenced by published flows; confirm the risk checkbox to purge',
            ),
        );
      } else {
        Toast.error(res?.msg || tr('清除失败', 'Failed to purge'));
      }
    } catch {
      Toast.error(tr('清除请求网络异常', 'Network error while purging'));
    } finally {
      setPurgeSubmitting(false);
    }
  };

  const forceReasonValid = (() => {
    const len = forceReason.trim().length;
    return len >= 6 && len <= 500 && !!forceReason.trim();
  })();

  const columns = [
    {
      title: tr('版本号', 'Version'),
      dataIndex: 'version',
      render: (_: unknown, r: ReleaseInfo) => (
        <Space spacing="tight">
          <Typography.Text strong>{r.version || '-'}</Typography.Text>
          {r.is_latest ? (
            <Tag color="blue">{tr('默认线上版本', 'Default (latest)')}</Tag>
          ) : null}
        </Space>
      ),
    },
    {
      title: tr('状态', 'Status'),
      dataIndex: 'status',
      render: (_: unknown, r: ReleaseInfo) => statusTag(r),
    },
    {
      title: tr('文档 / 片段数', 'Docs / Chunks'),
      dataIndex: 'slice_count',
      render: (_: unknown, r: ReleaseInfo) =>
        `${r.doc_count ?? 0} / ${r.slice_count ?? 0}`,
    },
    {
      title: tr('索引向量模型', 'Embedding Model'),
      dataIndex: 'embedding_profile_id',
      render: (_: unknown, r: ReleaseInfo) => {
        if (r.embedding_profile_deleted) {
          return (
            <Tooltip
              content={tr(
                '该版本绑定的向量模型已被管理员删除，线上语义与混合检索将报错。请重新发布新版本以切换至当前默认模型',
                'The embedding model bound to this version was deleted by an admin; semantic and hybrid retrieval will fail. Publish a new version to migrate.',
              )}
            >
              <Tag color="red" type="light">
                {tr('模型已移除', 'Model Removed')}
              </Tag>
            </Tooltip>
          );
        }
        const label =
          r.embedding_profile_name ||
          (r.embedding_profile_id ? `#${r.embedding_profile_id}` : '-');
        return (
          <span className="text-xs text-[var(--semi-color-text-1)]">
            {label}
            {r.embedding_dim
              ? tr(` · ${r.embedding_dim}维`, ` · ${r.embedding_dim}d`)
              : ''}
          </span>
        );
      },
    },
    {
      title: tr('质量门禁', 'Quality Gate'),
      dataIndex: 'gate_result',
      render: (_: unknown, r: ReleaseInfo) =>
        gateTag(r.gate_result, g => setGateDetail(g)),
    },
    {
      title: tr('线上流程引用', 'Flow References'),
      dataIndex: 'release_id',
      render: (_: unknown, r: ReleaseInfo) => (
        <Button
          size="small"
          theme="borderless"
          onClick={() => setDependentsFor(r)}
        >
          {tr('查看引用', 'View Flows')}
        </Button>
      ),
    },
    {
      title: tr('发布时间', 'Published At'),
      dataIndex: 'created_at',
      render: (_: unknown, r: ReleaseInfo) => {
        const pub = Number(r.published_at || 0);
        return formatTs(pub ? r.published_at : r.created_at);
      },
    },
    {
      title: tr('操作', 'Actions'),
      dataIndex: 'op',
      width: 420,
      render: (_: unknown, r: ReleaseInfo) => {
        const isGateFailed = r.gate_result?.status === 'failed';
        const dataCopied = Boolean(
          r.data_copied ??
            (r as ReleaseInfo & { dataCopied?: boolean }).dataCopied,
        );
        const viewable =
          r.status === 2 ||
          r.status === 3 ||
          isGateFailed ||
          dataCopied;
        const notCopiedYet =
          Boolean(r.last_error) && !dataCopied && r.status !== 2 && r.status !== 3;
        return (
          <Space wrap spacing="tight">
            {viewable ? (
              <>
                <Button size="small" onClick={() => setSlicesFor(r)}>
                  {tr('查看片段', 'View Chunks')}
                </Button>
                <Button
                  size="small"
                  onClick={() =>
                    setDiffState({
                      open: true,
                      baseId: r.release_id,
                      targetId: '0',
                    })
                  }
                >
                  {tr('版本对比', 'Compare')}
                </Button>
              </>
            ) : (
              <Tooltip
                content={
                  notCopiedYet
                    ? tr(
                        '版本数据尚未复制完成，请稍后重试或联系管理员',
                        'Version data is not copied yet, please retry later or contact admin',
                      )
                    : tr(
                        '版本构建完成后才可查看收录片段与对比差异',
                        'Chunks and version comparison are available once building finishes',
                      )
                }
              >
                <span className="inline-flex gap-[4px]">
                  <Button size="small" disabled>
                    {tr('查看片段', 'View Chunks')}
                  </Button>
                  <Button size="small" disabled>
                    {tr('版本对比', 'Compare')}
                  </Button>
                </span>
              </Tooltip>
            )}
            {r.gate_result ? (
              <Button
                size="small"
                onClick={() => setGateDetail(r.gate_result || null)}
              >
                {tr('发布门禁报告', 'Gate Report')}
              </Button>
            ) : null}
            {r.status === 2 && !r.is_latest ? (
              <Popconfirm
                title={tr('设为默认线上版本', 'Set as Default Live Version')}
                content={tr(
                  '切换后，未指定具体版本号的 SDK 检索请求与线上流程将立即改用该版本。确定继续？',
                  'SDK retrieval calls and live flows that do not pin a version will immediately query this version. Continue?',
                )}
                onConfirm={() =>
                  runSimpleAction(
                    () =>
                      KnowledgeApi.SetLatestRelease({
                        dataset_id: datasetId,
                        release_id: r.release_id || '',
                      }),
                    tr('已切换为默认线上版本', 'Default live version updated'),
                  )
                }
              >
                <Button size="small">{tr('设为默认版', 'Set Default')}</Button>
              </Popconfirm>
            ) : null}
            {r.status === 2 ? (
              <Button
                size="small"
                type="danger"
                onClick={() => handleClickRevoke(r)}
              >
                {tr('下架', 'Unlist')}
              </Button>
            ) : null}
            {r.status === 3 ? (
              <Button size="small" type="danger" onClick={() => openPurge(r)}>
                {tr('彻底清除', 'Purge')}
              </Button>
            ) : null}
            {r.status === 1 ? (
              <>
                <Popconfirm
                  title={tr('取消本次发布任务？', 'Cancel This Release Build?')}
                  content={tr(
                    '将终止当前后台构建任务（已分配的版本号不再重复使用），线上现行版本不受影响。',
                    'Stops this background build (the allocated version number will not be reused). Existing live versions remain unaffected.',
                  )}
                  onConfirm={() =>
                    runSimpleAction(
                      () =>
                        KnowledgeApi.CancelRelease({
                          dataset_id: datasetId,
                          release_id: r.release_id || '',
                        }),
                      tr('已取消发布任务', 'Release task cancelled'),
                    )
                  }
                >
                  <Button size="small">{tr('取消', 'Cancel')}</Button>
                </Popconfirm>
                {r.last_error ||
                r.gate_result?.status === 'failed' ||
                r.stage === 3 ? (
                  <Button
                    size="small"
                    onClick={() =>
                      runSimpleAction(
                        () =>
                          KnowledgeApi.RetryRelease({
                            dataset_id: datasetId,
                            release_id: r.release_id || '',
                          }),
                        tr(
                          '已重新触发构建与质量检验',
                          'Retrying build and quality gate check',
                        ),
                      )
                    }
                  >
                    {tr('重试', 'Retry')}
                  </Button>
                ) : null}
                {r.gate_result?.status === 'failed' ? (
                  <Button
                    size="small"
                    type="warning"
                    onClick={() => {
                      setForceReason('');
                      setForcePassFor(r);
                    }}
                  >
                    {tr('人工放行', 'Force Approve')}
                  </Button>
                ) : null}
              </>
            ) : null}
          </Space>
        );
      },
    },
  ];

  return (
    <div className="w-full rounded-[8px] bg-white p-[16px]">
      <div className="mb-[16px] flex flex-wrap items-center justify-between gap-[12px]">
        <div className="flex flex-col gap-[4px]">
          <Space>
            <span className="text-base font-semibold">
              {tr('线上版本管理', 'Published Versions')}
            </span>
            <Tag color="blue" type="light">
              {tr(
                `默认线上版本：${latestLabel}`,
                `Default Live Version: ${latestLabel}`,
              )}
            </Tag>
          </Space>
          <span className="text-xs text-[var(--semi-color-text-2)]">
            {tr(
              '日常增删改文档仅保存在草稿中；发布新版本后才对线上工作流与业务端 SDK 检索生效，也可由 SDK 按版本号精准查询指定历史版本。',
              'Document edits stay in draft until you publish a version. Live workflows and SDK retrieval calls query published versions, and SDK callers can pin a specific version when needed.',
            )}
          </span>
        </div>
        <Space wrap>
          <Button onClick={() => setEvalOpen(true)}>
            {tr('质量评测集', 'Eval Cases')}
          </Button>
          <Button onClick={() => setGateCfgOpen(true)}>
            {tr('发布门禁', 'Quality Gate')}
          </Button>
          <Button
            onClick={() =>
              setDiffState({ open: true, baseId: '0', targetId: '0' })
            }
          >
            {tr('版本对比', 'Compare Versions')}
          </Button>
          <Tooltip
            content={
              canEdit
                ? ''
                : tr(
                    '仅工作空间编辑成员可发布线上版本',
                    'Only workspace editors can publish new versions',
                  )
            }
          >
            <Button
              type="primary"
              disabled={!canEdit}
              onClick={() => setPublishOpen(true)}
            >
              {tr('发布新版本', 'Publish New Version')}
            </Button>
          </Tooltip>
        </Space>
      </div>

      {dataSetDetail?.embedding_profile_deleted ? (
        <Banner
          className="mb-[12px]"
          type="warning"
          description={
            dataSetDetail.default_embedding_profile_name
              ? tr(
                  `当前知识库原使用的向量模型已被管理员移除；发布新版本时将自动切换至平台默认模型「${dataSetDetail.default_embedding_profile_name}」并重新生成索引。`,
                  `The previous embedding model was removed by an admin. Publishing a new version will automatically migrate indexes to the platform default "${dataSetDetail.default_embedding_profile_name}".`,
                )
              : tr(
                  '当前知识库原使用的向量模型已被管理员移除，且平台尚未配置新的默认向量模型，请联系管理员处理。',
                  'The previous embedding model was removed and no platform default embedding model is configured. Contact an admin.',
                )
          }
        />
      ) : dataSetDetail?.needs_reembed_on_publish ? (
        <Banner
          className="mb-[12px]"
          type="info"
          description={tr(
            `平台默认向量模型已切换为「${dataSetDetail.default_embedding_profile_name || '新默认模型'}${
              dataSetDetail.default_embedding_dim
                ? ` · ${dataSetDetail.default_embedding_dim}维`
                : ''
            }」（当前草稿使用「${dataSetDetail.embedding_profile_name || '旧模型'}」）。下次发布新版本时将用新模型重建索引，现行线上版本不受影响。`,
            `Platform default embedding model changed to "${dataSetDetail.default_embedding_profile_name || 'new default'}${
              dataSetDetail.default_embedding_dim
                ? ` · ${dataSetDetail.default_embedding_dim}d`
                : ''
            }" (draft currently uses "${dataSetDetail.embedding_profile_name || 'previous model'}"). Your next published version will rebuild indexes with the new model while active live versions remain unaffected.`,
          )}
        />
      ) : null}

      <Table<ReleaseInfo>
        size="small"
        rowKey="release_id"
        loading={loading}
        dataSource={releases}
        columns={columns}
        pagination={{
          currentPage: page,
          pageSize: size,
          total,
          onPageChange: p => loadList(p),
        }}
      />

      <PublishModal
        visible={publishOpen}
        datasetId={datasetId}
        needsReembed={Boolean(dataSetDetail?.needs_reembed_on_publish)}
        embeddingProfileDeleted={Boolean(
          dataSetDetail?.embedding_profile_deleted,
        )}
        currentProfileName={dataSetDetail?.embedding_profile_name}
        defaultProfileName={dataSetDetail?.default_embedding_profile_name}
        defaultEmbeddingDim={dataSetDetail?.default_embedding_dim}
        onClose={() => setPublishOpen(false)}
        onCreated={relId => {
          loadList(1);
          setTrackedReleaseId(relId);
        }}
        onBuildingConflict={() => {
          loadList(1);
        }}
      />

      <DependentsModal
        visible={!!dependentsFor}
        datasetId={datasetId}
        releaseId={dependentsFor?.release_id}
        versionLabel={dependentsFor?.version}
        onClose={() => setDependentsFor(null)}
      />

      <SlicesDrawer
        visible={!!slicesFor}
        datasetId={datasetId}
        releaseId={slicesFor?.release_id}
        versionLabel={slicesFor?.version}
        onClose={() => setSlicesFor(null)}
      />

      <DiffModal
        visible={diffState.open}
        datasetId={datasetId}
        releases={releases}
        initialBaseId={diffState.baseId}
        initialTargetId={diffState.targetId}
        onClose={() => setDiffState({ open: false })}
      />

      <Modal
        visible={!!forcePassFor}
        onCancel={() => setForcePassFor(null)}
        title={tr(
          `人工放行质量门禁 · ${forcePassFor?.version || ''}`,
          `Force Approve Quality Gate · ${forcePassFor?.version || ''}`,
        )}
        okText={tr('确认放行上线', 'Approve & Go Live')}
        okButtonProps={{ disabled: !forceReasonValid }}
        onOk={async () => {
          if (!forcePassFor?.release_id || !forceReasonValid) {
            return;
          }
          const res = await KnowledgeApi.ForcePassRelease({
            dataset_id: datasetId,
            release_id: forcePassFor.release_id,
            force_reason: forceReason.trim(),
          });
          if (res?.code === 0) {
            Toast.success(tr('已人工放行上线', 'Release approved and live'));
            setForcePassFor(null);
            loadList();
          } else {
            Toast.error(res?.msg || tr('放行失败', 'Failed to approve'));
          }
        }}
      >
        <div className="mb-[8px] text-xs text-[var(--semi-color-text-2)]">
          {tr(
            `本次版本相较线上基线的命中率变化：命中率下跌 ${Number(
              (forcePassFor?.gate_result?.hit_drop ?? 0) * 100,
            ).toFixed(2)}%，排序质量（MRR）下跌 ${Number(
              (forcePassFor?.gate_result?.mrr_drop ?? 0) * 100,
            ).toFixed(2)}%。人工放行后该版本将立即作为线上版本生效。`,
            `Compared with the live baseline: Hit Rate drop ${Number(
              (forcePassFor?.gate_result?.hit_drop ?? 0) * 100,
            ).toFixed(2)}%, MRR drop ${Number(
              (forcePassFor?.gate_result?.mrr_drop ?? 0) * 100,
            ).toFixed(2)}%. Approving will make this version live immediately.`,
          )}
        </div>
        <TextArea
          value={forceReason}
          onChange={v => setForceReason(v)}
          rows={4}
          placeholder={tr(
            '请填写人工放行的业务原因（6~500 字）',
            'Explain why this version is being approved (6–500 characters)',
          )}
        />
        <div
          className={`mt-[4px] text-xs ${
            forceReasonValid
              ? 'text-[var(--semi-color-text-2)]'
              : 'text-red-500'
          }`}
        >
          {tr(
            `字数 ${forceReason.trim().length} / 500（最少 6 字）`,
            `${forceReason.trim().length} / 500 characters (minimum 6)`,
          )}
        </div>
      </Modal>

      <Modal
        visible={!!revokeStep2Target}
        onCancel={() => setRevokeStep2Target(null)}
        title={tr(
          `二次确认：强行下架版本 ${revokeStep2Target?.release.version || ''}`,
          `Confirm Force Unlist ${revokeStep2Target?.release.version || ''}`,
        )}
        okText={tr('我已知晓风险，确认下架', 'I Understand, Force Unlist')}
        cancelText={tr('取消', 'Cancel')}
        okButtonProps={{ type: 'danger', loading: revokeSubmitting }}
        onOk={handleConfirmRevokeStep2}
        width={560}
      >
        <div className="flex flex-col gap-[12px]">
          <Banner
            type="danger"
            fullMode={false}
            description={tr(
              `检测到以下 ${revokeStep2Target?.dependents.length ?? 0} 个工作流或对话流版本正在引用该知识库版本！继续下架将导致引用了该资源的版本不可用，且下架操作不可逆。`,
              `${revokeStep2Target?.dependents.length ?? 0} workflow/chatflow versions reference this knowledge version! Unlisting will make those referencing versions unavailable, and this action is irreversible.`,
            )}
          />
          <div className="flex flex-col gap-[6px] max-h-[240px] overflow-y-auto">
            {(revokeStep2Target?.dependents || []).map((dep, idx) => (
              <div
                key={`${dep.workflow_id || idx}-${dep.workflow_version || idx}`}
                className="flex items-center justify-between gap-[8px] px-[10px] py-[8px] rounded-[6px] border border-solid border-[var(--semi-color-border)]"
              >
                <span className="font-medium text-[13px] truncate">
                  {dep.workflow_name || dep.workflow_id || '-'}
                </span>
                <Tag size="small" color="cyan">
                  {dep.workflow_version || tr('已发布', 'Published')}
                </Tag>
              </div>
            ))}
          </div>
        </div>
      </Modal>

      <Modal
        visible={!!purgeTarget}
        onCancel={() => setPurgeTarget(null)}
        title={tr(
          `彻底清除历史版本 ${purgeTarget?.version || ''}`,
          `Purge Historical Version ${purgeTarget?.version || ''}`,
        )}
        okText={tr('确认彻底清除', 'Confirm Purge')}
        okButtonProps={{
          loading: purgeSubmitting,
          disabled: purgeInUse > 0 && !purgeAck,
        }}
        onOk={() => doPurge(purgeInUse > 0 || purgeAck)}
      >
        {purgeInUse > 0 ? (
          <div className="flex flex-col gap-[10px]">
            <Banner
              type="danger"
              description={tr(
                `检测到仍有 ${purgeInUse} 个线上已发布流程版本锁定了该知识库版本，彻底清除后无法恢复。`,
                `${purgeInUse} published flow versions still pin this knowledge version. Purging cannot be undone.`,
              )}
            />
            <Checkbox
              checked={purgeAck}
              onChange={e => setPurgeAck(!!e.target.checked)}
            >
              {tr(
                `我已知晓仍有 ${purgeInUse} 个线上流程引用该版本，清除后相关线上调用将失败`,
                `I understand ${purgeInUse} published flows still reference this version and their live calls will fail after purging`,
              )}
            </Checkbox>
          </div>
        ) : (
          <div className="text-sm">
            {tr(
              '当前没有已发布流程引用该版本。确认彻底删除其索引与历史数据？清除后不可恢复。',
              'No published flows reference this version. Permanently delete its index and historical snapshot? This cannot be undone.',
            )}
          </div>
        )}
      </Modal>

      <Modal
        visible={!!gateDetail}
        onCancel={() => setGateDetail(null)}
        footer={
          <Button onClick={() => setGateDetail(null)}>
            {tr('关闭', 'Close')}
          </Button>
        }
        title={tr('发布门禁报告 · 召回质量对比', 'Release Gate Report')}
      >
        {gateDetail ? (
          <div className="space-y-[8px] text-xs">
            <div>
              {tr(
                `结果：${gateDetail.status} · 策略：${gateDetail.mode || '-'} · Top K：${gateDetail.top_k ?? '-'} · 评测问题数：${gateDetail.cases_total ?? 0}`,
                `Status: ${gateDetail.status} · Mode: ${gateDetail.mode || '-'} · Top K: ${gateDetail.top_k ?? '-'} · Eval Cases: ${gateDetail.cases_total ?? 0}`,
              )}
            </div>
            {gateDetail.reason ? (
              <div>
                {tr('原因：', 'Reason: ')}
                {gateDetail.reason}
              </div>
            ) : null}
            {gateDetail.force_reason ? (
              <div>
                {tr('放行说明：', 'Approval note: ')}
                {gateDetail.force_reason}
              </div>
            ) : null}
            <Table
              size="small"
              pagination={false}
              dataSource={[
                {
                  key: 'hit_rate',
                  metric: tr('命中率 (Hit Rate)', 'Hit Rate'),
                  candidate: gateDetail.candidate?.hit_rate ?? 0,
                  baseline: gateDetail.baseline?.hit_rate,
                  drop: gateDetail.hit_drop ?? 0,
                },
                {
                  key: 'mrr',
                  metric: tr('首条排序质量 (MRR)', 'Ranking Quality (MRR)'),
                  candidate: gateDetail.candidate?.mrr ?? 0,
                  baseline: gateDetail.baseline?.mrr,
                  drop: gateDetail.mrr_drop ?? 0,
                },
                {
                  key: 'recall',
                  metric: tr('召回率 (Recall)', 'Recall'),
                  candidate: gateDetail.candidate?.recall ?? 0,
                  baseline: gateDetail.baseline?.recall,
                  drop: undefined,
                },
              ]}
              rowKey="key"
              columns={[
                { title: tr('评估指标', 'Metric'), dataIndex: 'metric' },
                {
                  title: tr('待发布版本', 'Candidate'),
                  dataIndex: 'candidate',
                  render: (v: number) => `${(v * 100).toFixed(2)}%`,
                },
                {
                  title: tr('当前线上版本', 'Live Baseline'),
                  dataIndex: 'baseline',
                  render: (v?: number) =>
                    v === undefined ? '-' : `${(v * 100).toFixed(2)}%`,
                },
                {
                  title: tr('回退幅度', 'Drop'),
                  dataIndex: 'drop',
                  render: (v?: number) =>
                    v === undefined ? '-' : `${(v * 100).toFixed(2)}%`,
                },
              ]}
            />
          </div>
        ) : null}
      </Modal>

      <EvalCasesDrawer
        visible={evalOpen}
        datasetId={datasetId}
        onClose={() => setEvalOpen(false)}
      />

      <GateConfigModal
        visible={gateCfgOpen}
        datasetId={datasetId}
        gateConfig={dataSetDetail?.gate_config}
        onSaved={nextJson => {
          if (dataSetDetail) {
            setDataSetDetail({ ...dataSetDetail, gate_config: nextJson });
          }
          setGateCfgOpen(false);
        }}
        onClose={() => setGateCfgOpen(false)}
      />
    </div>
  );
};

/* ---------------- Golden 评测集抽屉（11.4.4.3） ---------------- */

const EvalCasesDrawer = ({
  visible,
  datasetId,
  onClose,
}: {
  visible: boolean;
  datasetId: string;
  onClose: () => void;
}) => {
  const [cases, setCases] = useState<EvalCaseInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [docOptions, setDocOptions] = useState<
    Array<{ label: string; value: string }>
  >([]);
  const [editOpen, setEditOpen] = useState(false);
  const [editId, setEditId] = useState<string | undefined>();
  const [queryText, setQueryText] = useState('');
  const [docIds, setDocIds] = useState<string[]>([]);
  const [enabled, setEnabled] = useState(true);

  const size = 20;

  const load = useCallback(
    async (p = 1) => {
      setLoading(true);
      try {
        const res = await KnowledgeApi.ListEvalCases({
          dataset_id: datasetId,
          page: p,
          size,
        });
        if (res?.code === 0) {
          setCases(res.cases ?? []);
          setTotal(Number(res.total || 0));
          setPage(p);
        } else {
          Toast.error(
            res?.msg || tr('加载评测集失败', 'Failed to load eval cases'),
          );
        }
      } catch {
        Toast.error(
          tr('加载评测集网络异常', 'Network error while loading eval cases'),
        );
      } finally {
        setLoading(false);
      }
    },
    [datasetId],
  );

  const loadDocs = useCallback(async () => {
    const res = await KnowledgeApi.ListDocument({
      dataset_id: datasetId,
      page: 1,
      size: 100,
    });
    if (res?.code === 0) {
      setDocOptions(
        (res.document_infos ?? [])
          .filter(d => !!d.document_id)
          .map(d => ({
            value: d.document_id as string,
            label: `${d.name || ''} (${d.document_id})`,
          })),
      );
    }
  }, [datasetId]);

  useEffect(() => {
    if (visible && datasetId) {
      load(1);
      loadDocs();
    }
  }, [visible, datasetId, load, loadDocs]);

  const openEdit = (c?: EvalCaseInfo) => {
    setEditId(c?.case_id);
    setQueryText(c?.query || '');
    setDocIds(c?.expected_document_ids || []);
    setEnabled(c?.enabled ?? true);
    setEditOpen(true);
  };

  const idsValid = docIds.every(id => /^\d+$/.test(id.trim()) && id.trim());
  const queryValid = !!queryText.trim() && queryText.trim().length <= 2048;

  return (
    <SideSheet
      visible={visible}
      onCancel={onClose}
      title={tr('发布前召回质量评测集', 'Pre-Release Retrieval Eval Cases')}
      width={960}
    >
      <div className="mb-[12px] flex justify-between items-center gap-[12px]">
        <span className="text-xs text-[var(--semi-color-text-2)]">
          {tr(
            '录入线上高频业务问题及期望命中的目标文档。每次发布新版本前会自动对比命中率与排序质量，防止切分或文档变更导致线上回答效果回退。',
            'Add representative business queries and the documents they should hit. Every release automatically checks hit rate and ranking against the live version to catch regressions before going live.',
          )}
        </span>
        <Button type="primary" size="small" onClick={() => openEdit()}>
          {tr('新增评测问题', 'New Eval Case')}
        </Button>
      </div>
      <Table<EvalCaseInfo>
        size="small"
        rowKey="case_id"
        loading={loading}
        dataSource={cases}
        columns={[
          {
            title: tr('典型业务问题', 'Business Query'),
            dataIndex: 'query',
            render: (v: string) => (
              <div className="max-w-[260px] whitespace-pre-wrap text-xs">
                {v}
              </div>
            ),
          },
          {
            title: tr('期望命中文档 ID', 'Expected Document IDs'),
            dataIndex: 'expected_document_ids',
            render: (ids?: string[]) => (
              <Space wrap spacing="tight">
                {(ids ?? []).map(id => (
                  <Tag
                    key={id}
                    className="cursor-pointer"
                    onClick={() => {
                      navigator.clipboard?.writeText(id).then(
                        () =>
                          Toast.success(
                            tr('已复制文档 ID', 'Copied document ID'),
                          ),
                        () => undefined,
                      );
                    }}
                  >
                    {id}
                  </Tag>
                ))}
              </Space>
            ),
          },
          {
            title: tr('启用', 'Enabled'),
            dataIndex: 'enabled',
            render: (v: boolean, c: EvalCaseInfo) => (
              <Switch
                checked={!!v}
                size="small"
                onChange={async checked => {
                  const res = await KnowledgeApi.UpdateEvalCase({
                    case_id: c.case_id || '',
                    enabled: checked,
                  });
                  if (res?.code === 0) {
                    setCases(prev =>
                      prev.map(x =>
                        x.case_id === c.case_id
                          ? { ...x, enabled: checked }
                          : x,
                      ),
                    );
                  } else {
                    Toast.error(res?.msg || tr('更新失败', 'Failed to update'));
                  }
                }}
              />
            ),
          },
          {
            title: tr('更新时间', 'Updated'),
            dataIndex: 'updated_at',
            render: (v: string) => formatTs(v),
          },
          {
            title: tr('操作', 'Actions'),
            render: (_: unknown, c: EvalCaseInfo) => (
              <Space spacing="tight">
                <Button size="small" onClick={() => openEdit(c)}>
                  {tr('编辑', 'Edit')}
                </Button>
                <Popconfirm
                  title={tr('删除该评测问题？', 'Delete this eval case?')}
                  onConfirm={async () => {
                    const res = await KnowledgeApi.DeleteEvalCase({
                      case_id: c.case_id || '',
                    });
                    if (res?.code === 0) {
                      Toast.success(tr('已删除评测问题', 'Eval case deleted'));
                      load(page);
                    } else {
                      Toast.error(
                        res?.msg || tr('删除失败', 'Failed to delete'),
                      );
                    }
                  }}
                >
                  <Button size="small" type="danger">
                    {tr('删除', 'Delete')}
                  </Button>
                </Popconfirm>
              </Space>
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

      <Modal
        visible={editOpen}
        onCancel={() => setEditOpen(false)}
        title={
          editId
            ? tr('编辑评测问题', 'Edit Eval Case')
            : tr('新增评测问题', 'New Eval Case')
        }
        okText={tr('保存', 'Save')}
        okButtonProps={{ disabled: !queryValid || !idsValid }}
        onOk={async () => {
          const cleanIds = docIds.map(id => id.trim()).filter(Boolean);
          if (
            !queryText.trim() ||
            queryText.trim().length > 2048 ||
            !idsValid
          ) {
            Toast.warning(
              tr(
                '请填写测试问题并选择有效的目标文档',
                'Please enter a valid query and select valid document IDs',
              ),
            );
            return;
          }
          const res = editId
            ? await KnowledgeApi.UpdateEvalCase({
                case_id: editId,
                query: queryText.trim(),
                expected_document_ids: cleanIds,
                enabled,
              })
            : await KnowledgeApi.CreateEvalCase({
                dataset_id: datasetId,
                query: queryText.trim(),
                expected_document_ids: cleanIds,
                enabled,
              });
          if (res?.code === 0) {
            Toast.success(tr('评测问题已保存', 'Eval case saved'));
            setEditOpen(false);
            load(1);
          } else {
            Toast.error(res?.msg || tr('保存失败', 'Failed to save'));
          }
        }}
      >
        <div className="mb-[8px] text-xs">
          {tr(
            '典型业务提问（必填，≤2048 字）',
            'Sample Query (Required, ≤2048 chars)',
          )}
        </div>
        <TextArea
          rows={3}
          value={queryText}
          onChange={v => setQueryText(v)}
          placeholder={tr(
            '例如：企业客户如何申请开具增值税专用发票？',
            'e.g. How do enterprise customers request a VAT invoice?',
          )}
        />
        <div className="mb-[4px] mt-[12px] text-xs">
          {tr(
            '期望命中的文档（从下拉框选择文档，或直接输入文档数字 ID）',
            'Expected Documents (select from dropdown or enter numeric document IDs)',
          )}
        </div>
        <Select
          multiple
          filter
          allowCreate
          style={{ width: '100%' }}
          placeholder={tr(
            '选择期望命中的目标文档',
            'Select expected target documents',
          )}
          value={docIds}
          optionList={docOptions}
          onChange={v =>
            setDocIds(Array.isArray(v) ? v.map(x => String(x)) : [])
          }
        />
        {!idsValid ? (
          <div className="mt-[4px] text-xs text-red-500">
            {tr(
              '目标文档必须为纯数字文档 ID，请从下拉列表选择对应文档',
              'Document identifiers must be numeric document IDs; pick documents from the dropdown',
            )}
          </div>
        ) : null}
        <div className="mt-[12px] flex items-center gap-[8px]">
          <Switch checked={enabled} onChange={v => setEnabled(v)} />
          <span className="text-xs">
            {tr('参与发版门禁检验', 'Include in pre-release quality checks')}
          </span>
        </div>
      </Modal>
    </SideSheet>
  );
};

/* ---------------- gate_config 门禁设置（11.4.4.2） ---------------- */

const GateConfigModal = ({
  visible,
  datasetId,
  gateConfig,
  onSaved,
  onClose,
}: {
  visible: boolean;
  datasetId: string;
  gateConfig?: string;
  onSaved: (json: string) => void;
  onClose: () => void;
}) => {
  const dataSetDetail = useKnowledgeStore(s => s.dataSetDetail);
  const [mode, setMode] = useState('block');
  const [topK, setTopK] = useState(10);
  const [hitDropPct, setHitDropPct] = useState(5);
  const [mrrDropPct, setMrrDropPct] = useState(5);

  useEffect(() => {
    if (visible) {
      const cfg = parseGateConfig(gateConfig);
      setMode(String(cfg.mode || 'block'));
      setTopK(Number(cfg.top_k ?? 10));
      setHitDropPct(Number(((cfg.max_hit_rate_drop ?? 0.05) * 100).toFixed(2)));
      setMrrDropPct(Number(((cfg.max_mrr_drop ?? 0.05) * 100).toFixed(2)));
    }
  }, [visible, gateConfig]);

  return (
    <Modal
      visible={visible}
      onCancel={onClose}
      title={tr('发布质量门禁设置', 'Pre-Release Quality Gate Settings')}
      okText={tr('保存', 'Save')}
      onOk={async () => {
        const json = JSON.stringify({
          mode,
          top_k: topK,
          max_hit_rate_drop: Number((hitDropPct / 100).toFixed(4)),
          max_mrr_drop: Number((mrrDropPct / 100).toFixed(4)),
        });
        const res = await KnowledgeApi.UpdateDataset({
          dataset_id: datasetId,
          name: dataSetDetail?.name,
          icon_uri: dataSetDetail?.icon_uri,
          description: dataSetDetail?.description,
          gate_config: json,
        });
        if (res?.code === 0) {
          Toast.success(tr('门禁配置已保存', 'Quality gate settings saved'));
          onSaved(json);
        } else {
          Toast.error(
            res?.msg || tr('保存门禁配置失败', 'Failed to save gate settings'),
          );
        }
      }}
    >
      <div className="flex flex-col gap-[12px]">
        <div className="text-xs text-[var(--semi-color-text-2)]">
          {tr(
            '当新版本在评测集上的召回质量相较当前线上版本出现明显回退时，按以下策略拦截或告警，保护线上业务回答质量。',
            'Protects live retrieval quality by blocking or warning when a candidate release regresses beyond your thresholds compared with the current live version.',
          )}
        </div>
        <div>
          <div className="mb-[4px] text-xs">
            {tr('拦截策略', 'Gate Policy')}
          </div>
          <RadioGroup
            value={mode}
            onChange={e => setMode(e.target.value as string)}
          >
            <Radio value="block">
              {tr(
                '阻断上线（超出容忍跌幅时暂停切流，需优化后重试或人工放行）',
                'Block rollout (pause release if drop exceeds threshold until retried or manually approved)',
              )}
            </Radio>
            <Radio value="warn">
              {tr(
                '仅告警（正常上线并标记质量波动提醒）',
                'Warn only (go live and record a quality warning)',
              )}
            </Radio>
          </RadioGroup>
        </div>
        <div className="flex items-center gap-[12px]">
          <span className="w-[180px] text-xs">
            {tr('评测召回条数 Top K（1~50）', 'Eval Top K (1–50)')}
          </span>
          <InputNumber
            min={1}
            max={50}
            value={topK}
            onNumberChange={v =>
              setTopK(Math.min(50, Math.max(1, Number(v || 10))))
            }
          />
        </div>
        <div className="flex items-center gap-[12px]">
          <span className="w-[180px] text-xs">
            {tr('允许最大命中率下跌（%）', 'Max Allowed Hit Rate Drop (%)')}
          </span>
          <InputNumber
            min={0}
            max={100}
            step={1}
            value={hitDropPct}
            onNumberChange={v => setHitDropPct(Number(v || 0))}
          />
          <span className="text-xs text-[var(--semi-color-text-2)]">
            {tr('默认 5%', 'Default 5%')}
          </span>
        </div>
        <div className="flex items-center gap-[12px]">
          <span className="w-[180px] text-xs">
            {tr('允许最大排序质量下跌（%）', 'Max Allowed MRR Drop (%)')}
          </span>
          <InputNumber
            min={0}
            max={100}
            step={1}
            value={mrrDropPct}
            onNumberChange={v => setMrrDropPct(Number(v || 0))}
          />
          <span className="text-xs text-[var(--semi-color-text-2)]">
            {tr('默认 5%', 'Default 5%')}
          </span>
        </div>
      </div>
    </Modal>
  );
};

/* ---------------- Studio 命中测试面板（draft / latest / 指定版本调试） ---------------- */

export const HitTestPanel = () => {
  const dataSetDetail = useKnowledgeStore(s => s.dataSetDetail);
  const params = useKnowledgeParams();
  const datasetId = dataSetDetail?.dataset_id || params.datasetID || '';

  const [version, setVersion] = useState('draft');
  const [versionOptions, setVersionOptions] = useState<string[]>([]);
  const [query, setQuery] = useState('');
  const [searchType, setSearchType] = useState('hybrid');
  const [topK, setTopK] = useState(5);
  const [minScore, setMinScore] = useState(0);
  const [rerank, setRerank] = useState(false);
  const [loading, setLoading] = useState(false);
  const [results, setResults] = useState<RetrieveTestSlice[]>([]);
  const [resolvedText, setResolvedText] = useState('');

  useEffect(() => {
    if (!datasetId) {
      return;
    }
    KnowledgeApi.ListRelease({
      dataset_id: datasetId,
      status: 2,
      page: 1,
      size: 100,
    })
      .then(res => {
        setVersionOptions(
          (res?.releases ?? [])
            .map(r => r.version || '')
            .filter((v): v is string => !!v),
        );
      })
      .catch(() => undefined);
  }, [datasetId]);

  const run = async () => {
    if (!query.trim()) {
      Toast.warning(tr('请输入测试问题', 'Please enter a test query'));
      return;
    }
    if (minScore > 0 && searchType !== 'semantic' && !rerank) {
      Toast.warning(
        tr(
          '使用混合或全文检索且未开启重排（Rerank）时，最低分阈值须设为 0',
          'Min score must be 0 for hybrid or full-text search when Rerank is off',
        ),
      );
      return;
    }
    setLoading(true);
    try {
      const res = await KnowledgeApi.TestRetrieve({
        dataset_id: datasetId,
        mode: version === 'draft' ? 'draft' : 'release',
        version,
        query: query.trim(),
        top_k: topK,
        search_type: searchType,
        min_score: minScore,
        enable_rerank: rerank,
      });
      if (res?.code !== 0) {
        Toast.error(res?.msg || tr('检索失败', 'Retrieval failed'));
        setResults([]);
        return;
      }
      setResults(res.slices ?? []);
      setResolvedText(
        (res.resolved ?? [])
          .map(
            r =>
              `${r.version || version} (${r.release_id || tr('草稿', 'draft')})`,
          )
          .join(', '),
      );
    } catch {
      Toast.error(
        tr('检索请求网络异常', 'Network error during retrieval test'),
      );
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="rounded-[8px] bg-white p-[16px]">
      <div className="mb-[4px] text-sm font-semibold">
        {tr('检索效果预览与版本对比调优', 'Retrieval Test & Version Preview')}
      </div>
      <div className="mb-[12px] text-xs text-[var(--semi-color-text-2)]">
        {tr(
          '可选择「当前草稿」提前验证切分与召回效果，或切换「线上版本」模拟业务系统通过 SDK 调用检索接口时的真实返回结果。',
          'Test against "Current Draft" before publishing, or switch to a live version to preview the exact chunks returned to workflows and SDK callers.',
        )}
      </div>
      <div className="mb-[12px] flex flex-wrap items-center gap-[12px]">
        <Select
          style={{ width: 190 }}
          value={version}
          optionList={[
            {
              label: tr('当前草稿（仅控制台预演）', 'Current Draft (Preview)'),
              value: 'draft',
            },
            {
              label: tr('默认线上版 (latest)', 'Default Live (latest)'),
              value: 'latest',
            },
            ...versionOptions.map(v => ({ label: v, value: v })),
          ]}
          onChange={v => setVersion(String(v))}
        />
        <Select
          style={{ width: 160 }}
          value={searchType}
          optionList={[
            {
              label: tr('混合检索（推荐）', 'Hybrid (Recommended)'),
              value: 'hybrid',
            },
            { label: tr('语义检索', 'Semantic'), value: 'semantic' },
            {
              label: tr('全文关键词检索', 'Full-Text Keyword'),
              value: 'full_text',
            },
          ]}
          onChange={v => setSearchType(String(v))}
        />
        <span className="text-xs">Top K</span>
        <InputNumber
          min={1}
          max={50}
          value={topK}
          onNumberChange={v => setTopK(Number(v || 5))}
        />
        <span className="text-xs">{tr('最低分', 'Min Score')}</span>
        <InputNumber
          min={0}
          max={1}
          step={0.05}
          value={minScore}
          onNumberChange={v => setMinScore(Number(v || 0))}
        />
        <span className="text-xs">{tr('结果重排 (Rerank)', 'Rerank')}</span>
        <Switch checked={rerank} onChange={v => setRerank(v)} />
      </div>
      <div className="mb-[12px] flex gap-[8px]">
        <UIInput
          value={query}
          onChange={v => setQuery(v)}
          placeholder={tr(
            '输入终端用户或业务系统可能查询的问题，按回车测试召回片段',
            'Enter a sample user or SDK query and press Enter to test',
          )}
          onEnterPress={() => run()}
        />
        <Button type="primary" loading={loading} onClick={run}>
          {tr('测试检索', 'Test Retrieval')}
        </Button>
      </div>
      {resolvedText ? (
        <div className="mb-[8px] text-xs text-[var(--semi-color-text-2)]">
          {tr('实际命中版本：', 'Resolved target: ')}
          {resolvedText}
        </div>
      ) : null}
      <div className="flex flex-col gap-[8px]">
        {results.map(r => (
          <div
            key={r.slice_id}
            className="rounded-[6px] border border-solid border-[var(--semi-color-border)] p-[10px]"
          >
            <div className="mb-[4px] flex justify-between text-xs">
              <span className="font-medium">
                {r.document_name || r.document_id}
              </span>
              <span className="text-blue-600">
                score: {Number(r.score || 0).toFixed(4)}
              </span>
            </div>
            <div className="whitespace-pre-wrap text-xs text-[var(--semi-color-text-1)]">
              {r.content}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
};
