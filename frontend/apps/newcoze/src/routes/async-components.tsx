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

import { lazy } from 'react';

// login page
export const LoginPage = lazy(() =>
  import('@newcoze-foundation/account-ui-adapter').then(res => ({
    default: res.LoginPage,
  })),
);

// documentation page
export const Redirect = lazy(() => import('../pages/redirect'));

// no-space empty state page
export const NoSpacePage = lazy(() => import('../pages/no-space'));

// Workspace Sidebar Component
export const spaceSubMenu = lazy(() =>
  import('@newcoze-foundation/space-ui-adapter').then(exps => ({
    default: exps.WorkspaceSubMenu,
  })),
);

// Workspace Layout Component
export const SpaceLayout = lazy(() =>
  import('@newcoze-foundation/space-ui-adapter').then(exps => ({
    default: exps.SpaceLayout,
  })),
);

// A specific workspace layout component
export const SpaceIdLayout = lazy(() =>
  import('@newcoze-foundation/space-ui-base').then(exps => ({
    default: exps.SpaceIdLayout,
  })),
);

// Dedicated resource list pages (direct PG + space-shared stars)
export const WorkflowsPage = lazy(() =>
  import('../pages/resources').then(m => ({ default: m.WorkflowsPage })),
);
export const ChatflowsPage = lazy(() =>
  import('../pages/resources').then(m => ({ default: m.ChatflowsPage })),
);
export const KnowledgePage = lazy(() =>
  import('../pages/resources').then(m => ({ default: m.KnowledgePage })),
);
export const PluginsPage = lazy(() =>
  import('../pages/resources').then(m => ({ default: m.PluginsPage })),
);
export const PromptsPage = lazy(() =>
  import('../pages/resources').then(m => ({ default: m.PromptsPage })),
);
export const DatabasesPage = lazy(() =>
  import('../pages/resources').then(m => ({ default: m.DatabasesPage })),
);

// Knowledge Base Preview Page
export const KnowledgePreview = lazy(() =>
  import('@newcoze/workspace-base/knowledge-preview').then(exps => ({
    default: exps.KnowledgePreviewPage,
  })),
);

// Knowledge base upload page
export const KnowledgeUpload = lazy(() =>
  import('@newcoze/workspace-base/knowledge-upload').then(exps => ({
    default: exps.KnowledgeUploadPage,
  })),
);

// database resource page
export const DatabaseDetail = lazy(() =>
  import('@newcoze/workspace-base').then(exps => ({
    default: exps.DatabaseDetailPage,
  })),
);

// workflow page
export const WorkflowPage = lazy(() =>
  import('@newcoze-workflow/playground-adapter').then(res => ({
    default: res.WorkflowPage,
  })),
);

// search page
export const SearchPage = lazy(() =>
  import('@newcoze-community/explore').then(exps => ({
    default: exps.SearchPage,
  })),
);

// plugin resource page layout component
export const PluginLayout = lazy(() => import('../pages/plugin/layout'));

// plugin resource page
export const PluginPage = lazy(() => import('../pages/plugin/page'));

// plugin tool page
export const PluginToolPage = lazy(() => import('../pages/plugin/tool/page'));

// Explore the experience page secondary navigation component
export const exploreSubMenu = lazy(() =>
  import('@newcoze-community/explore').then(exps => ({
    default: exps.ExploreSubMenu,
  })),
);

// template page
export const ExploreTemplatePage = lazy(() =>
  import('@newcoze-community/explore').then(exps => ({
    default: exps.TemplatePage,
  })),
);

// plugin store page
export const ExplorePluginPage = lazy(() =>
  import('@newcoze-community/explore').then(exps => ({
    default: exps.PluginPage,
  })),
);

// OAuth consent confirm page
export const OAuthConsentConfirmPage = lazy(() =>
  import('@newcoze/open-auth').then(exps => ({
    default: exps.ConsentConfirmPage,
  })),
);

// React Admin Panel
export const adminSubMenu = lazy(() =>
  import('../pages/admin').then(m => ({ default: m.AdminSubMenu })),
);
export const AdminLayout = lazy(() =>
  import('../pages/admin').then(m => ({ default: m.AdminLayout })),
);
export const AdminUsersPage = lazy(() =>
  import('../pages/admin').then(m => ({ default: m.AdminUsersPage })),
);
export const AdminSpacesPage = lazy(() =>
  import('../pages/admin').then(m => ({ default: m.AdminSpacesPage })),
);
export const AdminApiKeysPage = lazy(() =>
  import('../pages/admin').then(m => ({ default: m.AdminApiKeysPage })),
);
export const AdminModelsPage = lazy(() =>
  import('../pages/admin').then(m => ({ default: m.AdminModelsPage })),
);
export const AdminKnowledgePage = lazy(() =>
  import('../pages/admin').then(m => ({ default: m.AdminKnowledgePage })),
);
export const AdminStoragePage = lazy(() =>
  import('../pages/admin').then(m => ({ default: m.AdminStoragePage })),
);
export const AdminSandboxPage = lazy(() =>
  import('../pages/admin').then(m => ({ default: m.AdminSandboxPage })),
);
export const AdminPluginsConfigPage = lazy(() =>
  import('../pages/admin').then(m => ({ default: m.AdminPluginsConfigPage })),
);
export const AdminSystemPage = lazy(() =>
  import('../pages/admin').then(m => ({ default: m.AdminSystemPage })),
);
