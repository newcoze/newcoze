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

/* eslint-disable @newcoze-arch/max-line-per-function */
import { useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import {
  Button,
  Input,
  InputNumber,
  Modal,
  Radio,
  RadioGroup,
  Tag,
  Toast,
} from '@coze-arch/coze-design';

const DEFAULT_TIMEOUT_MS = 15000;
const MIN_TIMEOUT_MS = 1000;
const MAX_TIMEOUT_MS = 60000;
const DEFAULT_TEST_TOP_K = 3;

export interface CreateKnowledgeModalProps {
  visible: boolean;
  spaceId: string;
  onCancel: () => void;
  onCreated: (datasetId: string, isExternal: boolean) => void;
}

interface TestResult {
  ok: boolean;
  latency_ms: number;
  record_count: number;
  error?: string;
}

interface ExternalFieldsProps {
  endpoint: string;
  apiKey: string;
  externalKnowledgeId: string;
  timeoutMs: number;
  scoreThreshold: number | undefined;
  testing: boolean;
  testResult: TestResult | null;
  onEndpointChange: (v: string) => void;
  onApiKeyChange: (v: string) => void;
  onExternalKnowledgeIdChange: (v: string) => void;
  onTimeoutChange: (v: number) => void;
  onScoreThresholdChange: (v: number | undefined) => void;
  onTest: () => void;
}

const ExternalProtocolFields = ({
  endpoint,
  apiKey,
  externalKnowledgeId,
  timeoutMs,
  scoreThreshold,
  testing,
  testResult,
  onEndpointChange,
  onApiKeyChange,
  onExternalKnowledgeIdChange,
  onTimeoutChange,
  onScoreThresholdChange,
  onTest,
}: ExternalFieldsProps) => (
  <div className="flex flex-col gap-[12px] p-[12px] rounded-[8px] border border-solid coz-stroke-primary coz-bg-plus">
    <div className="flex items-center justify-between">
      <span className="text-[13px] font-medium">
        {tr('外部检索服务连接', 'External Retrieval Connection')}
      </span>
      <Tag size="small" color="purple">
        POST /retrieval
      </Tag>
    </div>
    <div className="text-[12px] coz-fg-secondary">
      {tr(
        '直接对接企业已有的 RAG 检索服务（兼容 Dify、RAGFlow、FastGPT、MaxKB、LlamaCloud 及自研检索网关），无需二次搬迁文档，即可在工作流中与自建知识库联合检索，或通过平台 SDK 统一查询。',
        'Connect your existing enterprise RAG service (compatible with Dify, RAGFlow, FastGPT, MaxKB, LlamaCloud, or custom gateways) without re-importing documents, and query it alongside built-in knowledge bases in flows or via the SDK.',
      )}
    </div>

    <div>
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
        {tr('检索服务地址 (Endpoint URL) *', 'Endpoint URL *')}
      </div>
      <Input
        value={endpoint}
        onChange={onEndpointChange}
        placeholder={tr(
          '例如：https://rag.example.com/api/v1（末尾自动补全 /retrieval）',
          'e.g. https://rag.example.com/api/v1 (/retrieval appended automatically)',
        )}
      />
    </div>

    <div>
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
        API Key（Bearer Token）
      </div>
      <Input
        mode="password"
        value={apiKey}
        onChange={onApiKeyChange}
        placeholder={tr(
          '服务端加密保存；若外部服务无需鉴权可留空',
          'Stored encrypted; leave blank if the external service requires no auth',
        )}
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
        onChange={onExternalKnowledgeIdChange}
        placeholder={tr(
          '填写外部检索系统中对应的知识库 ID',
          'Knowledge base ID in the external retrieval service',
        )}
      />
    </div>

    <div className="grid grid-cols-2 gap-[12px]">
      <div>
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          {tr('请求超时 (ms)', 'Request Timeout (ms)')}
        </div>
        <InputNumber
          style={{ width: '100%' }}
          min={MIN_TIMEOUT_MS}
          max={MAX_TIMEOUT_MS}
          step={MIN_TIMEOUT_MS}
          value={timeoutMs}
          onChange={v => onTimeoutChange(Number(v) || DEFAULT_TIMEOUT_MS)}
        />
      </div>
      <div>
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          {tr(
            '默认最低相关分 (0~1，可选)',
            'Default Min Score (0–1, Optional)',
          )}
        </div>
        <InputNumber
          style={{ width: '100%' }}
          min={0}
          max={1}
          step={0.05}
          value={scoreThreshold}
          onChange={v =>
            onScoreThresholdChange(
              v === '' || v === null || v === undefined ? undefined : Number(v),
            )
          }
          placeholder={tr('留空则按调用处设置', 'Follow node / caller setting')}
        />
      </div>
    </div>

    <div className="flex items-center justify-between pt-[4px]">
      <Button color="primary" size="small" loading={testing} onClick={onTest}>
        {tr('测试连接', 'Test Connection')}
      </Button>
      {testResult ? (
        <span
          className={
            testResult.ok
              ? 'text-[12px] text-emerald-600'
              : 'text-[12px] text-red-500'
          }
        >
          {testResult.ok
            ? tr(
                `连通正常 · ${testResult.latency_ms}ms · 返回 ${testResult.record_count} 条`,
                `Connected · ${testResult.latency_ms}ms · ${testResult.record_count} records`,
              )
            : tr(
                `连接失败：${testResult.error || '未知错误'}`,
                `Connection failed: ${testResult.error || 'Unknown error'}`,
              )}
        </span>
      ) : null}
    </div>
  </div>
);

export const CreateKnowledgeModal = ({
  visible,
  spaceId,
  onCancel,
  onCreated,
}: CreateKnowledgeModalProps) => {
  const [sourceType, setSourceType] = useState<'internal' | 'external'>(
    'internal',
  );
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [endpoint, setEndpoint] = useState('');
  const [apiKey, setApiKey] = useState('');
  const [externalKnowledgeId, setExternalKnowledgeId] = useState('');
  const [timeoutMs, setTimeoutMs] = useState<number>(DEFAULT_TIMEOUT_MS);
  const [scoreThreshold, setScoreThreshold] = useState<number | undefined>(
    undefined,
  );
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<TestResult | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const resetForm = () => {
    setSourceType('internal');
    setName('');
    setDescription('');
    setEndpoint('');
    setApiKey('');
    setExternalKnowledgeId('');
    setTimeoutMs(DEFAULT_TIMEOUT_MS);
    setScoreThreshold(undefined);
    setTestResult(null);
  };

  const handleClose = () => {
    resetForm();
    onCancel();
  };

  const validateExternalFields = (): string | null => {
    const ep = endpoint.trim();
    const kid = externalKnowledgeId.trim();
    if (!ep || !kid) {
      return tr(
        '请填写检索服务地址与远端知识库标识',
        'Please enter Endpoint URL and Remote Knowledge ID',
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

  const handleTest = async () => {
    const err = validateExternalFields();
    if (err) {
      Toast.warning(err);
      return;
    }
    setTesting(true);
    setTestResult(null);
    try {
      const res = await fetch('/api/knowledge/external/test', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          space_id: spaceId,
          external_config: {
            protocol: 'dify_external_v1',
            endpoint: endpoint.trim(),
            external_knowledge_id: externalKnowledgeId.trim(),
            timeout_ms: timeoutMs || DEFAULT_TIMEOUT_MS,
            score_threshold: scoreThreshold,
          },
          api_key: apiKey.trim(),
          query: 'test',
          top_k: DEFAULT_TEST_TOP_K,
        }),
      });
      const json = await res.json();
      if (!res.ok || (typeof json.code === 'number' && json.code !== 0)) {
        throw new Error(json.msg || tr('测试请求失败', 'Test request failed'));
      }
      const data = (json.data ?? json) as TestResult;
      setTestResult(data);
      if (data.ok) {
        Toast.success(
          tr(
            `连接成功（${data.latency_ms}ms，返回 ${data.record_count} 条）`,
            `Connected (${data.latency_ms}ms, ${data.record_count} records)`,
          ),
        );
      } else {
        Toast.error(data.error || tr('连接失败', 'Connection failed'));
      }
    } catch (e) {
      const msg = (e as Error).message;
      setTestResult({ ok: false, latency_ms: 0, record_count: 0, error: msg });
      Toast.error(msg);
    } finally {
      setTesting(false);
    }
  };

  const handleCreate = async () => {
    const trimmedName = name.trim();
    const isExternal = sourceType === 'external';
    if (!trimmedName) {
      Toast.warning(
        tr('请填写知识库名称', 'Please enter a knowledge base name'),
      );
      return;
    }
    if (trimmedName.length > 150) {
      Toast.warning(
        tr(
          '知识库名称不能超过 150 个字符',
          'Knowledge base name cannot exceed 150 characters',
        ),
      );
      return;
    }
    if (isExternal) {
      const err = validateExternalFields();
      if (err) {
        Toast.warning(err);
        return;
      }
    }
    setSubmitting(true);
    try {
      const url = isExternal
        ? '/api/knowledge/external/create'
        : '/api/knowledge/create';
      const body = isExternal
        ? {
            space_id: spaceId,
            name: trimmedName,
            description: description.trim(),
            icon_uri: 'default_icon/default_dataset_icon.png',
            external_config: {
              protocol: 'dify_external_v1',
              endpoint: endpoint.trim(),
              external_knowledge_id: externalKnowledgeId.trim(),
              timeout_ms: timeoutMs || DEFAULT_TIMEOUT_MS,
              score_threshold: scoreThreshold,
            },
            api_key: apiKey.trim(),
          }
        : {
            space_id: spaceId,
            name: trimmedName,
            description: description.trim(),
            icon_uri: 'default_icon/default_dataset_icon.png',
          };

      const res = await fetch(url, {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      const json = await res.json();
      if (!res.ok || (typeof json.code === 'number' && json.code !== 0)) {
        throw new Error(json.msg || tr('创建失败', 'Failed to create'));
      }
      const datasetId = String(
        json?.dataset_id ?? json?.data?.dataset_id ?? '',
      );
      Toast.success(tr('创建成功', 'Created'));
      resetForm();
      onCreated(datasetId, isExternal);
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={tr('新建知识库', 'New Knowledge Base')}
      visible={visible}
      width={560}
      confirmLoading={submitting}
      onCancel={handleClose}
      onOk={handleCreate}
      okText={tr('创建', 'Create')}
      cancelText={tr('取消', 'Cancel')}
      okButtonColor="brand"
    >
      <div className="flex flex-col gap-[14px]">
        <div>
          <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
            {tr('知识来源方式', 'Knowledge Source')}
          </div>
          <RadioGroup
            type="button"
            value={sourceType}
            onChange={e => {
              setSourceType(e.target.value as 'internal' | 'external');
              setTestResult(null);
            }}
          >
            <Radio value="internal">
              {tr(
                '自建知识库（上传文档托管）',
                'Built-in (Upload & host docs)',
              )}
            </Radio>
            <Radio value="external">
              {tr(
                '外部知识库（对接既有检索服务）',
                'External (Connect existing RAG)',
              )}
            </Radio>
          </RadioGroup>
          <div className="text-[12px] coz-fg-secondary mt-[6px]">
            {sourceType === 'internal'
              ? tr(
                  '上传业务文档、表格或图片由平台完成切分与索引，支持草稿编辑与按版本号发布上线，确保日常维护不影响线上 SDK 与工作流检索。',
                  'Upload documents, spreadsheets, or images for Newcoze to split and index, with draft editing and versioned releases so updates never disrupt live SDK or workflow queries.',
                )
              : tr(
                  '不复制原始文档，在工作流或 SDK 检索时实时请求企业内部已有的检索接口。',
                  'Queries your existing enterprise retrieval endpoint in real time during workflow execution or SDK retrieval calls without copying source files.',
                )}
          </div>
        </div>

        <div>
          <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
            {tr('名称 *', 'Name *')}
          </div>
          <Input
            value={name}
            onChange={setName}
            placeholder={tr(
              '例如：产品售后 FAQ / 内部人事制度库',
              'e.g. Product Support FAQ / HR Policies',
            )}
          />
        </div>

        <div>
          <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
            {tr('内容范围与业务用途', 'Scope & Business Purpose')}
          </div>
          <Input
            value={description}
            onChange={setDescription}
            placeholder={tr(
              '说明涵盖的业务知识范围；模型与 SDK 接入方也会参考此说明判断检索目标',
              'Describe what knowledge this covers; helps models and SDK integrators identify the right dataset',
            )}
          />
        </div>

        {sourceType === 'external' ? (
          <ExternalProtocolFields
            endpoint={endpoint}
            apiKey={apiKey}
            externalKnowledgeId={externalKnowledgeId}
            timeoutMs={timeoutMs}
            scoreThreshold={scoreThreshold}
            testing={testing}
            testResult={testResult}
            onEndpointChange={setEndpoint}
            onApiKeyChange={setApiKey}
            onExternalKnowledgeIdChange={setExternalKnowledgeId}
            onTimeoutChange={setTimeoutMs}
            onScoreThresholdChange={setScoreThreshold}
            onTest={handleTest}
          />
        ) : null}
      </div>
    </Modal>
  );
};
