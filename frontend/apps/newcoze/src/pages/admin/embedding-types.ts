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
export const getEmbeddingProviders = (): EmbeddingProviderMeta[] => [
  {
    value: 'openai',
    label: tr(
      'OpenAI 兼容格式（覆盖 OpenAI / 百炼 / 千帆 / 智谱 / 硅基流动 / vLLM / TEI）',
      'OpenAI-Compatible (OpenAI / Bailian / Qianfan / Zhipu / SiliconFlow / vLLM / TEI)',
    ),
    shortLabel: tr('OpenAI 兼容', 'OpenAI-Compat'),
    description: tr(
      '兼容 OpenAI、Azure OpenAI、阿里云百炼、硅基流动、百度千帆、智谱、Jina、Voyage、OneAPI、vLLM、TEI、Xinference 等服务',
      'Works with OpenAI, Azure OpenAI, Alibaba Bailian, SiliconFlow, Qianfan, Zhipu, Jina, Voyage, LiteLLM/OneAPI, vLLM, TEI, and Xinference',
    ),
    baseUrlPlaceholder: 'https://api.openai.com/v1',
    modelPlaceholder: 'text-embedding-3-small',
    tagColor: 'blue',
  },
  {
    value: 'ollama',
    label: tr(
      'Ollama 格式（本地 / 内网私有部署）',
      'Ollama (Local / Self-Hosted)',
    ),
    shortLabel: 'Ollama',
    description: tr(
      '对接本地或内网部署的 Ollama 向量服务，无需配置 API Key',
      'Connects to local or intranet Ollama embedding endpoints without requiring an API key',
    ),
    baseUrlPlaceholder: 'http://localhost:11434',
    modelPlaceholder: 'bge-m3',
    tagColor: 'cyan',
  },
  {
    value: 'cohere',
    label: tr(
      'Cohere 格式（Cohere / Azure AI Foundry）',
      'Cohere (Cohere / Azure AI Foundry)',
    ),
    shortLabel: 'Cohere',
    description: tr(
      '对接 Cohere /embed 接口，自动区分文档入库与用户查询场景以优化匹配效果',
      'Connects to Cohere /embed endpoints and automatically distinguishes document indexing from search queries',
    ),
    baseUrlPlaceholder: 'https://api.cohere.com/v2',
    modelPlaceholder: 'embed-multilingual-v3.0',
    tagColor: 'purple',
  },
  {
    value: 'gemini',
    label: tr(
      'Google Gemini 格式（AI Studio / Vertex AI）',
      'Google Gemini (AI Studio / Vertex AI)',
    ),
    shortLabel: 'Google Gemini',
    description: tr(
      '支持 Google AI Studio 与 Google Cloud Vertex AI 原生向量服务',
      'Supports Google AI Studio and Google Cloud Vertex AI native embedding endpoints',
    ),
    baseUrlPlaceholder: tr(
      'https://generativelanguage.googleapis.com（可选）',
      'https://generativelanguage.googleapis.com (optional)',
    ),
    modelPlaceholder: 'gemini-embedding-001',
    tagColor: 'green',
  },
  {
    value: 'ark',
    label: tr(
      '火山方舟 ARK 格式（支持图文与按需裁剪维度）',
      'Volcengine ARK (Text / Multimodal & Custom Dimensions)',
    ),
    shortLabel: tr('火山方舟 ARK', 'Volcengine ARK'),
    description: tr(
      '火山方舟原生接口，支持文本与图文向量及按配置维度裁剪标准化（纯文本也可直接使用 OpenAI 兼容格式）',
      'Volcengine ARK native endpoint supporting text/multimodal embeddings and dimension trimming (OpenAI-Compatible also works for text)',
    ),
    baseUrlPlaceholder: 'https://ark.cn-beijing.volces.com/api/v3',
    modelPlaceholder: 'ep-xxxxxxxx',
    tagColor: 'orange',
  },
  {
    value: 'http',
    label: tr(
      '自定义 HTTP 接口（对接自研向量服务）',
      'Custom HTTP Service (In-House Embedding API)',
    ),
    shortLabel: tr('自定义 HTTP', 'Custom HTTP'),
    description: tr(
      '对接团队自研的 HTTP 向量服务（POST {base_url}/embedding）',
      'Connects to an in-house HTTP embedding endpoint (POST {base_url}/embedding)',
    ),
    baseUrlPlaceholder: 'http://127.0.0.1:8080',
    modelPlaceholder: tr('可选，用于控制台标识', 'Optional identifier'),
    tagColor: 'grey',
  },
];

export const getEmbeddingProviderMap = (): Record<
  string,
  EmbeddingProviderMeta
> => Object.fromEntries(getEmbeddingProviders().map(p => [p.value, p]));

export type EmbeddingPresetGroupKey = 'global' | 'cn' | 'private';

export const getEmbeddingPresetGroups = (): Array<{
  key: EmbeddingPresetGroupKey;
  label: string;
}> => [
  { key: 'global', label: tr('通用 / 国际云', 'Global Cloud') },
  { key: 'cn', label: tr('国内主流云', 'China Cloud Providers') },
  { key: 'private', label: tr('私有化 / 统一网关', 'Self-Hosted & Gateways') },
];

