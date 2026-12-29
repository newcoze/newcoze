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

/* eslint-disable @newcoze-arch/max-line-per-function, max-lines, @typescript-eslint/require-await, @typescript-eslint/consistent-type-assertions */
import { useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { useCallback, useEffect, useRef, useState } from 'react';

import {
  assignGroup,
  GroupNameModal,
  GroupPickerModal,
  KIND_RES_TYPE,
  useResourceGroups,
} from '@newcoze-foundation/space-ui-adapter';
import { useSpaceStore } from '@newcoze-foundation/space-store';
import { useUserInfo } from '@newcoze-arch/foundation-sdk';
import {
  ConnectionFormModal,
  datasourceApi,
  DatasourceInUseError,
  ResourceInUseModal,
  type DatasourceConnection,
  type ReferencingWorkflow,
} from '@newcoze/workspace-base';
import { IconCozIllusAdd } from '@coze-arch/coze-design/illustrations';
import { IconCozPlus } from '@coze-arch/coze-design/icons';
import { Button, Empty, Input, Modal, Toast } from '@coze-arch/coze-design';

import { CreateSkillModal } from '../skill/skill-create-modal';
import { skillApi, SkillInUseError } from '../skill/skill-api';
import { CreateMCPServerModal } from '../mcp/mcp-server-modal';
import { mcpApi, MCPInUseError } from '../mcp/mcp-api';
import { CreateKnowledgeModal } from '../knowledge/external-knowledge-modal';
import { CreateFileBoxModal } from '../filebox/filebox-create-modal';
import { fileboxApi, FileBoxInUseError } from '../filebox/filebox-api';
import {
  ResourceTable,
  StarToggleButton,
  type ResourceListItem,
} from './resource-table';

export type { ResourceListItem };
export { StarToggleButton };

export type ResourceKind =
  | 'workflows'
  | 'chatflows'
  | 'knowledge'
  | 'mcp'
  | 'skills'
  | 'files'
  | 'databases';

type ResourceView = 'all' | 'starred' | 'published' | 'unpublished';

// Suppress toast noise from in-flight requests that fail after logout clears the session cookie.
const isSessionExpiredError = (e: unknown): boolean =>
  /missing session key|invalid or expired session|session not found/i.test(
    (e as Error)?.message || '',
  );

const parseResourceView = (value: string | null): ResourceView =>
  value === 'starred' || value === 'published' || value === 'unpublished'
    ? value
    : 'all';

/**
 * Group filter values accepted by the list endpoint: a numeric group id,
 * "grouped" (belongs to some group) or "ungrouped" (belongs to none).
 */
const parseGroupFilter = (value: string | null): string => {
  if (!value) {
    return '';
  }
  if (value === 'grouped' || value === 'ungrouped') {
    return value;
  }
  return /^\d+$/.test(value) && Number(value) > 0 ? value : '';
};

/**
 * Knowledge source filter values driven by the `sub` query param from the
 * secondary navigation: "0" (built-in) or "1" (external).
 */
const parseKnowledgeSubType = (value: string | null): '' | '0' | '1' =>
  value === '0' || value === '1' ? value : '';

/** Publish state accepted by the list endpoint: 0 all, 2 published, 1 draft. */
const PUBLISH_STATUS_BY_VIEW: Record<ResourceView, number> = {
  all: 0,
  starred: 0,
  published: 2,
  unpublished: 1,
};

const KIND_META: Record<
  ResourceKind,
  {
    title: string;
    subtitle: string;
    createLabel: string;
    hasPublishFilter: boolean;
    detailPath: (spaceId: string, item: ResourceListItem) => string;
  }
> = {
  workflows: {
    title: '工作流',
    subtitle:
      '在画布上用节点串联模型调用与工具调用，形成可复用的自动化流程。发布后可通过 API 触发。',
    createLabel: '新建工作流',
    hasPublishFilter: true,
    detailPath: (sid, it) =>
      `/work_flow?space_id=${sid}&workflow_id=${it.res_id}`,
  },
  chatflows: {
    title: '对话流',
    subtitle:
      '在画布上编排多轮对话流程，由平台管理会话历史，支持流式输出与逐轮调试。',
    createLabel: '新建对话流',
    hasPublishFilter: true,
    detailPath: (sid, it) =>
      `/work_flow?space_id=${sid}&workflow_id=${it.res_id}`,
  },
  knowledge: {
    title: '知识库',
    subtitle:
      '管理自建向量知识库与外部知识库（遵循 Dify 协议）。文档切分并向量化后，供工作流与对话流检索。',
    createLabel: '新建知识库',
    hasPublishFilter: true,
    detailPath: (sid, it) =>
      `/space/${sid}/knowledge/${it.res_id}${it.res_sub_type === 1 ? '?source=external' : ''}`,
  },
  mcp: {
    title: 'MCP',
    subtitle:
      '接入远程 MCP 服务（Streamable HTTP 或 SSE），同步其工具列表，供工作流与大模型调用。',
    createLabel: '接入 MCP',
    hasPublishFilter: false,
    detailPath: (sid, it) => `/space/${sid}/mcp/${it.res_id}`,
  },
  skills: {
    title: 'Skills',
    subtitle:
      '管理供 Agent 节点加载的指令包。一个 Skill 由 SKILL.md、scripts/、references/、assets/ 组成，Agent 按需读取。',
    createLabel: '新建 / 导入 Skill',
    hasPublishFilter: true,
    detailPath: (sid, it) => `/space/${sid}/skills/${it.res_id}`,
  },
  files: {
    title: '文件库',
    subtitle:
      '管理工作空间的只读文件集，支持目录结构、单文件上传与 ZIP 导入。Agent 节点可在沙箱内以 /workspace/<slug> 路径读取。',
    createLabel: '新建文件库',
    hasPublishFilter: false,
    detailPath: (sid, it) => `/space/${sid}/files/${it.res_id}`,
  },
  databases: {
    title: '数据库',
    subtitle:
      '管理外部关系型数据库连接（PostgreSQL / MySQL / SQL Server / Oracle），并勾选允许工作流访问的表。',
    createLabel: '新建连接',
    hasPublishFilter: false,
    detailPath: (sid, it) => `/space/${sid}/database/${it.res_id}`,
  },
};

export const ResourceListPage = ({ kind }: { kind: ResourceKind }) => {
  const { space_id = '' } = useParams();
  const navigate = useNavigate();
  const meta = KIND_META[kind];
  const userInfo = useUserInfo() as { user_id_str?: string } | null;
  const uid = userInfo?.user_id_str || '';
  const spaceRole = useSpaceStore(state => {
    const matched = state.spaceList.find(s => s.id === space_id);
    return (matched as unknown as { role_type?: number })?.role_type;
  });
  const canEdit = spaceRole === 1;

  const [searchParams] = useSearchParams();
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);
  const pageSize = 20;

  // The view filter is driven by the `view` query param, which is also what
  // the secondary navigation highlights. This keeps the two in sync.
  const view = parseResourceView(searchParams.get('view'));
  const starredOnly = view === 'starred';
  const publishStatus = meta.hasPublishFilter
    ? PUBLISH_STATUS_BY_VIEW[view]
    : 0;

  // The group filter is driven by the `group` query param, set by the custom
  // groups in the secondary navigation.
  const groupFilter = parseGroupFilter(searchParams.get('group'));

  // The knowledge source filter is driven by the `sub` query param, set by
  // the source type group in the secondary navigation.
  const subTypeFilter =
    kind === 'knowledge' ? parseKnowledgeSubType(searchParams.get('sub')) : '';

  // Empty state copy reflects the filter that is currently applied.
  const emptyTitle = (() => {
    if (subTypeFilter === '0') {
      return '暂无自建知识库';
    }
    if (subTypeFilter === '1') {
      return '暂无外部知识库';
    }
    if (groupFilter === 'ungrouped') {
      return `暂无未分组${meta.title}`;
    }
    switch (view) {
      case 'starred':
        return '暂无收藏资源';
      case 'published':
        return `暂无已发布${meta.title}`;
      case 'unpublished':
        return `暂无未发布${meta.title}`;
      default:
        return `暂无${meta.title}`;
    }
  })();

  // Custom groups of the current resource type, used by the picker modal and
  // by the group badge shown on each card.
  const {
    groups: customGroups,
    create: createCustomGroup,
    refresh: refreshGroups,
    canCreate,
  } = useResourceGroups(space_id, kind);

  const [groupPickerTarget, setGroupPickerTarget] =
    useState<ResourceListItem | null>(null);
  const [groupCreateOpen, setGroupCreateOpen] = useState(false);

  const [items, setItems] = useState<ResourceListItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);

  const [createOpen, setCreateOpen] = useState(false);
  const [knowledgeCreateOpen, setKnowledgeCreateOpen] = useState(false);
  const [mcpCreateOpen, setMcpCreateOpen] = useState(false);
  const [skillCreateOpen, setSkillCreateOpen] = useState(false);
  const [fileboxCreateOpen, setFileboxCreateOpen] = useState(false);
  const [createName, setCreateName] = useState('');
  const [createDesc, setCreateDesc] = useState('');
  const [creating, setCreating] = useState(false);
  const [dbConnModalOpen, setDbConnModalOpen] = useState(false);
  const [editingConn, setEditingConn] = useState<DatasourceConnection | null>(
    null,
  );
  const [blockedRefs, setBlockedRefs] = useState<ReferencingWorkflow[]>([]);
  const [blockedModalOpen, setBlockedModalOpen] = useState(false);

  // Filters live in the URL query params (driven by the secondary
  // navigation), so switching space / resource type only resets the keyword
  // and the pagination.
  useEffect(() => {
    setKeyword('');
    setPage(1);
  }, [uid, space_id, kind]);

  useEffect(() => {
    setPage(1);
  }, [view, groupFilter, subTypeFilter]);

  const loadList = useCallback(async () => {
    if (!space_id) {
      return;
    }
    setLoading(true);
    try {
      const reqBody: Record<string, unknown> = {
        space_id,
        kind,
        keyword: keyword.trim(),
        publish_status: meta.hasPublishFilter ? publishStatus : 0,
        starred_only: starredOnly,
        group_id: groupFilter,
        page,
        page_size: pageSize,
      };
      if (kind === 'knowledge' && subTypeFilter !== '') {
        reqBody.sub_type = Number(subTypeFilter);
      }
      const res = await fetch('/api/resources/list', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(reqBody),
      });
      const json = await res.json();
      if (!res.ok || json.code !== 0) {
        throw new Error(json.msg || `加载失败 (${res.status})`);
      }
      setItems(json.data?.list || []);
      setTotal(json.data?.total || 0);
    } catch (e) {
      if (!isSessionExpiredError(e)) {
        Toast.error((e as Error).message);
      }
    } finally {
      setLoading(false);
    }
  }, [
    space_id,
    kind,
    keyword,
    publishStatus,
    starredOnly,
    groupFilter,
    subTypeFilter,
    page,
    uid,
    meta.hasPublishFilter,
  ]);

  useEffect(() => {
    loadList();
  }, [loadList]);

  // Reload the list when the custom groups change in the secondary
  // navigation (renamed, deleted or a different resource count), so the group
  // badge on each card never shows stale information.
  const groupsSignature = customGroups
    .map(g => `${g.group_id}:${g.name}:${g.resource_count}`)
    .join('|');
  const prevGroupsSignature = useRef<string | null>(null);
  useEffect(() => {
    if (prevGroupsSignature.current === null) {
      prevGroupsSignature.current = groupsSignature;
      return;
    }
    if (prevGroupsSignature.current !== groupsSignature) {
      prevGroupsSignature.current = groupsSignature;
      loadList();
    }
  }, [groupsSignature, loadList]);

  const toggleStar = async (item: ResourceListItem) => {
    if (!canEdit) {
      Toast.warning('当前为只读成员，无法修改收藏状态');
      return;
    }
    const next = !item.is_starred;
    try {
      const res = await fetch('/api/resource/star', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          space_id,
          res_type: item.res_type,
          res_id: item.res_id,
          is_starred: next,
        }),
      });
      const json = await res.json();
      if (!res.ok || json.code !== 0) {
        throw new Error(json.msg || '操作失败');
      }
      Toast.success(next ? '已收藏' : '已取消收藏');
      loadList();
    } catch (e) {
      if (!isSessionExpiredError(e)) {
        Toast.error((e as Error).message);
      }
    }
  };

  const handleAssignGroup = async (item: ResourceListItem, groupId: string) => {
    if (!canEdit) {
      Toast.warning('当前为只读成员，无法修改资源分组');
      return false;
    }
    try {
      await assignGroup({
        spaceId: space_id,
        resType: KIND_RES_TYPE[kind],
        resId: item.res_id,
        groupId,
      });
      Toast.success(groupId ? '已加入分组' : '已移出分组');
      setGroupPickerTarget(null);
      await Promise.all([loadList(), refreshGroups()]);
      return true;
    } catch (e) {
      if (!isSessionExpiredError(e)) {
        Toast.error((e as Error).message);
      }
      return false;
    }
  };

  const handleOpenItem = async (item: ResourceListItem) => {
    const target = meta.detailPath(space_id, item);
    if (target) {
      navigate(target);
    }
  };

  const handleEditDatabase = async (item: ResourceListItem) => {
    try {
      const resp = await datasourceApi.getConnection(item.res_id);
      setEditingConn(resp.connection);
      setDbConnModalOpen(true);
    } catch (e) {
      if (!isSessionExpiredError(e)) {
        Toast.error((e as Error).message);
      }
    }
  };

  const handleDelete = (item: ResourceListItem) => {
    Modal.confirm({
      title: `确认删除「${item.name}」？`,
      content:
        kind === 'databases'
          ? '删除连接会同时移除已勾选的表配置，外部数据库中的数据不受影响。若该连接仍被工作流引用，删除会被拦截。'
          : kind === 'mcp'
            ? '删除 MCP 服务会同时移除已同步的工具快照。若该服务仍被工作流引用，删除会被拦截。'
            : kind === 'skills'
              ? '删除 Skill 会同时移除其草稿与全部版本配置。若该 Skill 仍被工作流中的 Agent 节点引用，删除会被拦截。'
              : kind === 'files'
                ? '删除文件库会同时移除其文件目录索引。若该文件库仍被工作流中的 Agent 节点引用，删除会被拦截。'
                : '删除后不可恢复。删除前请确认没有工作流或对话流仍在引用该资源。',
      okText: '删除',
      okButtonProps: { type: 'danger' },
      onOk: async () => {
        try {
          if (kind === 'databases') {
            await datasourceApi.deleteConnection(item.res_id);
            Toast.success('已删除');
            loadList();
            return;
          }
          if (kind === 'mcp') {
            await mcpApi.deleteServer(item.res_id);
            Toast.success('已删除');
            loadList();
            return;
          }
          if (kind === 'skills') {
            await skillApi.deleteSkill(space_id, item.res_id);
            Toast.success('已删除');
            loadList();
            return;
          }
          if (kind === 'files') {
            await fileboxApi.deleteBox(space_id, item.res_id);
            Toast.success('已删除');
            loadList();
            return;
          }
          let url = '';
          let body: Record<string, unknown> = {};
          if (kind === 'workflows' || kind === 'chatflows') {
            url = '/api/workflow_api/delete';
            body = { space_id, workflow_id: item.res_id };
          } else if (kind === 'knowledge') {
            url = '/api/knowledge/delete';
            body = { dataset_id: item.res_id };
          }
          const res = await fetch(url, {
            method: 'POST',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(body),
          });
          const json = await res.json();
          if (!res.ok || (typeof json.code === 'number' && json.code !== 0)) {
            throw new Error(json.msg || '删除失败');
          }
          Toast.success('已删除');
          loadList();
        } catch (e) {
          if (
            e instanceof DatasourceInUseError ||
            e instanceof MCPInUseError ||
            e instanceof SkillInUseError ||
            e instanceof FileBoxInUseError
          ) {
            setBlockedRefs(e.referencingWorkflows);
            setBlockedModalOpen(true);
            return;
          }
          if (!isSessionExpiredError(e)) {
            Toast.error((e as Error).message);
          }
        }
      },
    });
  };

  const handleCreate = async () => {
    const name = createName.trim();
    if (!name) {
      Toast.warning('请填写名称');
      return;
    }
    setCreating(true);
    try {
      let url = '';
      let body: Record<string, unknown> = {};
      if (kind === 'workflows' || kind === 'chatflows') {
        url = '/api/workflow_api/create';
        body = {
          space_id,
          name,
          desc: createDesc.trim(),
          icon_uri: 'default_icon/default_workflow_icon.png',
          flow_mode: kind === 'chatflows' ? 3 : 0,
        };
      } else if (kind === 'knowledge') {
        url = '/api/knowledge/create';
        body = {
          space_id,
          name,
          description: createDesc.trim(),
          icon_uri: 'default_icon/default_dataset_icon.png',
        };
      }
      const res = await fetch(url, {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      const json = await res.json();
      if (!res.ok || (typeof json.code === 'number' && json.code !== 0)) {
        throw new Error(json.msg || '创建失败');
      }
      setCreateOpen(false);
      setCreateName('');
      setCreateDesc('');
      Toast.success('创建成功');

      // Jump straight into the new resource's editor / detail page instead of
      // leaving the user on the list page.
      //
      // The create endpoints answer in two different shapes: the workflow /
      // knowledge / database handlers return the id at the top
      // level, while the self built admin endpoints wrap it in `data`.
      const payload = json?.data ?? json ?? {};
      let createdId = '';
      if (kind === 'workflows' || kind === 'chatflows') {
        createdId = payload.workflow_id ?? '';
      } else if (kind === 'knowledge') {
        createdId = payload.dataset_id ?? '';
      }
      if (createdId) {
        const target = meta.detailPath(space_id, {
          res_id: String(createdId),
        } as ResourceListItem);
        if (target) {
          navigate(target);
          return;
        }
      }
      loadList();
    } catch (e) {
      if (!isSessionExpiredError(e)) {
        Toast.error((e as Error).message);
      }
    } finally {
      setCreating(false);
    }
  };

  return (
    <div className="h-full w-full overflow-y-auto p-[24px] flex flex-col gap-[16px]">
      <div className="flex items-center justify-between gap-[16px]">
        <div>
          <h1 className="text-[22px] font-semibold coz-fg-plus m-0">
            {meta.title}
          </h1>
          <p className="text-[13px] coz-fg-secondary mt-[4px] mb-0">
            {meta.subtitle}
            {!canEdit ? '（当前为只读成员：可查看与调试，不能修改）' : ''}
          </p>
        </div>
        <Button
          color="hgltplus"
          className="!bg-[#2B5CFF]"
          icon={<IconCozPlus />}
          disabled={!canEdit}
          onClick={() => {
            if (kind === 'databases') {
              setEditingConn(null);
              setDbConnModalOpen(true);
              return;
            }
            if (kind === 'knowledge') {
              setKnowledgeCreateOpen(true);
              return;
            }
            if (kind === 'mcp') {
              setMcpCreateOpen(true);
              return;
            }
            if (kind === 'skills') {
              setSkillCreateOpen(true);
              return;
            }
            if (kind === 'files') {
              setFileboxCreateOpen(true);
              return;
            }
            setCreateName('');
            setCreateDesc('');
            setCreateOpen(true);
          }}
          data-testid={`create-${kind}-button`}
        >
          {meta.createLabel}
        </Button>
      </div>

      {/* All filters live in the secondary navigation (left), the list only
          keeps the keyword search. The search box keeps a fixed width so the
          refresh button always stays on the same row. */}
      <div className="flex items-center gap-[10px]">
        <div className="w-[260px]">
          <Input
            placeholder={`搜索${meta.title}名称...`}
            value={keyword}
            onChange={v => {
              setKeyword(v);
              setPage(1);
            }}
            showClear
          />
        </div>
        <Button
          theme="borderless"
          onClick={loadList}
          data-testid="resource-refresh-button"
        >
          刷新
        </Button>
      </div>

      {!loading && items.length === 0 ? (
        <div className="flex-1 flex items-center justify-center">
          <Empty
            image={<IconCozIllusAdd width="140" height="140" />}
            title={emptyTitle}
            description={
              canEdit
                ? `点击右上角「${meta.createLabel}」开始创建。`
                : '当前为只读成员，请联系工作空间的编辑成员添加资源。'
            }
          />
        </div>
      ) : (
        <ResourceTable
          items={items}
          loading={loading}
          page={page}
          pageSize={pageSize}
          total={total}
          hasPublishFilter={meta.hasPublishFilter}
          canEdit={canEdit}
          kind={kind}
          onPageChange={setPage}
          onOpenItem={handleOpenItem}
          onToggleStar={toggleStar}
          onOpenGroupPicker={setGroupPickerTarget}
          onEdit={kind === 'databases' ? handleEditDatabase : undefined}
          onDelete={handleDelete}
        />
      )}

      <Modal
        title={meta.createLabel}
        visible={createOpen}
        confirmLoading={creating}
        onCancel={() => setCreateOpen(false)}
        onOk={handleCreate}
        okText="创建"
      >
        <div className="flex flex-col gap-[12px]">
          <div>
            <div className="text-[13px] mb-[4px]">名称 *</div>
            <Input
              value={createName}
              onChange={setCreateName}
              placeholder={`输入${meta.title}名称`}
            />
          </div>
          <div>
            <div className="text-[13px] mb-[4px]">描述</div>
            <Input
              value={createDesc}
              onChange={setCreateDesc}
              placeholder={`说明该${meta.title}的用途，便于后续检索与复用`}
            />
          </div>
        </div>
      </Modal>

      <GroupPickerModal
        visible={Boolean(groupPickerTarget)}
        title={
          groupPickerTarget ? `「${groupPickerTarget.name}」的分组` : '选择分组'
        }
        groups={customGroups.map(g => ({
          group_id: g.group_id,
          name: g.name,
        }))}
        currentGroupId={
          groupPickerTarget && groupPickerTarget.group_id !== '0'
            ? groupPickerTarget.group_id
            : ''
        }
        canCreate={canCreate}
        onCancel={() => setGroupPickerTarget(null)}
        onSelect={groupId => {
          if (!groupPickerTarget) {
            return false;
          }
          return handleAssignGroup(groupPickerTarget, groupId);
        }}
        onCreate={() => {
          setGroupPickerTarget(null);
          setGroupCreateOpen(true);
        }}
      />

      <GroupNameModal
        visible={groupCreateOpen}
        title="新建分组"
        onCancel={() => setGroupCreateOpen(false)}
        onOk={async name => {
          const ok = await createCustomGroup(name);
          if (ok) {
            setGroupCreateOpen(false);
          }
          return ok;
        }}
      />

      {kind === 'knowledge' ? (
        <CreateKnowledgeModal
          visible={knowledgeCreateOpen}
          spaceId={space_id}
          onCancel={() => setKnowledgeCreateOpen(false)}
          onCreated={(datasetId, isExternal) => {
            setKnowledgeCreateOpen(false);
            if (datasetId) {
              navigate(
                `/space/${space_id}/knowledge/${datasetId}${isExternal ? '?source=external' : ''}`,
              );
              return;
            }
            loadList();
          }}
        />
      ) : null}

      {kind === 'mcp' ? (
        <CreateMCPServerModal
          visible={mcpCreateOpen}
          spaceId={space_id}
          onCancel={() => setMcpCreateOpen(false)}
          onCreated={serverId => {
            setMcpCreateOpen(false);
            if (serverId) {
              navigate(`/space/${space_id}/mcp/${serverId}`);
              return;
            }
            loadList();
          }}
        />
      ) : null}

      {kind === 'skills' ? (
        <CreateSkillModal
          visible={skillCreateOpen}
          spaceId={space_id}
          onCancel={() => setSkillCreateOpen(false)}
          onCreated={skillId => {
            setSkillCreateOpen(false);
            if (skillId) {
              navigate(`/space/${space_id}/skills/${skillId}`);
              return;
            }
            loadList();
          }}
        />
      ) : null}

      {kind === 'files' ? (
        <CreateFileBoxModal
          visible={fileboxCreateOpen}
          spaceId={space_id}
          onCancel={() => setFileboxCreateOpen(false)}
          onCreated={boxId => {
            setFileboxCreateOpen(false);
            if (boxId) {
              navigate(`/space/${space_id}/files/${boxId}`);
              return;
            }
            loadList();
          }}
        />
      ) : null}

      {kind === 'databases' ? (
        <ConnectionFormModal
          visible={dbConnModalOpen}
          spaceId={space_id}
          initial={editingConn}
          onCancel={() => {
            setDbConnModalOpen(false);
            setEditingConn(null);
          }}
          onSaved={conn => {
            const wasCreate = !editingConn;
            setDbConnModalOpen(false);
            setEditingConn(null);
            if (wasCreate && conn?.id) {
              navigate(`/space/${space_id}/database/${conn.id}`);
              return;
            }
            loadList();
          }}
        />
      ) : null}

      {kind === 'databases' ||
      kind === 'mcp' ||
      kind === 'skills' ||
      kind === 'files' ? (
        <ResourceInUseModal
          visible={blockedModalOpen}
          title={
            kind === 'mcp'
              ? '无法删除：MCP 服务仍被工作流引用'
              : kind === 'skills'
                ? '无法删除：Skill 仍被工作流引用'
                : kind === 'files'
                  ? '无法删除：文件库仍被工作流引用'
                  : '无法删除：连接仍被工作流引用'
          }
          workflows={blockedRefs}
          onClose={() => setBlockedModalOpen(false)}
        />
      ) : null}
    </div>
  );
};
