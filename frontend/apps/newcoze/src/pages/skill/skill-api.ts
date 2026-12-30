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

export function formatSkillImportError(raw: string): string {
  const cleaned = (raw || '')
    .replace(/^code=\d+\s+message=/i, '')
    .replace(/^invalid skill parameter:\s*/i, '')
    .trim();
  const lower = cleaned.toLowerCase();

  if (lower.includes('must be valid utf-8')) {
    return tr(
      '导入失败：SKILL.md 必须是有效的 UTF-8 编码文本文件（不支持二进制文件或 GBK 等非 UTF-8 编码），请转换编码后重试。',
      'Import failed: SKILL.md must be valid UTF-8 text (binary or non-UTF-8 encodings are not supported). Please convert it to UTF-8 and retry.',
    );
  }
  if (
    lower.includes('invalid skill.md frontmatter') ||
    lower.includes('invalid skill.md yaml frontmatter') ||
    lower.includes('yaml: unmarshal')
  ) {
    return tr(
      `导入失败：SKILL.md 顶部的 YAML Frontmatter 格式不兼容或语法有误，请检查字段格式后重试（${cleaned}）。`,
      `Import failed: SKILL.md YAML frontmatter has incompatible fields or syntax errors. Please check the YAML formatting (${cleaned}).`,
    );
  }
  if (
    lower.includes('must start with yaml frontmatter') ||
    lower.includes("missing closing '---'")
  ) {
    return tr(
      '导入失败：SKILL.md 必须以 --- 包裹的 YAML Frontmatter 开头，并包含 name 和 description 字段。',
      'Import failed: SKILL.md must start with YAML frontmatter delimited by --- containing name and description.',
    );
  }
  if (
    lower.includes("requires non-empty 'name'") ||
    lower.includes("requires non-empty 'description'")
  ) {
    return tr(
      '导入失败：SKILL.md 的 Frontmatter 缺少必填的 name 或 description 字段。',
      'Import failed: SKILL.md frontmatter is missing required name or description fields.',
    );
  }
  if (lower.includes('missing required skill.md')) {
    return tr(
      '导入失败：压缩包中未找到必需的 SKILL.md 文件。',
      'Import failed: required SKILL.md file is missing from the archive.',
    );
  }
  if (
    lower.includes('invalid zip archive') ||
    lower.includes('zip archive is empty')
  ) {
    return tr(
      '导入失败：无法解析压缩包，请确认上传的是有效的 .zip 文件。',
      'Import failed: unable to read archive. Please upload a valid .zip file.',
    );
  }
  if (lower.includes('symlinks are not allowed')) {
    return tr(
      '导入失败：Skill 压缩包不允许包含符号链接（symlink）。',
      'Import failed: symlinks are not allowed in a Skill archive.',
    );
  }
  if (lower.includes('exceeds maximum')) {
    return tr(
      '导入失败：文件数量或体积超出限制（单包最大 20 MB，最多 200 个文件）。',
      'Import failed: archive file count or size exceeds limit (max 20 MB, 200 files).',
    );
  }
  if (lower.includes('already exists')) {
    return tr(
      '导入失败：同空间下已存在相同标识（slug）的 Skill，请填写其他标识后重试。',
      'Import failed: a Skill with this slug already exists in this workspace. Please specify a different slug.',
    );
  }
  return (
    cleaned ||
    tr(
      '导入失败，请检查文件格式后重试',
      'Import failed, please check the file format and retry',
    )
  );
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
