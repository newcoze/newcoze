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

/* eslint-disable @newcoze-arch/max-line-per-function -- two-tab create/import Skill modal */
import { useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import {
  Input,
  Modal,
  TabPane,
  Tabs,
  TextArea,
  Toast,
} from '@coze-arch/coze-design';

import { skillApi } from './skill-api';

export interface CreateSkillModalProps {
  visible: boolean;
  spaceId: string;
  onCancel: () => void;
  onCreated: (skillId: string) => void;
}

const slugify = (text: string) =>
  text
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 64);

export const CreateSkillModal = ({
  visible,
  spaceId,
  onCancel,
  onCreated,
}: CreateSkillModalProps) => {
  const [activeTab, setActiveTab] = useState<'create' | 'import'>('create');
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [slugTouched, setSlugTouched] = useState(false);
  const [description, setDescription] = useState('');

  const [importFile, setImportFile] = useState<File | null>(null);
  const [importMarkdown, setImportMarkdown] = useState('');
  const [importSlug, setImportSlug] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const reset = () => {
    setName('');
    setSlug('');
    setSlugTouched(false);
    setDescription('');
    setImportFile(null);
    setImportMarkdown('');
    setImportSlug('');
  };

  const handleOk = async () => {
    setSubmitting(true);
    try {
      if (activeTab === 'create') {
        if (!name.trim()) {
          Toast.warning(tr('请填写 Skill 名称', 'Please enter a Skill name'));
          return;
        }
        if (!description.trim()) {
          Toast.warning(
            tr(
              '请填写触发场景与能力说明，以便 Agent 判断何时加载该 Skill',
              'Please describe when and why an Agent should load this Skill',
            ),
          );
          return;
        }
        const resp = await skillApi.createSkill({
          space_id: spaceId,
          name: name.trim(),
          slug: slug.trim() || undefined,
          description: description.trim(),
        });
        Toast.success(tr('Skill 已创建', 'Skill created'));
        reset();
        onCreated(resp.skill.id);
      } else {
        if (importFile) {
          const resp = await skillApi.importSkillZip({
            space_id: spaceId,
            file: importFile,
            slug: importSlug.trim() || undefined,
          });
          Toast.success(tr('Skill 已导入', 'Skill imported'));
          reset();
          onCreated(resp.skill.id);
        } else if (importMarkdown.trim()) {
          const resp = await skillApi.importSkillMD({
            space_id: spaceId,
            skill_md: importMarkdown,
            slug: importSlug.trim() || undefined,
          });
          Toast.success(tr('Skill 已导入', 'Skill imported'));
          reset();
          onCreated(resp.skill.id);
        } else {
          Toast.warning(
            tr(
              '请上传 .zip / SKILL.md 文件，或直接粘贴指令内容',
              'Upload a .zip / SKILL.md file or paste SKILL.md content',
            ),
          );
        }
      }
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      visible={visible}
      title={tr('新建 / 导入 Skill', 'New / Import Skill')}
      width={560}
      okText={
        activeTab === 'create' ? tr('创建', 'Create') : tr('导入', 'Import')
      }
      confirmLoading={submitting}
      onOk={handleOk}
      onCancel={() => {
        reset();
        onCancel();
      }}
    >
      <Tabs
        activeKey={activeTab}
        onChange={k => setActiveTab(k as 'create' | 'import')}
      >
        <TabPane tab={tr('新建 Skill', 'Create Skill')} itemKey="create">
          <div className="flex flex-col gap-[12px] pt-[12px]">
            <div>
              <div className="text-[13px] font-medium mb-[4px]">
                {tr('名称', 'Name')} <span className="text-red-500">*</span>
              </div>
              <Input
                value={name}
                onChange={v => {
                  setName(v);
                  if (!slugTouched) {
                    setSlug(slugify(v));
                  }
                }}
                placeholder={tr(
                  '例如：合同合规审查指引 / 售后退款处理规范',
                  'e.g. Contract Review Playbook / Refund Policy SOP',
                )}
              />
            </div>
            <div>
              <div className="text-[13px] font-medium mb-[4px]">
                {tr('标识（Slug）', 'Identifier (Slug)')}
              </div>
              <Input
                value={slug}
                onChange={v => {
                  setSlugTouched(true);
                  setSlug(v);
                }}
                placeholder={tr(
                  '例如：contract-review（小写字母、数字与连字符）',
                  'e.g. contract-review (lowercase letters, digits, hyphens)',
                )}
              />
              <div className="text-[12px] coz-fg-dim mt-[2px]">
                {tr(
                  '作为 Agent 运行期加载该套规范以及打包导出的唯一英文标识。',
                  'Unique identifier used when Agents load this Skill at runtime and when exporting archives.',
                )}
              </div>
            </div>
            <div>
              <div className="text-[13px] font-medium mb-[4px]">
                {tr('触发场景与能力说明', 'Trigger Scenarios & Capabilities')}{' '}
                <span className="text-red-500">*</span>
              </div>
              <TextArea
                rows={3}
                value={description}
                onChange={setDescription}
                placeholder={tr(
                  '说明该 Skill 适用的业务任务与处理范围。Agent 会先阅读此说明，仅在匹配当前任务时才按需加载详细指引与脚本，节省上下文开销',
                  'Describe when and for what tasks this Skill applies. Agents read this summary first and load full guides or scripts only when needed',
                )}
              />
            </div>
          </div>
        </TabPane>
        <TabPane tab={tr('导入已有 Skill', 'Import Skill')} itemKey="import">
          <div className="flex flex-col gap-[12px] pt-[12px]">
            <div>
              <div className="text-[13px] font-medium mb-[4px]">
                {tr('上传 .zip 压缩包或 SKILL.md 文件', 'Upload .zip Archive or SKILL.md')}
              </div>
              <input
                type="file"
                accept=".zip,.md"
                onChange={e => {
                  const f = e.target.files?.[0] ?? null;
                  setImportFile(f);
                }}
                className="block w-full text-[13px]"
              />
              <div className="text-[12px] coz-fg-dim mt-[4px]">
                {tr(
                  '兼容通用 Agent Skills 包结构：核心指令 SKILL.md，以及可选的 references/（参考文档）、scripts/（辅助脚本）、assets/（模板资源）。',
                  'Compatible with standard Agent Skills packages: SKILL.md plus optional references/, scripts/, and assets/ folders.',
                )}
              </div>
            </div>
            <div>
              <div className="text-[13px] font-medium mb-[4px]">
                {tr('自定义标识 Slug（可选）', 'Custom Slug (Optional)')}
              </div>
              <Input
                value={importSlug}
                onChange={setImportSlug}
                placeholder={tr(
                  '留空则自动根据压缩包目录名或头部 name 字段生成',
                  'Leave blank to derive from archive folder or frontmatter name',
                )}
              />
            </div>
            <div>
              <div className="text-[13px] font-medium mb-[4px]">
                {tr('或直接粘贴 SKILL.md 内容', 'Or Paste SKILL.md Content')}
              </div>
              <TextArea
                rows={6}
                value={importMarkdown}
                onChange={setImportMarkdown}
                placeholder={tr(
                  '---\nname: contract-review\ndescription: 合同合规审查作业指引\n---\n\n# 审查步骤与判定标准',
                  '---\nname: contract-review\ndescription: Contract compliance review SOP\n---\n\n# Review Steps & Criteria',
                )}
              />
            </div>
          </div>
        </TabPane>
      </Tabs>
    </Modal>
  );
};
