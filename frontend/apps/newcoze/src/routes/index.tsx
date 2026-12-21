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

import { createBrowserRouter, Navigate } from 'react-router-dom';

import { SpaceSubModuleEnum } from '@newcoze-foundation/space-ui-adapter';
import { GlobalError } from '@newcoze-foundation/layout';
import { BaseEnum } from '@newcoze-arch/web-context';

import { Layout } from '../layout';
import {
  LoginPage,
  NoSpacePage,
  SpaceLayout,
  SpaceIdLayout,
  WorkflowsPage,
  ChatflowsPage,
  KnowledgePage,
  PluginsPage,
  PromptsPage,
  DatabasesPage,
  Redirect,
  spaceSubMenu,
  exploreSubMenu,
  adminSubMenu,
  WorkflowPage,
  SearchPage,
  PluginLayout,
  PluginToolPage,
  PluginPage,
  KnowledgePreview,
  KnowledgeUpload,
  DatabaseDetail,
  ExplorePluginPage,
  ExploreTemplatePage,
  OAuthConsentConfirmPage,
  AdminLayout,
  AdminUsersPage,
  AdminSpacesPage,
  AdminApiKeysPage,
  AdminModelsPage,
  AdminKnowledgePage,
  AdminStoragePage,
  AdminSandboxPage,
  AdminPluginsConfigPage,
  AdminSystemPage,
} from './async-components';

export const router: ReturnType<typeof createBrowserRouter> =
  createBrowserRouter([
    // Document routing
    {
      path: '/open/docs/*',
      Component: Redirect,
      loader: () => ({
        hasSider: false,
        requireAuth: false,
      }),
    },
    {
      path: '/docs/*',
      Component: Redirect,
      loader: () => ({
        hasSider: false,
        requireAuth: false,
      }),
    },
    {
      path: '/information/auth/success',
      Component: Redirect,
      loader: () => ({
        hasSider: false,
        requireAuth: false,
      }),
    },
    // main application route
    {
      path: '/',
      Component: Layout,
      errorElement: <GlobalError />,
      children: [
        {
          index: true,
          element: <Navigate to="/space" replace />,
        },
        // login page routing (self-registration removed)
        {
          path: 'sign',
          Component: LoginPage,
          errorElement: <GlobalError />,
          loader: () => ({
            hasSider: false,
            requireAuth: false,
          }),
        },
        // empty state when user belongs to zero spaces
        {
          path: 'no-space',
          Component: NoSpacePage,
          errorElement: <GlobalError />,
          loader: () => ({
            hasSider: true,
            requireAuth: true,
          }),
        },
        // OAuth consent confirm page
        {
          path: 'oauth/confirm',
          Component: OAuthConsentConfirmPage,
          errorElement: <GlobalError />,
          loader: () => ({
            hasSider: false,
            requireAuth: false,
          }),
        },
        // React Admin Panel (admin-only guard inside AdminLayout)
        {
          path: 'admin',
          Component: AdminLayout,
          loader: () => ({
            hasSider: true,
            requireAuth: true,
            subMenu: adminSubMenu,
          }),
          children: [
            { index: true, element: <Navigate to="users" replace /> },
            { path: 'users', Component: AdminUsersPage },
            { path: 'spaces', Component: AdminSpacesPage },
            { path: 'api-keys', Component: AdminApiKeysPage },
            { path: 'models', Component: AdminModelsPage },
            { path: 'knowledge', Component: AdminKnowledgePage },
            { path: 'storage', Component: AdminStoragePage },
            { path: 'sandbox', Component: AdminSandboxPage },
            { path: 'plugins', Component: AdminPluginsConfigPage },
            { path: 'system', Component: AdminSystemPage },
          ],
        },
        // Workspace Routing (strictly separated resource lists)
        {
          path: 'space',
          Component: SpaceLayout,
          loader: () => ({
            hasSider: true,
            requireAuth: true,
            subMenu: spaceSubMenu,
            menuKey: BaseEnum.Space,
          }),
          children: [
            {
              path: ':space_id',
              Component: SpaceIdLayout,
              children: [
                {
                  index: true,
                  element: <Navigate to="workflows" replace />,
                },
                {
                  path: 'workflows',
                  Component: WorkflowsPage,
                  loader: () => ({
                    subMenuKey: SpaceSubModuleEnum.WORKFLOWS,
                  }),
                },
                {
                  path: 'chatflows',
                  Component: ChatflowsPage,
                  loader: () => ({
                    subMenuKey: SpaceSubModuleEnum.CHATFLOWS,
                  }),
                },
                {
                  path: 'knowledge',
                  children: [
                    {
                      index: true,
                      Component: KnowledgePage,
                      loader: () => ({
                        subMenuKey: SpaceSubModuleEnum.KNOWLEDGE,
                      }),
                    },
                    {
                      path: ':dataset_id',
                      element: <KnowledgePreview />,
                    },
                    {
                      path: ':dataset_id/upload',
                      element: <KnowledgeUpload />,
                    },
                  ],
                  loader: () => ({
                    pageModeByQuery: true,
                    subMenuKey: SpaceSubModuleEnum.KNOWLEDGE,
                  }),
                },
                {
                  path: 'plugins',
                  Component: PluginsPage,
                  loader: () => ({
                    subMenuKey: SpaceSubModuleEnum.PLUGINS,
                  }),
                },
                {
                  path: 'prompts',
                  Component: PromptsPage,
                  loader: () => ({
                    subMenuKey: SpaceSubModuleEnum.PROMPTS,
                  }),
                },
                {
                  path: 'databases',
                  Component: DatabasesPage,
                  loader: () => ({
                    subMenuKey: SpaceSubModuleEnum.DATABASES,
                  }),
                },
                // database detail route
                {
                  path: 'database',
                  children: [
                    {
                      path: ':table_id',
                      element: <DatabaseDetail />,
                    },
                  ],
                  loader: () => ({
                    showMobileTips: true,
                    pageModeByQuery: true,
                    subMenuKey: SpaceSubModuleEnum.DATABASES,
                  }),
                },
                // plugin detail route
                {
                  path: 'plugin/:plugin_id',
                  Component: PluginLayout,
                  children: [
                    {
                      index: true,
                      Component: PluginPage,
                    },
                    {
                      path: 'tool/:tool_id',
                      children: [
                        {
                          index: true,
                          Component: PluginToolPage,
                        },
                      ],
                    },
                  ],
                  loader: () => ({
                    subMenuKey: SpaceSubModuleEnum.PLUGINS,
                  }),
                },
              ],
            },
          ],
        },
        // workflow routing
        {
          path: 'work_flow',
          Component: WorkflowPage,
          loader: () => ({
            hasSider: false,
            requireAuth: true,
          }),
        },
        // search
        {
          path: 'search/:word',
          Component: SearchPage,
          loader: () => ({
            hasSider: true,
            requireAuth: true,
          }),
        },
        // explore (Plugins & Workflow/Chatflow templates only)
        {
          path: 'explore',
          Component: null,
          loader: () => ({
            hasSider: true,
            requireAuth: true,
            subMenu: exploreSubMenu,
            menuKey: BaseEnum.Explore,
          }),
          children: [
            {
              index: true,
              element: <Navigate to="plugin" replace />,
            },
            {
              path: 'plugin',
              element: <ExplorePluginPage />,
              loader: () => ({
                type: 'plugin',
              }),
            },
            {
              path: 'template',
              element: <ExploreTemplatePage />,
              loader: () => ({
                type: 'template',
              }),
            },
          ],
        },
      ],
    },
  ]);
