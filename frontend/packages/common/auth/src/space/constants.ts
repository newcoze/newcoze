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

/**
 * Spatially dependent permission spot enumeration
 */
export enum ESpacePermisson {
  /** Create, edit, delete, publish or enable/disable resources in the space */
  EditResource,
  /** Star or unstar resources in the space */
  StarResource,
  /** Duplicate templates from Explore into the space */
  DuplicateTemplate,
  // Legacy keys kept temporarily so existing imports typecheck; always false for non-admins.
  UpdateSpace,
  DeleteSpace,
  AddBotSpaceMember,
  RemoveSpaceMember,
  ExitSpace,
  TransferSpace,
  UpdateSpaceMember,
  API,
}

/** Strict space member roles matching PostgreSQL space_user.role_type CHECK (1, 2). */
export const SPACE_ROLE_EDITOR = 1;
export const SPACE_ROLE_VIEWER = 2;

export { SpaceRoleType } from '@newcoze-arch/idl/developer_api';
