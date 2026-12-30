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
import { tr } from '@newcoze-arch/i18n';
import { ResourceObjectIcon } from '@newcoze-arch/bot-icons';
import {
  IconCozArrowLeft,
  IconCozInfoCircle,
} from '@coze-arch/coze-design/icons';
import {
  Button,
  Empty,
  IconButton,
  Input,
  InputNumber,
  Modal,
  Progress,
  Tag,
  TextArea,
  Toast,
  Tooltip,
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

  const validateFileboxPath = (rawPath: string): string | null => {
    const clean = rawPath.trim().replace(/^\/+/, '');
    if (!clean) {
      return tr(
        '请填写相对文件路径，例如 rules/guide.md',
        'Please enter a relative file path, e.g. rules/guide.md',
      );
    }
    if (clean.includes('\\') || clean.includes('\0')) {
      return tr(
        '路径不能包含反斜杠或空字符',
        'Path cannot contain backslashes or null characters',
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

  const MAX_FILE_BYTES = 100 * 1024 * 1024;
  const MAX_ZIP_BYTES = 200 * 1024 * 1024;

  const handleUploadFiles = async (fileList: FileList | null) => {
    if (!fileList || fileList.length === 0) {
      return;
    }
    const uploadList = Array.from(fileList);
    const oversized = uploadList.find(f => f.size > MAX_FILE_BYTES);
    if (oversized) {
      Toast.warning(
        tr(
          `文件「${oversized.name}」超过 100 MB 单文件大小限制`,
          `File "${oversized.name}" exceeds the 100 MB single-file limit`,
        ),
      );
      if (fileInputRef.current) {
        fileInputRef.current.value = '';
      }
      return;
    }
    setUploading(true);
    try {
      await fileboxApi.uploadFiles({
        spaceId: space_id,
        boxId: box_id,
        files: uploadList,
        dir: currentDir,
      });
      Toast.success(
        tr(
          `已上传 ${fileList.length} 个文件`,
          `Uploaded ${fileList.length} files`,
        ),
      );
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
    if (f.size > MAX_ZIP_BYTES) {
      Toast.warning(
        tr('ZIP 压缩包不能超过 200 MB', 'ZIP archive cannot exceed 200 MB'),
      );
      if (zipInputRef.current) {
        zipInputRef.current.value = '';
      }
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
      Toast.success(
        tr(
          `已从 ZIP 导入 ${resp.count} 个文件`,
          `Imported ${resp.count} files from ZIP`,
        ),
      );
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
    const pathErr = validateFileboxPath(clean);
    if (pathErr) {
      Toast.warning(pathErr);
      return;
    }
    if (new TextEncoder().encode(newFileContent).length > MAX_FILE_BYTES) {
      Toast.warning(
        tr('文件内容不能超过 100 MB', 'File content cannot exceed 100 MB'),
      );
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
      Toast.success(tr('文件已创建', 'File created'));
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
      Toast.success(
        tr(
          '文件已保存（运行中的调用不受影响，新发起的调用将读取最新内容）',
          'Saved (in-flight calls remain unaffected; new runs will read the updated file)',
        ),
      );
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSavingContent(false);
    }
  };

  const handleRenameConfirm = async () => {
    if (!renameTarget) {
      return;
    }
    const nextPath = renameNext.trim().replace(/^\/+/, '');
    const pathErr = validateFileboxPath(nextPath);
    if (pathErr) {
      Toast.warning(pathErr);
      return;
    }
    if (
      renameTarget.isFolder &&
      (nextPath === renameTarget.path ||
        nextPath.startsWith(`${renameTarget.path}/`))
    ) {
      Toast.warning(
        tr(
          '不能将目录移动到自身或其子目录下',
          'Cannot move a folder into itself or a subfolder',
        ),
      );
      return;
    }
    try {
      await fileboxApi.renamePath({
        spaceId: space_id,
        boxId: box_id,
        oldPath: renameTarget.path,
        newPath: nextPath,
        isFolder: renameTarget.isFolder,
      });
      Toast.success(tr('重命名成功', 'Renamed'));
      if (selectedPath === renameTarget.path) {
        setSelectedPath(nextPath);
      }
      setRenameTarget(null);
      await loadDetail();
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const handleDeletePath = (targetPath: string, isFolder: boolean) => {
    Modal.confirm({
      cancelText: tr('取消', 'Cancel'),
      title: isFolder
        ? tr(
            `确认删除目录「${targetPath}」？`,
            `Delete folder "${targetPath}"?`,
          )
        : tr(`确认删除文件「${targetPath}」？`, `Delete file "${targetPath}"?`),
      content: isFolder
        ? tr(
            '将移除该目录下的所有文件（正在执行中的线上调用不受影响，后续新调用将不再看到这些文件）。',
            'Removes all files under this folder. Currently running requests remain unaffected; subsequent calls will no longer see these files.',
          )
        : tr(
            '删除后后续新发起的 Agent 与脚本调用将不再读取到该文件，正在执行中的请求不受影响。',
            'Subsequent Agent and script runs will no longer see this file; in-flight calls remain unaffected.',
          ),
      okText: tr('删除', 'Delete'),
      okButtonProps: { color: 'red' },
      onOk: async () => {
        try {
          await fileboxApi.deletePath({
            spaceId: space_id,
            boxId: box_id,
            path: targetPath,
            isFolder,
          });
          Toast.success(tr('已删除', 'Deleted'));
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
    const trimmedName = editName.trim();
    if (!trimmedName) {
      Toast.warning(tr('请填写文件库名称', 'Please enter a file library name'));
      return;
    }
    if (new TextEncoder().encode(trimmedName).length > 255) {
      Toast.warning(
        tr(
          '文件库名称不能超过 255 字节',
          'File library name cannot exceed 255 bytes',
        ),
      );
      return;
    }
    const trimmedSlug = editSlug.trim();
    if (trimmedSlug && !/^[a-z0-9][a-z0-9_-]{0,63}$/.test(trimmedSlug)) {
      Toast.warning(
        tr(
          '挂载目录标识须以小写字母或数字开头，仅含小写字母、数字、连字符(-)与下划线(_)，且不超过 64 位',
          'Slug must start with a lowercase letter or digit, contain only lowercase letters, digits, hyphens (-), or underscores (_), and be at most 64 characters',
        ),
      );
      return;
    }
    const nextQuotaBytes = Math.max(10, editQuotaMB) * 1024 * 1024;
    if (box && nextQuotaBytes < box.used_bytes) {
      Toast.warning(
        tr(
          '存储配额不能小于当前已用空间',
          'Storage quota cannot be smaller than currently used space',
        ),
      );
      return;
    }
    setSavingSettings(true);
    try {
      await fileboxApi.update({
        space_id,
        box_id,
        name: trimmedName,
        slug: editSlug.trim(),
        description: editDesc.trim(),
        quota_bytes: Math.max(10, editQuotaMB) * 1024 * 1024,
      });
      Toast.success(tr('文件库设置已更新', 'File library settings updated'));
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
  const updatedTimeLabel = box?.updated_at
    ? new Date(
        box.updated_at > 1e12 ? box.updated_at : box.updated_at * 1000,
      ).toLocaleString()
    : '';

  return (
    <div className="h-full w-full flex flex-col coz-bg-primary overflow-hidden">
      {/* Unified Top Bar */}
      <div className="nc-detail-header h-[64px] px-[24px] border-b border-solid coz-stroke-primary coz-bg-max flex items-center justify-between gap-[16px] shrink-0">
        <div className="flex items-center gap-[8px] min-w-0">
          <IconButton
            icon={<IconCozArrowLeft />}
            color="secondary"
            onClick={() => navigate(`/space/${space_id}/files`)}
          />
          <ResourceObjectIcon
            kind="files"
            iconUri={box?.icon_uri}
            iconUrl={box?.icon_url}
            size={36}
            alt={box?.name}
          />
          <div className="min-w-0 flex flex-col justify-center gap-[4px] pl-[2px]">
            <div className="flex items-center gap-[6px] min-w-0">
              <span className="text-[16px] leading-[22px] font-semibold coz-fg-plus truncate max-w-[300px]">
                {box?.name ||
                  (loading
                    ? tr('加载中...', 'Loading...')
                    : tr('文件库', 'File Library'))}
              </span>
              {box?.description ? (
                <Tooltip content={box.description}>
                  <IconButton
                    icon={<IconCozInfoCircle />}
                    color="secondary"
                    size="mini"
                    className="!w-[20px] !h-[20px] shrink-0"
                  />
                </Tooltip>
              ) : null}
            </div>
            <div className="flex items-center gap-[6px] flex-nowrap">
              {box?.slug ? (
                <Tag color="blue" size="small">
                  /workspace/{box.slug} ({tr('只读', 'Read-only')})
                </Tag>
              ) : null}
              <Tag color="primary" size="small">
                {tr(
                  `${box?.file_count ?? 0} 个文件`,
                  `${box?.file_count ?? 0} files`,
                )}
              </Tag>
              {updatedTimeLabel ? (
                <Tag color="primary" size="small">
                  {tr('更新于 ', 'Updated ')}
                  {updatedTimeLabel}
                </Tag>
              ) : null}
            </div>
          </div>
        </div>

        <div className="flex items-center gap-[12px] shrink-0">
          {box ? (
            <div className="w-[180px]">
              <div className="flex justify-between text-[11px] coz-fg-dim mb-[2px]">
                <span>
                  {tr('已用', 'Used')} {formatFileSize(box.used_bytes)}
                </span>
                <span>
                  {tr('配额', 'Quota')} {formatFileSize(box.quota_bytes)}
                </span>
              </div>
              <Progress percent={usedPercent} size="small" showInfo={false} />
            </div>
          ) : null}
          {canEdit ? (
            <Button size="default" color="primary" onClick={openSettings}>
              {tr('设置', 'Settings')}
            </Button>
          ) : null}
        </div>
      </div>

      {/* Main Split Workspace */}
      <div className="flex-1 flex min-h-0 overflow-hidden">
        {/* Left: Directory & File Explorer */}
        <div className="w-[360px] shrink-0 border-r border-solid coz-stroke-primary coz-bg-max flex flex-col">
          <div className="p-[12px] border-b border-solid coz-stroke-primary flex flex-col gap-[8px]">
            <Input
              placeholder={tr('搜索文件路径...', 'Search file path...')}
              value={search}
              onChange={setSearch}
              showClear
            />
            {canEdit ? (
              <div className="flex items-center gap-[6px] flex-wrap">
                <Button
                  size="small"
                  color="hgltplus"
                  className="nc-btn-primary"
                  loading={uploading}
                  onClick={() => fileInputRef.current?.click()}
                >
                  {tr('上传文件', 'Upload Files')}
                </Button>
                <Button
                  size="small"
                  color="primary"
                  loading={uploading}
                  onClick={() => zipInputRef.current?.click()}
                >
                  {tr('导入 ZIP', 'Import ZIP')}
                </Button>
                <Button
                  size="small"
                  color="primary"
                  onClick={() => {
                    setNewFilePath('');
                    setNewFileContent('');
                    setNewFileOpen(true);
                  }}
                >
                  {tr('新建文本', 'New Text File')}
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
                {tr('根目录', 'Root')}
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
                        color="secondary"
                        size="mini"
                        theme="borderless"
                        onClick={() => {
                          setRenameTarget({ path: fullFolder, isFolder: true });
                          setRenameNext(fullFolder);
                        }}
                      >
                        {tr('重命名', 'Rename')}
                      </Button>
                      <Button
                        color="redhglt"
                        size="mini"
                        onClick={() => handleDeletePath(fullFolder, true)}
                      >
                        {tr('删除', 'Delete')}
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
                        color="secondary"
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
                        {tr('移动', 'Move')}
                      </Button>
                      <Button
                        color="redhglt"
                        size="mini"
                        onClick={() => handleDeletePath(entry.path, false)}
                      >
                        {tr('删除', 'Delete')}
                      </Button>
                    </div>
                  ) : null}
                </div>
              );
            })}

            {!loading && folders.length === 0 && files.length === 0 ? (
              <div className="py-[48px] text-center text-[13px] coz-fg-dim">
                {search
                  ? tr('无匹配文件', 'No matching files')
                  : tr(
                      '当前目录为空，可上传业务模板、规则文件或导入 ZIP',
                      'Directory is empty. Upload files or import a ZIP archive.',
                    )}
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
                      {tr('脚本读取路径：', 'Read-only mount path: ')}
                      <Typography.Text
                        copyable
                        className="font-mono text-[12px]"
                      >
                        /workspace/{box?.slug}/{selectedEntry.path}
                      </Typography.Text>
                    </span>
                    <span>
                      {tr('大小：', 'Size: ')}
                      {formatFileSize(selectedEntry.size_bytes)}
                    </span>
                  </div>
                </div>
                <div className="flex items-center gap-[8px]">
                  <Button
                    color="primary"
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
                    {tr('下载文件', 'Download')}
                  </Button>
                  {selectedEntry.is_text && canEdit ? (
                    <Button
                      size="small"
                      color="hgltplus"
                      className="nc-btn-primary"
                      disabled={!contentDirty}
                      loading={savingContent}
                      onClick={handleSaveTextContent}
                    >
                      {tr('保存修改', 'Save Changes')}
                    </Button>
                  ) : null}
                </div>
              </div>

              {selectedEntry.is_text ? (
                <TextArea
                  className="flex-1 font-mono text-[13px]"
                  rows={24}
                  disabled={!canEdit || contentLoading}
                  value={
                    contentLoading ? tr('加载中...', 'Loading...') : fileContent
                  }
                  onChange={v => {
                    setFileContent(v);
                    setContentDirty(true);
                  }}
                />
              ) : (
                <div className="flex-1 flex items-center justify-center">
                  <Empty
                    title={tr('非文本文件', 'Binary File')}
                    description={tr(
                      `类型：${selectedEntry.content_type}，大小：${formatFileSize(selectedEntry.size_bytes)}。Agent 与代码脚本可在运行时通过 /workspace/${box?.slug}/${selectedEntry.path} 只读读取该文件。`,
                      `Type: ${selectedEntry.content_type}, Size: ${formatFileSize(selectedEntry.size_bytes)}. Agents and scripts can read this file at runtime via /workspace/${box?.slug}/${selectedEntry.path}.`,
                    )}
                  />
                </div>
              )}
            </div>
          ) : (
            <div className="flex-1 flex items-center justify-center">
              <Empty
                title={tr(
                  '选择左侧文件查看或在线编辑',
                  'Select a File on the Left to View or Edit',
                )}
                description={tr(
                  '在此维护业务模板、规范手册或参考数据表。Agent 与代码脚本在运行期间仅能只读访问：即使团队在后台更新文件，正在处理的线上调用仍保持启动时的内容一致，也不会误改或误删共享文件。',
                  'Maintain shared business templates, guidelines, or reference datasets here. Agents and scripts have read-only access at runtime: even if files are updated while live calls are running, in-flight tasks keep a consistent file view and cannot modify or delete shared files.',
                )}
              />
            </div>
          )}
        </div>
      </div>

      {/* Create Text File Modal */}
      <Modal
        title={tr('新建文本文件', 'New Text File')}
        visible={newFileOpen}
        onCancel={() => setNewFileOpen(false)}
        onOk={handleCreateTextFile}
        okText={tr('创建', 'Create')}
        cancelText={tr('取消', 'Cancel')}
        okButtonColor="brand"
      >
        <div className="flex flex-col gap-[12px]">
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('相对文件路径 *', 'Relative File Path *')}
            </div>
            <Input
              value={newFilePath}
              onChange={setNewFilePath}
              placeholder={
                currentDir
                  ? tr(
                      `例如 rules.md（将创建在 ${currentDir}/ 下）`,
                      `e.g. rules.md (created under ${currentDir}/)`,
                    )
                  : tr('例如 templates/report.md', 'e.g. templates/report.md')
              }
            />
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('文件内容', 'File Content')}
            </div>
            <TextArea
              rows={8}
              value={newFileContent}
              onChange={setNewFileContent}
              placeholder={tr(
                '输入文本、JSON、CSV 或 Markdown 内容...',
                'Enter plain text, JSON, CSV, or Markdown content...',
              )}
            />
          </div>
        </div>
      </Modal>

      {/* Rename / Move Modal */}
      <Modal
        title={
          renameTarget?.isFolder
            ? tr('重命名目录', 'Rename Folder')
            : tr('移动 / 重命名文件', 'Move / Rename File')
        }
        visible={Boolean(renameTarget)}
        onCancel={() => setRenameTarget(null)}
        onOk={handleRenameConfirm}
        okText={tr('确认', 'Confirm')}
        cancelText={tr('取消', 'Cancel')}
        okButtonColor="brand"
      >
        <div className="flex flex-col gap-[8px]">
          <div className="text-[12px] coz-fg-dim">
            {tr('原路径：', 'Current path: ')}
            {renameTarget?.path}
          </div>
          <Input
            value={renameNext}
            onChange={setRenameNext}
            placeholder={tr('输入新的相对路径', 'Enter new relative path')}
          />
        </div>
      </Modal>

      {/* Settings Modal */}
      <Modal
        title={tr('文件库设置', 'File Library Settings')}
        visible={settingsOpen}
        confirmLoading={savingSettings}
        onCancel={() => setSettingsOpen(false)}
        onOk={handleSaveSettings}
        okText={tr('保存', 'Save')}
        cancelText={tr('取消', 'Cancel')}
        okButtonColor="brand"
      >
        <div className="flex flex-col gap-[12px]">
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('名称 *', 'Name *')}
            </div>
            <Input value={editName} onChange={setEditName} />
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('挂载目录标识 (Slug) *', 'Mount Slug *')}
            </div>
            <Input value={editSlug} onChange={setEditSlug} />
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('内容与用途说明', 'Purpose & Contents')}
            </div>
            <TextArea
              autosize={{ minRows: 2, maxRows: 4 }}
              value={editDesc}
              onChange={setEditDesc}
            />
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('容量配额（MB）', 'Storage Quota (MB)')}
            </div>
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
