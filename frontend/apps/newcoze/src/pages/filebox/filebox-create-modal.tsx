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
    if (!name.trim()) {
      Toast.warning('请填写文件库名称');
      return;
    }
    setSubmitting(true);
    try {
      const resp = await fileboxApi.create({
        space_id: spaceId,
        name: name.trim(),
        slug: slug.trim() || undefined,
        description: description.trim(),
        quota_bytes: Math.max(10, quotaMB) * 1024 * 1024,
      });
      Toast.success('文件库创建成功');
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
      title="新建文件库"
      visible={visible}
      confirmLoading={submitting}
      onCancel={() => {
        reset();
        onCancel();
      }}
      onOk={handleOk}
      okText="创建"
    >
      <div className="flex flex-col gap-[12px]">
        <div>
          <div className="text-[13px] font-medium mb-[4px]">名称 *</div>
          <Input
            value={name}
            onChange={setName}
            placeholder="例如：财务分析数据集 / 合同规范模板"
          />
        </div>
        <div>
          <div className="text-[13px] font-medium mb-[4px]">
            目录标识（Slug）
          </div>
          <Input
            value={slug}
            onChange={setSlug}
            placeholder="留空自动生成，如 sales-data（将只读挂载至 /workspace/<slug>）"
          />
          <div className="text-[11px] coz-fg-dim mt-[4px]">
            仅支持小写字母、数字、连字符(-)与下划线(_)。Agent
            运行时只读访问，不可修改文件库内容。
          </div>
        </div>
        <div>
          <div className="text-[13px] font-medium mb-[4px]">用途说明</div>
          <TextArea
            autosize={{ minRows: 2, maxRows: 4 }}
            value={description}
            onChange={setDescription}
            placeholder="描述该文件库包含的数据与文件，帮助 Agent 决定何时检索和读取"
          />
        </div>
        <div>
          <div className="text-[13px] font-medium mb-[4px]">容量配额（MB）</div>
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
