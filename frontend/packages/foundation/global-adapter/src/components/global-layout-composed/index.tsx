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

/* eslint-disable @newcoze-arch/max-line-per-function -- primary navigation menu list */
import { useNavigate, useParams } from 'react-router-dom';
import { type FC, type PropsWithChildren, useEffect } from 'react';

import { useSpaceStore } from '@newcoze-foundation/space-store';
import { GlobalLayout, type LayoutMenuItem } from '@newcoze-foundation/layout';
import { useCommonConfigStore } from '@newcoze-foundation/global-store';
import { RequireAuthContainer } from '@newcoze-foundation/account-ui-adapter';
import { useIsSettled, useUserInfo } from '@newcoze-arch/foundation-sdk';
import { useRouteConfig } from '@newcoze-arch/bot-hooks';
import {
  IconCozChat,
  IconCozDatabase,
  IconCozDocument,
  IconCozFolder,
  IconCozFolderFill,
  IconCozKnowledge,
  IconCozKnowledgeFill,
  IconCozPlugin,
  IconCozPluginFill,
  IconCozSetting,
  IconCozWorkflow,
} from '@coze-arch/coze-design/icons';
import { Toast } from '@coze-arch/coze-design';

import { useHasSider } from './hooks/use-has-sider';
import { AccountDropdown } from '../account-dropdown';

export const GlobalLayoutComposed: FC<PropsWithChildren> = ({ children }) => {
  const config = useRouteConfig();
  const hasSider = useHasSider();
  const { space_id } = useParams();
  const navigate = useNavigate();
  const isSettled = useIsSettled();
  const userInfo = useUserInfo() as { is_admin?: boolean } | null;
  const docsUrl = useCommonConfigStore(state => state.commonConfigs.docsUrl);
  const currentSpaceId = useSpaceStore(state => state.space?.id);
  const firstSpaceId = useSpaceStore(state => state.spaceList[0]?.id);
  const spaceListInited = useSpaceStore(state => state.inited);
  const fetchSpaces = useSpaceStore(state => state.fetchSpaces);
  const activeSpaceId = space_id || currentSpaceId || firstSpaceId;

  // The space store is normally hydrated by the space workspace layout. Admin
  // pages live outside that layout, so fetch it here too; otherwise primary
  // menu links degrade to /no-space and bounce back to /admin.
  useEffect(() => {
    if (isSettled && !spaceListInited) {
      fetchSpaces(true).catch(() => undefined);
    }
  }, [isSettled, spaceListInited, fetchSpaces]);

  const spaceTarget = (sub: string) =>
    activeSpaceId ? `/space/${activeSpaceId}/${sub}` : '/no-space';

  // The resource entries of the primary navigation only match inside the
  // space they point at. Without the space prefix the admin console would
  // light them up as well, e.g. `/admin/knowledge` would highlight 知识库.
  const spaceMatch = (sub: string) =>
    activeSpaceId ? `/space/${activeSpaceId}/${sub}` : '/space/__none__';

  // System admins are not auto-joined to any space. When they have no active
  // space, menu clicks must not silently loop through /no-space -> /admin.
  const handleNoSpaceNav = () => {
    if (userInfo?.is_admin) {
      Toast.warning(
        '当前账号未加入任何工作空间。请在管理后台「工作空间」中将自己添加为成员。',
      );
      navigate('/admin/spaces');
      return true;
    }
    return false;
  };
  const noSpaceNavProps = activeSpaceId ? {} : { onClick: handleNoSpaceNav };

  // Primary navigation follows the product's core resource order:
  // 对话流 → 工作流 → 知识库 → MCP → 数据库.
  const menus: LayoutMenuItem[] = [
    {
      title: '对话流',
      icon: <IconCozChat />,
      activeIcon: <IconCozChat className="text-[#2B5CFF]" />,
      path: spaceTarget('chatflows'),
      activeMatch: spaceMatch('chatflows'),
      dataTestId: 'layout_chatflows-button',
      ...noSpaceNavProps,
    },
    {
      title: '工作流',
      icon: <IconCozWorkflow />,
      activeIcon: <IconCozWorkflow className="text-[#2B5CFF]" />,
      path: spaceTarget('workflows'),
      activeMatch: spaceMatch('workflows'),
      dataTestId: 'layout_workflows-button',
      ...noSpaceNavProps,
    },
    {
      title: '知识库',
      icon: <IconCozKnowledge />,
      activeIcon: <IconCozKnowledgeFill className="text-[#2B5CFF]" />,
      path: spaceTarget('knowledge'),
      activeMatch: spaceMatch('knowledge'),
      dataTestId: 'layout_knowledge-button',
      ...noSpaceNavProps,
    },
    {
      title: 'MCP',
      icon: <IconCozPlugin />,
      activeIcon: <IconCozPluginFill className="text-[#2B5CFF]" />,
      path: spaceTarget('mcp'),
      activeMatch: spaceMatch('mcp'),
      dataTestId: 'layout_mcp-button',
      ...noSpaceNavProps,
    },
    {
      title: 'Skills',
      icon: <IconCozDocument />,
      activeIcon: <IconCozDocument className="text-[#2B5CFF]" />,
      path: spaceTarget('skills'),
      activeMatch: spaceMatch('skills'),
      dataTestId: 'layout_skills-button',
      ...noSpaceNavProps,
    },
    {
      title: '文件库',
      icon: <IconCozFolder />,
      activeIcon: <IconCozFolderFill className="text-[#2B5CFF]" />,
      path: spaceTarget('files'),
      activeMatch: spaceMatch('files'),
      dataTestId: 'layout_files-button',
      ...noSpaceNavProps,
    },
    {
      title: '数据库',
      icon: <IconCozDatabase />,
      activeIcon: <IconCozDatabase className="text-[#2B5CFF]" />,
      path: spaceTarget('databases'),
      activeMatch: spaceMatch('databases'),
      dataTestId: 'layout_databases-button',
      ...noSpaceNavProps,
    },
  ];

  // 文档 and 管理后台 sit right below the resource entries in the primary
  // navigation so the whole product surface is reachable from a single column.
  if (docsUrl) {
    menus.push({
      title: '文档',
      icon: <IconCozDocument />,
      activeIcon: <IconCozDocument className="text-[#2B5CFF]" />,
      path: docsUrl,
      dividerBefore: true,
      onClick: () => {
        window.open(docsUrl, '_blank', 'noopener,noreferrer');
      },
      dataTestId: 'layout_document-button',
    });
  }
  if (userInfo?.is_admin) {
    menus.push({
      title: '管理',
      icon: <IconCozSetting />,
      activeIcon: <IconCozSetting className="text-[#2B5CFF]" />,
      path: '/admin',
      activeMatch: '/admin',
      dataTestId: 'layout_admin-button',
    });
  }

  // Clicking the logo in the top-left corner always returns to the default
  // page, which is the first entry of the primary navigation (对话流).
  const handleClickLogo = () => {
    if (!activeSpaceId) {
      handleNoSpaceNav();
      return;
    }
    navigate(menus[0].path);
  };

  return (
    <RequireAuthContainer
      needLogin={!!config.requireAuth}
      loginOptional={!!config.requireAuthOptional}
    >
      <GlobalLayout
        hasSider={hasSider}
        banner={null}
        actions={[]}
        menus={menus}
        onClickLogo={handleClickLogo}
        footer={<AccountDropdown />}
      >
        {children}
      </GlobalLayout>
    </RequireAuthContainer>
  );
};
