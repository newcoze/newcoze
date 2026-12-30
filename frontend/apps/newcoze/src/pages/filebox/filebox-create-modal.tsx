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

import { useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import {
  Input,
  InputNumber,
  Modal,
  TextArea,
  Toast,
} from '@coze-arch/coze-design';

import { fileboxApi } from './filebox-api';

interface CreateFileBoxModalProps {
  visible: boolean;
  spaceId: string;
  onCancel: () => void;
  onCreated: (boxId: string) => void;
}

export const CreateFileBoxModal = ({
  visible,
  spaceId,
  onCancel,
  onCreated,
}: CreateFileBoxModalProps) => {
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [description, setDescription] = useState('');
  const [quotaMB, setQuotaMB] = useState<number>(512);
  const [submitting, setSubmitting] = useState(false);

  const reset = () => {
    setName('');
    setSlug('');
    setDescription('');
    setQuotaMB(512);
  };

  const handleOk = async () => {
    const trimmedName = name.trim();
    if (!trimmedName) {
      Toast.warning(tr('请填写文件库名称', 'Please enter a file library name'));
      return;
    }
    if (new TextEncoder().encode(trimmedName).length > 255) {
      Toast.warning(
        tr(
          '文件库名称不能超过 255 字节',
          'File library name cannot exceed 255 bytes',
        ),
      );
      return;
    }
    const trimmedSlug = slug.trim();
    if (trimmedSlug && !/^[a-z0-9][a-z0-9_-]{0,63}$/.test(trimmedSlug)) {
      Toast.warning(
        tr(
          '挂载目录标识须以小写字母或数字开头，仅含小写字母、数字、连字符(-)与下划线(_)，且不超过 64 位',
          'Slug must start with a lowercase letter or digit, contain only lowercase letters, digits, hyphens (-), or underscores (_), and be at most 64 characters',
        ),
      );
      return;
    }
    setSubmitting(true);
    try {
      const resp = await fileboxApi.create({
        space_id: spaceId,
        name: trimmedName,
        slug: trimmedSlug || undefined,
        description: description.trim(),
        quota_bytes: Math.max(10, quotaMB) * 1024 * 1024,
      });
      Toast.success(tr('文件库已创建', 'File library created'));
      reset();
      onCreated(resp.filebox.id);
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={tr('新建共享文件库', 'New Shared File Library')}
      visible={visible}
      confirmLoading={submitting}
      onCancel={() => {
        reset();
        onCancel();
      }}
      onOk={handleOk}
      okText={tr('创建', 'Create')}
      cancelText={tr('取消', 'Cancel')}
      okButtonColor="brand"
    >
      <div className="flex flex-col gap-[12px]">
        <div className="text-[12px] coz-fg-secondary">
          {tr(
            '集中管理供 Agent 与脚本在运行期间只读读取的业务模板、规范手册或参考数据表，避免在多个流程中重复上传文件。',
            'Centralize business templates, handbooks, or reference tables for read-only access by Agents and scripts without duplicating uploads across flows.',
          )}
        </div>
        <div>
          <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
            {tr('名称 *', 'Name *')}
          </div>
          <Input
            value={name}
            onChange={setName}
            placeholder={tr(
              '例如：财务核算底表 / 合同合规模板集',
              'e.g. Financial Lookup Tables / Contract Templates',
            )}
          />
        </div>
        <div>
          <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
            {tr('挂载目录标识（Slug）', 'Mount Directory Slug')}
          </div>
          <Input
            value={slug}
            onChange={setSlug}
            placeholder={tr(
              '留空自动生成，例如 sales-data（脚本读取路径为 /workspace/<slug>）',
              'Leave blank to auto-generate, e.g. sales-data (mounted at /workspace/<slug>)',
            )}
          />
          <div className="text-[11px] coz-fg-dim mt-[4px]">
            {tr(
              '须以小写字母或数字开头，仅支持小写字母、数字、连字符(-)与下划线(_)，最多 64 位。线上并发调用期间文件内容保持只读锁定，不会被运行时脚本修改。',
              'Must start with a lowercase letter or digit; only lowercase letters, digits, hyphens (-), and underscores (_), max 64 chars. Files remain strictly read-only during live calls.',
            )}
          </div>
        </div>
        <div>
          <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
            {tr('内容与用途说明', 'Contents & Purpose')}
          </div>
          <TextArea
            autosize={{ minRows: 2, maxRows: 4 }}
            value={description}
            onChange={setDescription}
            placeholder={tr(
              '说明该文件库包含哪些文件及适用场景，帮助 Agent 判断何时查阅其中内容',
              'Describe what files live here and when Agents should consult them',
            )}
          />
        </div>
        <div>
          <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
            {tr('容量配额（MB）', 'Storage Quota (MB)')}
          </div>
          <InputNumber
            className="w-full"
            min={10}
            max={10240}
            value={quotaMB}
            onChange={v => setQuotaMB(Number(v) || 512)}
          />
        </div>
      </div>
    </Modal>
  );
};
