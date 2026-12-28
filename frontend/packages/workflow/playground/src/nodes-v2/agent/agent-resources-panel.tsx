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
        header={`Skills (${skills.length})`}
        actionButton={
          !readonly ? (
            <Button
              size="small"
              theme="borderless"
              onClick={() => setSkillModalOpen(true)}
            >
              + 添加
            </Button>
          ) : null
        }
      >
        {skills.length === 0 ? (
          <div className="text-[12px] coz-fg-dim">
            未关联 Skill。关联后 Agent
            将在初始化时仅加载名称与描述，按需渐进式读取 SKILL.md 与参考文档。
          </div>
        ) : (
          <div className="flex flex-col gap-[8px]">
            {skills.map((sk, idx) => {
              const meta = skillMetaMap[sk.skill_id];
              const versionOptions = [
                { label: '最新已发布', value: '' },
                { label: '草稿 (仅调试)', value: 'draft' },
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
                        移除
                      </Button>
                    ) : null}
                  </div>
                  <div className="flex items-center justify-between gap-[8px]">
                    <Select
                      size="small"
                      disabled={readonly}
                      className="w-[150px]"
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
                      <span className="text-[12px]">允许执行 scripts/</span>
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
        header={`文件库（只读） (${fileboxes.length})`}
        actionButton={
          !readonly ? (
            <Button size="small" theme="borderless" onClick={openFileBoxPicker}>
              + 添加文件库
            </Button>
          ) : null
        }
      >
        {fileboxes.length === 0 ? (
          <div className="text-[12px] coz-fg-dim">
            未绑定工作空间文件库。绑定后 Agent 可只读浏览文件内容，Skill
            脚本可从 /workspace/&lt;slug&gt; 读取文件。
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
                      只读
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
                      移除
                    </Button>
                  ) : null}
                </div>
                <Input
                  size="small"
                  disabled={readonly}
                  value={fb.sub_path ?? ''}
                  placeholder="可选：限定只读子目录前缀，如 reports/2026"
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
        header={`Tools (${mcpTools.length})`}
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
            未挂载 MCP 工具。添加后由 Agent 在多轮推理中自主决策调用。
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
                    <span className="text-[11px]">需审批</span>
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
                      删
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
        header={`知识库 (${knowledgeList.length})`}
        actionButton={
          !readonly ? (
            <Button
              size="small"
              theme="borderless"
              onClick={openKnowledgePicker}
            >
              + 添加
            </Button>
          ) : null
        }
      >
        {knowledgeList.length === 0 ? (
          <div className="text-[12px] coz-fg-dim">
            未关联知识库。关联后 Agent 将自主决定是否以及如何检索知识库。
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
                    移除
                  </Button>
                ) : null}
              </div>
            ))}
            <div className="grid grid-cols-2 gap-[8px] pt-[4px]">
              <div>
                <div className="text-[11px] coz-fg-dim mb-[2px]">默认 TopK</div>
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
                  最低相似度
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

      {/* Knowledge Picker Modal */}
      <Modal
        visible={fileBoxModalOpen}
        title="绑定工作空间文件库（只读）"
        footer={null}
        onCancel={() => setFileBoxModalOpen(false)}
      >
        <div className="flex flex-col gap-[8px] max-h-[360px] overflow-y-auto">
          {fileBoxOptions.length === 0 ? (
            <div className="text-[12px] coz-fg-dim py-[20px] text-center">
              当前工作空间暂无文件库，请先在左侧「文件库」页面创建并上传文件。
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
                        {fb.file_count} 文件
                      </Tag>
                    </div>
                    <div className="text-[12px] coz-fg-dim truncate mt-[2px]">
                      {fb.description || '只读文件存储资源'}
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
                    {added ? '已添加' : '添加'}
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
        title="关联知识库"
        footer={null}
        onCancel={() => setKbModalOpen(false)}
      >
        <div className="flex flex-col gap-[8px] max-h-[360px] overflow-y-auto">
          {kbOptions.map(kb => {
            const added = knowledgeList.some(k => k.knowledge_id === kb.res_id);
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
                    {kb.description || '暂无描述'}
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
                  {added ? '已添加' : '添加'}
                </Button>
              </div>
            );
          })}
        </div>
      </Modal>
    </div>
  );
};
