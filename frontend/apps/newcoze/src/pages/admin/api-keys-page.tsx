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
  { title: tr('名称', 'Name'), dataIndex: 'name' },
  {
    title: tr('绑定工作空间', 'Bound Workspace'),
    render: (_: unknown, r: AdminApiKey) => spaceName(r.space_id),
  },
  {
    title: tr('密钥前缀', 'Key Prefix'),
    render: (_: unknown, r: AdminApiKey) => (
      <code className="text-[12px] px-[6px] py-[2px] rounded coz-mg-secondary">
        {r.key_prefix}***
      </code>
    ),
  },
  {
    title: tr('状态', 'Status'),
    width: 100,
    render: (_: unknown, r: AdminApiKey) => {
      if (r.status === 1) {
        return (
          <Tag color="green" size="small">
            {tr('启用中', 'Active')}
          </Tag>
        );
      }
      if (r.status === 0) {
        return (
          <Tag color="yellow" size="small">
            {tr('已禁用', 'Disabled')}
          </Tag>
        );
      }
      return (
        <Tag color="red" size="small">
          {tr('已吊销', 'Revoked')}
        </Tag>
      );
    },
  },
  {
    title: tr('过期时间', 'Expires At'),
    width: 170,
    render: (_: unknown, r: AdminApiKey) =>
      r.expired_at_ms > 0
        ? formatTimestamp(r.expired_at_ms, true)
        : tr('永久有效', 'Never'),
  },
  {
    title: tr('最近调用', 'Last Used'),
    width: 170,
    render: (_: unknown, r: AdminApiKey) =>
      formatTimestamp(r.last_used_at_ms, true),
  },
  {
    title: tr('操作', 'Actions'),
    align: 'left' as const,
    width: 170,
    render: (_: unknown, r: AdminApiKey) =>
      r.status === 2 ? (
        <span className="coz-fg-dim text-[12px]">
          {tr('不可操作', 'Revoked')}
        </span>
      ) : (
        <div className="flex items-center gap-[8px]">
          <Button
            size="small"
            onClick={() => setStatus(r, r.status === 1 ? 0 : 1)}
          >
            {r.status === 1 ? tr('禁用', 'Disable') : tr('启用', 'Enable')}
          </Button>
          <Button
            size="small"
            theme="borderless"
            type="danger"
            onClick={() => revokeKey(r)}
          >
            {tr('吊销', 'Revoke')}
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
    title={tr('生成 API Key', 'Generate API Key')}
    visible={visible}
    onCancel={onCancel}
    onOk={onOk}
    okText={tr('生成', 'Generate')}
    cancelText={tr('取消', 'Cancel')}
  >
    <div className="flex flex-col gap-[12px]">
      <div>
        <div className="text-[13px] mb-[4px]">
          {tr('绑定工作空间 *', 'Bound Workspace *')}
        </div>
        <Select
          placeholder={tr('选择目标工作空间', 'Select target workspace')}
          value={form.space_id || undefined}
          onChange={v => onChange(f => ({ ...f, space_id: String(v) }))}
          optionList={spaces.map(s => ({ label: s.name, value: s.id }))}
          className="w-full"
        />
        <div className="text-[12px] coz-fg-secondary mt-[4px]">
          {tr(
            'SDK 调用时服务端自动按此密钥定位所属空间，无需在请求参数中传递空间 ID',
            'The server resolves the workspace from this key automatically on every SDK call—no workspace ID parameter needed',
          )}
        </div>
      </div>
      <div>
        <div className="text-[13px] mb-[4px]">
          {tr('密钥名称 *', 'Key Name *')}
        </div>
        <Input
          value={form.name}
          onChange={v => onChange(f => ({ ...f, name: v }))}
          placeholder={tr(
            '例如：订单客服后端（生产）、夜间批处理任务',
            'e.g. Order Support Backend (Prod), Nightly Batch Job',
          )}
        />
      </div>
      <div>
        <div className="text-[13px] mb-[4px]">
          {tr('有效期', 'Expiration')}
        </div>
        <Select
          value={form.expire_days}
          onChange={v => onChange(f => ({ ...f, expire_days: Number(v) }))}
          optionList={[
            { label: tr('永久有效', 'Never expires'), value: 0 },
            { label: tr('30 天', '30 days'), value: 30 },
            { label: tr('90 天', '90 days'), value: 90 },
            { label: tr('365 天', '365 days'), value: 365 },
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
    title={tr(
      '请妥善保存完整 API Key（仅展示一次）',
      'Save Your Full API Key Now (Shown Only Once)',
    )}
    visible={Boolean(plainKeyOnce)}
    onCancel={onClose}
    onOk={onClose}
    cancelButtonProps={{ style: { display: 'none' } }}
    okText={tr('我已保存', 'I Have Saved It')}
  >
    <div className="flex flex-col gap-[12px]">
      <p className="text-[13px] text-amber-600 m-0">
        {tr(
          '出于安全考虑，平台不存储明文密钥，关闭此弹窗后无法再次查看。请将此 sk- 密钥配置在业务服务端环境变量或密钥管理服务中，切勿直接写入前端页面或客户端代码；如发生泄露可随时禁用或吊销。',
          'For security, the platform does not store plain-text keys and cannot display this key again once closed. Store this sk- key in your backend environment variables or secret manager—never embed it in browser or mobile client code. You can disable or revoke it anytime.',
        )}
      </p>
      <Input value={plainKeyOnce || ''} readOnly />
      <Button
        onClick={() => {
          if (plainKeyOnce) {
            navigator.clipboard?.writeText(plainKeyOnce);
            Toast.success(tr('已复制到剪贴板', 'Copied to clipboard'));
          }
        }}
      >
        {tr('复制密钥', 'Copy API Key')}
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
      Toast.warning(
        tr(
          '请选择绑定工作空间并填写密钥名称',
          'Please select a workspace and enter a key name',
        ),
      );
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
      Toast.success(tr('状态已更新', 'Status updated'));
      load();
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const revokeKey = (k: AdminApiKey) => {
    Modal.confirm({
      title: tr(
        `吊销 API Key「${k.name}」？`,
        `Revoke API key "${k.name}"?`,
      ),
      content: tr(
        '吊销后不可恢复，携带该密钥的所有线上 SDK 与 OpenAPI 请求将立即鉴权失败（返回 HTTP 401）。若仅需临时停用排查，建议先使用「禁用」。',
        'This action cannot be undone. All live SDK and OpenAPI requests using this key will immediately fail authentication (HTTP 401). To pause traffic temporarily, use "Disable" instead.',
      ),
      okText: tr('确认吊销', 'Revoke'),
      cancelText: tr('取消', 'Cancel'),
      okButtonProps: { type: 'danger' },
      onOk: async () => {
        try {
          await adminFetch(`/api/admin/api_keys/${k.id}`, {
            method: 'DELETE',
          });
          Toast.success(tr('已吊销', 'API key revoked'));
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
      description={tr(
        '按工作空间签发服务端与 SDK 集成密钥（Authorization: Bearer sk-...）。每把密钥仅可调用其绑定空间内已发布的流程与已启用的知识库，用于隔离不同业务系统或环境的线上调用。',
        'Issue workspace-scoped credentials (Authorization: Bearer sk-...) for backend and SDK integration. Each key can only invoke published flows and enabled knowledge bases in its bound workspace, isolating live traffic across applications and environments.',
      )}
      extra={
        <Button
          color="hgltplus"
          className="!bg-[#2B5CFF]"
          onClick={() => setCreateOpen(true)}
        >
          {tr('生成 API Key', 'Generate API Key')}
        </Button>
      }
    >
      <div className="flex items-center gap-[8px]">
        <div className="w-[240px]">
          <Select
            placeholder={tr('按工作空间筛选', 'Filter by workspace')}
            showClear
            value={filterSpaceId || undefined}
            onChange={v => {
              setFilterSpaceId(v ? String(v) : '');
              setPage(1);
            }}
            optionList={spaces.map(s => ({ label: s.name, value: s.id }))}
          />
        </div>
        <Button onClick={load}>{tr('刷新', 'Refresh')}</Button>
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
