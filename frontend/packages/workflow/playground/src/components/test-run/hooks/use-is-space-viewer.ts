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

import { useSpaceStore } from '@newcoze-arch/bot-studio-store';

import { useGlobalState } from '@/hooks';

/**
 * Returns true if the current user has viewer (read-only, role_type === 2)
 * permission in the active workflow space.
 */
export const useIsSpaceViewer = (): boolean => {
  const { spaceId } = useGlobalState();
  const roleType = useSpaceStore(s => {
    const matched = s.spaceList?.find(
      item => String(item.id) === String(spaceId),
    );
    const matchedRole = (
      matched as unknown as { role_type?: number } | undefined
    )?.role_type;
    if (matchedRole !== undefined) {
      return matchedRole;
    }
    if (s.space && String(s.space.id) === String(spaceId)) {
      return (s.space as unknown as { role_type?: number }).role_type;
    }
    return undefined;
  });
  return Number(roleType) === 2;
};
