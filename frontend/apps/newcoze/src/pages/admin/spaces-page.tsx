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
    title: '工作空间名称',
    render: (_: unknown, r: AdminSpace) => (
      <div>
        <div className="font-medium">{r.name}</div>
        <div className="text-[12px] coz-fg-dim">ID: {r.id}</div>
      </div>
    ),
  },
  { title: '描述', dataIndex: 'description' },
  {
    title: '成员数',
    width: 90,
    render: (_: unknown, r: AdminSpace) => (
      <Tag color="blue" size="small">
        {r.member_count} 人
      </Tag>
    ),
  },
  {
    title: '创建时间',
    width: 170,
    render: (_: unknown, r: AdminSpace) => formatTimestamp(r.created_at),
  },
  {
    title: '操作',
    align: 'left' as const,
    width: 240,
    render: (_: unknown, r: AdminSpace) => (
      <div className="flex items-center gap-[8px]">
        <Button size="small" onClick={() => onManageMembers(r)}>
          管理成员
        </Button>
        <Button
          size="small"
          onClick={() =>
            onEdit({
              id: r.id,
              name: r.name,
              description: r.description,
            })
          }
        >
          编辑
        </Button>
        <Button
          size="small"
          theme="borderless"
          type="danger"
          onClick={() => onDelete(r)}
        >
          删除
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
    title={editSpace?.id ? '编辑工作空间' : '创建工作空间'}
    visible={Boolean(editSpace)}
    onCancel={onCancel}
    onOk={onOk}
    okText="保存"
  >
    <div className="flex flex-col gap-[12px]">
      <div>
        <div className="text-[13px] mb-[4px]">工作空间名称 *</div>
        <Input
          value={editSpace?.name ?? ''}
          onChange={v => onChange(prev => (prev ? { ...prev, name: v } : null))}
        />
      </div>
      <div>
        <div className="text-[13px] mb-[4px]">描述</div>
        <Input
          value={editSpace?.description ?? ''}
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
  const memberOptions = allUsers
    .filter(u => !members.some(m => m.user_id === u.user_id))
    .map(u => ({
      label: `${u.name || u.email} (${u.email})${u.is_admin ? ' · 管理员' : ''}`,
      value: u.user_id,
    }));

  return (
    <Modal
      title={`管理成员：${memberSpace?.name ?? ''}`}
      visible={Boolean(memberSpace)}
      width={680}
      onCancel={onClose}
      footer={null}
    >
      <div className="flex flex-col gap-[12px]">
        <div className="text-[12px] coz-fg-secondary">
          添加、移除成员，或者调整成员的权限
        </div>
        <div className="flex items-center gap-[8px]">
          <Select
            placeholder="选择要加入的用户"
            filter
            value={addUserId || undefined}
            onChange={v => onAddUserChange(String(v))}
            optionList={memberOptions}
            className="flex-1"
          />
          <Select
            value={addRole}
            onChange={v => onAddRoleChange(Number(v))}
            optionList={[
              { label: '编辑权限', value: 1 },
              { label: '只读权限', value: 2 },
            ]}
            className="w-[120px]"
          />
          <Button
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
            添加
          </Button>
        </div>
        <Table
          tableProps={{
            pagination: false,
            rowKey: 'user_id',
            dataSource: members,
            columns: [
              {
                title: '成员',
                render: (_: unknown, r: MemberDraft) => {
                  const u = allUsers.find(x => x.user_id === r.user_id);
                  return u ? `${u.name || u.email} (${u.email})` : r.user_id;
                },
              },
              {
                title: '权限',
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
                    optionList={[
                      { label: '编辑权限', value: 1 },
                      { label: '只读权限', value: 2 },
                    ]}
                  />
                ),
              },
              {
                title: '操作',
                align: 'left',
                width: 80,
                render: (_: unknown, r: { user_id: string }) => (
                  <Button
                    size="small"
                    theme="borderless"
                    type="danger"
                    disabled={memberBusy}
                    onClick={() =>
                      onPushMembers(
                        members.filter(m => m.user_id !== r.user_id),
                      )
                    }
                  >
                    移除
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
    title: `删除工作空间「${sp.name}」？`,
    content:
      '删除工作空间会同时移除所有成员关联，并吊销该工作空间下的全部 API Key。删除前请确认相关资源已备份。',
    okText: '确认删除',
    okButtonProps: { type: 'danger' },
    onOk: async () => {
      try {
        await adminFetch(`/api/admin/spaces/${sp.id}`, { method: 'DELETE' });
        Toast.success('工作空间已删除');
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
      Toast.success('工作空间成员已更新');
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
      Toast.success(editSpace.id ? '工作空间已更新' : '工作空间已创建');
      setEditSpace(null);
      load();
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  return (
    <AdminPageShell
      title="工作空间"
      description="创建与管理工作空间，配置空间成员及其编辑或只读权限。"
      extra={
        <Button
          color="hgltplus"
          className="!bg-[#2B5CFF]"
          onClick={() => setEditSpace({ name: '', description: '' })}
        >
          创建工作空间
        </Button>
      }
    >
      <div className="flex items-center gap-[8px]">
        <div className="w-[280px]">
          <Input
            placeholder="搜索工作空间名称"
            value={keyword}
            onChange={v => {
              setKeyword(v);
              setPage(1);
            }}
            showClear
          />
        </div>
        <Button theme="borderless" onClick={load}>
          刷新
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
