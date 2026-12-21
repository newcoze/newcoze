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

import { type SpaceRoleType } from '@newcoze-arch/idl/developer_api';

import {
  ESpacePermisson,
  SPACE_ROLE_EDITOR,
  SPACE_ROLE_VIEWER,
} from './constants';

const permissionMap: Record<number, ESpacePermisson[]> = {
  [SPACE_ROLE_EDITOR]: [
    ESpacePermisson.EditResource,
    ESpacePermisson.StarResource,
    ESpacePermisson.DuplicateTemplate,
  ],
  [SPACE_ROLE_VIEWER]: [],
};

export const calcPermission = (
  key: ESpacePermisson,
  roles: Array<SpaceRoleType | number>,
) => {
  for (const role of roles) {
    if (permissionMap[Number(role)]?.includes(key)) {
      return true;
    }
  }
  return false;
};
