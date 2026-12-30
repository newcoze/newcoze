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
  FlowNodeTransformData,
  useCurrentEntity,
  WorkflowNodePortsData,
  type WorkflowPortEntity,
} from '@flowgram-adapter/free-layout-editor';

import { Port } from '@/components/node-render/node-render-new/fields/port';

/**
 * Pin the link port's canvas point directly to the node's bottom-center bounds
 * instead of reading targetElement.getBoundingClientRect(), which can jump
 * off-screen during title edit blur, selection switches, or layout reflows.
 */
const pinPortToBottomCenter = (port?: WorkflowPortEntity) => {
  if (!port) {
    return;
  }
  Object.defineProperty(port, 'point', {
    configurable: true,
    get() {
      const bounds = this.node?.getData(FlowNodeTransformData)?.bounds;
      if (!bounds) {
        return { x: 0, y: 0 };
      }
      return {
        x: bounds.center.x,
        y: bounds.bottom,
      };
    },
  });
};

export const BatchPort = () => {
  const node = useCurrentEntity();

  useLayoutEffect(() => {
    const portsData = node.getData<WorkflowNodePortsData>(
      WorkflowNodePortsData,
    );
    if (!portsData) {
      return;
    }
    const syncLinkPort = () => {
      portsData.updateDynamicPorts();
      const linkPort = portsData.getPortEntityByKey(
        'output',
        'batch-output-to-function',
      );
      pinPortToBottomCenter(linkPort);
    };
    syncLinkPort();
    const dispose = portsData.onDataChange(() => {
      const linkPort = portsData.getPortEntityByKey(
        'output',
        'batch-output-to-function',
      );
      pinPortToBottomCenter(linkPort);
    });
    return () => {
      dispose.dispose();
    };
  }, [node]);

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
