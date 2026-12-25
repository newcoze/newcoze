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
import { type DatasourceRef } from '@newcoze-workflow/base';
import {
  useCurrentEntity,
  useService,
} from '@flowgram-adapter/free-layout-editor';
import { FlowNodeFormData } from '@flowgram-adapter/free-layout-editor';

import { FloatLayoutService } from '@/services';

export interface OpenDatabaseDetailParams {
  databaseID?: string;
  tableID?: string;
}

export function useOpenDatabaseDetail() {
  const node = useCurrentEntity();
  const floatLayoutService = useService(FloatLayoutService);

  const openDatabaseDetail = useCallback(
    (params?: OpenDatabaseDetailParams) => {
      const formData = node
        ?.getData(FlowNodeFormData)
        ?.formModel?.getFormItemValueByPath('/');
      const ref: DatasourceRef | undefined =
        get(formData, 'datasourceRef') || get(formData, 'inputs.datasourceRef');
      const tableID = params?.tableID || ref?.tableID;
      const databaseID = params?.databaseID || ref?.connectionID;
      if (!tableID && !databaseID) {
        return;
      }
      floatLayoutService.open('database-detail', {
        databaseID,
        tableID,
      });
    },
    [node, floatLayoutService],
  );

  return { openDatabaseDetail };
}
