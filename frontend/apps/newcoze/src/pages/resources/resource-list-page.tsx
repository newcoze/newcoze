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
import { IconCozIllusAdd } from '@coze-arch/coze-design/illustrations';
import { IconCozPlus } from '@coze-arch/coze-design/icons';
import {
  Button,
  Empty,
  Input,
  Modal,
  Select,
  Toast,
} from '@coze-arch/coze-design';

import {
  ResourceTable,
  StarToggleButton,
  type ResourceListItem,
} from './resource-table';

export type { ResourceListItem };
export { StarToggleButton };

export type ResourceKind =
  'workflows' | 'chatflows' | 'knowledge' | 'plugins' | 'prompts' | 'databases';

type ResourceView = 'all' | 'starred' | 'published' | 'unpublished';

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
    hasSubTypeFilter?: boolean;
    detailPath: (spaceId: string, item: ResourceListItem) => string;
  }
> = {
  workflows: {
    title: '工作流',
    subtitle: '编排多步骤工具与模型调用流水线，支持收藏置顶与 API 调用。',
    createLabel: '新建工作流',
    hasPublishFilter: true,
    detailPath: (sid, it) =>
      `/work_flow?space_id=${sid}&workflow_id=${it.res_id}`,
  },
  chatflows: {
    title: '对话流',
    subtitle: '面向多轮会话的可视化编排流程，支持会话模板与流式调试。',
    createLabel: '新建对话流',
    hasPublishFilter: true,
    detailPath: (sid, it) =>
      `/work_flow?space_id=${sid}&workflow_id=${it.res_id}`,
  },
  knowledge: {
    title: '知识库',
    subtitle: '管理文本、表格与图片向量知识库，供工作流与对话流检索。',
    createLabel: '新建知识库',
    hasPublishFilter: false,
    hasSubTypeFilter: true,
    detailPath: (sid, it) => `/space/${sid}/knowledge/${it.res_id}`,
  },
  plugins: {
    title: '插件',
    subtitle: '管理工作空间内自定义 HTTP/IDE 插件与工具集。',
    createLabel: '新建插件',
    hasPublishFilter: true,
    detailPath: (sid, it) => `/space/${sid}/plugin/${it.res_id}`,
  },
  prompts: {
    title: '提示词',
    subtitle: '沉淀可复用的系统提示词模板，提升编排效率。',
    createLabel: '新建提示词',
    hasPublishFilter: false,
    detailPath: () => '',
  },
  databases: {
    title: '数据库',
    subtitle: '管理工作空间内的结构化数据表，支持工作流读写。',
    createLabel: '新建数据库',
    hasPublishFilter: true,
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

  // The sub type filter is driven by the `sub` query param, set by the
  // secondary navigation as well.
  const subTypeRaw = searchParams.get('sub');
  const subType =
    subTypeRaw !== null && /^\d+$/.test(subTypeRaw) ? Number(subTypeRaw) : -1;

  // Empty state copy reflects the filter that is currently applied.
  const emptyTitle = (() => {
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
  const [createName, setCreateName] = useState('');
  const [createDesc, setCreateDesc] = useState('');
  const [createSubType, setCreateSubType] = useState(0);
  const [creating, setCreating] = useState(false);

  const [promptEdit, setPromptEdit] = useState<{
    id?: string;
    name: string;
    description: string;
    prompt_text: string;
  } | null>(null);

  // Filters live in the URL query params (driven by the secondary
  // navigation), so switching space / resource type only resets the keyword
  // and the pagination.
  useEffect(() => {
    setKeyword('');
    setPage(1);
  }, [uid, space_id, kind]);

  const loadList = useCallback(async () => {
    if (!space_id) {
      return;
    }
    setLoading(true);
    try {
      const res = await fetch('/api/resources/list', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          space_id,
          kind,
          keyword: keyword.trim(),
          publish_status: meta.hasPublishFilter ? publishStatus : 0,
          sub_type: meta.hasSubTypeFilter && subType >= 0 ? subType : null,
          starred_only: starredOnly,
          group_id: groupFilter,
          page,
          page_size: pageSize,
        }),
      });
      const json = await res.json();
      if (!res.ok || json.code !== 0) {
        throw new Error(json.msg || `加载失败 (${res.status})`);
      }
      setItems(json.data?.list || []);
      setTotal(json.data?.total || 0);
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [
    space_id,
    kind,
    keyword,
    publishStatus,
    subType,
    starredOnly,
    groupFilter,
    page,
    uid,
    meta.hasPublishFilter,
    meta.hasSubTypeFilter,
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
      Toast.warning('只读成员无法修改收藏');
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
      Toast.error((e as Error).message);
    }
  };

  const handleAssignGroup = async (item: ResourceListItem, groupId: string) => {
    if (!canEdit) {
      Toast.warning('只读成员无法修改资源分组');
      return false;
    }
    try {
      await assignGroup(space_id, KIND_RES_TYPE[kind], item.res_id, groupId);
      Toast.success(groupId ? '已加入分组' : '已移出分组');
      setGroupPickerTarget(null);
      await Promise.all([loadList(), refreshGroups()]);
      return true;
    } catch (e) {
      Toast.error((e as Error).message);
      return false;
    }
  };

  const handleOpenItem = async (item: ResourceListItem) => {
    if (kind === 'prompts') {
      try {
        const res = await fetch(
          `/api/playground_api/get_prompt_resource_info?prompt_resource_id=${encodeURIComponent(item.res_id)}`,
          {
            method: 'GET',
            credentials: 'include',
          },
        );
        const json = await res.json();
        if (!res.ok || (typeof json.code === 'number' && json.code !== 0)) {
          throw new Error(json.msg || '获取提示词失败');
        }
        const data = json?.data;
        setPromptEdit({
          id: item.res_id,
          name: data?.name || item.name,
          description: data?.description || item.description,
          prompt_text: data?.prompt_text || '',
        });
      } catch (e) {
        Toast.error((e as Error).message);
      }
      return;
    }
    const target = meta.detailPath(space_id, item);
    if (target) {
      navigate(target);
    }
  };

  const handleDelete = (item: ResourceListItem) => {
    Modal.confirm({
      title: `确认删除「${item.name}」？`,
      content: '删除后不可恢复，请确认无其他工作流依赖此资源。',
      okText: '删除',
      okButtonProps: { type: 'danger' },
      onOk: async () => {
        try {
          let url = '';
          let body: Record<string, unknown> = {};
          if (kind === 'workflows' || kind === 'chatflows') {
            url = '/api/workflow_api/delete';
            body = { space_id, workflow_id: item.res_id };
          } else if (kind === 'knowledge') {
            url = '/api/knowledge/delete';
            body = { dataset_id: item.res_id };
          } else if (kind === 'plugins') {
            url = '/api/plugin_api/del_plugin';
            body = { plugin_id: item.res_id };
          } else if (kind === 'prompts') {
            url = '/api/playground_api/delete_prompt_resource';
            body = { prompt_resource_id: item.res_id };
          } else if (kind === 'databases') {
            url = '/api/memory/database/delete';
            body = { id: item.res_id };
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
          Toast.error((e as Error).message);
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
          format_type: createSubType,
        };
      } else if (kind === 'plugins') {
        url = '/api/plugin_api/register_plugin_meta';
        body = {
          space_id,
          name,
          desc: createDesc.trim() || name,
          icon: { uri: 'default_icon/plugin_default_icon.png' },
          auth_type: 0,
          plugin_type: 1,
        };
      } else if (kind === 'databases') {
        url = '/api/memory/database/add';
        body = {
          space_id,
          table_name: name,
          table_desc: createDesc.trim(),
          icon_uri: 'default_icon/default_database_icon.png',
          field_list: [],
          rw_mode: 1,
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
      loadList();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setCreating(false);
    }
  };

  const handleSavePrompt = async () => {
    if (!promptEdit || !promptEdit.name.trim()) {
      Toast.warning('请填写提示词名称');
      return;
    }
    try {
      const res = await fetch('/api/playground_api/upsert_prompt_resource', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          prompt: {
            id: promptEdit.id || undefined,
            space_id,
            name: promptEdit.name.trim(),
            description: promptEdit.description.trim(),
            prompt_text: promptEdit.prompt_text,
          },
        }),
      });
      const json = await res.json();
      if (!res.ok || (typeof json.code === 'number' && json.code !== 0)) {
        throw new Error(json.msg || '保存失败');
      }
      setPromptEdit(null);
      Toast.success('提示词已保存');
      loadList();
    } catch (e) {
      Toast.error((e as Error).message);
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
            {!canEdit ? '（当前为只读成员，仅可查看与调试）' : ''}
          </p>
        </div>
        <Button
          color="hgltplus"
          className="!bg-[#2B5CFF]"
          icon={<IconCozPlus />}
          disabled={!canEdit}
          onClick={() => {
            if (kind === 'prompts') {
              setPromptEdit({ name: '', description: '', prompt_text: '' });
            } else {
              setCreateName('');
              setCreateDesc('');
              setCreateSubType(0);
              setCreateOpen(true);
            }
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
                : '联系工作空间编辑成员添加资源。'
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
          onPageChange={setPage}
          onOpenItem={handleOpenItem}
          onToggleStar={toggleStar}
          onOpenGroupPicker={setGroupPickerTarget}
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
              placeholder="简要描述用途"
            />
          </div>
          {kind === 'knowledge' ? (
            <div>
              <div className="text-[13px] mb-[4px]">类型</div>
              <Select
                value={createSubType}
                onChange={v => setCreateSubType(Number(v))}
                optionList={[
                  { label: '文本', value: 0 },
                  { label: '表格', value: 1 },
                  { label: '图片', value: 2 },
                ]}
                className="w-full"
              />
            </div>
          ) : null}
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

      <Modal
        title={promptEdit?.id ? '编辑提示词' : '新建提示词'}
        visible={Boolean(promptEdit)}
        onCancel={() => setPromptEdit(null)}
        onOk={handleSavePrompt}
        okText={canEdit ? '保存' : '关闭'}
        okButtonProps={!canEdit ? { disabled: true } : undefined}
        width={640}
      >
        {promptEdit ? (
          <div className="flex flex-col gap-[12px]">
            <div>
              <div className="text-[13px] mb-[4px]">名称 *</div>
              <Input
                disabled={!canEdit}
                value={promptEdit.name}
                onChange={v =>
                  setPromptEdit(p => (p ? { ...p, name: v } : null))
                }
              />
            </div>
            <div>
              <div className="text-[13px] mb-[4px]">描述</div>
              <Input
                disabled={!canEdit}
                value={promptEdit.description}
                onChange={v =>
                  setPromptEdit(p => (p ? { ...p, description: v } : null))
                }
              />
            </div>
            <div>
              <div className="text-[13px] mb-[4px]">提示词内容</div>
              <textarea
                disabled={!canEdit}
                value={promptEdit.prompt_text}
                onChange={e =>
                  setPromptEdit(p =>
                    p ? { ...p, prompt_text: e.target.value } : null,
                  )
                }
                rows={10}
                className="w-full rounded-[8px] border border-solid coz-stroke-primary p-[10px] text-[13px] resize-y"
              />
            </div>
          </div>
        ) : null}
      </Modal>
    </div>
  );
};
