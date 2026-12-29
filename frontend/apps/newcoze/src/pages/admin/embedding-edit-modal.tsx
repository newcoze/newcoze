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

import { useEffect, useMemo, useState } from 'react';

import {
  Banner,
  Button,
  Collapsible,
  Input,
  InputNumber,
  Modal,
  Select,
  Switch,
} from '@coze-arch/coze-design';

import {
  DEFAULT_BATCH_SIZE,
  EMBEDDING_PRESETS,
  EMBEDDING_PROVIDER_MAP,
  EMBEDDING_PROVIDERS,
  applyPresetToEditingState,
  buildConfigFromEditing,
  getTotalRefCount,
  type EditingEmbeddingState,
  type EmbeddingProvider,
  type EmbeddingProviderMeta,
} from './embedding-types';
import {
  PresetSelector,
  ProtocolSpecificFields,
  TestResultBar,
} from './embedding-protocol-fields';
import { adminFetch, type EmbeddingProfileTestResp } from './api';

type StateUpdater = (
  updater: (prev: EditingEmbeddingState | null) => EditingEmbeddingState | null,
) => void;

interface EmbeddingEditModalProps {
  editing: EditingEmbeddingState | null;
  saving: boolean;
  isFirstProfile: boolean;
  onChange: StateUpdater;
  onCancel: () => void;
  onSave: () => void;
}

const getApiKeyLabelSuffix = (
  editing: EditingEmbeddingState,
  isEdit: boolean,
): string => {
  if (isEdit) {
    return editing.api_key_masked
      ? `（已保存 ${editing.api_key_masked}，留空保留原密钥）`
      : '（留空保留原密钥）';
  }
  if (editing.provider === 'openai' || editing.provider === 'http') {
    return '（私有化免鉴权服务可留空）';
  }
  return ' *';
};

const EmbeddingCoreFields = ({
  editing,
  isEdit,
  providerMeta,
  onChange,
  onResetTest,
}: {
  editing: EditingEmbeddingState;
  isEdit: boolean;
  providerMeta: EmbeddingProviderMeta;
  onChange: StateUpdater;
  onResetTest: () => void;
}) => (
  <>
    <div>
      <div className="text-[13px] mb-[4px]">接口协议 *</div>
      <Select
        className="w-full"
        value={editing.provider}
        onChange={v => {
          onResetTest();
          const nextProvider = String(v) as EmbeddingProvider;
          onChange(p =>
            p
              ? {
                  ...p,
                  provider: nextProvider,
                  send_dimensions:
                    nextProvider === 'gemini' ? true : p.send_dimensions,
                }
              : p,
          );
        }}
        optionList={EMBEDDING_PROVIDERS.map(p => ({
          label: p.label,
          value: p.value,
        }))}
      />
      <div className="text-[12px] coz-fg-secondary mt-[4px]">
        {providerMeta.description}
      </div>
    </div>

    <div className="grid grid-cols-2 gap-[12px]">
      <div>
        <div className="text-[13px] mb-[4px]">显示名称</div>
        <Input
          value={editing.name}
          onChange={v => onChange(p => (p ? { ...p, name: v } : p))}
          placeholder="如：百炼 text-embedding-v4 生产"
        />
        <div className="text-[12px] coz-fg-secondary mt-[4px]">
          留空默认展示模型标识
        </div>
      </div>
      <div>
        <div className="text-[13px] mb-[4px]">
          模型标识 (Model){editing.provider === 'http' ? '' : ' *'}
        </div>
        <Input
          value={editing.model}
          onChange={v => {
            onResetTest();
            onChange(p => (p ? { ...p, model: v } : p));
          }}
          placeholder={providerMeta.modelPlaceholder}
        />
        <div className="text-[12px] coz-fg-secondary mt-[4px]">
          传给上游接口的实际模型 ID
        </div>
      </div>
    </div>

    <div>
      <div className="text-[13px] mb-[4px]">
        Base URL{editing.provider === 'http' || editing.by_azure ? ' *' : ''}
      </div>
      <Input
        value={editing.base_url}
        onChange={v => {
          onResetTest();
          onChange(p => (p ? { ...p, base_url: v } : p));
        }}
        placeholder={providerMeta.baseUrlPlaceholder}
      />
    </div>

    {editing.provider !== 'ollama' ? (
      <div>
        <div className="text-[13px] mb-[4px]">
          API Key{getApiKeyLabelSuffix(editing, isEdit)}
        </div>
        <Input
          mode="password"
          value={editing.api_key}
          onChange={v => {
            onResetTest();
            onChange(p => (p ? { ...p, api_key: v } : p));
          }}
          placeholder={isEdit ? '填写新密钥后，保存即替换原密钥' : 'sk-...'}
        />
      </div>
    ) : null}

    <div>
      <div className="text-[13px] mb-[4px]">
        向量维度 (1 ~ 4000){isEdit ? ' *' : '（留空时保存/测试自动探测）'}
      </div>
      <InputNumber
        className="w-full"
        min={1}
        max={4000}
        value={editing.dim ?? undefined}
        placeholder="留空自动识别，或填写如 1024 / 1536"
        onChange={v => {
          const n = Number(v);
          onChange(p =>
            p ? { ...p, dim: Number.isFinite(n) && n > 0 ? n : null } : p,
          );
        }}
      />
      <div className="text-[12px] coz-fg-secondary mt-[4px]">
        须与上游模型实际输出维度一致，可点击左下角「测试连通性」自动识别
      </div>
    </div>
  </>
);

