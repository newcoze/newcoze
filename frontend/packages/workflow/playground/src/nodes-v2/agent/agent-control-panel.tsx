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

import { Input, InputNumber, Select } from '@coze-arch/coze-design';

import { FormCard } from '@/form-extensions/components/form-card';

import { type AgentExecutionControlDTO } from './types';

export interface AgentControlPanelProps {
  value?: AgentExecutionControlDTO;
  readonly?: boolean;
  onChange: (next: AgentExecutionControlDTO) => void;
}

export const AgentControlPanel = ({
  value,
  readonly,
  onChange,
}: AgentControlPanelProps) => {
  const ctrl: AgentExecutionControlDTO = {
    max_iterations: 10,
    timeout_ms: 120000,
    max_total_tokens: 0,
    tool_permission_mode: 'allow_all',
    approval_policy: 'sensitive_only',
    on_max_iterations: 'force_summary',
    ...value,
  };

  const patch = (partial: Partial<AgentExecutionControlDTO>) => {
    onChange({ ...ctrl, ...partial });
  };

  return (
    <FormCard header="执行控制" defaultExpand={false}>
      <div className="flex flex-col gap-[10px]">
        <div className="grid grid-cols-2 gap-[8px]">
          <div>
            <div className="text-[12px] coz-fg-secondary mb-[4px]">
              最大执行轮数 (1-50)
            </div>
            <InputNumber
              size="small"
              className="w-full"
              min={1}
              max={50}
              disabled={readonly}
              value={ctrl.max_iterations}
              onChange={v => patch({ max_iterations: Number(v) || 10 })}
            />
          </div>
          <div>
            <div className="text-[12px] coz-fg-secondary mb-[4px]">
              执行超时 (毫秒)
            </div>
            <InputNumber
              size="small"
              className="w-full"
              min={5000}
              max={600000}
              step={5000}
              disabled={readonly}
              value={ctrl.timeout_ms}
              onChange={v => patch({ timeout_ms: Number(v) || 120000 })}
            />
          </div>
        </div>

        <div className="grid grid-cols-2 gap-[8px]">
          <div>
            <div className="text-[12px] coz-fg-secondary mb-[4px]">
              Token 上限 (0 = 不限)
            </div>
            <InputNumber
              size="small"
              className="w-full"
              min={0}
              step={1000}
              disabled={readonly}
              value={ctrl.max_total_tokens}
              onChange={v => patch({ max_total_tokens: Number(v) || 0 })}
            />
          </div>
          <div>
            <div className="text-[12px] coz-fg-secondary mb-[4px]">
              达到最大轮数策略
            </div>
            <Select
              size="small"
              className="w-full"
              disabled={readonly}
              value={ctrl.on_max_iterations}
              onChange={v =>
                patch({
                  on_max_iterations: v as 'force_summary' | 'fail',
                })
              }
              optionList={[
                { label: '强制汇总结果', value: 'force_summary' },
                { label: '报错终止', value: 'fail' },
              ]}
            />
          </div>
        </div>

        <div className="grid grid-cols-2 gap-[8px]">
          <div>
            <div className="text-[12px] coz-fg-secondary mb-[4px]">
              工具调用权限
            </div>
            <Select
              size="small"
              className="w-full"
              disabled={readonly}
              value={ctrl.tool_permission_mode}
              onChange={v =>
                patch({
                  tool_permission_mode: v as
                    'allow_all' | 'allow_list' | 'deny_all',
                })
              }
              optionList={[
                { label: '允许已挂载工具', value: 'allow_all' },
                { label: '仅允许白名单工具', value: 'allow_list' },
                { label: '禁止调用外部工具', value: 'deny_all' },
              ]}
            />
          </div>
          <div>
            <div className="text-[12px] coz-fg-secondary mb-[4px]">
              敏感操作审批策略
            </div>
            <Select
              size="small"
              className="w-full"
              disabled={readonly}
              value={ctrl.approval_policy}
              onChange={v =>
                patch({
                  approval_policy: v as 'never' | 'sensitive_only' | 'always',
                })
              }
              optionList={[
                { label: '仅敏感操作需审批', value: 'sensitive_only' },
                { label: '所有工具调用均审批', value: 'always' },
                { label: '不审批（自动执行）', value: 'never' },
              ]}
            />
          </div>
        </div>

        {ctrl.tool_permission_mode === 'allow_list' ? (
          <div>
            <div className="text-[12px] coz-fg-secondary mb-[4px]">
              允许工具白名单（逗号分隔工具名）
            </div>
            <Input
              size="small"
              disabled={readonly}
              value={(ctrl.allowed_tools ?? []).join(', ')}
              onChange={v =>
                patch({
                  allowed_tools: v
                    .split(',')
                    .map(s => s.trim())
                    .filter(Boolean),
                })
              }
              placeholder="例如：search_docs, get_weather"
            />
          </div>
        ) : null}

        {ctrl.approval_policy !== 'never' ? (
          <div>
            <div className="text-[12px] coz-fg-secondary mb-[4px]">
              额外指定需审批的工具名（逗号分隔，可选）
            </div>
            <Input
              size="small"
              disabled={readonly}
              value={(ctrl.approval_tools ?? []).join(', ')}
              onChange={v =>
                patch({
                  approval_tools: v
                    .split(',')
                    .map(s => s.trim())
                    .filter(Boolean),
                })
              }
              placeholder="例如：run_skill_script, deploy_release"
            />
          </div>
        ) : null}
      </div>
    </FormCard>
  );
};
