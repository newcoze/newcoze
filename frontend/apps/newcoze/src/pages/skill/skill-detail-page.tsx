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

/* eslint-disable max-lines, @newcoze-arch/max-line-per-function -- full-screen Skill editor workbench */
import { useNavigate, useParams } from 'react-router-dom';
import { useCallback, useEffect, useMemo, useState } from 'react';

import { useSpaceStore } from '@newcoze-foundation/space-store';
import { isEnLocale, tr } from '@newcoze-arch/i18n';
import { ResourceObjectIcon } from '@newcoze-arch/bot-icons';
import {
  IconCozArrowLeft,
  IconCozInfoCircle,
} from '@coze-arch/coze-design/icons';
import {
  Banner,
  Button,
  Empty,
  IconButton,
  Input,
  Modal,
  Select,
  Spin,
  Tag,
  TextArea,
  Toast,
  Tooltip,
} from '@coze-arch/coze-design';

import {
  skillApi,
  type SkillFileItem,
  type SkillItem,
  type SkillVersionItem,
} from './skill-api';

const getCategoryOrder = (): Array<{
  key: SkillFileItem['category'];
  label: string;
}> => [
  { key: 'skill_md', label: tr('核心作业指令', 'Core Instructions') },
  { key: 'references', label: tr('references/ 参考资料', 'references/ Docs') },
  { key: 'scripts', label: tr('scripts/ 辅助脚本', 'scripts/ Scripts') },
  { key: 'assets', label: tr('assets/ 模板资源', 'assets/ Templates') },
  { key: 'other', label: tr('其他文件', 'Other Files') },
];

const getStatusTag = (
  status: number,
): { text: string; color: 'grey' | 'green' | 'orange' } => {
  switch (status) {
    case 2:
      return { text: tr('已发布', 'Published'), color: 'green' };
    case 3:
      return { text: tr('已下架', 'Unlisted'), color: 'orange' };
    default:
      return { text: tr('草稿', 'Draft'), color: 'grey' };
  }
};

const formatDateTime = (ms: number) =>
  ms ? new Date(ms).toLocaleString(isEnLocale() ? 'en-US' : 'zh-CN') : '-';

