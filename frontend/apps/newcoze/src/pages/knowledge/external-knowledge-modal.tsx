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
      <span className="text-[13px] font-medium">外部协议配置</span>
      <Tag size="small" color="purple">
        Dify External Knowledge API (POST /retrieval)
      </Tag>
    </div>
    <div className="text-[12px] coz-fg-secondary">
      兼容 Dify、RAGFlow、FastGPT、MaxKB、LlamaCloud 及自研 RAG
      检索网关，支持与自建知识库在同一编排节点混合检索。
    </div>

    <div>
      <div className="text-[13px] mb-[4px]">Endpoint URL *</div>
      <Input
        value={endpoint}
        onChange={onEndpointChange}
        placeholder="例如：https://rag.example.com/api/v1（自动补全 /retrieval）"
      />
    </div>

    <div>
      <div className="text-[13px] mb-[4px]">API Key（Bearer Token）</div>
      <Input
        mode="password"
        value={apiKey}
        onChange={onApiKeyChange}
        placeholder="加密存储；若服务端无需鉴权可留空"
      />
    </div>

    <div>
      <div className="text-[13px] mb-[4px]">外部知识库 ID (knowledge_id) *</div>
      <Input
        value={externalKnowledgeId}
        onChange={onExternalKnowledgeIdChange}
        placeholder="外部系统中的 knowledge_id"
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
          value={timeoutMs}
          onChange={v => onTimeoutChange(Number(v) || DEFAULT_TIMEOUT_MS)}
        />
      </div>
      <div>
        <div className="text-[13px] mb-[4px]">默认最低分 (0~1，可选)</div>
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
          placeholder="留空则按节点设置"
        />
      </div>
    </div>

    <div className="flex items-center justify-between pt-[4px]">
      <Button size="small" loading={testing} onClick={onTest}>
        测试连接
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
            ? `连通正常 · ${testResult.latency_ms}ms · 返回 ${testResult.record_count} 条`
            : `连接失败：${testResult.error || '未知错误'}`}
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

  const handleTest = async () => {
    if (!endpoint.trim() || !externalKnowledgeId.trim()) {
      Toast.warning('请先填写 Endpoint 和外部知识库 ID');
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
        throw new Error(json.msg || '测试请求失败');
      }
      const data = (json.data ?? json) as TestResult;
      setTestResult(data);
      if (data.ok) {
        Toast.success(
          `连接成功（${data.latency_ms}ms，返回 ${data.record_count} 条）`,
        );
      } else {
        Toast.error(data.error || '连接失败');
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
      Toast.warning('请填写知识库名称');
      return;
    }
    if (isExternal && (!endpoint.trim() || !externalKnowledgeId.trim())) {
      Toast.warning('请填写外部知识库 Endpoint 和外部知识库 ID');
      return;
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
        throw new Error(json.msg || '创建失败');
      }
      const datasetId = String(
        json?.dataset_id ?? json?.data?.dataset_id ?? '',
      );
      Toast.success('创建成功');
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
      title="新建知识库"
      visible={visible}
      width={560}
      confirmLoading={submitting}
      onCancel={handleClose}
      onOk={handleCreate}
      okText="创建"
    >
      <div className="flex flex-col gap-[14px]">
        <div>
          <div className="text-[13px] font-medium mb-[6px]">知识库类型</div>
          <RadioGroup
            type="button"
            value={sourceType}
            onChange={e => {
              setSourceType(e.target.value as 'internal' | 'external');
              setTestResult(null);
            }}
          >
            <Radio value="internal">自建知识库</Radio>
            <Radio value="external">外部知识库</Radio>
          </RadioGroup>
        </div>

        <div>
          <div className="text-[13px] mb-[4px]">名称 *</div>
          <Input value={name} onChange={setName} placeholder="输入知识库名称" />
        </div>

        <div>
          <div className="text-[13px] mb-[4px]">描述</div>
          <Input
            value={description}
            onChange={setDescription}
            placeholder="说明该知识库的用途与内容范围"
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
