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

import { tr } from '@newcoze-arch/i18n';
import {
  Input,
  InputNumber,
  Modal,
  Select,
  Switch,
} from '@coze-arch/coze-design';

import {
  GEMINI_BACKEND_VERTEX_AI,
  MODEL_CLASS_GEMINI,
  MODEL_CLASS_OPENAI,
  MODEL_PROTOCOL_HINTS,
  getGeminiBackendOptions,
  getModelClassOptions,
  getThinkingTypeOptions,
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
        <div className="flex flex-col gap-[4px]">
          <div className="flex items-center gap-[8px]">
            <Switch
              checked={editing.by_azure}
              onChange={v => onChange(p => (p ? { ...p, by_azure: v } : p))}
            />
            <span className="text-[13px]">
              {tr('使用 Azure OpenAI 部署', 'Use Azure OpenAI Deployment')}
            </span>
          </div>
          <div className="text-[12px] coz-fg-secondary">
            {tr(
              '接入微软 Azure 托管的 OpenAI 资源时开启，按 Azure 部署地址格式发起调用',
              'Enable when connecting to Microsoft Azure OpenAI deployments',
            )}
          </div>
        </div>
        {editing.by_azure ? (
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              Azure API Version
            </div>
            <Input
              value={editing.api_version}
              onChange={v => onChange(p => (p ? { ...p, api_version: v } : p))}
              placeholder="2024-10-21"
            />
            <div className="text-[12px] coz-fg-secondary mt-[4px]">
              {tr(
                '对应 Azure 门户中该部署所用的 API 版本号',
                'API version configured for your Azure OpenAI deployment',
              )}
            </div>
          </div>
        ) : null}
      </div>
    );
  }

  if (editing.model_class === MODEL_CLASS_GEMINI) {
    return (
      <div className="flex flex-col gap-[10px]">
        <div>
          <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
            {tr('Gemini 接入平台', 'Gemini Platform')}
          </div>
          <Select
            value={editing.gemini_backend}
            onChange={v =>
              onChange(p => (p ? { ...p, gemini_backend: Number(v) } : p))
            }
            optionList={getGeminiBackendOptions()}
            className="w-full"
          />
          <div className="text-[12px] coz-fg-secondary mt-[4px]">
            {tr(
              '选择通过 Google AI Studio 密钥还是 Google Cloud Vertex AI 企业端点调用',
              'Choose whether to call Gemini via Google AI Studio API key or Google Cloud Vertex AI',
            )}
          </div>
        </div>
        {editing.gemini_backend === GEMINI_BACKEND_VERTEX_AI ? (
          <div className="grid grid-cols-2 gap-[12px]">
            <div>
              <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
                GCP Project
              </div>
              <Input
                value={editing.gemini_project}
                onChange={v =>
                  onChange(p => (p ? { ...p, gemini_project: v } : p))
                }
                placeholder="my-gcp-project"
              />
              <div className="text-[12px] coz-fg-secondary mt-[4px]">
                {tr(
                  'Vertex AI 资源所在的 GCP 项目 ID',
                  'GCP project ID hosting Vertex AI',
                )}
              </div>
            </div>
            <div>
              <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
                Location
              </div>
              <Input
                value={editing.gemini_location}
                onChange={v =>
                  onChange(p => (p ? { ...p, gemini_location: v } : p))
                }
                placeholder="us-central1"
              />
              <div className="text-[12px] coz-fg-secondary mt-[4px]">
                {tr(
                  'Vertex AI 模型所在区域（如 us-central1）',
                  'Vertex AI deployment region (e.g. us-central1)',
                )}
              </div>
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
      title={
        editing?.id
          ? tr('编辑底层模型', 'Edit Underlying Model')
          : tr(
              '新增底层模型（保存前自动校验连通性）',
              'New Underlying Model (Auto-Verified Before Save)',
            )
      }
      visible={Boolean(editing)}
      confirmLoading={saving}
      onCancel={onCancel}
      onOk={onSave}
      okText={tr('保存', 'Save')}
      cancelText={tr('取消', 'Cancel')}
      width={560}
      okButtonColor="brand"
    >
      {editing ? (
        <div className="flex flex-col gap-[12px]">
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('接口格式', 'API Format')}
            </div>
            <Select
              value={editing.model_class}
              onChange={v =>
                onChange(p => (p ? { ...p, model_class: Number(v) } : p))
              }
              optionList={getModelClassOptions()}
              className="w-full"
            />
            <div className="text-[12px] coz-fg-secondary mt-[4px]">
              {tr(
                '选择与模型供应商或网关一致的接口格式（主流云厂商与 vLLM / OneAPI 等网关通常选 OpenAI 兼容格式）',
                'Select the API format matching your provider or gateway (most cloud providers and vLLM / LiteLLM gateways use OpenAI-Compatible)',
              )}
            </div>
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('显示名称 *', 'Display Name *')}
            </div>
            <Input
              value={editing.model_name}
              onChange={v => onChange(p => (p ? { ...p, model_name: v } : p))}
              placeholder={tr(
                '例如：阿里云 Qwen-Plus（华北）、OpenAI GPT-4o 主节点',
                'e.g. OpenAI GPT-4o Primary, Qwen-Plus (Prod)',
              )}
            />
            <div className="text-[12px] coz-fg-secondary mt-[4px]">
              {tr(
                '在底层模型列表与模型分组编排中展示的识别名称，便于区分不同供应商或地域节点',
                'Human-readable label shown in model lists and Model Group failover ordering',
              )}
            </div>
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              Base URL
            </div>
            <Input
              value={editing.base_url}
              onChange={v => onChange(p => (p ? { ...p, base_url: v } : p))}
              placeholder={hints.baseUrl}
            />
            <div className="text-[12px] coz-fg-secondary mt-[4px]">
              {tr(
                '上游模型服务的接口根地址，所有包含该模型的分组请求均发往此处',
                'Root endpoint of the upstream model service where grouped calls are sent',
              )}
            </div>
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              Model ID
            </div>
            <Input
              value={editing.model}
              onChange={v => onChange(p => (p ? { ...p, model: v } : p))}
              placeholder={hints.modelId}
            />
            <div className="text-[12px] coz-fg-secondary mt-[4px]">
              {tr(
                '调用上游接口时传入的实际模型名称或部署标识（如 gpt-4o-mini、qwen-plus）',
                'Exact model identifier or deployment name sent to the provider (e.g. gpt-4o-mini)',
              )}
            </div>
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              API Key{' '}
              {editing.id
                ? tr('（留空保留原密钥）', '(leave blank to keep current key)')
                : ''}
            </div>
            <Input
              mode="password"
              value={editing.api_key}
              onChange={v => onChange(p => (p ? { ...p, api_key: v } : p))}
            />
            <div className="text-[12px] coz-fg-secondary mt-[4px]">
              {tr(
                '访问上游模型供应商的鉴权密钥，由平台服务端加密托管，不会暴露给 SDK 调用方',
                'Provider authentication key stored encrypted on the server and never exposed to SDK callers',
              )}
            </div>
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('深度思考 / 推理模式', 'Reasoning / Thinking Mode')}
            </div>
            <Select
              value={editing.thinking_type}
              onChange={v =>
                onChange(p => (p ? { ...p, thinking_type: Number(v) } : p))
              }
              optionList={getThinkingTypeOptions()}
              className="w-full"
            />
            <div className="text-[12px] coz-fg-secondary mt-[4px]">
              {tr(
                '针对支持深度推理的模型，控制是否在输出最终答案前先执行思维链推理',
                'Controls whether reasoning-capable models run chain-of-thought reasoning before generating the final answer',
              )}
            </div>
          </div>
          <ProtocolExtraFields editing={editing} onChange={onChange} />
          <div className="flex flex-col gap-[10px]">
            <div>
              <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
                Max Tokens
              </div>
              <InputNumber
                min={0}
                value={editing.max_tokens}
                onChange={v =>
                  onChange(p => (p ? { ...p, max_tokens: Number(v) || 0 } : p))
                }
              />
              <div className="text-[12px] coz-fg-secondary mt-[4px]">
                {tr(
                  '单次回复允许生成的最大长度上限（填 0 表示沿用模型自身默认值）',
                  'Maximum output tokens per model response (set 0 to use the model default)',
                )}
              </div>
            </div>
            <div className="flex flex-col gap-[2px]">
              <div className="flex items-center gap-[8px]">
                <Switch
                  checked={editing.enable_base64_url}
                  onChange={v =>
                    onChange(p => (p ? { ...p, enable_base64_url: v } : p))
                  }
                />
                <span className="text-[13px]">
                  {tr(
                    '内联发送图片数据 (Base64)',
                    'Inline Image Data (Base64)',
                  )}
                </span>
              </div>
              <div className="text-[12px] coz-fg-secondary">
                {tr(
                  '将传入的图片直接编码进请求体发送给模型；当外部模型服务无法直接访问平台内网文件地址时建议开启',
                  'Embeds images directly in the request payload; enable this when an external LLM service cannot directly reach internal image URLs',
                )}
              </div>
            </div>
            <div className="flex flex-col gap-[2px]">
              <div className="flex items-center gap-[8px]">
                <Switch
                  checked={editing.skip_tls_verify}
                  onChange={v =>
                    onChange(p => (p ? { ...p, skip_tls_verify: v } : p))
                  }
                />
                <span className="text-[13px]">
                  {tr(
                    '跳过 HTTPS 证书校验',
                    'Skip TLS Certificate Verification',
                  )}
                </span>
              </div>
              <div className="text-[12px] coz-fg-secondary">
                {tr(
                  '仅在连接使用自签名证书的内网私有化推理服务时开启',
                  'Enable only when connecting to internal self-hosted endpoints with self-signed HTTPS certificates',
                )}
              </div>
            </div>
          </div>
        </div>
      ) : null}
    </Modal>
  );
};
