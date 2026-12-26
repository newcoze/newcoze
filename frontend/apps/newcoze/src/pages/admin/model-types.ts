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

export const MODEL_CLASS_OPTIONS = [
  { label: 'OpenAI 兼容 (OpenAI / vLLM / OneAPI)', value: 1 },
  { label: '豆包 / 火山方舟 (ARK)', value: 2 },
  { label: 'Claude', value: 3 },
  { label: 'Gemini', value: 11 },
  { label: 'DeepSeek', value: 19 },
  { label: 'Qwen', value: 15 },
  { label: 'Ollama / Llama', value: 20 },
];
