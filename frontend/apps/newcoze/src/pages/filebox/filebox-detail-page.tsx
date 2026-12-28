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

/* eslint-disable @newcoze-arch/max-line-per-function, max-lines */
import { useNavigate, useParams } from 'react-router-dom';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

import { useSpaceStore } from '@newcoze-foundation/space-store';
import {
  Button,
  Empty,
  Input,
  InputNumber,
  Modal,
  Progress,
  Tag,
  TextArea,
  Toast,
  Typography,
} from '@coze-arch/coze-design';

import {
  fileboxApi,
  formatFileSize,
  type FileBoxDTO,
  type FileBoxEntryDTO,
} from './filebox-api';

export const FileBoxDetailPage = () => {
  const { space_id = '', box_id = '' } = useParams();
  const navigate = useNavigate();

  const spaceRole = useSpaceStore(state => {
    const matched = state.spaceList.find(s => s.id === space_id);
    return (matched as unknown as { role_type?: number })?.role_type;
  });
  const canEdit = spaceRole === 1;

  const [box, setBox] = useState<FileBoxDTO | null>(null);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState('');
  const [currentDir, setCurrentDir] = useState('');

  const [selectedPath, setSelectedPath] = useState<string>('');
  const [selectedEntry, setSelectedEntry] = useState<FileBoxEntryDTO | null>(
    null,
  );
  const [fileContent, setFileContent] = useState<string>('');
  const [contentLoading, setContentLoading] = useState(false);
  const [contentDirty, setContentDirty] = useState(false);
  const [savingContent, setSavingContent] = useState(false);

  const [uploading, setUploading] = useState(false);
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const zipInputRef = useRef<HTMLInputElement | null>(null);

  // Create inline text file modal
  const [newFileOpen, setNewFileOpen] = useState(false);
  const [newFilePath, setNewFilePath] = useState('');
  const [newFileContent, setNewFileContent] = useState('');

  // Rename modal
  const [renameTarget, setRenameTarget] = useState<{
    path: string;
    isFolder: boolean;
  } | null>(null);
  const [renameNext, setRenameNext] = useState('');

  // Settings modal
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [editName, setEditName] = useState('');
  const [editSlug, setEditSlug] = useState('');
  const [editDesc, setEditDesc] = useState('');
  const [editQuotaMB, setEditQuotaMB] = useState<number>(512);
  const [savingSettings, setSavingSettings] = useState(false);

  const loadDetail = useCallback(async () => {
    if (!space_id || !box_id) {
      return;
    }
    setLoading(true);
    try {
      const resp = await fileboxApi.detail(space_id, box_id);
      setBox(resp.filebox);
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [space_id, box_id]);

  useEffect(() => {
    loadDetail();
  }, [loadDetail]);

  const loadFileContent = useCallback(
    async (entry: FileBoxEntryDTO) => {
      setSelectedPath(entry.path);
      setSelectedEntry(entry);
      setContentDirty(false);
      if (!entry.is_text) {
        setFileContent('');
        return;
      }
      setContentLoading(true);
      try {
        const resp = await fileboxApi.getFileContent(
          space_id,
          box_id,
          entry.path,
        );
        setSelectedEntry(resp.entry);
        setFileContent(resp.content ?? '');
      } catch (e) {
        Toast.error((e as Error).message);
      } finally {
        setContentLoading(false);
      }
    },
    [space_id, box_id],
  );

  const entries = box?.entries ?? [];

  // Derive folders & files visible in current directory (or flat search results).
  const { folders, files } = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (q) {
      return {
        folders: [] as string[],
        files: entries.filter(e => e.path.toLowerCase().includes(q)),
      };
    }
    const prefix = currentDir ? `${currentDir}/` : '';
    const folderSet = new Set<string>();
    const directFiles: FileBoxEntryDTO[] = [];
    for (const e of entries) {
      if (prefix && !e.path.startsWith(prefix)) {
        continue;
      }
      const rest = prefix ? e.path.slice(prefix.length) : e.path;
      const slashIdx = rest.indexOf('/');
      if (slashIdx >= 0) {
        folderSet.add(rest.slice(0, slashIdx));
      } else {
        directFiles.push(e);
      }
    }
    return {
      folders: Array.from(folderSet).sort(),
      files: directFiles,
    };
  }, [entries, currentDir, search]);

  const handleUploadFiles = async (fileList: FileList | null) => {
    if (!fileList || fileList.length === 0) {
      return;
    }
    setUploading(true);
    try {
      await fileboxApi.uploadFiles({
        spaceId: space_id,
        boxId: box_id,
        files: Array.from(fileList),
        dir: currentDir,
      });
      Toast.success(`已上传 ${fileList.length} 个文件`);
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setUploading(false);
      if (fileInputRef.current) {
        fileInputRef.current.value = '';
      }
    }
  };

  const handleImportZip = async (fileList: FileList | null) => {
    const f = fileList?.[0];
    if (!f) {
      return;
    }
    setUploading(true);
    try {
      const resp = await fileboxApi.importZip({
        spaceId: space_id,
        boxId: box_id,
        file: f,
        dir: currentDir,
      });
      Toast.success(`已从 ZIP 安全导入 ${resp.count} 个文件`);
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setUploading(false);
      if (zipInputRef.current) {
        zipInputRef.current.value = '';
      }
    }
  };

  const handleCreateTextFile = async () => {
    const clean = newFilePath.trim().replace(/^\/+/, '');
    if (!clean) {
      Toast.warning('请填写相对文件路径，例如 rules/guide.md');
      return;
    }
    const targetPath =
      currentDir && !clean.includes('/') ? `${currentDir}/${clean}` : clean;
    try {
      const resp = await fileboxApi.upsertText({
        spaceId: space_id,
        boxId: box_id,
        path: targetPath,
        content: newFileContent,
      });
      Toast.success('文件已创建');
      setNewFileOpen(false);
      setNewFilePath('');
      setNewFileContent('');
      await loadDetail();
      if (resp.entry) {
        await loadFileContent(resp.entry);
      }
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const handleSaveTextContent = async () => {
    if (!selectedEntry) {
      return;
    }
    setSavingContent(true);
    try {
      const resp = await fileboxApi.upsertText({
        spaceId: space_id,
        boxId: box_id,
        path: selectedEntry.path,
        content: fileContent,
      });
      setSelectedEntry(resp.entry);
      setContentDirty(false);
      Toast.success('已保存为新的不可变快照版本');
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSavingContent(false);
    }
  };

  const handleRenameConfirm = async () => {
    if (!renameTarget || !renameNext.trim()) {
      return;
    }
    try {
      await fileboxApi.renamePath({
        spaceId: space_id,
        boxId: box_id,
        oldPath: renameTarget.path,
        newPath: renameNext.trim(),
        isFolder: renameTarget.isFolder,
      });
      Toast.success('重命名成功');
      if (selectedPath === renameTarget.path) {
        setSelectedPath(renameNext.trim());
      }
      setRenameTarget(null);
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const handleDeletePath = (targetPath: string, isFolder: boolean) => {
    Modal.confirm({
      title: `确认删除${isFolder ? '目录' : '文件'}「${targetPath}」？`,
      content: isFolder
        ? '将移除该目录下的所有文件条目（不影响正在运行中的 Agent 快照）。'
        : '删除后该文件将从后续 Agent 只读快照中移除。',
      okText: '删除',
      okButtonProps: { type: 'danger' },
      onOk: async () => {
        try {
          await fileboxApi.deletePath({
            spaceId: space_id,
            boxId: box_id,
            path: targetPath,
            isFolder,
          });
          Toast.success('已删除');
          if (
            selectedPath === targetPath ||
            (isFolder && selectedPath.startsWith(`${targetPath}/`))
          ) {
            setSelectedPath('');
            setSelectedEntry(null);
            setFileContent('');
          }
          await loadDetail();
        } catch (e) {
          Toast.error((e as Error).message);
        }
      },
    });
  };

  const openSettings = () => {
    if (!box) {
      return;
    }
    setEditName(box.name);
    setEditSlug(box.slug);
    setEditDesc(box.description);
    setEditQuotaMB(Math.max(10, Math.round(box.quota_bytes / (1024 * 1024))));
    setSettingsOpen(true);
  };

  const handleSaveSettings = async () => {
    setSavingSettings(true);
    try {
      await fileboxApi.update({
        space_id,
        box_id,
        name: editName.trim(),
        slug: editSlug.trim(),
        description: editDesc.trim(),
        quota_bytes: Math.max(10, editQuotaMB) * 1024 * 1024,
      });
      Toast.success('文件库设置已更新');
      setSettingsOpen(false);
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSavingSettings(false);
    }
  };

  const usedPercent =
    box && box.quota_bytes > 0
      ? Math.min(100, Math.round((box.used_bytes / box.quota_bytes) * 100))
      : 0;

  const breadcrumbs = currentDir ? currentDir.split('/') : [];

  return (
    <div className="h-full w-full flex flex-col coz-bg-primary overflow-hidden">
      {/* Top Bar */}
      <div className="px-[20px] py-[14px] border-b border-solid coz-stroke-primary coz-bg-max flex items-center justify-between gap-[16px] shrink-0">
        <div className="flex items-center gap-[12px] min-w-0">
          <Button
            theme="borderless"
            onClick={() => navigate(`/space/${space_id}/files`)}
          >
            ← 返回文件库
          </Button>
          <div className="min-w-0">
            <div className="flex items-center gap-[8px]">
              <span className="text-[16px] font-semibold truncate">
                {box?.name || (loading ? '加载中...' : '文件库')}
              </span>
              {box?.slug ? (
                <Tag color="blue" size="small">
                  /workspace/{box.slug} (只读)
                </Tag>
              ) : null}
              <Tag color="grey" size="small">
                {box?.file_count ?? 0} 个文件
              </Tag>
            </div>
            {box?.description ? (
              <div className="text-[12px] coz-fg-dim truncate mt-[2px]">
                {box.description}
              </div>
            ) : null}
          </div>
        </div>

        <div className="flex items-center gap-[12px] shrink-0">
          {box ? (
            <div className="w-[180px]">
              <div className="flex justify-between text-[11px] coz-fg-dim mb-[2px]">
                <span>已用 {formatFileSize(box.used_bytes)}</span>
                <span>配额 {formatFileSize(box.quota_bytes)}</span>
              </div>
              <Progress percent={usedPercent} size="small" showInfo={false} />
            </div>
          ) : null}
          {canEdit ? <Button onClick={openSettings}>设置</Button> : null}
        </div>
      </div>

      {/* Main Split Workspace */}
      <div className="flex-1 flex min-h-0 overflow-hidden">
        {/* Left: Directory & File Explorer */}
        <div className="w-[360px] shrink-0 border-r border-solid coz-stroke-primary coz-bg-max flex flex-col">
          <div className="p-[12px] border-b border-solid coz-stroke-primary flex flex-col gap-[8px]">
            <Input
              placeholder="搜索文件路径..."
              value={search}
              onChange={setSearch}
              showClear
            />
            {canEdit ? (
              <div className="flex items-center gap-[6px] flex-wrap">
                <Button
                  size="small"
                  color="hgltplus"
                  className="!bg-[#2B5CFF]"
                  loading={uploading}
                  onClick={() => fileInputRef.current?.click()}
                >
                  上传文件
                </Button>
                <Button
                  size="small"
                  loading={uploading}
                  onClick={() => zipInputRef.current?.click()}
                >
                  导入 ZIP
                </Button>
                <Button
                  size="small"
                  onClick={() => {
                    setNewFilePath('');
                    setNewFileContent('');
                    setNewFileOpen(true);
                  }}
                >
                  新建文本
                </Button>
                <input
                  ref={fileInputRef}
                  type="file"
                  multiple
                  className="hidden"
                  onChange={e => handleUploadFiles(e.target.files)}
                />
                <input
                  ref={zipInputRef}
                  type="file"
                  accept=".zip,application/zip"
                  className="hidden"
                  onChange={e => handleImportZip(e.target.files)}
                />
              </div>
            ) : null}
          </div>

          {/* Breadcrumb */}
          {!search ? (
            <div className="px-[12px] py-[8px] border-b border-solid coz-stroke-primary text-[12px] flex items-center gap-[4px] flex-wrap">
              <button
                type="button"
                className="border-0 bg-transparent cursor-pointer text-[#2B5CFF] p-0"
                onClick={() => setCurrentDir('')}
              >
                根目录
              </button>
              {breadcrumbs.map((seg, idx) => {
                const target = breadcrumbs.slice(0, idx + 1).join('/');
                return (
                  <span key={target} className="flex items-center gap-[4px]">
                    <span className="coz-fg-dim">/</span>
                    <button
                      type="button"
                      className="border-0 bg-transparent cursor-pointer text-[#2B5CFF] p-0"
                      onClick={() => setCurrentDir(target)}
                    >
                      {seg}
                    </button>
                  </span>
                );
              })}
            </div>
          ) : null}

          {/* File List */}
          <div className="flex-1 overflow-y-auto p-[8px] flex flex-col gap-[4px]">
            {folders.map(folder => {
              const fullFolder = currentDir
                ? `${currentDir}/${folder}`
                : folder;
              return (
                <div
                  key={fullFolder}
                  onClick={() => setCurrentDir(fullFolder)}
                  className="px-[10px] py-[8px] rounded-[6px] cursor-pointer hover:coz-mg-secondary-hovered flex items-center justify-between gap-[8px]"
                >
                  <div className="flex items-center gap-[8px] min-w-0">
                    <span>📁</span>
                    <span className="text-[13px] font-medium truncate">
                      {folder}
                    </span>
                  </div>
                  {canEdit ? (
                    <div
                      className="flex items-center gap-[4px]"
                      onClick={e => e.stopPropagation()}
                    >
                      <Button
                        size="mini"
                        theme="borderless"
                        onClick={() => {
                          setRenameTarget({ path: fullFolder, isFolder: true });
                          setRenameNext(fullFolder);
                        }}
                      >
                        重命名
                      </Button>
                      <Button
                        size="mini"
                        theme="borderless"
                        type="danger"
                        onClick={() => handleDeletePath(fullFolder, true)}
                      >
                        删除
                      </Button>
                    </div>
                  ) : null}
                </div>
              );
            })}

            {files.map(entry => {
              const displayName = search
                ? entry.path
                : entry.path.split('/').pop() || entry.path;
              const active = selectedPath === entry.path;
              return (
                <div
                  key={entry.id}
                  onClick={() => loadFileContent(entry)}
                  className={[
                    'px-[10px] py-[8px] rounded-[6px] cursor-pointer flex items-center justify-between gap-[8px]',
                    active
                      ? 'bg-[#2B5CFF]/10 text-[#2B5CFF]'
                      : 'hover:coz-mg-secondary-hovered',
                  ].join(' ')}
                >
                  <div className="min-w-0 flex-1">
                    <div className="text-[13px] truncate">
                      {entry.is_text ? '📄 ' : '📦 '}
                      {displayName}
                    </div>
                    <div className="text-[11px] coz-fg-dim">
                      {formatFileSize(entry.size_bytes)}
                    </div>
                  </div>
                  {canEdit ? (
                    <div
                      className="flex items-center gap-[2px] shrink-0"
                      onClick={e => e.stopPropagation()}
                    >
                      <Button
                        size="mini"
                        theme="borderless"
                        onClick={() => {
                          setRenameTarget({
                            path: entry.path,
                            isFolder: false,
                          });
                          setRenameNext(entry.path);
                        }}
                      >
                        移动
                      </Button>
                      <Button
                        size="mini"
                        theme="borderless"
                        type="danger"
                        onClick={() => handleDeletePath(entry.path, false)}
                      >
                        删除
                      </Button>
                    </div>
                  ) : null}
                </div>
              );
            })}

            {!loading && folders.length === 0 && files.length === 0 ? (
              <div className="py-[48px] text-center text-[13px] coz-fg-dim">
                {search ? '无匹配文件' : '当前目录为空，请上传文件或导入 ZIP'}
              </div>
            ) : null}
          </div>
        </div>

        {/* Right: File Preview / Editor */}
        <div className="flex-1 flex flex-col min-w-0 p-[20px] overflow-y-auto">
          {selectedEntry ? (
            <div className="flex flex-col h-full gap-[12px]">
              <div className="flex items-center justify-between gap-[12px] flex-wrap pb-[10px] border-b border-solid coz-stroke-primary">
                <div className="min-w-0">
                  <div className="text-[15px] font-semibold truncate">
                    {selectedEntry.path}
                  </div>
                  <div className="text-[12px] coz-fg-dim mt-[2px] flex items-center gap-[10px] flex-wrap">
                    <span>
                      沙箱只读路径：
                      <Typography.Text
                        copyable
                        className="font-mono text-[12px]"
                      >
                        /workspace/{box?.slug}/{selectedEntry.path}
                      </Typography.Text>
                    </span>
                    <span>
                      大小：{formatFileSize(selectedEntry.size_bytes)}
                    </span>
                    <span className="font-mono">
                      SHA256: {selectedEntry.sha256.slice(0, 12)}…
                    </span>
                  </div>
                </div>
                <div className="flex items-center gap-[8px]">
                  <Button
                    size="small"
                    onClick={() => {
                      window.open(
                        fileboxApi.downloadUrl(
                          space_id,
                          box_id,
                          selectedEntry.path,
                        ),
                        '_blank',
                      );
                    }}
                  >
                    下载文件
                  </Button>
                  {selectedEntry.is_text && canEdit ? (
                    <Button
                      size="small"
                      color="hgltplus"
                      className="!bg-[#2B5CFF]"
                      disabled={!contentDirty}
                      loading={savingContent}
                      onClick={handleSaveTextContent}
                    >
                      保存修改
                    </Button>
                  ) : null}
                </div>
              </div>

              {selectedEntry.is_text ? (
                <TextArea
                  className="flex-1 font-mono text-[13px]"
                  rows={24}
                  disabled={!canEdit || contentLoading}
                  value={contentLoading ? '加载中...' : fileContent}
                  onChange={v => {
                    setFileContent(v);
                    setContentDirty(true);
                  }}
                />
              ) : (
                <div className="flex-1 flex items-center justify-center">
                  <Empty
                    title="二进制文件"
                    description={`类型：${selectedEntry.content_type}，大小：${formatFileSize(selectedEntry.size_bytes)}。Agent 可在沙箱脚本中通过 /workspace/${box?.slug}/${selectedEntry.path} 只读访问此文件。`}
                  />
                </div>
              )}
            </div>
          ) : (
            <div className="flex-1 flex items-center justify-center">
              <Empty
                title="选择左侧文件查看或编辑"
                description="工作空间文件库对 Agent 严格只读：所有文件按 SHA-256 不可变存储，Agent 运行启动时自动锁定只读快照，杜绝并发脏读与误删。"
              />
            </div>
          )}
        </div>
      </div>

      {/* Create Text File Modal */}
      <Modal
        title="新建文本文件"
        visible={newFileOpen}
        onCancel={() => setNewFileOpen(false)}
        onOk={handleCreateTextFile}
        okText="创建"
      >
        <div className="flex flex-col gap-[12px]">
          <div>
            <div className="text-[13px] mb-[4px]">相对文件路径 *</div>
            <Input
              value={newFilePath}
              onChange={setNewFilePath}
              placeholder={
                currentDir
                  ? `例如 rules.md（将创建在 ${currentDir}/ 下）`
                  : '例如 templates/report.md'
              }
            />
          </div>
          <div>
            <div className="text-[13px] mb-[4px]">文件内容</div>
            <TextArea
              rows={8}
              value={newFileContent}
              onChange={setNewFileContent}
              placeholder="输入文本、JSON、CSV 或 Markdown 内容..."
            />
          </div>
        </div>
      </Modal>

      {/* Rename / Move Modal */}
      <Modal
        title={renameTarget?.isFolder ? '重命名目录' : '移动 / 重命名文件'}
        visible={Boolean(renameTarget)}
        onCancel={() => setRenameTarget(null)}
        onOk={handleRenameConfirm}
        okText="确认"
      >
        <div className="flex flex-col gap-[8px]">
          <div className="text-[12px] coz-fg-dim">
            原路径：{renameTarget?.path}
          </div>
          <Input
            value={renameNext}
            onChange={setRenameNext}
            placeholder="输入新的相对路径"
          />
        </div>
      </Modal>

      {/* Settings Modal */}
      <Modal
        title="文件库设置"
        visible={settingsOpen}
        confirmLoading={savingSettings}
        onCancel={() => setSettingsOpen(false)}
        onOk={handleSaveSettings}
        okText="保存"
      >
        <div className="flex flex-col gap-[12px]">
          <div>
            <div className="text-[13px] mb-[4px]">名称 *</div>
            <Input value={editName} onChange={setEditName} />
          </div>
          <div>
            <div className="text-[13px] mb-[4px]">目录标识 (Slug) *</div>
            <Input value={editSlug} onChange={setEditSlug} />
          </div>
          <div>
            <div className="text-[13px] mb-[4px]">用途说明</div>
            <TextArea
              autosize={{ minRows: 2, maxRows: 4 }}
              value={editDesc}
              onChange={setEditDesc}
            />
          </div>
          <div>
            <div className="text-[13px] mb-[4px]">容量配额（MB）</div>
            <InputNumber
              className="w-full"
              min={10}
              max={10240}
              value={editQuotaMB}
              onChange={v => setEditQuotaMB(Number(v) || 512)}
            />
          </div>
        </div>
      </Modal>
    </div>
  );
};
