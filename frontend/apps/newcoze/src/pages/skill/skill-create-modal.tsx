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
          Toast.warning('请填写 Skill 名称');
          return;
        }
        if (!description.trim()) {
          Toast.warning(
            '请填写 Skill 描述（Agent 将依据名称与描述决定是否加载该 Skill）',
          );
          return;
        }
        const resp = await skillApi.createSkill({
          space_id: spaceId,
          name: name.trim(),
          slug: slug.trim() || undefined,
          description: description.trim(),
        });
        Toast.success('Skill 已创建');
        reset();
        onCreated(resp.skill.id);
      } else {
        if (importFile) {
          const resp = await skillApi.importSkillZip({
            space_id: spaceId,
            file: importFile,
            slug: importSlug.trim() || undefined,
          });
          Toast.success('Skill 已导入');
          reset();
          onCreated(resp.skill.id);
        } else if (importMarkdown.trim()) {
          const resp = await skillApi.importSkillMD({
            space_id: spaceId,
            skill_md: importMarkdown,
            slug: importSlug.trim() || undefined,
          });
          Toast.success('Skill 已导入');
          reset();
          onCreated(resp.skill.id);
        } else {
          Toast.warning('请上传 .zip / SKILL.md 文件或粘贴 SKILL.md 内容');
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
      title="新建 / 导入 Skill"
      width={560}
      okText={activeTab === 'create' ? '创建' : '导入'}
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
        <TabPane tab="新建 Skill" itemKey="create">
          <div className="flex flex-col gap-[12px] pt-[12px]">
            <div>
              <div className="text-[13px] font-medium mb-[4px]">
                名称 <span className="text-red-500">*</span>
              </div>
              <Input
                value={name}
                onChange={v => {
                  setName(v);
                  if (!slugTouched) {
                    setSlug(slugify(v));
                  }
                }}
                placeholder="例如：Go 代码审查规范"
              />
            </div>
            <div>
              <div className="text-[13px] font-medium mb-[4px]">
                目录标识（Slug）
              </div>
              <Input
                value={slug}
                onChange={v => {
                  setSlugTouched(true);
                  setSlug(v);
                }}
                placeholder="例如：go-code-review（小写字母、数字和连字符）"
              />
              <div className="text-[12px] coz-fg-dim mt-[2px]">
                遵循 Agent Skills 开放规范，将作为导出目录名及 Agent 调用标识。
              </div>
            </div>
            <div>
              <div className="text-[13px] font-medium mb-[4px]">
                描述（用于渐进式触发） <span className="text-red-500">*</span>
              </div>
              <TextArea
                rows={3}
                value={description}
                onChange={setDescription}
                placeholder="清晰说明该 Skill 的适用场景和核心能力，Agent 初始化时仅加载名称与描述"
              />
            </div>
          </div>
        </TabPane>
        <TabPane tab="导入标准 Skill" itemKey="import">
          <div className="flex flex-col gap-[12px] pt-[12px]">
            <div>
              <div className="text-[13px] font-medium mb-[4px]">
                上传 .zip 压缩包或 SKILL.md 文件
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
                支持标准目录结构：<code>SKILL.md</code>（必需）、
                <code>scripts/</code>、<code>references/</code>、
                <code>assets/</code>。
              </div>
            </div>
            <div>
              <div className="text-[13px] font-medium mb-[4px]">
                自定义 Slug（可选）
              </div>
              <Input
                value={importSlug}
                onChange={setImportSlug}
                placeholder="留空则自动从压缩包目录名或 frontmatter name 推导"
              />
            </div>
            <div>
              <div className="text-[13px] font-medium mb-[4px]">
                或直接粘贴 SKILL.md 内容
              </div>
              <TextArea
                rows={6}
                value={importMarkdown}
                onChange={setImportMarkdown}
                placeholder={
                  '---\nname: go-code-review\ndescription: Go 代码审查规范\n---\n\n# 指令内容'
                }
              />
            </div>
          </div>
        </TabPane>
      </Tabs>
    </Modal>
  );
};
