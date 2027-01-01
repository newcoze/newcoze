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

import { useCallback } from 'react';

import { WorkflowMode } from '@newcoze-workflow/base/api';
import { useValidationService } from '@newcoze-workflow/base/services';
import { useService } from '@flowgram-adapter/free-layout-editor';
import { Toast } from '@coze-arch/coze-design';

import { WorkflowRunService } from '@/services';
import { useValidateWorkflow } from '@/hooks/use-validate-workflow';
import { useFloatLayoutService, useSaveService } from '@/hooks';
import { LayoutPanelKey } from '@/constants';

import { useTestFormSchema } from './use-test-form-schema';
import { useIsSpaceViewer } from './use-is-space-viewer';
import { useGetStartNode } from './use-get-start-node';

export const useTestRunFlowV2 = () => {
  const runService = useService<WorkflowRunService>(WorkflowRunService);
  const floatLayoutService = useFloatLayoutService();
  const saveService = useSaveService();
  const { getNode } = useGetStartNode();

  const { validate } = useValidateWorkflow();
  const validationService = useValidationService();
  const { generate } = useTestFormSchema();
  const isViewer = useIsSpaceViewer();
  const validateFlow = useCallback(async () => {
    const hasError = await validate();
    if (hasError) {
      const errorsV2 = validationService.store.getState().errorsV2;
      const firstErrorMsg = Object.values(errorsV2 || {})
        .flatMap(item => Object.values(item?.errors || {}).flat())
        .map(err => err?.errorInfo)
        .find(msg => Boolean(msg));
      if (firstErrorMsg) {
        Toast.error(firstErrorMsg);
      }
      floatLayoutService.open('problemPanel', 'bottom');
    }
    return hasError;
  }, [validate, validationService, floatLayoutService]);

  const testRunFlow = useCallback(async () => {
    if (isViewer) {
      return;
    }
    const node = getNode();
    if (!node) {
      return;
    }
    // If the process is being saved, wait for the save to complete
    await saveService.waitSaving();
    // Save the process once
    await saveService.save();
    // Result of dry run
    runService.clearTestRun();
    if (runService.globalState.flowMode === WorkflowMode.ChatFlow) {
      // If it is chatflow verification, it needs to be blocked.
      if (await validateFlow()) {
        return;
      }
      floatLayoutService.open(LayoutPanelKey.TestChatFlowForm, 'right', {
        node,
      });
      return;
    }
    // The form can be opened first.
    floatLayoutService.open(LayoutPanelKey.TestFlowForm, 'right', { node });
    // Stop if the verification is wrong
    if (await validateFlow()) {
      return;
    }
    const schema = await generate();
    // Stop if there is a form entry
    if (schema?.fields.length) {
      return;
    }
    runService.testRun();
  }, [isViewer, validateFlow, runService, floatLayoutService]);

  return { testRunFlow };
};
