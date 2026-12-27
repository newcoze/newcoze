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

import { Banner, Button, Input, Select, Switch } from '@coze-arch/coze-design';

import {
  ARK_API_TYPE_OPTIONS,
  COHERE_INPUT_TYPE_OPTIONS,
  EMBEDDING_PRESETS,
  GEMINI_EMBEDDING_BACKEND_OPTIONS,
  GEMINI_VERTEX_BACKEND,
  type EditingEmbeddingState,
} from './embedding-types';
import type { EmbeddingProfileTestResp } from './api';

type StateUpdater = (
  updater: (prev: EditingEmbeddingState | null) => EditingEmbeddingState | null,
) => void;

const OpenAIFields = ({
  editing,
  onChange,
}: {
  editing: EditingEmbeddingState;
  onChange: StateUpdater;
}) => (
  <div className="flex flex-col gap-[10px]">
    <div className="flex flex-col gap-[2px]">
      <div className="flex items-center gap-[8px]">
        <Switch
          checked={editing.send_dimensions}
          onChange={v => onChange(p => (p ? { ...p, send_dimensions: v } : p))}
        />
        <span className="text-[13px]">透传 dimensions 参数</span>
      </div>
      <div className="text-[12px] coz-fg-secondary">
        仅 OpenAI text-embedding-3、百炼 v3/v4、智谱 embedding-3
        等可变维度模型需要开启；vLLM / TEI / Xinference / 硅基流动 /
        千帆建议关闭，避免报错
      </div>
    </div>
    <div className="flex flex-col gap-[2px]">
      <div className="flex items-center gap-[8px]">
        <Switch
          checked={editing.by_azure}
          onChange={v => onChange(p => (p ? { ...p, by_azure: v } : p))}
        />
        <span className="text-[13px]">使用 Azure OpenAI 接口</span>
      </div>
      <div className="text-[12px] coz-fg-secondary">
        开启后按 Azure OpenAI 部署路由格式发起向量请求
      </div>
    </div>
    {editing.by_azure ? (
      <div>
        <div className="text-[13px] mb-[4px]">Azure API Version *</div>
        <Input
          value={editing.api_version}
          onChange={v => onChange(p => (p ? { ...p, api_version: v } : p))}
          placeholder="2024-10-21"
        />
      </div>
    ) : null}
  </div>
);

const CohereFields = ({
  editing,
  onChange,
}: {
  editing: EditingEmbeddingState;
  onChange: StateUpdater;
}) => (
  <div className="flex flex-col gap-[10px]">
    <div>
      <div className="text-[13px] mb-[4px]">向量用途 (Input Type)</div>
      <Select
        className="w-full"
        value={editing.input_type}
        onChange={v => onChange(p => (p ? { ...p, input_type: String(v) } : p))}
        optionList={COHERE_INPUT_TYPE_OPTIONS}
      />
    </div>
    <div className="flex flex-col gap-[2px]">
      <div className="flex items-center gap-[8px]">
        <Switch
          checked={editing.send_dimensions}
          onChange={v => onChange(p => (p ? { ...p, send_dimensions: v } : p))}
        />
        <span className="text-[13px]">透传 output_dimension 参数</span>
      </div>
      <div className="text-[12px] coz-fg-secondary">
        仅 embed-v4.0 等支持自定义维度的 Cohere 模型需要开启
      </div>
    </div>
  </div>
);

const GeminiFields = ({
  editing,
  onChange,
}: {
  editing: EditingEmbeddingState;
  onChange: StateUpdater;
}) => (
  <div className="flex flex-col gap-[10px]">
    <div>
      <div className="text-[13px] mb-[4px]">Gemini 接入方式</div>
      <Select
        className="w-full"
        value={editing.backend}
        onChange={v => onChange(p => (p ? { ...p, backend: Number(v) } : p))}
        optionList={GEMINI_EMBEDDING_BACKEND_OPTIONS}
      />
    </div>
    {editing.backend === GEMINI_VERTEX_BACKEND ? (
      <div className="grid grid-cols-2 gap-[12px]">
        <div>
          <div className="text-[13px] mb-[4px]">GCP Project *</div>
          <Input
            value={editing.project}
            onChange={v => onChange(p => (p ? { ...p, project: v } : p))}
            placeholder="my-gcp-project"
          />
        </div>
        <div>
          <div className="text-[13px] mb-[4px]">Location *</div>
          <Input
            value={editing.location}
            onChange={v => onChange(p => (p ? { ...p, location: v } : p))}
            placeholder="us-central1"
          />
        </div>
      </div>
    ) : null}
    <div className="flex flex-col gap-[2px]">
      <div className="flex items-center gap-[8px]">
        <Switch
          checked={editing.send_dimensions}
          onChange={v => onChange(p => (p ? { ...p, send_dimensions: v } : p))}
        />
        <span className="text-[13px]">透传 outputDimensionality 参数</span>
      </div>
      <div className="text-[12px] coz-fg-secondary">
        开启后按所填维度请求 Gemini 截断输出（gemini-embedding-001 支持）
      </div>
    </div>
  </div>
);

