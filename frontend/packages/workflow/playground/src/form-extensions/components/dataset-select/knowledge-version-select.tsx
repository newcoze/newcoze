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

import React, { useEffect, useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import { Select, Tag } from '@newcoze-arch/bot-semi';
import { KnowledgeApi } from '@newcoze-arch/bot-api';

export interface KnowledgeVersionSelectProps {
  datasetId: string;
  datasetName?: string;
  isExternal?: boolean;
  value: string;
  onChange: (v: string) => void;
  disabled?: boolean;
}

export const KnowledgeVersionSelect = ({
  datasetId,
  datasetName,
  isExternal,
  value,
  onChange,
  disabled,
}: KnowledgeVersionSelectProps) => {
  const [versions, setVersions] = useState<string[]>([]);

  useEffect(() => {
    let cancelled = false;
    if (!datasetId || isExternal) {
      setVersions([]);
      return;
    }
    KnowledgeApi.ListRelease({
      dataset_id: datasetId,
      status: 2,
      page: 1,
      size: 100,
    })
      .then(res => {
        if (!cancelled) {
          const list = (res?.releases ?? [])
            .map(r => r.version)
            .filter((v): v is string => !!v);
          setVersions(list);
        }
      })
      .catch(err => {
        // 版本列表拉取失败只降级显示 latest/draft，不阻塞节点编辑
        console.warn('[KnowledgeVersionSelect] ListRelease failed', err);
        if (!cancelled) {
          setVersions([]);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [datasetId, isExternal]);

  if (isExternal) {
    return (
      <div className="flex items-center gap-2 text-xs">
        <span
          className="max-w-[140px] truncate"
          title={datasetName || datasetId}
        >
          {datasetName || datasetId}
        </span>
        <Tag size="small" color="purple">
          {tr('外部知识库（实时检索）', 'External KB (Live Retrieval)')}
        </Tag>
      </div>
    );
  }

  const options = [
    {
      label: tr(
        '跟随最新发布版（流程发布时锁定）',
        'Latest Published (Pinned on Flow Publish)',
      ),
      value: 'latest',
    },
    {
      label: tr(
        '当前草稿（仅调试，不可发布）',
        'Current Draft (Studio Debug Only)',
      ),
      value: 'draft',
    },
    ...Array.from(new Set(versions)).map(v => ({ label: v, value: v })),
  ];
  if (value && !options.some(o => o.value === value)) {
    options.push({
      label: tr(
        `${value}（未在线上生效列表）`,
        `${value} (Not Currently Live)`,
      ),
      value,
    });
  }

  return (
    <div className="flex flex-col gap-1">
      <div className="flex items-center gap-2 text-xs">
        <span className="max-w-[120px] truncate" title={datasetId}>
          {datasetId}
        </span>
        <Select
          style={{ width: 220 }}
          size="small"
          disabled={disabled}
          value={value || 'latest'}
          optionList={options}
          onChange={v => onChange(String(v))}
        />
      </div>
      {value &&
      value !== 'latest' &&
      value !== 'draft' &&
      !versions.includes(value) ? (
        <span className="text-xs text-red-500">
          {tr(
            '所选知识库版本当前不在「线上生效」列表中（可能已下架），正式发布流程或提供线上 SDK 调用前请切换至有效版本',
            'This pinned knowledge version is not currently live (it may have been retired)—switch to an active version before publishing or serving SDK traffic',
          )}
        </span>
      ) : null}
    </div>
  );
};
