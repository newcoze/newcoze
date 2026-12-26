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

import {
  Button,
  Input,
  Modal,
  Select,
  Switch,
  Table,
  Tag,
  Toast,
} from '@coze-arch/coze-design';

import { adminFetch, type AdminUser, formatTimestamp } from './api';
import { AdminPageShell } from './admin-form-ui';

interface CreateUserFormState {
  email: string;
  password: string;
  name: string;
  locale: string;
  is_admin: boolean;
}

const buildUserColumns = ({
  onToggleAdmin,
  onResetPassword,
  onToggleStatus,
}: {
  onToggleAdmin: (u: AdminUser, next: boolean) => void;
  onResetPassword: (u: AdminUser) => void;
  onToggleStatus: (u: AdminUser) => void;
}) => [
  {
    title: '用户',
    render: (_: unknown, r: AdminUser) => (
      <div>
        <div className="font-medium">{r.name || r.email}</div>
        <div className="text-[12px] coz-fg-dim">{r.email}</div>
      </div>
    ),
  },
  {
    title: '语言',
    dataIndex: 'locale',
    width: 90,
  },
  {
    title: '管理员',
    width: 90,
    render: (_: unknown, r: AdminUser) => (
      <Switch
        size="small"
        checked={r.is_admin}
        onChange={v => onToggleAdmin(r, v)}
      />
    ),
  },
  {
    title: '所属工作空间',
    render: (_: unknown, r: AdminUser) =>
      r.spaces?.length ? (
        <div className="flex flex-wrap gap-[4px]">
          {r.spaces.map(sp => (
            <Tag key={sp.space_id} color="blue" size="small">
              {sp.name} ({sp.role_type === 1 ? '编辑' : '只读'})
            </Tag>
          ))}
        </div>
      ) : (
        <span className="coz-fg-dim text-[12px]">未加入工作空间</span>
      ),
  },
  {
    title: '状态',
    width: 80,
    render: (_: unknown, r: AdminUser) => (
      <Tag color={r.status === 1 ? 'green' : 'red'} size="small">
        {r.status === 1 ? '正常' : '禁用'}
      </Tag>
    ),
  },
  {
    title: '创建时间',
    width: 170,
    render: (_: unknown, r: AdminUser) => formatTimestamp(r.created_at),
  },
  {
    title: '操作',
    align: 'left' as const,
    width: 180,
    render: (_: unknown, r: AdminUser) => (
      <div className="flex items-center gap-[4px]">
        <Button
          size="small"
          theme="borderless"
          onClick={() => onResetPassword(r)}
        >
          重置密码
        </Button>
        <Button
          size="small"
          theme="borderless"
          type={r.status === 1 ? 'danger' : undefined}
          onClick={() => onToggleStatus(r)}
        >
          {r.status === 1 ? '禁用' : '启用'}
        </Button>
      </div>
    ),
  },
];

const CreateUserModal = ({
  visible,
  form,
  onChange,
  onCancel,
  onOk,
}: {
  visible: boolean;
  form: CreateUserFormState;
  onChange: (
    updater: (prev: CreateUserFormState) => CreateUserFormState,
  ) => void;
  onCancel: () => void;
  onOk: () => void;
}) => (
  <Modal
    title="新建用户"
    visible={visible}
    onCancel={onCancel}
    onOk={onOk}
    okText="创建"
  >
    <div className="flex flex-col gap-[12px]">
      <div>
        <div className="text-[13px] mb-[4px]">邮箱 *</div>
        <Input
          value={form.email}
          onChange={v => onChange(f => ({ ...f, email: v }))}
          placeholder="user@example.com"
        />
      </div>
      <div>
        <div className="text-[13px] mb-[4px]">初始密码 *</div>
        <Input
          mode="password"
          value={form.password}
          onChange={v => onChange(f => ({ ...f, password: v }))}
          placeholder="至少 4 位字符"
        />
      </div>
      <div>
        <div className="text-[13px] mb-[4px]">昵称</div>
        <Input
          value={form.name}
          onChange={v => onChange(f => ({ ...f, name: v }))}
          placeholder="显示名称"
        />
      </div>
      <div className="flex items-center gap-[16px]">
        <div>
          <div className="text-[13px] mb-[4px]">默认语言</div>
          <Select
            value={form.locale}
            onChange={v => onChange(f => ({ ...f, locale: String(v) }))}
            optionList={[
              { label: '中文 (zh-CN)', value: 'zh-CN' },
              { label: 'English (en-US)', value: 'en-US' },
            ]}
            className="w-[180px]"
          />
        </div>
        <div className="flex items-center gap-[8px] pt-[18px]">
          <Switch
            checked={form.is_admin}
            onChange={v => onChange(f => ({ ...f, is_admin: v }))}
          />
          <span className="text-[13px]">设为系统管理员</span>
        </div>
      </div>
    </div>
  </Modal>
);

