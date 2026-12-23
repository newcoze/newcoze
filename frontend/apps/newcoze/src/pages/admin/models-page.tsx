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
  InputNumber,
  Modal,
  Select,
  Switch,
  Table,
  Tag,
  Toast,
} from '@coze-arch/coze-design';

import { adminFetch } from './api';
import { AdminPageShell } from './admin-form-ui';

interface ModelRecord {
  id: string;
  model_class: number;
  name: string;
  display_name?: string;
  max_tokens?: number;
  enable_base64_url?: boolean;
  skip_tls_verify?: boolean;
  connection?: {
    base_conn_info?: {
      base_url?: string;
      model?: string;
      api_key?: string;
      thinking_type?: number;
    };
  };
}

const MODEL_CLASS_OPTIONS = [
  { label: 'OpenAI 兼容 (OpenAI / vLLM / OneAPI)', value: 1 },
  { label: '豆包 / 火山方舟 (ARK)', value: 2 },
  { label: 'Claude', value: 3 },
  { label: 'Gemini', value: 11 },
  { label: 'DeepSeek', value: 19 },
  { label: 'Qwen', value: 15 },
  { label: 'Ollama / Llama', value: 20 },
];

export const AdminModelsPage = () => {
  const [groups, setGroups] = useState<any[]>([]);
  const [loading, setLoading] = useState(false);
  const [editing, setEditing] = useState<{
    id?: string;
    model_class: number;
    model_name: string;
    base_url: string;
    model: string;
    api_key: string;
    max_tokens: number;
    enable_base64_url: boolean;
    skip_tls_verify: boolean;
  } | null>(null);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await adminFetch<any>('/api/admin/config/model/list');
      setGroups(data.provider_model_list || []);
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const rows: ModelRecord[] = [];
  for (const g of groups) {
    for (const m of g.model_list || []) {
      rows.push({
        id: String(m.id),
        model_class: g.provider?.model_class ?? m.model_class ?? 1,
        name:
          m.display_info?.name || m.name || m.model_name || String(m.id),
        display_name: g.provider?.name?.zh_cn || g.provider?.name?.en_us || '',
        max_tokens: m.max_tokens,
        enable_base64_url: m.enable_base64_url,
        skip_tls_verify: m.skip_tls_verify,
        connection: m.connection,
      });
    }
  }

  const handleSave = async () => {
    if (!editing) {
      return;
    }
    if (!editing.model_name.trim()) {
      Toast.warning('请填写模型显示名称');
      return;
    }
    setSaving(true);
    try {
      const connection = {
        base_conn_info: {
          base_url: editing.base_url.trim(),
          model: editing.model.trim(),
          ...(editing.api_key ? { api_key: editing.api_key } : {}),
        },
      };
      if (editing.id) {
        await adminFetch(`/api/admin/config/model/${editing.id}`, {
          method: 'PUT',
          body: JSON.stringify({
            model_class: editing.model_class,
            model_name: editing.model_name.trim(),
            connection,
            max_tokens: editing.max_tokens,
            enable_base64_url: editing.enable_base64_url,
            skip_tls_verify: editing.skip_tls_verify,
          }),
        });
        Toast.success('模型配置已更新');
      } else {
        await adminFetch('/api/admin/config/model/create', {
          method: 'POST',
          body: JSON.stringify({
            model_class: editing.model_class,
            model_name: editing.model_name.trim(),
            connection,
            max_tokens: editing.max_tokens,
            enable_base64_url: editing.enable_base64_url,
            skip_tls_verify: editing.skip_tls_verify,
          }),
        });
        Toast.success('模型已创建并通过连通性测试');
      }
      setEditing(null);
      load();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = (m: ModelRecord) => {
    Modal.confirm({
      title: `删除模型「${m.name}」？`,
      content: '已引用该模型的工作流节点将需要重新选择模型。',
      okText: '删除',
      okButtonProps: { type: 'danger' },
      onOk: async () => {
        try {
          await adminFetch('/api/admin/config/model/delete', {
            method: 'POST',
            body: JSON.stringify({ id: m.id }),
          });
          Toast.success('已删除');
          load();
        } catch (e) {
          Toast.error((e as Error).message);
        }
      },
    });
  };

  return (
    <AdminPageShell
      title="模型"
      description="统一管理 LLM 模型配置，API Key 使用主密钥加密落库，编辑时留空保留原密钥。"
      extra={
        <Button
          color="hgltplus"
          className="!bg-[#2B5CFF]"
          onClick={() =>
            setEditing({
              model_class: 1,
              model_name: '',
              base_url: '',
              model: '',
              api_key: '',
              max_tokens: 4096,
              enable_base64_url: false,
              skip_tls_verify: false,
            })
          }
        >
          新增模型
        </Button>
      }
    >
      <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[12px]">
        <Table
          tableProps={{
            loading,
            dataSource: rows,
            rowKey: 'id',
            pagination: false,
            columns: [
              { title: '名称', dataIndex: 'name' },
              {
                title: '提供方',
                render: (_: any, r: ModelRecord) => (
                  <Tag color="blue" size="small">
                    {r.display_name || `Class ${r.model_class}`}
                  </Tag>
                ),
              },
              {
                title: '模型 ID',
                render: (_: any, r: ModelRecord) =>
                  r.connection?.base_conn_info?.model || '-',
              },
              {
                title: 'Base URL',
                render: (_: any, r: ModelRecord) =>
                  r.connection?.base_conn_info?.base_url || '-',
              },
              {
                title: '操作',
                width: 150,
                render: (_: any, r: ModelRecord) => (
                  <div className="flex items-center gap-[8px]">
                    <Button
                      size="small"
                      onClick={() =>
                        setEditing({
                          id: r.id,
                          model_class: r.model_class,
                          model_name: r.name,
                          base_url:
                            r.connection?.base_conn_info?.base_url || '',
                          model: r.connection?.base_conn_info?.model || '',
                          api_key: '',
                          max_tokens: r.max_tokens || 0,
                          enable_base64_url: Boolean(r.enable_base64_url),
                          skip_tls_verify: Boolean(r.skip_tls_verify),
                        })
                      }
                    >
                      编辑
                    </Button>
                    <Button
                      size="small"
                      theme="borderless"
                      type="danger"
                      onClick={() => handleDelete(r)}
                    >
                      删除
                    </Button>
                  </div>
                ),
              },
            ],
          }}
        />
      </div>

      <Modal
        title={editing?.id ? '编辑模型' : '新增模型（保存前自动连通性测试）'}
        visible={Boolean(editing)}
        confirmLoading={saving}
        onCancel={() => setEditing(null)}
        onOk={handleSave}
        okText="保存"
        width={560}
      >
        {editing ? (
          <div className="flex flex-col gap-[12px]">
            {editing.id ? (
              <div className="text-[13px] coz-fg-secondary">
                当前提供方：{MODEL_CLASS_OPTIONS.find(o => o.value === editing.model_class)?.label || `Class ${editing.model_class}`}
              </div>
            ) : null}
            <div>
              <div className="text-[13px] mb-[4px]">模型提供方 / 类型</div>
              <Select
                value={editing.model_class}
                onChange={v =>
                  setEditing(p => (p ? { ...p, model_class: Number(v) } : p))
                }
                optionList={MODEL_CLASS_OPTIONS}
                className="w-full"
              />
            </div>
            <div>
              <div className="text-[13px] mb-[4px]">显示名称 *</div>
              <Input
                value={editing.model_name}
                onChange={v =>
                  setEditing(p => (p ? { ...p, model_name: v } : p))
                }
              />
            </div>
            <div>
              <div className="text-[13px] mb-[4px]">Base URL</div>
              <Input
                value={editing.base_url}
                onChange={v => setEditing(p => (p ? { ...p, base_url: v } : p))}
                placeholder="https://api.openai.com/v1"
              />
            </div>
            <div>
              <div className="text-[13px] mb-[4px]">Model ID</div>
              <Input
                value={editing.model}
                onChange={v => setEditing(p => (p ? { ...p, model: v } : p))}
                placeholder="gpt-4o-mini"
              />
            </div>
            <div>
              <div className="text-[13px] mb-[4px]">
                API Key {editing.id ? '（留空保留原密钥）' : ''}
              </div>
              <Input
                mode="password"
                value={editing.api_key}
                onChange={v => setEditing(p => (p ? { ...p, api_key: v } : p))}
              />
            </div>
            <div className="flex items-center gap-[16px]">
              <div>
                <div className="text-[13px] mb-[4px]">Max Tokens</div>
                <InputNumber
                  min={0}
                  value={editing.max_tokens}
                  onChange={v =>
                    setEditing(p =>
                      p ? { ...p, max_tokens: Number(v) || 0 } : p,
                    )
                  }
                />
              </div>
              <div className="flex items-center gap-[8px] pt-[18px]">
                <Switch
                  checked={editing.enable_base64_url}
                  onChange={v =>
                    setEditing(p =>
                      p ? { ...p, enable_base64_url: v } : p,
                    )
                  }
                />
                <span className="text-[13px]">Base64 图片</span>
              </div>
              <div className="flex items-center gap-[8px] pt-[18px]">
                <Switch
                  checked={editing.skip_tls_verify}
                  onChange={v =>
                    setEditing(p => (p ? { ...p, skip_tls_verify: v } : p))
                  }
                />
                <span className="text-[13px]">跳过 TLS 校验</span>
              </div>
            </div>
          </div>
        ) : null}
      </Modal>
    </AdminPageShell>
  );
};
