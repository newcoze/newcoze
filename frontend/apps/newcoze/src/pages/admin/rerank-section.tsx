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

import { useCallback, useEffect, useMemo, useState } from 'react';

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
  RERANK_PRESET_GROUPS,
  RERANK_PRESETS,
  RERANK_PROVIDER_MAP,
  RERANK_PROVIDERS,
  normalizeRerankProvider,
  type RerankProvider,
  type RerankProviderMeta,
} from './rerank-types';
import { adminFetch, type RerankConfig, type RerankTestResp } from './api';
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
        description={`连通性测试失败：${result.error || '未知错误'}`}
      />
    );
  }
  const scoreText =
    typeof result.top_score === 'number'
      ? `，最高相关分 ${result.top_score.toFixed(SCORE_DECIMALS)}`
      : '';
  const matchText =
    result.top_match === false ? '（注意：样例文档排序未命中预期首条）' : '';
  return (
    <Banner
      type="success"
      fullMode={false}
      closeIcon={null}
      description={`连接成功，耗时 ${result.latency_ms}ms，返回 ${result.count ?? 0} 条结果${scoreText}${matchText}`}
    />
  );
};

const RerankPresetSelector = ({
  selectedKey,
  onSelect,
}: {
  selectedKey: string;
  onSelect: (key: string) => void;
}) => (
  <Select
    className="w-full"
    placeholder="选择常用供应商一键预填协议、地址与推荐模型（不影响自由修改）"
    value={selectedKey || undefined}
    showClear
    onChange={v => onSelect(v ? String(v) : '')}
  >
    {RERANK_PRESET_GROUPS.map(group => (
      <Select.OptGroup key={group} label={group}>
        {RERANK_PRESETS.filter(p => p.group === group).map(preset => (
          <Select.Option key={preset.key} value={preset.key}>
            {preset.label}
          </Select.Option>
        ))}
      </Select.OptGroup>
    ))}
  </Select>
);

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
          ? '保存后将清空已存密钥'
          : state.apiKeyMasked
            ? '留空保留原密钥，填写则替换'
            : 'sk-...'
      }
    />
    {state.apiKeyMasked ? (
      <Button
        type={state.clearApiKey ? 'primary' : 'tertiary'}
        onClick={onToggleClear}
      >
        {state.clearApiKey ? '取消清空' : '清空密钥'}
      </Button>
    ) : null}
  </div>
);

const getApiKeyHint = (
  state: RerankFormState,
  meta: RerankProviderMeta,
): string => {
  if (state.clearApiKey) {
    return '已标记清空，点击「保存重排配置」后生效';
  }
  if (state.apiKeyMasked) {
    return `当前已保存 ${state.apiKeyMasked}，留空保留原密钥；${meta.apiKeyHint}`;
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
    const preset = RERANK_PRESETS.find(p => p.key === key);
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

  const handleTest = useCallback(async () => {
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
  }, [state]);

  const handleSave = useCallback(async () => {
    setSaving(true);
    try {
      await adminFetch('/api/admin/config/rerank', {
        method: 'POST',
        body: JSON.stringify(buildRerankPayload(state)),
      });
      await loadRerank();
      Toast.success('重排模型配置已保存并热重载');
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

const RERANK_TIMEOUT_HINT =
  `单次重排请求超时时间（${MIN_RERANK_TIMEOUT_SECONDS} ~ ` +
  `${MAX_RERANK_TIMEOUT_SECONDS} 秒，默认 ${DEFAULT_RERANK_TIMEOUT_SECONDS} 秒）`;

const RerankAdvancedFields = ({
  state,
  onUpdate,
}: {
  state: RerankFormState;
  onUpdate: (patch: Partial<RerankFormState>) => void;
}) => (
  <>
    <AdminField label="请求超时（秒）" hint={RERANK_TIMEOUT_HINT}>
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
      label="跳过 TLS 证书校验"
      hint="仅建议在私有化部署使用自签名 HTTPS 证书时开启"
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

  const providerMeta = useMemo(
    () => RERANK_PROVIDER_MAP[state.provider] || RERANK_PROVIDERS[0],
    [state.provider],
  );

  return (
    <>
      <AdminFormSection
        title="重排模型（Cross-Encoder Rerank）"
        description="支持 Cohere 兼容（Cohere / Jina / 硅基流动 / 千帆 / 百炼兼容 / vLLM / Xinference）、阿里云百炼原生、Voyage AI 与 HuggingFace TEI 协议。API Key 加密存储，保存后热重载生效。"
        divided={false}
      >
        <AdminFieldGrid>
          <AdminField
            label="启用 Cross-Encoder 重排"
            hint="开启后对知识库召回的候选片段进行二次语义精排，提升检索相关性"
          >
            <Switch
              checked={state.enabled}
              onChange={v => updateState({ enabled: v })}
            />
          </AdminField>

          <AdminField
            label="快速套用供应商模板"
            hint="可选，选择常用供应商自动填充协议、地址与推荐模型"
          >
            <RerankPresetSelector
              selectedKey={presetKey}
              onSelect={applyPreset}
            />
          </AdminField>

          <AdminField label="接口协议" hint={providerMeta.description} required>
            <Select
              className="w-full"
              value={state.provider}
              onChange={v =>
                updateState({ provider: normalizeRerankProvider(String(v)) })
              }
              optionList={RERANK_PROVIDERS.map(p => ({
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
              label="模型标识 (Model)"
              hint="传给上游重排接口的实际模型 ID"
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
          className="!bg-[#2B5CFF]"
          loading={saving || loading}
          onClick={handleSave}
        >
          保存重排配置
        </Button>
        <Button loading={testing} disabled={loading} onClick={handleTest}>
          测试连通性
        </Button>
      </AdminFormActions>
    </>
  );
};
