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

import { useCallback, useEffect, useRef, useState } from 'react';

import { useKnowledgeParams, useKnowledgeStore } from '@newcoze-data/knowledge-stores';
import { KnowledgeApi } from '@newcoze-arch/bot-api';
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
import type { EmbeddingProfileInfo, EvalCaseInfo, ReleaseGateResult, ReleaseInfo, RetrieveTestSlice } from '@newcoze-arch/bot-api/knowledge';

import { DependentsModal, formatTs } from './dependents-modal';
import { DiffModal, SlicesDrawer } from './diff-modal';
import { PublishModal } from './publish-modal';

const statusTag = (r: ReleaseInfo) => {
  switch (r.status) {
    case 1:
      return (
        <Tooltip content={r.last_error || `发布阶段 stage ${r.stage ?? 0}`}>
          <Tag color="amber" type="light">
            {`building (stage ${r.stage ?? 0})`}
          </Tag>
        </Tooltip>
      );
    case 2:
      return (
        <Tag color="green" type="light">
          active
        </Tag>
      );
    case 3:
      return (
        <Tooltip content={r.revoked_reason || '已下架'}>
          <Tag color="grey" type="light">
            revoked
          </Tag>
        </Tooltip>
      );
    default:
      return (
        <Tag color="grey" type="solid">
          purged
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
      return <Tag color="green">passed</Tag>;
    case 'forced':
      return <Tag color="purple">forced</Tag>;
    case 'warn':
      return <Tag color="orange">warn</Tag>;
    case 'skipped':
      return (
        <Tooltip content={g.reason || 'skipped'}>
          <Tag color="blue">skipped</Tag>
        </Tooltip>
      );
    case 'failed':
      return (
        <Tag
          color="red"
          className="cursor-pointer"
          onClick={() => onOpenDetail?.(g)}
        >
          failed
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
    // ignore invalid stored JSON, use defaults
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
  const [latestLabel, setLatestLabel] = useState<string>('未发布');
  const [trackedReleaseId, setTrackedReleaseId] = useState<string>('');
  const [publishOpen, setPublishOpen] = useState(false);
  const [profileOpen, setProfileOpen] = useState(false);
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
              prev || building.release_id ? prev || building.release_id || '' : '',
            );
          }
        } else {
          Toast.error(listRes?.msg || '加载版本列表失败');
        }
        if (latestRes?.code === 0) {
          const actives = latestRes.releases ?? [];
          const cur = actives.find(r => r.is_latest === true);
          setLatestLabel(cur?.version || dataSetDetail?.latest_version || '未发布');
        }
      } catch {
        Toast.error('加载版本列表网络异常');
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
        Toast.warning('版本发布轮询已超过 30 分钟，请手动刷新查看最新状态');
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
            Toast.success(`版本 ${rel.version || ''} 已发布并生效`);
          } else if (rel.gate_result?.status === 'failed') {
            Toast.warning('发布门禁未通过');
          }
        }
      } catch {
        netErrors += 1;
        if (netErrors >= 10) {
          stop();
          Toast.error('连续网络异常，已暂停自动轮询，请手动刷新');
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
        Toast.error(res?.msg || '操作失败');
      }
    } catch {
      Toast.error('操作网络异常');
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
        Toast.success('已物理清除该历史版本');
        setPurgeTarget(null);
        loadList();
      } else if (res?.code === 105000039) {
        // 兜底：后端判定仍有引用时进入强制确认态
        setPurgeInUse(prev => (prev > 0 ? prev : 1));
        setPurgeAck(false);
        Toast.warning(res.msg || '该版本仍被已发布工作流引用，需勾选确认后强制清除');
      } else {
        Toast.error(res?.msg || '清除失败');
      }
    } catch {
      Toast.error('清除请求网络异常');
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
      title: '版本号',
      dataIndex: 'version',
      render: (_: unknown, r: ReleaseInfo) => (
        <Space spacing="tight">
          <Typography.Text strong>{r.version || '-'}</Typography.Text>
          {r.is_latest ? <Tag color="blue">latest</Tag> : null}
        </Space>
      ),
    },
    {
      title: '状态',
      dataIndex: 'status',
      render: (_: unknown, r: ReleaseInfo) => statusTag(r),
    },
    {
      title: '文档 / 切片',
      dataIndex: 'slice_count',
      render: (_: unknown, r: ReleaseInfo) =>
        `${r.doc_count ?? 0} / ${r.slice_count ?? 0}`,
    },
    {
      title: 'Gate 结果',
      dataIndex: 'gate_result',
      render: (_: unknown, r: ReleaseInfo) =>
        gateTag(r.gate_result, g => setGateDetail(g)),
    },
    {
      title: '引用保护',
      dataIndex: 'release_id',
      render: (_: unknown, r: ReleaseInfo) => (
        <Button size="small" theme="borderless" onClick={() => setDependentsFor(r)}>
          查看引用
        </Button>
      ),
    },
    {
      title: '时间',
      dataIndex: 'created_at',
      render: (_: unknown, r: ReleaseInfo) => {
        const pub = Number(r.published_at || 0);
        return formatTs(pub ? r.published_at : r.created_at);
      },
    },
    {
      title: '操作',
      dataIndex: 'op',
      width: 420,
      render: (_: unknown, r: ReleaseInfo) => {
        const viewable = r.status === 2 || r.status === 3;
        return (
          <Space wrap spacing="tight">
            {viewable ? (
              <>
                <Button
                  size="small"
                  onClick={() => setSlicesFor(r)}
                >
                  查看切片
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
                  版本对比
                </Button>
              </>
            ) : (
              <Tooltip content="仅 active / revoked 版本支持查看切片与版本对比">
                <span className="inline-flex gap-[4px]">
                  <Button size="small" disabled>
                    查看切片
                  </Button>
                  <Button size="small" disabled>
                    版本对比
                  </Button>
                </span>
              </Tooltip>
            )}
            {r.status === 2 && !r.is_latest ? (
              <Popconfirm
                title="设为 latest"
                content="确定将默认 latest 指针切到该版本吗？"
                onConfirm={() =>
                  runSimpleAction(
                    () =>
                      KnowledgeApi.SetLatestRelease({
                        dataset_id: datasetId,
                        release_id: r.release_id || '',
                      }),
                    'latest 指针已更新',
                  )
                }
              >
                <Button size="small">设为 latest</Button>
              </Popconfirm>
            ) : null}
            {r.status === 2 ? (
              <Popconfirm
                title="下架 Revoke"
                content="已锁定该版本的工作流运行时将报错 105000044，立即生效"
                onConfirm={() =>
                  runSimpleAction(
                    () =>
                      KnowledgeApi.RevokeRelease({
                        dataset_id: datasetId,
                        release_id: r.release_id || '',
                        reason: 'manual revoke from console',
                      }),
                    '版本已下架',
                  )
                }
              >
                <Button size="small" type="danger">
                  下架 Revoke
                </Button>
              </Popconfirm>
            ) : null}
            {r.status === 3 ? (
              <Button
                size="small"
                type="danger"
                onClick={() => openPurge(r)}
              >
                物理清除 Purge
              </Button>
            ) : null}
            {r.status === 1 ? (
              <>
                <Popconfirm
                  title="取消发布"
                  content="取消释放 building 槽位，已占用版本号不会回退"
                  onConfirm={() =>
                    runSimpleAction(
                      () =>
                        KnowledgeApi.CancelRelease({
                          dataset_id: datasetId,
                          release_id: r.release_id || '',
                        }),
                      '已取消发布任务',
                    )
                  }
                >
                  <Button size="small">取消</Button>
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
                        '已重新触发构建/门禁评测',
                      )
                    }
                  >
                    重试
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
                    强制放行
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
        <Space>
          <span className="text-base font-semibold">版本管理</span>
          <Tag color="blue" type="light">
            {`默认版本：latest → ${latestLabel}`}
          </Tag>
        </Space>
        <Space wrap>
          <Button onClick={() => setProfileOpen(true)}>Embedding 配置</Button>
          <Button onClick={() => setEvalOpen(true)}>评测集</Button>
          <Button onClick={() => setGateCfgOpen(true)}>门禁设置</Button>
          <Button
            onClick={() => setDiffState({ open: true, baseId: '0', targetId: '' })}
          >
            版本对比
          </Button>
          <Tooltip content={canEdit ? '' : '仅空间编辑者（editor）可发布版本'}>
            <Button
              type="primary"
              disabled={!canEdit}
              onClick={() => setPublishOpen(true)}
            >
              发布新版本
            </Button>
          </Tooltip>
        </Space>
      </div>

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
        title={`强制放行门禁 · ${forcePassFor?.version || ''}`}
        okText="强制放行"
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
            Toast.success('已提交强制放行');
            setForcePassFor(null);
            loadList();
          } else {
            Toast.error(res?.msg || '强制放行失败');
          }
        }}
      >
        <div className="mb-[8px] text-xs text-[var(--semi-color-text-2)]">
          本次门禁差异：hit_drop ={' '}
          {Number(forcePassFor?.gate_result?.hit_drop ?? 0).toFixed(4)}，mrr_drop ={' '}
          {Number(forcePassFor?.gate_result?.mrr_drop ?? 0).toFixed(4)}。
        </div>
        <TextArea
          value={forceReason}
          onChange={v => setForceReason(v)}
          rows={4}
          placeholder="请填写强制放行原因（6..500 字）"
        />
        <div
          className={`mt-[4px] text-xs ${
            forceReasonValid
              ? 'text-[var(--semi-color-text-2)]'
              : 'text-red-500'
          }`}
        >
          字数 {forceReason.trim().length} / 500（最少 6 字）
        </div>
      </Modal>

      <Modal
        visible={!!purgeTarget}
        onCancel={() => setPurgeTarget(null)}
        title={`物理清除 ${purgeTarget?.version || ''}`}
        okText="确认物理清除"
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
              description={`检测到仍有 ${purgeInUse} 个已发布工作流版本引用该 Release，物理清除不可逆。`}
            />
            <Checkbox
              checked={purgeAck}
              onChange={e => setPurgeAck(!!e.target.checked)}
            >
              {`我已知晓仍有 ${purgeInUse} 个已发布工作流版本引用该 Release，清除后这些工作流运行将报错`}
            </Checkbox>
          </div>
        ) : (
          <div className="text-sm">
            当前未检测到引用该版本的已发布工作流，确认物理删除分区快照？清除后不可恢复。
          </div>
        )}
      </Modal>

      <Modal
        visible={!!gateDetail}
        onCancel={() => setGateDetail(null)}
        footer={<Button onClick={() => setGateDetail(null)}>关闭</Button>}
        title="发布门禁评测明细"
      >
        {gateDetail ? (
          <div className="space-y-[8px] text-xs">
            <div>
              status: {gateDetail.status} · mode: {gateDetail.mode || '-'} ·
              top_k: {gateDetail.top_k ?? '-'} · 用例数:{' '}
              {gateDetail.cases_total ?? 0}
            </div>
            {gateDetail.reason ? <div>reason: {gateDetail.reason}</div> : null}
            {gateDetail.force_reason ? (
              <div>force_reason: {gateDetail.force_reason}</div>
            ) : null}
            <Table
              size="small"
              pagination={false}
              dataSource={[
                {
                  key: 'hit_rate',
                  metric: 'hit_rate',
                  candidate: gateDetail.candidate?.hit_rate ?? 0,
                  baseline: gateDetail.baseline?.hit_rate,
                  drop: gateDetail.hit_drop ?? 0,
                },
                {
                  key: 'mrr',
                  metric: 'mrr',
                  candidate: gateDetail.candidate?.mrr ?? 0,
                  baseline: gateDetail.baseline?.mrr,
                  drop: gateDetail.mrr_drop ?? 0,
                },
                {
                  key: 'recall',
                  metric: 'recall',
                  candidate: gateDetail.candidate?.recall ?? 0,
                  baseline: gateDetail.baseline?.recall,
                  drop: undefined,
                },
              ]}
              rowKey="key"
              columns={[
                { title: '指标', dataIndex: 'metric' },
                {
                  title: '候选版本',
                  dataIndex: 'candidate',
                  render: (v: number) => `${(v * 100).toFixed(2)}%`,
                },
                {
                  title: '基线版本',
                  dataIndex: 'baseline',
                  render: (v?: number) =>
                    v === undefined ? '-' : `${(v * 100).toFixed(2)}%`,
                },
                {
                  title: '下跌幅度 (hit_drop / mrr_drop)',
                  dataIndex: 'drop',
                  render: (v?: number) =>
                    v === undefined ? '-' : `${(v * 100).toFixed(2)}%`,
                },
              ]}
            />
          </div>
        ) : null}
      </Modal>

      <EmbeddingProfileDrawer
        visible={profileOpen}
        datasetId={datasetId}
        spaceId={spaceId}
        currentProfileId={dataSetDetail?.embedding_profile_id}
        onClose={() => setProfileOpen(false)}
      />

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

