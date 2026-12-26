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

import {
  Banner,
  Button,
  Input,
  InputNumber,
  Select,
  Switch,
  Toast,
} from '@coze-arch/coze-design';

import { adminFetch, type RerankConfig } from './api';
import {
  AdminField,
  AdminFieldGrid,
  AdminFormActions,
  AdminFormSection,
  AdminPageShell,
} from './admin-form-ui';

interface EmbeddingProfileView {
  profile_id: string;
  provider: string;
  model: string;
  dim: number;
  config_json: string;
  api_key_masked: string;
  has_api_key: boolean;
  is_default: boolean;
}

const PROVIDER_OPTIONS = [
  { label: 'OpenAI 兼容 (OpenAI / vLLM / OneAPI)', value: 'openai' },
  { label: 'ARK (火山方舟)', value: 'ark' },
  { label: 'Ollama', value: 'ollama' },
  { label: 'HTTP', value: 'http' },
];

interface EmbeddingProfileListResp {
  profiles?: EmbeddingProfileView[];
}

interface SpaceListResp {
  bot_space_list?: Array<{ id?: string | number }>;
  data?: {
    bot_space_list?: Array<{ id?: string | number }>;
  };
}

interface EmbeddingSectionProps {
  provider: string;
  setProvider: (v: string) => void;
  model: string;
  setModel: (v: string) => void;
  baseUrl: string;
  setBaseUrl: (v: string) => void;
  apiKey: string;
  setApiKey: (v: string) => void;
  apiKeyMasked: string;
  dims: number;
  setDims: (v: number) => void;
  loading: boolean;
  saving: boolean;
  onSave: () => void;
}

const EmbeddingConfigSection = ({
  provider,
  setProvider,
  model,
  setModel,
  baseUrl,
  setBaseUrl,
  apiKey,
  setApiKey,
  apiKeyMasked,
  dims,
  setDims,
  loading,
  saving,
  onSave,
}: EmbeddingSectionProps) => (
  <>
    <AdminFormSection
      title="向量模型（全局默认 Profile）"
      description="保存后作为新建知识库的默认向量模型；已有知识库需在发布面板「应用到当前知识库」切换，已发布版本沿用发布时固化的配置。"
    >
      <AdminFieldGrid>
        <AdminField
          label="Embedding 类型"
          hint="决定知识库文档向量化与语义检索时调用的接口协议"
        >
          <Select
            value={provider}
            onChange={v => setProvider(String(v))}
            optionList={PROVIDER_OPTIONS}
            className="w-full"
          />
        </AdminField>
        <AdminField
          label="模型名称"
          hint="知识库文档切片入库与召回查询时实际调用的向量模型标识"
        >
          <Input
            className="w-full"
            value={model}
            onChange={setModel}
            placeholder="qwen3-embedding-8b"
          />
        </AdminField>
        <AdminField
          label="Base URL"
          hint="向量化服务的 API 地址，影响知识库文档解析入库与检索请求"
        >
          <Input
            className="w-full"
            value={baseUrl}
            onChange={setBaseUrl}
            placeholder="https://qianfan.baidubce.com/v2"
          />
        </AdminField>
        <AdminField
          label="API Key"
          hint={
            apiKeyMasked
              ? `调用向量模型接口的鉴权密钥；当前已保存 ${apiKeyMasked}，留空保留原密钥`
              : '调用向量模型接口的鉴权密钥；留空时相同配置沿用原密钥，新配置尝试继承全局 Embedding 配置密钥'
          }
        >
          <Input
            className="w-full"
            mode="password"
            value={apiKey}
            onChange={setApiKey}
          />
        </AdminField>
        <AdminField
          label="向量维度"
          hint="知识库向量存储与相似度检索的维度，须与所选模型实际输出维度一致（1~4000）"
        >
          <InputNumber
            className="w-full"
            value={dims}
            onChange={v => setDims(Number(v) > 0 ? Number(v) : dims)}
          />
        </AdminField>
      </AdminFieldGrid>
    </AdminFormSection>

    <AdminFormActions>
      <Button
        color="hgltplus"
        className="!bg-[#2B5CFF]"
        loading={saving || loading}
        onClick={onSave}
      >
        保存并设为默认
      </Button>
    </AdminFormActions>
  </>
);

