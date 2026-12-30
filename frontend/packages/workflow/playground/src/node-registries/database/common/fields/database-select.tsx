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

import { type DatasourceRef, useNodeTestId } from '@newcoze-workflow/base';
import { I18n, tr } from '@newcoze-arch/i18n';

import { DatabaseSelect } from '@/form-extensions/setters/database-select';
import { Field, type FieldProps, Section } from '@/form';

type DatabaseSelectFieldProps = FieldProps<DatasourceRef | undefined> & {
  mode?: 'connection' | 'table';
  afterChange?: (value?: DatasourceRef) => void;
};

export const DatabaseSelectField = ({
  name,
  mode = 'table',
  afterChange,
  ...rest
}: DatabaseSelectFieldProps) => {
  const { getNodeSetterId } = useNodeTestId();

  return (
    <Section
      title={
        mode === 'connection'
          ? tr('外部数据库连接', 'External Database Connection')
          : I18n.t(
              'workflow_database_node_database_table_title',
              {},
              '数据库表',
            )
      }
    >
      <Field<DatasourceRef | undefined> name={name} {...rest}>
        {({ value, onChange, readonly }) => (
          <DatabaseSelect
            mode={mode}
            value={value}
            readonly={readonly}
            onChange={newValue => {
              onChange(newValue);
              afterChange?.(newValue);
            }}
            addButtonTestID={getNodeSetterId(`${name}.addButton`)}
            libraryCardTestID={getNodeSetterId(`${name}.libraryCard`)}
          />
        )}
      </Field>
    </Section>
  );
};