const EmbeddingDefaultAndAdvanced = ({
  editing,
  isEdit,
  isFirstProfile,
  advancedOpen,
  onToggleAdvanced,
  onChange,
}: {
  editing: EditingEmbeddingState;
  isEdit: boolean;
  isFirstProfile: boolean;
  advancedOpen: boolean;
  onToggleAdvanced: () => void;
  onChange: StateUpdater;
}) => {
  const defaultHint =
    !isEdit && isFirstProfile
      ? '首个向量模型将自动设为全局默认。'
      : editing.original?.is_default
        ? '当前已是全局默认模型；如需切换，请在列表中将其他模型「设为默认」。'
        : '开启后，新建知识库及后续发布的知识库新版本将自动使用此模型，已发布的历史版本不受影响。';

  return (
    <>
      <div className="flex flex-col gap-[4px] pt-[2px]">
        <div className="flex items-center gap-[8px]">
          <Switch
            checked={editing.is_default}
            disabled={
              (!isEdit && isFirstProfile) ||
              Boolean(editing.original?.is_default)
            }
            onChange={v => onChange(p => (p ? { ...p, is_default: v } : p))}
          />
          <span className="text-[13px]">设为全局默认向量模型</span>
        </div>
        <div className="text-[12px] coz-fg-secondary">{defaultHint}</div>
      </div>

      <div>
        <Button
          size="small"
          theme="borderless"
          className="!px-0"
          onClick={onToggleAdvanced}
        >
          {advancedOpen
            ? '收起高级选项 ▲'
            : '展开高级选项（批大小 / TLS 校验）▼'}
        </Button>
        <Collapsible isOpen={advancedOpen}>
          <div className="mt-[8px] flex flex-col gap-[10px] rounded-[8px] border border-solid coz-stroke-primary p-[12px]">
            <div>
              <div className="text-[13px] mb-[4px]">
                单批条数 (Max Batch Size, 1 ~ 2048)
              </div>
              <InputNumber
                min={1}
                max={2048}
                value={editing.max_batch_size}
                onChange={v =>
                  onChange(p =>
                    p
                      ? {
                          ...p,
                          max_batch_size: Number(v) || DEFAULT_BATCH_SIZE,
                        }
                      : p,
                  )
                }
              />
            </div>
            <div className="flex flex-col gap-[2px]">
              <div className="flex items-center gap-[8px]">
                <Switch
                  checked={editing.skip_tls_verify}
                  onChange={v =>
                    onChange(p => (p ? { ...p, skip_tls_verify: v } : p))
                  }
                />
                <span className="text-[13px]">跳过 TLS 证书校验</span>
              </div>
              <div className="text-[12px] coz-fg-secondary">
                仅建议在私有部署自签名 HTTPS 证书场景下开启
              </div>
            </div>
          </div>
        </Collapsible>
      </div>
    </>
  );
};

