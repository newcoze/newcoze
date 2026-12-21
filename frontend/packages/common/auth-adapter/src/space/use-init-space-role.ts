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

import { useEffect } from 'react';

import { useShallow } from 'zustand/react/shallow';
import { useSpaceStore } from '@newcoze-foundation/space-store';
import { type SpaceRoleType } from '@newcoze-arch/idl/developer_api';
import { SPACE_ROLE_EDITOR, useSpaceAuthStore } from '@newcoze-common/auth';

export function useInitSpaceRole(spaceId: string) {
  const { setIsReady, setRoles, isReady } = useSpaceAuthStore(
    useShallow(store => ({
      setIsReady: store.setIsReady,
      setRoles: store.setRoles,
      isReady: store.isReady[spaceId],
    })),
  );
  const roleType = useSpaceStore(state => {
    const matched = state.spaceList.find(s => s.id === spaceId);
    return (matched as unknown as { role_type?: number })?.role_type;
  });

  useEffect(() => {
    if (!spaceId) {
      return;
    }
    if (roleType === 1 || roleType === 2) {
      setRoles(spaceId, [roleType as unknown as SpaceRoleType]);
      setIsReady(spaceId, true);
    } else {
      // Fail closed until role_type arrives from GetSpaceListV2.
      setRoles(spaceId, []);
      setIsReady(spaceId, roleType !== undefined ? true : false);
    }
  }, [spaceId, roleType]);

  return isReady;
}

export { SPACE_ROLE_EDITOR };
