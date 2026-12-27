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

import { useCallback, useEffect, useState } from 'react';

import {
  RESOURCE_PICKER_CONDITIONS,
  UICompositionModal,
  UICompositionModalMain,
  UICompositionModalSider,
  UIResourcePickerSider,
  useResourcePickerFilterIds,
} from '@newcoze-arch/bot-semi';
import {
  Button,
  Empty,
  Input,
  Spin,
  Tag,
  Typography,
} from '@coze-arch/coze-design';

export interface SkillPickerOption {
  id: string;
  slug: string;
  name: string;
  description: string;
  status: number;
  latest_version: string;
  file_count: number;
  versions: Array<{ version: string; release_note: string }>;
}

export interface SkillPickerModalProps {
  visible: boolean;
  spaceId: string;
  addedSkillIds: string[];
  onAddSkill: (skill: SkillPickerOption) => void;
  onRemoveSkill?: (skillId: string) => void;
  onClose: () => void;
}

export const SkillPickerModal = ({
  visible,
  spaceId,
  addedSkillIds,
  onAddSkill,
  onRemoveSkill,
  onClose,
}: SkillPickerModalProps) => {
  const [pickerValue, setPickerValue] = useState<string>(
    RESOURCE_PICKER_CONDITIONS.ALL,
  );
  const [keyword, setKeyword] = useState('');
  const [loading, setLoading] = useState(false);
  const [skills, setSkills] = useState<SkillPickerOption[]>([]);

  const { ids: filterIds, loading: filterLoading } = useResourcePickerFilterIds(
    {
      spaceId,
      kind: 'skills',
      value: pickerValue,
    },
  );

  const loadSkills = useCallback(async () => {
    if (!visible || !spaceId) {
      return;
    }
    setLoading(true);
    try {
      const res = await fetch('/api/skill/list', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          space_id: spaceId,
          keyword: keyword.trim(),
          page: 1,
          page_size: 100,
        }),
      });
      const json = await res.json();
      if (!res.ok || (typeof json.code === 'number' && json.code !== 0)) {
        setSkills([]);
        return;
      }
      const list = (json.data?.list ?? []) as SkillPickerOption[];
      setSkills(list);
    } catch {
      setSkills([]);
    } finally {
      setLoading(false);
    }
  }, [visible, spaceId, keyword]);

  useEffect(() => {
    loadSkills();
  }, [loadSkills]);

  const filtered = skills.filter(sk => {
    if (filterIds !== null && !filterIds.has(sk.id)) {
      return false;
    }
    return true;
  });

  return (
    <UICompositionModal
      visible={visible}
      header="选择 Skills"
      onCancel={onClose}
      sider={
        <UICompositionModalSider>
          <UIResourcePickerSider
            spaceId={spaceId}
            kind="skills"
            value={pickerValue}
            onChange={setPickerValue}
          />
        </UICompositionModalSider>
      }
      content={
        <UICompositionModalMain
          filter={
            <div className="flex items-center gap-[8px] w-full">
              <Input
                value={keyword}
                onChange={setKeyword}
                placeholder="搜索 Skill 名称、Slug 或描述..."
                showClear
                className="flex-1"
              />
              <Button size="small" theme="borderless" onClick={loadSkills}>
                刷新
              </Button>
            </div>
          }
        >
          {loading || filterLoading ? (
            <div className="py-[48px] flex justify-center">
              <Spin />
            </div>
          ) : filtered.length === 0 ? (
            <Empty
              title="暂无可选 Skill"
              description="请先在工作空间「Skills」模块创建或导入 Skill。"
            />
          ) : (
            <div className="flex flex-col gap-[8px]">
              {filtered.map(sk => {
                const added = addedSkillIds.includes(sk.id);
                return (
                  <div
                    key={sk.id}
                    className="p-[12px] rounded-[8px] border border-solid coz-stroke-primary coz-bg-max flex items-center justify-between gap-[12px]"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-[6px]">
                        <Typography.Text strong className="truncate">
                          {sk.name}
                        </Typography.Text>
                        <Tag size="small" color="purple">
                          {sk.slug}
                        </Tag>
                        {sk.latest_version ? (
                          <Tag size="small" color="cyan">
                            v{sk.latest_version.replace(/^v/i, '')}
                          </Tag>
                        ) : (
                          <Tag size="small" color="grey">
                            草稿
                          </Tag>
                        )}
                      </div>
                      <div className="text-[12px] coz-fg-dim truncate mt-[2px]">
                        {sk.description || '暂无描述'}
                      </div>
                    </div>
                    <Button
                      size="small"
                      theme={added ? 'light' : 'solid'}
                      color={added ? 'primary' : 'hgltplus'}
                      onClick={() => {
                        if (added) {
                          onRemoveSkill?.(sk.id);
                        } else {
                          onAddSkill(sk);
                        }
                      }}
                    >
                      {added ? '已添加' : '添加'}
                    </Button>
                  </div>
                );
              })}
            </div>
          )}
        </UICompositionModalMain>
      }
    />
  );
};
