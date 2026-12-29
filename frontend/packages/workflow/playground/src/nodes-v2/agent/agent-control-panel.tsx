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

import { tr } from '@newcoze-arch/i18n';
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
    <FormCard
      header={tr('执行限制与操作审批', 'Execution Limits & Approvals')}
      tooltip={tr(
        '限制单次运行的最大推理轮数、超时与 Token 消耗，并配置触发工具调用审批中断（由试运行面板或业务侧 SDK 确认后继续）的规则',
        'Bound per-run reasoning turns, timeout, and token usage, and configure when tool calls pause with an approval interrupt for the test panel or SDK caller to review and resume',
      )}
      defaultExpand={false}
    >
      <div className="flex flex-col gap-[10px]">
        <div className="grid grid-cols-2 gap-[8px]">
          <div>
            <div className="text-[12px] coz-fg-secondary mb-[4px]">
              {tr('最大推理轮数 (1–50)', 'Max Turns (1–50)')}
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
              {tr('单次运行超时 (毫秒)', 'Timeout (ms)')}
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
              {tr('累计 Token 上限 (0 = 不限)', 'Max Total Tokens (0 = unlimited)')}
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
              {tr('达到最大轮数处理', 'When Max Turns Reached')}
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
                {
                  label: tr('汇总当前进展并返回', 'Summarize progress & return'),
                  value: 'force_summary',
                },
                { label: tr('直接报错终止', 'Fail execution'), value: 'fail' },
              ]}
            />
          </div>
        </div>

        <div className="grid grid-cols-2 gap-[8px]">
          <div>
            <div className="text-[12px] coz-fg-secondary mb-[4px]">
              {tr('工具调用范围', 'Tool Access')}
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
                {
                  label: tr('允许全部已挂载工具', 'Allow all mounted tools'),
                  value: 'allow_all',
                },
                {
                  label: tr('仅允许白名单内工具', 'Allowlisted tools only'),
                  value: 'allow_list',
                },
                {
                  label: tr('禁止调用任何工具', 'Disable all tool calls'),
                  value: 'deny_all',
                },
              ]}
            />
          </div>
          <div>
            <div className="text-[12px] coz-fg-secondary mb-[4px]">
              {tr('工具执行审批（中断）', 'Approval Interrupt Policy')}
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
                {
                  label: tr('仅敏感操作需调用方审批', 'Sensitive tools only'),
                  value: 'sensitive_only',
                },
                {
                  label: tr('每次工具调用均需审批', 'Approve every tool call'),
                  value: 'always',
                },
                {
                  label: tr('不审批（全自动执行）', 'Never (auto-execute)'),
                  value: 'never',
                },
              ]}
            />
          </div>
        </div>

        {ctrl.tool_permission_mode === 'allow_list' ? (
          <div>
            <div className="text-[12px] coz-fg-secondary mb-[4px]">
              {tr(
                '允许调用的工具名白名单（逗号分隔）',
                'Allowed Tool Names (comma-separated)',
              )}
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
              placeholder={tr(
                '例如：search_docs, get_order_status',
                'e.g. search_docs, get_order_status',
              )}
            />
          </div>
        ) : null}

        {ctrl.approval_policy !== 'never' ? (
          <div>
            <div className="text-[12px] coz-fg-secondary mb-[4px]">
              {tr(
                '额外指定需暂停审批的工具名（逗号分隔，可选）',
                'Additional Tools Requiring Approval (comma-separated, optional)',
              )}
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
              placeholder={tr(
                '例如：run_skill_script, refund_order',
                'e.g. run_skill_script, refund_order',
              )}
            />
          </div>
        ) : null}
      </div>
    </FormCard>
  );
};
