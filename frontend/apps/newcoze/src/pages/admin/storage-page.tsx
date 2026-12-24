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
  Modal,
  Radio,
  RadioGroup,
  Select,
  Switch,
  Toast,
} from '@coze-arch/coze-design';

import { adminFetch, type StorageConfig } from './api';
import {
  AdminField,
  AdminFieldGrid,
  AdminFormActions,
  AdminFormSection,
  AdminPageShell,
} from './admin-form-ui';

const EMPTY_STORAGE: StorageConfig = {
  type: 'localfs',
  upload_http_scheme: 'http',
  localfs_root: '/data/newcoze-files',
  localfs_url_base: '/api/static',
  s3_endpoint: '',
  s3_region: 'us-east-1',
  s3_bucket: '',
  s3_access_key: '',
  s3_force_path_style: true,
  s3_skip_bucket_check: false,
};

export const AdminStoragePage = () => {
  const [form, setForm] = useState<StorageConfig>(EMPTY_STORAGE);
  const [originalType, setOriginalType] = useState<'localfs' | 's3'>('localfs');
  const [localSecret, setLocalSecret] = useState('');
  const [s3Secret, setS3Secret] = useState('');
  const [testing, setTesting] = useState(false);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    adminFetch<StorageConfig>('/api/admin/config/storage')
      .then(data => {
        setForm({ ...EMPTY_STORAGE, ...data });
        setOriginalType(data.type || 'localfs');
      })
      .catch(e => Toast.error((e as Error).message));
  }, []);

  const buildPayload = (): StorageConfig => ({
    ...form,
    ...(localSecret ? { localfs_url_secret: localSecret } : {}),
    ...(s3Secret ? { s3_secret_key: s3Secret } : {}),
  });

  const handleTest = async () => {
    setTesting(true);
    try {
      await adminFetch('/api/admin/config/storage/test', {
        method: 'POST',
        body: JSON.stringify(buildPayload()),
      });
      Toast.success('存储连通性测试通过');
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setTesting(false);
    }
  };

  const doSave = async () => {
    setSaving(true);
    try {
      await adminFetch('/api/admin/config/storage', {
        method: 'POST',
        body: JSON.stringify(buildPayload()),
      });
      setOriginalType(form.type);
      setLocalSecret('');
      setS3Secret('');
      Toast.success('对象存储配置已保存并热重载');
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const handleSaveClick = () => {
    const switchingBackend = form.type !== originalType;
    Modal.confirm({
      title: switchingBackend
        ? '确认切换对象存储后端？'
        : '确认保存对象存储配置？',
      content: switchingBackend
        ? '切换对象存储（本地目录 ↔ S3）不会自动迁移历史文件。切换前已上传的知识库文档、图标、附件等历史文件将无法在新存储中读取，请确认已知晓风险或已自行完成文件同步。'
        : '保存前系统将自动测试连通性，通过后热重载生效。修改目录/Bucket 同样不会自动迁移历史文件。',
      okText: '确认并保存',
      okButtonProps: switchingBackend ? { type: 'danger' } : undefined,
      onOk: doSave,
    });
  };

  return (
    <AdminPageShell
      title="对象存储"
      description="支持服务器本地目录或 S3 兼容对象存储（AWS S3 / MinIO / RustFS / OSS S3 协议等），保存后多实例通过 Redis 广播热切换。"
    >
      <Banner
        type="warning"
        description="重要提示：切换存储类型或修改 Bucket/根目录不会自动迁移历史文件。"
      />

      <AdminFormSection
        title="存储后端"
        description="选择文件实际落盘的位置。切换后端前请确认历史文件迁移方案。"
      >
        <AdminFieldGrid>
          <AdminField label="存储后端">
            <RadioGroup
              type="button"
              value={form.type}
              onChange={e =>
                setForm(f => ({
                  ...f,
                  type: e.target.value as 'localfs' | 's3',
                }))
              }
            >
              <Radio value="localfs">服务器本地目录 (LocalFS)</Radio>
              <Radio value="s3">S3 兼容对象存储</Radio>
            </RadioGroup>
          </AdminField>

          <AdminField label="签名 URL 协议">
            <Select
              value={form.upload_http_scheme}
              onChange={v =>
                setForm(f => ({ ...f, upload_http_scheme: String(v) }))
              }
              optionList={[
                { label: 'http', value: 'http' },
                { label: 'https', value: 'https' },
              ]}
              className="w-full"
            />
          </AdminField>
        </AdminFieldGrid>
      </AdminFormSection>

      {form.type === 'localfs' ? (
        <AdminFormSection
          title="本地目录配置"
          description="文件将保存在服务器磁盘上，并通过签名 URL 前缀对外访问。"
          divided={false}
        >
          <AdminFieldGrid>
            <AdminField label="本地存储根目录" required>
              <Input
                className="w-full"
                value={form.localfs_root}
                onChange={v => setForm(f => ({ ...f, localfs_root: v }))}
                placeholder="/app/data/storage"
              />
            </AdminField>
            <AdminField label="文件访问 URL 前缀">
              <Input
                className="w-full"
                value={form.localfs_url_base}
                onChange={v => setForm(f => ({ ...f, localfs_url_base: v }))}
                placeholder="/api/static"
              />
            </AdminField>
            <AdminField
              label="HMAC 签名密钥"
              hint={form.has_localfs_secret ? '已配置，留空保留' : undefined}
            >
              <Input
                className="w-full"
                mode="password"
                value={localSecret}
                onChange={setLocalSecret}
              />
            </AdminField>
          </AdminFieldGrid>
        </AdminFormSection>
      ) : (
        <AdminFormSection
          title="S3 连接配置"
          description="兼容 AWS S3、MinIO、RustFS 以及支持 S3 协议的 OSS 服务。"
          divided={false}
        >
          <AdminFieldGrid>
            <AdminField label="S3 Endpoint" required>
              <Input
                className="w-full"
                value={form.s3_endpoint}
                onChange={v => setForm(f => ({ ...f, s3_endpoint: v }))}
                placeholder="https://s3.amazonaws.com 或 http://minio:9000"
              />
            </AdminField>
            <AdminField label="Region">
              <Input
                className="w-full"
                value={form.s3_region}
                onChange={v => setForm(f => ({ ...f, s3_region: v }))}
              />
            </AdminField>
            <AdminField label="Bucket" required>
              <Input
                className="w-full"
                value={form.s3_bucket}
                onChange={v => setForm(f => ({ ...f, s3_bucket: v }))}
              />
            </AdminField>
            <AdminField label="Access Key" required>
              <Input
                className="w-full"
                value={form.s3_access_key}
                onChange={v => setForm(f => ({ ...f, s3_access_key: v }))}
              />
            </AdminField>
            <AdminField
              label="Secret Key"
              hint={form.has_s3_secret ? '已配置，留空保留' : undefined}
            >
              <Input
                className="w-full"
                mode="password"
                value={s3Secret}
                onChange={setS3Secret}
              />
            </AdminField>
          </AdminFieldGrid>
          <AdminFieldGrid>
            <AdminField
              label="Force Path Style"
              hint="关闭后按 bucket.region.amazonaws.com 形式访问"
            >
              <Switch
                checked={form.s3_force_path_style}
                onChange={v =>
                  setForm(f => ({ ...f, s3_force_path_style: v }))
                }
              />
            </AdminField>
            <AdminField label="跳过 Bucket 检查" hint="开启后不再自动创建或检查 Bucket">
              <Switch
                checked={form.s3_skip_bucket_check}
                onChange={v =>
                  setForm(f => ({ ...f, s3_skip_bucket_check: v }))
                }
              />
            </AdminField>
          </AdminFieldGrid>
        </AdminFormSection>
      )}

      <AdminFormActions>
        <Button loading={testing} onClick={handleTest}>
          测试连通性
        </Button>
        <Button
          color="hgltplus"
          className="!bg-[#2B5CFF]"
          loading={saving}
          onClick={handleSaveClick}
        >
          保存并生效
        </Button>
      </AdminFormActions>
    </AdminPageShell>
  );
};
