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

/* eslint-disable @typescript-eslint/no-explicit-any */
import { useRef } from 'react';

import { TestFormFieldName } from '@newcoze-workflow/test-run-next';
import {
  TestsetEditPanel,
  TestsetManageProvider,
  FormItemSchemaType,
} from '@newcoze-workflow/test-run';
import { userStoreService } from '@newcoze/user-store';
import {
  PremiumPaywallBanner,
  PremiumPaywallBannerScene,
} from '@newcoze/premium-components-adapter';
import { I18n, type I18nKeysNoOptionsType } from '@newcoze-arch/i18n';
import { useSpaceStore } from '@newcoze-arch/bot-studio-store';
import { IconCozArrowDown, IconCozPlayFill } from '@coze-arch/coze-design/icons';
import { Button, Toast, Typography } from '@coze-arch/coze-design';

import { type WorkflowNodeEntity } from '@/test-run-kit';
import { useValidateWorkflow } from '@/hooks/use-validate-workflow';
import {
  useFloatLayoutService,
  useGlobalState,
  useTestRunReporterService,
} from '@/hooks';

import { trySaveTestset } from '../test-form-v3/mode-form-kit';
import { TestFormV3 } from '../test-form-v3';
import { JsonEditorSemi } from '../test-form-materials/json-editor';
import { ConversationSelectTestset } from '../test-form-materials/conversation-select';
import { useTestsetBizCtx } from '../hooks/use-testset-biz-ctx';
import { useGetStartNode } from '../hooks/use-get-start-node';
import { FieldName } from '../constants';
import { TestsetBotProjectSelect } from './testset-bot-project-select';
import { useChatFlowTestFormStore } from './test-form-provider';

import css from './test-form.module.less';

interface TestWorkflowFormPanelProps {
  node: WorkflowNodeEntity;
}

export const ChatFlowTestForm: React.FC<TestWorkflowFormPanelProps> = ({
  node,
}) => {
  const formApiRef = useRef<any>(null);
  const globalState = useGlobalState();
  const { configExpanded, toggleConfig, startDebug, collapseConfig, patch } =
    useChatFlowTestFormStore(store => ({
      configExpanded: store.configExpanded,
      toggleConfig: store.toggleConfig,
      startDebug: store.startDebug,
      collapseConfig: store.collapseConfig,
      patch: store.patch,
    }));
  const userInfo = userStoreService.useUserInfo();
  const { getNode } = useGetStartNode();
  const reporter = useTestRunReporterService();
  const { validate } = useValidateWorkflow();
  const floatLayoutService = useFloatLayoutService();
  const bizCtx = useTestsetBizCtx();
  const roleType = useSpaceStore(s => {
    const matched = s.spaceList?.find(
      item => String(item.id) === String(globalState.spaceId),
    );
    const matchedRole = (
      matched as unknown as { role_type?: number } | undefined
    )?.role_type;
    if (matchedRole !== undefined) {
      return matchedRole;
    }
    if (s.space && String(s.space.id) === String(globalState.spaceId)) {
      return (s.space as unknown as { role_type?: number }).role_type;
    }
    return undefined;
  });
  const isViewer = Number(roleType) === 2;

  const testRunChatFlowV3 = async () => {
    if (isViewer) {
      return;
    }
    const hasError = await validate();
    if (hasError) {
      floatLayoutService.open('problemPanel', 'bottom');
      return;
    }

    if (!formApiRef.current) {
      return;
    }
    const {
      empty,
      validate: formValidate,
      values,
    } = await formApiRef.current.submit();
    if (!formValidate) {
      Toast.error(I18n.t('workflow_testrun_form_vailate_error_toast'));
      return;
    }
    if (!empty) {
      reporter.formRunUIMode({
        form_ui_mode: formApiRef.current.getUIMode(),
      });
      const testsetSave = values?.[TestFormFieldName.TestsetSave];
      if (testsetSave) {
        const botId = values?.[FieldName.Bot];
        const inputData = values?.[FieldName.Node]?.[FieldName.Input];
        const checkMsg = await trySaveTestset({
          values: inputData,
          bot: botId,
          schema: formApiRef.current.originSchema,
          bizCtx,
          node,
          workflowId: globalState.workflowId,
        });

        if (checkMsg?.checkError) {
          return;
        }
      }
    }
    patch({ formData: values });
    startDebug();
  };

  const handleToggleExpand = () => {
    toggleConfig();
  };

  const handleHeaderKeyDown = (e: React.KeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      toggleConfig();
    }
  };

  return (
    <TestsetManageProvider
      spaceId={globalState.spaceId}
      workflowId={globalState.workflowId}
      userId={userInfo?.user_id_str}
      nodeId={getNode()?.id}
      projectId={globalState.projectId}
      formRenders={{
        [FormItemSchemaType.CHAT]: ConversationSelectTestset as any,
        [FormItemSchemaType.BOT]: TestsetBotProjectSelect as any,
        [FormItemSchemaType.LIST]: JsonEditorSemi as any,
        [FormItemSchemaType.OBJECT]: JsonEditorSemi as any,
      }}
    >
      <div
        className={css['config-panel']}
        data-testid="chatflow-test-config-panel"
      >
        <div
          className={css['config-panel-header']}
          data-testid="chatflow-config-toggle"
          role="button"
          tabIndex={0}
          aria-expanded={configExpanded}
          onClick={handleToggleExpand}
          onKeyDown={handleHeaderKeyDown}
        >
          <div className={css['config-header-left']}>
            <Typography.Text strong fontSize="14px">
              {I18n.t('wf_chatflow_71')}
            </Typography.Text>
            {!configExpanded ? (
              <span className={css['config-collapsed-tip']}>
                {I18n.t(
                  'wf_chatflow_test_config_collapsed_tip' as I18nKeysNoOptionsType,
                  {},
                  '试运行配置（已收起，点击修改）',
                )}
              </span>
            ) : null}
          </div>
          <IconCozArrowDown
            className={css['config-chevron']}
            style={{
              transform: configExpanded ? 'rotate(180deg)' : 'none',
            }}
          />
        </div>
        <div
          className={css['config-panel-body']}
          style={{ display: configExpanded ? 'block' : 'none' }}
        >
          <PremiumPaywallBanner scene={PremiumPaywallBannerScene.Token} />
          <TestFormV3 node={node} onMounted={v => (formApiRef.current = v)} />
        </div>
        <div
          className={css['config-panel-footer']}
          style={{ display: configExpanded ? 'flex' : 'none' }}
        >
          <Button
            color="green"
            className="w-full"
            disabled={isViewer}
            icon={<IconCozPlayFill />}
            onClick={e => {
              e.stopPropagation();
              testRunChatFlowV3();
            }}
          >
            {I18n.t('wf_chatflow_75')}
          </Button>
        </div>
        <div
          style={{
            display: configExpanded ? 'block' : 'none',
            position: 'static',
          }}
        >
          <TestsetEditPanel isChatFlow onParentClose={collapseConfig} />
        </div>
      </div>
    </TestsetManageProvider>
  );
};
