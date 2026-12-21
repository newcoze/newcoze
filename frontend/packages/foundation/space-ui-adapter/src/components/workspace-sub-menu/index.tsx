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
  WorkspaceSubMenu as BaseWorkspaceSubMenu,
  type IWorkspaceMenuGroup,
} from '@newcoze-foundation/space-ui-base';
import { useRouteConfig } from '@newcoze-arch/bot-hooks';
import {
  IconCozChat,
  IconCozDatabase,
  IconCozKnowledge,
  IconCozKnowledgeFill,
  IconCozLightbulb,
  IconCozPlugin,
  IconCozPluginFill,
  IconCozWorkflow,
} from '@coze-arch/coze-design/icons';

import { SpaceSwitcher } from '../space-switcher';
import { SpaceSubModuleEnum } from '@/const';

export const WorkspaceSubMenu = () => {
  const { subMenuKey } = useRouteConfig();

  const groups: IWorkspaceMenuGroup[] = [
    {
      label: '核心功能',
      menus: [
        {
          icon: <IconCozWorkflow />,
          activeIcon: <IconCozWorkflow className="text-[#2B5CFF]" />,
          title: () => '工作流',
          path: SpaceSubModuleEnum.WORKFLOWS,
          dataTestId: 'navigation_workspace_workflows',
        },
        {
          icon: <IconCozChat />,
          activeIcon: <IconCozChat className="text-[#2B5CFF]" />,
          title: () => '对话流',
          path: SpaceSubModuleEnum.CHATFLOWS,
          dataTestId: 'navigation_workspace_chatflows',
        },
        {
          icon: <IconCozKnowledge />,
          activeIcon: <IconCozKnowledgeFill className="text-[#2B5CFF]" />,
          title: () => '知识库',
          path: SpaceSubModuleEnum.KNOWLEDGE,
          dataTestId: 'navigation_workspace_knowledge',
        },
      ],
    },
    {
      label: '资源管理',
      menus: [
        {
          icon: <IconCozPlugin />,
          activeIcon: <IconCozPluginFill className="text-[#2B5CFF]" />,
          title: () => '插件',
          path: SpaceSubModuleEnum.PLUGINS,
          dataTestId: 'navigation_workspace_plugins',
        },
        {
          icon: <IconCozLightbulb />,
          activeIcon: <IconCozLightbulb className="text-[#2B5CFF]" />,
          title: () => '提示词',
          path: SpaceSubModuleEnum.PROMPTS,
          dataTestId: 'navigation_workspace_prompts',
        },
        {
          icon: <IconCozDatabase />,
          activeIcon: <IconCozDatabase className="text-[#2B5CFF]" />,
          title: () => '数据库',
          path: SpaceSubModuleEnum.DATABASES,
          dataTestId: 'navigation_workspace_databases',
        },
      ],
    },
  ];

  return (
    <BaseWorkspaceSubMenu
      header={<SpaceSwitcher />}
      groups={groups}
      currentSubMenu={subMenuKey}
    />
  );
};
