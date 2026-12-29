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
import { Button, Input, Modal, Typography } from '@coze-arch/coze-design';

export interface IGroupNameModalProps {
  visible: boolean;
  title: string;
  initialName?: string;
  /** Maximum length of the group name. */
  maxLength?: number;
  onCancel: () => void;
  onOk: (name: string) => Promise<boolean> | boolean;
  /** When provided a delete button is rendered in the bottom left corner. */
  onDelete?: () => void;
}

/** Maximum number of characters a custom group name may have. */
export const MAX_GROUP_NAME_LENGTH = 10;

/**
 * A small modal used to create or rename a custom resource group.
 */
export const GroupNameModal = ({
  visible,
  title,
  initialName = '',
  maxLength = MAX_GROUP_NAME_LENGTH,
  onCancel,
  onOk,
  onDelete,
}: IGroupNameModalProps) => {
  const [name, setName] = useState(initialName);
  const [submitting, setSubmitting] = useState(false);

  // Re-seed the input every time the modal is opened, otherwise editing a
  // group would start with the previous group's name.
  useEffect(() => {
    if (visible) {
      setName(initialName);
    }
  }, [visible, initialName]);

  const handleOk = async () => {
    setSubmitting(true);
    try {
      const ok = await onOk(name);
      if (ok) {
        setName('');
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={title}
      visible={visible}
      confirmLoading={submitting}
      onCancel={() => {
        setName('');
        onCancel();
      }}
      onOk={handleOk}
      okText={tr('确定', 'OK')}
      cancelText={tr('取消', 'Cancel')}
      footer={
        onDelete ? (
          <div className="flex items-center justify-between w-full gap-[12px]">
            <Button
              theme="borderless"
              type="danger"
              onClick={onDelete}
              data-testid="group-modal-delete"
            >
              {tr('删除分组', 'Delete Group')}
            </Button>
            <div className="flex items-center gap-[8px]">
              <Button
                theme="borderless"
                onClick={() => {
                  setName('');
                  onCancel();
                }}
                data-testid="group-modal-cancel"
              >
                {tr('取消', 'Cancel')}
              </Button>
              <Button
                color="hgltplus"
                className="!bg-[#2B5CFF]"
                loading={submitting}
                onClick={handleOk}
                data-testid="group-modal-ok"
              >
                {tr('确定', 'OK')}
              </Button>
            </div>
          </div>
        ) : undefined
      }
    >
      <div className="flex flex-col gap-[8px]">
        <Typography.Text className="text-[13px] coz-fg-secondary">
          {tr(
            `分组名称最多 ${maxLength} 个字符，仅用于空间内归类检索`,
            `Up to ${maxLength} characters; used for organizing resources within this workspace`,
          )}
        </Typography.Text>
        <Input
          autoFocus
          value={name}
          maxLength={maxLength}
          showClear
          placeholder={tr('输入分组名称，例如：核心业务线', 'Enter group name, e.g. Core Services')}
          onChange={setName}
          onEnterPress={handleOk}
        />
      </div>
    </Modal>
  );
};

export interface IConfirmModalProps {
  visible: boolean;
  title: string;
  content: string;
  onCancel: () => void;
  onOk: () => Promise<boolean> | boolean;
}

/**
 * A confirmation modal used before deleting a custom resource group.
 */
export const ConfirmModal = ({
  visible,
  title,
  content,
  onCancel,
  onOk,
}: IConfirmModalProps) => {
  const [submitting, setSubmitting] = useState(false);

  const handleOk = async () => {
    setSubmitting(true);
    try {
      await onOk();
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={title}
      visible={visible}
      confirmLoading={submitting}
      onCancel={onCancel}
      onOk={handleOk}
      okText={tr('删除', 'Delete')}
      cancelText={tr('取消', 'Cancel')}
    >
      <Typography.Text className="text-[13px] coz-fg-primary">
        {content}
      </Typography.Text>
    </Modal>
  );
};

export interface IGroupPickerModalProps {
  visible: boolean;
  title: string;
  groups: Array<{ group_id: string; name: string }>;
  currentGroupId?: string;
  onCancel: () => void;
  onSelect: (groupId: string) => Promise<boolean> | boolean;
  onCreate?: () => void;
  canCreate?: boolean;
}

/**
 * Lets the user pick the group a resource belongs to, or remove it from its
 * current group. A resource can only live in one group at a time.
 */
export const GroupPickerModal = ({
  visible,
  title,
  groups,
  currentGroupId = '',
  onCancel,
  onSelect,
  onCreate,
  canCreate = true,
}: IGroupPickerModalProps) => {
  const [submitting, setSubmitting] = useState(false);
  const [selected, setSelected] = useState(currentGroupId);

  const handleSelect = async (groupId: string) => {
    setSubmitting(true);
    try {
      const ok = await onSelect(groupId);
      if (ok) {
        setSelected(groupId);
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={title}
      visible={visible}
      footer={null}
      onCancel={onCancel}
      width={420}
    >
      <div className="flex flex-col gap-[8px]">
        <div
          onClick={() => handleSelect('')}
          className={[
            'h-[36px] px-[10px] rounded-[8px] flex items-center justify-between cursor-pointer transition-colors',
            selected === ''
              ? 'bg-[#2B5CFF]/10 text-[#2B5CFF] font-medium'
              : 'coz-fg-primary hover:coz-mg-secondary-hovered',
          ].join(' ')}
          data-testid="group-picker-ungrouped"
        >
          <span className="text-[13px]">{tr('未分组', 'Ungrouped')}</span>
          {selected === '' ? <span>✓</span> : null}
        </div>
        {groups.map(g => (
          <div
            key={g.group_id}
            onClick={() => handleSelect(g.group_id)}
            className={[
              'h-[36px] px-[10px] rounded-[8px] flex items-center justify-between cursor-pointer transition-colors',
              selected === g.group_id
                ? 'bg-[#2B5CFF]/10 text-[#2B5CFF] font-medium'
                : 'coz-fg-primary hover:coz-mg-secondary-hovered',
            ].join(' ')}
            data-testid={`group-picker-${g.group_id}`}
          >
            <span className="text-[13px] truncate">{g.name}</span>
            {selected === g.group_id ? <span>✓</span> : null}
          </div>
        ))}
        {onCreate ? (
          <div className="pt-[4px] border-0 border-t-[1px] border-solid coz-stroke-primary">
            <Button
              theme="borderless"
              className="w-full"
              disabled={!canCreate}
              onClick={onCreate}
              data-testid="group-picker-create"
            >
              {tr('新建分组', 'New Group')}
            </Button>
          </div>
        ) : null}
      </div>
    </Modal>
  );
};
