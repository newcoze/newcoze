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
  Banner,
  Button,
  Input,
  InputNumber,
  Select,
  Switch,
  Toast,
} from '@coze-arch/coze-design';

import {
  DEFAULT_RERANK_TIMEOUT_SECONDS,
  MAX_RERANK_TIMEOUT_SECONDS,
  MIN_RERANK_TIMEOUT_SECONDS,
  getRerankPresetGroups,
  getRerankPresets,
  getRerankProviderMap,
  getRerankProviders,
  normalizeRerankProvider,
  type RerankProvider,
  type RerankProviderMeta,
} from './rerank-types';
import { adminFetch, type RerankConfig, type RerankTestResp } from './api';
import { isValidHttpUrl } from './validators';
import {
  AdminField,
  AdminFieldGrid,
  AdminFormActions,
  AdminFormSection,
} from './admin-form-ui';

const SCORE_DECIMALS = 4;

interface RerankFormState {
  enabled: boolean;
  provider: RerankProvider;
  baseUrl: string;
  model: string;
  apiKey: string;
  apiKeyMasked: string;
  clearApiKey: boolean;
  timeoutSeconds: number;
  skipTlsVerify: boolean;
}

const INITIAL_RERANK_STATE: RerankFormState = {
  enabled: false,
  provider: 'cohere',
  baseUrl: '',
  model: '',
  apiKey: '',
  apiKeyMasked: '',
  clearApiKey: false,
  timeoutSeconds: DEFAULT_RERANK_TIMEOUT_SECONDS,
  skipTlsVerify: false,
};

const buildRerankPayload = (s: RerankFormState) => ({
  enabled: s.enabled,
  provider: s.provider,
  base_url: s.baseUrl.trim(),
  model: s.model.trim(),
  timeout_seconds: s.timeoutSeconds || DEFAULT_RERANK_TIMEOUT_SECONDS,
  skip_tls_verify: s.skipTlsVerify,
  clear_api_key: s.clearApiKey,
  ...(s.apiKey.trim() ? { api_key: s.apiKey.trim() } : {}),
});

const RerankTestResultBar = ({ result }: { result: RerankTestResp | null }) => {
  if (!result) {
    return null;
  }
  if (!result.ok) {
    return (
      <Banner
        type="danger"
        fullMode={false}
        closeIcon={null}
        description={tr(
          `连通性测试失败：${result.error || '未知错误'}`,
          `Connection test failed: ${result.error || 'Unknown error'}`,
        )}
      />
    );
  }
  const scoreText =
    typeof result.top_score === 'number'
      ? tr(
          `，最高相关度得分 ${result.top_score.toFixed(SCORE_DECIMALS)}`,
          `, top relevance score ${result.top_score.toFixed(SCORE_DECIMALS)}`,
        )
      : '';
  const matchText =
    result.top_match === false
      ? tr(
          '（测试样例的首条排序结果与预期不完全一致，请确认模型标识是否正确）',
          ' (sample top result differed from expected—verify the model ID)',
        )
      : '';
  return (
    <Banner
      type="success"
      fullMode={false}
      closeIcon={null}
      description={tr(
        `连接成功，耗时 ${result.latency_ms}ms，返回 ${result.count ?? 0} 条精排结果${scoreText}${matchText}`,
        `Connected in ${result.latency_ms}ms — returned ${result.count ?? 0} reranked items${scoreText}${matchText}`,
      )}
    />
  );
};

const RerankPresetSelector = ({
  selectedKey,
  onSelect,
}: {
  selectedKey: string;
  onSelect: (key: string) => void;
}) => {
  const groups = getRerankPresetGroups();
  const presets = getRerankPresets();
  return (
    <Select
      className="w-full"
      placeholder={tr(
        '选择供应商后自动预填接口格式、地址与推荐模型',
        'Select a provider to pre-fill format, base URL, and model ID',
      )}
      value={selectedKey || undefined}
      showClear
      onChange={v => onSelect(v ? String(v) : '')}
    >
      {groups.map(group => (
        <Select.OptGroup key={group.key} label={group.label}>
          {presets
            .filter(p => p.groupKey === group.key)
            .map(preset => (
              <Select.Option key={preset.key} value={preset.key}>
                {preset.label}
              </Select.Option>
            ))}
        </Select.OptGroup>
      ))}
    </Select>
  );
};

