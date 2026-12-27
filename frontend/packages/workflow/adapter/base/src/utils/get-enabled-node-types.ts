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

import { StandardNodeType } from '@newcoze-workflow/base';

/**
 * Conversation / message nodes only make sense on a chatflow canvas.
 * On a plain workflow canvas none of them should be offered.
 */
const WORKFLOW_HIDDEN_NODE_TYPES = new Set<StandardNodeType>([
  StandardNodeType.CreateConversation,
  StandardNodeType.UpdateConversation,
  StandardNodeType.DeleteConversation,
  StandardNodeType.QueryConversationList,
  StandardNodeType.QueryConversationHistory,
  StandardNodeType.ClearContext,
  StandardNodeType.QueryMessageList,
  StandardNodeType.CreateMessage,
  StandardNodeType.UpdateMessage,
  StandardNodeType.DeleteMessage,
]);

/**
 * On a chatflow canvas conversations are created automatically by the runtime,
 * so manual conversation-management nodes are intentionally hidden.
 */
const CHATFLOW_HIDDEN_NODE_TYPES = new Set<StandardNodeType>([
  StandardNodeType.CreateConversation,
  StandardNodeType.UpdateConversation,
  StandardNodeType.DeleteConversation,
  StandardNodeType.QueryConversationList,
]);

// All nodes are available by default and can be customized.
export const getEnabledNodeTypes = (_params: {
  loopSelected: boolean;
  isProject: boolean;
  isSupportImageflowNodes: boolean;
  isSceneFlow: boolean;
  isBindDouyin: boolean;
  isChatflow?: boolean;
}) => {
  const { loopSelected, isChatflow = false } = _params;
  const nodesMap = {
    [StandardNodeType.LLM]: true,
    [StandardNodeType.Agent]: true,
    [StandardNodeType.Api]: true,
    [StandardNodeType.Code]: true,
    [StandardNodeType.Dataset]: true,
    [StandardNodeType.If]: true,
    [StandardNodeType.SubWorkflow]: true,
    [StandardNodeType.Database]: true,
    [StandardNodeType.Output]: true,
    [StandardNodeType.Text]: true,
    [StandardNodeType.Question]: true,
    [StandardNodeType.Break]: loopSelected,
    [StandardNodeType.SetVariable]: loopSelected,
    [StandardNodeType.Continue]: loopSelected,
    [StandardNodeType.Loop]: true,
    [StandardNodeType.Intent]: true,
    // 知识库写入节点已整体移除：知识库不应在画布中被动态写入。
    [StandardNodeType.Batch]: true,
    [StandardNodeType.Input]: true,
    [StandardNodeType.Comment]: true,
    [StandardNodeType.VariableMerge]: true,
    [StandardNodeType.QueryMessageList]: true,
    [StandardNodeType.ClearContext]: true,
    [StandardNodeType.CreateConversation]: true,
    [StandardNodeType.VariableAssign]: true,
    [StandardNodeType.Http]: true,
    [StandardNodeType.DatabaseUpdate]: true,
    [StandardNodeType.DatabaseQuery]: true,
    [StandardNodeType.DatabaseDelete]: true,
    [StandardNodeType.DatabaseCreate]: true,
    // [StandardNodeType.JsonParser]: true,
    [StandardNodeType.JsonStringify]: true,
    [StandardNodeType.UpdateConversation]: true,
    [StandardNodeType.DeleteConversation]: true,
    [StandardNodeType.QueryConversationList]: true,
    [StandardNodeType.QueryConversationHistory]: true,
    [StandardNodeType.CreateMessage]: true,
    [StandardNodeType.UpdateMessage]: true,
    [StandardNodeType.DeleteMessage]: true,
  };
  const hidden = isChatflow
    ? CHATFLOW_HIDDEN_NODE_TYPES
    : WORKFLOW_HIDDEN_NODE_TYPES;
  const enabledNodeTypes: StandardNodeType[] = Object.keys(nodesMap)
    .filter(key => nodesMap[key] && !hidden.has(key as StandardNodeType))
    .map(key => key as StandardNodeType);

  return enabledNodeTypes;
};
