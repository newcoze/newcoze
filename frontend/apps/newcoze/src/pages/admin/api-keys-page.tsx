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
  Collapsible,
  Input,
  Modal,
  Radio,
  RadioGroup,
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
import {
  buildMcpClientConfigJson,
  buildMcpEndpointUrl,
  copyTextToClipboard,
  type McpServerStatus,
  resolveMcpBaseUrl,
} from './mcp-config-snippets';

const getExpiredAtMs = (r: AdminApiKey): number => {
  const raw = Number(r.expired_at_ms || r.expired_at || 0);
  if (!Number.isFinite(raw) || raw <= 0) {
    return 0;
  }
  return raw < 1e12 ? raw * 1000 : raw;
};

const getEffectiveSpaceIds = (k: AdminApiKey): string[] => {
  if (k.all_spaces) {
    return [];
  }
  if (Array.isArray(k.space_ids) && k.space_ids.length > 0) {
    return k.space_ids;
  }
  return k.space_id && k.space_id !== '0' ? [k.space_id] : [];
};

const buildApiKeyColumns = ({
  spaceName,
  openEditSpaces,
  setStatus,
  revokeKey,
}: {
  spaceName: (id: string) => string;
  openEditSpaces: (k: AdminApiKey) => void;
  setStatus: (k: AdminApiKey, status: number) => void;
  revokeKey: (k: AdminApiKey) => void;
}) => [
  { title: tr('名称', 'Name'), dataIndex: 'name' },
  {
    title: tr('绑定工作空间', 'Bound Workspaces'),
    render: (_: unknown, r: AdminApiKey) => {
      if (r.all_spaces) {
        return (
          <Tag color="blue" size="small">
            {tr('全部空间', 'All Workspaces')}
          </Tag>
        );
      }
      const ids = getEffectiveSpaceIds(r);
      if (ids.length === 0) {
        return <span className="coz-fg-dim text-[12px]">-</span>;
      }
      return (
        <div className="flex flex-wrap gap-[4px]">
          {ids.map(id => (
            <Tag key={id} color="grey" size="small">
              {spaceName(id)}
            </Tag>
          ))}
        </div>
      );
    },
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
      if (r.status === 2) {
        return (
          <Tag color="red" size="small">
            {tr('已吊销', 'Revoked')}
          </Tag>
        );
      }
      const expiredAtMs = getExpiredAtMs(r);
      const hasExplicitStatus =
        typeof r.expired === 'boolean' || Boolean(r.display_status);
      const isExpired =
        r.expired === true ||
        r.display_status === 'expired' ||
        (!hasExplicitStatus &&
          r.status === 1 &&
          expiredAtMs > 0 &&
          expiredAtMs < Date.now());
      if (isExpired) {
        return (
          <Tag
            color="yellow"
            size="small"
            style={{
              color: '#ad4e00',
              backgroundColor: '#fff7e8',
              borderColor: '#ffd591',
            }}
          >
            {tr('已过期', 'Expired')}
          </Tag>
        );
      }
      if (r.status === 0 || r.display_status === 'disabled') {
        return (
          <Tag color="yellow" size="small">
            {tr('已禁用', 'Disabled')}
          </Tag>
        );
      }
      return (
        <Tag color="green" size="small">
          {tr('启用中', 'Active')}
        </Tag>
      );
    },
  },
  {
    title: tr('过期时间', 'Expires At'),
    width: 170,
    render: (_: unknown, r: AdminApiKey) => {
      const expiredAtMs = getExpiredAtMs(r);
      return expiredAtMs > 0
        ? formatTimestamp(expiredAtMs, true)
        : tr('永久有效', 'Never');
    },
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
    width: 240,
    render: (_: unknown, r: AdminApiKey) =>
      r.status === 2 ? (
        <span className="coz-fg-dim text-[12px]">
          {tr('不可操作', 'Revoked')}
        </span>
      ) : (
        <div className="flex items-center gap-[8px]">
          <Button
            color="primary"
            size="small"
            onClick={() => openEditSpaces(r)}
          >
            {tr('绑定空间', 'Spaces')}
          </Button>
          <Button
            color="primary"
            size="small"
            onClick={() => setStatus(r, r.status === 1 ? 0 : 1)}
          >
            {r.status === 1 ? tr('禁用', 'Disable') : tr('启用', 'Enable')}
          </Button>
          <Button color="redhglt" size="small" onClick={() => revokeKey(r)}>
            {tr('吊销', 'Revoke')}
          </Button>
        </div>
      ),
  },
];

