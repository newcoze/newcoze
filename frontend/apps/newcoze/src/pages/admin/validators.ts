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

import type { EditingEmbeddingState } from './embedding-types';

export const ADMIN_EMAIL_REGEXP =
  /^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}$/;

export const isValidEmail = (raw: string): boolean =>
  ADMIN_EMAIL_REGEXP.test(raw.trim());

export const isValidHttpUrl = (raw: string): boolean => {
  const s = raw.trim();
  if (!s) {
    return false;
  }
  try {
    const u = new URL(s);
    return (u.protocol === 'http:' || u.protocol === 'https:') && Boolean(u.host);
  } catch {
    return false;
  }
};

export const splitListEntries = (raw: string): string[] =>
  raw
    .replace(/\r\n/g, ',')
    .replace(/\n/g, ',')
    .replace(/;/g, ',')
    .split(',')
    .map(s => s.trim())
    .filter(Boolean);

export const isValidCorsOrigin = (entry: string): boolean => {
  const s = entry.trim();
  if (s === '*') {
    return true;
  }
  try {
    const u = new URL(s);
    return (
      (u.protocol === 'http:' || u.protocol === 'https:') &&
      Boolean(u.host) &&
      !u.search &&
      !u.hash
    );
  } catch {
    return false;
  }
};

const isValidIPv4 = (ip: string): boolean => {
  const parts = ip.split('.');
  if (parts.length !== 4) {
    return false;
  }
  return parts.every(p => {
    if (!/^\d{1,3}$/.test(p)) {
      return false;
    }
    const n = Number(p);
    return n >= 0 && n <= 255;
  });
};

const isValidIPv6 = (ip: string): boolean => {
  if (!ip.includes(':')) {
    return false;
  }
  // Reject invalid characters and triple colons
  if (!/^[0-9a-fA-F:.]+$/.test(ip) || ip.includes(':::')) {
    return false;
  }
  const doubleColonParts = ip.split('::');
  if (doubleColonParts.length > 2) {
    return false;
  }
  const segments = ip.split(':').filter(Boolean);
  return segments.length >= 1 && segments.length <= 8;
};

export const isValidIPOrCIDR = (entry: string): boolean => {
  const s = entry.trim();
  if (!s) {
    return false;
  }
  const slashIdx = s.indexOf('/');
  if (slashIdx === -1) {
    return isValidIPv4(s) || isValidIPv6(s);
  }
  const ip = s.slice(0, slashIdx);
  const prefixStr = s.slice(slashIdx + 1);
  if (!/^\d{1,3}$/.test(prefixStr)) {
    return false;
  }
  const prefix = Number(prefixStr);
  if (isValidIPv4(ip)) {
    return prefix >= 0 && prefix <= 32;
  }
  if (isValidIPv6(ip)) {
    return prefix >= 0 && prefix <= 128;
  }
  return false;
};

export const validateEmbeddingForm = (
  editing: EditingEmbeddingState,
): string | null => {
  if (editing.name.trim().length > 128) {
    return tr(
      '配置名称不能超过 128 个字符',
      'Profile name cannot exceed 128 characters',
    );
  }
  if (editing.provider !== 'http' && !editing.model.trim()) {
    return tr(
      '请填写模型标识 (Model)',
      'Please enter the model identifier',
    );
  }
  const baseUrl = editing.base_url.trim();
  if (baseUrl && !isValidHttpUrl(baseUrl)) {
    return tr(
      '接口地址 (Base URL) 格式不正确，需以 http:// 或 https:// 开头',
      'Base URL must be a valid http:// or https:// URL',
    );
  }
  if (editing.provider === 'http' && !baseUrl) {
    return tr(
      '请填写自定义 HTTP 接口地址 (Base URL)',
      'Please enter the HTTP endpoint URL',
    );
  }
  if (editing.provider === 'openai' && editing.by_azure) {
    if (!baseUrl) {
      return tr(
        'Azure OpenAI 模式必须填写接口地址 (Base URL)',
        'Base URL is required for Azure OpenAI',
      );
    }
    if (!editing.api_version.trim()) {
      return tr(
        'Azure OpenAI 模式必须填写 API Version',
        'API Version is required for Azure OpenAI',
      );
    }
  }
  if (editing.provider === 'gemini' && editing.gemini_backend === 2) {
    if (!editing.gemini_project.trim() || !editing.gemini_location.trim()) {
      return tr(
        'Vertex AI 模式必须填写 Project 与 Location',
        'Project and Location are required for Vertex AI',
      );
    }
  }
  const hasStoredKey =
    Boolean(editing.profile_id) &&
    editing.has_api_key &&
    !editing.clear_api_key;
  const hasKey = Boolean(editing.api_key.trim()) || hasStoredKey;
  if (
    !hasKey &&
    (editing.provider === 'cohere' ||
      editing.provider === 'gemini' ||
      editing.provider === 'ark')
  ) {
    return tr('请填写 API Key', 'API Key is required for this provider');
  }
  if (!hasKey && editing.provider === 'openai') {
    let isOfficialOpenAI = !baseUrl;
    if (baseUrl) {
      try {
        isOfficialOpenAI =
          new URL(baseUrl).hostname.toLowerCase() === 'api.openai.com';
      } catch {
        isOfficialOpenAI = false;
      }
    }
    if (isOfficialOpenAI) {
      return tr(
        '访问 OpenAI 官方接口必须填写 API Key',
        'API Key is required for official OpenAI endpoints',
      );
    }
  }
  if (
    editing.dim !== null &&
    editing.dim !== undefined &&
    (editing.dim < 1 || editing.dim > 4000)
  ) {
    return tr(
      '向量维度需在 1 ~ 4000 之间',
      'Vector dimension must be between 1 and 4000',
    );
  }
  return null;
};
