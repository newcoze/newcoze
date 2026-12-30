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

import { I18n } from '@newcoze-arch/i18n';
import { tr } from '@newcoze-arch/i18n';

import { useCurrentDatabaseQuery, useCurrentDatasourceRef } from '@/hooks';
import { useOpenDatabaseDetail } from '@/components/database-detail-modal';

import { Field, OverflowTagList } from '../../fields';

export function Database() {
  const ref = useCurrentDatasourceRef();
  const { data: database } = useCurrentDatabaseQuery();
  const { openDatabaseDetail } = useOpenDatabaseDetail();

  const label = database
    ? database.tableName
      ? `${database.connectionName} · ${database.schemaName ? `${database.schemaName}.` : ''}${database.tableName}`
      : database.connectionName
    : ref?.connectionID
      ? ref.tableID
        ? tr(
            `#${ref.connectionID} · 表 #${ref.tableID}`,
            `#${ref.connectionID} · Table #${ref.tableID}`,
          )
        : tr(`连接 #${ref.connectionID}`, `Connection #${ref.connectionID}`)
      : '';

  const list = label
    ? [
        {
          icon: database?.iconUrl ? (
            <img
              src={database.iconUrl}
              className="w-[16px] h-[16px] rounded-mini"
            />
          ) : undefined,
          label,
        },
      ]
    : [];

  return (
    <Field
      label={I18n.t(
        'workflow_database_node_database_table_title',
        {},
        '数据库',
      )}
      isEmpty={list.length === 0}
    >
      <div
        className="inline-flex cursor-pointer"
        onClick={() =>
          ref?.tableID
            ? openDatabaseDetail({
                databaseID: ref.connectionID,
                tableID: ref.tableID,
              })
            : undefined
        }
      >
        <OverflowTagList value={list} />
      </div>
    </Field>
  );
}
