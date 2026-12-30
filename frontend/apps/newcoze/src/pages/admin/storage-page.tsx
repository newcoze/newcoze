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
  Input,
  Modal,
  Radio,
  RadioGroup,
  Select,
  Switch,
  Toast,
} from '@coze-arch/coze-design';

import { adminFetch, type StorageConfig } from './api';
import { isValidHttpUrl } from './validators';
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

const LocalFsConfigSection = ({
  form,
  localSecret,
  onFormChange,
  onSecretChange,
}: {
  form: StorageConfig;
  localSecret: string;
  onFormChange: (updater: (prev: StorageConfig) => StorageConfig) => void;
  onSecretChange: (v: string) => void;
}) => (
  <AdminFormSection
    title={tr('本地磁盘目录配置', 'Local Directory Settings')}
    description={tr(
      '文件直接保存在服务器挂载的磁盘路径上，并通过带时效签名的地址对外提供下载与预览（适合单机部署或共享存储卷）。',
      'Files are stored directly on a mounted server disk path and served via time-limited signed URLs (suited for single-node or shared-volume deployments).',
    )}
    divided={false}
  >
    <AdminFieldGrid>
      <AdminField
        label={tr('本地存储根目录', 'Local Storage Root')}
        hint={tr(
          '知识库原始文档、文件库及流程产物在服务器磁盘上的存放目录',
          'Server filesystem directory storing knowledge documents, file libraries, and flow artifacts',
        )}
        required
      >
        <Input
          className="w-full"
          value={form.localfs_root}
          onChange={v => onFormChange(f => ({ ...f, localfs_root: v }))}
          placeholder="/data/newcoze-files"
        />
      </AdminField>
      <AdminField
        label={tr('文件访问路径前缀', 'File Access URL Prefix')}
        hint={tr(
          '控制台与 SDK 下载签名链接中拼接的路由前缀（通常保持 /api/static）',
          'Route prefix appended to signed download URLs for console users and SDK callers (typically /api/static)',
        )}
      >
        <Input
          className="w-full"
          value={form.localfs_url_base}
          onChange={v => onFormChange(f => ({ ...f, localfs_url_base: v }))}
          placeholder="/api/static"
        />
      </AdminField>
      <AdminField
        label={tr('下载链接防篡改密钥', 'Signed URL Secret')}
        hint={
          form.has_localfs_secret
            ? tr(
                '当前已配置（留空保留原密钥）；用于保护对外返回的文件下载链接不被未授权访问',
                'Configured (leave blank to keep current secret); protects signed file download links from unauthorized access',
              )
            : tr(
                '用于为文件下载链接生成防篡改签名，防止外部请求猜测路径下载私有文件',
                'Signs generated file download URLs so unauthorized callers cannot guess paths or download private files',
              )
        }
      >
        <Input
          className="w-full"
          mode="password"
          value={localSecret}
          onChange={onSecretChange}
        />
      </AdminField>
    </AdminFieldGrid>
  </AdminFormSection>
);