interface ApiKeyFormState {
  all_spaces: boolean;
  space_ids: string[];
  name: string;
  expire_days: number;
}

const SpaceBindingFields = ({
  spaces,
  allSpaces,
  spaceIds,
  onChangeAllSpaces,
  onChangeSpaceIds,
}: {
  spaces: AdminSpace[];
  allSpaces: boolean;
  spaceIds: string[];
  onChangeAllSpaces: (v: boolean) => void;
  onChangeSpaceIds: (ids: string[]) => void;
}) => (
  <div className="flex flex-col gap-[8px]">
    <div className="text-[13px]">
      {tr('绑定工作空间 *', 'Bound Workspaces *')}
    </div>
    <RadioGroup
      value={allSpaces ? 'all' : 'selected'}
      onChange={e => onChangeAllSpaces(e.target.value === 'all')}
    >
      <Radio value="selected">
        {tr('指定工作空间（支持多选）', 'Selected workspaces (multi-select)')}
      </Radio>
      <Radio value="all">
        {tr(
          '全部空间（含未来新增空间）',
          'All workspaces (including future ones)',
        )}
      </Radio>
    </RadioGroup>
    {!allSpaces ? (
      <Select
        multiple
        filter
        placeholder={tr(
          '选择一个或多个工作空间',
          'Select one or more workspaces',
        )}
        value={spaceIds}
        onChange={v =>
          onChangeSpaceIds(
            Array.isArray(v)
              ? v.map(item => String(item))
              : v
                ? [String(v)]
                : [],
          )
        }
        optionList={spaces.map(s => ({ label: s.name, value: s.id }))}
        className="w-full"
      />
    ) : null}
    <div className="text-[12px] coz-fg-secondary">
      {allSpaces
        ? tr(
            '绑定「全部空间」后，该密钥可访问当前及未来新增的所有工作空间内已发布的流程与已启用的知识库',
            'When bound to "All Workspaces", this key can access published flows and enabled knowledge bases in all current and future workspaces',
          )
        : tr(
            '该密钥仅可访问所选工作空间内已发布的流程与已启用的知识库，SDK 调用时无需在请求参数中传递空间 ID',
            'This key can only access published flows and enabled knowledge bases in the selected workspaces—no workspace ID parameter needed on SDK calls',
          )}
    </div>
  </div>
);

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
    okButtonColor="brand"
  >
    <div className="flex flex-col gap-[12px]">
      <SpaceBindingFields
        spaces={spaces}
        allSpaces={form.all_spaces}
        spaceIds={form.space_ids}
        onChangeAllSpaces={all_spaces =>
          onChange(f => ({
            ...f,
            all_spaces,
            space_ids: all_spaces ? [] : f.space_ids,
          }))
        }
        onChangeSpaceIds={space_ids => onChange(f => ({ ...f, space_ids }))}
      />
      <div>
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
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
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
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

const EditApiKeySpacesModal = ({
  target,
  spaces,
  allSpaces,
  spaceIds,
  onChangeAllSpaces,
  onChangeSpaceIds,
  onCancel,
  onOk,
}: {
  target: AdminApiKey | null;
  spaces: AdminSpace[];
  allSpaces: boolean;
  spaceIds: string[];
  onChangeAllSpaces: (v: boolean) => void;
  onChangeSpaceIds: (ids: string[]) => void;
  onCancel: () => void;
  onOk: () => void;
}) => (
  <Modal
    title={
      target
        ? tr(
            `修改绑定空间：${target.name}`,
            `Edit Bound Workspaces: ${target.name}`,
          )
        : tr('修改绑定空间', 'Edit Bound Workspaces')
    }
    visible={Boolean(target)}
    onCancel={onCancel}
    onOk={onOk}
    okText={tr('保存', 'Save')}
    cancelText={tr('取消', 'Cancel')}
    okButtonColor="brand"
  >
    <SpaceBindingFields
      spaces={spaces}
      allSpaces={allSpaces}
      spaceIds={spaceIds}
      onChangeAllSpaces={onChangeAllSpaces}
      onChangeSpaceIds={onChangeSpaceIds}
    />
  </Modal>
);

