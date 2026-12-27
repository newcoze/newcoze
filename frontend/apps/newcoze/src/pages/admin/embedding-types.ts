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

import type { EmbeddingProfileConfig, EmbeddingProfileRecord } from './api';

export const DEFAULT_DIM = 1024;
export const DEFAULT_BATCH_SIZE = 100;
export const GEMINI_VERTEX_BACKEND = 2;

export type EmbeddingProvider =
  'openai' | 'ollama' | 'cohere' | 'gemini' | 'ark' | 'http';

export interface EmbeddingProviderMeta {
  value: EmbeddingProvider;
  label: string;
  shortLabel: string;
  description: string;
  baseUrlPlaceholder: string;
  modelPlaceholder: string;
  tagColor: 'blue' | 'cyan' | 'purple' | 'green' | 'orange' | 'grey';
}

/**
 * 6 种标准接口协议，按通用性从高到低排序。
 */
export const EMBEDDING_PROVIDERS: EmbeddingProviderMeta[] = [
  {
    value: 'openai',
    label:
      'OpenAI 兼容协议（最通用，覆盖 OpenAI / 百炼 / 千帆 / 智谱 / 硅基流动 / vLLM / TEI）',
    shortLabel: 'OpenAI 兼容',
    description:
      '支持 OpenAI、Azure OpenAI、阿里云百炼、硅基流动、百度千帆、智谱、Jina、Voyage、OneAPI、vLLM、TEI、Xinference 等',
    baseUrlPlaceholder: 'https://api.openai.com/v1',
    modelPlaceholder: 'text-embedding-3-small',
    tagColor: 'blue',
  },
  {
    value: 'ollama',
    label: 'Ollama 协议（本地 / 私有化部署）',
    shortLabel: 'Ollama',
    description: '本地或内网 Ollama 原生向量接口，无需 API Key',
    baseUrlPlaceholder: 'http://localhost:11434',
    modelPlaceholder: 'bge-m3',
    tagColor: 'cyan',
  },
  {
    value: 'cohere',
    label: 'Cohere 协议（Cohere / Azure AI Foundry）',
    shortLabel: 'Cohere',
    description:
      '支持 Cohere v2/v1 /embed 接口，自动区分入库文档与检索查询用途',
    baseUrlPlaceholder: 'https://api.cohere.com/v2',
    modelPlaceholder: 'embed-multilingual-v3.0',
    tagColor: 'purple',
  },
  {
    value: 'gemini',
    label: 'Google Gemini 协议（AI Studio / Vertex AI）',
    shortLabel: 'Google Gemini',
    description: '支持 Google AI Studio 与 Vertex AI 原生向量接口',
    baseUrlPlaceholder: 'https://generativelanguage.googleapis.com（可选）',
    modelPlaceholder: 'gemini-embedding-001',
    tagColor: 'green',
  },
  {
    value: 'ark',
    label: '火山方舟 ARK 协议（支持多模态与截断降维）',
    shortLabel: '火山方舟 ARK',
    description:
      '火山方舟原生接口，支持文本/多模态向量与截断 L2 归一化（纯文本亦可用 OpenAI 兼容）',
    baseUrlPlaceholder: 'https://ark.cn-beijing.volces.com/api/v3',
    modelPlaceholder: 'ep-xxxxxxxx',
    tagColor: 'orange',
  },
  {
    value: 'http',
    label: '自定义 HTTP 协议（企业自研微服务兜底）',
    shortLabel: '自定义 HTTP',
    description: '对接自研 HTTP 向量服务（POST {base_url}/embedding）',
    baseUrlPlaceholder: 'http://127.0.0.1:8080',
    modelPlaceholder: '可选，用于管理识别',
    tagColor: 'grey',
  },
];

export const EMBEDDING_PROVIDER_MAP: Record<string, EmbeddingProviderMeta> =
  Object.fromEntries(EMBEDDING_PROVIDERS.map(p => [p.value, p]));

export interface EmbeddingPreset {
  key: string;
  group: '通用 / 国际' | '国内主流云' | '私有化 / 网关';
  label: string;
  provider: EmbeddingProvider;
  base_url: string;
  model: string;
  dim?: number;
  send_dimensions: boolean;
  by_azure?: boolean;
  api_version?: string;
  api_type?: string;
  backend?: number;
}

