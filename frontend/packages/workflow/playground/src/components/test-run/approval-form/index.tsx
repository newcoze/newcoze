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
      Toast.success(decision === 'approve' ? '已批准执行' : '已拒绝该操作');
      runService.continueTestRun();
    } catch (e) {
      Toast.error((e as Error).message || '提交审批失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      visible={Boolean(approvalEvent)}
      title={`Agent 敏感操作审批：${approvalEvent.node_title || 'Agent'}`}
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
            拒绝执行
          </Button>
          <Button
            color="hgltplus"
            className="!bg-[#2B5CFF]"
            loading={submitting}
            onClick={() => submitDecision('approve')}
          >
            批准执行
          </Button>
        </div>
      }
    >
      <div className="flex flex-col gap-[12px]">
        <div className="flex items-center gap-[8px]">
          <Typography.Text strong>
            工具：{payload.tool_name || '未知工具'}
          </Typography.Text>
          {payload.tool_category ? (
            <Tag size="small" color="orange">
              {payload.tool_category}
            </Tag>
          ) : null}
          {payload.step ? (
            <Tag size="small" color="blue">
              第 {payload.step} 轮
            </Tag>
          ) : null}
        </div>
        {payload.reason ? (
          <div className="text-[13px] coz-fg-secondary">{payload.reason}</div>
        ) : null}
        <div>
          <div className="text-[12px] coz-fg-dim mb-[4px]">调用参数</div>
          <pre className="p-[10px] rounded-[6px] coz-bg-secondary text-[12px] font-mono overflow-auto max-h-[200px] m-0">
            {payload.arguments || '{}'}
          </pre>
        </div>
        <div>
          <div className="text-[12px] coz-fg-dim mb-[4px]">
            审批备注（可选）
          </div>
          <TextArea
            rows={2}
            value={comment}
            onChange={setComment}
            placeholder="拒绝时可填写原因，Agent 将根据反馈调整后续策略"
          />
        </div>
      </div>
    </Modal>
  );
};