const EMPTY_USER_FORM: CreateUserFormState = {
  email: '',
  password: '',
  name: '',
  locale: 'zh-CN',
  is_admin: false,
};

const useAdminUsers = () => {
  const [list, setList] = useState<AdminUser[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [keyword, setKeyword] = useState('');
  const [loading, setLoading] = useState(false);

  const [createOpen, setCreateOpen] = useState(false);
  const [form, setForm] = useState<CreateUserFormState>(EMPTY_USER_FORM);
  const [resetTarget, setResetTarget] = useState<AdminUser | null>(null);
  const [newPassword, setNewPassword] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const qs = new URLSearchParams({
        page: String(page),
        page_size: '20',
        ...(keyword.trim() ? { keyword: keyword.trim() } : {}),
      });
      const data = await adminFetch<{ list: AdminUser[]; total: number }>(
        `/api/admin/users?${qs.toString()}`,
      );
      setList(data.list || []);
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

  const handleCreate = async () => {
    try {
      await adminFetch('/api/admin/users', {
        method: 'POST',
        body: JSON.stringify(form),
      });
      Toast.success('用户已创建');
      setCreateOpen(false);
      setForm(EMPTY_USER_FORM);
      load();
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const toggleAdmin = async (u: AdminUser, next: boolean) => {
    try {
      await adminFetch(`/api/admin/users/${u.user_id}`, {
        method: 'PUT',
        body: JSON.stringify({ is_admin: next }),
      });
      Toast.success('权限已更新');
      load();
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const toggleStatus = async (u: AdminUser) => {
    const next = u.status === 1 ? 0 : 1;
    try {
      await adminFetch(`/api/admin/users/${u.user_id}/status`, {
        method: 'POST',
        body: JSON.stringify({ status: next }),
      });
      Toast.success(next === 1 ? '已启用用户' : '已禁用用户');
      load();
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const handleResetPassword = async () => {
    if (!resetTarget) {
      return;
    }
    try {
      await adminFetch(
        `/api/admin/users/${resetTarget.user_id}/reset_password`,
        {
          method: 'POST',
          body: JSON.stringify({ password: newPassword }),
        },
      );
      Toast.success('密码已重置');
      setResetTarget(null);
      setNewPassword('');
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  return {
    list,
    total,
    page,
    setPage,
    keyword,
    setKeyword,
    loading,
    createOpen,
    setCreateOpen,
    form,
    setForm,
    resetTarget,
    setResetTarget,
    newPassword,
    setNewPassword,
    load,
    handleCreate,
    toggleAdmin,
    toggleStatus,
    handleResetPassword,
  };
};

export const AdminUsersPage = () => {
  const {
    list,
    total,
    page,
    setPage,
    keyword,
    setKeyword,
    loading,
    createOpen,
    setCreateOpen,
    form,
    setForm,
    resetTarget,
    setResetTarget,
    newPassword,
    setNewPassword,
    load,
    handleCreate,
    toggleAdmin,
    toggleStatus,
    handleResetPassword,
  } = useAdminUsers();

  return (
    <AdminPageShell
      title="用户"
      description="创建与管理平台用户账号，配置管理员权限、启用状态及重置密码。"
      extra={
        <Button
          color="hgltplus"
          className="!bg-[#2B5CFF]"
          onClick={() => setCreateOpen(true)}
        >
          新建用户
        </Button>
      }
    >
      <div className="flex items-center gap-[8px]">
        <div className="w-[280px]">
          <Input
            placeholder="搜索邮箱或昵称"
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
            dataSource: list,
            rowKey: 'user_id',
            pagination: {
              currentPage: page,
              pageSize: 20,
              total,
              onPageChange: setPage,
            },
            columns: buildUserColumns({
              onToggleAdmin: toggleAdmin,
              onResetPassword: u => {
                setResetTarget(u);
                setNewPassword('');
              },
              onToggleStatus: toggleStatus,
            }),
          }}
        />
      </div>

      <CreateUserModal
        visible={createOpen}
        form={form}
        onChange={setForm}
        onCancel={() => setCreateOpen(false)}
        onOk={handleCreate}
      />

      <Modal
        title={`重置密码：${resetTarget?.email ?? ''}`}
        visible={Boolean(resetTarget)}
        onCancel={() => setResetTarget(null)}
        onOk={handleResetPassword}
        okText="确认重置"
      >
        <Input
          mode="password"
          value={newPassword}
          onChange={setNewPassword}
          placeholder="输入新密码（至少 4 位）"
        />
      </Modal>
    </AdminPageShell>
  );
};