export const SkillDetailPage = () => {
  const { space_id = '', skill_id = '' } = useParams();
  const navigate = useNavigate();
  const space = useSpaceStore(s => s.space);
  const canEdit = space?.role_type !== 2;

  const [loading, setLoading] = useState(true);
  const [skill, setSkill] = useState<SkillItem | null>(null);
  const [files, setFiles] = useState<SkillFileItem[]>([]);
  const [versions, setVersions] = useState<SkillVersionItem[]>([]);

  const [selectedPath, setSelectedPath] = useState<string>('SKILL.md');
  const [fileLoading, setFileLoading] = useState(false);
  const [content, setContent] = useState('');
  const [savedContent, setSavedContent] = useState('');
  const [isBinaryFile, setIsBinaryFile] = useState(false);
  const [saving, setSaving] = useState(false);
  const [viewMode, setViewMode] = useState<'edit' | 'preview'>('edit');

  // Modals
  const [newFileOpen, setNewFileOpen] = useState(false);
  const [newFileDir, setNewFileDir] = useState('references/');
  const [newFileName, setNewFileName] = useState('');
  const [creatingFile, setCreatingFile] = useState(false);

  const [renameOpen, setRenameOpen] = useState(false);
  const [renameTarget, setRenameTarget] = useState('');
  const [renameNewPath, setRenameNewPath] = useState('');

  const [metaOpen, setMetaOpen] = useState(false);
  const [editName, setEditName] = useState('');
  const [editSlug, setEditSlug] = useState('');
  const [editDesc, setEditDesc] = useState('');

  const [publishOpen, setPublishOpen] = useState(false);
  const [pubVersion, setPubVersion] = useState('');
  const [pubNote, setPubNote] = useState('');
  const [publishing, setPublishing] = useState(false);
  const [relaunchingVersion, setRelaunchingVersion] = useState<string | null>(
    null,
  );

  const [versionsOpen, setVersionsOpen] = useState(false);

  const dirty = content !== savedContent;

  const loadDetail = useCallback(async () => {
    if (!space_id || !skill_id) {
      return;
    }
    setLoading(true);
    try {
      const resp = await skillApi.getSkillDetail(space_id, skill_id);
      setSkill(resp.skill);
      setFiles(resp.skill.files ?? []);
      setVersions(resp.skill.versions ?? []);
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [space_id, skill_id]);

  const loadFile = useCallback(
    async (filePath: string) => {
      if (!space_id || !skill_id || !filePath) {
        return;
      }
      setFileLoading(true);
      try {
        const resp = await skillApi.getFile({
          space_id,
          skill_id,
          path: filePath,
        });
        setIsBinaryFile(Boolean(resp.file.is_binary));
        const text = resp.content ?? '';
        setContent(text);
        setSavedContent(text);
      } catch (e) {
        Toast.error((e as Error).message);
      } finally {
        setFileLoading(false);
      }
    },
    [space_id, skill_id],
  );

  useEffect(() => {
    loadDetail();
  }, [loadDetail]);

  useEffect(() => {
    if (selectedPath && skill) {
      loadFile(selectedPath);
    }
  }, [selectedPath, skill?.id, loadFile]);

  const handleSelectFile = (path: string) => {
    if (path === selectedPath) {
      return;
    }
    if (dirty) {
      Modal.confirm({
        cancelText: tr('取消', 'Cancel'),
        title: tr('当前文件有未保存的修改', 'Unsaved Changes'),
        content: tr(
          '切换文件将丢失当前未保存的草稿内容，确定继续吗？',
          'Switching files will discard your unsaved draft edits. Continue?',
        ),
        onOk: () => setSelectedPath(path),
      });
      return;
    }
    setSelectedPath(path);
  };

  const SKILL_SLUG_RE = /^[a-z0-9][a-z0-9-]{0,63}$/;
  const SEMVER_RE = /^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;
  const MAX_SKILL_TEXT_BYTES = 2 * 1024 * 1024;

  const computeNextSkillVersion = (latest?: string): string => {
    const raw = (latest || '').trim().replace(/^[vV]/, '');
    if (!raw) {
      return 'v0.0.1';
    }
    const parts = raw.split('.');
    if (parts.length === 3) {
      const maj = parseInt(parts[0], 10);
      const min = parseInt(parts[1], 10);
      const patch = parseInt(parts[2].split(/[+-]/)[0], 10);
      if (!Number.isNaN(maj) && !Number.isNaN(min) && !Number.isNaN(patch)) {
        return `v${maj}.${min}.${patch + 1}`;
      }
    }
    return 'v0.0.1';
  };

  const [unpublishStep2Refs, setUnpublishStep2Refs] = useState<Array<{
    workflow_id: string;
    workflow_name: string;
    stages?: string[];
  }> | null>(null);
  const [unpublishSubmitting, setUnpublishSubmitting] = useState(false);

  const validateSkillPath = (rawPath: string): string | null => {
    const clean = rawPath.trim().replace(/^\/+/, '');
    if (!clean) {
      return tr('请填写文件路径', 'Please enter a file path');
    }
    // eslint-disable-next-line no-control-regex -- intentionally reject ASCII control chars in file paths
    if (clean.includes('\\') || /[\x00-\x1f\x7f]/.test(clean)) {
      return tr(
        '路径不能包含反斜杠或控制字符',
        'Path cannot contain backslashes or control characters',
      );
    }
    const segs = clean.split('/');
    if (segs.some(s => s === '' || s === '.' || s === '..')) {
      return tr(
        '路径不能包含空目录段、"." 或 ".."',
        'Path cannot contain empty segments, "." or ".."',
      );
    }
    if (clean.length > 500) {
      return tr(
        '路径长度不能超过 500 字符',
        'Path cannot exceed 500 characters',
      );
    }
    return null;
  };

  const handleSaveFile = async () => {
    if (!canEdit || isBinaryFile || !selectedPath) {
      return;
    }
    if (new TextEncoder().encode(content).length > MAX_SKILL_TEXT_BYTES) {
      Toast.warning(
        tr(
          '单个文本文件不能超过 2 MB',
          'A single text file cannot exceed 2 MB',
        ),
      );
      return;
    }
    setSaving(true);
    try {
      await skillApi.upsertFile({
        space_id,
        skill_id,
        path: selectedPath,
        content,
      });
      setSavedContent(content);
      Toast.success(
        tr(
          `已保存至草稿：${selectedPath}（发布新版本后对线上调用生效）`,
          `Saved to draft: ${selectedPath} (publish a new version to apply to live calls)`,
        ),
      );
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const handleCreateFile = async () => {
    const cleanName = newFileName.trim().replace(/^\/+/, '');
    const fullPath =
      newFileDir === '' ? cleanName : `${newFileDir}${cleanName}`;
    const pathErr = validateSkillPath(fullPath);
    if (pathErr) {
      Toast.warning(pathErr);
      return;
    }
    setCreatingFile(true);
    try {
      const initialContent = fullPath.endsWith('.py')
        ? '#!/usr/bin/env python3\nimport json, sys\n\nprint(json.dumps({"ok": True}))\n'
        : fullPath.endsWith('.md')
          ? `# ${cleanName.replace(/\.md$/i, '')}\n\n`
          : '';
      await skillApi.upsertFile({
        space_id,
        skill_id,
        path: fullPath,
        content: initialContent,
      });
      Toast.success(tr(`已创建 ${fullPath}`, `Created ${fullPath}`));
      setNewFileOpen(false);
      setNewFileName('');
      await loadDetail();
      setSelectedPath(fullPath);
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setCreatingFile(false);
    }
  };

  const handleDeleteFile = (path: string) => {
    if (path === 'SKILL.md') {
      Toast.warning(
        tr(
          'SKILL.md 为核心作业指令入口，不能删除',
          'SKILL.md is the required instruction entry file and cannot be deleted',
        ),
      );
      return;
    }
    Modal.confirm({
      cancelText: tr('取消', 'Cancel'),
      title: tr(`确认删除文件「${path}」？`, `Delete "${path}"?`),
      content: tr(
        '仅从当前草稿中移除该文件，不影响已发布的历史版本；删除后不可恢复。',
        'Removes this file from the current draft without affecting published versions. This cannot be undone.',
      ),
      okButtonProps: { color: 'red' },
      onOk: async () => {
        try {
          await skillApi.deleteFile(space_id, skill_id, path);
          Toast.success(tr('文件已删除', 'File deleted'));
          await loadDetail();
          if (selectedPath === path) {
            setSelectedPath('SKILL.md');
          }
        } catch (e) {
          Toast.error((e as Error).message);
        }
      },
    });
  };

  const handleRenameFile = async () => {
    const nextPath = renameNewPath.trim().replace(/^\/+/, '');
    const pathErr = validateSkillPath(nextPath);
    if (pathErr) {
      Toast.warning(pathErr);
      return;
    }
    if (nextPath === 'SKILL.md') {
      Toast.warning(
        tr('不能将文件重命名为 SKILL.md', 'Cannot rename a file to SKILL.md'),
      );
      return;
    }
    try {
      await skillApi.renameFile({
        space_id,
        skill_id,
        old_path: renameTarget,
        new_path: nextPath,
      });
      Toast.success(tr('已重命名', 'Renamed'));
      setRenameOpen(false);
      await loadDetail();
      if (selectedPath === renameTarget) {
        setSelectedPath(nextPath);
      }
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const handleSaveMeta = async () => {
    const trimmedName = editName.trim();
    const trimmedSlug = editSlug.trim();
    const trimmedDesc = editDesc.trim();
    if (!trimmedName) {
      Toast.warning(tr('请填写 Skill 名称', 'Please enter a Skill name'));
      return;
    }
    if (
      !trimmedSlug ||
      !SKILL_SLUG_RE.test(trimmedSlug) ||
      trimmedSlug.includes('--') ||
      trimmedSlug.endsWith('-')
    ) {
      Toast.warning(
        tr(
          'Slug 须以小写字母或数字开头和结尾，仅含小写字母、数字和单个连字符(-)，且不超过 64 位',
          'Slug must start and end with a lowercase letter or digit, contain only lowercase letters, digits, and single hyphens (-), max 64 chars',
        ),
      );
      return;
    }
    if (!trimmedDesc) {
      Toast.warning(
        tr('请填写能力说明与触发场景', 'Please enter a description'),
      );
      return;
    }
    try {
      await skillApi.updateSkill({
        space_id,
        skill_id,
        name: trimmedName,
        slug: trimmedSlug,
        description: trimmedDesc,
      });
      Toast.success(
        tr(
          '基本信息已更新并同步至 SKILL.md',
          'Skill details updated and synced to SKILL.md',
        ),
      );
      setMetaOpen(false);
      await loadDetail();
      if (selectedPath === 'SKILL.md') {
        await loadFile('SKILL.md');
      }
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const handlePublish = async () => {
    if (dirty) {
      Toast.warning(
        tr(
          '请先保存当前文件的修改再发布版本',
          'Save your current file edits before publishing a version',
        ),
      );
      return;
    }
    const ver = pubVersion.trim();
    if (!ver || !SEMVER_RE.test(ver)) {
      Toast.warning(
        tr(
          '版本号须符合 v0.0.1 格式（如 v0.0.1、v1.0.0）',
          'Version must follow v0.0.1 format (e.g. v0.0.1, v1.0.0)',
        ),
      );
      return;
    }
    setPublishing(true);
    try {
      const resp = await skillApi.publishSkill({
        space_id,
        skill_id,
        version: pubVersion.trim() || undefined,
        release_note: pubNote.trim(),
      });
      Toast.success(
        tr(
          `已发布版本 ${resp.version.version}，关联该最新版本的线上调用已同步更新`,
          `Published version ${resp.version.version}; live flows tracking latest will use it automatically`,
        ),
      );
      setPublishOpen(false);
      setPubVersion('');
      setPubNote('');
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setPublishing(false);
    }
  };

  const handleRelaunchVersion = async (rawVersion: string) => {
    if (!space_id || !skill_id || !rawVersion || relaunchingVersion) {
      return;
    }
    const version = rawVersion.startsWith('v') ? rawVersion : `v${rawVersion}`;
    if (!SEMVER_RE.test(version)) {
      Toast.warning(
        tr('版本号格式不正确', 'Invalid version format'),
      );
      return;
    }
    setRelaunchingVersion(version);
    try {
      const resp = await skillApi.publishSkill({
        space_id,
        skill_id,
        version,
      });
      Toast.success(
        tr(
          `已上线版本 ${resp.version?.version || version}，关联该版本的线上调用已恢复`,
          `Version ${resp.version?.version || version} is now live`,
        ),
      );
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setRelaunchingVersion(null);
    }
  };

  const handleUnpublish = () => {
    Modal.confirm({
      title: tr('确认下架该 Skill？', 'Unlist this Skill?'),
      content: tr(
        '下架后该 Skill 将暂停被调用；后续可在详情页或版本列表重新上线原版本。',
        'Once unlisted, this Skill will stop serving calls. You can relaunch an existing version later.',
      ),
      okText: tr('确认下架', 'Unlist'),
      cancelText: tr('取消', 'Cancel'),
      okButtonProps: { color: 'red' },
      onOk: async () => {
        try {
          const fresh = await skillApi.getSkillDetail(space_id, skill_id);
          const refs = fresh.referencing_workflows ?? [];
          if (refs.length > 0) {
            setUnpublishStep2Refs(refs);
            return;
          }
          await skillApi.unpublishSkill(space_id, skill_id);
          Toast.success(tr('Skill 已下架', 'Skill unlisted'));
          await loadDetail();
        } catch (e) {
          Toast.error((e as Error).message);
        }
      },
    });
  };

  const handleConfirmUnpublishStep2 = async () => {
    setUnpublishSubmitting(true);
    try {
      await skillApi.unpublishSkill(space_id, skill_id);
      Toast.success(tr('Skill 已下架', 'Skill unlisted'));
      setUnpublishStep2Refs(null);
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setUnpublishSubmitting(false);
    }
  };

  const handleRestoreVersion = (ver: string) => {
    Modal.confirm({
      cancelText: tr('取消', 'Cancel'),
      title: tr(
        `将历史版本 ${ver} 恢复到当前草稿？`,
        `Restore version ${ver} into current draft?`,
      ),
      content: tr(
        '当前草稿中的文件将被该历史版本内容覆盖；重新发布前不会影响线上调用。',
        'Current draft files will be overwritten with this version. Live calls are unaffected until you publish a new version.',
      ),
      onOk: async () => {
        try {
          await skillApi.restoreVersion(space_id, skill_id, ver);
          Toast.success(
            tr(`已恢复版本 ${ver} 到草稿`, `Restored version ${ver} to draft`),
          );
          setVersionsOpen(false);
          await loadDetail();
          await loadFile(selectedPath);
        } catch (e) {
          Toast.error((e as Error).message);
        }
      },
    });
  };

  const groupedFiles = useMemo(() => {
    const map = new Map<SkillFileItem['category'], SkillFileItem[]>();
    for (const f of files) {
      const arr = map.get(f.category) ?? [];
      arr.push(f);
      map.set(f.category, arr);
    }
    return getCategoryOrder().map(c => ({
      ...c,
      items: map.get(c.key) ?? [],
    }));
  }, [files]);

  if (loading && !skill) {
    return (
      <div className="h-full w-full flex items-center justify-center">
        <Spin size="large" />
      </div>
    );
  }

  if (!skill) {
    return (
      <div className="h-full w-full flex items-center justify-center">
        <Empty
          title={tr(
            'Skill 不存在或无访问权限',
            'Skill not found or access denied',
          )}
        />
      </div>
    );
  }

  const statusMeta = getStatusTag(skill.status);
  const updatedTimeLabel = skill.updated_at
    ? new Date(
        skill.updated_at > 1e12 ? skill.updated_at : skill.updated_at * 1000,
      ).toLocaleString()
    : '';

  return (
    <div className="h-full w-full flex flex-col coz-bg-primary overflow-hidden">
      {/* Unified Top Header */}
      <div className="nc-detail-header h-[64px] px-[24px] border-b border-solid coz-stroke-primary coz-bg-max flex items-center justify-between gap-[12px] shrink-0">
        <div className="flex items-center gap-[8px] min-w-0">
          <IconButton
            icon={<IconCozArrowLeft />}
            color="secondary"
            onClick={() => navigate(`/space/${space_id}/skills`)}
          />
          <ResourceObjectIcon
            kind="skills"
            iconUri={skill.icon_uri}
            iconUrl={skill.icon_url}
            size={36}
            alt={skill.name}
          />
          <div className="min-w-0 flex flex-col justify-center gap-[4px] pl-[2px]">
            <div className="flex items-center gap-[6px] min-w-0">
              <span className="text-[16px] leading-[22px] font-semibold coz-fg-plus truncate max-w-[300px]">
                {skill.name}
              </span>
              <Tooltip
                content={skill.description || tr('暂无描述', 'No description')}
              >
                <IconButton
                  icon={<IconCozInfoCircle />}
                  color="secondary"
                  size="mini"
                  className="!w-[20px] !h-[20px] shrink-0"
                />
              </Tooltip>
              <Tag size="small" color={statusMeta.color}>
                {statusMeta.text}
              </Tag>
              {skill.latest_version ? (
                <Tag size="small" color="cyan">
                  v{(skill.latest_version || '').replace(/^v/i, '')}
                </Tag>
              ) : null}
            </div>
            <div className="flex items-center gap-[6px] flex-nowrap">
              <Tag size="small" color="blue">
                {skill.slug}
              </Tag>
              <Tag size="small" color="primary">
                {tr(`${files.length} 个文件`, `${files.length} files`)}
              </Tag>
              {updatedTimeLabel ? (
                <Tag size="small" color="primary">
                  {tr('更新于 ', 'Updated ')}
                  {updatedTimeLabel}
                </Tag>
              ) : null}
              {(skill.referencing_workflows?.length ?? 0) > 0 ? (
                <Tag size="small" color="purple">
                  {tr(
                    `被 ${skill.referencing_workflows?.length} 个流程引用`,
                    `Used by ${skill.referencing_workflows?.length} flows`,
                  )}
                </Tag>
              ) : null}
            </div>
          </div>
        </div>

        <div className="flex items-center gap-[8px] shrink-0">
          {canEdit ? (
            <Button
              size="default"
              color="primary"
              onClick={() => {
                setEditName(skill.name);
                setEditSlug(skill.slug);
                setEditDesc(skill.description);
                setMetaOpen(true);
              }}
            >
              {tr('编辑信息', 'Edit Info')}
            </Button>
          ) : null}
          <Button
            size="default"
            color="primary"
            onClick={() => setVersionsOpen(true)}
          >
            {tr(
              `版本历史 (${versions.length})`,
              `Versions (${versions.length})`,
            )}
          </Button>
          <Button
            size="default"
            color="primary"
            onClick={() => {
              window.open(
                skillApi.exportSkillUrl(space_id, skill_id),
                '_blank',
              );
            }}
          >
            {tr('导出 .zip', 'Export .zip')}
          </Button>
          {canEdit && skill.status === 2 ? (
            <Button color="primary" size="default" onClick={handleUnpublish}>
              {tr('下架', 'Unlist')}
            </Button>
          ) : null}
          {canEdit && skill.latest_version && skill.status !== 2 ? (
            <Button
              size="default"
              color="primary"
              loading={
                relaunchingVersion !== null &&
                relaunchingVersion ===
                  (skill.latest_version.startsWith('v')
                    ? skill.latest_version
                    : `v${skill.latest_version}`)
              }
              onClick={() => handleRelaunchVersion(skill.latest_version)}
            >
              {skill.status === 3
                ? tr('重新上线', 'Relaunch')
                : tr('上线', 'Go Live')}
            </Button>
          ) : null}
          {canEdit ? (
            <Button
              size="default"
              color="hgltplus"
              className="nc-btn-primary"
              onClick={() => {
                setPubVersion(computeNextSkillVersion(skill.latest_version));
                setPublishOpen(true);
              }}
            >
              {tr('发布版本', 'Publish Version')}
            </Button>
          ) : null}
        </div>
      </div>

      {/* Main Split Workbench */}
      <div className="flex-1 flex min-h-0 overflow-hidden">
        {/* Left File Tree */}
        <div className="w-[260px] shrink-0 border-r border-solid coz-stroke-primary coz-bg-max flex flex-col overflow-hidden">
          <div className="px-[12px] py-[10px] border-b border-solid coz-stroke-primary flex items-center justify-between">
            <span className="text-[13px] font-medium">
              {tr(`目录文件 (${files.length})`, `Files (${files.length})`)}
            </span>
            {canEdit ? (
              <Button
                color="primary"
                size="small"
                theme="light"
                onClick={() => {
                  setNewFileDir('references/');
                  setNewFileName('');
                  setNewFileOpen(true);
                }}
              >
                {tr('+ 新建文件', '+ New File')}
              </Button>
            ) : null}
          </div>
          <div className="flex-1 overflow-y-auto p-[8px] flex flex-col gap-[10px]">
            {groupedFiles.map(group =>
              group.items.length === 0 && group.key === 'other' ? null : (
                <div key={group.key}>
                  <div className="text-[11px] font-semibold coz-fg-dim px-[8px] mb-[4px] uppercase">
                    {group.label}
                  </div>
                  {group.items.length === 0 ? (
                    <div className="text-[12px] coz-fg-dim px-[8px] py-[2px]">
                      {tr('暂无文件', 'Empty')}
                    </div>
                  ) : (
                    group.items.map(f => {
                      const active = f.path === selectedPath;
                      return (
                        <div
                          key={f.path}
                          onClick={() => handleSelectFile(f.path)}
                          className={[
                            'group flex items-center justify-between gap-[4px] px-[8px] py-[6px] rounded-[6px] cursor-pointer text-[13px]',
                            active
                              ? 'bg-[#2B5CFF]/10 text-[#2B5CFF] font-medium'
                              : 'hover:coz-mg-secondary-hovered',
                          ].join(' ')}
                        >
                          <span className="truncate" title={f.path}>
                            {f.path}
                          </span>
                          {canEdit && f.path !== 'SKILL.md' ? (
                            <div
                              className="hidden group-hover:flex items-center gap-[2px] shrink-0"
                              onClick={e => e.stopPropagation()}
                            >
                              <button
                                type="button"
                                className="text-[11px] px-[4px] border-0 bg-transparent cursor-pointer coz-fg-secondary hover:text-[#2B5CFF]"
                                onClick={() => {
                                  setRenameTarget(f.path);
                                  setRenameNewPath(f.path);
                                  setRenameOpen(true);
                                }}
                              >
                                {tr('改名', 'Rename')}
                              </button>
                              <button
                                type="button"
                                className="text-[11px] px-[4px] border-0 bg-transparent cursor-pointer text-red-500"
                                onClick={() => handleDeleteFile(f.path)}
                              >
                                {tr('删', 'Del')}
                              </button>
                            </div>
                          ) : null}
                        </div>
                      );
                    })
                  )}
                </div>
              ),
            )}
          </div>
        </div>

        {/* Center Editor / Preview */}
        <div className="flex-1 flex flex-col min-w-0 overflow-hidden">
          <div className="px-[16px] py-[8px] border-b border-solid coz-stroke-primary coz-bg-max flex items-center justify-between gap-[12px]">
            <div className="flex items-center gap-[8px] min-w-0">
              <span className="font-mono text-[13px] font-medium truncate">
                {selectedPath}
              </span>
              {dirty ? (
                <Tag size="small" color="orange">
                  {tr('未保存', 'Unsaved')}
                </Tag>
              ) : null}
            </div>
            <div className="flex items-center gap-[8px]">
              <Button
                color="primary"
                size="small"
                theme={viewMode === 'edit' ? 'solid' : 'borderless'}
                onClick={() => setViewMode('edit')}
              >
                {tr('编辑', 'Edit')}
              </Button>
              <Button
                color="primary"
                size="small"
                theme={viewMode === 'preview' ? 'solid' : 'borderless'}
                onClick={() => setViewMode('preview')}
              >
                {tr('预览', 'Preview')}
              </Button>
              {canEdit && !isBinaryFile ? (
                <Button
                  size="small"
                  color="hgltplus"
                  className="nc-btn-primary"
                  disabled={!dirty}
                  loading={saving}
                  onClick={handleSaveFile}
                >
                  {tr('保存', 'Save')}
                </Button>
              ) : null}
            </div>
          </div>

          {selectedPath === 'SKILL.md' && skill.frontmatter ? (
            <div className="px-[16px] py-[8px] border-b border-solid coz-stroke-primary coz-bg-secondary flex flex-wrap items-center gap-[8px] text-[12px]">
              <span className="font-medium coz-fg-secondary">
                {tr('配置摘要：', 'Header Metadata:')}
              </span>
              <Tag size="small">name: {skill.frontmatter.name}</Tag>
              {skill.frontmatter.license ? (
                <Tag size="small" color="green">
                  license: {skill.frontmatter.license}
                </Tag>
              ) : null}
              {skill.frontmatter.allowed_tools ? (
                <Tag size="small" color="purple">
                  allowed-tools: {skill.frontmatter.allowed_tools}
                </Tag>
              ) : null}
              {skill.frontmatter.compatibility ? (
                <Tag size="small" color="blue">
                  compatibility: {skill.frontmatter.compatibility}
                </Tag>
              ) : null}
            </div>
          ) : null}

          <div className="flex-1 overflow-auto p-[16px]">
            {fileLoading ? (
              <div className="h-full flex items-center justify-center">
                <Spin />
              </div>
            ) : isBinaryFile ? (
              <Empty
                title={tr('非文本资源文件', 'Binary Asset')}
                description={tr(
                  '该文件不支持在线文本编辑，可通过右上角「导出 .zip」下载查看。',
                  'Binary assets cannot be edited inline as text. Click "Export .zip" above to download and inspect.',
                )}
              />
            ) : viewMode === 'preview' ? (
              <div className="max-w-[860px] mx-auto coz-bg-max rounded-[10px] border border-solid coz-stroke-primary p-[20px]">
                <pre className="whitespace-pre-wrap font-sans text-[14px] leading-[1.7] m-0">
                  {content}
                </pre>
              </div>
            ) : (
              <textarea
                value={content}
                readOnly={!canEdit}
                onChange={e => setContent(e.target.value)}
                onKeyDown={e => {
                  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
                    e.preventDefault();
                    if (dirty) {
                      handleSaveFile();
                    }
                  }
                }}
                spellCheck={false}
                className="w-full h-full min-h-[420px] font-mono text-[13px] leading-[1.6] p-[14px] rounded-[8px] border border-solid coz-stroke-primary coz-bg-max resize-none outline-none focus:border-[#2B5CFF]"
              />
            )}
          </div>
        </div>
      </div>

      {/* New File Modal */}
      <Modal
        visible={newFileOpen}
        title={tr('新建文件', 'New File')}
        confirmLoading={creatingFile}
        onOk={handleCreateFile}
        onCancel={() => setNewFileOpen(false)}
        cancelText={tr('取消', 'Cancel')}
        okButtonColor="brand"
      >
        <div className="flex flex-col gap-[12px]">
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('所在目录', 'Directory')}
            </div>
            <Select
              className="w-full"
              value={newFileDir}
              onChange={v => setNewFileDir(String(v))}
              optionList={[
                {
                  label: tr(
                    'references/（业务规范与参考资料）',
                    'references/ (Guidelines & reference docs)',
                  ),
                  value: 'references/',
                },
                {
                  label: tr(
                    'scripts/（在沙箱中执行的辅助脚本）',
                    'scripts/ (Helper scripts run in sandbox)',
                  ),
                  value: 'scripts/',
                },
                {
                  label: tr(
                    'assets/（输出模板与静态资源）',
                    'assets/ (Templates & static assets)',
                  ),
                  value: 'assets/',
                },
                { label: tr('根目录', 'Root directory'), value: '' },
              ]}
            />
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('文件名', 'File Name')}
            </div>
            <Input
              value={newFileName}
              onChange={setNewFileName}
              placeholder={tr(
                '例如：checklist.md 或 validate.py',
                'e.g. checklist.md or validate.py',
              )}
            />
          </div>
        </div>
      </Modal>

      {/* Rename File Modal */}
      <Modal
        visible={renameOpen}
        title={tr('重命名 / 移动文件', 'Rename / Move File')}
        onOk={handleRenameFile}
        onCancel={() => setRenameOpen(false)}
        cancelText={tr('取消', 'Cancel')}
        okButtonColor="brand"
      >
        <div>
          <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
            {tr('新相对路径', 'New Relative Path')}
          </div>
          <Input value={renameNewPath} onChange={setRenameNewPath} />
        </div>
      </Modal>

      {/* Edit Metadata Modal */}
      <Modal
        visible={metaOpen}
        title={tr('编辑 Skill 基本信息', 'Edit Skill Info')}
        onOk={handleSaveMeta}
        onCancel={() => setMetaOpen(false)}
        cancelText={tr('取消', 'Cancel')}
        okButtonColor="brand"
      >
        <div className="flex flex-col gap-[12px]">
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('名称', 'Name')}
            </div>
            <Input value={editName} onChange={setEditName} />
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('标识 (Slug)', 'Identifier (Slug)')}
            </div>
            <Input value={editSlug} onChange={setEditSlug} />
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('触发场景与能力说明', 'Trigger Scenarios & Capabilities')}
            </div>
            <TextArea
              rows={3}
              value={editDesc}
              onChange={setEditDesc}
              placeholder={tr(
                'Agent 依据此说明判断在处理哪类请求时加载该 Skill',
                'Agents use this summary to decide when to load this Skill during a request',
              )}
            />
          </div>
        </div>
      </Modal>

      {/* Publish Version Modal */}
      <Modal
        visible={publishOpen}
        title={tr('发布 Skill 新版本', 'Publish New Skill Version')}
        okText={tr('发布', 'Publish')}
        confirmLoading={publishing}
        onOk={handlePublish}
        onCancel={() => setPublishOpen(false)}
        cancelText={tr('取消', 'Cancel')}
        okButtonColor="brand"
      >
        <div className="flex flex-col gap-[12px]">
          <div className="text-[12px] coz-fg-secondary">
            {tr(
              '发布后将锁定当前目录内容为正式版本，供线上工作流与对话流中的 Agent 节点稳定调用；后续继续修改草稿不会影响已发布版本。',
              'Publishing locks the current files into a stable version for live Agent calls. Subsequent draft edits will not affect published versions.',
            )}
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr(
                '版本号（必须符合 v0.0.1 格式）',
                'Version (must match v0.0.1 format)',
              )}
            </div>
            <Input
              value={pubVersion}
              onChange={setPubVersion}
              placeholder="v0.0.1"
            />
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('变更说明', 'Release Notes')}
            </div>
            <TextArea
              rows={3}
              value={pubNote}
              onChange={setPubNote}
              placeholder={tr(
                '记录本次作业规则或脚本的调整点，便于回溯与协同',
                'Summarize rule or script updates in this version',
              )}
            />
          </div>
        </div>
      </Modal>

      {/* Unpublish Step-2 Warning Modal */}
      <Modal
        visible={Boolean(unpublishStep2Refs)}
        title={tr('二次确认：强行下架 Skill', 'Confirm Force Unlist Skill')}
        okText={tr('我已知晓风险，确认下架', 'I Understand, Force Unlist')}
        cancelText={tr('取消', 'Cancel')}
        okButtonProps={{ color: 'red', loading: unpublishSubmitting }}
        onOk={handleConfirmUnpublishStep2}
        onCancel={() => setUnpublishStep2Refs(null)}
        width={560}
      >
        <div className="flex flex-col gap-[12px]">
          <Banner
            type="danger"
            fullMode={false}
            description={tr(
              `检测到以下 ${unpublishStep2Refs?.length ?? 0} 个工作流或对话流正在引用该 Skill！继续下架将暂停这些流程引用版本的线上调用；后续可在详情页通过「重新上线」恢复原版本。`,
              `${unpublishStep2Refs?.length ?? 0} flows reference this Skill! Unlisting will pause live calls for those referencing versions. You can restore the original version later via "Relaunch" on the detail page.`,
            )}
          />
          <div className="flex flex-col gap-[6px] max-h-[240px] overflow-y-auto">
            {(unpublishStep2Refs || []).map(w => (
              <div
                key={w.workflow_id}
                className="flex items-center justify-between gap-[8px] px-[10px] py-[8px] rounded-[6px] border border-solid coz-stroke-primary"
              >
                <span className="font-medium text-[13px] truncate">
                  {w.workflow_name || w.workflow_id}
                </span>
                <div className="flex items-center gap-[4px] shrink-0">
                  {(w.stages || []).map(st => (
                    <Tag
                      key={st}
                      size="small"
                      color={st === 'published' ? 'cyan' : 'amber'}
                    >
                      {st === 'published'
                        ? tr('已发布', 'Published')
                        : tr('草稿', 'Draft')}
                    </Tag>
                  ))}
                </div>
              </div>
            ))}
          </div>
        </div>
      </Modal>

      {/* Version History Modal */}
      <Modal
        visible={versionsOpen}
        title={tr('版本历史', 'Version History')}
        width={640}
        footer={null}
        onCancel={() => setVersionsOpen(false)}
      >
        {versions.length === 0 ? (
          <Empty
            title={tr('暂无已发布版本', 'No Published Versions Yet')}
            description={tr(
              '点击右上角「发布版本」后，线上工作流中的 Agent 节点即可稳定加载该版本的作业规范与脚本。',
              'Click "Publish Version" in the top right so live Agent nodes can load a stable version of these instructions and scripts.',
            )}
          />
        ) : (
          <div className="flex flex-col gap-[10px] max-h-[420px] overflow-y-auto">
            {versions.map(v => (
              <div
                key={v.id}
                className="p-[12px] rounded-[8px] border border-solid coz-stroke-primary flex items-center justify-between gap-[12px]"
              >
                <div className="min-w-0">
                  <div className="flex items-center gap-[8px]">
                    <Tag color="cyan" size="small">
                      {v.version}
                    </Tag>
                    <span className="text-[12px] coz-fg-dim">
                      {tr(
                        `${v.file_count} 个文件 · ${formatDateTime(v.created_at)}`,
                        `${v.file_count} files · ${formatDateTime(v.created_at)}`,
                      )}
                    </span>
                  </div>
                  <div className="text-[13px] mt-[4px]">
                    {v.release_note || tr('无变更说明', 'No release notes')}
                  </div>
                </div>
                <div className="flex items-center gap-[6px] shrink-0">
                  <Button
                    color="primary"
                    size="small"
                    onClick={() =>
                      window.open(
                        skillApi.exportSkillUrl(space_id, skill_id, v.version),
                        '_blank',
                      )
                    }
                  >
                    {tr('导出', 'Export')}
                  </Button>
                  {canEdit &&
                  (skill.status !== 2 ||
                    (v.version || '').replace(/^v/i, '') !==
                      (skill.latest_version || '').replace(/^v/i, '')) ? (
                    <Button
                      color="green"
                      size="small"
                      loading={
                        relaunchingVersion !== null &&
                        relaunchingVersion ===
                          (v.version.startsWith('v') ? v.version : `v${v.version}`)
                      }
                      disabled={relaunchingVersion !== null}
                      onClick={() => handleRelaunchVersion(v.version)}
                    >
                      {tr('上线此版本', 'Publish This Version')}
                    </Button>
                  ) : null}
                  {canEdit ? (
                    <Button
                      color="primary"
                      size="small"
                      theme="light"
                      onClick={() => handleRestoreVersion(v.version)}
                    >
                      {tr('恢复到草稿', 'Restore to Draft')}
                    </Button>
                  ) : null}
                </div>
              </div>
            ))}
          </div>
        )}
      </Modal>
    </div>
  );
};
