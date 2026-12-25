/*
 * Copyright 2026 newcoze Authors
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

import { useShallow } from 'zustand/react/shallow';
import { type DatabaseField } from '@newcoze-workflow/base';

import { datasourceCacheKey } from '@/services/database-node-service-impl';
import { useCurrentDatasourceRef, useDatabaseServiceStore } from '@/hooks';

export function useCurrentDatabaseField(
  fieldName?: string,
): DatabaseField | undefined {
  const ref = useCurrentDatasourceRef();
  const key = datasourceCacheKey(ref);
  const db = useDatabaseServiceStore(
    useShallow(state => (key ? state.getData(key) : undefined)),
  );
  if (!fieldName) {
    return undefined;
  }
  const found = db?.fields?.find(f => f.name === fieldName);
  // Graceful fallback when external DB is offline: retain saved fieldName text.
  return found ?? { name: fieldName };
}