const RerankConfigSection = () => {
  const [enabled, setEnabled] = useState(false);
  const [baseUrl, setBaseUrl] = useState('');
  const [model, setModel] = useState('');
  const [apiKey, setApiKey] = useState('');
  const [apiKeyMasked, setApiKeyMasked] = useState('');
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const loadRerank = async () => {
    const data = await adminFetch<RerankConfig>('/api/admin/config/rerank');
    setEnabled(Boolean(data?.enabled));
    setBaseUrl(data?.base_url || '');
    setModel(data?.model || '');
    setApiKeyMasked(data?.api_key_masked || '');
  };

  useEffect(() => {
    setLoading(true);
    loadRerank()
      .catch(e => Toast.error((e as Error).message))
      .finally(() => setLoading(false));
  }, []);

  const handleSaveRerank = async () => {
    setSaving(true);
    try {
      await adminFetch('/api/admin/config/rerank', {
        method: 'POST',
        body: JSON.stringify({
          enabled,
          base_url: baseUrl.trim(),
          model: model.trim(),
          ...(apiKey.trim() ? { api_key: apiKey.trim() } : {}),
        }),
      });
      setApiKey('');
      await loadRerank();
      Toast.success('Cross-Encoder 重排配置已保存并热重载');
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <AdminFormSection
        title="重排模型（Cross-Encoder Rerank）"
        description="兼容 TEI / vLLM / Xinference 的 HTTP /rerank 接口；未启用或留空时回退至全局 VikingDB 重排配置（若已配置）。API Key 加密存储。"
        divided={false}
      >
        <AdminFieldGrid>
          <AdminField
            label="启用 Cross-Encoder 重排"
            hint="开启后对知识库召回的候选片段进行二次语义精排，提升检索相关性"
          >
            <Switch checked={enabled} onChange={setEnabled} />
          </AdminField>
          <AdminField
            label="Base URL"
            hint="重排服务接口地址（自动补全 /rerank），影响知识库检索重排请求"
          >
            <Input
              className="w-full"
              value={baseUrl}
              onChange={setBaseUrl}
              placeholder="https://api.example.com/v1"
            />
          </AdminField>
          <AdminField
            label="模型名称"
            hint="执行知识库片段重排的模型标识，留空默认 bge-reranker-v2-m3"
          >
            <Input
              className="w-full"
              value={model}
              onChange={setModel}
              placeholder="bge-reranker-v2-m3"
            />
          </AdminField>
          <AdminField
            label="API Key"
            hint={
              apiKeyMasked
                ? `调用重排服务的鉴权密钥；当前已保存 ${apiKeyMasked}，留空保留原密钥`
                : '调用重排服务的鉴权密钥（可选），留空保留已保存的密钥'
            }
          >
            <Input
              className="w-full"
              mode="password"
              value={apiKey}
              onChange={setApiKey}
            />
          </AdminField>
        </AdminFieldGrid>
      </AdminFormSection>

      <AdminFormActions>
        <Button
          color="hgltplus"
          className="!bg-[#2B5CFF]"
          loading={saving || loading}
          onClick={handleSaveRerank}
        >
          保存重排配置
        </Button>
      </AdminFormActions>
    </>
  );
};

export const AdminKnowledgePage = () => {
  const [spaceId, setSpaceId] = useState('');
  const [provider, setProvider] = useState('openai');
  const [baseUrl, setBaseUrl] = useState('');
  const [model, setModel] = useState('');
  const [apiKey, setApiKey] = useState('');
  const [apiKeyMasked, setApiKeyMasked] = useState('');
  const [dims, setDims] = useState(1024);
  const [configObj, setConfigObj] = useState<Record<string, unknown>>({});
  const [defaultProfile, setDefaultProfile] =
    useState<EmbeddingProfileView | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const loadProfiles = async (sid: string) => {
    const resp = await adminFetch<EmbeddingProfileListResp>(
      '/api/knowledge/embedding_profile/list',
      {
        method: 'POST',
        body: JSON.stringify({ space_id: sid }),
      },
    );
    const profiles: EmbeddingProfileView[] = resp?.profiles || [];
    const def = profiles.find(p => p.is_default) || profiles[0];
    if (!def) {
      setDefaultProfile(null);
      return;
    }
    setDefaultProfile(def);
    let cfg: Record<string, unknown> = {};
    try {
      cfg = JSON.parse(def.config_json || '{}') as Record<string, unknown>;
    } catch {
      cfg = {};
    }
    setProvider(def.provider || 'openai');
    setBaseUrl(typeof cfg.base_url === 'string' ? cfg.base_url : '');
    setModel(def.model || '');
    setDims(Number(def.dim) || 1024);
    setConfigObj(cfg);
    setApiKeyMasked(def.api_key_masked || '');
  };

  useEffect(() => {
    let active = true;
    setLoading(true);
    (async () => {
      const spaceResp = await adminFetch<SpaceListResp>(
        '/api/playground_api/space/list',
        {
          method: 'POST',
          body: '{}',
        },
      );
      // adminFetch already unwraps the `data` envelope for /api/playground_api/*.
      const sid = String(
        spaceResp?.bot_space_list?.[0]?.id ||
          spaceResp?.data?.bot_space_list?.[0]?.id ||
          '',
      );
      if (!active) {
        return;
      }
      setSpaceId(sid);
      if (sid) {
        await loadProfiles(sid);
      }
    })()
      .catch(e => Toast.error((e as Error).message))
      .finally(() => {
        if (active) {
          setLoading(false);
        }
      });
    return () => {
      active = false;
    };
  }, []);

  const handleSave = async () => {
    setSaving(true);
    try {
      const nextCfg = { ...configObj, base_url: baseUrl.trim() };
      await adminFetch('/api/knowledge/embedding_profile/save', {
        method: 'POST',
        body: JSON.stringify({
          space_id: spaceId,
          provider,
          model: model.trim(),
          dim: Number(dims),
          config_json: JSON.stringify(nextCfg),
          ...(apiKey.trim() ? { api_key: apiKey.trim() } : {}),
          is_default: true,
        }),
      });
      setConfigObj(nextCfg);
      setApiKey('');
      if (spaceId) {
        await loadProfiles(spaceId);
      }
      Toast.success('知识库默认 Embedding Profile 已保存');
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminPageShell
      title="知识库"
      description="配置知识库文档向量化使用的默认向量模型与检索重排模型。"
    >
      <Banner
        type="info"
        description={
          defaultProfile
            ? `当前默认 Profile：${defaultProfile.model || '未命名模型'}，维度 ${defaultProfile.dim}（ID ${defaultProfile.profile_id}）。向量维度由 Embedding Profile 决定（1~4000），无需与任何环境变量对齐。此处保存只影响新建知识库；已有知识库须在发布面板「应用到当前知识库」切换（会触发全库重嵌入），已发布版本沿用发布时固化的 Profile 与维度，不受影响。`
            : '尚未配置默认 Embedding Profile，请先保存一个向量模型后新建知识库。向量维度由 Profile 决定（1~4000），无需与任何环境变量对齐。'
        }
      />

      <EmbeddingConfigSection
        provider={provider}
        setProvider={setProvider}
        model={model}
        setModel={setModel}
        baseUrl={baseUrl}
        setBaseUrl={setBaseUrl}
        apiKey={apiKey}
        setApiKey={setApiKey}
        apiKeyMasked={apiKeyMasked}
        dims={dims}
        setDims={setDims}
        loading={loading}
        saving={saving}
        onSave={handleSave}
      />

      <RerankConfigSection />
    </AdminPageShell>
  );
};
