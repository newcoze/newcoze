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

export const AdminKnowledgePage = () => {
  const [rawCfg, setRawCfg] = useState<any>({});
  const [provider, setProvider] = useState<number>(1);
  const [baseUrl, setBaseUrl] = useState('');
  const [model, setModel] = useState('');
  const [apiKey, setApiKey] = useState('');
  const [dims, setDims] = useState(1536);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    setLoading(true);
    adminFetch<any>('/api/admin/config/knowledge/get')
      .then(data => {
        const kc = data.knowledge_config || {};
        setRawCfg(kc);
        const conn = kc.embedding_config?.connection;
        if (conn) {
          setProvider(
            kc.embedding_config?.type !== undefined
              ? Number(kc.embedding_config.type)
              : 1,
          );
          setBaseUrl(conn.base_conn_info?.base_url || '');
          setModel(conn.base_conn_info?.model || '');
          setDims(conn.embedding_info?.dims || 1536);
        }
      })
      .catch(e => Toast.error((e as Error).message))
      .finally(() => setLoading(false));
  }, []);

  const handleSave = async () => {
    setSaving(true);
    try {
      const next = {
        ...rawCfg,
        embedding_config: {
          ...(rawCfg.embedding_config || {}),
          type: provider,
          connection: {
            ...(rawCfg.embedding_config?.connection || {}),
            base_conn_info: {
              ...(rawCfg.embedding_config?.connection?.base_conn_info || {}),
              base_url: baseUrl.trim(),
              model: model.trim(),
              ...(apiKey ? { api_key: apiKey } : {}),
            },
            embedding_info: {
              ...(rawCfg.embedding_config?.connection?.embedding_info || {}),
              dims,
            },
          },
        },
      };
      await adminFetch('/api/admin/config/knowledge/save', {
        method: 'POST',
        body: JSON.stringify({ knowledge_config: next }),
      });
      setRawCfg(next);
      setApiKey('');
      Toast.success('知识库向量模型配置已保存并验证维度匹配');
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminPageShell
      title="知识库"
      description="配置知识库 Embedding 向量模型，保存时自动执行一次探针请求校验维度。"
    >
      <Banner
        type="info"
        description="PGVECTOR_DIM 由部署环境变量与数据库 vector 列共同约束（只读），此处设置的模型维度必须与 PGVECTOR_DIM 一致。"
      />

      <AdminFormSection
        title="向量模型"
        description="用于知识库文档切分后的向量化与检索，修改后立即对后续请求生效。"
      >
        <AdminFieldGrid>
          <AdminField label="Embedding 类型">
            <Select
              value={provider}
              onChange={v => setProvider(Number(v))}
              optionList={[
                { label: 'OpenAI 兼容 (OpenAI / vLLM / OneAPI)', value: 1 },
                { label: 'ARK (火山方舟)', value: 0 },
                { label: 'Ollama', value: 2 },
                { label: 'HTTP', value: 4 },
              ]}
              className="w-full"
            />
          </AdminField>
          <AdminField label="模型名称">
            <Input
              className="w-full"
              value={model}
              onChange={setModel}
              placeholder="text-embedding-3-small"
            />
          </AdminField>
          <AdminField label="Base URL" layout="stacked">
            <Input
              className="w-full"
              value={baseUrl}
              onChange={setBaseUrl}
              placeholder="https://api.openai.com/v1"
            />
          </AdminField>
          <AdminField
            label="API Key"
            hint="留空则保留已保存的密钥"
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
              onChange={v => setDims(Number(v) || 1536)}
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
          测试并保存
        </Button>
      </AdminFormActions>
    </AdminPageShell>
  );
};