const S3ConfigSection = ({
  form,
  s3Secret,
  onFormChange,
  onSecretChange,
}: {
  form: StorageConfig;
  s3Secret: string;
  onFormChange: (updater: (prev: StorageConfig) => StorageConfig) => void;
  onSecretChange: (v: string) => void;
}) => (
  <AdminFormSection
    title={tr('S3 对象存储连接配置', 'S3 Object Storage Connection')}
    description={tr(
      '兼容 AWS S3、MinIO、RustFS 及主流云厂商对象存储（OSS / COS / OBS），适合多实例高可用部署。',
      'Compatible with AWS S3, MinIO, RustFS, and S3-compatible cloud object stores—recommended for multi-replica production deployments.',
    )}
    divided={false}
  >
    <AdminFieldGrid>
      <AdminField
        label="S3 Endpoint"
        hint={tr(
          '对象存储服务地址（留空默认连接 AWS S3；自建 MinIO / RustFS 或国内云厂商请填写完整地址）',
          'Object storage endpoint (leave blank for default AWS S3; enter full URL for MinIO / RustFS / other S3-compatible providers)',
        )}
      >
        <Input
          className="w-full"
          value={form.s3_endpoint}
          onChange={v => onFormChange(f => ({ ...f, s3_endpoint: v }))}
          placeholder={tr(
            'https://s3.amazonaws.com 或 http://minio:9000',
            'https://s3.amazonaws.com or http://minio:9000',
          )}
        />
      </AdminField>
      <AdminField
        label="Region"
        hint={tr(
          '存储桶所在地域标识（如 us-east-1、cn-beijing）',
          'Bucket region identifier (e.g. us-east-1)',
        )}
      >
        <Input
          className="w-full"
          value={form.s3_region}
          onChange={v => onFormChange(f => ({ ...f, s3_region: v }))}
        />
      </AdminField>
      <AdminField
        label="Bucket"
        hint={tr(
          '存放平台知识库文件、空间文件库与流程产物的目标存储桶名称',
          'Target bucket storing knowledge documents, workspace file libraries, and flow artifacts',
        )}
        required
      >
        <Input
          className="w-full"
          value={form.s3_bucket}
          onChange={v => onFormChange(f => ({ ...f, s3_bucket: v }))}
        />
      </AdminField>
      <AdminField
        label="Access Key"
        hint={tr(
          '读写存储桶及生成预签名下载链接的访问账号标识',
          'Access key ID used to read/write objects and issue pre-signed download URLs',
        )}
        required
      >
        <Input
          className="w-full"
          value={form.s3_access_key}
          onChange={v => onFormChange(f => ({ ...f, s3_access_key: v }))}
        />
      </AdminField>
      <AdminField
        label="Secret Key"
        required={!form.has_s3_secret}
        hint={
          form.has_s3_secret
            ? tr(
                '与 Access Key 配对的密钥；当前已保存，留空保持不变',
                'Secret key paired with Access Key; configured (leave blank to keep current key)',
              )
            : tr(
                '与 Access Key 配对的密钥，由服务端加密保存',
                'Secret key paired with Access Key, stored encrypted on the server',
              )
        }
      >
        <Input
          className="w-full"
          mode="password"
          value={s3Secret}
          onChange={onSecretChange}
        />
      </AdminField>
    </AdminFieldGrid>
    <AdminFieldGrid>
      <AdminField
        label={tr('路径样式访问 (Path-Style)', 'Path-Style Addressing')}
        hint={tr(
          '按 endpoint/bucket 路径格式访问存储桶（自建 MinIO / RustFS 通常需开启；公有云对象存储通常关闭）',
          'Access buckets via endpoint/bucket paths (typically required for self-hosted MinIO/RustFS; usually off for cloud S3/OSS)',
        )}
      >
        <Switch
          checked={form.s3_force_path_style}
          onChange={v => onFormChange(f => ({ ...f, s3_force_path_style: v }))}
        />
      </AdminField>
      <AdminField
        label={tr('跳过存储桶存在性检查', 'Skip Bucket Existence Check')}
        hint={tr(
          '保存或启动时不自动检查及创建存储桶，适用于仅授予对象读写权限的受限账号',
          'Do not check or auto-create the bucket on startup/save; useful when using credentials scoped strictly to object read/write',
        )}
      >
        <Switch
          checked={form.s3_skip_bucket_check}
          onChange={v => onFormChange(f => ({ ...f, s3_skip_bucket_check: v }))}
        />
      </AdminField>
    </AdminFieldGrid>
  </AdminFormSection>
);