export const EMBEDDING_PRESETS: EmbeddingPreset[] = [
  // 通用 / 国际
  {
    key: 'openai',
    group: '通用 / 国际',
    label: 'OpenAI',
    provider: 'openai',
    base_url: 'https://api.openai.com/v1',
    model: 'text-embedding-3-small',
    dim: 1536,
    send_dimensions: true,
  },
  {
    key: 'azure-openai',
    group: '通用 / 国际',
    label: 'Azure OpenAI',
    provider: 'openai',
    base_url: 'https://YOUR-RESOURCE.openai.azure.com',
    model: 'text-embedding-3-large',
    dim: 1536,
    send_dimensions: true,
    by_azure: true,
    api_version: '2024-10-21',
  },
  {
    key: 'jina',
    group: '通用 / 国际',
    label: 'Jina AI',
    provider: 'openai',
    base_url: 'https://api.jina.ai/v1',
    model: 'jina-embeddings-v3',
    dim: 1024,
    send_dimensions: true,
  },
  {
    key: 'voyage',
    group: '通用 / 国际',
    label: 'Voyage AI',
    provider: 'openai',
    base_url: 'https://api.voyageai.com/v1',
    model: 'voyage-3-large',
    dim: 1024,
    send_dimensions: false,
  },
  {
    key: 'cohere',
    group: '通用 / 国际',
    label: 'Cohere',
    provider: 'cohere',
    base_url: 'https://api.cohere.com/v2',
    model: 'embed-multilingual-v3.0',
    dim: 1024,
    send_dimensions: false,
  },
  {
    key: 'gemini',
    group: '通用 / 国际',
    label: 'Google Gemini (AI Studio)',
    provider: 'gemini',
    base_url: '',
    model: 'gemini-embedding-001',
    dim: 1024,
    send_dimensions: true,
    backend: 1,
  },
  // 国内主流云
  {
    key: 'dashscope',
    group: '国内主流云',
    label: '阿里云百炼 (DashScope)',
    provider: 'openai',
    base_url: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    model: 'text-embedding-v4',
    dim: 1024,
    send_dimensions: true,
  },
  {
    key: 'siliconflow',
    group: '国内主流云',
    label: '硅基流动 (SiliconFlow)',
    provider: 'openai',
    base_url: 'https://api.siliconflow.cn/v1',
    model: 'BAAI/bge-m3',
    dim: 1024,
    send_dimensions: false,
  },
  {
    key: 'qianfan',
    group: '国内主流云',
    label: '百度千帆 v2',
    provider: 'openai',
    base_url: 'https://qianfan.baidubce.com/v2',
    model: 'qwen3-embedding-8b',
    dim: 1024,
    send_dimensions: false,
  },
  {
    key: 'zhipu',
    group: '国内主流云',
    label: '智谱 BigModel',
    provider: 'openai',
    base_url: 'https://open.bigmodel.cn/api/paas/v4',
    model: 'embedding-3',
    dim: 1024,
    send_dimensions: true,
  },
  {
    key: 'ark',
    group: '国内主流云',
    label: '火山方舟 (ARK)',
    provider: 'ark',
    base_url: 'https://ark.cn-beijing.volces.com/api/v3',
    model: '',
    dim: 1024,
    send_dimensions: false,
    api_type: 'text_api',
  },
  // 私有化 / 网关
  {
    key: 'ollama',
    group: '私有化 / 网关',
    label: 'Ollama（本地 / 内网）',
    provider: 'ollama',
    base_url: 'http://localhost:11434',
    model: 'bge-m3',
    dim: 1024,
    send_dimensions: false,
  },
  {
    key: 'vllm-tei',
    group: '私有化 / 网关',
    label: 'vLLM / TEI / Xinference',
    provider: 'openai',
    base_url: 'http://127.0.0.1:8000/v1',
    model: 'BAAI/bge-m3',
    dim: 1024,
    send_dimensions: false,
  },
  {
    key: 'oneapi',
    group: '私有化 / 网关',
    label: 'OneAPI / NewAPI / LiteLLM',
    provider: 'openai',
    base_url: 'http://127.0.0.1:3000/v1',
    model: 'text-embedding-3-small',
    dim: 1536,
    send_dimensions: false,
  },
  {
    key: 'http',
    group: '私有化 / 网关',
    label: '自定义 HTTP 服务',
    provider: 'http',
    base_url: 'http://127.0.0.1:8080',
    model: '',
    dim: 1024,
    send_dimensions: false,
  },
];

export const COHERE_INPUT_TYPE_OPTIONS = [
  {
    label: '自动区分（入库用 search_document，检索用 search_query）',
    value: '',
  },
  { label: '固定 search_document', value: 'search_document' },
  { label: '固定 search_query', value: 'search_query' },
  { label: '固定 classification', value: 'classification' },
  { label: '固定 clustering', value: 'clustering' },
];

export const ARK_API_TYPE_OPTIONS = [
  { label: '文本向量 (text_api)', value: 'text_api' },
  { label: '多模态向量 (multimodal)', value: 'multimodal' },
];

export const GEMINI_EMBEDDING_BACKEND_OPTIONS = [
  { label: 'Google AI Studio (Gemini API)', value: 1 },
  { label: 'Google Cloud Vertex AI', value: 2 },
];

