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

export enum SpaceSubModuleEnum {
  WORKFLOWS = 'workflows',
  CHATFLOWS = 'chatflows',
  KNOWLEDGE = 'knowledge',
  PLUGINS = 'plugins',
  PROMPTS = 'prompts',
  DATABASES = 'databases',
}

/** Human readable title of every resource type. */
export const RESOURCE_KIND_TITLES: Record<string, string> = {
  [SpaceSubModuleEnum.WORKFLOWS]: '工作流',
  [SpaceSubModuleEnum.CHATFLOWS]: '对话流',
  [SpaceSubModuleEnum.KNOWLEDGE]: '知识库',
  [SpaceSubModuleEnum.PLUGINS]: '插件',
  [SpaceSubModuleEnum.PROMPTS]: '提示词',
  [SpaceSubModuleEnum.DATABASES]: '数据库',
};
