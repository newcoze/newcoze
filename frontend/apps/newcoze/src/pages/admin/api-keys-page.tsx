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
  Table,
  Tag,
  Toast,
} from '@coze-arch/coze-design';

import {
  adminFetch,
  type AdminApiKey,
  type AdminSpace,
  formatTimestamp,
} from './api';
import { AdminPageShell } from './admin-form-ui';

const buildApiKeyColumns = ({
  spaceName,
  setStatus,
  revokeKey,
}: {
  spaceName: (id: string) => string;
  setStatus: (k: AdminApiKey, status: number) => void;
  revokeKey: (k: AdminApiKey) => void;
}) => [
  { title: '名称', dataIndex: 'name' },
  {
    title: '绑定工作空间',
    render: (_: unknown, r: AdminApiKey) => spaceName(r.space_id),
  },
  {
    title: '密钥前缀',
    render: (_: unknown, r: AdminApiKey) => (
      <code className="text-[12px] px-[6px] py-[2px] rounded coz-mg-secondary">
        {r.key_prefix}***
      </code>
    ),
  },
  {
    title: '状态',
    width: 90,
    render: (_: unknown, r: AdminApiKey) => {
      if (r.status === 1) {
        return (
          <Tag color="green" size="small">
            启用中
          </Tag>
        );
      }
      if (r.status === 0) {
        return (
          <Tag color="yellow" size="small">
            已禁用
          </Tag>
        );
      }
      return (
        <Tag color="red" size="small">
          已吊销
        </Tag>
      );
    },
  },
  {
    title: '过期时间',
    width: 170,
    render: (_: unknown, r: AdminApiKey) =>
      r.expired_at_ms > 0 ? formatTimestamp(r.expired_at_ms, true) : '永久有效',
  },
  {
    title: '最近调用',
    width: 170,
    render: (_: unknown, r: AdminApiKey) =>
      formatTimestamp(r.last_used_at_ms, true),
  },
  {
    title: '操作',
    align: 'left' as const,
    width: 160,
    render: (_: unknown, r: AdminApiKey) =>
      r.status === 2 ? (
        <span className="coz-fg-dim text-[12px]">不可操作</span>
      ) : (
        <div className="flex items-center gap-[8px]">
          <Button
            size="small"
            onClick={() => setStatus(r, r.status === 1 ? 0 : 1)}
          >
            {r.status === 1 ? '禁用' : '启用'}
          </Button>
          <Button
            size="small"
            theme="borderless"
            type="danger"
            onClick={() => revokeKey(r)}
          >
            吊销
          </Button>
        </div>
      ),
  },
];

interface ApiKeyFormState {
  space_id: string;
  name: string;
  expire_days: number;
}

const CreateApiKeyModal = ({
  visible,
  spaces,
  form,
  onChange,
  onCancel,
  onOk,
}: {
  visible: boolean;
  spaces: AdminSpace[];
  form: ApiKeyFormState;
  onChange: (updater: (prev: ApiKeyFormState) => ApiKeyFormState) => void;
  onCancel: () => void;
  onOk: () => void;
}) => (
  <Modal
    title="生成 API Key"
    visible={visible}
    onCancel={onCancel}
    onOk={onOk}
    okText="生成"
  >
    <div className="flex flex-col gap-[12px]">
      <div>
        <div className="text-[13px] mb-[4px]">绑定工作空间 *</div>
        <Select
          placeholder="选择目标工作空间"
          value={form.space_id || undefined}
          onChange={v => onChange(f => ({ ...f, space_id: String(v) }))}
          optionList={spaces.map(s => ({ label: s.name, value: s.id }))}
          className="w-full"
        />
      </div>
      <div>
        <div className="text-[13px] mb-[4px]">Key 名称 *</div>
        <Input
          value={form.name}
          onChange={v => onChange(f => ({ ...f, name: v }))}
          placeholder="例如：客服业务系统调用"
        />
      </div>
      <div>
        <div className="text-[13px] mb-[4px]">有效期</div>
        <Select
          value={form.expire_days}
          onChange={v => onChange(f => ({ ...f, expire_days: Number(v) }))}
          optionList={[
            { label: '永久有效', value: 0 },
            { label: '30 天', value: 30 },
            { label: '90 天', value: 90 },
            { label: '365 天', value: 365 },
          ]}
          className="w-full"
        />
      </div>
    </div>
  </Modal>
);

const PlainKeyModal = ({
  plainKeyOnce,
  onClose,
}: {
  plainKeyOnce: string | null;
  onClose: () => void;
}) => (
  <Modal
    title="请立即复制 API Key（仅展示一次）"
    visible={Boolean(plainKeyOnce)}
    onCancel={onClose}
    onOk={onClose}
    cancelButtonProps={{ style: { display: 'none' } }}
    okText="我已保存"
  >
    <div className="flex flex-col gap-[12px]">
      <p className="text-[13px] text-amber-600 m-0">
        关闭此弹窗后将无法再次查看完整密钥（格式以 sk- 开头），后端仅保存
        SHA-256 哈希。
      </p>
      <Input value={plainKeyOnce || ''} readOnly />
      <Button
        onClick={() => {
          if (plainKeyOnce) {
            navigator.clipboard?.writeText(plainKeyOnce);
            Toast.success('已复制到剪贴板');
          }
        }}
      >
        复制密钥
      </Button>
    </div>
  </Modal>
);

