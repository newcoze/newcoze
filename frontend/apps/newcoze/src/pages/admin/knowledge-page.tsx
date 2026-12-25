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
  Toast,
} from '@coze-arch/coze-design';

import { adminFetch } from './api';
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

export const AdminKnowledgePage = () => {
  const [spaceId, setSpaceId] = useState('');
  const [provider, setProvider] = useState('openai');
  const [baseUrl, setBaseUrl] = useState('');
  const [model, setModel] = useState('');
  const [apiKey, setApiKey] = useState('');
  const [apiKeyMasked, setApiKeyMasked] = useState('');
  const [dims, setDims] = useState(1024);
  const [configObj, setConfigObj] = useState<Record<string, any>>({});
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const loadProfiles = async (sid: string) => {
    const resp = await adminFetch<any>('/api/knowledge/embedding_profile/list', {
      method: 'POST',
      body: JSON.stringify({ space_id: sid }),
    });
    const profiles: EmbeddingProfileView[] = resp?.profiles || [];
    const def = profiles.find(p => p.is_default) || profiles[0];
    if (!def) {
      return;
    }
    let cfg: Record<string, any> = {};
    try {
      cfg = JSON.parse(def.config_json || '{}');
    } catch {
      cfg = {};
    }
    setProvider(def.provider || 'openai');
    setBaseUrl(cfg.base_url || '');
    setModel(def.model || '');
    setDims(Number(def.dim) || 1024);
    setConfigObj(cfg);
    setApiKeyMasked(def.api_key_masked || '');
  };

  useEffect(() => {
    let active = true;
    setLoading(true);
    (async () => {
      const spaceResp = await adminFetch<any>('/api/playground_api/space/list', {
        method: 'POST',
        body: '{}',
      });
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
      description="配置知识库默认 Embedding Profile（向量模型），供新建知识库与文档向量化使用。"
    >
      <Banner
        type="info"
        description="向量维度必须与 PGVECTOR_DIM 一致（当前 1024）。相同模型配置下 API Key 留空保留原密钥；若修改模型、Base URL 或维度，需重新填写 API Key。"
      />

      <AdminFormSection
        title="向量模型（全局默认 Profile）"
        description="保存后立即对后续知识库文档向量化与检索生效。"
      >
        <AdminFieldGrid>
          <AdminField label="Embedding 类型">
            <Select
              value={provider}
              onChange={v => setProvider(String(v))}
              optionList={PROVIDER_OPTIONS}
              className="w-full"
            />
          </AdminField>
          <AdminField label="模型名称">
            <Input
              className="w-full"
              value={model}
              onChange={setModel}
              placeholder="qwen3-embedding-8b"
            />
          </AdminField>
          <AdminField label="Base URL">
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
                ? `当前已保存：${apiKeyMasked}，留空保留原密钥`
                : '留空保留同配置已保存的密钥'
            }
          >
            <Input
              className="w-full"
              mode="password"
              value={apiKey}
              onChange={setApiKey}
            />
          </AdminField>
          <AdminField label="向量维度" hint="需与 PGVECTOR_DIM 一致">
            <InputNumber
              className="w-full"
              value={dims}
              onChange={v => setDims(Number(v) || 1024)}
            />
          </AdminField>
        </AdminFieldGrid>
      </AdminFormSection>

      <AdminFormActions>
        <Button
          color="hgltplus"
          className="!bg-[#2B5CFF]"
          loading={saving || loading}
          onClick={handleSave}
        >
          保存并设为默认
        </Button>
      </AdminFormActions>
    </AdminPageShell>
  );
};
