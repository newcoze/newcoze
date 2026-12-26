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

import {
  GEMINI_BACKEND_OPTIONS,
  GEMINI_BACKEND_VERTEX_AI,
  MODEL_CLASS_GEMINI,
  MODEL_CLASS_OPENAI,
  MODEL_CLASS_OPTIONS,
  MODEL_PROTOCOL_HINTS,
  THINKING_TYPE_OPTIONS,
  type EditingModelState,
} from './model-types';

interface ModelEditModalProps {
  editing: EditingModelState | null;
  saving: boolean;
  onChange: (
    updater: (prev: EditingModelState | null) => EditingModelState | null,
  ) => void;
  onCancel: () => void;
  onSave: () => void;
}

const ProtocolExtraFields = ({
  editing,
  onChange,
}: {
  editing: EditingModelState;
  onChange: ModelEditModalProps['onChange'];
}) => {
  if (editing.model_class === MODEL_CLASS_OPENAI) {
    return (
      <div className="flex flex-col gap-[10px]">
        <div className="flex items-center gap-[8px]">
          <Switch
            checked={editing.by_azure}
            onChange={v => onChange(p => (p ? { ...p, by_azure: v } : p))}
          />
          <span className="text-[13px]">使用 Azure OpenAI 接口</span>
        </div>
        {editing.by_azure ? (
          <div>
            <div className="text-[13px] mb-[4px]">Azure API Version</div>
            <Input
              value={editing.api_version}
              onChange={v => onChange(p => (p ? { ...p, api_version: v } : p))}
              placeholder="2024-10-21"
            />
          </div>
        ) : null}
      </div>
    );
  }

  if (editing.model_class === MODEL_CLASS_GEMINI) {
    return (
      <div className="flex flex-col gap-[10px]">
        <div>
          <div className="text-[13px] mb-[4px]">Gemini 接入方式</div>
          <Select
            value={editing.gemini_backend}
            onChange={v =>
              onChange(p => (p ? { ...p, gemini_backend: Number(v) } : p))
            }
            optionList={GEMINI_BACKEND_OPTIONS}
            className="w-full"
          />
        </div>
        {editing.gemini_backend === GEMINI_BACKEND_VERTEX_AI ? (
          <div className="grid grid-cols-2 gap-[12px]">
            <div>
              <div className="text-[13px] mb-[4px]">GCP Project</div>
              <Input
                value={editing.gemini_project}
                onChange={v =>
                  onChange(p => (p ? { ...p, gemini_project: v } : p))
                }
                placeholder="my-gcp-project"
              />
            </div>
            <div>
              <div className="text-[13px] mb-[4px]">Location</div>
              <Input
                value={editing.gemini_location}
                onChange={v =>
                  onChange(p => (p ? { ...p, gemini_location: v } : p))
                }
                placeholder="us-central1"
              />
            </div>
          </div>
        ) : null}
      </div>
    );
  }

  return null;
};

export const ModelEditModal = ({
  editing,
  saving,
  onChange,
  onCancel,
  onSave,
}: ModelEditModalProps) => {
  const hints =
    (editing && MODEL_PROTOCOL_HINTS[editing.model_class]) ||
    MODEL_PROTOCOL_HINTS[MODEL_CLASS_OPENAI];

  return (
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
          <div>
            <div className="text-[13px] mb-[4px]">接口协议</div>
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
              placeholder={hints.baseUrl}
            />
          </div>
          <div>
            <div className="text-[13px] mb-[4px]">Model ID</div>
            <Input
              value={editing.model}
              onChange={v => onChange(p => (p ? { ...p, model: v } : p))}
              placeholder={hints.modelId}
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
          <div>
            <div className="text-[13px] mb-[4px]">思考 / 推理模式</div>
            <Select
              value={editing.thinking_type}
              onChange={v =>
                onChange(p => (p ? { ...p, thinking_type: Number(v) } : p))
              }
              optionList={THINKING_TYPE_OPTIONS}
              className="w-full"
            />
          </div>
          <ProtocolExtraFields editing={editing} onChange={onChange} />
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
};
