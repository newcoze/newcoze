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

import React from 'react';

import { Button, Modal, Table, Tag } from '@coze-arch/coze-design';

import { tr } from '../i18n';
import type { ReferencingWorkflow } from '../types';

export interface ResourceInUseModalProps {
  visible: boolean;
  title?: string;
  description?: string;
  workflows: ReferencingWorkflow[];
  showSpaceColumn?: boolean;
  onClose: () => void;
}

/**
 * Reusable blocking modal displayed when a resource cannot be deleted or
 * unselected because one or more workflows (draft or published) reference it.
 */
export const ResourceInUseModal: React.FC<ResourceInUseModalProps> = ({
  visible,
  title,
  description,
  workflows,
  showSpaceColumn = false,
  onClose,
}) => {
  const resolvedTitle =
    title ||
    tr(
      '无法执行操作：该资源仍被流程引用',
      'Action Blocked: Resource Still Referenced by Flows',
    );
  const resolvedDesc =
    description ||
    tr(
      '以下流程仍在引用该资源。请先打开对应流程移除引用——若包含「线上已发布版本引用」，移除后还需重新发布流程新版本，以防线上 SDK 调用中断。',
      'The following flows still reference this resource. Open each flow to remove the reference—if referenced by a published version, publish a new flow version afterward so live SDK calls are not broken.',
    );
  const columns = [
    {
      title: tr('流程名称', 'Flow Name'),
      dataIndex: 'workflow_name',
      render: (name: string, row: ReferencingWorkflow) => (
        <a
          href={`/work_flow?space_id=${row.space_id}&workflow_id=${row.workflow_id}`}
          target="_blank"
          rel="noreferrer"
          className="text-[#2B5CFF] hover:underline font-medium"
        >
          {name || tr(`流程 #${row.workflow_id}`, `Flow #${row.workflow_id}`)}
        </a>
      ),
    },
    ...(showSpaceColumn
      ? [
          {
            title: tr('所属空间 ID', 'Workspace ID'),
            dataIndex: 'space_id',
            width: 160,
          },
        ]
      : []),
    {
      title: tr('引用位置', 'Referenced In'),
      dataIndex: 'stages',
      width: 220,
      render: (stages: string[]) => (
        <div className="flex items-center gap-[6px] flex-wrap">
          {stages.includes('draft') ? (
            <Tag color="yellow" size="small">
              {tr('画布草稿', 'Draft')}
            </Tag>
          ) : null}
          {stages.includes('published') ? (
            <Tag color="red" size="small">
              {tr('线上已发布版本', 'Published Version')}
            </Tag>
          ) : null}
        </div>
      ),
    },
  ];

  return (
    <Modal
      visible={visible}
      title={resolvedTitle}
      width={560}
      onCancel={onClose}
      footer={
        <Button theme="solid" color="hgltplus" onClick={onClose}>
          {tr('知道了', 'Got It')}
        </Button>
      }
    >
      <p className="text-[13px] coz-fg-secondary mt-0 mb-[12px]">
        {resolvedDesc}
      </p>
      <Table
        tableProps={{
          size: 'small',
          rowKey: 'workflow_id',
          pagination: false,
          dataSource: workflows,
          columns,
        }}
      />
    </Modal>
  );
};