const RerankApiKeyControl = ({
  state,
  onApiKeyChange,
  onToggleClear,
}: {
  state: RerankFormState;
  onApiKeyChange: (val: string) => void;
  onToggleClear: () => void;
}) => (
  <div className="flex items-center gap-[8px] w-full">
    <Input
      className="flex-1"
      mode="password"
      value={state.apiKey}
      disabled={state.clearApiKey}
      onChange={onApiKeyChange}
      placeholder={
        state.clearApiKey
          ? tr('保存后将清空已存密钥', 'Saved key will be cleared upon saving')
          : state.apiKeyMasked
            ? tr(
                '留空保留原密钥，填写新值则替换',
                'Leave blank to keep current key, or enter new key',
              )
            : 'sk-...'
      }
    />
    {state.apiKeyMasked ? (
      <Button
        color="primary"
        type={state.clearApiKey ? 'primary' : 'tertiary'}
        onClick={onToggleClear}
      >
        {state.clearApiKey
          ? tr('取消清空', 'Keep Key')
          : tr('清空密钥', 'Clear Key')}
      </Button>
    ) : null}
  </div>
);

const getApiKeyHint = (
  state: RerankFormState,
  meta: RerankProviderMeta,
): string => {
  if (state.clearApiKey) {
    return tr(
      '已标记清空，点击下方「保存重排配置」后生效',
      'Marked for removal—click "Save Rerank Settings" below to apply',
    );
  }
  if (state.apiKeyMasked) {
    return tr(
      `当前已保存 ${state.apiKeyMasked}，留空保留原密钥；${meta.apiKeyHint}`,
      `Saved (${state.apiKeyMasked}) — leave blank to keep; ${meta.apiKeyHint}`,
    );
  }
  return meta.apiKeyHint;
};

