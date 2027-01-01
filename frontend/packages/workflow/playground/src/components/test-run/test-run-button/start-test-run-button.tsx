/*
 * Copyright 2025 coze-dev Authors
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

import React, { useState } from 'react';

import { useEntity } from '@flowgram-adapter/free-layout-editor';
import { BaseTestButton } from '@newcoze-workflow/test-run';
import { I18n, type I18nKeysNoOptionsType } from '@newcoze-arch/i18n';
import { useSpaceStore } from '@newcoze-arch/bot-studio-store';
import { Tooltip, type ButtonProps } from '@coze-arch/coze-design';

import { useTestRunReporterService, useGlobalState } from '@/hooks';

import { useTestRunFlowV2 } from '../hooks/use-test-run-flow-v2';

type StartTestRunButtonProps = Pick<ButtonProps, 'size'>;

import { WorkflowTestFormStateEntity } from '../../../entities';

export const StartTestRunButton: React.FC<StartTestRunButtonProps> = props => {
  const [loading, setLoading] = useState(false);
  const testFormState = useEntity<WorkflowTestFormStateEntity>(
    WorkflowTestFormStateEntity,
  );
  const {
    config: { frozen },
  } = testFormState;
  const { projectId, projectCommitVersion, spaceId } = useGlobalState();
  const roleType = useSpaceStore(s => {
    const matched = s.spaceList?.find(
      item => String(item.id) === String(spaceId),
    );
    const matchedRole = (
      matched as unknown as { role_type?: number } | undefined
    )?.role_type;
    if (matchedRole !== undefined) {
      return matchedRole;
    }
    if (s.space && String(s.space.id) === String(spaceId)) {
      return (s.space as unknown as { role_type?: number }).role_type;
    }
    return undefined;
  });
  const isViewer = Number(roleType) === 2;

  const disabled =
    isViewer || !!frozen || loading || !!(projectId && projectCommitVersion);
  const testRunReporterService = useTestRunReporterService();
  const { testRunFlow } = useTestRunFlowV2();

  const button = (
    <BaseTestButton
      disabled={disabled}
      onClick={async () => {
        if (isViewer) {
          return;
        }
        testRunReporterService.tryStart({
          scene: 'toolbar',
        });
        try {
          setLoading(true);
          await testRunFlow();
        } catch (error) {
          // Errors are toasted by validation/run layer; avoid silent unhandled rejection
          console.error('test run failed', error);
        } finally {
          setLoading(false);
        }
      }}
      {...props}
    >
      {I18n.t('workflow_detail_title_testrun')}
    </BaseTestButton>
  );

  if (isViewer) {
    return (
      <Tooltip
        content={I18n.t(
          'workflow_testrun_viewer_disabled_tip' as I18nKeysNoOptionsType,
          {},
          '只读成员无试运行执行权限',
        )}
      >
        <span className="inline-flex">{button}</span>
      </Tooltip>
    );
  }

  return button;
};
