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

import { useCallback } from 'react';

import { get } from 'lodash-es';
import { type DatasourceRef, useWorkflowNode } from '@newcoze-workflow/base';

import { useWorkflowDetailModalStore } from './use-workflow-detail-modal-store';

export interface OpenDatabaseDetailParams {
  databaseID?: string;
  tableID?: string;
}

export function useOpenDatabaseDetail() {
  const { open } = useWorkflowDetailModalStore();
  const { data } = useWorkflowNode();

  const openDatabaseDetail = useCallback(
    (params?: OpenDatabaseDetailParams) => {
      const ref: DatasourceRef | undefined =
        get(data, 'datasourceRef') || get(data, 'inputs.datasourceRef');
      const tableID = params?.tableID || ref?.tableID;
      const databaseID = params?.databaseID || ref?.connectionID;
      if (!tableID && !databaseID) {
        return;
      }
      open({ databaseID, tableID });
    },
    [data, open],
  );

  return { openDatabaseDetail };
}
