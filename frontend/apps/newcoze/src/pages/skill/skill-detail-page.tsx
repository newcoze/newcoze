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
import {
  Button,
  Empty,
  Input,
  Modal,
  Select,
  Spin,
  Tag,
  TextArea,
  Toast,
  Typography,
} from '@coze-arch/coze-design';

import {
  skillApi,
  type SkillFileItem,
  type SkillItem,
  type SkillVersionItem,
} from './skill-api';

const CATEGORY_ORDER: Array<{ key: SkillFileItem['category']; label: string }> =
  [
    { key: 'skill_md', label: '核心指令' },
    { key: 'references', label: 'references/ 参考文档' },
    { key: 'scripts', label: 'scripts/ 辅助脚本' },
    { key: 'assets', label: 'assets/ 模板资源' },
    { key: 'other', label: '其他文件' },
  ];

const STATUS_TAG: Record<
  number,
  { text: string; color: 'grey' | 'green' | 'orange' }
> = {
  1: { text: '草稿', color: 'grey' },
  2: { text: '已发布', color: 'green' },
  3: { text: '已下架', color: 'orange' },
};

const formatDateTime = (ms: number) =>
  ms ? new Date(ms).toLocaleString('zh-CN') : '-';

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
        title: '当前文件有未保存的修改',
        content: '切换文件将丢失未保存的内容，确定继续吗？',
        onOk: () => setSelectedPath(path),
      });
      return;
    }
    setSelectedPath(path);
  };

  const handleSaveFile = async () => {
    if (!canEdit || isBinaryFile || !selectedPath) {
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
      Toast.success(`已保存 ${selectedPath}`);
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const handleCreateFile = async () => {
    const cleanName = newFileName.trim().replace(/^\/+/, '');
    if (!cleanName) {
      Toast.warning('请填写文件名');
      return;
    }
    const fullPath =
      newFileDir === '' ? cleanName : `${newFileDir}${cleanName}`;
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
      Toast.success(`已创建 ${fullPath}`);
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
      Toast.warning('SKILL.md 为必需文件，不能删除');
      return;
    }
    Modal.confirm({
      title: `确认删除文件「${path}」？`,
      content: '删除后不可恢复。',
      okButtonProps: { type: 'danger' },
      onOk: async () => {
        try {
          await skillApi.deleteFile(space_id, skill_id, path);
          Toast.success('文件已删除');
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
    if (!renameNewPath.trim()) {
      Toast.warning('请填写新路径');
      return;
    }
    try {
      await skillApi.renameFile({
        space_id,
        skill_id,
        old_path: renameTarget,
        new_path: renameNewPath.trim(),
      });
      Toast.success('已重命名');
      setRenameOpen(false);
      await loadDetail();
      if (selectedPath === renameTarget) {
        setSelectedPath(renameNewPath.trim());
      }
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const handleSaveMeta = async () => {
    try {
      await skillApi.updateSkill({
        space_id,
        skill_id,
        name: editName.trim(),
        slug: editSlug.trim(),
        description: editDesc.trim(),
      });
      Toast.success('元数据已更新并同步至 SKILL.md');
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
      Toast.warning('请先保存当前文件的修改再发布');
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
      Toast.success(`已发布版本 ${resp.version.version}`);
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

  const handleUnpublish = () => {
    Modal.confirm({
      title: '确认下架该 Skill？',
      content:
        '下架后未固定版本号的 Agent 节点将无法继续加载该 Skill，历史版本快照保留。',
      okButtonProps: { type: 'danger' },
      onOk: async () => {
        try {
          await skillApi.unpublishSkill(space_id, skill_id);
          Toast.success('Skill 已下架');
          await loadDetail();
        } catch (e) {
          Toast.error((e as Error).message);
        }
      },
    });
  };

  const handleRestoreVersion = (ver: string) => {
    Modal.confirm({
      title: `恢复版本 ${ver} 到当前草稿？`,
      content: '当前草稿目录下的文件将被该版本快照覆盖。',
      onOk: async () => {
        try {
          await skillApi.restoreVersion(space_id, skill_id, ver);
          Toast.success(`已恢复版本 ${ver} 到草稿`);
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
    return CATEGORY_ORDER.map(c => ({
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
        <Empty title="Skill 不存在或无访问权限" />
      </div>
    );
  }

  const statusMeta = STATUS_TAG[skill.status] ?? STATUS_TAG[1];

  return (
    <div className="h-full w-full flex flex-col coz-bg-primary overflow-hidden">
      {/* Top Header */}
      <div className="px-[20px] py-[12px] border-b border-solid coz-stroke-primary coz-bg-max flex items-center justify-between gap-[12px] shrink-0">
        <div className="flex items-center gap-[12px] min-w-0">
          <Button
            theme="borderless"
            onClick={() => navigate(`/space/${space_id}/skills`)}
          >
            ← 返回
          </Button>
          <div className="min-w-0">
            <div className="flex items-center gap-[8px]">
              <Typography.Title heading={5} className="!m-0 truncate">
                {skill.name}
              </Typography.Title>
              <Tag size="small" color="blue">
                {skill.slug}
              </Tag>
              <Tag size="small" color={statusMeta.color}>
                {statusMeta.text}
              </Tag>
              {skill.latest_version ? (
                <Tag size="small" color="cyan">
                  v{skill.latest_version.replace(/^v/i, '')}
                </Tag>
              ) : null}
              {(skill.referencing_workflows?.length ?? 0) > 0 ? (
                <Tag size="small" color="purple">
                  被 {skill.referencing_workflows?.length} 个工作流引用
                </Tag>
              ) : null}
            </div>
            <div className="text-[12px] coz-fg-dim truncate mt-[2px]">
              {skill.description || '暂无描述'}
            </div>
          </div>
        </div>

        <div className="flex items-center gap-[8px] shrink-0">
          {canEdit ? (
            <Button
              size="small"
              onClick={() => {
                setEditName(skill.name);
                setEditSlug(skill.slug);
                setEditDesc(skill.description);
                setMetaOpen(true);
              }}
            >
              编辑信息
            </Button>
          ) : null}
          <Button size="small" onClick={() => setVersionsOpen(true)}>
            版本历史 ({versions.length})
          </Button>
          <Button
            size="small"
            onClick={() => {
              window.open(
                skillApi.exportSkillUrl(space_id, skill_id),
                '_blank',
              );
            }}
          >
            导出 .zip
          </Button>
          {canEdit && skill.status === 2 ? (
            <Button size="small" type="warning" onClick={handleUnpublish}>
              下架
            </Button>
          ) : null}
          {canEdit ? (
            <Button
              size="small"
              color="hgltplus"
              className="!bg-[#2B5CFF]"
              onClick={() => setPublishOpen(true)}
            >
              发布版本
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
              目录文件 ({files.length})
            </span>
            {canEdit ? (
              <Button
                size="small"
                theme="light"
                onClick={() => {
                  setNewFileDir('references/');
                  setNewFileName('');
                  setNewFileOpen(true);
                }}
              >
                + 新建文件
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
                      暂无文件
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
                                改名
                              </button>
                              <button
                                type="button"
                                className="text-[11px] px-[4px] border-0 bg-transparent cursor-pointer text-red-500"
                                onClick={() => handleDeleteFile(f.path)}
                              >
                                删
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
                  未保存
                </Tag>
              ) : null}
            </div>
            <div className="flex items-center gap-[8px]">
              <Button
                size="small"
                theme={viewMode === 'edit' ? 'solid' : 'borderless'}
                onClick={() => setViewMode('edit')}
              >
                编辑
              </Button>
              <Button
                size="small"
                theme={viewMode === 'preview' ? 'solid' : 'borderless'}
                onClick={() => setViewMode('preview')}
              >
                预览
              </Button>
              {canEdit && !isBinaryFile ? (
                <Button
                  size="small"
                  color="hgltplus"
                  className="!bg-[#2B5CFF]"
                  disabled={!dirty}
                  loading={saving}
                  onClick={handleSaveFile}
                >
                  保存
                </Button>
              ) : null}
            </div>
          </div>

          {selectedPath === 'SKILL.md' && skill.frontmatter ? (
            <div className="px-[16px] py-[8px] border-b border-solid coz-stroke-primary coz-bg-secondary flex flex-wrap items-center gap-[8px] text-[12px]">
              <span className="font-medium coz-fg-secondary">
                Frontmatter 元数据：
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
                title="二进制资源文件"
                description="二进制资产不支持在线文本编辑，可通过「导出 .zip」下载查看。"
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
        title="新建文件"
        confirmLoading={creatingFile}
        onOk={handleCreateFile}
        onCancel={() => setNewFileOpen(false)}
      >
        <div className="flex flex-col gap-[12px]">
          <div>
            <div className="text-[13px] font-medium mb-[4px]">目录</div>
            <Select
              className="w-full"
              value={newFileDir}
              onChange={v => setNewFileDir(String(v))}
              optionList={[
                { label: 'references/（参考文档）', value: 'references/' },
                { label: 'scripts/（辅助脚本）', value: 'scripts/' },
                { label: 'assets/（模板与资源）', value: 'assets/' },
                { label: '根目录', value: '' },
              ]}
            />
          </div>
          <div>
            <div className="text-[13px] font-medium mb-[4px]">文件名</div>
            <Input
              value={newFileName}
              onChange={setNewFileName}
              placeholder="例如：checklist.md 或 validate.py"
            />
          </div>
        </div>
      </Modal>

      {/* Rename File Modal */}
      <Modal
        visible={renameOpen}
        title="重命名 / 移动文件"
        onOk={handleRenameFile}
        onCancel={() => setRenameOpen(false)}
      >
        <div>
          <div className="text-[13px] font-medium mb-[4px]">新相对路径</div>
          <Input value={renameNewPath} onChange={setRenameNewPath} />
        </div>
      </Modal>

      {/* Edit Metadata Modal */}
      <Modal
        visible={metaOpen}
        title="编辑 Skill 元数据"
        onOk={handleSaveMeta}
        onCancel={() => setMetaOpen(false)}
      >
        <div className="flex flex-col gap-[12px]">
          <div>
            <div className="text-[13px] font-medium mb-[4px]">名称</div>
            <Input value={editName} onChange={setEditName} />
          </div>
          <div>
            <div className="text-[13px] font-medium mb-[4px]">Slug</div>
            <Input value={editSlug} onChange={setEditSlug} />
          </div>
          <div>
            <div className="text-[13px] font-medium mb-[4px]">描述</div>
            <TextArea rows={3} value={editDesc} onChange={setEditDesc} />
          </div>
        </div>
      </Modal>

      {/* Publish Version Modal */}
      <Modal
        visible={publishOpen}
        title="发布 Skill 版本"
        okText="发布"
        confirmLoading={publishing}
        onOk={handlePublish}
        onCancel={() => setPublishOpen(false)}
      >
        <div className="flex flex-col gap-[12px]">
          <div>
            <div className="text-[13px] font-medium mb-[4px]">
              版本号（SemVer，留空自动递增）
            </div>
            <Input
              value={pubVersion}
              onChange={setPubVersion}
              placeholder={
                skill.latest_version
                  ? `当前最新 ${skill.latest_version}，留空自动递增`
                  : '1.0.0'
              }
            />
          </div>
          <div>
            <div className="text-[13px] font-medium mb-[4px]">发布说明</div>
            <TextArea
              rows={3}
              value={pubNote}
              onChange={setPubNote}
              placeholder="记录本次版本变更内容"
            />
          </div>
        </div>
      </Modal>

      {/* Version History Modal */}
      <Modal
        visible={versionsOpen}
        title="版本历史"
        width={640}
        footer={null}
        onCancel={() => setVersionsOpen(false)}
      >
        {versions.length === 0 ? (
          <Empty
            title="暂无已发布版本"
            description="点击右上角「发布版本」即可创建不可变快照供 Agent 节点引用。"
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
                      {v.file_count} 个文件 · {formatDateTime(v.created_at)}
                    </span>
                  </div>
                  <div className="text-[13px] mt-[4px]">
                    {v.release_note || '无发布说明'}
                  </div>
                </div>
                <div className="flex items-center gap-[6px] shrink-0">
                  <Button
                    size="small"
                    onClick={() =>
                      window.open(
                        skillApi.exportSkillUrl(space_id, skill_id, v.version),
                        '_blank',
                      )
                    }
                  >
                    导出
                  </Button>
                  {canEdit ? (
                    <Button
                      size="small"
                      theme="light"
                      onClick={() => handleRestoreVersion(v.version)}
                    >
                      恢复到草稿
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
