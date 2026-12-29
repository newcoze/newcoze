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

import { type ReferencingWorkflow } from '@newcoze/workspace-base';
import { tr } from '@newcoze-arch/i18n';

export const FILEBOX_IN_USE_CODE = 109200003;

export class FileBoxInUseError extends Error {
  referencingWorkflows: ReferencingWorkflow[];
  constructor(msg: string, refs: ReferencingWorkflow[]) {
    super(msg);
    this.name = 'FileBoxInUseError';
    this.referencingWorkflows = refs;
  }
}

export interface FileBoxEntryDTO {
  id: string;
  box_id: string;
  space_id: string;
  path: string;
  content_type: string;
  size_bytes: number;
  sha256: string;
  object_key: string;
  is_text: boolean;
  creator_id: string;
  created_at: number;
  updated_at: number;
}

export interface FileBoxDTO {
  id: string;
  space_id: string;
  slug: string;
  name: string;
  description: string;
  icon_uri: string;
  icon_url: string;
  quota_bytes: number;
  used_bytes: number;
  file_count: number;
  creator_id: string;
  created_at: number;
  updated_at: number;
  entries?: FileBoxEntryDTO[];
  referencing_workflows?: ReferencingWorkflow[];
}

export interface FileBoxFileContentResp {
  entry: FileBoxEntryDTO;
  content?: string;
  content_base64?: string;
  truncated?: boolean;
}

interface ApiEnvelope<T> {
  code: number;
  msg?: string;
  data?: T;
}

async function postJson<T>(url: string, body: unknown): Promise<T> {
  const res = await fetch(url, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const json = (await res.json()) as ApiEnvelope<T>;
  if (json.code === FILEBOX_IN_USE_CODE) {
    const refs =
      (
        json.data as
          { referencing_workflows?: ReferencingWorkflow[] } | undefined
      )?.referencing_workflows ?? [];
    throw new FileBoxInUseError(
      json.msg ||
        tr('文件库仍被工作流引用', 'File library is still referenced by workflows'),
      refs,
    );
  }
  if (!res.ok || json.code !== 0) {
    throw new Error(
      json.msg ||
        tr(`请求失败 (${res.status})`, `Request failed (${res.status})`),
    );
  }
  return json.data as T;
}

async function postForm<T>(url: string, formData: FormData): Promise<T> {
  const res = await fetch(url, {
    method: 'POST',
    credentials: 'include',
    body: formData,
  });
  const json = (await res.json()) as ApiEnvelope<T>;
  if (!res.ok || json.code !== 0) {
    throw new Error(
      json.msg ||
        tr(`上传失败 (${res.status})`, `Upload failed (${res.status})`),
    );
  }
  return json.data as T;
}

export const fileboxApi = {
  list: (params: {
    spaceId: string;
    keyword?: string;
    page?: number;
    pageSize?: number;
  }) =>
    postJson<{ list: FileBoxDTO[]; total: number }>('/api/filebox/list', {
      space_id: params.spaceId,
      keyword: params.keyword ?? '',
      page: params.page ?? 1,
      page_size: params.pageSize ?? 100,
    }),

  create: (payload: {
    space_id: string;
    name: string;
    slug?: string;
    description?: string;
    quota_bytes?: number;
  }) => postJson<{ filebox: FileBoxDTO }>('/api/filebox/create', payload),

  detail: (spaceId: string, boxId: string) =>
    postJson<{ filebox: FileBoxDTO }>('/api/filebox/detail', {
      space_id: spaceId,
      box_id: boxId,
    }),

  update: (payload: {
    space_id: string;
    box_id: string;
    name?: string;
    slug?: string;
    description?: string;
    quota_bytes?: number;
  }) => postJson<{ filebox: FileBoxDTO }>('/api/filebox/update', payload),

  deleteBox: (spaceId: string, boxId: string) =>
    postJson<Record<string, never>>('/api/filebox/delete', {
      space_id: spaceId,
      box_id: boxId,
    }),

  uploadFiles: (params: {
    spaceId: string;
    boxId: string;
    files: File[];
    dir?: string;
    customPaths?: string[];
  }) => {
    const fd = new FormData();
    fd.append('space_id', params.spaceId);
    fd.append('box_id', params.boxId);
    if (params.dir) {
      fd.append('dir', params.dir);
    }
    for (const f of params.files) {
      fd.append('files', f);
    }
    if (params.customPaths) {
      for (const p of params.customPaths) {
        fd.append('paths', p);
      }
    }
    return postForm<{ entries: FileBoxEntryDTO[] }>(
      '/api/filebox/files/upload',
      fd,
    );
  },

  importZip: (params: {
    spaceId: string;
    boxId: string;
    file: File;
    dir?: string;
  }) => {
    const fd = new FormData();
    fd.append('space_id', params.spaceId);
    fd.append('box_id', params.boxId);
    if (params.dir) {
      fd.append('dir', params.dir);
    }
    fd.append('file', params.file);
    return postForm<{ entries: FileBoxEntryDTO[]; count: number }>(
      '/api/filebox/files/import_zip',
      fd,
    );
  },

  upsertText: (params: {
    spaceId: string;
    boxId: string;
    path: string;
    content: string;
  }) =>
    postJson<{ entry: FileBoxEntryDTO }>('/api/filebox/files/upsert_text', {
      space_id: params.spaceId,
      box_id: params.boxId,
      path: params.path,
      content: params.content,
    }),

  getFileContent: (spaceId: string, boxId: string, path: string) =>
    postJson<FileBoxFileContentResp>('/api/filebox/files/content', {
      space_id: spaceId,
      box_id: boxId,
      path,
    }),

  downloadUrl: (spaceId: string, boxId: string, path: string) =>
    `/api/filebox/files/download?space_id=${encodeURIComponent(spaceId)}&box_id=${encodeURIComponent(boxId)}&path=${encodeURIComponent(path)}`,

  renamePath: (params: {
    spaceId: string;
    boxId: string;
    oldPath: string;
    newPath: string;
    isFolder: boolean;
  }) =>
    postJson<Record<string, never>>('/api/filebox/files/rename', {
      space_id: params.spaceId,
      box_id: params.boxId,
      old_path: params.oldPath,
      new_path: params.newPath,
      is_folder: params.isFolder,
    }),

  deletePath: (params: {
    spaceId: string;
    boxId: string;
    path: string;
    isFolder: boolean;
  }) =>
    postJson<Record<string, never>>('/api/filebox/files/delete', {
      space_id: params.spaceId,
      box_id: params.boxId,
      path: params.path,
      is_folder: params.isFolder,
    }),
};

export const formatFileSize = (bytes: number): string => {
  if (!bytes || bytes <= 0) {
    return '0 B';
  }
  if (bytes < 1024) {
    return `${bytes} B`;
  }
  if (bytes < 1024 * 1024) {
    return `${(bytes / 1024).toFixed(1)} KB`;
  }
  if (bytes < 1024 * 1024 * 1024) {
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  }
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
};
