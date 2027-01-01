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

import React, { useMemo } from 'react';

import { I18n, type I18nKeysNoOptionsType } from '@newcoze-arch/i18n';
import {
  IconCozPlayFill,
  IconCozStopCircle,
} from '@coze-arch/coze-design/icons';
import { Button, Tooltip } from '@coze-arch/coze-design';
import { type FlowNodeEntity } from '@flowgram-adapter/free-layout-editor';

import { useExecStateEntity } from '@/hooks';

import { useTestRunStatus } from '../hooks/use-test-run-status';
import { useIsSpaceViewer } from '../hooks/use-is-space-viewer';
import { useCancelTestRun } from '../hooks/use-cancel-test-run';
import { START_NODE_ID } from '../constants';

import styles from './styles.module.less';

interface TestFormSheetFooterV2Props {
  node?: FlowNodeEntity;
  disabled?: boolean;
  onClick?: (e: React.MouseEvent) => void;
}

const TestRunFlowButton: React.FC<{
  disabled?: boolean;
  onClick?: (e: React.MouseEvent) => void;
}> = ({ disabled: customDisabled, onClick }) => {
  const { loading, disabled, saveLoading, running } =
    useTestRunStatus(START_NODE_ID);
  const isViewer = useIsSpaceViewer();
  const { cancelTestRun, canceling } = useCancelTestRun();
  const {
    config: { executeId },
  } = useExecStateEntity();
  /** There are different copies in the save. */
  const text = useMemo(
    () =>
      saveLoading
        ? I18n.t('bot_autosave_saving')
        : I18n.t('workflow_detail_title_testrun'),
    [saveLoading],
  );
  // It is running and has an execution id to cancel.
  if (running) {
    return (
      <Button
        icon={<IconCozStopCircle />}
        onClick={cancelTestRun}
        disabled={canceling || (!executeId && disabled)}
        color="primary"
      >
        {I18n.t('devops_publish_changelog_generate_stop')}
      </Button>
    );
  }
  const button = (
    <Button
      disabled={disabled || customDisabled || isViewer}
      loading={loading}
      icon={<IconCozPlayFill />}
      color="green"
      onClick={isViewer ? undefined : onClick}
    >
      {text}
    </Button>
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
export const TestRunNodeButton: React.FC<{
  node: FlowNodeEntity;
  disabled?: boolean;
  onClick?: (e: React.MouseEvent) => void;
}> = ({ node, disabled: customDisabled, onClick }) => {
  const { loading, disabled, isMineRunning } = useTestRunStatus(node.id);
  const { cancelTestRun, canceling } = useCancelTestRun();
  const {
    config: { executeId },
  } = useExecStateEntity();

  return isMineRunning ? (
    <Button
      icon={<IconCozStopCircle />}
      onClick={cancelTestRun}
      disabled={canceling || (!executeId && disabled)}
      color="primary"
      style={{ width: '100%' }}
    >
      {I18n.t('devops_publish_changelog_generate_stop')}
    </Button>
  ) : (
    <Button
      icon={<IconCozPlayFill />}
      disabled={disabled || customDisabled}
      loading={loading}
      onClick={onClick}
      color="green"
      style={{ width: '100%' }}
    >
      {I18n.t('workflow_debug_run')}
    </Button>
  );
};

export const TestFormSheetFooterV2: React.FC<TestFormSheetFooterV2Props> = ({
  node,
  disabled,
  onClick,
}) => (
  <div className={styles['test-form-sheet-footer-v2']}>
    {node ? (
      <TestRunNodeButton node={node} disabled={disabled} onClick={onClick} />
    ) : (
      <TestRunFlowButton disabled={disabled} onClick={onClick} />
    )}
  </div>
);
