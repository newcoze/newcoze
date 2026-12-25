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

import { useEffect } from 'react';

import { type DatabaseField, useNodeTestId } from '@newcoze-workflow/base';
import { I18n } from '@newcoze-arch/i18n';
import { useToggle } from '@newcoze-arch/hooks';
import { Dropdown, Tooltip } from '@coze-arch/coze-design';

import { DataTypeTag } from '@/node-registries/common/components';
import { AddButton } from '@/form';

interface SelectFieldsButtonProps {
  onSelect?: (fieldName: string) => void;
  selectedFieldNames?: string[];
  fields?: DatabaseField[];
  readonly?: boolean;
  testName?: string;
}

const MenuItem = ({
  field,
  onSelect,
}: {
  field: DatabaseField;
  onSelect?: (fieldName: string) => void;
}) => (
  <Dropdown.Item key={field.name} className="!p-0 m-0">
    <Tooltip
      className="!translate-x-[-6px]"
      content={field.name}
      position="left"
    >
      <div
        className="w-[196px] h-[32px] p-[8px] flex items-center justify-between"
        onClick={e => {
          e.stopPropagation();
          onSelect?.(field.name);
        }}
      >
        <span className="text-[13px] truncate w-[110px] font-mono">
          {field.name}
        </span>
        {field.type ? <DataTypeTag type={field.type} /> : null}
      </div>
    </Tooltip>
  </Dropdown.Item>
);

export function SelectFieldsButton({
  onSelect,
  selectedFieldNames = [],
  fields = [],
  readonly = false,
  testName,
}: SelectFieldsButtonProps) {
  const { state: visible, toggle } = useToggle(false);
  const { getNodeSetterId } = useNodeTestId();
  const addButtonTestId = getNodeSetterId(
    testName || 'select-fileds-add-button',
  );

  const available = fields.filter(
    ({ name }) => !selectedFieldNames.includes(name),
  );
  const disabled = readonly || available.length === 0;

  useEffect(() => {
    if (disabled && visible) {
      toggle();
    }
  }, [disabled, visible]);

  if (disabled) {
    return (
      <Tooltip
        content={I18n.t('workflow_database_no_fields', {}, '没有可添加的字段')}
      >
        <AddButton disabled={disabled} />
      </Tooltip>
    );
  }

  return (
    <Dropdown
      className="max-h-[260px] overflow-auto"
      visible={visible}
      trigger="custom"
      render={
        <Dropdown.Menu>
          {available.map(field => (
            <MenuItem key={field.name} field={field} onSelect={onSelect} />
          ))}
        </Dropdown.Menu>
      }
      position="bottomRight"
      onClickOutSide={() => toggle()}
    >
      <div onClick={() => toggle()}>
        <AddButton dataTestId={addButtonTestId} />
      </div>
    </Dropdown>
  );
}
