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

/* eslint-disable @newcoze-arch/max-line-per-function, max-lines -- detail page with config and retrieval test bench */
import { useNavigate, useParams } from 'react-router-dom';
import { useCallback, useEffect, useState } from 'react';

import {
  Button,
  Input,
  InputNumber,
  Spin,
  Switch,
  Tag,
  TextArea,
  Toast,
  Typography,
} from '@coze-arch/coze-design';

const DEFAULT_TIMEOUT_MS = 15000;
const MIN_TIMEOUT_MS = 1000;
const MAX_TIMEOUT_MS = 60000;
const DEFAULT_TOP_K = 5;
const MAX_TOP_K = 20;
const STATUS_ENABLED = 1;
const STATUS_DISABLED = 3;
const SCORE_DECIMALS = 4;

interface ExternalConfig {
  protocol?: string;
  endpoint?: string;
  external_knowledge_id?: string;
  timeout_ms?: number;
  score_threshold?: number;
}

interface ExternalDetail {
  dataset_id: string;
  space_id: string;
  name: string;
  description: string;
  status: number;
  source_type: number;
  external_config?: ExternalConfig;
  api_key_masked: string;
  has_api_key: boolean;
  can_edit: boolean;
}

interface RetrieveRecord {
  content: string;
  score: number;
  title: string;
}

interface DependentWorkflow {
  workflow_id: string;
  workflow_name?: string;
  workflow_version: string;
}

interface ConfigCardProps {
  detail: ExternalDetail;
  canEdit: boolean;
  name: string;
  description: string;
  endpoint: string;
  apiKey: string;
  externalKnowledgeId: string;
  timeoutMs: number;
  scoreThreshold: number | undefined;
  onNameChange: (v: string) => void;
  onDescriptionChange: (v: string) => void;
  onEndpointChange: (v: string) => void;
  onApiKeyChange: (v: string) => void;
  onExternalKnowledgeIdChange: (v: string) => void;
  onTimeoutChange: (v: number) => void;
  onScoreThresholdChange: (v: number | undefined) => void;
}

const ExternalConfigCard = ({
  detail,
  canEdit,
  name,
  description,
  endpoint,
  apiKey,
  externalKnowledgeId,
  timeoutMs,
  scoreThreshold,
  onNameChange,
  onDescriptionChange,
  onEndpointChange,
  onApiKeyChange,
  onExternalKnowledgeIdChange,
  onTimeoutChange,
  onScoreThresholdChange,
}: ConfigCardProps) => (
  <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[20px] flex flex-col gap-[14px]">
    <div className="flex items-center justify-between">
      <span className="text-[15px] font-semibold">连接配置</span>
      <Tag size="small" color="blue">
        Dify External Knowledge API
      </Tag>
    </div>
    <div>
      <div className="text-[13px] mb-[4px]">知识库名称 *</div>
      <Input value={name} disabled={!canEdit} onChange={onNameChange} />
    </div>
    <div>
      <div className="text-[13px] mb-[4px]">描述</div>
      <TextArea
        rows={2}
        value={description}
        disabled={!canEdit}
        onChange={onDescriptionChange}
      />
    </div>
    <div>
      <div className="text-[13px] mb-[4px]">Endpoint URL *</div>
      <Input
        value={endpoint}
        disabled={!canEdit}
        onChange={onEndpointChange}
        placeholder="https://rag.example.com/api/v1"
      />
    </div>
    <div>
      <div className="text-[13px] mb-[4px]">
        API Key（Bearer Token）
        {detail.has_api_key ? (
          <span className="ml-[8px] text-[12px] coz-fg-secondary">
            当前已配置：{detail.api_key_masked}
          </span>
        ) : null}
      </div>
      <Input
        mode="password"
        value={apiKey}
        disabled={!canEdit}
        onChange={onApiKeyChange}
        placeholder={
          detail.has_api_key
            ? '留空则保留现有 API Key'
            : '输入外部服务 API Key（可选）'
        }
      />
    </div>
    <div>
      <div className="text-[13px] mb-[4px]">外部知识库 ID (knowledge_id) *</div>
      <Input
        value={externalKnowledgeId}
        disabled={!canEdit}
        onChange={onExternalKnowledgeIdChange}
      />
    </div>
    <div className="grid grid-cols-2 gap-[12px]">
      <div>
        <div className="text-[13px] mb-[4px]">请求超时 (ms)</div>
        <InputNumber
          style={{ width: '100%' }}
          min={MIN_TIMEOUT_MS}
          max={MAX_TIMEOUT_MS}
          step={MIN_TIMEOUT_MS}
          disabled={!canEdit}
          value={timeoutMs}
          onChange={v => onTimeoutChange(Number(v) || DEFAULT_TIMEOUT_MS)}
        />
      </div>
      <div>
        <div className="text-[13px] mb-[4px]">默认最低分 (0~1)</div>
        <InputNumber
          style={{ width: '100%' }}
          min={0}
          max={1}
          step={0.05}
          disabled={!canEdit}
          value={scoreThreshold}
          onChange={v =>
            onScoreThresholdChange(
              v === '' || v === null || v === undefined ? undefined : Number(v),
            )
          }
        />
      </div>
    </div>
  </div>
);

