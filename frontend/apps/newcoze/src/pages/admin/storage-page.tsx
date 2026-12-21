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

const EMPTY_STORAGE: StorageConfig = {
  type: 'localfs',
  upload_http_scheme: 'http',
  localfs_root: '/app/data/storage',
  localfs_url_base: '/api/storage/files',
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
    <div className="flex flex-col gap-[16px]">
      <div>
        <h2 className="text-[20px] font-semibold m-0">对象存储</h2>
        <p className="text-[13px] coz-fg-secondary mt-[4px] mb-0">
          支持服务器本地目录或 S3 兼容对象存储（AWS S3 / MinIO / RustFS / OSS S3 协议等），保存后多实例通过 Redis 广播热切换。
        </p>
      </div>
      <Banner
        type="warning"
        description="重要提示：切换存储类型或修改 Bucket/根目录不会自动迁移历史文件。"
      />

      <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[20px] flex flex-col gap-[14px] max-w-[680px]">
        <div>
          <div className="text-[13px] font-medium mb-[6px]">存储后端</div>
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
        </div>

        <div>
          <div className="text-[13px] mb-[4px]">签名 URL 协议</div>
          <Select
            value={form.upload_http_scheme}
            onChange={v =>
              setForm(f => ({ ...f, upload_http_scheme: String(v) }))
            }
            optionList={[
              { label: 'http', value: 'http' },
              { label: 'https', value: 'https' },
            ]}
            className="w-[160px]"
          />
        </div>

        {form.type === 'localfs' ? (
          <>
            <div>
              <div className="text-[13px] mb-[4px]">本地存储根目录 *</div>
              <Input
                value={form.localfs_root}
                onChange={v => setForm(f => ({ ...f, localfs_root: v }))}
                placeholder="/app/data/storage"
              />
            </div>
            <div>
              <div className="text-[13px] mb-[4px]">文件访问 URL 前缀</div>
              <Input
                value={form.localfs_url_base}
                onChange={v => setForm(f => ({ ...f, localfs_url_base: v }))}
                placeholder="/api/storage/files"
              />
            </div>
            <div>
              <div className="text-[13px] mb-[4px]">
                HMAC 签名密钥
                {form.has_localfs_secret ? '（已配置，留空保留）' : ''}
              </div>
              <Input
                mode="password"
                value={localSecret}
                onChange={setLocalSecret}
              />
            </div>
          </>
        ) : (
          <>
            <div>
              <div className="text-[13px] mb-[4px]">S3 Endpoint *</div>
              <Input
                value={form.s3_endpoint}
                onChange={v => setForm(f => ({ ...f, s3_endpoint: v }))}
                placeholder="https://s3.amazonaws.com 或 http://minio:9000"
              />
            </div>
            <div className="flex gap-[12px]">
              <div className="flex-1">
                <div className="text-[13px] mb-[4px]">Region</div>
                <Input
                  value={form.s3_region}
                  onChange={v => setForm(f => ({ ...f, s3_region: v }))}
                />
              </div>
              <div className="flex-1">
                <div className="text-[13px] mb-[4px]">Bucket *</div>
                <Input
                  value={form.s3_bucket}
                  onChange={v => setForm(f => ({ ...f, s3_bucket: v }))}
                />
              </div>
            </div>
            <div>
              <div className="text-[13px] mb-[4px]">Access Key *</div>
              <Input
                value={form.s3_access_key}
                onChange={v => setForm(f => ({ ...f, s3_access_key: v }))}
              />
            </div>
            <div>
              <div className="text-[13px] mb-[4px]">
                Secret Key
                {form.has_s3_secret ? '（已配置，留空保留）' : ''}
              </div>
              <Input
                mode="password"
                value={s3Secret}
                onChange={setS3Secret}
              />
            </div>
            <div className="flex items-center gap-[24px]">
              <div className="flex items-center gap-[8px]">
                <Switch
                  checked={form.s3_force_path_style}
                  onChange={v =>
                    setForm(f => ({ ...f, s3_force_path_style: v }))
                  }
                />
                <span className="text-[13px]">Force Path Style</span>
              </div>
              <div className="flex items-center gap-[8px]">
                <Switch
                  checked={form.s3_skip_bucket_check}
                  onChange={v =>
                    setForm(f => ({ ...f, s3_skip_bucket_check: v }))
                  }
                />
                <span className="text-[13px]">跳过 Bucket 自动创建/检查</span>
              </div>
            </div>
          </>
        )}

        <div className="flex items-center gap-[12px] pt-[8px]">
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
        </div>
      </div>
    </div>
  );
};
