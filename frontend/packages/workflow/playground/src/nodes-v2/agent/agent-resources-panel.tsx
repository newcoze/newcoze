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

/* eslint-disable max-lines -- multi-resource configuration panel */
import { useEffect, useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import { ResourceObjectIcon } from '@newcoze-arch/bot-icons';
import {
  Button,
  Checkbox,
  Input,
  InputNumber,
  Modal,
  Select,
  Tag,
} from '@coze-arch/coze-design';

import { useGlobalState } from '@/hooks';
import { FormCard } from '@/form-extensions/components/form-card';
import {
  SkillPickerModal,
  type SkillPickerOption,
} from '@/components/skill-picker-modal';
import { useMCPToolModal } from '@/components/mcp-tool-modal';

import {
  type AgentFileBoxRefDTO,
  type AgentKnowledgeRefDTO,
  type AgentParamDTO,
  type AgentSkillRefDTO,
} from './types';

export interface AgentResourcesPanelProps {
  value?: AgentParamDTO;
  readonly?: boolean;
  onChange: (next: AgentParamDTO) => void;
}

interface SimpleResourceOption {
  res_id: string;
  name: string;
  description: string;
}

interface FileBoxOption {
  id: string;
  slug: string;
  name: string;
  description: string;
  file_count: number;
}

const DEFAULT_TOP_K = 5;
const DEFAULT_MIN_SCORE = 0.3;

export const AgentResourcesPanel = ({
  value,
  readonly,
  onChange,
}: AgentResourcesPanelProps) => {
  const { spaceId } = useGlobalState();
  const param: AgentParamDTO = value ?? {};
  const skills = param.skills ?? [];
  const fileboxes = param.fileboxes ?? [];
  const mcpTools = param.mcp_tools ?? [];
  const knowledgeList = param.knowledge_list ?? [];

  const [skillModalOpen, setSkillModalOpen] = useState(false);
  const [skillMetaMap, setSkillMetaMap] = useState<
    Record<string, SkillPickerOption>
  >({});

  const [fileBoxModalOpen, setFileBoxModalOpen] = useState(false);
  const [fileBoxOptions, setFileBoxOptions] = useState<FileBoxOption[]>([]);

  const [kbModalOpen, setKbModalOpen] = useState(false);
  const [kbOptions, setKbOptions] = useState<SimpleResourceOption[]>([]);

  const patch = (partial: Partial<AgentParamDTO>) => {
    onChange({ ...param, ...partial });
  };

  // Preload Skill metadata (names/versions) for currently bound skills.
  useEffect(() => {
    if (!spaceId || skills.length === 0) {
      return;
    }
    fetch('/api/skill/list', {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ space_id: spaceId, page: 1, page_size: 100 }),
    })
      .then(r => r.json())
      .then(json => {
        const list = (json.data?.list ?? []) as SkillPickerOption[];
        const map: Record<string, SkillPickerOption> = {};
        for (const s of list) {
          map[s.id] = s;
        }
        setSkillMetaMap(map);
      })
      .catch(() => undefined);
  }, [spaceId, skills.length]);

  const { node: mcpModalNode, open: openMCPModal } = useMCPToolModal({
    spaceId,
    addedToolIds: mcpTools.map(t => t.tool_id),
    onAddTool: tool => {
      if (mcpTools.some(t => t.tool_id === tool.tool_id)) {
        return;
      }
      patch({
        mcp_tools: [
          ...mcpTools,
          {
            server_id: tool.server_id,
            tool_id: tool.tool_id,
            server_name: tool.server_name,
            tool_name: tool.tool_name,
            require_approval: false,
          },
        ],
      });
    },
    onRemoveTool: toolId => {
      patch({ mcp_tools: mcpTools.filter(t => t.tool_id !== toolId) });
    },
  });

  const openFileBoxPicker = async () => {
    setFileBoxModalOpen(true);
    try {
      const res = await fetch('/api/filebox/list', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ space_id: spaceId, page: 1, page_size: 100 }),
      });
      const json = await res.json();
      setFileBoxOptions((json.data?.list ?? []) as FileBoxOption[]);
    } catch {
      setFileBoxOptions([]);
    }
  };

  const openKnowledgePicker = async () => {
    setKbModalOpen(true);
    try {
      const res = await fetch('/api/resources/list', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          space_id: spaceId,
          kind: 'knowledge',
          page: 1,
          page_size: 100,
        }),
      });
      const json = await res.json();
      setKbOptions((json.data?.list ?? []) as SimpleResourceOption[]);
    } catch {
      setKbOptions([]);
    }
  };

  const updateSkillRef = (idx: number, partial: Partial<AgentSkillRefDTO>) => {
    const next = skills.map((s, i) => (i === idx ? { ...s, ...partial } : s));
    patch({ skills: next });
  };

  return (
    <div className="flex flex-col gap-[8px]">
      {/* 1. Skills (Progressive Disclosure) */}
      <FormCard
        header={tr(
          `技能 Skills (${skills.length})`,
          `Skills (${skills.length})`,
        )}
        actionButton={
          !readonly ? (
            <Button
              size="small"
              theme="borderless"
              onClick={() => setSkillModalOpen(true)}
            >
              {tr('+ 添加', '+ Add')}
            </Button>
          ) : null
        }
      >
        {skills.length === 0 ? (
          <div className="text-[12px] coz-fg-dim">
            {tr(
              '未关联技能（Skill）。关联后 Agent 启动时仅注入技能摘要以节省上下文，仅在命中具体场景时按需读取完整的作业规范（SKILL.md）与脚本。',
              'No Skills linked. At startup, the Agent loads only concise skill summaries to save context, reading the full SKILL.md playbook and scripts on demand when relevant.',
            )}
          </div>
        ) : (
          <div className="flex flex-col gap-[8px]">
            {skills.map((sk, idx) => {
              const meta = skillMetaMap[sk.skill_id];
              const versionOptions = [
                { label: tr('最新已发布版', 'Latest Published'), value: '' },
                {
                  label: tr('当前草稿（仅调试）', 'Current Draft (Debug Only)'),
                  value: 'draft',
                },
                ...(meta?.versions ?? []).map(v => ({
                  label: v.version,
                  value: v.version,
                })),
              ];
              return (
                <div
                  key={sk.skill_id}
                  className="p-[8px] rounded-[6px] border border-solid coz-stroke-primary flex flex-col gap-[6px]"
                >
                  <div className="flex items-center justify-between gap-[6px]">
                    <div className="flex items-center gap-[6px] min-w-0">
                      <ResourceObjectIcon kind="skills" size={24} />
                      <span className="text-[13px] font-medium truncate">
                        {meta?.name || sk.name || sk.skill_id}
                      </span>
                      {meta?.slug || sk.slug ? (
                        <Tag size="small" color="purple">
                          {meta?.slug || sk.slug}
                        </Tag>
                      ) : null}
                    </div>
                    {!readonly ? (
                      <Button
                        size="small"
                        theme="borderless"
                        type="danger"
                        onClick={() =>
                          patch({
                            skills: skills.filter(
                              s => s.skill_id !== sk.skill_id,
                            ),
                          })
                        }
                      >
                        {tr('移除', 'Remove')}
                      </Button>
                    ) : null}
                  </div>
                  <div className="flex items-center justify-between gap-[8px]">
                    <Select
                      size="small"
                      disabled={readonly}
                      className="w-[155px]"
                      value={sk.version ?? ''}
                      optionList={versionOptions}
                      onChange={v =>
                        updateSkillRef(idx, { version: String(v) })
                      }
                    />
                    <Checkbox
                      disabled={readonly}
                      checked={Boolean(sk.allow_scripts)}
                      onChange={e =>
                        updateSkillRef(idx, {
                          allow_scripts: Boolean(e.target.checked),
                        })
                      }
                    >
                      <span className="text-[12px]">
                        {tr('允许运行 scripts/', 'Allow scripts/')}
                      </span>
                    </Checkbox>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </FormCard>

      {/* 1.5 Workspace File Libraries (Strictly Read-Only) */}
      <FormCard
        header={tr(
          `文件库（只读） (${fileboxes.length})`,
          `File Libraries (Read-Only) (${fileboxes.length})`,
        )}
        actionButton={
          !readonly ? (
            <Button size="small" theme="borderless" onClick={openFileBoxPicker}>
              {tr('+ 添加文件库', '+ Add Library')}
            </Button>
          ) : null
        }
      >
        {fileboxes.length === 0 ? (
          <div className="text-[12px] coz-fg-dim">
            {tr(
              '未绑定空间文件库。绑定后 Agent 可按只读方式浏览模板、配置与参考数据，技能脚本也可在沙箱 /workspace/<标识> 目录下直接读取。',
              'No File Libraries mounted. Mounted libraries give the Agent read-only access to templates, configs, and reference data—also accessible to skill scripts under /workspace/<slug>.',
            )}
          </div>
        ) : (
          <div className="flex flex-col gap-[8px]">
            {fileboxes.map((fb, idx) => (
              <div
                key={`fb-${fb.filebox_id}`}
                className="p-[8px] rounded-[6px] border border-solid coz-stroke-primary flex flex-col gap-[6px]"
              >
                <div className="flex items-center justify-between gap-[6px]">
                  <div className="flex items-center gap-[6px] min-w-0">
                    <Tag size="small" color="green">
                      {tr('只读', 'Read-Only')}
                    </Tag>
                    <span className="text-[12px] font-medium truncate">
                      {fb.name || fb.filebox_id}
                    </span>
                    {fb.slug ? (
                      <Tag size="small" color="blue">
                        /workspace/{fb.slug}
                      </Tag>
                    ) : null}
                  </div>
                  {!readonly ? (
                    <Button
                      size="small"
                      theme="borderless"
                      type="danger"
                      onClick={() =>
                        patch({
                          fileboxes: fileboxes.filter(
                            x => x.filebox_id !== fb.filebox_id,
                          ),
                        })
                      }
                    >
                      {tr('移除', 'Remove')}
                    </Button>
                  ) : null}
                </div>
                <Input
                  size="small"
                  disabled={readonly}
                  value={fb.sub_path ?? ''}
                  placeholder={tr(
                    '可选：限定可见子目录前缀，如 reports/2026',
                    'Optional: restrict to sub-folder prefix, e.g. reports/2026',
                  )}
                  onChange={v => {
                    const next = fileboxes.map((it, i) =>
                      i === idx ? { ...it, sub_path: v } : it,
                    );
                    patch({ fileboxes: next });
                  }}
                />
              </div>
            ))}
          </div>
        )}
      </FormCard>

      {/* 2. Tools (MCP Only) */}
      <FormCard
        header={tr(
          `MCP 工具 (${mcpTools.length})`,
          `MCP Tools (${mcpTools.length})`,
        )}
        actionButton={
          !readonly ? (
            <Button size="small" theme="borderless" onClick={openMCPModal}>
              + MCP
            </Button>
          ) : null
        }
      >
        {mcpTools.length === 0 ? (
          <div className="text-[12px] coz-fg-dim">
            {tr(
              '未挂载 MCP 工具。添加后 Agent 可在推理中按需查询外部系统或执行业务操作；勾选「需审批」可在调用前暂停并交由调用方确认。',
              'No MCP tools mounted. Mounted tools let the Agent query external systems or trigger business actions; check "Approval" to pause and request caller confirmation before running.',
            )}
          </div>
        ) : (
          <div className="flex flex-col gap-[6px]">
            {mcpTools.map((t, idx) => (
              <div
                key={`mcp-${t.tool_id}`}
                className="p-[6px] rounded-[6px] border border-solid coz-stroke-primary flex items-center justify-between gap-[6px]"
              >
                <div className="flex items-center gap-[6px] min-w-0">
                  <Tag size="small" color="blue">
                    MCP
                  </Tag>
                  <ResourceObjectIcon kind="mcp" size={24} />
                  <span className="text-[12px] truncate">
                    {t.tool_name || t.tool_id}
                  </span>
                </div>
                <div className="flex items-center gap-[6px] shrink-0">
                  <Checkbox
                    disabled={readonly}
                    checked={Boolean(t.require_approval)}
                    onChange={e => {
                      const next = mcpTools.map((it, i) =>
                        i === idx
                          ? {
                              ...it,
                              require_approval: Boolean(e.target.checked),
                            }
                          : it,
                      );
                      patch({ mcp_tools: next });
                    }}
                  >
                    <span className="text-[11px]">
                      {tr('需审批', 'Approval')}
                    </span>
                  </Checkbox>
                  {!readonly ? (
                    <Button
                      size="small"
                      theme="borderless"
                      type="danger"
                      onClick={() =>
                        patch({
                          mcp_tools: mcpTools.filter(
                            it => it.tool_id !== t.tool_id,
                          ),
                        })
                      }
                    >
                      {tr('移除', 'Remove')}
                    </Button>
                  ) : null}
                </div>
              </div>
            ))}
          </div>
        )}
      </FormCard>

      {/* 3. Knowledge Bases (Autonomous Retrieval) */}
      <FormCard
        header={tr(
          `知识库 (${knowledgeList.length})`,
          `Knowledge Bases (${knowledgeList.length})`,
        )}
        actionButton={
          !readonly ? (
            <Button
              size="small"
              theme="borderless"
              onClick={openKnowledgePicker}
            >
              {tr('+ 添加', '+ Add')}
            </Button>
          ) : null
        }
      >
        {knowledgeList.length === 0 ? (
          <div className="text-[12px] coz-fg-dim">
            {tr(
              '未关联知识库。关联后 Agent 会根据任务需要自主组织查询词并检索匹配的业务文档片段作为回答依据。',
              'No Knowledge Bases linked. Linked knowledge bases let the Agent formulate queries autonomously to ground its answers in your documents.',
            )}
          </div>
        ) : (
          <div className="flex flex-col gap-[8px]">
            {knowledgeList.map(kb => (
              <div
                key={kb.knowledge_id}
                className="p-[6px] rounded-[6px] border border-solid coz-stroke-primary flex items-center justify-between gap-[6px]"
              >
                <span className="text-[12px] truncate">
                  {kb.name || kb.knowledge_id}
                </span>
                {!readonly ? (
                  <Button
                    size="small"
                    theme="borderless"
                    type="danger"
                    onClick={() =>
                      patch({
                        knowledge_list: knowledgeList.filter(
                          k => k.knowledge_id !== kb.knowledge_id,
                        ),
                      })
                    }
                  >
                    {tr('移除', 'Remove')}
                  </Button>
                ) : null}
              </div>
            ))}
            <div className="grid grid-cols-2 gap-[8px] pt-[4px]">
              <div>
                <div className="text-[11px] coz-fg-dim mb-[2px]">
                  {tr('单次召回条数 (TopK)', 'Default TopK')}
                </div>
                <InputNumber
                  size="small"
                  className="w-full"
                  min={1}
                  max={20}
                  disabled={readonly}
                  value={param.knowledge_setting?.top_k ?? DEFAULT_TOP_K}
                  onChange={v =>
                    patch({
                      knowledge_setting: {
                        ...param.knowledge_setting,
                        top_k: Number(v) || DEFAULT_TOP_K,
                      },
                    })
                  }
                />
              </div>
              <div>
                <div className="text-[11px] coz-fg-dim mb-[2px]">
                  {tr('最低相关度阈值', 'Min Relevance Score')}
                </div>
                <InputNumber
                  size="small"
                  className="w-full"
                  min={0}
                  max={1}
                  step={0.05}
                  disabled={readonly}
                  value={
                    param.knowledge_setting?.min_score ?? DEFAULT_MIN_SCORE
                  }
                  onChange={v =>
                    patch({
                      knowledge_setting: {
                        ...param.knowledge_setting,
                        min_score: Number(v) || 0,
                      },
                    })
                  }
                />
              </div>
            </div>
          </div>
        )}
      </FormCard>

      {/* Modals */}
      <SkillPickerModal
        visible={skillModalOpen}
        spaceId={spaceId}
        addedSkillIds={skills.map(s => s.skill_id)}
        onAddSkill={sk => {
          setSkillMetaMap(prev => ({ ...prev, [sk.id]: sk }));
          patch({
            skills: [
              ...skills,
              {
                skill_id: sk.id,
                version: '',
                allow_scripts: false,
                name: sk.name,
                slug: sk.slug,
              },
            ],
          });
        }}
        onRemoveSkill={sid =>
          patch({ skills: skills.filter(s => s.skill_id !== sid) })
        }
        onClose={() => setSkillModalOpen(false)}
      />

      {mcpModalNode}

      {/* File Library Picker Modal */}
      <Modal
        visible={fileBoxModalOpen}
        title={tr(
          '绑定工作空间文件库（只读挂载）',
          'Mount Workspace File Libraries (Read-Only)',
        )}
        footer={null}
        onCancel={() => setFileBoxModalOpen(false)}
      >
        <div className="flex flex-col gap-[8px] max-h-[360px] overflow-y-auto">
          {fileBoxOptions.length === 0 ? (
            <div className="text-[12px] coz-fg-dim py-[20px] text-center">
              {tr(
                '当前工作空间暂无文件库，请先在空间左侧「文件库」页面创建并上传参考文件。',
                'No File Libraries in this workspace yet. Create one and upload files under the workspace "File Libraries" page first.',
              )}
            </div>
          ) : (
            fileBoxOptions.map(fb => {
              const added = fileboxes.some(x => x.filebox_id === fb.id);
              return (
                <div
                  key={fb.id}
                  className="p-[10px] rounded-[6px] border border-solid coz-stroke-primary flex items-center justify-between gap-[8px]"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-[6px]">
                      <span className="text-[13px] font-medium truncate">
                        {fb.name}
                      </span>
                      <Tag size="small" color="blue">
                        /workspace/{fb.slug}
                      </Tag>
                      <Tag size="small" color="grey">
                        {tr(`${fb.file_count} 文件`, `${fb.file_count} files`)}
                      </Tag>
                    </div>
                    <div className="text-[12px] coz-fg-dim truncate mt-[2px]">
                      {fb.description ||
                        tr('只读文件库资源', 'Read-only file library')}
                    </div>
                  </div>
                  <Button
                    size="small"
                    theme={added ? 'light' : 'solid'}
                    onClick={() => {
                      if (added) {
                        patch({
                          fileboxes: fileboxes.filter(
                            x => x.filebox_id !== fb.id,
                          ),
                        });
                      } else {
                        const nextItem: AgentFileBoxRefDTO = {
                          filebox_id: fb.id,
                          name: fb.name,
                          slug: fb.slug,
                          description: fb.description,
                        };
                        patch({ fileboxes: [...fileboxes, nextItem] });
                      }
                    }}
                  >
                    {added ? tr('已添加', 'Added') : tr('添加', 'Add')}
                  </Button>
                </div>
              );
            })
          )}
        </div>
      </Modal>

      {/* Knowledge Picker Modal */}
      <Modal
        visible={kbModalOpen}
        title={tr('关联知识库', 'Link Knowledge Bases')}
        footer={null}
        onCancel={() => setKbModalOpen(false)}
      >
        <div className="flex flex-col gap-[8px] max-h-[360px] overflow-y-auto">
          {kbOptions.length === 0 ? (
            <div className="text-[12px] coz-fg-dim py-[20px] text-center">
              {tr(
                '当前工作空间暂无知识库，请先在空间左侧「知识库」页面创建并发布。',
                'No Knowledge Bases in this workspace yet. Create and publish one under the workspace "Knowledge" page first.',
              )}
            </div>
          ) : (
            kbOptions.map(kb => {
              const added = knowledgeList.some(
                k => k.knowledge_id === kb.res_id,
              );
              return (
                <div
                  key={kb.res_id}
                  className="p-[10px] rounded-[6px] border border-solid coz-stroke-primary flex items-center justify-between gap-[8px]"
                >
                  <div className="min-w-0">
                    <div className="text-[13px] font-medium truncate">
                      {kb.name}
                    </div>
                    <div className="text-[12px] coz-fg-dim truncate">
                      {kb.description || tr('暂无描述', 'No description')}
                    </div>
                  </div>
                  <Button
                    size="small"
                    theme={added ? 'light' : 'solid'}
                    onClick={() => {
                      if (added) {
                        patch({
                          knowledge_list: knowledgeList.filter(
                            k => k.knowledge_id !== kb.res_id,
                          ),
                        });
                      } else {
                        const nextItem: AgentKnowledgeRefDTO = {
                          knowledge_id: kb.res_id,
                          version: 'latest',
                          name: kb.name,
                          description: kb.description,
                        };
                        patch({
                          knowledge_list: [...knowledgeList, nextItem],
                        });
                      }
                    }}
                  >
                    {added ? tr('已添加', 'Added') : tr('添加', 'Add')}
                  </Button>
                </div>
              );
            })
          )}
        </div>
      </Modal>
    </div>
  );
};
