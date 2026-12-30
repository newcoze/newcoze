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
import { tr } from '@newcoze-arch/i18n';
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

interface KindMeta {
  title: string;
  subtitle: string;
  createLabel: string;
  hasPublishFilter: boolean;
  detailPath: (spaceId: string, item: ResourceListItem) => string;
}

const getKindMeta = (kind: ResourceKind): KindMeta => {
  const map: Record<ResourceKind, KindMeta> = {
    workflows: {
      title: tr('工作流', 'Workflows'),
      subtitle: tr(
        '编排信息提取、内容生成、单据审核等单次自动化处理流程。发布上线后，业务系统可通过 SDK 按结构化入参发起同步、异步或流式调用，并获取标准化结果。',
        'Build single-request automation flows for tasks such as data extraction, content generation, and automated review. Once published, your application can invoke them synchronously, asynchronously, or via streaming through the SDK with structured inputs and outputs.',
      ),
      createLabel: tr('新建工作流', 'New Workflow'),
      hasPublishFilter: true,
      detailPath: (sid, it) =>
        `/work_flow?space_id=${sid}&workflow_id=${it.res_id}`,
    },
    chatflows: {
      title: tr('对话流', 'Chatflows'),
      subtitle: tr(
        '编排智能客服、业务助手、交互引导等多轮会话流程。草稿支持逐轮试运行；发布后，业务系统可通过 SDK 传入用户输入与会话标识，流式接收回复并自动衔接上下文。',
        'Build multi-turn conversational flows for customer support, AI assistants, and guided interactions. Test drafts turn by turn; once published, your application can pass user messages and a conversation ID via the SDK to stream replies with managed multi-turn context.',
      ),
      createLabel: tr('新建对话流', 'New Chatflow'),
      hasPublishFilter: true,
      detailPath: (sid, it) =>
        `/work_flow?space_id=${sid}&workflow_id=${it.res_id}`,
    },
    knowledge: {
      title: tr('知识库', 'Knowledge Bases'),
      subtitle: tr(
        '沉淀业务文档、表格、FAQ 或对接企业既有检索服务。既可作为工作流、对话流与 Agent 的回答依据，也可由业务系统通过 SDK 按已发布版本直接检索；编辑草稿不影响线上查询。',
        'Manage business documents, spreadsheets, FAQs, or connect existing enterprise retrieval services. Ground answers in workflows, chatflows, and Agents, or query published versions directly via the SDK—editing drafts never disrupts live traffic.',
      ),
      createLabel: tr('新建知识库', 'New Knowledge Base'),
      hasPublishFilter: true,
      detailPath: (sid, it) =>
        `/space/${sid}/knowledge/${it.res_id}${it.res_sub_type === 1 ? '?source=external' : ''}`,
    },
    mcp: {
      title: 'MCP',
      subtitle: tr(
        '将企业内部业务接口或第三方服务接入为标准工具，让工作流与 Agent 在处理线上请求时能够实时查询业务数据或执行业务操作。',
        'Connect internal business APIs or third-party services as standard tools so workflows and Agents can query live business data or execute real actions while handling requests.',
      ),
      createLabel: tr('接入 MCP', 'Connect MCP'),
      hasPublishFilter: false,
      detailPath: (sid, it) => `/space/${sid}/mcp/${it.res_id}`,
    },
    skills: {
      title: 'Skills',
      subtitle: tr(
        '沉淀特定业务场景的作业规范（SOP）、参考资料与辅助脚本，供 Agent 在执行复杂任务时按需加载复用，避免把大量业务规则堆叠在单条提示词中。',
        'Package domain-specific operating procedures (SOPs), reference docs, and helper scripts that Agents load on demand for complex tasks, keeping prompts clean and reusable across flows.',
      ),
      createLabel: tr('新建 / 导入 Skill', 'New / Import Skill'),
      hasPublishFilter: true,
      detailPath: (sid, it) => `/space/${sid}/skills/${it.res_id}`,
    },
    files: {
      title: tr('文件库', 'File Libraries'),
      subtitle: tr(
        '集中存放业务模板、合规规范、参考底表等共享文件，供 Agent 与代码脚本在运行期间只读读取；线上执行期间文件内容锁定不变，防止并发读写冲突或被误改。',
        'Store shared business templates, compliance specs, and reference files for read-only access by Agents and code scripts; in-flight runs see a consistent file view and cannot accidentally modify or delete shared files.',
      ),
      createLabel: tr('新建文件库', 'New File Library'),
      hasPublishFilter: false,
      detailPath: (sid, it) => `/space/${sid}/files/${it.res_id}`,
    },
    databases: {
      title: tr('数据库', 'Databases'),
      subtitle: tr(
        '连接业务系统的关系型数据库（PostgreSQL / MySQL / SQL Server / Oracle）并按表授权访问范围，让工作流在受控边界内读取业务数据或回写处理结果。',
        'Connect external relational databases (PostgreSQL / MySQL / SQL Server / Oracle) and authorize specific tables so workflows can read live records or write back results within controlled boundaries.',
      ),
      createLabel: tr('新建连接', 'New Connection'),
      hasPublishFilter: false,
      detailPath: (sid, it) => `/space/${sid}/database/${it.res_id}`,
    },
  };
  return map[kind];
};

