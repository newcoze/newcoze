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

import { tr } from '@newcoze-arch/i18n';
import { Banner, Button, Input, Select, Switch } from '@coze-arch/coze-design';

import {
  GEMINI_VERTEX_BACKEND,
  getArkApiTypeOptions,
  getCohereInputTypeOptions,
  getEmbeddingPresetGroups,
  getEmbeddingPresets,
  getGeminiEmbeddingBackendOptions,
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
        <span className="text-[13px]">
          {tr(
            '向模型服务指定输出维度 (dimensions)',
            'Send Custom Output Dimension (dimensions)',
          )}
        </span>
      </div>
      <div className="text-[12px] coz-fg-secondary">
        {tr(
          '仅 OpenAI text-embedding-3、百炼 v3/v4、智谱 embedding-3 等支持自定义维度的模型需开启；vLLM / TEI / Xinference / 硅基流动 / 千帆等固定维度服务请保持关闭，以免接口报错',
          'Enable only for variable-dimension models (OpenAI text-embedding-3, Bailian v3/v4, Zhipu embedding-3); keep off for fixed-dimension services like vLLM, TEI, SiliconFlow, or Qianfan',
        )}
      </div>
    </div>
    <div className="flex flex-col gap-[2px]">
      <div className="flex items-center gap-[8px]">
        <Switch
          checked={editing.by_azure}
          onChange={v => onChange(p => (p ? { ...p, by_azure: v } : p))}
        />
        <span className="text-[13px]">
          {tr('使用 Azure OpenAI 部署', 'Use Azure OpenAI Deployment')}
        </span>
      </div>
      <div className="text-[12px] coz-fg-secondary">
        {tr(
          '接入微软 Azure 托管的 OpenAI 向量部署时开启',
          'Enable when connecting to Microsoft Azure OpenAI embedding deployments',
        )}
      </div>
    </div>
    {editing.by_azure ? (
      <div>
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          Azure API Version *
        </div>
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
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
        {tr('向量生成场景 (Input Type)', 'Embedding Input Type')}
      </div>
      <Select
        className="w-full"
        value={editing.input_type}
        onChange={v => onChange(p => (p ? { ...p, input_type: String(v) } : p))}
        optionList={getCohereInputTypeOptions()}
      />
    </div>
    <div className="flex flex-col gap-[2px]">
      <div className="flex items-center gap-[8px]">
        <Switch
          checked={editing.send_dimensions}
          onChange={v => onChange(p => (p ? { ...p, send_dimensions: v } : p))}
        />
        <span className="text-[13px]">
          {tr(
            '向模型服务指定输出维度 (output_dimension)',
            'Send Custom Output Dimension (output_dimension)',
          )}
        </span>
      </div>
      <div className="text-[12px] coz-fg-secondary">
        {tr(
          '仅 embed-v4.0 等支持自定义维度的 Cohere 模型需要开启',
          'Enable only for Cohere models supporting custom dimensions (such as embed-v4.0)',
        )}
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
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
        {tr('Gemini 接入平台', 'Gemini Platform')}
      </div>
      <Select
        className="w-full"
        value={editing.backend}
        onChange={v => onChange(p => (p ? { ...p, backend: Number(v) } : p))}
        optionList={getGeminiEmbeddingBackendOptions()}
      />
    </div>
    {editing.backend === GEMINI_VERTEX_BACKEND ? (
      <div className="grid grid-cols-2 gap-[12px]">
        <div>
          <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
            GCP Project *
          </div>
          <Input
            value={editing.project}
            onChange={v => onChange(p => (p ? { ...p, project: v } : p))}
            placeholder="my-gcp-project"
          />
        </div>
        <div>
          <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
            Location *
          </div>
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
        <span className="text-[13px]">
          {tr(
            '向模型服务指定输出维度 (outputDimensionality)',
            'Send Custom Output Dimension (outputDimensionality)',
          )}
        </span>
      </div>
      <div className="text-[12px] coz-fg-secondary">
        {tr(
          '开启后按所填维度请求 Gemini 输出对应长度的向量（gemini-embedding-001 支持）',
          'Requests Gemini to return vectors trimmed to the configured dimension (supported by gemini-embedding-001)',
        )}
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
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
        {tr('火山方舟向量类型', 'ARK Embedding Type')}
      </div>
      <Select
        className="w-full"
        value={editing.api_type}
        onChange={v => onChange(p => (p ? { ...p, api_type: String(v) } : p))}
        optionList={getArkApiTypeOptions()}
      />
    </div>
    <div className="flex flex-col gap-[2px]">
      <div className="flex items-center gap-[8px]">
        <Switch
          checked={editing.send_dimensions}
          onChange={v => onChange(p => (p ? { ...p, send_dimensions: v } : p))}
        />
        <span className="text-[13px]">
          {tr(
            '由远端接口直接裁剪维度 (dimensions)',
            'Request Server-Side Dimension Trimming (dimensions)',
          )}
        </span>
      </div>
      <div className="text-[12px] coz-fg-secondary">
        {tr(
          '未开启时，若模型返回维度高于上方配置值，平台将在本地自动裁剪并标准化以匹配索引维度',
          'When off, outputs wider than the configured dimension are trimmed and normalized locally to match the index',
        )}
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
  const groups = getEmbeddingPresetGroups();
  const presets = getEmbeddingPresets();
  return (
    <div className="rounded-[8px] border border-solid coz-stroke-primary coz-bg-max px-[12px] py-[10px]">
      <div className="text-[12px] font-medium coz-fg-primary mb-[6px]">
        {tr(
          '快速套用常见供应商模板（可选，仅预填默认参数，仍可按需修改）',
          'Quick-Fill Provider Template (Optional — pre-fills defaults you can still edit)',
        )}
      </div>
      <Select
        className="w-full"
        placeholder={tr(
          '选择供应商后自动预填接口格式、地址与推荐模型',
          'Select a provider to pre-fill format, base URL, and model ID',
        )}
        value={selectedKey || undefined}
        showClear
        onChange={v => onSelect(v ? String(v) : '')}
      >
        {groups.map(group => (
          <Select.OptGroup key={group.key} label={group.label}>
            {presets
              .filter(p => p.groupKey === group.key)
              .map(preset => (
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
        ? tr(
            '（该服务可能不支持自定义维度参数，请关闭「向模型服务指定输出维度」后重试）',
            ' (This endpoint may not support custom dimensions—turn off "Send Custom Output Dimension" and retry)',
          )
        : '';
    return (
      <Banner
        type="danger"
        fullMode={false}
        closeIcon={null}
        description={tr(
          `连通性测试失败：${testRes.error || '未知错误'}${dimHint}`,
          `Connection test failed: ${testRes.error || 'Unknown error'}${dimHint}`,
        )}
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
              {tr(
                `连接成功（${testRes.latency_ms}ms），但模型实际输出 `,
                `Connected (${testRes.latency_ms}ms), but the model returned `,
              )}
              <strong>
                {tr(
                  `${testRes.actual_dim} 维`,
                  `${testRes.actual_dim} dimensions`,
                )}
              </strong>
              {tr(
                `（当前填写 ${editing.dim} 维）。`,
                ` (currently configured: ${editing.dim}).`,
              )}
            </span>
            <Button
              color="primary"
              size="small"
              onClick={() => onApplyDim(testRes.actual_dim)}
            >
              {tr(
                `采用 ${testRes.actual_dim} 维`,
                `Use ${testRes.actual_dim}d`,
              )}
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
      description={tr(
        `连接成功，耗时 ${testRes.latency_ms}ms，输出维度 ${testRes.actual_dim} 维。`,
        `Connected in ${testRes.latency_ms}ms — detected vector dimension: ${testRes.actual_dim}.`,
      )}
    />
  );
};
