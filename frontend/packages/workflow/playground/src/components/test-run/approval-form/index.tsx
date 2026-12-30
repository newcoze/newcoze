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

import { useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import { EventType, workflowApi } from '@newcoze-arch/bot-api/workflow_api';
import { useService } from '@flowgram-adapter/free-layout-editor';
import {
  Button,
  Modal,
  Tag,
  TextArea,
  Toast,
  Typography,
} from '@coze-arch/coze-design';

import { WorkflowRunService } from '@/services';
import { useExecStateEntity, useGlobalState } from '@/hooks';

interface ApprovalPayload {
  tool_call_id?: string;
  tool_name?: string;
  tool_category?: string;
  arguments?: string;
  reason?: string;
  step?: number;
}

export const ApprovalForm = () => {
  const { workflowId, spaceId } = useGlobalState();
  const exeState = useExecStateEntity();
  const runService = useService<WorkflowRunService>(WorkflowRunService);
  const approvalEvent = exeState.getNodeEvent(EventType.AgentApproval);

  const [comment, setComment] = useState('');
  const [submitting, setSubmitting] = useState(false);

  if (!approvalEvent) {
    return null;
  }

  let payload: ApprovalPayload = {};
  try {
    payload = JSON.parse(approvalEvent.data || '{}') as ApprovalPayload;
  } catch {
    payload = { reason: approvalEvent.data };
  }

  const submitDecision = async (decision: 'approve' | 'reject') => {
    setSubmitting(true);
    try {
      await workflowApi.WorkFlowTestResume({
        workflow_id: workflowId,
        space_id: spaceId,
        event_id: approvalEvent.id,
        execute_id: exeState.config.executeId,
        data: JSON.stringify({
          decision,
          comment: comment.trim(),
        }),
      });
      setComment('');
      Toast.success(
        decision === 'approve'
          ? tr('已批准执行，流程继续运行', 'Approved — resuming execution')
          : tr(
              '已拒绝该工具调用，Agent 将按反馈调整后续步骤',
              'Rejected — Agent will adapt its next step',
            ),
      );
      runService.continueTestRun();
    } catch (e) {
      Toast.error(
        (e as Error).message || tr('提交审批失败', 'Failed to submit decision'),
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      visible={Boolean(approvalEvent)}
      title={tr(
        `Agent 工具调用审批：${approvalEvent.node_title || 'Agent'}`,
        `Agent Tool Call Approval: ${approvalEvent.node_title || 'Agent'}`,
      )}
      closable={false}
      maskClosable={false}
      width={540}
      footer={
        <div className="flex justify-end gap-[8px]">
          <Button
            type="danger"
            loading={submitting}
            onClick={() => submitDecision('reject')}
          >
            {tr('拒绝执行', 'Reject')}
          </Button>
          <Button
            color="primary"
            className="nc-btn-primary"
            loading={submitting}
            onClick={() => submitDecision('approve')}
          >
            {tr('批准执行', 'Approve')}
          </Button>
        </div>
      }
    >
      <div className="flex flex-col gap-[12px]">
        <div className="text-[12px] coz-fg-secondary rounded-[6px] coz-bg-secondary px-[10px] py-[8px]">
          {tr(
            '该工具调用触发了人工确认中断。线上集成时，平台会向 SDK 调用方返回 interrupt_data，由业务端完成确认后调用 resume 接口恢复流程。',
            'This tool call paused for human confirmation. In production, the platform returns interrupt_data to your SDK caller so your app can confirm and resume via the resume endpoint.',
          )}
        </div>
        <div className="flex items-center gap-[8px]">
          <Typography.Text strong>
            {tr('待调用工具：', 'Tool: ')}
            {payload.tool_name || tr('未知工具', 'Unknown tool')}
          </Typography.Text>
          {payload.tool_category ? (
            <Tag size="small" color="orange">
              {payload.tool_category}
            </Tag>
          ) : null}
          {payload.step ? (
            <Tag size="small" color="blue">
              {tr(`第 ${payload.step} 轮`, `Turn ${payload.step}`)}
            </Tag>
          ) : null}
        </div>
        {payload.reason ? (
          <div className="text-[13px] coz-fg-secondary">{payload.reason}</div>
        ) : null}
        <div>
          <div className="text-[12px] coz-fg-dim mb-[4px]">
            {tr('调用入参', 'Arguments')}
          </div>
          <pre className="p-[10px] rounded-[6px] coz-bg-secondary text-[12px] font-mono overflow-auto max-h-[200px] m-0">
            {payload.arguments || '{}'}
          </pre>
        </div>
        <div>
          <div className="text-[12px] coz-fg-dim mb-[4px]">
            {tr('审批备注（可选）', 'Feedback Comment (Optional)')}
          </div>
          <TextArea
            rows={2}
            value={comment}
            onChange={setComment}
            placeholder={tr(
              '拒绝时可说明原因或替代建议，Agent 将根据此反馈调整下一步操作',
              'Optional reason or guidance when rejecting—the Agent will adapt its next action accordingly',
            )}
          />
        </div>
      </div>
    </Modal>
  );
};
