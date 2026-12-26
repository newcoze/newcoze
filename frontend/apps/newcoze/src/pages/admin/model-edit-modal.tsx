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

import {
  Input,
  InputNumber,
  Modal,
  Select,
  Switch,
} from '@coze-arch/coze-design';

import { MODEL_CLASS_OPTIONS, type EditingModelState } from './model-types';

interface ModelEditModalProps {
  editing: EditingModelState | null;
  saving: boolean;
  onChange: (
    updater: (prev: EditingModelState | null) => EditingModelState | null,
  ) => void;
  onCancel: () => void;
  onSave: () => void;
}

export const ModelEditModal = ({
  editing,
  saving,
  onChange,
  onCancel,
  onSave,
}: ModelEditModalProps) => (
  <Modal
    title={editing?.id ? '编辑模型' : '新增模型（保存前自动连通性测试）'}
    visible={Boolean(editing)}
    confirmLoading={saving}
    onCancel={onCancel}
    onOk={onSave}
    okText="保存"
    width={560}
  >
    {editing ? (
      <div className="flex flex-col gap-[12px]">
        {editing.id ? (
          <div className="text-[13px] coz-fg-secondary">
            当前提供方：
            {MODEL_CLASS_OPTIONS.find(o => o.value === editing.model_class)
              ?.label || `Class ${editing.model_class}`}
          </div>
        ) : null}
        <div>
          <div className="text-[13px] mb-[4px]">模型提供方 / 类型</div>
          <Select
            value={editing.model_class}
            onChange={v =>
              onChange(p => (p ? { ...p, model_class: Number(v) } : p))
            }
            optionList={MODEL_CLASS_OPTIONS}
            className="w-full"
          />
        </div>
        <div>
          <div className="text-[13px] mb-[4px]">显示名称 *</div>
          <Input
            value={editing.model_name}
            onChange={v => onChange(p => (p ? { ...p, model_name: v } : p))}
          />
        </div>
        <div>
          <div className="text-[13px] mb-[4px]">Base URL</div>
          <Input
            value={editing.base_url}
            onChange={v => onChange(p => (p ? { ...p, base_url: v } : p))}
            placeholder="https://api.openai.com/v1"
          />
        </div>
        <div>
          <div className="text-[13px] mb-[4px]">Model ID</div>
          <Input
            value={editing.model}
            onChange={v => onChange(p => (p ? { ...p, model: v } : p))}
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
            onChange={v => onChange(p => (p ? { ...p, api_key: v } : p))}
          />
        </div>
        <div className="flex items-center gap-[16px]">
          <div>
            <div className="text-[13px] mb-[4px]">Max Tokens</div>
            <InputNumber
              min={0}
              value={editing.max_tokens}
              onChange={v =>
                onChange(p => (p ? { ...p, max_tokens: Number(v) || 0 } : p))
              }
            />
          </div>
          <div className="flex items-center gap-[8px] pt-[18px]">
            <Switch
              checked={editing.enable_base64_url}
              onChange={v =>
                onChange(p => (p ? { ...p, enable_base64_url: v } : p))
              }
            />
            <span className="text-[13px]">Base64 图片</span>
          </div>
          <div className="flex items-center gap-[8px] pt-[18px]">
            <Switch
              checked={editing.skip_tls_verify}
              onChange={v =>
                onChange(p => (p ? { ...p, skip_tls_verify: v } : p))
              }
            />
            <span className="text-[13px]">跳过 TLS 校验</span>
          </div>
        </div>
      </div>
    ) : null}
  </Modal>
);