const ArkFields = ({
  editing,
  onChange,
}: {
  editing: EditingEmbeddingState;
  onChange: StateUpdater;
}) => (
  <div className="flex flex-col gap-[10px]">
    <div>
      <div className="text-[13px] mb-[4px]">ARK API 类型</div>
      <Select
        className="w-full"
        value={editing.api_type}
        onChange={v => onChange(p => (p ? { ...p, api_type: String(v) } : p))}
        optionList={ARK_API_TYPE_OPTIONS}
      />
    </div>
    <div className="flex flex-col gap-[2px]">
      <div className="flex items-center gap-[8px]">
        <Switch
          checked={editing.send_dimensions}
          onChange={v => onChange(p => (p ? { ...p, send_dimensions: v } : p))}
        />
        <span className="text-[13px]">透传 dimensions 参数</span>
      </div>
      <div className="text-[12px] coz-fg-secondary">
        未开启时将对模型输出做本地截断与 L2 归一化（若模型输出大于配置维度）
      </div>
    </div>
  </div>
);

export const ProtocolSpecificFields = ({
  editing,
  onChange,
}: {
  editing: EditingEmbeddingState;
  onChange: StateUpdater;
}) => {
  switch (editing.provider) {
    case 'openai':
      return <OpenAIFields editing={editing} onChange={onChange} />;
    case 'cohere':
      return <CohereFields editing={editing} onChange={onChange} />;
    case 'gemini':
      return <GeminiFields editing={editing} onChange={onChange} />;
    case 'ark':
      return <ArkFields editing={editing} onChange={onChange} />;
    default:
      return null;
  }
};

export const PresetSelector = ({
  selectedKey,
  onSelect,
}: {
  selectedKey: string;
  onSelect: (key: string) => void;
}) => {
  const groups = ['通用 / 国际', '国内主流云', '私有化 / 网关'] as const;
  return (
    <div className="rounded-[8px] border border-solid coz-stroke-primary coz-bg-max px-[12px] py-[10px]">
      <div className="text-[12px] font-medium coz-fg-primary mb-[6px]">
        快速套用供应商模板（可选，仅预填参数，不影响自由修改）
      </div>
      <Select
        className="w-full"
        placeholder="选择常用供应商一键预填（如 OpenAI、阿里云百炼、硅基流动、Ollama、vLLM 等）"
        value={selectedKey || undefined}
        showClear
        onChange={v => onSelect(v ? String(v) : '')}
      >
        {groups.map(group => (
          <Select.OptGroup key={group} label={group}>
            {EMBEDDING_PRESETS.filter(p => p.group === group).map(preset => (
              <Select.Option key={preset.key} value={preset.key}>
                {preset.label}
              </Select.Option>
            ))}
          </Select.OptGroup>
        ))}
      </Select>
    </div>
  );
};

export const TestResultBar = ({
  testRes,
  editing,
  onApplyDim,
}: {
  testRes: EmbeddingProfileTestResp | null;
  editing: EditingEmbeddingState;
  onApplyDim: (dim: number) => void;
}) => {
  if (!testRes) {
    return null;
  }
  if (!testRes.ok) {
    const dimHint =
      editing.provider === 'openai' &&
      editing.send_dimensions &&
      /dimension/i.test(testRes.error || '')
        ? '（提示：该服务可能不支持 dimensions 参数，可尝试关闭「透传 dimensions 参数」后重试）'
        : '';
    return (
      <Banner
        type="danger"
        fullMode={false}
        closeIcon={null}
        description={`连通性测试失败：${testRes.error || '未知错误'}${dimHint}`}
      />
    );
  }
  const mismatch = Boolean(editing.dim) && editing.dim !== testRes.actual_dim;
  if (mismatch) {
    return (
      <Banner
        type="warning"
        fullMode={false}
        closeIcon={null}
        description={
          <div className="flex items-center justify-between gap-[8px]">
            <span>
              连接成功（{testRes.latency_ms}ms），但模型实际输出{' '}
              <strong>{testRes.actual_dim} 维</strong>（当前填写 {editing.dim}{' '}
              维）。
            </span>
            <Button size="small" onClick={() => onApplyDim(testRes.actual_dim)}>
              采用 {testRes.actual_dim} 维
            </Button>
          </div>
        }
      />
    );
  }
  return (
    <Banner
      type="success"
      fullMode={false}
      closeIcon={null}
      description={`连接成功，耗时 ${testRes.latency_ms}ms，输出维度 ${testRes.actual_dim} 维。`}
    />
  );
};
