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

export const DEFAULT_RERANK_TIMEOUT_SECONDS = 15;
export const MIN_RERANK_TIMEOUT_SECONDS = 3;
export const MAX_RERANK_TIMEOUT_SECONDS = 120;

export type RerankProvider = 'cohere' | 'dashscope' | 'voyage' | 'tei';

export interface RerankProviderMeta {
  value: RerankProvider;
  label: string;
  description: string;
  baseUrlPlaceholder: string;
  baseUrlHint: string;
  modelPlaceholder: string;
  modelRequired: boolean;
  apiKeyHint: string;
}

export const getRerankProviders = (): RerankProviderMeta[] => [
  {
    value: 'cohere',
    label: tr(
      'Cohere 兼容格式（覆盖 Cohere / Jina / 硅基流动 / 千帆 / 百炼兼容 / vLLM / Xinference）',
      'Cohere-Compatible (Cohere / Jina / SiliconFlow / Qianfan / Bailian / vLLM / Xinference)',
    ),
    description: tr(
      '通用 /rerank 与 /reranks 精排接口，自动兼容主流云与推理网关的返回结构',
      'Standard /rerank and /reranks endpoints compatible with major cloud providers and self-hosted gateways',
    ),
    baseUrlPlaceholder: 'https://api.siliconflow.cn/v1',
    baseUrlHint: tr(
      '未以 /rerank 或 /reranks 结尾时会自动补全 /rerank（百炼兼容模式可填完整 /compatible-api/v1/reranks）',
      'Automatically appends /rerank unless the URL already ends with /rerank or /reranks',
    ),
    modelPlaceholder: 'BAAI/bge-reranker-v2-m3',
    modelRequired: true,
    apiKeyHint: tr(
      '内网免鉴权推理服务（如私有 vLLM / Xinference）可留空',
      'Leave blank for unauthenticated internal services (such as self-hosted vLLM / Xinference)',
    ),
  },
  {
    value: 'dashscope',
    label: tr(
      '阿里云百炼原生格式（DashScope text-rerank）',
      'Alibaba Cloud Bailian Native (DashScope text-rerank)',
    ),
    description: tr(
      '阿里云百炼原生文本精排接口，支持 gte-rerank-v2、qwen3-rerank 等模型',
      'Alibaba Cloud Bailian native text-rerank endpoint supporting gte-rerank-v2 and qwen3-rerank',
    ),
    baseUrlPlaceholder:
      'https://dashscope.aliyuncs.com/api/v1/services/rerank/text-rerank/text-rerank',
    baseUrlHint: tr(
      '留空默认使用阿里云百炼官方 text-rerank 接口地址',
      'Defaults to the official DashScope text-rerank endpoint when left blank',
    ),
    modelPlaceholder: 'gte-rerank-v2',
    modelRequired: true,
    apiKeyHint: tr('填写阿里云百炼 API Key（sk-...）', 'Enter your DashScope API key (sk-...)'),
  },
  {
    value: 'voyage',
    label: tr(
      'Voyage AI 格式（rerank-2.5 / rerank-2）',
      'Voyage AI (rerank-2.5 / rerank-2)',
    ),
    description: tr(
      '对接 Voyage AI 原生 /v1/rerank 精排服务',
      'Connects to Voyage AI native /v1/rerank endpoints',
    ),
    baseUrlPlaceholder: 'https://api.voyageai.com/v1',
    baseUrlHint: tr(
      '留空默认使用 https://api.voyageai.com/v1（自动补全 /rerank）',
      'Defaults to https://api.voyageai.com/v1 (/rerank appended automatically)',
    ),
    modelPlaceholder: 'rerank-2.5',
    modelRequired: true,
    apiKeyHint: tr('填写 Voyage AI API Key', 'Enter your Voyage AI API key'),
  },
  {
    value: 'tei',
    label: tr(
      'HuggingFace TEI 原生格式（私有化部署）',
      'HuggingFace TEI Native (Self-Hosted)',
    ),
    description: tr(
      '对接 Text Embeddings Inference 原生 /rerank 私有部署服务',
      'Connects to self-hosted HuggingFace Text Embeddings Inference /rerank endpoints',
    ),
    baseUrlPlaceholder: 'http://127.0.0.1:8080',
    baseUrlHint: tr(
      '填写 TEI 服务根地址，未以 /rerank 结尾时自动补全',
      'Enter the TEI base URL (/rerank appended automatically if omitted)',
    ),
    modelPlaceholder: tr(
      'TEI 原生接口无需填写模型标识',
      'Model ID is not required for native TEI',
    ),
    modelRequired: false,
    apiKeyHint: tr(
      '若 TEI 启动时未启用 --api-key 鉴权可留空',
      'Leave blank if TEI was started without --api-key',
    ),
  },
];