const StorageBackendSection = ({
  form,
  onFormChange,
}: {
  form: StorageConfig;
  onFormChange: (updater: (prev: StorageConfig) => StorageConfig) => void;
}) => (
  <AdminFormSection
    title={tr('存储方式与下载协议', 'Storage Backend & URL Scheme')}
    description={tr(
      '决定平台文件实际落盘的位置及生成对外下载链接时的协议。切换存储后端前请先规划历史文件迁移。',
      'Choose where files are persisted and which URL scheme is used for signed download links. Plan historical file migration before switching backends.',
    )}
  >
    <AdminFieldGrid>
      <AdminField
        label={tr('存储后端', 'Storage Backend')}
        hint={tr(
          '存放知识库文档、文件库、技能包与流程输出附件的底层存储服务',
          'Underlying storage service for knowledge documents, file libraries, skill packages, and flow attachments',
        )}
      >
        <RadioGroup
          type="button"
          value={form.type}
          onChange={e =>
            onFormChange(f => ({
              ...f,
              type: e.target.value as 'localfs' | 's3',
            }))
          }
        >
          <Radio value="localfs">
            {tr('服务器本地目录 (LocalFS)', 'Local Directory (LocalFS)')}
          </Radio>
          <Radio value="s3">
            {tr('S3 兼容对象存储', 'S3-Compatible Object Storage')}
          </Radio>
        </RadioGroup>
      </AdminField>

      <AdminField
        label={tr('对外下载链接协议', 'Signed URL Scheme')}
        hint={tr(
          '控制台预览及 SDK 返回的文件下载链接所使用的 HTTP / HTTPS 协议',
          'HTTP or HTTPS scheme used when generating signed file download/preview URLs for console users and SDK responses',
        )}
      >
        <Select
          value={form.upload_http_scheme}
          onChange={v =>
            onFormChange(f => ({ ...f, upload_http_scheme: String(v) }))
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
);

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

  const validateStorageForm = (): string | null => {
    if (form.type === 'localfs') {
      const root = (form.localfs_root || '').trim();
      if (!root) {
        return tr(
          '请填写本地存储根目录',
          'Please enter the local storage root',
        );
      }
      if (
        root !== '/data/newcoze-files' &&
        !root.startsWith('/data/newcoze-files/')
      ) {
        return tr(
          '本地存储根目录必须位于 /data/newcoze-files 目录内',
          'Local storage root must be inside /data/newcoze-files',
        );
      }
      return null;
    }
    const ep = (form.s3_endpoint || '').trim();
    if (ep && !isValidHttpUrl(ep)) {
      return tr(
        'S3 Endpoint 格式不正确，需以 http:// 或 https:// 开头',
        'S3 Endpoint must be a valid http:// or https:// URL',
      );
    }
    if (!(form.s3_bucket || '').trim()) {
      return tr('请填写 Bucket 名称', 'Please enter the Bucket name');
    }
    if (!(form.s3_access_key || '').trim()) {
      return tr('请填写 Access Key', 'Please enter the Access Key');
    }
    if (!form.has_s3_secret && !s3Secret.trim()) {
      return tr('请填写 Secret Key', 'Please enter the Secret Key');
    }
    return null;
  };

  const handleTest = async () => {
    const validationErr = validateStorageForm();
    if (validationErr) {
      Toast.warning(validationErr);
      return;
    }
    setTesting(true);
    try {
      await adminFetch('/api/admin/config/storage/test', {
        method: 'POST',
        body: JSON.stringify(buildPayload()),
      });
      Toast.success(
        tr('存储连通性测试通过', 'Storage connectivity check passed'),
      );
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
      Toast.success(
        tr(
          '对象存储配置已保存并立即生效',
          'Object storage settings saved and applied',
        ),
      );
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const handleSaveClick = () => {
    const validationErr = validateStorageForm();
    if (validationErr) {
      Toast.warning(validationErr);
      return;
    }
    const switchingBackend = form.type !== originalType;
    Modal.confirm({
      title: switchingBackend
        ? tr('确认切换对象存储后端？', 'Switch object storage backend?')
        : tr('确认保存对象存储配置？', 'Save object storage settings?'),
      content: switchingBackend
        ? tr(
            '切换存储后端（本地目录 ↔ S3）不会自动搬迁历史文件。切换前已上传的知识库文档、文件库及流程附件需提前同步至新存储，否则将无法读取。',
            'Switching storage backends (LocalFS ↔ S3) does not automatically migrate existing files. Previously uploaded knowledge documents, file libraries, and attachments must be synced to the new backend beforehand to remain accessible.',
          )
        : tr(
            '保存前系统会自动校验存储读写连通性，通过后立即生效。若修改了根目录或存储桶，历史已存文件同样不会自动迁移。',
            'Connectivity will be verified before saving and applied immediately without restart. Changing the root directory or bucket does not migrate existing files automatically.',
          ),
      okText: tr('确认并保存', 'Confirm & Save'),
      cancelText: tr('取消', 'Cancel'),
      okButtonProps: switchingBackend ? { type: 'danger' } : undefined,
      onOk: doSave,
    });
  };

  return (
    <AdminPageShell
      title={tr('对象存储', 'Object Storage')}
      description={tr(
        '配置文件库、知识库原始文档及流程运行产物的存储位置，并管理返回给控制台与 SDK 调用方的文件下载签名链接。',
        'Configure where file libraries, raw knowledge documents, and flow artifacts are stored, and manage signed download URLs returned to console users and SDK callers.',
      )}
    >
      <Banner
        type="warning"
        description={tr(
          '切换存储后端或变更 Bucket / 根目录不会自动搬迁已上传的历史文件，变更前请先完成数据同步。',
          'Switching storage backends or changing the bucket / root directory does not migrate existing files automatically—sync historical data before switching.',
        )}
      />

      <StorageBackendSection form={form} onFormChange={setForm} />

      {form.type === 'localfs' ? (
        <LocalFsConfigSection
          form={form}
          localSecret={localSecret}
          onFormChange={setForm}
          onSecretChange={setLocalSecret}
        />
      ) : (
        <S3ConfigSection
          form={form}
          s3Secret={s3Secret}
          onFormChange={setForm}
          onSecretChange={setS3Secret}
        />
      )}

      <AdminFormActions>
        <Button color="primary" loading={testing} onClick={handleTest}>
          {tr('测试连通性', 'Test Connection')}
        </Button>
        <Button
          color="hgltplus"
          className="nc-btn-primary"
          loading={saving}
          onClick={handleSaveClick}
        >
          {tr('保存并生效', 'Save & Apply')}
        </Button>
      </AdminFormActions>
    </AdminPageShell>
  );
};
