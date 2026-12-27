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

export const RERANK_PROVIDERS: RerankProviderMeta[] = [
  {
    value: 'cohere',
    label:
      'Cohere 兼容协议（最通用，覆盖 Cohere / Jina / 硅基流动 / 千帆 / 百炼兼容 / vLLM / Xinference）',
    description:
      '标准 /rerank 与 /reranks 接口，自动兼容 results / data / output.results 响应结构',
    baseUrlPlaceholder: 'https://api.siliconflow.cn/v1',
    baseUrlHint:
      '若未以 /rerank 或 /reranks 结尾将自动补全 /rerank（百炼兼容模式可填完整 /compatible-api/v1/reranks）',
    modelPlaceholder: 'BAAI/bge-reranker-v2-m3',
    modelRequired: true,
    apiKeyHint: '私有化免鉴权服务（如内网 vLLM / Xinference）可留空',
  },
  {
    value: 'dashscope',
    label: '阿里云百炼原生协议（DashScope text-rerank）',
    description:
      '阿里云百炼原生文本重排接口，支持 gte-rerank-v2、qwen3-rerank 等模型',
    baseUrlPlaceholder:
      'https://dashscope.aliyuncs.com/api/v1/services/rerank/text-rerank/text-rerank',
    baseUrlHint: '留空默认使用百炼北京地域原生 text-rerank 接口地址',
    modelPlaceholder: 'gte-rerank-v2',
    modelRequired: true,
    apiKeyHint: '填写阿里云百炼 API Key（sk-...）',
  },
  {
    value: 'voyage',
    label: 'Voyage AI 协议（rerank-2.5 / rerank-2）',
    description: 'Voyage AI 原生 /v1/rerank 接口（top_k 请求与 data 响应结构）',
    baseUrlPlaceholder: 'https://api.voyageai.com/v1',
    baseUrlHint: '留空默认 https://api.voyageai.com/v1（自动补全 /rerank）',
    modelPlaceholder: 'rerank-2.5',
    modelRequired: true,
    apiKeyHint: '填写 Voyage AI API Key',
  },
  {
    value: 'tei',
    label: 'HuggingFace TEI 原生协议（私有化部署）',
    description:
      'Text Embeddings Inference 原生 /rerank 接口（query + texts 请求，支持自动截断）',
    baseUrlPlaceholder: 'http://127.0.0.1:8080',
    baseUrlHint: 'TEI 服务地址，未以 /rerank 结尾时自动补全 /rerank',
    modelPlaceholder: 'TEI 原生接口无需填写模型名',
    modelRequired: false,
    apiKeyHint: '若 TEI 启动时未配置 --api-key 可留空',
  },
];

export const RERANK_PROVIDER_MAP: Record<string, RerankProviderMeta> =
  Object.fromEntries(RERANK_PROVIDERS.map(p => [p.value, p]));

export type RerankPresetGroup = '通用 / 国际' | '国内主流云' | '私有化 / 网关';

export const RERANK_PRESET_GROUPS: RerankPresetGroup[] = [
  '通用 / 国际',
  '国内主流云',
  '私有化 / 网关',
];

export interface RerankPreset {
  key: string;
  group: RerankPresetGroup;
  label: string;
  provider: RerankProvider;
  base_url: string;
  model: string;
}

export const RERANK_PRESETS: RerankPreset[] = [
  // 通用 / 国际
  {
    key: 'cohere',
    group: '通用 / 国际',
    label: 'Cohere (rerank-v3.5)',
    provider: 'cohere',
    base_url: 'https://api.cohere.com/v2',
    model: 'rerank-v3.5',
  },
  {
    key: 'jina',
    group: '通用 / 国际',
    label: 'Jina AI (jina-reranker-v2)',
    provider: 'cohere',
    base_url: 'https://api.jina.ai/v1',
    model: 'jina-reranker-v2-base-multilingual',
  },
  {
    key: 'voyage',
    group: '通用 / 国际',
    label: 'Voyage AI (rerank-2.5)',
    provider: 'voyage',
    base_url: 'https://api.voyageai.com/v1',
    model: 'rerank-2.5',
  },
  // 国内主流云
  {
    key: 'dashscope-native',
    group: '国内主流云',
    label: '阿里云百炼 原生 (gte-rerank-v2)',
    provider: 'dashscope',
    base_url:
      'https://dashscope.aliyuncs.com/api/v1/services/rerank/text-rerank/text-rerank',
    model: 'gte-rerank-v2',
  },
  {
    key: 'dashscope-compat',
    group: '国内主流云',
    label: '阿里云百炼 兼容模式 (qwen3-rerank)',
    provider: 'cohere',
    base_url: 'https://dashscope.aliyuncs.com/compatible-api/v1/reranks',
    model: 'qwen3-rerank',
  },
  {
    key: 'siliconflow',
    group: '国内主流云',
    label: '硅基流动 SiliconFlow (bge-reranker-v2-m3)',
    provider: 'cohere',
    base_url: 'https://api.siliconflow.cn/v1',
    model: 'BAAI/bge-reranker-v2-m3',
  },
  {
    key: 'qianfan',
    group: '国内主流云',
    label: '百度千帆 v2 (bce-reranker-base)',
    provider: 'cohere',
    base_url: 'https://qianfan.baidubce.com/v2',
    model: 'bce-reranker-base',
  },
  // 私有化 / 网关
  {
    key: 'vllm',
    group: '私有化 / 网关',
    label: 'vLLM（本地 / 内网）',
    provider: 'cohere',
    base_url: 'http://127.0.0.1:8000/v1',
    model: 'BAAI/bge-reranker-v2-m3',
  },
  {
    key: 'xinference',
    group: '私有化 / 网关',
    label: 'Xinference（本地 / 内网）',
    provider: 'cohere',
    base_url: 'http://127.0.0.1:9997/v1',
    model: 'bge-reranker-v2-m3',
  },
  {
    key: 'tei',
    group: '私有化 / 网关',
    label: 'HuggingFace TEI（原生协议）',
    provider: 'tei',
    base_url: 'http://127.0.0.1:8080',
    model: '',
  },
  {
    key: 'oneapi',
    group: '私有化 / 网关',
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
