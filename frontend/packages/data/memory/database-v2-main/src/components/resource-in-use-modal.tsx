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
  title = '无法执行操作：资源仍被工作流引用',
  description = '以下工作流仍引用该资源。请先在对应工作流中移除引用（若为「已发布」引用，移除后需重新发布），再重试本操作。',
  workflows,
  showSpaceColumn = false,
  onClose,
}) => {
  const columns = [
    {
      title: '工作流名称',
      dataIndex: 'workflow_name',
      render: (name: string, row: ReferencingWorkflow) => (
        <a
          href={`/work_flow?space_id=${row.space_id}&workflow_id=${row.workflow_id}`}
          target="_blank"
          rel="noreferrer"
          className="text-[#2B5CFF] hover:underline font-medium"
        >
          {name || `工作流 #${row.workflow_id}`}
        </a>
      ),
    },
    ...(showSpaceColumn
      ? [
          {
            title: '所属空间 ID',
            dataIndex: 'space_id',
            width: 160,
          },
        ]
      : []),
    {
      title: '引用阶段',
      dataIndex: 'stages',
      width: 220,
      render: (stages: string[]) => (
        <div className="flex items-center gap-[6px] flex-wrap">
          {stages.includes('draft') ? (
            <Tag color="yellow" size="small">
              草稿中引用
            </Tag>
          ) : null}
          {stages.includes('published') ? (
            <Tag color="red" size="small">
              已发布版本引用
            </Tag>
          ) : null}
        </div>
      ),
    },
  ];

  return (
    <Modal
      visible={visible}
      title={title}
      width={620}
      onCancel={onClose}
      footer={
        <Button theme="solid" color="hgltplus" onClick={onClose}>
          知道了
        </Button>
      }
    >
      <p className="text-[13px] coz-fg-secondary mt-0 mb-[12px]">
        {description}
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
