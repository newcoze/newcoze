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

export { WorkspaceSubMenu } from './components/workspace-sub-menu';
export { SpaceSwitcher } from './components/space-switcher';
export { SpaceSubModuleEnum, RESOURCE_KIND_TITLES } from './const';
export {
  DEFAULT_SPACE_SUB_MENU,
  DEFAULT_SPACE_SUB_MENU_TITLE,
  buildDefaultSpacePath,
} from '@newcoze-foundation/space-ui-base';
export { SpaceLayout } from './components/space-layout';
export { useInitSpace } from './hooks/use-init-space';
export {
  assignGroup,
  createGroup,
  deleteGroup,
  fetchGroups,
  renameGroup,
  useResourceGroups,
  KIND_RES_TYPE,
  MAX_GROUPS_PER_SCOPE,
  type GroupableKind,
  type IResourceGroup,
} from './components/resource-group/hooks';
export {
  ConfirmModal,
  GroupNameModal,
  GroupPickerModal,
  MAX_GROUP_NAME_LENGTH,
} from './components/resource-group/modals';
