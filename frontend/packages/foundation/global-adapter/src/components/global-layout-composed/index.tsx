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

import { useNavigate, useParams } from 'react-router-dom';
import { type FC, type PropsWithChildren } from 'react';

import { useSpaceStore } from '@newcoze-foundation/space-store';
import { GlobalLayout, type LayoutButtonItem } from '@newcoze-foundation/layout';
import { useCommonConfigStore } from '@newcoze-foundation/global-store';
import { RequireAuthContainer } from '@newcoze-foundation/account-ui-adapter';
import { useUserInfo } from '@newcoze-arch/foundation-sdk';
import { I18n } from '@newcoze-arch/i18n';
import { useRouteConfig } from '@newcoze-arch/bot-hooks';
import {
  IconCozChat,
  IconCozCompass,
  IconCozCompassFill,
  IconCozDocument,
  IconCozKnowledge,
  IconCozKnowledgeFill,
  IconCozSetting,
  IconCozWorkflow,
} from '@coze-arch/coze-design/icons';

import { AccountDropdown } from '../account-dropdown';
import { useHasSider } from './hooks/use-has-sider';

export const GlobalLayoutComposed: FC<PropsWithChildren> = ({ children }) => {
  const config = useRouteConfig();
  const hasSider = useHasSider();
  const navigate = useNavigate();
  const { space_id } = useParams();
  const userInfo = useUserInfo() as { is_admin?: boolean } | null;
  const docsUrl = useCommonConfigStore(state => state.commonConfigs.docsUrl);
  const currentSpaceId = useSpaceStore(state => state.space?.id);
  const firstSpaceId = useSpaceStore(state => state.spaceList[0]?.id);
  const activeSpaceId = space_id || currentSpaceId || firstSpaceId;

  const spaceTarget = (sub: string) =>
    activeSpaceId ? `/space/${activeSpaceId}/${sub}` : '/no-space';

  // Bottom-left strictly ordered: 文档 -> 管理后台 (admins only) -> 个人中心
  const extras: LayoutButtonItem[] = [];
  if (docsUrl) {
    extras.push({
      icon: <IconCozDocument />,
      tooltip: I18n.t('menu_documents', {}, '文档'),
      onClick: () => {
        window.open(docsUrl, '_blank', 'noopener,noreferrer');
      },
      dataTestId: 'layout_document-button',
    });
  }
  if (userInfo?.is_admin) {
    extras.push({
      icon: <IconCozSetting />,
      tooltip: '管理后台',
      onClick: () => {
        navigate('/admin');
      },
      dataTestId: 'layout_admin-button',
    });
  }

  return (
    <RequireAuthContainer
      needLogin={!!config.requireAuth}
      loginOptional={!!config.requireAuthOptional}
    >
      <GlobalLayout
        hasSider={hasSider}
        banner={null}
        actions={[]}
        menus={[
          {
            title: '工作流',
            icon: <IconCozWorkflow />,
            activeIcon: <IconCozWorkflow className="text-[#2B5CFF]" />,
            path: spaceTarget('workflows'),
            activeMatch: '/workflows',
            dataTestId: 'layout_workflows-button',
          },
          {
            title: '对话流',
            icon: <IconCozChat />,
            activeIcon: <IconCozChat className="text-[#2B5CFF]" />,
            path: spaceTarget('chatflows'),
            activeMatch: '/chatflows',
            dataTestId: 'layout_chatflows-button',
          },
          {
            title: '知识库',
            icon: <IconCozKnowledge />,
            activeIcon: <IconCozKnowledgeFill className="text-[#2B5CFF]" />,
            path: spaceTarget('knowledge'),
            activeMatch: '/knowledge',
            dataTestId: 'layout_knowledge-button',
          },
          {
            title: '探索',
            icon: <IconCozCompass />,
            activeIcon: <IconCozCompassFill className="text-[#2B5CFF]" />,
            path: '/explore',
            dividerBefore: true,
            dataTestId: 'layout_explore-button',
          },
        ]}
        extras={extras}
        footer={<AccountDropdown />}
      >
        {children}
      </GlobalLayout>
    </RequireAuthContainer>
  );
};
