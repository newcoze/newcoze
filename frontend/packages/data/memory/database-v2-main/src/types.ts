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

import { tr } from './i18n';

export type DBType = 'postgres' | 'mysql' | 'sqlserver' | 'oracle';

export const DB_TYPE_META: Record<
  DBType,
  { label: string; defaultPort: number; color: string; dbNameLabel: string }
> = {
  postgres: {
    label: 'PostgreSQL',
    defaultPort: 5432,
    color: 'blue',
    get dbNameLabel() {
      return tr('数据库名 (Database)', 'Database Name');
    },
  },
  mysql: {
    label: 'MySQL',
    defaultPort: 3306,
    color: 'cyan',
    get dbNameLabel() {
      return tr('数据库名 (Database)', 'Database Name');
    },
  },
  sqlserver: {
    label: 'SQL Server',
    defaultPort: 1433,
    color: 'indigo',
    get dbNameLabel() {
      return tr('数据库名 (Database)', 'Database Name');
    },
  },
  oracle: {
    label: 'Oracle',
    defaultPort: 1521,
    color: 'orange',
    get dbNameLabel() {
      return tr('服务名 (Service Name)', 'Service Name');
    },
  },
};

export interface ConnOptions {
  ssl_mode?: string;
  default_schema?: string;
  max_open_conns?: number;
  max_rows?: number;
  max_bytes?: number;
}

export interface DatasourceConnection {
  id: string;
  space_id: string;
  name: string;
  description: string;
  icon_uri: string;
  icon_url: string;
  db_type: DBType;
  host: string;
  port: number;
  database_name: string;
  username: string;
  has_password: boolean;
  options: ConnOptions;
  table_count: number;
  creator_id: string;
  created_at: number;
  updated_at: number;
}

export interface DatasourceTable {
  id: string;
  connection_id: string;
  space_id: string;
  schema_name: string;
  table_name: string;
  description: string;
  created_at: number;
  updated_at: number;
}

export interface BrowseTableItem {
  schema_name: string;
  table_name: string;
  table_type: 'TABLE' | 'VIEW' | string;
  comment?: string;
  is_selected: boolean;
  table_id?: string;
}

export interface ColumnInfo {
  name: string;
  raw_type: string;
  normalized_type:
    | 'string'
    | 'integer'
    | 'number'
    | 'boolean'
    | 'time'
    | 'object'
    | 'array';
  nullable: boolean;
  is_primary_key: boolean;
  comment?: string;
}

export interface ReferencingWorkflow {
  workflow_id: string;
  workflow_name: string;
  space_id: string;
  stages: string[];
}

export interface DatasourceRef {
  connectionID: string;
  tableID?: string;
}

export interface DescribeTableResponse {
  table: DatasourceTable;
  connection: DatasourceConnection | null;
  columns: ColumnInfo[];
}
