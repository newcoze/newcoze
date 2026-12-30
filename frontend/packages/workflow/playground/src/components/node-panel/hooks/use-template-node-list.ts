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

import {
  type WorkflowNodeEntity,
  type WorkflowNodeMeta,
  useService,
} from '@flowgram-adapter/free-layout-editor';
import {
  getEnabledNodeTypes,
  useSupportImageflowNodesQuery,
} from '@newcoze-workflow/base-adapter';
import { StandardNodeType } from '@newcoze-workflow/base';
import { I18n } from '@newcoze-arch/i18n';
import {
  CHATFLOW_NODE_ICON_URI,
  MCP_PLUG_ICON_URI,
} from '@newcoze-arch/bot-icons';

import { WorkflowPlaygroundContext } from '@/workflow-playground-context';
import { type NodeCategory, type NodeTemplate } from '@/typing';
import { useGetWorkflowMode, useGlobalState } from '@/hooks';

const getLoopSelected = (containerNode?: WorkflowNodeEntity) => {
  if (!containerNode) {
    return false;
  }
  const containerSubCanvas = containerNode
    .getNodeMeta<WorkflowNodeMeta>()
    .subCanvas?.(containerNode);
  if (
    containerSubCanvas?.isCanvas &&
    containerSubCanvas.parentNode.flowNodeType === StandardNodeType.Loop
  ) {
    return true;
  }
  return false;
};

export const useTemplateNodeList = (
  containerNode?: WorkflowNodeEntity,
): NodeCategory[] => {
  const loopSelected = getLoopSelected(containerNode);

  const context = useService<WorkflowPlaygroundContext>(
    WorkflowPlaygroundContext,
  );

  const { isSceneFlow, isChatflow } = useGetWorkflowMode();
  const { projectId, isBindDouyin } = useGlobalState();
  const { isSupportImageflowNodes } = useSupportImageflowNodesQuery();

  const nodeCategoryList = context
    .getTemplateCategoryList(
      getEnabledNodeTypes({
        loopSelected,
        isSceneFlow,
        isChatflow,
        isProject: Boolean(projectId),
        isSupportImageflowNodes,
        isBindDouyin: Boolean(isBindDouyin),
      }),
      isSupportImageflowNodes,
    )
    .map(category => ({
      ...category,
      nodeList: category.nodeList.map(item => {
        const isMcpTemplate =
          item.type === StandardNodeType.Api &&
          (item.icon_url?.includes('icon-plugin.jpg') ||
            item.name === 'MCP 工具' ||
            item.name === 'MCP Tool');
        return isMcpTemplate ? { ...item, icon_url: MCP_PLUG_ICON_URI } : item;
      }),
    }));

  if (!isChatflow) {
    return nodeCategoryList;
  }

  // On a chatflow canvas we expose an extra "对话流" node card next to the
  // regular "工作流" node so users can embed another chatflow directly.
  const chatflowNodeName = I18n.t('wf_chatflow_76', {}, '对话流');
  return nodeCategoryList.map(category => {
    const subWorkflowIndex = category.nodeList.findIndex(
      item => item.type === StandardNodeType.SubWorkflow,
    );
    if (subWorkflowIndex < 0) {
      return category;
    }
    const source = category.nodeList[subWorkflowIndex] as NodeTemplate;
    const chatflowNodeTemplate: NodeTemplate = {
      ...source,
      name: chatflowNodeName,
      desc: I18n.t(
        'workflow_add_chatflow_node_desc',
        {},
        '嵌入其他已发布的对话流，执行嵌套对话任务',
      ),
      icon_url: CHATFLOW_NODE_ICON_URI,
      chatflowOnly: true,
    };
    const nextNodeList = [...category.nodeList];
    nextNodeList.splice(subWorkflowIndex + 1, 0, chatflowNodeTemplate);
    return {
      ...category,
      nodeList: nextNodeList,
    };
  });
};