export const getRerankProviderMap = (): Record<string, RerankProviderMeta> =>
  Object.fromEntries(getRerankProviders().map(p => [p.value, p]));

export type RerankPresetGroupKey = 'global' | 'cn' | 'private';

export const getRerankPresetGroups = (): Array<{
  key: RerankPresetGroupKey;
  label: string;
}> => [
  { key: 'global', label: tr('通用 / 国际云', 'Global Cloud') },
  { key: 'cn', label: tr('国内主流云', 'China Cloud Providers') },
  { key: 'private', label: tr('私有化 / 统一网关', 'Self-Hosted & Gateways') },
];

export interface RerankPreset {
  key: string;
  groupKey: RerankPresetGroupKey;
  label: string;
  provider: RerankProvider;
  base_url: string;
  model: string;
}

export const getRerankPresets = (): RerankPreset[] => [
  {
    key: 'cohere',
    groupKey: 'global',
    label: 'Cohere (rerank-v3.5)',
    provider: 'cohere',
    base_url: 'https://api.cohere.com/v2',
    model: 'rerank-v3.5',
  },
  {
    key: 'jina',
    groupKey: 'global',
    label: 'Jina AI (jina-reranker-v2)',
    provider: 'cohere',
    base_url: 'https://api.jina.ai/v1',
    model: 'jina-reranker-v2-base-multilingual',
  },
  {
    key: 'voyage',
    groupKey: 'global',
    label: 'Voyage AI (rerank-2.5)',
    provider: 'voyage',
    base_url: 'https://api.voyageai.com/v1',
    model: 'rerank-2.5',
  },
  {
    key: 'dashscope-native',
    groupKey: 'cn',
    label: tr(
      '阿里云百炼 原生 (gte-rerank-v2)',
      'Alibaba Bailian Native (gte-rerank-v2)',
    ),
    provider: 'dashscope',
    base_url:
      'https://dashscope.aliyuncs.com/api/v1/services/rerank/text-rerank/text-rerank',
    model: 'gte-rerank-v2',
  },
  {
    key: 'dashscope-compat',
    groupKey: 'cn',
    label: tr(
      '阿里云百炼 兼容模式 (qwen3-rerank)',
      'Alibaba Bailian Compatible (qwen3-rerank)',
    ),
    provider: 'cohere',
    base_url: 'https://dashscope.aliyuncs.com/compatible-api/v1/reranks',
    model: 'qwen3-rerank',
  },
  {
    key: 'siliconflow',
    groupKey: 'cn',
    label: tr(
      '硅基流动 SiliconFlow (bge-reranker-v2-m3)',
      'SiliconFlow (bge-reranker-v2-m3)',
    ),
    provider: 'cohere',
    base_url: 'https://api.siliconflow.cn/v1',
    model: 'BAAI/bge-reranker-v2-m3',
  },
  {
    key: 'qianfan',
    groupKey: 'cn',
    label: tr(
      '百度千帆 v2 (bce-reranker-base)',
      'Baidu Qianfan v2 (bce-reranker-base)',
    ),
    provider: 'cohere',
    base_url: 'https://qianfan.baidubce.com/v2',
    model: 'bce-reranker-base',
  },
  {
    key: 'vllm',
    groupKey: 'private',
    label: tr('vLLM（本地 / 内网）', 'vLLM (Local / Intranet)'),
    provider: 'cohere',
    base_url: 'http://127.0.0.1:8000/v1',
    model: 'BAAI/bge-reranker-v2-m3',
  },
  {
    key: 'xinference',
    groupKey: 'private',
    label: tr('Xinference（本地 / 内网）', 'Xinference (Local / Intranet)'),
    provider: 'cohere',
    base_url: 'http://127.0.0.1:9997/v1',
    model: 'bge-reranker-v2-m3',
  },
  {
    key: 'tei',
    groupKey: 'private',
    label: tr('HuggingFace TEI（原生格式）', 'HuggingFace TEI (Native)'),
    provider: 'tei',
    base_url: 'http://127.0.0.1:8080',
    model: '',
  },
  {
    key: 'oneapi',
    groupKey: 'private',
    label: 'OneAPI / NewAPI / LiteLLM',
    provider: 'cohere',
    base_url: 'http://127.0.0.1:3000/v1',
    model: 'BAAI/bge-reranker-v2-m3',
  },
];

export const normalizeRerankProvider = (raw?: string): RerankProvider => {
  const v = (raw || '').trim().toLowerCase();
  if (v === 'dashscope' || v === 'voyage' || v === 'tei') {
    return v;
  }
  return 'cohere';
};
