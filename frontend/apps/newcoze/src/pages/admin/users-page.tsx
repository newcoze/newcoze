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

import { tr } from '@newcoze-arch/i18n';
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
import { isValidEmail } from './validators';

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
    title: tr('用户', 'User'),
    render: (_: unknown, r: AdminUser) => (
      <div>
        <div className="font-medium">{r.name || r.email}</div>
        <div className="text-[12px] coz-fg-dim">{r.email}</div>
      </div>
    ),
  },
  {
    title: tr('语言', 'Language'),
    dataIndex: 'locale',
    width: 90,
  },
  {
    title: tr('管理员', 'Admin'),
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
    title: tr('所属工作空间', 'Workspaces'),
    render: (_: unknown, r: AdminUser) =>
      r.spaces?.length ? (
        <div className="flex flex-wrap gap-[4px]">
          {r.spaces.map(sp => (
            <Tag key={sp.space_id} color="blue" size="small">
              {sp.name} (
              {sp.role_type === 1 ? tr('编辑', 'Editor') : tr('只读', 'Viewer')}
              )
            </Tag>
          ))}
        </div>
      ) : (
        <span className="coz-fg-dim text-[12px]">
          {tr('未加入工作空间', 'No workspace assigned')}
        </span>
      ),
  },
  {
    title: tr('状态', 'Status'),
    width: 85,
    render: (_: unknown, r: AdminUser) => (
      <Tag color={r.status === 1 ? 'green' : 'red'} size="small">
        {r.status === 1 ? tr('正常', 'Active') : tr('禁用', 'Disabled')}
      </Tag>
    ),
  },
  {
    title: tr('创建时间', 'Created At'),
    width: 170,
    render: (_: unknown, r: AdminUser) => formatTimestamp(r.created_at),
  },
  {
    title: tr('操作', 'Actions'),
    align: 'left' as const,
    width: 210,
    render: (_: unknown, r: AdminUser) => (
      <div className="flex items-center gap-[4px]">
        <Button
          color="secondary"
          size="small"
          theme="borderless"
          onClick={() => onResetPassword(r)}
        >
          {tr('重置密码', 'Reset Password')}
        </Button>
        <Button
          color="secondary"
          size="small"
          theme="borderless"
          type={r.status === 1 ? 'danger' : undefined}
          onClick={() => onToggleStatus(r)}
        >
          {r.status === 1 ? tr('禁用', 'Disable') : tr('启用', 'Enable')}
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
    title={tr('新建控制台用户', 'Create Console User')}
    visible={visible}
    onCancel={onCancel}
    onOk={onOk}
    okText={tr('创建', 'Create')}
    cancelText={tr('取消', 'Cancel')}
    okButtonColor="brand"
  >
    <div className="flex flex-col gap-[12px]">
      <div>
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          {tr('登录邮箱 *', 'Email *')}
        </div>
        <Input
          value={form.email}
          onChange={v => onChange(f => ({ ...f, email: v }))}
          placeholder="user@example.com"
        />
      </div>
      <div>
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          {tr('初始密码 *', 'Initial Password *')}
        </div>
        <Input
          mode="password"
          value={form.password}
          onChange={v => onChange(f => ({ ...f, password: v }))}
          placeholder={tr('至少 8 位字符', 'At least 8 characters')}
        />
      </div>
      <div>
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          {tr('显示名称', 'Display Name')}
        </div>
        <Input
          value={form.name}
          onChange={v => onChange(f => ({ ...f, name: v }))}
          placeholder={tr('团队成员姓名或昵称', 'Member name')}
        />
      </div>
      <div className="flex items-center gap-[16px]">
        <div>
          <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
            {tr('默认界面语言', 'Default Language')}
          </div>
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
          <span className="text-[13px]">
            {tr('设为系统管理员', 'Grant System Admin')}
          </span>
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
    if (!isValidEmail(form.email)) {
      Toast.warning(
        tr('请输入有效的登录邮箱地址', 'Please enter a valid email address'),
      );
      return;
    }
    if (form.password.length < 8) {
      Toast.warning(
        tr(
          '初始密码至少需要 8 位字符',
          'Initial password must be at least 8 characters',
        ),
      );
      return;
    }
    try {
      await adminFetch('/api/admin/users', {
        method: 'POST',
        body: JSON.stringify(form),
      });
      Toast.success(tr('用户已创建', 'User created'));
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
      Toast.success(tr('权限已更新', 'Permissions updated'));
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
      Toast.success(
        next === 1
          ? tr('已启用用户', 'User enabled')
          : tr('已禁用用户', 'User disabled'),
      );
      load();
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const handleResetPassword = async () => {
    if (!resetTarget) {
      return;
    }
    if (newPassword.length < 8) {
      Toast.warning(
        tr(
          '新密码至少需要 8 位字符',
          'New password must be at least 8 characters',
        ),
      );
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
      Toast.success(tr('密码已重置', 'Password reset'));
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
      title={tr('用户', 'Users')}
      description={tr(
        '管理登录控制台的内部研发与运营成员账号。创建后需在「工作空间」中将成员加入对应空间；终端业务用户通过应用后端的 SDK 调用能力，无需在此创建控制台账号。',
        'Manage console accounts for internal builders and operators. Assign users to workspaces under "Workspaces" after creation; end users of your applications access capabilities via your backend SDK and do not need console accounts here.',
      )}
      extra={
        <Button
          color="hgltplus"
          className="nc-btn-primary"
          onClick={() => setCreateOpen(true)}
        >
          {tr('新建用户', 'Create User')}
        </Button>
      }
    >
      <div className="flex items-center gap-[8px]">
        <div className="w-[280px]">
          <Input
            placeholder={tr('搜索邮箱或显示名称', 'Search email or name')}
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
        title={tr(
          `重置密码：${resetTarget?.email ?? ''}`,
          `Reset Password: ${resetTarget?.email ?? ''}`,
        )}
        visible={Boolean(resetTarget)}
        onCancel={() => setResetTarget(null)}
        onOk={handleResetPassword}
        okText={tr('确认重置', 'Reset Password')}
        cancelText={tr('取消', 'Cancel')}
        okButtonColor="brand"
      >
        <Input
          mode="password"
          value={newPassword}
          onChange={setNewPassword}
          placeholder={tr(
            '输入新密码（至少 8 位）',
            'Enter new password (at least 8 characters)',
          )}
        />
      </Modal>
    </AdminPageShell>
  );
};
