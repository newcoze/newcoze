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

import { useCallback, useEffect } from 'react';

import { useNewDatabaseQuery } from './use-new-database-query';
import { useDatabaseNodeService } from './use-database-node-service';
import { useCurrentDatasourceRef } from './use-current-database-id';

export function useCurrentDatabaseQuery() {
  const ref = useCurrentDatasourceRef();
  const { data, isLoading, error } = useNewDatabaseQuery(ref);
  const databaseNodeService = useDatabaseNodeService();

  useEffect(() => {
    if (ref?.connectionID) {
      databaseNodeService.load(ref, false);
    }
  }, [ref?.connectionID, ref?.tableID]);

  const refresh = useCallback(
    (forceRefresh = true) => databaseNodeService.load(ref, forceRefresh),
    [databaseNodeService, ref?.connectionID, ref?.tableID],
  );

  return { data, isLoading, error, refresh, datasourceRef: ref };
}
