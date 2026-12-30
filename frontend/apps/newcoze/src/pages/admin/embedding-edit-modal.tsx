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

import { useEffect, useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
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
  applyPresetToEditingState,
  buildConfigFromEditing,
  getEmbeddingPresets,
  getEmbeddingProviderMap,
  getEmbeddingProviders,
  getTotalRefCount,
  type EditingEmbeddingState,
  type EmbeddingProvider,
  type EmbeddingProviderMeta,
} from './embedding-types';
import { validateEmbeddingForm } from './validators';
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
      ? tr(
          `（已保存 ${editing.api_key_masked}，留空保留原密钥）`,
          ` (saved ${editing.api_key_masked}; leave blank to keep)`,
        )
      : tr('（留空保留原密钥）', ' (leave blank to keep current key)');
  }
  if (editing.provider === 'openai' || editing.provider === 'http') {
    return tr(
      '（内网免鉴权服务可留空）',
      ' (optional for unauthenticated intranet services)',
    );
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
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
        {tr('接口格式 *', 'API Format *')}
      </div>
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
        optionList={getEmbeddingProviders().map(p => ({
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
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          {tr('显示名称', 'Display Name')}
        </div>
        <Input
          value={editing.name}
          onChange={v => onChange(p => (p ? { ...p, name: v } : p))}
          placeholder={tr(
            '如：百炼 text-embedding-v4 生产',
            'e.g. OpenAI Embedding v3 (Prod)',
          )}
        />
        <div className="text-[12px] coz-fg-secondary mt-[4px]">
          {tr(
            '留空时默认展示模型标识',
            'Defaults to the Model ID if left blank',
          )}
        </div>
      </div>
      <div>
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          {tr('模型标识 (Model)', 'Model ID')}
          {editing.provider === 'http' ? '' : ' *'}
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
          {tr(
            '请求上游向量服务时传入的模型名称',
            'Exact model name passed to the upstream embedding endpoint',
          )}
        </div>
      </div>
    </div>

    <div>
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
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
        <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
          API Key{getApiKeyLabelSuffix(editing, isEdit)}
        </div>
        <Input
          mode="password"
          value={editing.api_key}
          onChange={v => {
            onResetTest();
            onChange(p => (p ? { ...p, api_key: v } : p));
          }}
          placeholder={
            isEdit
              ? tr(
                  '填写新密钥后保存即替换原密钥',
                  'Enter new key to replace existing one',
                )
              : 'sk-...'
          }
        />
      </div>
    ) : null}

    <div>
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
        {tr('向量维度 (1 ~ 4000)', 'Vector Dimension (1 ~ 4000)')}
        {isEdit
          ? ' *'
          : tr(
              '（留空可在测试或保存时自动识别）',
              ' (leave blank to auto-detect on test/save)',
            )}
      </div>
      <InputNumber
        className="w-full"
        min={1}
        max={4000}
        value={editing.dim ?? undefined}
        placeholder={tr(
          '留空自动识别，或填写如 1024 / 1536',
          'Leave blank to auto-detect, or enter e.g. 1024 / 1536',
        )}
        onChange={v => {
          const n = Number(v);
          onChange(p =>
            p ? { ...p, dim: Number.isFinite(n) && n > 0 ? n : null } : p,
          );
        }}
      />
      <div className="text-[12px] coz-fg-secondary mt-[4px]">
        {tr(
          '需与该模型实际输出的向量长度一致；不确定时可留空并点击左下角「测试连通性」自动识别',
          'Must match the actual vector length returned by the model; click "Test Connection" below to detect automatically',
        )}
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
      ? tr(
          '首个接入的向量模型将自动设为全局默认。',
          'The first embedding model is automatically set as the global default.',
        )
      : editing.original?.is_default
        ? tr(
            '当前已是全局默认模型；如需切换，请在列表中将其他模型「设为默认」。',
            'Already the global default; to switch, click "Set Default" on another model in the list.',
          )
        : tr(
            '开启后，新建知识库及后续新发布的知识库版本将采用此模型，线上已发布版本不受影响。',
            'When enabled, new knowledge bases and future published versions will use this model; live versions remain unaffected.',
          );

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
          <span className="text-[13px]">
            {tr(
              '设为全局默认向量模型',
              'Set as Global Default Embedding Model',
            )}
          </span>
        </div>
        <div className="text-[12px] coz-fg-secondary">{defaultHint}</div>
      </div>

      <div>
        <Button
          color="secondary"
          size="small"
          theme="borderless"
          className="!px-0"
          onClick={onToggleAdvanced}
        >
          {advancedOpen
            ? tr('收起高级选项 ▲', 'Hide Advanced Options ▲')
            : tr(
                '展开高级选项（单批条数 / HTTPS 证书校验）▼',
                'Show Advanced Options (Batch Size / TLS Verification) ▼',
              )}
        </Button>
        <Collapsible isOpen={advancedOpen}>
          <div className="mt-[8px] flex flex-col gap-[10px] rounded-[8px] border border-solid coz-stroke-primary p-[12px]">
            <div>
              <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
                {tr(
                  '文档入库单批条数 (Max Batch Size, 1 ~ 2048)',
                  'Indexing Batch Size (1 ~ 2048)',
                )}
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
                <span className="text-[13px]">
                  {tr(
                    '跳过 HTTPS 证书校验',
                    'Skip TLS Certificate Verification',
                  )}
                </span>
              </div>
              <div className="text-[12px] coz-fg-secondary">
                {tr(
                  '仅在对接使用自签名证书的内网私有化服务时开启',
                  'Enable only for internal self-hosted services using self-signed HTTPS certificates',
                )}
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

  const providers = getEmbeddingProviders();
  const providerMap = getEmbeddingProviderMap();
  const providerMeta =
    (editing && providerMap[editing.provider]) || providers[0];

  const isEdit = Boolean(editingProfileId);
  const refCount = getTotalRefCount(editing?.original);

  const handleTest = async () => {
    if (!editing) {
      return;
    }
    const validationErr = validateEmbeddingForm(editing);
    if (validationErr) {
      setTestRes({
        ok: false,
        actual_dim: 0,
        latency_ms: 0,
        error: validationErr,
      });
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
        isEdit
          ? tr('编辑向量模型', 'Edit Embedding Model')
          : tr(
              '新增向量模型（保存前自动校验连通性与维度）',
              'New Embedding Model (Auto-Checks Connectivity & Dimension)',
            )
      }
      visible={visible}
      onCancel={onCancel}
      width={560}
      footer={
        <div className="flex items-center justify-between w-full">
          <Button color="primary" loading={testing} onClick={handleTest}>
            {tr('测试连通性', 'Test Connection')}
          </Button>
          <div className="flex items-center gap-[8px]">
            <Button color="primary" onClick={onCancel}>
              {tr('取消', 'Cancel')}
            </Button>
            <Button
              color="hgltplus"
              className="nc-btn-primary"
              loading={saving}
              onClick={onSave}
            >
              {tr('保存', 'Save')}
            </Button>
          </div>
        </div>
      }
    >
      {editing ? (
        <div className="flex flex-col gap-[14px]">
          {!isEdit ? (
            <PresetSelector
              selectedKey={presetKey}
              onSelect={key => {
                setPresetKey(key);
                setTestRes(null);
                const preset = getEmbeddingPresets().find(p => p.key === key);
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
              description={tr(
                `该模型正被 ${editing.original?.knowledge_count || 0} 个知识库草稿、${editing.original?.active_release_count || 0} 个线上生效版本使用。仅更新显示名称、密钥、单批条数或证书选项不会影响线上检索；变更接口格式、模型标识、地址或维度需二次风险确认。`,
                `Currently used by ${editing.original?.knowledge_count || 0} knowledge drafts and ${editing.original?.active_release_count || 0} live versions. Updating only the display name, API key, batch size, or TLS setting is safe for live retrieval; changing the format, model ID, URL, or dimension requires confirmation.`,
              )}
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