interface TestCardProps {
  query: string;
  topK: number;
  minScore: number | undefined;
  testing: boolean;
  latencyMs: number | null;
  error: string;
  records: RetrieveRecord[];
  onQueryChange: (v: string) => void;
  onTopKChange: (v: number) => void;
  onMinScoreChange: (v: number | undefined) => void;
  onRun: () => void;
}

const ExternalRetrieveTestCard = ({
  query,
  topK,
  minScore,
  testing,
  latencyMs,
  error,
  records,
  onQueryChange,
  onTopKChange,
  onMinScoreChange,
  onRun,
}: TestCardProps) => (
  <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[20px] flex flex-col gap-[14px]">
    <div className="flex items-center justify-between">
      <span className="text-[15px] font-semibold">在线召回测试</span>
      {latencyMs !== null ? (
        <Tag size="small" color={error ? 'red' : 'green'}>
          {error ? '失败' : `${latencyMs} ms · ${records.length} 条`}
        </Tag>
      ) : null}
    </div>
    <div>
      <div className="text-[13px] mb-[4px]">测试查询词 (Query)</div>
      <TextArea
        rows={3}
        value={query}
        onChange={onQueryChange}
        placeholder="输入查询语句测试外部知识库召回效果..."
      />
    </div>
    <div className="grid grid-cols-2 gap-[12px]">
      <div>
        <div className="text-[13px] mb-[4px]">Top K</div>
        <InputNumber
          style={{ width: '100%' }}
          min={1}
          max={MAX_TOP_K}
          value={topK}
          onChange={v => onTopKChange(Number(v) || DEFAULT_TOP_K)}
        />
      </div>
      <div>
        <div className="text-[13px] mb-[4px]">最低分阈值 (可选)</div>
        <InputNumber
          style={{ width: '100%' }}
          min={0}
          max={1}
          step={0.05}
          value={minScore}
          onChange={v =>
            onMinScoreChange(
              v === '' || v === null || v === undefined ? undefined : Number(v),
            )
          }
        />
      </div>
    </div>
    <div>
      <Button
        color="hgltplus"
        className="!bg-[#2B5CFF]"
        loading={testing}
        onClick={onRun}
      >
        执行召回测试
      </Button>
    </div>
    {error ? (
      <div className="p-[10px] rounded-[8px] bg-red-50 text-red-600 text-[13px] break-all">
        {error}
      </div>
    ) : null}
    <div className="flex flex-col gap-[10px] max-h-[380px] overflow-y-auto">
      {records.map((rec, idx) => (
        <div
          key={idx}
          className="p-[12px] rounded-[8px] border border-solid coz-stroke-primary flex flex-col gap-[6px]"
        >
          <div className="flex items-center justify-between gap-[8px]">
            <Typography.Text strong className="text-[13px] truncate">
              #{idx + 1} {rec.title || '未命名文档'}
            </Typography.Text>
            <Tag size="small" color="blue">
              score: {Number(rec.score ?? 0).toFixed(SCORE_DECIMALS)}
            </Tag>
          </div>
          <div className="text-[13px] coz-fg-primary whitespace-pre-wrap break-words">
            {rec.content}
          </div>
        </div>
      ))}
    </div>
  </div>
);

