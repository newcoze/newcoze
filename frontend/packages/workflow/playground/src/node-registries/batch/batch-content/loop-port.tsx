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

import { useLayoutEffect } from 'react';

import {
  useCurrentEntity,
  useService,
  WorkflowLinesManager,
  WorkflowNodePortsData,
  WorkflowSelectService,
} from '@flowgram-adapter/free-layout-editor';

import { Port } from '@/components/node-render/node-render-new/fields/port';

export const BatchPort = () => {
  const node = useCurrentEntity();
  const selectService = useService<WorkflowSelectService>(
    WorkflowSelectService,
  );
  const linesManager = useService<WorkflowLinesManager>(WorkflowLinesManager);

  useLayoutEffect(() => {
    const syncPorts = () => {
      const portsData = node.getData<WorkflowNodePortsData>(
        WorkflowNodePortsData,
      );
      if (!portsData) {
        return;
      }
      portsData.updateDynamicPorts();
      // Ensure the link port never retains a detached DOM targetElement across selection switches
      const linkPort = portsData.getPortEntityByKey(
        'output',
        'batch-output-to-function',
      );
      if (linkPort?.targetElement && !linkPort.targetElement.isConnected) {
        portsData.updateDynamicPorts();
        linesManager.forceUpdate();
      }
    };
    syncPorts();
    const dispose = selectService.onSelectionChanged(() => {
      requestAnimationFrame(syncPorts);
    });
    return () => {
      dispose.dispose();
    };
  }, [node, selectService, linesManager]);

  return (
    <>
      <Port
        id={'batch-output-to-function'}
        type="output"
        style={{
          position: 'absolute',
          width: 20,
          height: 20,
          right: 'unset',
          top: 'unset',
          bottom: 0,
          left: '50%',
          transform: 'translate(-50%, 50%)',
        }}
      />
      <Port
        id={'batch-output'}
        type="output"
        style={{
          position: 'absolute',
          right: '0',
        }}
      />
    </>
  );
};
