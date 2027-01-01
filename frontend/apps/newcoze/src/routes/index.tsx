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
  MCPPage,
  SkillsPage,
  FilesPage,
  DatabasesPage,
  Redirect,
  spaceSubMenu,
  adminSubMenu,
  WorkflowPage,
  MCPDetailPage,
  SkillDetailPage,
  FileBoxDetailPage,
  KnowledgeDetail,
  KnowledgeUpload,
  DatabaseDetail,
  AdminLayout,
  AdminUsersPage,
  AdminSpacesPage,
  AdminApiKeysPage,
  AdminMcpServerPage,
  AdminModelsPage,
  AdminKnowledgePage,
  AdminStoragePage,
  AdminSandboxPage,
  AdminSystemPage,
  AdminSecurityPage,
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
            { index: true, element: <Navigate to="spaces" replace /> },
            { path: 'spaces', Component: AdminSpacesPage },
            { path: 'users', Component: AdminUsersPage },
            { path: 'api-keys', Component: AdminApiKeysPage },
            { path: 'mcp-server', Component: AdminMcpServerPage },
            { path: 'models', Component: AdminModelsPage },
            { path: 'knowledge', Component: AdminKnowledgePage },
            { path: 'storage', Component: AdminStoragePage },
            { path: 'sandbox', Component: AdminSandboxPage },
            { path: 'system', Component: AdminSystemPage },
            { path: 'security', Component: AdminSecurityPage },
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
                  element: <Navigate to="chatflows" replace />,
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
                      element: <KnowledgeDetail />,
                      // The detail page takes over the whole window, exactly
                      // like the workflow editor does.
                      loader: () => ({
                        hasSider: false,
                      }),
                    },
                    {
                      path: ':dataset_id/upload',
                      element: <KnowledgeUpload />,
                      loader: () => ({
                        hasSider: false,
                      }),
                    },
                  ],
                  loader: () => ({
                    pageModeByQuery: true,
                    subMenuKey: SpaceSubModuleEnum.KNOWLEDGE,
                  }),
                },
                {
                  path: 'mcp',
                  Component: MCPPage,
                  loader: () => ({
                    subMenuKey: SpaceSubModuleEnum.MCP,
                  }),
                },
                {
                  path: 'mcp/:server_id',
                  element: <MCPDetailPage />,
                  loader: () => ({
                    subMenuKey: SpaceSubModuleEnum.MCP,
                    hasSider: false,
                  }),
                },
                {
                  path: 'skills',
                  Component: SkillsPage,
                  loader: () => ({
                    subMenuKey: SpaceSubModuleEnum.SKILLS,
                  }),
                },
                {
                  path: 'skills/:skill_id',
                  element: <SkillDetailPage />,
                  loader: () => ({
                    subMenuKey: SpaceSubModuleEnum.SKILLS,
                    hasSider: false,
                  }),
                },
                {
                  path: 'files',
                  Component: FilesPage,
                  loader: () => ({
                    subMenuKey: SpaceSubModuleEnum.FILES,
                  }),
                },
                {
                  path: 'files/:box_id',
                  element: <FileBoxDetailPage />,
                  loader: () => ({
                    subMenuKey: SpaceSubModuleEnum.FILES,
                    hasSider: false,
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
                      path: ':connection_id',
                      element: <DatabaseDetail />,
                      // The detail page takes over the whole window.
                      loader: () => ({
                        hasSider: false,
                      }),
                    },
                  ],
                  loader: () => ({
                    showMobileTips: true,
                    pageModeByQuery: true,
                    subMenuKey: SpaceSubModuleEnum.DATABASES,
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
      ],
    },
  ]);
