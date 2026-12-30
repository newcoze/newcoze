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

import { tr } from '@newcoze-arch/i18n';
import { ResourceObjectIcon } from '@newcoze-arch/bot-icons';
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
  icon_url?: string;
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
      header={tr('选择技能 (Skills)', 'Select Skills')}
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
                placeholder={tr(
                  '搜索技能名称、标识 (Slug) 或场景说明...',
                  'Search skill name, slug, or description...',
                )}
                showClear
                className="flex-1"
              />
              <Button size="small" theme="borderless" onClick={loadSkills}>
                {tr('刷新', 'Refresh')}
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
              title={tr('暂无可选技能', 'No Skills Available')}
              description={tr(
                '请先在当前工作空间的「技能（Skills）」页面创建或导入技能包；正式发布流程前请确保所选技能已有已发布版本。',
                'Create or import a skill package under the workspace "Skills" page first; publish a skill version before publishing the flow.',
              )}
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
                    <div className="flex items-center gap-[10px] min-w-0 flex-1">
                      <ResourceObjectIcon
                        kind="skills"
                        iconUrl={sk.icon_url}
                        size={36}
                        alt={sk.name}
                      />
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
                              {tr('草稿', 'Draft')}
                            </Tag>
                          )}
                        </div>
                        <div className="text-[12px] coz-fg-dim truncate mt-[2px]">
                          {sk.description || tr('暂无描述', 'No description')}
                        </div>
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
                      {added ? tr('已添加', 'Added') : tr('添加', 'Add')}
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