const testEmbeddingProfile = async (
  editing: EditingEmbeddingState,
): Promise<EmbeddingProfileTestResp> =>
  adminFetch<EmbeddingProfileTestResp>(
    '/api/admin/config/embedding_profiles/test',
    {
      method: 'POST',
      body: JSON.stringify({
        ...(editing.profile_id ? { profile_id: editing.profile_id } : {}),
        provider: editing.provider,
        model: editing.model.trim(),
        dim: editing.dim || 0,
        config: buildConfigFromEditing(editing),
        ...(editing.api_key.trim() ? { api_key: editing.api_key.trim() } : {}),
      }),
    },
  );

export const EmbeddingEditModal = ({
  editing,
  saving,
  isFirstProfile,
  onChange,
  onCancel,
  onSave,
}: EmbeddingEditModalProps) => {
  const [presetKey, setPresetKey] = useState('');
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testRes, setTestRes] = useState<EmbeddingProfileTestResp | null>(null);

  const visible = Boolean(editing);
  const editingProfileId = editing?.profile_id;

  useEffect(() => {
    setPresetKey('');
    setAdvancedOpen(false);
    setTestRes(null);
  }, [editingProfileId, visible]);

  const providerMeta = useMemo(
    () =>
      (editing && EMBEDDING_PROVIDER_MAP[editing.provider]) ||
      EMBEDDING_PROVIDERS[0],
    [editing],
  );

  const isEdit = Boolean(editingProfileId);
  const refCount = getTotalRefCount(editing?.original);

  const handleTest = async () => {
    if (!editing) {
      return;
    }
    setTesting(true);
    setTestRes(null);
    try {
      const res = await testEmbeddingProfile(editing);
      setTestRes(res);
      if (res.ok && res.actual_dim > 0 && !editing.dim) {
        onChange(p => (p ? { ...p, dim: res.actual_dim } : p));
      }
    } catch (e) {
      setTestRes({
        ok: false,
        actual_dim: 0,
        latency_ms: 0,
        error: (e as Error).message,
      });
    } finally {
      setTesting(false);
    }
  };

  return (
    <Modal
      title={
        isEdit ? '编辑向量模型' : '新增向量模型（保存前自动校验连通性与维度）'
      }
      visible={visible}
      onCancel={onCancel}
      width={620}
      footer={
        <div className="flex items-center justify-between w-full">
          <Button loading={testing} onClick={handleTest}>
            测试连通性
          </Button>
          <div className="flex items-center gap-[8px]">
            <Button onClick={onCancel}>取消</Button>
            <Button
              color="hgltplus"
              className="!bg-[#2B5CFF]"
              loading={saving}
              onClick={onSave}
            >
              保存
            </Button>
          </div>
        </div>
      }
    >
      {editing ? (
        <div className="flex flex-col gap-[12px] max-h-[68vh] overflow-y-auto pr-[4px]">
          {!isEdit ? (
            <PresetSelector
              selectedKey={presetKey}
              onSelect={key => {
                setPresetKey(key);
                setTestRes(null);
                const preset = EMBEDDING_PRESETS.find(p => p.key === key);
                if (preset) {
                  onChange(prev =>
                    prev ? applyPresetToEditingState(prev, preset) : prev,
                  );
                }
              }}
            />
          ) : null}

          {isEdit && refCount > 0 ? (
            <Banner
              type="info"
              fullMode={false}
              closeIcon={null}
              description={
                `该模型正被 ${editing.original?.knowledge_count || 0} 个知识库草稿、` +
                `${editing.original?.active_release_count || 0} 个生效版本引用。` +
                '仅修改名称、API Key、批大小或 TLS 设置不会影响历史版本；修改协议、模型标识、地址或维度需二次风险确认。'
              }
            />
          ) : null}

          <EmbeddingCoreFields
            editing={editing}
            isEdit={isEdit}
            providerMeta={providerMeta}
            onChange={onChange}
            onResetTest={() => setTestRes(null)}
          />

          <ProtocolSpecificFields editing={editing} onChange={onChange} />

          <EmbeddingDefaultAndAdvanced
            editing={editing}
            isEdit={isEdit}
            isFirstProfile={isFirstProfile}
            advancedOpen={advancedOpen}
            onToggleAdvanced={() => setAdvancedOpen(o => !o)}
            onChange={onChange}
          />

          <TestResultBar
            testRes={testRes}
            editing={editing}
            onApplyDim={dim => onChange(p => (p ? { ...p, dim } : p))}
          />
        </div>
      ) : null}
    </Modal>
  );
};