/* ---------------- Embedding Profile 抽屉（11.4.4.1） ---------------- */

const ProfileDrawerInner = ({
  visible,
  datasetId,
  spaceId,
  onClose,
}: {
  visible: boolean;
  datasetId: string;
  spaceId: string;
  currentProfileId?: string;
  onClose: () => void;
}) => {
  const [profiles, setProfiles] = useState<EmbeddingProfileInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [provider, setProvider] = useState('openai');
  const [model, setModel] = useState('');
  const [dim, setDim] = useState(1024);
  const [configJson, setConfigJson] = useState('{}');
  const [jsonError, setJsonError] = useState('');
  const [apiKey, setApiKey] = useState('');
  const [isDefault, setIsDefault] = useState(false);
  const [saving, setSaving] = useState(false);

  const validateJson = (txt: string): boolean => {
    try {
      const obj = JSON.parse(txt || '{}');
      if (!obj || typeof obj !== 'object' || Array.isArray(obj)) {
        setJsonError('config_json 必须为 JSON 对象（不能是数组或标量）');
        return false;
      }
      setJsonError('');
      return true;
    } catch {
      setJsonError('config_json 不是合法 JSON');
      return false;
    }
  };

  const load = useCallback(async () => {
    if (!spaceId) {
      return;
    }
    setLoading(true);
    try {
      const res = await KnowledgeApi.ListEmbeddingProfiles({
        space_id: String(spaceId),
      });
      if (res?.code === 0) {
        setProfiles(res.profiles ?? []);
      } else {
        Toast.error(res?.msg || '加载 Embedding 配置失败');
      }
    } catch {
      Toast.error('加载 Embedding 配置网络异常');
    } finally {
      setLoading(false);
    }
  }, [spaceId]);

  useEffect(() => {
    if (visible) {
      load();
    }
  }, [visible, load]);

  const handleSave = async () => {
    if (!validateJson(configJson) || !model.trim() || dim <= 0) {
      return;
    }
    setSaving(true);
    try {
      const res = await KnowledgeApi.SaveEmbeddingProfile({
        space_id: String(spaceId),
        provider,
        model: model.trim(),
        dim,
        config_json: configJson.trim() || '{}',
        api_key: apiKey.trim() || undefined,
        is_default: isDefault,
      });
      if (res?.code === 0) {
        Toast.success('Profile 已保存（同 config_hash 复用）');
        setApiKey('');
        load();
      } else {
        Toast.error(res?.msg || '保存失败');
      }
    } catch {
      Toast.error('保存 Profile 网络异常');
    } finally {
      setSaving(false);
    }
  };

  return (
    <SideSheet
      visible={visible}
      onCancel={onClose}
      title="Embedding 模型配置（Profile）"
      width={860}
    >
      <div className="mb-[16px]">
        <div className="mb-[8px] text-sm font-medium">已有 Profile 列表</div>
        <Table<EmbeddingProfileInfo>
          size="small"
          rowKey="profile_id"
          loading={loading}
          dataSource={profiles}
          columns={[
            {
              title: '模型 provider / model',
              render: (_: unknown, p: EmbeddingProfileInfo) =>
                `${p.provider || '-'} / ${p.model || '-'}`,
            },
            { title: '维度', dataIndex: 'dim' },
            {
              title: 'API Key',
              render: (_: unknown, p: EmbeddingProfileInfo) =>
                p.has_api_key ? (
                  <span>{p.api_key_masked || '已配置'}</span>
                ) : (
                  <span className="text-red-500">未配置</span>
                ),
            },
            {
              title: '默认',
              dataIndex: 'is_default',
              render: (v: boolean) =>
                v ? <Tag color="green">默认</Tag> : <span>-</span>,
            },
            {
              title: '创建时间',
              dataIndex: 'created_at',
              render: (v: string) => formatTs(v),
            },
            {
              title: '操作',
              render: (_: unknown, p: EmbeddingProfileInfo) => (
                <Button
                  size="small"
                  onClick={async () => {
                    const res = await KnowledgeApi.SwitchKnowledgeEmbeddingProfile({
                      dataset_id: datasetId,
                      profile_id: p.profile_id || '',
                    });
                    if (res?.code === 0) {
                      Toast.success(
                        '已开始全库重嵌入，切换期间文档处于处理中暂不可发布',
                      );
                    } else if (res?.code === 105000042) {
                      Toast.warning(
                        '当前有正在发布的版本，请完成或取消发布后再切换',
                      );
                    } else {
                      Toast.error(res?.msg || '切换 Profile 失败');
                    }
                  }}
                >
                  应用到当前知识库
                </Button>
              ),
            },
          ]}
        />
      </div>

      <div className="rounded-[6px] bg-[var(--semi-color-fill-0)] p-[12px]">
        <div className="mb-[8px] text-sm font-medium">新增 / 复用 Profile</div>
        <div className="grid grid-cols-2 gap-[12px]">
          <div>
            <div className="mb-[4px] text-xs">Provider</div>
            <Select
              style={{ width: '100%' }}
              value={provider}
              optionList={[
                'openai',
                'qianfan',
                'ark',
                'zhipu',
                'ollama',
                'volcengine',
              ].map(v => ({ label: v, value: v }))}
              onChange={v => setProvider(String(v))}
            />
          </div>
          <div>
            <div className="mb-[4px] text-xs">模型名称 model</div>
            <UIInput
              value={model}
              onChange={v => setModel(v)}
              placeholder="如 bge-large-zh 或 text-embedding-3-large"
            />
          </div>
          <div>
            <div className="mb-[4px] text-xs">向量维度 dim</div>
            <InputNumber
              style={{ width: '100%' }}
              min={1}
              value={dim}
              onNumberChange={v => setDim(Number(v || 0))}
            />
          </div>
          <div className="flex items-end gap-[8px] pb-[4px]">
            <Switch checked={isDefault} onChange={v => setIsDefault(v)} />
            <span className="text-xs">设为全局默认（is_default）</span>
          </div>
          <div className="col-span-2">
            <div className="mb-[4px] text-xs">config_json</div>
            <TextArea
              rows={3}
              value={configJson}
              onChange={v => {
                setConfigJson(v);
                if (jsonError) {
                  validateJson(v);
                }
              }}
              onBlur={() => validateJson(configJson)}
            />
            {jsonError ? (
              <div className="text-xs text-red-500">{jsonError}</div>
            ) : null}
          </div>
          <div className="col-span-2">
            <div className="mb-[4px] text-xs">API Key</div>
            <UIInput
              mode="password"
              value={apiKey}
              onChange={v => setApiKey(v)}
              placeholder="留空保留原密钥；填写新 key 则轮换密钥"
            />
          </div>
        </div>
        <div className="mt-[10px] flex items-center justify-between">
          <Button
            type="primary"
            loading={saving}
            disabled={!model.trim() || !!jsonError}
            onClick={handleSave}
          >
            保存 / 复用 Profile
          </Button>
        </div>
        <div className="mt-[8px] text-xs leading-5 text-[var(--semi-color-text-2)]">
          同一 (provider, model, dim, config) 哈希命中已有配置时直接复用该配置：api_key
          留空保留原密钥；显式填写新 api_key 将轮换加密密钥并立即作用于后续向量计算（若与旧明文相同则视为未变更）
        </div>
      </div>
    </SideSheet>
  );
};