const useRerankFormState = () => {
  const [state, setState] = useState<RerankFormState>(INITIAL_RERANK_STATE);
  const [presetKey, setPresetKey] = useState('');
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<RerankTestResp | null>(null);

  const loadRerank = useCallback(async () => {
    const data = await adminFetch<RerankConfig>('/api/admin/config/rerank');
    setState({
      enabled: Boolean(data?.enabled),
      provider: normalizeRerankProvider(data?.provider),
      baseUrl: data?.base_url || '',
      model: data?.model || '',
      apiKey: '',
      apiKeyMasked: data?.api_key_masked || '',
      clearApiKey: false,
      timeoutSeconds: data?.timeout_seconds || DEFAULT_RERANK_TIMEOUT_SECONDS,
      skipTlsVerify: Boolean(data?.skip_tls_verify),
    });
  }, []);

  useEffect(() => {
    setLoading(true);
    loadRerank()
      .catch(e => Toast.error((e as Error).message))
      .finally(() => setLoading(false));
  }, [loadRerank]);

  const updateState = useCallback((patch: Partial<RerankFormState>) => {
    setState(prev => ({ ...prev, ...patch }));
    setTestResult(null);
  }, []);

  const applyPreset = useCallback((key: string) => {
    setPresetKey(key);
    setTestResult(null);
    const preset = getRerankPresets().find(p => p.key === key);
    if (!preset) {
      return;
    }
    setState(prev => ({
      ...prev,
      provider: preset.provider,
      baseUrl: preset.base_url,
      model: preset.model,
    }));
  }, []);

  const validateRerank = useCallback((s: RerankFormState): string | null => {
    const baseUrl = s.baseUrl.trim();
    if (baseUrl && !isValidHttpUrl(baseUrl)) {
      return tr(
        '接口地址 (Base URL) 格式不正确，需以 http:// 或 https:// 开头',
        'Base URL must be a valid http:// or https:// URL',
      );
    }
    if ((s.provider === 'cohere' || s.provider === 'tei') && !baseUrl) {
      return tr('请填写接口地址 (Base URL)', 'Please enter the Base URL');
    }
    if (s.provider !== 'tei' && !s.model.trim()) {
      return tr('请填写模型标识 (Model)', 'Please enter the model identifier');
    }
    return null;
  }, []);

  const handleTest = useCallback(async () => {
    const validationErr = validateRerank(state);
    if (validationErr) {
      setTestResult({
        ok: false,
        latency_ms: 0,
        error: validationErr,
      });
      return;
    }
    setTesting(true);
    setTestResult(null);
    try {
      const res = await adminFetch<RerankTestResp>(
        '/api/admin/config/rerank/test',
        {
          method: 'POST',
          body: JSON.stringify(buildRerankPayload(state)),
        },
      );
      setTestResult(res);
    } catch (e) {
      setTestResult({
        ok: false,
        latency_ms: 0,
        error: (e as Error).message,
      });
    } finally {
      setTesting(false);
    }
  }, [state, validateRerank]);

  const handleSave = useCallback(async () => {
    if (state.enabled) {
      const validationErr = validateRerank(state);
      if (validationErr) {
        Toast.warning(validationErr);
        return;
      }
    }
    setSaving(true);
    try {
      await adminFetch('/api/admin/config/rerank', {
        method: 'POST',
        body: JSON.stringify(buildRerankPayload(state)),
      });
      await loadRerank();
      Toast.success(
        tr('精排模型配置已保存并立即生效', 'Rerank settings saved and applied'),
      );
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  }, [state, loadRerank]);

  return {
    state,
    presetKey,
    loading,
    saving,
    testing,
    testResult,
    updateState,
    applyPreset,
    handleTest,
    handleSave,
  };
};

const RerankAdvancedFields = ({
  state,
  onUpdate,
}: {
  state: RerankFormState;
  onUpdate: (patch: Partial<RerankFormState>) => void;
}) => (
  <>
    <AdminField
      label={tr('请求超时（秒）', 'Request Timeout (sec)')}
      hint={tr(
        `单次精排调用超时上限（${MIN_RERANK_TIMEOUT_SECONDS} ~ ${MAX_RERANK_TIMEOUT_SECONDS} 秒，默认 ${DEFAULT_RERANK_TIMEOUT_SECONDS} 秒）`,
        `Per-request timeout for rerank calls (${MIN_RERANK_TIMEOUT_SECONDS} ~ ${MAX_RERANK_TIMEOUT_SECONDS} sec, default ${DEFAULT_RERANK_TIMEOUT_SECONDS} sec)`,
      )}
    >
      <InputNumber
        className="w-[180px]"
        min={MIN_RERANK_TIMEOUT_SECONDS}
        max={MAX_RERANK_TIMEOUT_SECONDS}
        value={state.timeoutSeconds}
        onChange={v =>
          onUpdate({
            timeoutSeconds: Number(v) || DEFAULT_RERANK_TIMEOUT_SECONDS,
          })
        }
      />
    </AdminField>

    <AdminField
      label={tr('跳过 HTTPS 证书校验', 'Skip TLS Certificate Verification')}
      hint={tr(
        '仅在对接使用自签名证书的内网私有化服务时开启',
        'Enable only for internal self-hosted services using self-signed HTTPS certificates',
      )}
    >
      <Switch
        checked={state.skipTlsVerify}
        onChange={v => onUpdate({ skipTlsVerify: v })}
      />
    </AdminField>
  </>
);

export const RerankConfigSection = () => {
  const {
    state,
    presetKey,
    loading,
    saving,
    testing,
    testResult,
    updateState,
    applyPreset,
    handleTest,
    handleSave,
  } = useRerankFormState();

  const providers = getRerankProviders();
  const providerMeta = getRerankProviderMap()[state.provider] || providers[0];

  return (
    <>
      <AdminFormSection
        title={tr('检索精排模型（Rerank）', 'Retrieval Rerank Model')}
        description={tr(
          '在知识库初筛召回候选片段后，结合用户提问与片段全文进行二次相关性精排，把最契合的参考内容排到前列，提升工作流回答与 SDK 检索的准确度。支持主流云厂商与私有推理服务，保存后立即生效。',
          'Re-scores candidate chunks against the full query after initial recall so the most relevant passages rank first—improving answer accuracy across workflows and SDK retrieval calls. Supports cloud and self-hosted endpoints and takes effect immediately upon saving.',
        )}
        divided={false}
      >
        <AdminFieldGrid>
          <AdminField
            label={tr('启用检索二次精排', 'Enable Retrieval Reranking')}
            hint={tr(
              '开启后，知识库召回结果将经过精排模型按语义契合度重新排序后再交给大模型或返回给调用方',
              'When enabled, recalled knowledge chunks are re-ordered by relevance before being passed to LLMs or returned to SDK callers',
            )}
          >
            <Switch
              checked={state.enabled}
              onChange={v => updateState({ enabled: v })}
            />
          </AdminField>

          <AdminField
            label={tr('快速套用供应商模板', 'Quick-Fill Provider Template')}
            hint={tr(
              '可选，选择后自动预填接口格式、地址与推荐模型标识',
              'Optional: pre-fills API format, base URL, and recommended model ID',
            )}
          >
            <RerankPresetSelector
              selectedKey={presetKey}
              onSelect={applyPreset}
            />
          </AdminField>

          <AdminField
            label={tr('接口格式', 'API Format')}
            hint={providerMeta.description}
            required
          >
            <Select
              className="w-full"
              value={state.provider}
              onChange={v =>
                updateState({ provider: normalizeRerankProvider(String(v)) })
              }
              optionList={providers.map(p => ({
                label: p.label,
                value: p.value,
              }))}
            />
          </AdminField>

          <AdminField
            label="Base URL"
            hint={providerMeta.baseUrlHint}
            required={
              state.enabled &&
              state.provider !== 'dashscope' &&
              state.provider !== 'voyage'
            }
          >
            <Input
              className="w-full"
              value={state.baseUrl}
              onChange={v => updateState({ baseUrl: v })}
              placeholder={providerMeta.baseUrlPlaceholder}
            />
          </AdminField>

          {providerMeta.modelRequired ? (
            <AdminField
              label={tr('模型标识 (Model)', 'Model ID')}
              hint={tr(
                '请求上游精排服务时传入的实际模型名称',
                'Exact model identifier sent to the upstream rerank service',
              )}
              required={state.enabled}
            >
              <Input
                className="w-full"
                value={state.model}
                onChange={v => updateState({ model: v })}
                placeholder={providerMeta.modelPlaceholder}
              />
            </AdminField>
          ) : null}

          <AdminField label="API Key" hint={getApiKeyHint(state, providerMeta)}>
            <RerankApiKeyControl
              state={state}
              onApiKeyChange={v =>
                updateState({ apiKey: v, clearApiKey: false })
              }
              onToggleClear={() =>
                updateState({
                  clearApiKey: !state.clearApiKey,
                  apiKey: '',
                })
              }
            />
          </AdminField>

          <RerankAdvancedFields state={state} onUpdate={updateState} />
        </AdminFieldGrid>

        {testResult ? (
          <div className="pt-[12px]">
            <RerankTestResultBar result={testResult} />
          </div>
        ) : null}
      </AdminFormSection>

      <AdminFormActions>
        <Button
          color="hgltplus"
          className="nc-btn-primary"
          loading={saving || loading}
          onClick={handleSave}
        >
          {tr('保存重排配置', 'Save Rerank Settings')}
        </Button>
        <Button
          color="primary"
          loading={testing}
          disabled={loading}
          onClick={handleTest}
        >
          {tr('测试连通性', 'Test Connection')}
        </Button>
      </AdminFormActions>
    </>
  );
};
