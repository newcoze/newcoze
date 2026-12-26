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

export interface ModelConnectionInfo {
  base_conn_info?: {
    base_url?: string;
    model?: string;
    api_key?: string;
    thinking_type?: number;
  };
  openai?: {
    by_azure?: boolean;
    api_version?: string;
  };
  gemini?: {
    backend?: number;
    project?: string;
    location?: string;
  };
}

export interface ModelRecord {
  id: string;
  model_class: number;
  name: string;
  display_name?: string;
  max_tokens?: number;
  enable_base64_url?: boolean;
  skip_tls_verify?: boolean;
  connection?: ModelConnectionInfo;
}

export interface RawProviderModel {
  id: string | number;
  model_class?: number;
  name?: string;
  model_name?: string;
  display_info?: { name?: string };
  max_tokens?: number;
  enable_base64_url?: boolean;
  skip_tls_verify?: boolean;
  connection?: ModelConnectionInfo;
}

export interface ProviderModelGroupResp {
  provider?: {
    model_class?: number;
    name?: { zh_cn?: string; en_us?: string };
  };
  model_list?: RawProviderModel[];
}

export interface ModelGroupModelItem {
  id: string;
  name: string;
  provider_name: string;
  model: string;
  deleted: boolean;
}

export interface ModelGroupRecord {
  id: string;
  name: string;
  description: string;
  model_ids: string[];
  models: ModelGroupModelItem[];
  created_at: number;
  updated_at: number;
}

export interface EditingModelState {
  id?: string;
  model_class: number;
  model_name: string;
  base_url: string;
  model: string;
  api_key: string;
  thinking_type: number;
  by_azure: boolean;
  api_version: string;
  gemini_backend: number;
  gemini_project: string;
  gemini_location: string;
  max_tokens: number;
  enable_base64_url: boolean;
  skip_tls_verify: boolean;
}

export interface EditingGroupState {
  id?: string;
  name: string;
  description: string;
  model_ids: string[];
}

export const MODEL_CLASS_OPENAI = 1;
export const MODEL_CLASS_CLAUDE = 3;
export const MODEL_CLASS_GEMINI = 11;

export const MODEL_CLASS_OPTIONS = [
  { label: 'OpenAI 兼容协议', value: MODEL_CLASS_OPENAI },
  { label: 'Anthropic (Claude) 协议', value: MODEL_CLASS_CLAUDE },
  { label: 'Google Gemini 协议', value: MODEL_CLASS_GEMINI },
];

export const THINKING_TYPE_OPTIONS = [
  { label: '默认（由模型决定）', value: 0 },
  { label: '开启思考', value: 1 },
  { label: '关闭思考', value: 2 },
  { label: '自适应思考', value: 3 },
];

export const GEMINI_BACKEND_API = 1;
export const GEMINI_BACKEND_VERTEX_AI = 2;

export const GEMINI_BACKEND_OPTIONS = [
  { label: 'Google AI Studio (Gemini API)', value: GEMINI_BACKEND_API },
  { label: 'Google Cloud Vertex AI', value: GEMINI_BACKEND_VERTEX_AI },
];

export const MODEL_PROTOCOL_HINTS: Record<
  number,
  { baseUrl: string; modelId: string }
> = {
  [MODEL_CLASS_OPENAI]: {
    baseUrl: 'https://api.openai.com/v1',
    modelId: 'gpt-4o-mini',
  },
  [MODEL_CLASS_CLAUDE]: {
    baseUrl: 'https://api.anthropic.com',
    modelId: 'claude-sonnet-4-5',
  },
  [MODEL_CLASS_GEMINI]: {
    baseUrl: 'https://generativelanguage.googleapis.com',
    modelId: 'gemini-2.5-pro',
  },
};
