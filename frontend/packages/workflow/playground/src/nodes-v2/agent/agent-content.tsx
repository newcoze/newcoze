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

import { useWorkflowNode } from '@newcoze-workflow/base';
import { tr } from '@newcoze-arch/i18n';
import { Tag } from '@coze-arch/coze-design';

import {
  InputParameters,
  Model,
  Outputs,
} from '@/components/node-render/node-render-new/fields';

import { type AgentParamDTO } from './types';

export const AgentContent = () => {
  const { data } = useWorkflowNode();
  const agentParam = (data?.inputs?.agentParam ?? {}) as AgentParamDTO;
  const skillCount = agentParam.skills?.length ?? 0;
  const fileBoxCount = agentParam.fileboxes?.length ?? 0;
  const toolCount = agentParam.mcp_tools?.length ?? 0;
  const kbCount = agentParam.knowledge_list?.length ?? 0;
  const maxIter = agentParam.control?.max_iterations ?? 10;

  return (
    <div className="flex flex-col gap-[6px]">
      <Model />
      <InputParameters />
      <div className="flex flex-wrap items-center gap-[4px] py-[2px]">
        <Tag size="small" color="purple">
          Skills {skillCount}
        </Tag>
        {fileBoxCount > 0 ? (
          <Tag size="small" color="green">
            {tr(`文件库 ${fileBoxCount}`, `Files ${fileBoxCount}`)}
          </Tag>
        ) : null}
        <Tag size="small" color="blue">
          MCP {toolCount}
        </Tag>
        <Tag size="small" color="cyan">
          {tr(`知识库 ${kbCount}`, `KB ${kbCount}`)}
        </Tag>
        <Tag size="small" color="grey">
          {tr(`≤${maxIter} 轮`, `≤${maxIter} turns`)}
        </Tag>
      </div>
      <Outputs />
    </div>
  );
};