const PlainKeyModal = ({
  plainKeyOnce,
  onClose,
}: {
  plainKeyOnce: string | null;
  onClose: () => void;
}) => {
  const [mcpExpanded, setMcpExpanded] = useState(false);
  const [mcpBaseUrl, setMcpBaseUrl] = useState(() => window.location.origin);

  useEffect(() => {
    if (!plainKeyOnce) {
      setMcpExpanded(false);
      setMcpBaseUrl(window.location.origin);
    }
  }, [plainKeyOnce]);

  useEffect(() => {
    if (!mcpExpanded || !plainKeyOnce) {
      return;
    }
    let cancelled = false;
    adminFetch<McpServerStatus>('/api/admin/mcp_server/status')
      .then(data => {
        if (!cancelled) {
          setMcpBaseUrl(resolveMcpBaseUrl(data, window.location.origin));
        }
      })
      .catch(() => {
        if (!cancelled) {
          setMcpBaseUrl(window.location.origin);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [mcpExpanded, plainKeyOnce]);

  const mcpEndpoint = buildMcpEndpointUrl(mcpBaseUrl, '/mcp');
  const mcpConfigJson = plainKeyOnce
    ? buildMcpClientConfigJson(mcpEndpoint, plainKeyOnce)
    : '';

  return (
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
      cancelText={tr('取消', 'Cancel')}
      okButtonColor="brand"
    >
      <div className="flex flex-col gap-[12px]">
        <p className="text-[13px] text-amber-600 m-0">
          {tr(
            '出于安全考虑，平台不存储明文密钥，关闭此弹窗后无法再次查看。请将此 sk- 密钥配置在业务服务端环境变量或密钥管理服务中，切勿直接写入前端页面或客户端代码；如发生泄露可随时禁用或吊销。',
            'For security, the platform does not store plain-text keys and cannot display this key again once closed. Store this sk- key in your backend environment variables or secret manager—never embed it in browser or mobile client code. You can disable or revoke it anytime.',
          )}
        </p>
        <Input value={plainKeyOnce || ''} readOnly />
        <div className="flex items-center gap-[8px] flex-wrap">
          <Button
            color="primary"
            onClick={async () => {
              if (!plainKeyOnce) {
                return;
              }
              const copied = await copyTextToClipboard(plainKeyOnce);
              if (copied) {
                Toast.success(tr('已复制到剪贴板', 'Copied to clipboard'));
              } else {
                Toast.error(
                  tr(
                    '复制失败，请手动选中输入框内容复制',
                    'Copy failed. Please select and copy the key manually.',
                  ),
                );
              }
            }}
          >
            {tr('复制密钥', 'Copy API Key')}
          </Button>
          <Button color="secondary" onClick={() => setMcpExpanded(v => !v)}>
            {tr('MCP 客户端配置（JSON）', 'MCP Client Config (JSON)')}
          </Button>
        </div>
        <Collapsible isOpen={mcpExpanded}>
          <div className="flex flex-col gap-[8px] pt-[4px]">
            <div className="text-[12px] coz-fg-secondary break-all">
              {tr('MCP 端点', 'MCP Endpoint')}: {mcpEndpoint}
            </div>
            <pre className="m-0 max-h-[260px] overflow-auto rounded-[8px] bg-[#F7F8FA] dark:bg-white/5 p-[10px] text-[12px] leading-[18px] font-mono coz-fg-primary">
              {mcpConfigJson}
            </pre>
            <div>
              <Button
                size="small"
                color="secondary"
                onClick={async () => {
                  const copied = await copyTextToClipboard(mcpConfigJson);
                  if (copied) {
                    Toast.success(tr('MCP 配置已复制', 'MCP config copied'));
                  } else {
                    Toast.error(
                      tr('复制失败，请手动选中复制', 'Copy failed. Copy manually.'),
                    );
                  }
                }}
              >
                {tr('一键复制 MCP 配置', 'Copy MCP Config')}
              </Button>
            </div>
          </div>
        </Collapsible>
      </div>
    </Modal>
  );
};

const useAdminApiKeys = () => {
  const [keys, setKeys] = useState<AdminApiKey[]>([]);
  const [spaces, setSpaces] = useState<AdminSpace[]>([]);
  const [filterSpaceId, setFilterSpaceId] = useState('');
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(false);

  const [createOpen, setCreateOpen] = useState(false);
  const [form, setForm] = useState<ApiKeyFormState>({
    all_spaces: false,
    space_ids: [],
    name: '',
    expire_days: 0,
  });
  const [editTarget, setEditTarget] = useState<AdminApiKey | null>(null);
  const [editAllSpaces, setEditAllSpaces] = useState(false);
  const [editSpaceIds, setEditSpaceIds] = useState<string[]>([]);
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
    if (
      (!form.all_spaces && form.space_ids.length === 0) ||
      !form.name.trim()
    ) {
      Toast.warning(
        tr(
          '请选择绑定工作空间并填写密钥名称',
          'Please select bound workspaces and enter a key name',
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
          all_spaces: form.all_spaces,
          space_ids: form.all_spaces ? [] : form.space_ids,
          name: form.name.trim(),
          expired_at_ms: expiredAtMs,
        }),
      });
      setCreateOpen(false);
      setForm({ all_spaces: false, space_ids: [], name: '', expire_days: 0 });
      setPlainKeyOnce(created.api_key || null);
      load();
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const openEditSpaces = (k: AdminApiKey) => {
    setEditTarget(k);
    setEditAllSpaces(Boolean(k.all_spaces));
    setEditSpaceIds(getEffectiveSpaceIds(k));
  };

  const handleSaveSpaces = async () => {
    if (!editTarget) {
      return;
    }
    if (!editAllSpaces && editSpaceIds.length === 0) {
      Toast.warning(
        tr(
          '请至少选择一个工作空间，或切换为「全部空间」',
          'Please select at least one workspace or choose "All Workspaces"',
        ),
      );
      return;
    }
    try {
      await adminFetch(`/api/admin/api_keys/${editTarget.id}/spaces`, {
        method: 'POST',
        body: JSON.stringify({
          all_spaces: editAllSpaces,
          space_ids: editAllSpaces ? [] : editSpaceIds,
        }),
      });
      Toast.success(tr('绑定空间已更新', 'Bound workspaces updated'));
      setEditTarget(null);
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
      title: tr(`吊销 API Key「${k.name}」？`, `Revoke API key "${k.name}"?`),
      content: tr(
        '吊销后不可恢复，携带该密钥的所有线上 SDK 与 OpenAPI 请求将立即鉴权失败（返回 HTTP 401）。若仅需临时停用排查，建议先使用「禁用」。',
        'This action cannot be undone. All live SDK and OpenAPI requests using this key will immediately fail authentication (HTTP 401). To pause traffic temporarily, use "Disable" instead.',
      ),
      okText: tr('确认吊销', 'Revoke'),
      cancelText: tr('取消', 'Cancel'),
      okButtonProps: { color: 'red' },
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
    editTarget,
    setEditTarget,
    editAllSpaces,
    setEditAllSpaces,
    editSpaceIds,
    setEditSpaceIds,
    plainKeyOnce,
    setPlainKeyOnce,
    load,
    handleCreate,
    openEditSpaces,
    handleSaveSpaces,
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
    editTarget,
    setEditTarget,
    editAllSpaces,
    setEditAllSpaces,
    editSpaceIds,
    setEditSpaceIds,
    plainKeyOnce,
    setPlainKeyOnce,
    load,
    handleCreate,
    openEditSpaces,
    handleSaveSpaces,
    setStatus,
    revokeKey,
  } = useAdminApiKeys();

  const spaceName = (id: string) => spaces.find(s => s.id === id)?.name || id;

  return (
    <AdminPageShell
      title="API Key"
      description={tr(
        '签发服务端与 SDK 集成密钥（Authorization: Bearer sk-...），支持绑定单个或多个工作空间，也可绑定「全部空间」（后续新增的空间将自动获得权限），用于按业务系统或环境隔离线上调用。',
        'Issue credentials (Authorization: Bearer sk-...) for backend and SDK integration. Bind each key to one or more workspaces—or to "All Workspaces" so newly created workspaces are automatically authorized.',
      )}
      extra={
        <Button
          color="hgltplus"
          className="nc-btn-primary"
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
        <Button color="primary" onClick={load}>
          {tr('刷新', 'Refresh')}
        </Button>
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
            columns: buildApiKeyColumns({
              spaceName,
              openEditSpaces,
              setStatus,
              revokeKey,
            }),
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

      <EditApiKeySpacesModal
        target={editTarget}
        spaces={spaces}
        allSpaces={editAllSpaces}
        spaceIds={editSpaceIds}
        onChangeAllSpaces={all => {
          setEditAllSpaces(all);
          if (all) {
            setEditSpaceIds([]);
          }
        }}
        onChangeSpaceIds={setEditSpaceIds}
        onCancel={() => setEditTarget(null)}
        onOk={handleSaveSpaces}
      />

      <PlainKeyModal
        plainKeyOnce={plainKeyOnce}
        onClose={() => setPlainKeyOnce(null)}
      />
    </AdminPageShell>
  );
};
