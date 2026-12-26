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

import React from 'react';

import { useDataSetInfos } from '@/hooks';
import { KnowledgeVersionSelect } from '@/form-extensions/components/dataset-select/knowledge-version-select';
import { DatasetSelect as BaseDatasetSelect } from '@/form-extensions/components/dataset-select';
import { useField, withField } from '@/form';

interface DatasetRefItem {
  id: string;
  version: string;
}

const DatasetSelect = () => {
  const { value, onChange, readonly, onBlur } = useField<DatasetRefItem[]>();
  const items: DatasetRefItem[] = Array.isArray(value) ? value : [];
  const idList = items.map(d => d.id).filter(Boolean);
  const { dataSets } = useDataSetInfos({ ids: idList });
  const infoMap = new Map(
    (dataSets ?? []).map(d => [
      String(d.dataset_id),
      {
        name: d.name,
        isExternal:
          (d as unknown as { source_type?: number }).source_type === 1,
      },
    ]),
  );

  return (
    <div className="flex flex-col gap-2">
      <BaseDatasetSelect
        value={idList}
        onChange={ids => {
          const prev = new Map(items.map(d => [d.id, d.version]));
          onChange(
            ids.map(id => {
              const isExt = infoMap.get(id)?.isExternal;
              const fallbackVer = isExt ? 'external' : 'latest';
              return { id, version: prev.get(id) ?? fallbackVer };
            }),
          );
          onBlur?.();
        }}
        readonly={!!readonly}
      />
      {items.map(item => {
        const info = infoMap.get(item.id);
        return (
          <KnowledgeVersionSelect
            key={item.id}
            datasetId={item.id}
            datasetName={info?.name}
            isExternal={info?.isExternal || item.version === 'external'}
            value={item.version || (info?.isExternal ? 'external' : 'latest')}
            disabled={!!readonly}
            onChange={v => {
              onChange(
                items.map(d => (d.id === item.id ? { ...d, version: v } : d)),
              );
              onBlur?.();
            }}
          />
        );
      })}
    </div>
  );
};

export const DatasetSelectField = withField(DatasetSelect);