export interface EmbeddingPreset {
  key: string;
  groupKey: EmbeddingPresetGroupKey;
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

export const getEmbeddingPresets = (): EmbeddingPreset[] => [
  {
    key: 'openai',
    groupKey: 'global',
    label: 'OpenAI',
    provider: 'openai',
    base_url: 'https://api.openai.com/v1',
    model: 'text-embedding-3-small',
    dim: 1536,
    send_dimensions: true,
  },
  {
    key: 'azure-openai',
    groupKey: 'global',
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
    groupKey: 'global',
    label: 'Jina AI',
    provider: 'openai',
    base_url: 'https://api.jina.ai/v1',
    model: 'jina-embeddings-v3',
    dim: 1024,
    send_dimensions: true,
  },
  {
    key: 'voyage',
    groupKey: 'global',
    label: 'Voyage AI',
    provider: 'openai',
    base_url: 'https://api.voyageai.com/v1',
    model: 'voyage-3-large',
    dim: 1024,
    send_dimensions: false,
  },
  {
    key: 'cohere',
    groupKey: 'global',
    label: 'Cohere',
    provider: 'cohere',
    base_url: 'https://api.cohere.com/v2',
    model: 'embed-multilingual-v3.0',
    dim: 1024,
    send_dimensions: false,
  },
  {
    key: 'gemini',
    groupKey: 'global',
    label: 'Google Gemini (AI Studio)',
    provider: 'gemini',
    base_url: '',
    model: 'gemini-embedding-001',
    dim: 1024,
    send_dimensions: true,
    backend: 1,
  },
  {
    key: 'dashscope',
    groupKey: 'cn',
    label: tr('阿里云百炼 (DashScope)', 'Alibaba Cloud Bailian (DashScope)'),
    provider: 'openai',
    base_url: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    model: 'text-embedding-v4',
    dim: 1024,
    send_dimensions: true,
  },
  {
    key: 'siliconflow',
    groupKey: 'cn',
    label: tr('硅基流动 (SiliconFlow)', 'SiliconFlow'),
    provider: 'openai',
    base_url: 'https://api.siliconflow.cn/v1',
    model: 'BAAI/bge-m3',
    dim: 1024,
    send_dimensions: false,
  },
  {
    key: 'qianfan',
    groupKey: 'cn',
    label: tr('百度千帆 v2', 'Baidu Qianfan v2'),
    provider: 'openai',
    base_url: 'https://qianfan.baidubce.com/v2',
    model: 'qwen3-embedding-8b',
    dim: 1024,
    send_dimensions: false,
  },
  {
    key: 'zhipu',
    groupKey: 'cn',
    label: tr('智谱 BigModel', 'Zhipu BigModel'),
    provider: 'openai',
    base_url: 'https://open.bigmodel.cn/api/paas/v4',
    model: 'embedding-3',
    dim: 1024,
    send_dimensions: true,
  },
  {
    key: 'ark',
    groupKey: 'cn',
    label: tr('火山方舟 (ARK)', 'Volcengine ARK'),
    provider: 'ark',
    base_url: 'https://ark.cn-beijing.volces.com/api/v3',
    model: '',
    dim: 1024,
    send_dimensions: false,
    api_type: 'text_api',
  },
  {
    key: 'ollama',
    groupKey: 'private',
    label: tr('Ollama（本地 / 内网）', 'Ollama (Local / Intranet)'),
    provider: 'ollama',
    base_url: 'http://localhost:11434',
    model: 'bge-m3',
    dim: 1024,
    send_dimensions: false,
  },
  {
    key: 'vllm-tei',
    groupKey: 'private',
    label: 'vLLM / TEI / Xinference',
    provider: 'openai',
    base_url: 'http://127.0.0.1:8000/v1',
    model: 'BAAI/bge-m3',
    dim: 1024,
    send_dimensions: false,
  },
  {
    key: 'oneapi',
    groupKey: 'private',
    label: 'OneAPI / NewAPI / LiteLLM',
    provider: 'openai',
    base_url: 'http://127.0.0.1:3000/v1',
    model: 'text-embedding-3-small',
    dim: 1536,
    send_dimensions: false,
  },
  {
    key: 'http',
    groupKey: 'private',
    label: tr('自定义 HTTP 服务', 'Custom HTTP Service'),
    provider: 'http',
    base_url: 'http://127.0.0.1:8080',
    model: '',
    dim: 1024,
    send_dimensions: false,
  },
];

export const getCohereInputTypeOptions = () => [
  {
    label: tr(
      '自动按场景区分（文档入库用 search_document，检索提问用 search_query）',
      'Auto by scenario (search_document for indexing, search_query for retrieval)',
    ),
    value: '',
  },
  {
    label: tr('固定为 search_document', 'Fixed: search_document'),
    value: 'search_document',
  },
  {
    label: tr('固定为 search_query', 'Fixed: search_query'),
    value: 'search_query',
  },
  {
    label: tr('固定为 classification', 'Fixed: classification'),
    value: 'classification',
  },
  {
    label: tr('固定为 clustering', 'Fixed: clustering'),
    value: 'clustering',
  },
];

export const getArkApiTypeOptions = () => [
  { label: tr('纯文本向量 (text_api)', 'Text Embedding (text_api)'), value: 'text_api' },
  {
    label: tr('图文多模态向量 (multimodal)', 'Multimodal Embedding (multimodal)'),
    value: 'multimodal',
  },
];

export const getGeminiEmbeddingBackendOptions = () => [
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
