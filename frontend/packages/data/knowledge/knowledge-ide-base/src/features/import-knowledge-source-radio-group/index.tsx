/*
 * Copyright 2025 coze-dev Authors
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

import { type UnitType } from '@newcoze-data/knowledge-resource-processor-core';
import { KnowledgeSourceRadioGroup as KnowledgeSourceRadioGroupComponent } from '../../components/knowledge-source-radio-group';
import { importTextKnowledgeSourceRadioGroupContributes } from './import-text-knowledge-source-contributes';

export interface ImportKnowledgeSourceRadioGroupProps {
  value?: UnitType;
  onChange?: (val: UnitType) => void;
  importKnowledgeSourceRegistry?: unknown;
}

export const ImportKnowledgeSourceRadioGroup = (
  props: ImportKnowledgeSourceRadioGroupProps,
) => {
  const { value, onChange } = props;
  return (
    <KnowledgeSourceRadioGroupComponent
      value={value}
      onChange={e => {
        onChange?.(e.target.value);
      }}
    >
      {importTextKnowledgeSourceRadioGroupContributes.entries().map(([key, { Component }]) => (
        <Component key={key} />
      ))}
    </KnowledgeSourceRadioGroupComponent>
  );
};
