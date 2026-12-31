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

import { isEnLocale, tr } from '@newcoze-arch/i18n';

export class AdminApiError extends Error {
  status: number;
  payload: Record<string, unknown>;

  constructor(
    message: string,
    status: number,
    payload: Record<string, unknown> = {},
  ) {
    super(message);
    this.name = 'AdminApiError';
    this.status = status;
    this.payload = payload;
  }
}

export async function adminFetch<T = unknown>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      ...(options.headers || {}),
    },
    ...options,
  });
  const text = await res.text();
  let json: Record<string, unknown> = {};
  try {
    json = text ? (JSON.parse(text) as Record<string, unknown>) : {};
  } catch {
    if (!res.ok) {
      throw new AdminApiError(text || `HTTP ${res.status}`, res.status);
    }
    throw new Error(tr('响应格式异常', 'Invalid response format'));
  }
  const errMsg =
    (typeof json.msg === 'string' && json.msg) ||
    (typeof json.message === 'string' && json.message) ||
    '';
  if (!res.ok) {
    throw new AdminApiError(errMsg || `HTTP ${res.status}`, res.status, json);
  }
  if (typeof json.code === 'number' && json.code !== 0) {
    throw new AdminApiError(
      errMsg || tr(`请求失败 (${json.code})`, `Request failed (${json.code})`),
      res.status,
      json,
    );
  }
  return (json.data !== undefined ? json.data : json) as T;
}

export interface AdminUserSpace {
  space_id: string;
  name: string;
  role_type: number;
}

export interface AdminUser {
  user_id: string;
  name: string;
  unique_name: string;
  email: string;
  description: string;
  avatar_url: string;
  locale: string;
  is_admin: boolean;
  status: number;
  created_at: number;
  updated_at: number;
  spaces: AdminUserSpace[];
}

export interface AdminSpace {
  id: string;
  name: string;
  description: string;
  icon_url: string;
  member_count: number;
  created_by: string;
  created_at: number;
  updated_at: number;
}

export interface AdminSpaceMember {
  user_id: string;
  name: string;
  email: string;
  avatar_url: string;
  status: number;
  role_type: number;
}

export interface AdminApiKey {
  id: string;
  space_id: string;
  all_spaces: boolean;
  space_ids: string[];
  name: string;
  key_prefix: string;
  api_key?: string;
  status: number; // 1=active, 0=disabled, 2=revoked
  expired?: boolean;
  display_status?: string;
  expired_at_ms: number;
  expired_at?: number;
  last_used_at_ms: number;
  created_by: string;
  created_at_ms: number;
  updated_at_ms: number;
}

export interface StorageConfig {
  type: 'localfs' | 's3';
  upload_http_scheme: string;
  localfs_root: string;
  localfs_url_base: string;
  has_localfs_secret?: boolean;
  localfs_url_secret?: string;
  s3_endpoint: string;
  s3_region: string;
  s3_bucket: string;
  s3_access_key: string;
  has_s3_secret?: boolean;
  s3_secret_key?: string;
  s3_force_path_style: boolean;
  s3_skip_bucket_check: boolean;
}

export interface SystemSettings {
  server_host: string;
  docs_url: string;
  default_locale: string;
}

export interface SecuritySettings {
  session_ttl_days: number;
  cors_allow_origins: string;
  cookie_samesite: 'lax' | 'strict' | 'none';
  cookie_secure: 'auto' | 'true' | 'false';
  ssrf_allow_private_network: boolean;
  ssrf_allow_hosts: string;
  ssrf_allow_cidrs: string;
  ext_db_allow_private_network: boolean;
  ext_db_allow_hosts: string;
  ext_db_allow_cidrs: string;
}

export interface RerankConfig {
  enabled: boolean;
  provider: string;
  base_url: string;
  model: string;
  has_api_key?: boolean;
  api_key_masked?: string;
  api_key?: string;
  clear_api_key?: boolean;
  timeout_seconds?: number;
  skip_tls_verify?: boolean;
}

export interface RerankTestResp {
  ok: boolean;
  latency_ms: number;
  top_score?: number;
  top_match?: boolean;
  count?: number;
  error?: string;
}

export interface EmbeddingProfileConfig {
  base_url: string;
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
}

export interface EmbeddingProfileRefSummary {
  knowledge_count: number;
  active_release_count: number;
  building_release_count: number;
  revoked_release_count: number;
}

export interface EmbeddingProfileRecord {
  profile_id: string;
  name: string;
  provider: string;
  model: string;
  dim: number;
  config: EmbeddingProfileConfig;
  api_key_masked: string;
  has_api_key: boolean;
  is_default: boolean;
  created_at: number;
  updated_at: number;
  knowledge_count: number;
  active_release_count: number;
  building_release_count: number;
  revoked_release_count: number;
}

export interface EmbeddingProfileTestResp {
  ok: boolean;
  actual_dim: number;
  latency_ms: number;
  error?: string;
}

export interface EmbeddingProfileRefRelease {
  release_id: string;
  version: string;
  status: number;
  is_latest: boolean;
  in_use_count: number;
}

export interface EmbeddingProfileRefKnowledge {
  space_id: string;
  space_name: string;
  knowledge_id: string;
  knowledge_name: string;
  draft_bound: boolean;
  releases: EmbeddingProfileRefRelease[];
  workflow_dep_count: number;
}

export interface EmbeddingProfileReferencesResp {
  summary: EmbeddingProfileRefSummary;
  items: EmbeddingProfileRefKnowledge[];
}

export const formatTimestamp = (ts?: number, isMs = true) => {
  if (!ts) {
    return '-';
  }
  const d = new Date(isMs ? ts : ts * 1000);
  if (Number.isNaN(d.getTime())) {
    return '-';
  }
  return d.toLocaleString(isEnLocale() ? 'en-US' : 'zh-CN', { hour12: false });
};