const useAdminApiKeys = () => {
  const [keys, setKeys] = useState<AdminApiKey[]>([]);
  const [spaces, setSpaces] = useState<AdminSpace[]>([]);
  const [filterSpaceId, setFilterSpaceId] = useState('');
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(false);

  const [createOpen, setCreateOpen] = useState(false);
  const [form, setForm] = useState<ApiKeyFormState>({
    space_id: '',
    name: '',
    expire_days: 0,
  });
  const [plainKeyOnce, setPlainKeyOnce] = useState<string | null>(null);

  const loadSpaces = useCallback(async () => {
    try {
      const data = await adminFetch<{ list: AdminSpace[] }>(
        '/api/admin/spaces?page=1&page_size=200',
      );
      setSpaces(data.list || []);
    } catch (e) {
      Toast.error((e as Error).message);
    }
  }, []);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const qs = new URLSearchParams({
        page: String(page),
        page_size: '20',
        ...(filterSpaceId ? { space_id: filterSpaceId } : {}),
      });
      const data = await adminFetch<{ list: AdminApiKey[]; total: number }>(
        `/api/admin/api_keys?${qs.toString()}`,
      );
      setKeys(data.list || []);
      setTotal(data.total || 0);
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [page, filterSpaceId]);

  useEffect(() => {
    loadSpaces();
  }, [loadSpaces]);

  useEffect(() => {
    load();
  }, [load]);

  const handleCreate = async () => {
    if (!form.space_id || !form.name.trim()) {
      Toast.warning('请选择工作空间并填写名称');
      return;
    }
    const expiredAtMs =
      form.expire_days > 0
        ? Date.now() + form.expire_days * 24 * 3600 * 1000
        : 0;
    try {
      const created = await adminFetch<AdminApiKey>('/api/admin/api_keys', {
        method: 'POST',
        body: JSON.stringify({
          space_id: form.space_id,
          name: form.name.trim(),
          expired_at_ms: expiredAtMs,
        }),
      });
      setCreateOpen(false);
      setForm({ space_id: '', name: '', expire_days: 0 });
      setPlainKeyOnce(created.api_key || null);
      load();
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const setStatus = async (k: AdminApiKey, status: number) => {
    try {
      await adminFetch(`/api/admin/api_keys/${k.id}/status`, {
        method: 'POST',
        body: JSON.stringify({ status }),
      });
      Toast.success('状态已更新');
      load();
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const revokeKey = (k: AdminApiKey) => {
    Modal.confirm({
      title: `吊销 API Key「${k.name}」？`,
      content: '吊销后不可恢复，所有使用该 Key 的调用将立即返回 401。',
      okText: '确认吊销',
      okButtonProps: { type: 'danger' },
      onOk: async () => {
        try {
          await adminFetch(`/api/admin/api_keys/${k.id}`, {
            method: 'DELETE',
          });
          Toast.success('已吊销');
          load();
        } catch (e) {
          Toast.error((e as Error).message);
        }
      },
    });
  };

  return {
    keys,
    spaces,
    filterSpaceId,
    setFilterSpaceId,
    total,
    page,
    setPage,
    loading,
    createOpen,
    setCreateOpen,
    form,
    setForm,
    plainKeyOnce,
    setPlainKeyOnce,
    load,
    handleCreate,
    setStatus,
    revokeKey,
  };
};

export const AdminApiKeysPage = () => {
  const {
    keys,
    spaces,
    filterSpaceId,
    setFilterSpaceId,
    total,
    page,
    setPage,
    loading,
    createOpen,
    setCreateOpen,
    form,
    setForm,
    plainKeyOnce,
    setPlainKeyOnce,
    load,
    handleCreate,
    setStatus,
    revokeKey,
  } = useAdminApiKeys();

  const spaceName = (id: string) => spaces.find(s => s.id === id)?.name || id;

  return (
    <AdminPageShell
      title="API Key"
      description="为指定工作空间签发、启用、禁用及吊销用于 OpenAPI 鉴权的 API Key。"
      extra={
        <Button
          color="hgltplus"
          className="!bg-[#2B5CFF]"
          onClick={() => setCreateOpen(true)}
        >
          生成 API Key
        </Button>
      }
    >
      <div className="flex items-center gap-[8px]">
        <div className="w-[240px]">
          <Select
            placeholder="按工作空间筛选"
            showClear
            value={filterSpaceId || undefined}
            onChange={v => {
              setFilterSpaceId(v ? String(v) : '');
              setPage(1);
            }}
            optionList={spaces.map(s => ({ label: s.name, value: s.id }))}
          />
        </div>
        <Button onClick={load}>刷新</Button>
      </div>

      <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[12px]">
        <Table
          tableProps={{
            loading,
            dataSource: keys,
            rowKey: 'id',
            pagination: {
              currentPage: page,
              pageSize: 20,
              total,
              onPageChange: setPage,
            },
            columns: buildApiKeyColumns({ spaceName, setStatus, revokeKey }),
          }}
        />
      </div>

      <CreateApiKeyModal
        visible={createOpen}
        spaces={spaces}
        form={form}
        onChange={setForm}
        onCancel={() => setCreateOpen(false)}
        onOk={handleCreate}
      />

      <PlainKeyModal
        plainKeyOnce={plainKeyOnce}
        onClose={() => setPlainKeyOnce(null)}
      />
    </AdminPageShell>
  );
};
