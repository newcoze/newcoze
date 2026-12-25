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

import { type DatasourceRef } from '@newcoze-workflow/base';
import { I18n } from '@newcoze-arch/i18n';

import { databaseSelectFieldName } from '@/constants/database-field-names';

export const createDatabaseValidator = (requireTable = true) => ({
  [databaseSelectFieldName]: ({ value }: { value?: DatasourceRef }) => {
    if (!value?.connectionID) {
      return I18n.t('workflow_detail_node_error_empty');
    }
    if (requireTable && !value?.tableID) {
      return I18n.t('workflow_detail_node_error_empty');
    }
  },
});
