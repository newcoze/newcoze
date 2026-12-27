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

import {
  DEFAULT_NODE_META_PATH,
  type WorkflowNodeRegistry,
} from '@newcoze-workflow/nodes';
import { StandardNodeType } from '@newcoze-workflow/base';

import { type NodeTestMeta } from '@/test-run-kit';

import { test } from './node-test';
import { AGENT_FORM_META } from './agent-form-meta';

export const AGENT_NODE_REGISTRY: WorkflowNodeRegistry<NodeTestMeta> = {
  type: StandardNodeType.Agent,
  meta: {
    nodeDTOType: StandardNodeType.Agent,
    style: {
      width: 360,
    },
    size: { width: 360, height: 150 },
    test,
    nodeMetaPath: DEFAULT_NODE_META_PATH,
    inputParametersPath: '/$$input_decorator$$/inputParameters',
    getLLMModelIdsByNodeJSON: nodeJSON =>
      nodeJSON?.data?.inputs?.llmParam?.find(
        (p: { name?: string }) => p.name === 'modelType',
      )?.input?.value?.content,
  },
  formMeta: AGENT_FORM_META,
};