export interface EditingEmbeddingState {
  profile_id?: string;
  name: string;
  provider: EmbeddingProvider;
  model: string;
  dim: number | null; // null/0 = auto-detect on create
  base_url: string;
  api_key: string;
  api_key_masked: string;
  has_api_key: boolean;
  max_batch_size: number;
  send_dimensions: boolean;
  skip_tls_verify: boolean;
  by_azure: boolean;
  api_version: string;
  input_type: string;
  backend: number;
  project: string;
  location: string;
  api_type: string;
  is_default: boolean;
  // Original record snapshot when editing (for breaking-change detection & reference hints)
  original?: EmbeddingProfileRecord;
}

export const createDefaultNewEmbeddingState = (
  isFirstProfile: boolean,
): EditingEmbeddingState => ({
  name: '',
  provider: 'openai',
  model: '',
  dim: null,
  base_url: '',
  api_key: '',
  api_key_masked: '',
  has_api_key: false,
  max_batch_size: 100,
  send_dimensions: false,
  skip_tls_verify: false,
  by_azure: false,
  api_version: '',
  input_type: '',
  backend: 1,
  project: '',
  location: '',
  api_type: 'text_api',
  is_default: isFirstProfile,
});

export const toEditingEmbeddingState = (
  r: EmbeddingProfileRecord,
): EditingEmbeddingState => {
  const cfg: Partial<EmbeddingProfileConfig> = r.config || {};
  return {
    profile_id: r.profile_id,
    name: r.name || '',
    provider: (r.provider as EmbeddingProvider) || 'openai',
    model: r.model || '',
    dim: r.dim || DEFAULT_DIM,
    base_url: cfg.base_url || '',
    api_key: '',
    api_key_masked: r.api_key_masked || '',
    has_api_key: Boolean(r.has_api_key),
    max_batch_size: cfg.max_batch_size || DEFAULT_BATCH_SIZE,
    send_dimensions: Boolean(cfg.send_dimensions),
    skip_tls_verify: Boolean(cfg.skip_tls_verify),
    by_azure: Boolean(cfg.by_azure),
    api_version: cfg.api_version || '',
    input_type: cfg.input_type || '',
    backend: cfg.backend || 1,
    project: cfg.project || '',
    location: cfg.location || '',
    api_type: cfg.api_type || 'text_api',
    is_default: Boolean(r.is_default),
    original: r,
  };
};

export const applyPresetToEditingState = (
  prev: EditingEmbeddingState,
  preset: EmbeddingPreset,
): EditingEmbeddingState => ({
  ...prev,
  name: prev.name || preset.label,
  provider: preset.provider,
  base_url: preset.base_url,
  model: preset.model,
  dim: preset.dim ?? null,
  send_dimensions: preset.send_dimensions,
  by_azure: Boolean(preset.by_azure),
  api_version: preset.api_version || '',
  api_type: preset.api_type || 'text_api',
  backend: preset.backend || 1,
  input_type: '',
  project: '',
  location: '',
});

export const buildConfigFromEditing = (
  e: EditingEmbeddingState,
): EmbeddingProfileConfig => ({
  base_url: e.base_url.trim(),
  max_batch_size: e.max_batch_size || DEFAULT_BATCH_SIZE,
  send_dimensions: Boolean(e.send_dimensions),
  skip_tls_verify: Boolean(e.skip_tls_verify),
  by_azure: Boolean(e.by_azure),
  api_version: e.api_version.trim(),
  input_type: e.input_type.trim(),
  backend: e.backend || 1,
  project: e.project.trim(),
  location: e.location.trim(),
  api_type: e.api_type || 'text_api',
});

export const getTotalRefCount = (r?: EmbeddingProfileRecord | null): number => {
  if (!r) {
    return 0;
  }
  return (
    (r.knowledge_count || 0) +
    (r.active_release_count || 0) +
    (r.building_release_count || 0) +
    (r.revoked_release_count || 0)
  );
};

export const isBreakingVectorSpaceEdit = (
  editing: EditingEmbeddingState,
): boolean => {
  const orig = editing.original;
  if (!orig) {
    return false;
  }
  const oc: Partial<EmbeddingProfileConfig> = orig.config || {};
  const nc = buildConfigFromEditing(editing);
  const effectiveDim = editing.dim || orig.dim;
  const baseDiff =
    orig.provider.toLowerCase() !== editing.provider.toLowerCase() ||
    (orig.model || '').trim() !== editing.model.trim() ||
    orig.dim !== effectiveDim ||
    (oc.base_url || '').trim() !== nc.base_url;
  if (baseDiff) {
    return true;
  }
  return (
    Boolean(oc.send_dimensions) !== nc.send_dimensions ||
    Boolean(oc.by_azure) !== nc.by_azure ||
    (oc.api_version || '').trim() !== nc.api_version ||
    (oc.input_type || '').trim() !== nc.input_type ||
    (oc.backend || 1) !== nc.backend ||
    (oc.project || '').trim() !== nc.project ||
    (oc.location || '').trim() !== nc.location ||
    (oc.api_type || 'text_api') !== nc.api_type
  );
};

export const getProfileDisplayName = (r: EmbeddingProfileRecord): string =>
  r.name?.trim() || r.model?.trim() || r.provider;
