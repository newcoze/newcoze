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

import React, { type FC, useContext } from 'react';

import {
  UICompositionModalSider,
  UIResourcePickerSider,
} from '@newcoze-arch/bot-semi';
import { WorkflowMode } from '@newcoze-workflow/base/api';

import WorkflowModalContext from '../workflow-modal-context';
import { type WorkFlowModalModeProps } from '../type';

/**
 * The left side of the workflow picker only shows the condition groups and
 * the custom groups of the space. The search box lives in the header of the
 * list and there is no create entry inside the picker.
 */
export const WorkflowModalSider: FC<WorkFlowModalModeProps> = () => {
  const context = useContext(WorkflowModalContext);

  if (!context) {
    return null;
  }

  const kind =
    context.flowMode === WorkflowMode.ChatFlow ? 'chatflows' : 'workflows';

  return (
    <UICompositionModalSider style={{ paddingTop: 0 }}>
      <UICompositionModalSider.Content>
        <UIResourcePickerSider
          spaceId={context.spaceId}
          kind={kind}
          value={context.modalState.pickerValue}
          onChange={pickerValue => {
            context.updateModalState({ pickerValue });
          }}
        />
      </UICompositionModalSider.Content>
    </UICompositionModalSider>
  );
};

WorkflowModalSider.displayName = 'WorkflowModalSider';