const EmbeddingProfileDrawer = ProfileDrawerInner;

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
          Toast.error(res?.msg || '加载评测集失败');
        }
      } catch {
        Toast.error('加载评测集网络异常');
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
      title="Golden 发布评测集"
      width={960}
    >
      <div className="mb-[12px] flex justify-between">
        <span className="text-xs text-[var(--semi-color-text-2)]">
          用于发版门禁对比 hit_rate / MRR；expected_document_ids 仅接受文档 ID。
        </span>
        <Button type="primary" size="small" onClick={() => openEdit()}>
          新增用例
        </Button>
      </div>
      <Table<EvalCaseInfo>
        size="small"
        rowKey="case_id"
        loading={loading}
        dataSource={cases}
        columns={[
          {
            title: 'Query',
            dataIndex: 'query',
            render: (v: string) => (
              <div className="max-w-[260px] whitespace-pre-wrap text-xs">{v}</div>
            ),
          },
          {
            title: '期望文档 ID',
            dataIndex: 'expected_document_ids',
            render: (ids?: string[]) => (
              <Space wrap spacing="tight">
                {(ids ?? []).map(id => (
                  <Tag
                    key={id}
                    className="cursor-pointer"
                    onClick={() => {
                      navigator.clipboard?.writeText(id).then(
                        () => Toast.success('已复制文档 ID'),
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
            title: '启用',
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
                        x.case_id === c.case_id ? { ...x, enabled: checked } : x,
                      ),
                    );
                  } else {
                    Toast.error(res?.msg || '更新失败');
                  }
                }}
              />
            ),
          },
          {
            title: '更新时间',
            dataIndex: 'updated_at',
            render: (v: string) => formatTs(v),
          },
          {
            title: '操作',
            render: (_: unknown, c: EvalCaseInfo) => (
              <Space spacing="tight">
                <Button size="small" onClick={() => openEdit(c)}>
                  编辑
                </Button>
                <Popconfirm
                  title="删除该评测用例？"
                  onConfirm={async () => {
                    const res = await KnowledgeApi.DeleteEvalCase({
                      case_id: c.case_id || '',
                    });
                    if (res?.code === 0) {
                      Toast.success('已删除用例');
                      load(page);
                    } else {
                      Toast.error(res?.msg || '删除失败');
                    }
                  }}
                >
                  <Button size="small" type="danger">
                    删除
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
        title={editId ? '编辑评测用例' : '新增评测用例'}
        okText="保存"
        okButtonProps={{ disabled: !queryValid || !idsValid }}
        onOk={async () => {
          const cleanIds = docIds.map(id => id.trim()).filter(Boolean);
          if (!queryText.trim() || queryText.trim().length > 2048 || !idsValid) {
            Toast.warning('请填写合法 query 与纯数字文档 ID');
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
            Toast.success('用例已保存');
            setEditOpen(false);
            load(1);
          } else {
            Toast.error(res?.msg || '保存失败');
          }
        }}
      >
        <div className="mb-[8px] text-xs">Query（必填，≤2048 字）</div>
        <TextArea
          rows={3}
          value={queryText}
          onChange={v => setQueryText(v)}
          placeholder="输入测试问题"
        />
        <div className="mb-[4px] mt-[12px] text-xs">
          期望命中的文档 ID（下拉选择 value 为文档 ID、label 显示文档名；也可手动输入纯数字 ID）
        </div>
        <Select
          multiple
          filter
          allowCreate
          style={{ width: '100%' }}
          placeholder="选择或输入文档 ID"
          value={docIds}
          optionList={docOptions}
          onChange={v => setDocIds(Array.isArray(v) ? v.map(x => String(x)) : [])}
        />
        {!idsValid ? (
          <div className="mt-[4px] text-xs text-red-500">
            expected_document_ids 必须为纯数字文档 ID，不能填文档名
          </div>
        ) : null}
        <div className="mt-[12px] flex items-center gap-[8px]">
          <Switch checked={enabled} onChange={v => setEnabled(v)} />
          <span className="text-xs">启用该用例（enabled）</span>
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
      title="发布门禁设置（gate_config）"
      okText="保存"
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
          Toast.success('门禁配置已保存');
          onSaved(json);
        } else {
          Toast.error(res?.msg || '保存门禁配置失败');
        }
      }}
    >
      <div className="flex flex-col gap-[12px]">
        <div>
          <div className="mb-[4px] text-xs">门禁模式 mode</div>
          <RadioGroup
            value={mode}
            onChange={e => setMode(e.target.value as string)}
          >
            <Radio value="block">block 阻断（超阈值停放，需重试或强制放行）</Radio>
            <Radio value="warn">warn 仅告警（放行并记录告警）</Radio>
          </RadioGroup>
        </div>
        <div className="flex items-center gap-[12px]">
          <span className="w-[180px] text-xs">召回 Top K（1..50）</span>
          <InputNumber
            min={1}
            max={50}
            value={topK}
            onNumberChange={v => setTopK(Math.min(50, Math.max(1, Number(v || 10))))}
          />
        </div>
        <div className="flex items-center gap-[12px]">
          <span className="w-[180px] text-xs">最大命中率下跌（%）</span>
          <InputNumber
            min={0}
            max={100}
            step={1}
            value={hitDropPct}
            onNumberChange={v => setHitDropPct(Number(v || 0))}
          />
          <span className="text-xs text-[var(--semi-color-text-2)]">默认 5%</span>
        </div>
        <div className="flex items-center gap-[12px]">
          <span className="w-[180px] text-xs">最大 MRR 下跌（%）</span>
          <InputNumber
            min={0}
            max={100}
            step={1}
            value={mrrDropPct}
            onNumberChange={v => setMrrDropPct(Number(v || 0))}
          />
          <span className="text-xs text-[var(--semi-color-text-2)]">默认 5%</span>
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
    KnowledgeApi.ListRelease({ dataset_id: datasetId, status: 2, page: 1, size: 100 })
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
      Toast.warning('请输入测试问题');
      return;
    }
    if (minScore > 0 && searchType !== 'semantic' && !rerank) {
      Toast.warning('非 semantic 检索且未开启 Rerank 时，min_score 必须为 0');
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
        Toast.error(res?.msg || '检索失败');
        setResults([]);
        return;
      }
      setResults(res.slices ?? []);
      setResolvedText(
        (res.resolved ?? [])
          .map(r => `${r.version || version} (release_id=${r.release_id || 'draft'})`)
          .join(', '),
      );
    } catch {
      Toast.error('检索请求网络异常');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="rounded-[8px] bg-white p-[16px]">
      <div className="mb-[12px] text-sm font-semibold">
        Studio 命中测试（draft 仅限此处调试；生产工作流禁止 draft）
      </div>
      <div className="mb-[12px] flex flex-wrap items-center gap-[12px]">
        <Select
          style={{ width: 180 }}
          value={version}
          optionList={[
            { label: 'draft（草稿调试）', value: 'draft' },
            { label: 'latest（最新发布）', value: 'latest' },
            ...versionOptions.map(v => ({ label: v, value: v })),
          ]}
          onChange={v => setVersion(String(v))}
        />
        <Select
          style={{ width: 150 }}
          value={searchType}
          optionList={[
            { label: 'hybrid 混合', value: 'hybrid' },
            { label: 'semantic 向量', value: 'semantic' },
            { label: 'full_text 全文', value: 'full_text' },
          ]}
          onChange={v => setSearchType(String(v))}
        />
        <span className="text-xs">TopK</span>
        <InputNumber min={1} max={50} value={topK} onNumberChange={v => setTopK(Number(v || 5))} />
        <span className="text-xs">min_score</span>
        <InputNumber
          min={0}
          max={1}
          step={0.05}
          value={minScore}
          onNumberChange={v => setMinScore(Number(v || 0))}
        />
        <span className="text-xs">Rerank</span>
        <Switch checked={rerank} onChange={v => setRerank(v)} />
      </div>
      <div className="mb-[12px] flex gap-[8px]">
        <UIInput
          value={query}
          onChange={v => setQuery(v)}
          placeholder="输入查询内容回车或点击检索测试"
          onEnterPress={() => run()}
        />
        <Button type="primary" loading={loading} onClick={run}>
          测试检索
        </Button>
      </div>
      {resolvedText ? (
        <div className="mb-[8px] text-xs text-[var(--semi-color-text-2)]">
          解析目标：{resolvedText}
        </div>
      ) : null}
      <div className="flex flex-col gap-[8px]">
        {results.map(r => (
          <div
            key={r.slice_id}
            className="rounded-[6px] border border-solid border-[var(--semi-color-border)] p-[10px]"
          >
            <div className="mb-[4px] flex justify-between text-xs">
              <span className="font-medium">{r.document_name || r.document_id}</span>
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