export const ExternalKnowledgeDetailPage = () => {
  const { space_id = '', dataset_id = '' } = useParams();
  const navigate = useNavigate();

  const [loading, setLoading] = useState(true);
  const [detail, setDetail] = useState<ExternalDetail | null>(null);
  const [saving, setSaving] = useState(false);

  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [enabled, setEnabled] = useState(true);
  const [endpoint, setEndpoint] = useState('');
  const [apiKey, setApiKey] = useState('');
  const [externalKnowledgeId, setExternalKnowledgeId] = useState('');
  const [timeoutMs, setTimeoutMs] = useState<number>(DEFAULT_TIMEOUT_MS);
  const [scoreThreshold, setScoreThreshold] = useState<number | undefined>(
    undefined,
  );

  const [testQuery, setTestQuery] = useState('');
  const [testTopK, setTestTopK] = useState<number>(DEFAULT_TOP_K);
  const [testMinScore, setTestMinScore] = useState<number | undefined>(
    undefined,
  );
  const [testing, setTesting] = useState(false);
  const [testLatencyMs, setTestLatencyMs] = useState<number | null>(null);
  const [testError, setTestError] = useState<string>('');
  const [testRecords, setTestRecords] = useState<RetrieveRecord[]>([]);
  const [dependents, setDependents] = useState<DependentWorkflow[]>([]);

  const loadDetail = useCallback(async () => {
    if (!dataset_id) {
      return;
    }
    setLoading(true);
    try {
      const res = await fetch('/api/knowledge/external/detail', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ dataset_id }),
      });
      const json = await res.json();
      if (!res.ok || (typeof json.code === 'number' && json.code !== 0)) {
        throw new Error(json.msg || '加载失败');
      }
      const d = (json.data ?? json) as ExternalDetail;
      setDetail(d);
      setName(d.name || '');
      setDescription(d.description || '');
      setEnabled(d.status === STATUS_ENABLED);
      setEndpoint(d.external_config?.endpoint || '');
      setExternalKnowledgeId(d.external_config?.external_knowledge_id || '');
      setTimeoutMs(d.external_config?.timeout_ms || DEFAULT_TIMEOUT_MS);
      setScoreThreshold(d.external_config?.score_threshold);
      setApiKey('');
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [dataset_id]);

  useEffect(() => {
    loadDetail();
    if (!dataset_id) {
      return;
    }
    fetch('/api/knowledge/release/dependents', {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ dataset_id, page: 1, size: 50 }),
    })
      .then(r => r.json())
      .then(json => {
        const list = (json.dependents ??
          json.data?.dependents ??
          []) as DependentWorkflow[];
        setDependents(list);
      })
      .catch(err => {
        console.warn(
          '[ExternalKnowledgeDetailPage] load dependents failed',
          err,
        );
      });
  }, [loadDetail, dataset_id]);

  const handleSave = async () => {
    if (!name.trim() || !endpoint.trim() || !externalKnowledgeId.trim()) {
      Toast.warning('请完整填写名称、Endpoint 与外部知识库 ID');
      return;
    }
    setSaving(true);
    try {
      const payload: Record<string, unknown> = {
        dataset_id,
        name: name.trim(),
        description: description.trim(),
        status: enabled ? STATUS_ENABLED : STATUS_DISABLED,
        external_config: {
          protocol: 'dify_external_v1',
          endpoint: endpoint.trim(),
          external_knowledge_id: externalKnowledgeId.trim(),
          timeout_ms: timeoutMs || DEFAULT_TIMEOUT_MS,
          score_threshold: scoreThreshold,
        },
      };
      if (apiKey.trim()) {
        payload.api_key = apiKey.trim();
      }
      const res = await fetch('/api/knowledge/external/update', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      const json = await res.json();
      if (!res.ok || (typeof json.code === 'number' && json.code !== 0)) {
        throw new Error(json.msg || '保存失败');
      }
      Toast.success('配置已保存');
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const handleTestRetrieve = async () => {
    setTesting(true);
    setTestError('');
    setTestLatencyMs(null);
    try {
      const res = await fetch('/api/knowledge/external/test', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          dataset_id,
          external_config: {
            protocol: 'dify_external_v1',
            endpoint: endpoint.trim(),
            external_knowledge_id: externalKnowledgeId.trim(),
            timeout_ms: timeoutMs || DEFAULT_TIMEOUT_MS,
            score_threshold: scoreThreshold,
          },
          api_key: apiKey.trim(),
          query: testQuery.trim() || 'test',
          top_k: testTopK || DEFAULT_TOP_K,
          score_threshold: testMinScore,
        }),
      });
      const json = await res.json();
      if (!res.ok || (typeof json.code === 'number' && json.code !== 0)) {
        throw new Error(json.msg || '测试请求失败');
      }
      const data = json.data ?? json;
      setTestLatencyMs(data.latency_ms ?? 0);
      if (!data.ok) {
        setTestError(data.error || '检索失败');
        setTestRecords([]);
      } else {
        setTestRecords(Array.isArray(data.records) ? data.records : []);
        Toast.success(
          `检索完成（${data.latency_ms}ms，命中 ${data.record_count} 条）`,
        );
      }
    } catch (e) {
      setTestError((e as Error).message);
      setTestRecords([]);
    } finally {
      setTesting(false);
    }
  };

  if (loading) {
    return (
      <div className="h-full w-full flex items-center justify-center">
        <Spin size="large" />
      </div>
    );
  }
  if (!detail) {
    return (
      <div className="h-full w-full flex flex-col items-center justify-center gap-[12px]">
        <div className="text-[14px] coz-fg-secondary">未找到该外部知识库</div>
        <Button onClick={() => navigate(`/space/${space_id}/knowledge`)}>
          返回知识库列表
        </Button>
      </div>
    );
  }

  return (
    <div className="h-full w-full overflow-y-auto p-[24px] flex flex-col gap-[20px] max-w-[1200px] mx-auto">
      <div className="flex items-center justify-between gap-[16px]">
        <div className="flex items-center gap-[12px] min-w-0">
          <Button
            theme="borderless"
            onClick={() => navigate(`/space/${space_id}/knowledge`)}
          >
            ← 返回知识库
          </Button>
          <h1 className="text-[20px] font-semibold coz-fg-plus m-0 truncate">
            {detail.name}
          </h1>
          <Tag color="purple">外部知识库</Tag>
          <Tag color={enabled ? 'green' : 'red'}>
            {enabled ? '已启用' : '已停用'}
          </Tag>
        </div>
        <div className="flex items-center gap-[12px]">
          <div className="flex items-center gap-[6px] text-[13px]">
            <span>启用状态</span>
            <Switch
              checked={enabled}
              disabled={!detail.can_edit}
              onChange={setEnabled}
            />
          </div>
          {detail.can_edit ? (
            <Button
              color="hgltplus"
              className="!bg-[#2B5CFF]"
              loading={saving}
              onClick={handleSave}
            >
              保存配置
            </Button>
          ) : null}
        </div>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-[20px]">
        <ExternalConfigCard
          detail={detail}
          canEdit={detail.can_edit}
          name={name}
          description={description}
          endpoint={endpoint}
          apiKey={apiKey}
          externalKnowledgeId={externalKnowledgeId}
          timeoutMs={timeoutMs}
          scoreThreshold={scoreThreshold}
          onNameChange={setName}
          onDescriptionChange={setDescription}
          onEndpointChange={setEndpoint}
          onApiKeyChange={setApiKey}
          onExternalKnowledgeIdChange={setExternalKnowledgeId}
          onTimeoutChange={setTimeoutMs}
          onScoreThresholdChange={setScoreThreshold}
        />
        <ExternalRetrieveTestCard
          query={testQuery}
          topK={testTopK}
          minScore={testMinScore}
          testing={testing}
          latencyMs={testLatencyMs}
          error={testError}
          records={testRecords}
          onQueryChange={setTestQuery}
          onTopKChange={setTestTopK}
          onMinScoreChange={setTestMinScore}
          onRun={handleTestRetrieve}
        />
      </div>

      <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[20px] flex flex-col gap-[10px]">
        <div className="text-[15px] font-semibold">
          已发布工作流引用（{dependents.length}）
        </div>
        {dependents.length === 0 ? (
          <div className="text-[13px] coz-fg-secondary">
            暂无已发布工作流引用此外部知识库。
          </div>
        ) : (
          <div className="flex flex-wrap gap-[8px]">
            {dependents.map(d => (
              <Tag key={`${d.workflow_id}:${d.workflow_version}`} color="grey">
                {d.workflow_name || d.workflow_id} ({d.workflow_version})
              </Tag>
            ))}
          </div>
        )}
      </div>
    </div>
  );
};
