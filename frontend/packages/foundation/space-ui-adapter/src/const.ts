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

import { tr } from '@newcoze-arch/i18n';

export enum SpaceSubModuleEnum {
  WORKFLOWS = 'workflows',
  CHATFLOWS = 'chatflows',
  KNOWLEDGE = 'knowledge',
  MCP = 'mcp',
  SKILLS = 'skills',
  FILES = 'files',
  DATABASES = 'databases',
}

/** Human readable title of every resource type. */
export const RESOURCE_KIND_TITLES: Record<string, string> = {
  [SpaceSubModuleEnum.WORKFLOWS]: '工作流',
  [SpaceSubModuleEnum.CHATFLOWS]: '对话流',
  [SpaceSubModuleEnum.KNOWLEDGE]: '知识库',
  [SpaceSubModuleEnum.MCP]: 'MCP',
  [SpaceSubModuleEnum.SKILLS]: 'Skills',
  [SpaceSubModuleEnum.FILES]: '文件库',
  [SpaceSubModuleEnum.DATABASES]: '数据库',
};

export const getResourceKindTitle = (kind: string): string => {
  switch (kind) {
    case SpaceSubModuleEnum.WORKFLOWS:
      return tr('工作流', 'Workflows');
    case SpaceSubModuleEnum.CHATFLOWS:
      return tr('对话流', 'Chatflows');
    case SpaceSubModuleEnum.KNOWLEDGE:
      return tr('知识库', 'Knowledge Bases');
    case SpaceSubModuleEnum.MCP:
      return 'MCP';
    case SpaceSubModuleEnum.SKILLS:
      return 'Skills';
    case SpaceSubModuleEnum.FILES:
      return tr('文件库', 'File Libraries');
    case SpaceSubModuleEnum.DATABASES:
      return tr('数据库', 'Databases');
    default:
      return tr('资源', 'Resources');
  }
};
