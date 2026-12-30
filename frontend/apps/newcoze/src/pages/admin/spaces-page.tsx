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

import { useCallback, useEffect, useRef, useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import {
  Button,
  Input,
  Modal,
  Select,
  Table,
  Tag,
  Toast,
} from '@coze-arch/coze-design';

import {
  adminFetch,
  type AdminSpace,
  type AdminSpaceMember,
  type AdminUser,
  formatTimestamp,
} from './api';
import { AdminPageShell } from './admin-form-ui';

interface SpaceEditState {
  id?: string;
  name: string;
  description: string;
}

interface MemberDraft {
  user_id: string;
  role_type: number;
}

const buildSpaceColumns = ({
  onManageMembers,
  onEdit,
  onDelete,
}: {
  onManageMembers: (sp: AdminSpace) => void;
  onEdit: (sp: SpaceEditState) => void;
  onDelete: (sp: AdminSpace) => void;
}) => [
  {
    title: tr('工作空间名称', 'Workspace Name'),
    render: (_: unknown, r: AdminSpace) => (
      <div>
        <div className="font-medium">{r.name}</div>
        <div className="text-[12px] coz-fg-dim">ID: {r.id}</div>
      </div>
    ),
  },
  { title: tr('描述', 'Description'), dataIndex: 'description' },
  {
    title: tr('成员数', 'Members'),
    width: 100,
    render: (_: unknown, r: AdminSpace) => (
      <Tag color="blue" size="small">
        {tr(`${r.member_count} 人`, `${r.member_count}`)}
      </Tag>
    ),
  },
  {
    title: tr('创建时间', 'Created At'),
    width: 170,
    render: (_: unknown, r: AdminSpace) => formatTimestamp(r.created_at),
  },
  {
    title: tr('操作', 'Actions'),
    align: 'left' as const,
    width: 260,
    render: (_: unknown, r: AdminSpace) => (
      <div className="flex items-center gap-[8px]">
        <Button color="primary" size="small" onClick={() => onManageMembers(r)}>
          {tr('管理成员', 'Members')}
        </Button>
        <Button
          color="primary"
          size="small"
          onClick={() =>
            onEdit({
              id: r.id,
              name: r.name,
              description: r.description,
            })
          }
        >
          {tr('编辑', 'Edit')}
        </Button>
        <Button color="redhglt" size="small" onClick={() => onDelete(r)}>
          {tr('删除', 'Delete')}
        </Button>
      </div>
    ),
  },
];

const SpaceEditModal = ({
  editSpace,
  onChange,
  onCancel,
  onOk,
}: {
  editSpace: SpaceEditState | null;
  onChange: (
    updater: (prev: SpaceEditState | null) => SpaceEditState | null,
  ) => void;
  onCancel: () => void;
  onOk: () => void;
}) => (
  <Modal
    title={
      editSpace?.id
        ? tr('编辑工作空间', 'Edit Workspace')
        : tr('创建工作空间', 'Create Workspace')
    }
    visible={Boolean(editSpace)}
    onCancel={onCancel}
    onOk={onOk}
    okText={tr('保存', 'Save')}
    cancelText={tr('取消', 'Cancel')}
    okButtonColor="brand"
  >
    <div className="flex flex-col gap-[12px]">
      <div>
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          {tr('工作空间名称 *', 'Workspace Name *')}
        </div>
        <Input
          value={editSpace?.name ?? ''}
          placeholder={tr(
            '例如：订单客服（生产）、内部知识助手（测试）',
            'e.g. Order Support (Prod), Internal Assistant (Staging)',
          )}
          onChange={v => onChange(prev => (prev ? { ...prev, name: v } : null))}
        />
      </div>
      <div>
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          {tr('描述', 'Description')}
        </div>
        <Input
          value={editSpace?.description ?? ''}
          placeholder={tr(
            '说明该空间对应的业务系统、团队或环境边界',
            'Describe the business application, team, or environment scope',
          )}
          onChange={v =>
            onChange(prev => (prev ? { ...prev, description: v } : null))
          }
        />
      </div>
    </div>
  </Modal>
);

const SpaceMembersModal = ({
  memberSpace,
  allUsers,
  members,
  addUserId,
  addRole,
  memberBusy,
  onAddUserChange,
  onAddRoleChange,
  onPushMembers,
  onClose,
}: {
  memberSpace: AdminSpace | null;
  allUsers: AdminUser[];
  members: MemberDraft[];
  addUserId: string;
  addRole: number;
  memberBusy: boolean;
  onAddUserChange: (v: string) => void;
  onAddRoleChange: (v: number) => void;
  onPushMembers: (next: MemberDraft[]) => Promise<boolean>;
  onClose: () => void;
}) => {
  const roleOptions = [
    { label: tr('编辑权限', 'Editor'), value: 1 },
    { label: tr('只读权限', 'Viewer'), value: 2 },
  ];

  const memberOptions = allUsers
    .filter(u => !members.some(m => m.user_id === u.user_id))
    .map(u => ({
      label: `${u.name || u.email} (${u.email})${
        u.is_admin ? tr(' · 管理员', ' · Admin') : ''
      }`,
      value: u.user_id,
    }));

  return (
    <Modal
      title={tr(
        `管理成员：${memberSpace?.name ?? ''}`,
        `Manage Members: ${memberSpace?.name ?? ''}`,
      )}
      visible={Boolean(memberSpace)}
      width={680}
      onCancel={onClose}
      footer={null}
    >
      <div className="flex flex-col gap-[12px]">
        <div className="text-[12px] coz-fg-secondary">
          {tr(
            '配置可进入此空间的控制台成员：编辑权限可编排并发布流程与资源；只读权限仅可查看配置与试运行，适合线上巡检与排查。',
            'Configure console access for this workspace: Editors can build and publish flows and resources; Viewers can inspect configurations and run tests without modifying live resources.',
          )}
        </div>
        <div className="flex items-center gap-[8px]">
          <Select
            placeholder={tr('选择要加入的用户', 'Select user to add')}
            filter
            value={addUserId || undefined}
            onChange={v => onAddUserChange(String(v))}
            optionList={memberOptions}
            className="flex-1"
          />
          <Select
            value={addRole}
            onChange={v => onAddRoleChange(Number(v))}
            optionList={roleOptions}
            className="w-[130px]"
          />
          <Button
            color="primary"
            disabled={!addUserId || memberBusy}
            loading={memberBusy}
            onClick={async () => {
              if (!addUserId) {
                return;
              }
              const ok = await onPushMembers([
                ...members,
                { user_id: addUserId, role_type: addRole },
              ]);
              if (ok) {
                onAddUserChange('');
              }
            }}
          >
            {tr('添加', 'Add')}
          </Button>
        </div>
        <Table
          tableProps={{
            pagination: false,
            rowKey: 'user_id',
            dataSource: members,
            columns: [
              {
                title: tr('成员', 'Member'),
                render: (_: unknown, r: MemberDraft) => {
                  const u = allUsers.find(x => x.user_id === r.user_id);
                  return u ? `${u.name || u.email} (${u.email})` : r.user_id;
                },
              },
              {
                title: tr('权限', 'Role'),
                width: 150,
                render: (_: unknown, r: MemberDraft) => (
                  <Select
                    size="small"
                    disabled={memberBusy}
                    value={r.role_type}
                    onChange={v =>
                      onPushMembers(
                        members.map(m =>
                          m.user_id === r.user_id
                            ? { ...m, role_type: Number(v) }
                            : m,
                        ),
                      )
                    }
                    optionList={roleOptions}
                  />
                ),
              },
              {
                title: tr('操作', 'Actions'),
                align: 'left',
                width: 90,
                render: (_: unknown, r: { user_id: string }) => (
                  <Button
                    color="redhglt"
                    size="small"
                    disabled={memberBusy}
                    onClick={() =>
                      onPushMembers(
                        members.filter(m => m.user_id !== r.user_id),
                      )
                    }
                  >
                    {tr('移除', 'Remove')}
                  </Button>
                ),
              },
            ],
          }}
        />
      </div>
    </Modal>
  );
};

const confirmDeleteSpace = (sp: AdminSpace, onDeleted: () => void) => {
  Modal.confirm({
    title: tr(`删除工作空间「${sp.name}」？`, `Delete workspace "${sp.name}"?`),
    content: tr(
      '删除后将移除所有成员关联，并立即吊销绑定该空间的全部 API Key（线上 SDK 调用将返回 401）。请先确认线上流量已迁移且相关资源已备份。',
      'Deleting this workspace removes all member associations and immediately revokes every API key bound to it (live SDK calls will return HTTP 401). Confirm that traffic has been migrated and resources backed up first.',
    ),
    okText: tr('确认删除', 'Delete'),
    cancelText: tr('取消', 'Cancel'),
    okButtonProps: { color: 'red' },
    onOk: async () => {
      try {
        await adminFetch(`/api/admin/spaces/${sp.id}`, { method: 'DELETE' });
        Toast.success(tr('工作空间已删除', 'Workspace deleted'));
        onDeleted();
      } catch (e) {
        Toast.error((e as Error).message);
      }
    },
  });
};

const useSpaceMembers = (onUpdated: () => void) => {
  const [memberSpace, setMemberSpace] = useState<AdminSpace | null>(null);
  const [allUsers, setAllUsers] = useState<AdminUser[]>([]);
  const [members, setMembers] = useState<MemberDraft[]>([]);
  const [addUserId, setAddUserId] = useState('');
  const [addRole, setAddRole] = useState(1);
  const [memberBusy, setMemberBusy] = useState(false);
  const memberReqId = useRef(0);

  const openMembers = async (sp: AdminSpace) => {
    setMemberSpace(sp);
    try {
      const [mData, uData] = await Promise.all([
        adminFetch<{ list: AdminSpaceMember[] }>(
          `/api/admin/spaces/${sp.id}/members`,
        ),
        adminFetch<{ list: AdminUser[] }>(
          '/api/admin/users?page=1&page_size=200',
        ),
      ]);
      setAllUsers(uData.list || []);
      setMembers(
        (mData.list || []).map(m => ({
          user_id: m.user_id,
          role_type: m.role_type,
        })),
      );
      setAddUserId('');
      setAddRole(1);
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const pushMembers = async (next: MemberDraft[]) => {
    if (!memberSpace) {
      return false;
    }
    const reqId = ++memberReqId.current;
    setMemberBusy(true);
    try {
      await adminFetch(`/api/admin/spaces/${memberSpace.id}/members`, {
        method: 'PUT',
        body: JSON.stringify({ members: next }),
      });
      if (reqId !== memberReqId.current) {
        return false;
      }
      setMembers(next);
      Toast.success(tr('工作空间成员已更新', 'Workspace members updated'));
      onUpdated();
      return true;
    } catch (e) {
      Toast.error((e as Error).message);
      return false;
    } finally {
      if (reqId === memberReqId.current) {
        setMemberBusy(false);
      }
    }
  };

  return {
    memberSpace,
    setMemberSpace,
    allUsers,
    members,
    addUserId,
    setAddUserId,
    addRole,
    setAddRole,
    memberBusy,
    openMembers,
    pushMembers,
  };
};

export const AdminSpacesPage = () => {
  const [spaces, setSpaces] = useState<AdminSpace[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [keyword, setKeyword] = useState('');
  const [loading, setLoading] = useState(false);
  const [editSpace, setEditSpace] = useState<SpaceEditState | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const qs = new URLSearchParams({
        page: String(page),
        page_size: '20',
        ...(keyword.trim() ? { keyword: keyword.trim() } : {}),
      });
      const data = await adminFetch<{ list: AdminSpace[]; total: number }>(
        `/api/admin/spaces?${qs.toString()}`,
      );
      setSpaces(data.list || []);
      setTotal(data.total || 0);
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [page, keyword]);

  useEffect(() => {
    load();
  }, [load]);

  const memberState = useSpaceMembers(load);

  const saveSpace = async () => {
    if (!editSpace) {
      return;
    }
    if (!editSpace.name.trim()) {
      Toast.warning(tr('请填写工作空间名称', 'Please enter a workspace name'));
      return;
    }
    try {
      const url = editSpace.id
        ? `/api/admin/spaces/${editSpace.id}`
        : '/api/admin/spaces';
      await adminFetch(url, {
        method: editSpace.id ? 'PUT' : 'POST',
        body: JSON.stringify({
          name: editSpace.name,
          description: editSpace.description,
        }),
      });
      Toast.success(
        editSpace.id
          ? tr('工作空间已更新', 'Workspace updated')
          : tr('工作空间已创建', 'Workspace created'),
      );
      setEditSpace(null);
      load();
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  return (
    <AdminPageShell
      title={tr('工作空间', 'Workspaces')}
      description={tr(
        '按业务线、项目或环境（如开发 / 生产）隔离工作流、知识库、工具资源与 SDK API Key 的访问边界，并为团队成员分配编辑或只读权限。',
        'Isolate workflows, knowledge bases, tools, and SDK API key boundaries by business line, project, or environment (such as dev / prod), and assign Editor or Viewer roles to team members.',
      )}
      extra={
        <Button
          color="hgltplus"
          className="nc-btn-primary"
          onClick={() => setEditSpace({ name: '', description: '' })}
        >
          {tr('创建工作空间', 'Create Workspace')}
        </Button>
      }
    >
      <div className="flex items-center gap-[8px]">
        <div className="w-[280px]">
          <Input
            placeholder={tr('搜索工作空间名称', 'Search workspace name')}
            value={keyword}
            onChange={v => {
              setKeyword(v);
              setPage(1);
            }}
            showClear
          />
        </div>
        <Button color="secondary" theme="borderless" onClick={load}>
          {tr('刷新', 'Refresh')}
        </Button>
      </div>

      <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[12px]">
        <Table
          tableProps={{
            loading,
            dataSource: spaces,
            rowKey: 'id',
            pagination: {
              currentPage: page,
              pageSize: 20,
              total,
              onPageChange: setPage,
            },
            columns: buildSpaceColumns({
              onManageMembers: memberState.openMembers,
              onEdit: setEditSpace,
              onDelete: sp => confirmDeleteSpace(sp, load),
            }),
          }}
        />
      </div>

      <SpaceEditModal
        editSpace={editSpace}
        onChange={setEditSpace}
        onCancel={() => setEditSpace(null)}
        onOk={saveSpace}
      />

      <SpaceMembersModal
        memberSpace={memberState.memberSpace}
        allUsers={memberState.allUsers}
        members={memberState.members}
        addUserId={memberState.addUserId}
        addRole={memberState.addRole}
        memberBusy={memberState.memberBusy}
        onAddUserChange={memberState.setAddUserId}
        onAddRoleChange={memberState.setAddRole}
        onPushMembers={memberState.pushMembers}
        onClose={() => memberState.setMemberSpace(null)}
      />
    </AdminPageShell>
  );
};
