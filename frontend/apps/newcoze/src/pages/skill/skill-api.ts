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

export interface SkillFrontmatter {
  name: string;
  description: string;
  license?: string;
  compatibility?: string;
  allowed_tools?: string;
  metadata?: Record<string, string>;
}

export interface SkillFileItem {
  id: string;
  skill_id: string;
  space_id: string;
  path: string;
  category: 'skill_md' | 'scripts' | 'references' | 'assets' | 'other';
  content_type: string;
  size_bytes: number;
  sha256: string;
  is_binary: boolean;
  content?: string;
  created_at: number;
  updated_at: number;
}

export interface SkillVersionItem {
  id: string;
  skill_id: string;
  space_id: string;
  version: string;
  release_note: string;
  name: string;
  description: string;
  file_count: number;
  status: number;
  publisher_id: string;
  created_at: number;
}

export interface ReferencingWorkflow {
  workflow_id: string;
  workflow_name: string;
  space_id: string;
  stages: string[];
}

export interface SkillItem {
  id: string;
  space_id: string;
  slug: string;
  name: string;
  description: string;
  icon_uri: string;
  icon_url: string;
  frontmatter?: SkillFrontmatter;
  status: number; // 1: draft, 2: published, 3: offline
  latest_version: string;
  published_at: number;
  file_count: number;
  creator_id: string;
  created_at: number;
  updated_at: number;
  files?: SkillFileItem[];
  versions?: SkillVersionItem[];
  referencing_workflows?: ReferencingWorkflow[];
}

const ERR_SKILL_IN_USE = 109100003;

export class SkillInUseError extends Error {
  referencingWorkflows: ReferencingWorkflow[];
  constructor(msg: string, refs: ReferencingWorkflow[]) {
    super(msg);
    this.name = 'SkillInUseError';
    this.referencingWorkflows = refs;
  }
}

async function postJSON<T>(
  url: string,
  body: Record<string, unknown>,
): Promise<T> {
  const res = await fetch(url, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const json = await res.json();
  if (json.code === ERR_SKILL_IN_USE) {
    throw new SkillInUseError(
      json.msg ||
        tr(
          'Skill 仍被工作流引用，无法删除',
          'Skill is still referenced by workflows and cannot be deleted',
        ),
      json.data?.referencing_workflows ?? [],
    );
  }
  if (!res.ok || (typeof json.code === 'number' && json.code !== 0)) {
    throw new Error(
      json.msg ||
        tr(`请求失败 (${res.status})`, `Request failed (${res.status})`),
    );
  }
  return json.data as T;
}

export const skillApi = {
  createSkill: (params: {
    space_id: string;
    name: string;
    slug?: string;
    description: string;
    skill_md?: string;
  }) => postJSON<{ skill: SkillItem }>('/api/skill/create', params),

  importSkillZip: async (params: {
    space_id: string;
    file: File;
    slug?: string;
  }): Promise<{ skill: SkillItem }> => {
    const form = new FormData();
    form.append('space_id', params.space_id);
    form.append('file', params.file);
    if (params.slug) {
      form.append('slug', params.slug);
    }
    const res = await fetch('/api/skill/import', {
      method: 'POST',
      credentials: 'include',
      body: form,
    });
    const json = await res.json();
    if (!res.ok || (typeof json.code === 'number' && json.code !== 0)) {
      throw new Error(
        json.msg ||
          tr(`导入失败 (${res.status})`, `Import failed (${res.status})`),
      );
    }
    return json.data as { skill: SkillItem };
  },

  importSkillMD: (params: {
    space_id: string;
    skill_md: string;
    slug?: string;
  }) => postJSON<{ skill: SkillItem }>('/api/skill/import', params),

  exportSkillUrl: (spaceId: string, skillId: string, version?: string) => {
    const qs = new URLSearchParams({
      space_id: spaceId,
      skill_id: skillId,
    });
    if (version) {
      qs.set('version', version);
    }
    return `/api/skill/export?${qs.toString()}`;
  },

  listSkills: (params: {
    space_id: string;
    keyword?: string;
    status?: number;
    published_only?: boolean;
    page?: number;
    page_size?: number;
  }) =>
    postJSON<{ list: SkillItem[]; total: number }>('/api/skill/list', params),

  getSkillDetail: (spaceId: string, skillId: string) =>
    postJSON<{ skill: SkillItem }>('/api/skill/detail', {
      space_id: spaceId,
      skill_id: skillId,
    }),

  updateSkill: (params: {
    space_id: string;
    skill_id: string;
    name?: string;
    slug?: string;
    description?: string;
  }) => postJSON<{ skill: SkillItem }>('/api/skill/update', params),

  deleteSkill: (spaceId: string, skillId: string) =>
    postJSON<{ deleted: boolean }>('/api/skill/delete', {
      space_id: spaceId,
      skill_id: skillId,
    }),

  listFiles: (spaceId: string, skillId: string, version?: string) =>
    postJSON<{ files: SkillFileItem[] }>('/api/skill/file/list', {
      space_id: spaceId,
      skill_id: skillId,
      version: version || '',
    }),

  getFile: (params: {
    space_id: string;
    skill_id: string;
    path: string;
    version?: string;
  }) =>
    postJSON<{
      file: SkillFileItem;
      content?: string;
      content_base64?: string;
    }>('/api/skill/file/get', {
      space_id: params.space_id,
      skill_id: params.skill_id,
      path: params.path,
      version: params.version || '',
    }),

  upsertFile: (params: {
    space_id: string;
    skill_id: string;
    path: string;
    content: string;
  }) => postJSON<{ file: SkillFileItem }>('/api/skill/file/upsert', params),

  deleteFile: (spaceId: string, skillId: string, path: string) =>
    postJSON<{ deleted: boolean }>('/api/skill/file/delete', {
      space_id: spaceId,
      skill_id: skillId,
      path,
    }),

  renameFile: (params: {
    space_id: string;
    skill_id: string;
    old_path: string;
    new_path: string;
  }) => postJSON<{ renamed: boolean }>('/api/skill/file/rename', params),

  publishSkill: (params: {
    space_id: string;
    skill_id: string;
    version?: string;
    release_note?: string;
  }) => postJSON<{ version: SkillVersionItem }>('/api/skill/publish', params),

  unpublishSkill: (spaceId: string, skillId: string) =>
    postJSON<{ skill: SkillItem }>('/api/skill/unpublish', {
      space_id: spaceId,
      skill_id: skillId,
    }),

  listVersions: (spaceId: string, skillId: string) =>
    postJSON<{ versions: SkillVersionItem[] }>('/api/skill/versions', {
      space_id: spaceId,
      skill_id: skillId,
    }),

  restoreVersion: (spaceId: string, skillId: string, version: string) =>
    postJSON<{ skill: SkillItem }>('/api/skill/version/restore', {
      space_id: spaceId,
      skill_id: skillId,
      version,
    }),
};
