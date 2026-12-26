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
      throw new Error(text || `HTTP ${res.status}`);
    }
    throw new Error('响应格式异常');
  }
  const errMsg =
    (typeof json.msg === 'string' && json.msg) ||
    (typeof json.message === 'string' && json.message) ||
    '';
  if (!res.ok) {
    throw new Error(errMsg || `HTTP ${res.status}`);
  }
  if (typeof json.code === 'number' && json.code !== 0) {
    throw new Error(errMsg || `请求失败 (${json.code})`);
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
  name: string;
  key_prefix: string;
  api_key?: string;
  status: number; // 1=active, 0=disabled, 2=revoked
  expired_at_ms: number;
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
  base_url: string;
  model: string;
  has_api_key?: boolean;
  api_key_masked?: string;
  api_key?: string;
  clear_api_key?: boolean;
}

export const formatTimestamp = (ts?: number, isMs = true) => {
  if (!ts) {
    return '-';
  }
  const d = new Date(isMs ? ts : ts * 1000);
  if (Number.isNaN(d.getTime())) {
    return '-';
  }
  return d.toLocaleString('zh-CN', { hour12: false });
};
