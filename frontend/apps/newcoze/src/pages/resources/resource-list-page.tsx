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

import { useCallback, useEffect, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';

import {
  Avatar,
  Button,
  Empty,
  Input,
  Modal,
  Pagination,
  Select,
  Switch,
  Toast,
  Typography,
} from '@coze-arch/coze-design';
import { IconCozPlus } from '@coze-arch/coze-design/icons';
import { IconCozIllusAdd } from '@coze-arch/coze-design/illustrations';
import { useUserInfo } from '@newcoze-arch/foundation-sdk';
import { useSpaceStore } from '@newcoze-foundation/space-store';

export type ResourceKind =
  | 'workflows'
  | 'chatflows'
  | 'knowledge'
  | 'plugins'
  | 'prompts'
  | 'databases';

export interface ResourceListItem {
  res_id: string;
  res_type: number;
  res_sub_type: number;
  space_id: string;
  name: string;
  description: string;
  icon_uri: string;
  icon_url: string;
  publish_status: number;
  biz_status: number;
  creator_id: string;
  creator_name: string;
  creator_avatar: string;
  is_starred: boolean;
  starred_at_ms: number;
  starred_by: string;
  created_at: number;
  updated_at: number;
}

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
    subtitle: '编排多步骤工具与模型调用流水线，支持星标置顶与 API 调用。',
    createLabel: '新建工作流',
    hasPublishFilter: true,
    detailPath: (sid, it) => `/work_flow?space_id=${sid}&workflow_id=${it.res_id}`,
  },
  chatflows: {
    title: '对话流',
    subtitle: '面向多轮会话的可视化编排流程，支持会话模板与流式调试。',
    createLabel: '新建对话流',
    hasPublishFilter: true,
    detailPath: (sid, it) => `/work_flow?space_id=${sid}&workflow_id=${it.res_id}`,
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
    subtitle: '管理空间内自定义 HTTP/IDE 插件与工具集。',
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
    subtitle: '管理空间内的结构化数据表，支持工作流读写。',
    createLabel: '新建数据库',
    hasPublishFilter: true,
    detailPath: (sid, it) => `/space/${sid}/database/${it.res_id}`,
  },
};

const getFilterKey = (uid: string, sid: string, kind: ResourceKind) =>
  `workspace-resource-filters:${uid || 'anon'}:${sid}:${kind}`;

