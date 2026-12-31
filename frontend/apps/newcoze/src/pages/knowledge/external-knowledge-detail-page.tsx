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

import { tr } from '@newcoze-arch/i18n';
import { ResourceObjectIcon } from '@newcoze-arch/bot-icons';
import {
  IconCozArrowLeft,
  IconCozPlus,
  IconCozTrashCan,
} from '@coze-arch/coze-design/icons';
import {
  Button,
  IconButton,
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
  headers?: Record<string, string>;
}

interface HeaderRow {
  key: string;
  value: string;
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
  headerRows: HeaderRow[];
  onNameChange: (v: string) => void;
  onDescriptionChange: (v: string) => void;
  onEndpointChange: (v: string) => void;
  onApiKeyChange: (v: string) => void;
  onExternalKnowledgeIdChange: (v: string) => void;
  onTimeoutChange: (v: number) => void;
  onScoreThresholdChange: (v: number | undefined) => void;
  onHeaderRowsChange: (rows: HeaderRow[]) => void;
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
  headerRows,
  onNameChange,
  onDescriptionChange,
  onEndpointChange,
  onApiKeyChange,
  onExternalKnowledgeIdChange,
  onTimeoutChange,
  onScoreThresholdChange,
  onHeaderRowsChange,
}: ConfigCardProps) => (
  <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[20px] flex flex-col gap-[14px]">
    <div className="flex items-center justify-between">
      <span className="text-[15px] font-semibold">
        {tr('外部检索服务连接', 'External Retrieval Connection')}
      </span>
      <Tag size="small" color="blue">
        External Knowledge API
      </Tag>
    </div>
    <div className="text-[12px] coz-fg-secondary">
      {tr(
        '无需将文档重新导入平台，实时转发工作流、Agent 或业务端 SDK 的检索请求到企业既有知识库服务。',
        'Forwards retrieval requests from workflows, Agents, and SDK callers directly to your existing enterprise RAG service without re-importing documents.',
      )}
    </div>
    <div>
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
        {tr('知识库名称 *', 'Knowledge Base Name *')}
      </div>
      <Input value={name} disabled={!canEdit} onChange={onNameChange} />
    </div>
    <div>
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
        {tr('内容范围与用途说明', 'Scope & Purpose')}
      </div>
      <TextArea
        rows={2}
        value={description}
        disabled={!canEdit}
        onChange={onDescriptionChange}
      />
    </div>
    <div>
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
        {tr('检索服务地址 (Endpoint URL) *', 'Endpoint URL *')}
      </div>
      <Input
        value={endpoint}
        disabled={!canEdit}
        onChange={onEndpointChange}
        placeholder="https://rag.example.com/api/v1"
      />
    </div>
    <div>
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
        API Key（Bearer Token）
        {detail.has_api_key ? (
          <span className="ml-[8px] text-[12px] coz-fg-secondary">
            {tr('当前已配置：', 'Saved: ')}
            {detail.api_key_masked}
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
            ? tr(
                '留空则保留现有密钥，填写后保存即替换',
                'Leave blank to keep existing key, or enter a new key to replace',
              )
            : tr(
                '输入外部检索服务访问密钥（免鉴权可留空）',
                'Enter external service API key (optional if unauthenticated)',
              )
        }
      />
    </div>
    <div>
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
        {tr(
          '远端知识库标识 (knowledge_id) *',
          'Remote Knowledge ID (knowledge_id) *',
        )}
      </div>
      <Input
        value={externalKnowledgeId}
        disabled={!canEdit}
        onChange={onExternalKnowledgeIdChange}
      />
    </div>
    <div className="grid grid-cols-2 gap-[12px]">
      <div>
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          {tr('检索超时 (ms)', 'Request Timeout (ms)')}
        </div>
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
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          {tr('默认最低相关分 (0~1)', 'Default Min Score (0–1)')}
        </div>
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
    <div className="flex flex-col gap-[8px]" data-testid="external-headers-editor">
      <div className="flex items-center justify-between">
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary">
          {tr('自定义请求头 (Headers)', 'Custom Headers')}
        </div>
        <Button
          size="small"
          theme="light"
          color="primary"
          icon={<IconCozPlus />}
          disabled={!canEdit}
          onClick={() =>
            onHeaderRowsChange([...headerRows, { key: '', value: '' }])
          }
        >
          {tr('添加请求头', 'Add Header')}
        </Button>
      </div>
      {headerRows.map((row, idx) => (
        <div key={idx} className="flex items-center gap-[8px]">
          <Input
            placeholder={tr('Header 名称，如 Authorization', 'Header key')}
            value={row.key}
            disabled={!canEdit}
            onChange={v =>
              onHeaderRowsChange(
                headerRows.map((r, i) => (i === idx ? { ...r, key: v } : r)),
              )
            }
          />
          <Input
            placeholder={tr('Header 值', 'Header value')}
            value={row.value}
            disabled={!canEdit}
            onChange={v =>
              onHeaderRowsChange(
                headerRows.map((r, i) => (i === idx ? { ...r, value: v } : r)),
              )
            }
          />
          <IconButton
            icon={<IconCozTrashCan />}
            size="small"
            disabled={!canEdit}
            onClick={() =>
              onHeaderRowsChange(headerRows.filter((_, i) => i !== idx))
            }
          />
        </div>
      ))}
      <div className="text-[12px] coz-fg-secondary leading-[18px]">
        {tr(
          '显示为掩码的值保持不变，输入新值才会覆盖原密钥；未填写项保留原值',
          'Masked values remain unchanged. Enter a new value only to overwrite the original key; unfilled items keep their original values.',
        )}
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
      <span className="text-[15px] font-semibold">
        {tr('检索效果联调测试', 'Live Retrieval Test')}
      </span>
      {latencyMs !== null ? (
        <Tag size="small" color={error ? 'red' : 'green'}>
          {error
            ? tr('失败', 'Failed')
            : tr(
                `${latencyMs} ms · 命中 ${records.length} 条`,
                `${latencyMs} ms · ${records.length} hits`,
              )}
        </Tag>
      ) : null}
    </div>
    <div>
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
        {tr('模拟业务提问 (Query)', 'Sample Business Query')}
      </div>
      <TextArea
        rows={3}
        value={query}
        onChange={onQueryChange}
        placeholder={tr(
          '输入终端用户或 SDK 调用方可能发起的真实问题，验证外部库返回的片段质量...',
          'Enter a realistic end-user or SDK query to verify returned chunks and relevance scores...',
        )}
      />
    </div>
    <div className="grid grid-cols-2 gap-[12px]">
      <div>
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          {tr('返回条数 (Top K)', 'Max Results (Top K)')}
        </div>
        <InputNumber
          style={{ width: '100%' }}
          min={1}
          max={MAX_TOP_K}
          value={topK}
          onChange={v => onTopKChange(Number(v) || DEFAULT_TOP_K)}
        />
      </div>
      <div>
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          {tr('最低相关分阈值（可选）', 'Min Score Threshold (Optional)')}
        </div>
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
        className="nc-btn-primary"
        loading={testing}
        onClick={onRun}
      >
        {tr('测试检索召回', 'Run Retrieval Test')}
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
              #{idx + 1} {rec.title || tr('未命名文档', 'Untitled Document')}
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
  const [headerRows, setHeaderRows] = useState<HeaderRow[]>([]);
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
        throw new Error(json.msg || tr('加载失败', 'Failed to load'));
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
      setHeaderRows(
        Object.entries(d.external_config?.headers ?? {}).map(
          ([key, value]) => ({
            key,
            value: String(value ?? ''),
          }),
        ),
      );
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

  const validateExternalEndpoint = (): string | null => {
    const ep = endpoint.trim();
    const kid = externalKnowledgeId.trim();
    if (!ep || !kid) {
      return tr(
        '请完整填写检索服务地址与远端知识库标识',
        'Please fill in Endpoint URL and Remote Knowledge ID',
      );
    }
    try {
      const u = new URL(ep);
      if ((u.protocol !== 'http:' && u.protocol !== 'https:') || !u.host) {
        return tr(
          '检索服务地址格式不正确，需以 http:// 或 https:// 开头',
          'Endpoint URL must be a valid http:// or https:// URL',
        );
      }
    } catch {
      return tr(
        '检索服务地址格式不正确，需以 http:// 或 https:// 开头',
        'Endpoint URL must be a valid http:// or https:// URL',
      );
    }
    if (kid.length > 256) {
      return tr(
        '远端知识库标识不能超过 256 个字符',
        'Remote Knowledge ID cannot exceed 256 characters',
      );
    }
    return null;
  };

  const buildHeadersPayload = (): Record<string, string> => {
    const result: Record<string, string> = {};
    headerRows.forEach(r => {
      const k = r.key.trim();
      if (k) {
        result[k] = r.value;
      }
    });
    if (
      !Object.keys(result).length &&
      detail?.external_config?.headers &&
      Object.keys(detail.external_config.headers).length > 0
    ) {
      return { ...detail.external_config.headers };
    }
    return result;
  };

  const handleSave = async () => {
    if (!name.trim()) {
      Toast.warning(
        tr('请填写知识库名称', 'Please enter a knowledge base name'),
      );
      return;
    }
    if (name.trim().length > 150) {
      Toast.warning(
        tr(
          '知识库名称不能超过 150 个字符',
          'Knowledge base name cannot exceed 150 characters',
        ),
      );
      return;
    }
    const extErr = validateExternalEndpoint();
    if (extErr) {
      Toast.warning(extErr);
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
          headers: buildHeadersPayload(),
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
        throw new Error(json.msg || tr('保存失败', 'Failed to save'));
      }
      Toast.success(tr('配置已保存', 'Configuration saved'));
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const handleTestRetrieve = async () => {
    const extErr = validateExternalEndpoint();
    if (extErr) {
      Toast.warning(extErr);
      return;
    }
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
            headers: buildHeadersPayload(),
          },
          api_key: apiKey.trim(),
          query: testQuery.trim() || 'test',
          top_k: testTopK || DEFAULT_TOP_K,
          score_threshold: testMinScore,
        }),
      });
      const json = await res.json();
      if (!res.ok || (typeof json.code === 'number' && json.code !== 0)) {
        throw new Error(json.msg || tr('测试请求失败', 'Test request failed'));
      }
      const data = json.data ?? json;
      setTestLatencyMs(data.latency_ms ?? 0);
      if (!data.ok) {
        setTestError(data.error || tr('检索失败', 'Retrieval failed'));
        setTestRecords([]);
      } else {
        setTestRecords(Array.isArray(data.records) ? data.records : []);
        Toast.success(
          tr(
            `检索完成（${data.latency_ms}ms，命中 ${data.record_count} 条）`,
            `Retrieved ${data.record_count} hits in ${data.latency_ms}ms`,
          ),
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
        <div className="text-[14px] coz-fg-secondary">
          {tr('未找到该外部知识库', 'External knowledge base not found')}
        </div>
        <Button
          color="primary"
          onClick={() => navigate(`/space/${space_id}/knowledge`)}
        >
          {tr('返回知识库列表', 'Back to Knowledge Bases')}
        </Button>
      </div>
    );
  }

  return (
    <div className="h-full w-full flex flex-col coz-bg-primary overflow-hidden">
      <div className="nc-detail-header h-[64px] px-[24px] border-b border-solid coz-stroke-primary coz-bg-max flex items-center justify-between gap-[16px] shrink-0">
        <div className="flex items-center gap-[8px] min-w-0">
          <IconButton
            icon={<IconCozArrowLeft />}
            color="secondary"
            onClick={() => navigate(`/space/${space_id}/knowledge`)}
          />
          <ResourceObjectIcon kind="knowledge" size={36} alt={detail.name} />
          <div className="min-w-0 flex flex-col justify-center gap-[4px] pl-[2px]">
            <div className="flex items-center gap-[6px] min-w-0">
              <span className="text-[16px] leading-[22px] font-semibold coz-fg-plus truncate max-w-[300px]">
                {detail.name}
              </span>
              <Tag size="small" color="purple">
                {tr('外部知识库', 'External')}
              </Tag>
              <Tag size="small" color={enabled ? 'green' : 'red'}>
                {enabled ? tr('已启用', 'Enabled') : tr('已停用', 'Disabled')}
              </Tag>
            </div>
            {detail.description ? (
              <div className="text-[12px] leading-[18px] coz-fg-secondary truncate max-w-[480px]">
                {detail.description}
              </div>
            ) : null}
          </div>
        </div>
        <div className="flex items-center gap-[8px] shrink-0">
          <div className="flex items-center gap-[8px] text-[14px] coz-fg-secondary mr-[4px]">
            <span>{tr('对外提供检索', 'Enabled')}</span>
            <Switch
              checked={enabled}
              disabled={!detail.can_edit}
              onChange={setEnabled}
            />
          </div>
          {detail.can_edit ? (
            <Button
              size="default"
              color="hgltplus"
              className="nc-btn-primary"
              loading={saving}
              onClick={handleSave}
            >
              {tr('保存配置', 'Save Changes')}
            </Button>
          ) : null}
        </div>
      </div>

      <div className="flex-1 overflow-y-auto px-[24px] py-[20px] flex flex-col gap-[16px] max-w-[1600px] w-full">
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
            headerRows={headerRows}
            onNameChange={setName}
            onDescriptionChange={setDescription}
            onEndpointChange={setEndpoint}
            onApiKeyChange={setApiKey}
            onExternalKnowledgeIdChange={setExternalKnowledgeId}
            onTimeoutChange={setTimeoutMs}
            onScoreThresholdChange={setScoreThreshold}
            onHeaderRowsChange={setHeaderRows}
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
            {tr(
              `引用此外部库的已发布流程（${dependents.length}）`,
              `Published Flows Referencing This Knowledge Base (${dependents.length})`,
            )}
          </div>
          {dependents.length === 0 ? (
            <div className="text-[13px] coz-fg-secondary">
              {tr(
                '暂无已发布流程引用此外部知识库（业务端仍可通过 SDK 直接传入该知识库 ID 发起检索）。',
                'No published flows reference this external knowledge base yet (applications can still query it directly by dataset ID via the SDK).',
              )}
            </div>
          ) : (
            <div className="flex flex-wrap gap-[8px]">
              {dependents.map(d => (
                <Tag
                  key={`${d.workflow_id}:${d.workflow_version}`}
                  color="grey"
                >
                  {d.workflow_name || d.workflow_id} ({d.workflow_version})
                </Tag>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