export const ResourceListPage = ({ kind }: { kind: ResourceKind }) => {
  const { space_id = '' } = useParams();
  const navigate = useNavigate();
  const meta = getKindMeta(kind);
  const userInfo = useUserInfo() as { user_id_str?: string } | null;
  const uid = userInfo?.user_id_str || '';
  const spaceRole = useSpaceStore(state => {
    const matched = state.spaceList.find(s => s.id === space_id);
    return (matched as unknown as { role_type?: number })?.role_type;
  });
  const canEdit = spaceRole === 1;

  const [searchParams, setSearchParams] = useSearchParams();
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

  const hasActiveFilter =
    Boolean(keyword.trim()) ||
    view !== 'all' ||
    Boolean(groupFilter) ||
    Boolean(subTypeFilter);

  const handleResetFilters = () => {
    setKeyword('');
    setPage(1);
    const next = new URLSearchParams(searchParams);
    next.delete('view');
    next.delete('group');
    next.delete('sub');
    setSearchParams(next, { replace: true });
  };

  // Empty state copy reflects the filter that is currently applied.
  const emptyTitle = (() => {
    if (keyword.trim()) {
      return tr('未找到匹配的资源', 'No matching resources');
    }
    if (subTypeFilter === '0') {
      return tr('暂无自建知识库', 'No built-in knowledge bases yet');
    }
    if (subTypeFilter === '1') {
      return tr('暂无外部知识库', 'No external knowledge bases yet');
    }
    if (groupFilter === 'ungrouped') {
      return tr(
        `暂无未分组${meta.title}`,
        `No ungrouped ${meta.title.toLowerCase()}`,
      );
    }
    switch (view) {
      case 'starred':
        return tr('暂无收藏资源', 'No starred resources yet');
      case 'published':
        return tr(
          `暂无已发布${meta.title}`,
          `No published ${meta.title.toLowerCase()} yet`,
        );
      case 'unpublished':
        return tr(
          `暂无未发布${meta.title}`,
          `No draft ${meta.title.toLowerCase()} yet`,
        );
      default:
        return tr(`暂无${meta.title}`, `No ${meta.title.toLowerCase()} yet`);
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
        throw new Error(
          json.msg ||
            tr(`加载失败 (${res.status})`, `Failed to load (${res.status})`),
        );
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
      Toast.warning(
        tr(
          '当前为只读成员，无法修改收藏状态',
          'Read-only members cannot change workspace stars',
        ),
      );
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
        throw new Error(json.msg || tr('操作失败', 'Action failed'));
      }
      Toast.success(
        next ? tr('已收藏', 'Starred') : tr('已取消收藏', 'Star removed'),
      );
      loadList();
    } catch (e) {
      if (!isSessionExpiredError(e)) {
        Toast.error((e as Error).message);
      }
    }
  };

  const handleAssignGroup = async (item: ResourceListItem, groupId: string) => {
    if (!canEdit) {
      Toast.warning(
        tr(
          '当前为只读成员，无法修改资源分组',
          'Read-only members cannot change resource groups',
        ),
      );
      return false;
    }
    try {
      await assignGroup({
        spaceId: space_id,
        resType: KIND_RES_TYPE[kind],
        resId: item.res_id,
        groupId,
      });
      Toast.success(
        groupId
          ? tr('已加入分组', 'Added to group')
          : tr('已移出分组', 'Removed from group'),
      );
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
      cancelText: tr('取消', 'Cancel'),
      title: tr(`确认删除「${item.name}」？`, `Delete "${item.name}"?`),
      content:
        kind === 'databases'
          ? tr(
              '删除此连接将同步移除平台内已授权的表范围（外部业务数据库中的真实数据不受影响）。若线上或草稿工作流仍在引用该连接，系统将拦截删除。',
              'Deleting this connection removes its authorized table list in Newcoze (your external database data is untouched). Deletion is blocked if any draft or published workflow still references it.',
            )
          : kind === 'mcp'
            ? tr(
                '删除此 MCP 服务将移除已同步的工具列表。若线上或草稿工作流、Agent 仍在调用其工具，系统将拦截删除以防线上请求失败。',
                'Deleting this MCP service removes its synced tool catalog. Deletion is blocked if any draft or published workflow or Agent still references its tools.',
              )
            : kind === 'skills'
              ? tr(
                  '删除此 Skill 将移除其草稿与全部历史版本。若仍有工作流中的 Agent 节点引用该 Skill，系统将拦截删除。',
                  'Deleting this Skill removes its draft and all published versions. Deletion is blocked if any Agent node still references it.',
                )
              : kind === 'files'
                ? tr(
                    '删除此文件库将移除其中所有共享文件。若仍有工作流中的 Agent 节点挂载该文件库，系统将拦截删除。',
                    'Deleting this file library removes all shared files inside it. Deletion is blocked if any Agent node still mounts it.',
                  )
                : tr(
                    '删除后不可恢复，线上通过 SDK 对该资源的调用将立即失效。删除前请确认业务系统与关联流程已不再依赖该资源。',
                    'This action cannot be undone, and any live SDK calls targeting this resource will fail immediately. Confirm that no business integrations or flows still depend on it.',
                  ),
      okText: tr('删除', 'Delete'),
      okButtonProps: { color: 'red' },
      onOk: async () => {
        try {
          if (kind === 'databases') {
            await datasourceApi.deleteConnection(item.res_id);
            Toast.success(tr('已删除', 'Deleted'));
            loadList();
            return;
          }
          if (kind === 'mcp') {
            await mcpApi.deleteServer(item.res_id);
            Toast.success(tr('已删除', 'Deleted'));
            loadList();
            return;
          }
          if (kind === 'skills') {
            await skillApi.deleteSkill(space_id, item.res_id);
            Toast.success(tr('已删除', 'Deleted'));
            loadList();
            return;
          }
          if (kind === 'files') {
            await fileboxApi.deleteBox(space_id, item.res_id);
            Toast.success(tr('已删除', 'Deleted'));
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
            throw new Error(json.msg || tr('删除失败', 'Failed to delete'));
          }
          Toast.success(tr('已删除', 'Deleted'));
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
      Toast.warning(tr('请填写名称', 'Please enter a name'));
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
        throw new Error(json.msg || tr('创建失败', 'Failed to create'));
      }
      setCreateOpen(false);
      setCreateName('');
      setCreateDesc('');
      Toast.success(tr('创建成功', 'Created'));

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
    <div className="h-full w-full overflow-y-auto px-[24px] py-[20px] flex flex-col gap-[16px]">
      <div className="flex items-center justify-between gap-[16px]">
        <div>
          <h1 className="text-[22px] font-semibold leading-[30px] coz-fg-plus m-0">
            {meta.title}
          </h1>
          <p className="text-[13px] leading-[20px] coz-fg-secondary mt-[4px] mb-0">
            {meta.subtitle}
            {!canEdit
              ? tr(
                  '（当前为只读成员：可查看编排与试运行调试，不能修改或发布线上版本）',
                  ' (Read-only member: you can inspect and test-run drafts, but cannot edit or publish live versions)',
                )
              : ''}
          </p>
        </div>
        <Button
          color="hgltplus"
          className="nc-btn-primary"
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
        <div className="w-[280px]">
          <Input
            placeholder={tr(
              `搜索${meta.title}名称...`,
              `Search ${meta.title.toLowerCase()}...`,
            )}
            value={keyword}
            onChange={v => {
              setKeyword(v);
              setPage(1);
            }}
            showClear
          />
        </div>
        <Button
          color="secondary"
          theme="borderless"
          onClick={loadList}
          data-testid="resource-refresh-button"
        >
          {tr('刷新', 'Refresh')}
        </Button>
      </div>

      {!loading && items.length === 0 ? (
        <div className="flex-1 flex flex-col items-center justify-center">
          <Empty
            image={<IconCozIllusAdd width="140" height="140" />}
            title={emptyTitle}
            description={
              hasActiveFilter
                ? tr(
                    '当前搜索关键词或筛选条件下没有找到资源，可尝试调整关键词或清空筛选条件。',
                    'No resources match the current search or filters. Try another keyword or clear the filters.',
                  )
                : canEdit
                  ? tr(
                      `点击右上角「${meta.createLabel}」开始创建；编排并发布后即可交由业务端通过 SDK 接入调用。`,
                      `Click "${meta.createLabel}" in the top right to start building. Once published, it can be integrated by your application via the SDK.`,
                    )
                  : tr(
                      '当前为只读成员，请联系工作空间的编辑成员创建并发布资源。',
                      'You have read-only access in this workspace. Contact an editor member to create and publish resources.',
                    )
            }
          />
          {hasActiveFilter ? (
            <Button
              color="primary"
              className="nc-btn-primary mt-[4px]"
              onClick={handleResetFilters}
            >
              {tr('清空筛选条件', 'Clear filters')}
            </Button>
          ) : null}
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
        width={560}
        confirmLoading={creating}
        onCancel={() => setCreateOpen(false)}
        onOk={handleCreate}
        okText={tr('创建', 'Create')}
        cancelText={tr('取消', 'Cancel')}
        okButtonColor="brand"
      >
        <div className="flex flex-col gap-[14px]">
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('名称 *', 'Name *')}
            </div>
            <Input
              value={createName}
              onChange={setCreateName}
              placeholder={tr(
                `输入${meta.title}名称`,
                `Enter a name for this ${meta.title.toLowerCase()}`,
              )}
            />
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('业务用途说明', 'Business Description')}
            </div>
            <Input
              value={createDesc}
              onChange={setCreateDesc}
              placeholder={tr(
                `说明该${meta.title}解决的业务场景；发布后也会在 SDK 资源查询结果中展示，便于研发侧核对`,
                `Describe the business scenario; also returned in SDK discovery responses so engineers can identify it`,
              )}
            />
          </div>
        </div>
      </Modal>

      <GroupPickerModal
        visible={Boolean(groupPickerTarget)}
        title={
          groupPickerTarget
            ? tr(
                `「${groupPickerTarget.name}」的分组`,
                `Group for "${groupPickerTarget.name}"`,
              )
            : tr('选择分组', 'Select Group')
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
        title={tr('新建分组', 'New Group')}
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
              ? tr(
                  '无法删除：该 MCP 服务仍被流程引用',
                  'Cannot Delete: MCP Service Still Referenced',
                )
              : kind === 'skills'
                ? tr(
                    '无法删除：该 Skill 仍被流程引用',
                    'Cannot Delete: Skill Still Referenced',
                  )
                : kind === 'files'
                  ? tr(
                      '无法删除：该文件库仍被流程引用',
                      'Cannot Delete: File Library Still Referenced',
                    )
                  : tr(
                      '无法删除：该数据库连接仍被流程引用',
                      'Cannot Delete: Database Connection Still Referenced',
                    )
          }
          workflows={blockedRefs}
          onClose={() => setBlockedModalOpen(false)}
        />
      ) : null}
    </div>
  );
};