export const StarToggleButton = ({
  isStarred,
  disabled,
  onToggle,
}: {
  isStarred: boolean;
  disabled?: boolean;
  onToggle: () => void;
}) => (
  <button
    type="button"
    disabled={disabled}
    title={
      disabled
        ? '只读成员不可修改星标'
        : isStarred
          ? '取消星标（空间内共享）'
          : '添加星标（置顶显示）'
    }
    onClick={e => {
      e.stopPropagation();
      onToggle();
    }}
    className={[
      'w-[28px] h-[28px] rounded-[6px] border-0 bg-transparent flex items-center justify-center text-[16px] transition-colors',
      disabled
        ? 'cursor-not-allowed opacity-40'
        : 'cursor-pointer hover:coz-mg-secondary-hovered',
      isStarred ? 'text-amber-500' : 'coz-fg-dim',
    ].join(' ')}
    data-testid="resource-star-toggle"
  >
    {isStarred ? '★' : '☆'}
  </button>
);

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

  const [keyword, setKeyword] = useState('');
  const [publishStatus, setPublishStatus] = useState<number>(0);
  const [subType, setSubType] = useState<number>(-1);
  const [creatorOnlyMe, setCreatorOnlyMe] = useState(false);
  const [starredOnly, setStarredOnly] = useState(false);
  const [page, setPage] = useState(1);
  const pageSize = 20;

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

  // Restore scoped filter state per user/space/kind
  useEffect(() => {
    try {
      const raw = localStorage.getItem(getFilterKey(uid, space_id, kind));
      if (raw) {
        const parsed = JSON.parse(raw);
        setPublishStatus(Number(parsed.publishStatus) || 0);
        setSubType(
          parsed.subType !== undefined ? Number(parsed.subType) : -1,
        );
        setCreatorOnlyMe(Boolean(parsed.creatorOnlyMe));
        setStarredOnly(Boolean(parsed.starredOnly));
      } else {
        setPublishStatus(0);
        setSubType(-1);
        setCreatorOnlyMe(false);
        setStarredOnly(false);
      }
    } catch {
      // ignore storage errors
    }
    setKeyword('');
    setPage(1);
  }, [uid, space_id, kind]);

  useEffect(() => {
    try {
      localStorage.setItem(
        getFilterKey(uid, space_id, kind),
        JSON.stringify({
          publishStatus,
          subType,
          creatorOnlyMe,
          starredOnly,
        }),
      );
    } catch {
      // ignore storage errors
    }
  }, [uid, space_id, kind, publishStatus, subType, creatorOnlyMe, starredOnly]);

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
          creator_id: creatorOnlyMe && uid ? uid : '',
          starred_only: starredOnly,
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
    creatorOnlyMe,
    starredOnly,
    page,
    uid,
    meta.hasPublishFilter,
    meta.hasSubTypeFilter,
  ]);

  useEffect(() => {
    loadList();
  }, [loadList]);

  const toggleStar = async (item: ResourceListItem) => {
    if (!canEdit) {
      Toast.warning('只读成员无法修改星标');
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
      Toast.success(next ? '已添加星标' : '已取消星标');
      loadList();
    } catch (e) {
      Toast.error((e as Error).message);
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
          let body: Record<string, any> = {};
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
      let body: Record<string, any> = {};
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

      <div className="flex flex-wrap items-center gap-[10px]">
        <Input
          placeholder={`搜索${meta.title}名称...`}
          value={keyword}
          onChange={v => {
            setKeyword(v);
            setPage(1);
          }}
          className="w-[260px]"
          showClear
        />
        {meta.hasPublishFilter ? (
          <Select
            value={publishStatus}
            onChange={v => {
              setPublishStatus(Number(v));
              setPage(1);
            }}
            optionList={[
              { label: '全部状态', value: 0 },
              { label: '已发布', value: 2 },
              { label: '未发布', value: 1 },
            ]}
            className="w-[120px]"
          />
        ) : null}
        {meta.hasSubTypeFilter ? (
          <Select
            value={subType}
            onChange={v => {
              setSubType(Number(v));
              setPage(1);
            }}
            optionList={[
              { label: '全部类型', value: -1 },
              { label: '文本', value: 0 },
              { label: '表格', value: 1 },
              { label: '图片', value: 2 },
            ]}
            className="w-[120px]"
          />
        ) : null}
        <div className="flex items-center gap-[6px] px-[8px]">
          <Switch
            size="small"
            checked={starredOnly}
            onChange={v => {
              setStarredOnly(v);
              setPage(1);
            }}
          />
          <span className="text-[13px] coz-fg-primary">★ 仅看星标</span>
        </div>
        <div className="flex items-center gap-[6px] px-[8px]">
          <Switch
            size="small"
            checked={creatorOnlyMe}
            onChange={v => {
              setCreatorOnlyMe(v);
              setPage(1);
            }}
          />
          <span className="text-[13px] coz-fg-primary">我创建的</span>
        </div>
        <Button onClick={loadList}>刷新</Button>
      </div>

      {!loading && items.length === 0 ? (
        <div className="flex-1 flex items-center justify-center">
          <Empty
            image={<IconCozIllusAdd width="140" height="140" />}
            title={starredOnly ? '暂无星标资源' : `暂无${meta.title}`}
            description={
              canEdit
                ? `点击右上角「${meta.createLabel}」开始创建。`
                : '联系空间编辑成员添加资源。'
            }
          />
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-[14px]">
          {items.map(item => (
            <div
              key={item.res_id}
              onClick={() => handleOpenItem(item)}
              className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary hover:border-[#2B5CFF]/50 transition-colors p-[16px] cursor-pointer flex flex-col gap-[10px]"
            >
              <div className="flex items-start gap-[10px]">
                <Avatar
                  src={item.icon_url}
                  className="w-[40px] h-[40px] rounded-[8px] shrink-0"
                >
                  {(item.name || '?').slice(0, 1).toUpperCase()}
                </Avatar>
                <div className="flex-1 min-w-0">
                  <div className="flex items-center gap-[6px]">
                    <Typography.Text
                      ellipsis={{ showTooltip: true, rows: 1 }}
                      className="font-semibold text-[15px] coz-fg-plus flex-1"
                    >
                      {item.name}
                    </Typography.Text>
                    <StarToggleButton
                      isStarred={item.is_starred}
                      disabled={!canEdit}
                      onToggle={() => toggleStar(item)}
                    />
                  </div>
                  <div className="text-[12px] coz-fg-dim mt-[2px]">
                    {meta.hasPublishFilter
                      ? item.publish_status === 2
                        ? '已发布'
                        : '未发布'
                      : item.creator_name || '空间资源'}
                  </div>
                </div>
              </div>
              <Typography.Paragraph
                ellipsis={{ rows: 2 }}
                className="text-[13px] coz-fg-secondary m-0 min-h-[38px]"
              >
                {item.description || '暂无描述'}
              </Typography.Paragraph>
              <div className="flex items-center justify-between pt-[6px] border-0 border-t-[1px] border-solid coz-stroke-primary text-[12px] coz-fg-dim">
                <span>
                  {item.creator_name || item.creator_id} ·{' '}
                  {new Date(
                    item.updated_at > 1e12
                      ? item.updated_at
                      : item.updated_at * 1000,
                  ).toLocaleDateString('zh-CN')}
                </span>
                {canEdit ? (
                  <Button
                    size="small"
                    color="red"
                    onClick={e => {
                      e.stopPropagation();
                      handleDelete(item);
                    }}
                  >
                    删除
                  </Button>
                ) : null}
              </div>
            </div>
          ))}
        </div>
      )}

      {total > pageSize ? (
        <div className="flex justify-end pt-[8px]">
          <Pagination
            total={total}
            pageSize={pageSize}
            currentPage={page}
            onPageChange={setPage}
          />
        </div>
      ) : null}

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
