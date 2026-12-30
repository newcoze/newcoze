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

import type {
  BrowseTableItem,
  ConnOptions,
  DatasourceConnection,
  DatasourceTable,
  DBType,
  DescribeTableResponse,
  ReferencingWorkflow,
} from '../types';
import { tr } from '../i18n';

export const ERR_DATASOURCE_IN_USE = 106000020;

export class DatasourceInUseError extends Error {
  public readonly referencingWorkflows: ReferencingWorkflow[];

  constructor(message: string, referencingWorkflows: ReferencingWorkflow[]) {
    super(message);
    this.name = 'DatasourceInUseError';
    this.referencingWorkflows = referencingWorkflows;
  }
}

async function dsPost<T>(
  path: string,
  body: Record<string, unknown>,
): Promise<T> {
  const res = await fetch(`/api/memory/datasource${path}`, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const text = await res.text();
  let json: Record<string, unknown> = {};
  try {
    json = text ? JSON.parse(text) : {};
  } catch {
    throw new Error(text || `HTTP ${res.status}`);
  }
  const code = typeof json.code === 'number' ? json.code : 0;
  const msg =
    typeof json.msg === 'string'
      ? json.msg
      : typeof json.message === 'string'
        ? json.message
        : `HTTP ${res.status}`;
  const data = json.data as Record<string, unknown> | undefined;

  if (code === ERR_DATASOURCE_IN_USE) {
    const refs = Array.isArray(data?.referencing_workflows)
      ? (data.referencing_workflows as ReferencingWorkflow[])
      : [];
    throw new DatasourceInUseError(
      msg ||
        tr('资源仍被工作流引用', 'Resource is still referenced by workflows'),
      refs,
    );
  }
  if (!res.ok || code !== 0) {
    throw new Error(
      msg || tr(`请求失败 (${res.status})`, `Request failed (${res.status})`),
    );
  }
  return (data !== undefined ? data : json) as T;
}

export interface SaveConnectionPayload {
  id?: string;
  space_id?: string;
  name: string;
  description?: string;
  db_type: DBType;
  host: string;
  port: number;
  database_name: string;
  username: string;
  password?: string;
  options?: ConnOptions;
}

export const datasourceApi = {
  createConnection: (payload: SaveConnectionPayload) =>
    dsPost<{ connection: DatasourceConnection }>('/connection/create', {
      ...payload,
    }),

  updateConnection: (payload: SaveConnectionPayload) =>
    dsPost<{ connection: DatasourceConnection }>('/connection/update', {
      ...payload,
    }),

  deleteConnection: (id: string) =>
    dsPost<{ deleted: boolean }>('/connection/delete', { id }),

  getConnection: (id: string) =>
    dsPost<{ connection: DatasourceConnection }>('/connection/get', { id }),

  listConnections: (params: {
    space_id: string;
    keyword?: string;
    page?: number;
    page_size?: number;
  }) =>
    dsPost<{ list: DatasourceConnection[]; total: number }>(
      '/connection/list',
      params,
    ),

  testConnection: (payload: {
    space_id?: string;
    connection_id?: string;
    db_type?: DBType;
    host?: string;
    port?: number;
    database_name?: string;
    username?: string;
    password?: string;
    options?: ConnOptions;
  }) => dsPost<{ ok: boolean }>('/connection/test', payload),

  listReferences: (params: { connection_id?: string; table_id?: string }) =>
    dsPost<{ referencing_workflows: ReferencingWorkflow[] }>(
      '/connection/references',
      params,
    ),

  browseTables: (params: { connection_id: string; schema_name?: string }) =>
    dsPost<{ tables: BrowseTableItem[] }>('/table/browse', params),

  selectTables: (params: {
    connection_id: string;
    tables: Array<{
      schema_name: string;
      table_name: string;
      description?: string;
    }>;
  }) => dsPost<{ tables: DatasourceTable[] }>('/table/select', params),

  unselectTable: (tableId: string) =>
    dsPost<{ deleted: boolean }>('/table/unselect', { table_id: tableId }),

  listTables: (params: { space_id?: string; connection_id?: string }) =>
    dsPost<{ tables: DatasourceTable[] }>('/table/list', params),

  describeTable: (params: { table_id: string; force_refresh?: boolean }) =>
    dsPost<DescribeTableResponse>('/table/describe', params),

  mgetTables: (params: { space_id: string; table_ids: string[] }) =>
    dsPost<{ tables: DatasourceTable[] }>('/table/mget', params),
};
