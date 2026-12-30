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

/* eslint-disable @typescript-eslint/no-explicit-any */
import { createWithEqualityFn } from 'zustand/traditional';
import { shallow } from 'zustand/shallow';
import { get, set } from 'lodash-es';
import { inject, injectable } from 'inversify';
import {
  ConditionLogic,
  ConditionLogicDTO,
  type ConditionOperator,
  type DatabaseCondition,
  type DatabaseConditionDTO,
  type DatabaseSettingField,
  type DatabaseSettingFieldDTO,
  type DatasourceRef,
  ValueExpressionType,
  ViewVariableType,
  type WorkflowDatabase,
} from '@newcoze-workflow/base';
import { datasourceApi } from '@newcoze-data/database-v2';
import { tr } from '@newcoze-arch/i18n';
import { type FlowNodeEntity } from '@flowgram-adapter/free-layout-editor';

import { ValueExpressionService } from './value-expression-service';
import { type DatabaseNodeService } from './database-node-service';

export const datasourceCacheKey = (ref?: DatasourceRef): string => {
  if (!ref?.connectionID) {
    return '';
  }
  return ref.tableID ? `${ref.connectionID}:${ref.tableID}` : ref.connectionID;
};

const mapNormalizedType = (t?: string): ViewVariableType => {
  switch (t) {
    case 'integer':
      return ViewVariableType.Integer;
    case 'number':
      return ViewVariableType.Number;
    case 'boolean':
      return ViewVariableType.Boolean;
    case 'time':
      return ViewVariableType.Time;
    case 'object':
      return ViewVariableType.Object;
    case 'array':
      return ViewVariableType.ArrayString;
    default:
      return ViewVariableType.String;
  }
};

interface DatabaseNodeServiceState {
  loading: boolean;
  data: Record<string, WorkflowDatabase>;
  error: Record<string, string | undefined>;
}

interface DatabaseNodeServiceAction {
  getData: (key: string) => WorkflowDatabase | undefined;
  setData: (key: string, value: WorkflowDatabase) => void;
  getError: (key: string) => string | undefined;
  setError: (key: string, value: string | undefined) => void;
  clearError: (key: string) => void;
}

export type DatabseNodeStore = DatabaseNodeServiceState &
  DatabaseNodeServiceAction;

const createStore = () =>
  createWithEqualityFn<DatabseNodeStore>(
    (setStore, getStore) => ({
      loading: false,
      data: {},
      error: {},
      getData(key) {
        return getStore().data[key];
      },
      setData(key, value) {
        setStore({ data: { ...getStore().data, [key]: value } });
      },
      getError(key) {
        return getStore().error[key];
      },
      setError(key, value) {
        setStore({ error: { ...getStore().error, [key]: value } });
      },
      clearError(key) {
        setStore({ error: { ...getStore().error, [key]: undefined } });
      },
    }),
    shallow,
  );

@injectable()
export class DatabaseNodeServiceImpl implements DatabaseNodeService {
  store = createStore();

  @inject(ValueExpressionService)
  private readonly valueExpressionService: ValueExpressionService;

  public convertSettingFieldToDTO(
    name: string,
    value: any,
    node: FlowNodeEntity,
  ) {
    const databaseSettingField = get(value, name);
    if (!databaseSettingField) {
      return value;
    }

    const dto: DatabaseSettingFieldDTO[] = (
      databaseSettingField as DatabaseSettingField[]
    ).map(field => {
      const { fieldName, fieldValue = { type: ValueExpressionType.LITERAL } } =
        field;
      return [
        {
          name: 'fieldName',
          input: {
            type: 'string',
            value: {
              type: ValueExpressionType.LITERAL,
              content: String(fieldName || ''),
            },
          },
        },
        {
          name: 'fieldValue',
          input: this.valueExpressionService.toDTO(fieldValue, node),
        },
      ];
    });

    set(value, name, dto);
    return value;
  }

  public convertSettingFieldDTOToField(name: string, value: any) {
    const dto = get(value, name);
    if (!dto) {
      return value;
    }
    const fields: DatabaseSettingField[] = (
      dto as DatabaseSettingFieldDTO[]
    ).map(field => ({
      fieldName: String(field[0]?.input?.value?.content ?? ''),
      fieldValue: this.valueExpressionService.toVO(field[1]?.input),
    }));
    set(value, name, fields);
    return value;
  }

  public convertConditionDTOToCondition(name: string, value: any) {
    const conditionDTO = get(value, name);
    if (!conditionDTO) {
      return value;
    }
    const condition: DatabaseCondition[] = conditionDTO.map(
      ([left, operator, right]) => ({
        left: left?.input?.value?.content,
        operator: operator?.input?.value?.content,
        right: this.valueExpressionService.toVO(right?.input),
      }),
    );
    set(value, name, condition);
    return value;
  }

  public convertConditionToDTO(name: string, value: any, node: FlowNodeEntity) {
    const condition: DatabaseCondition[] = get(value, name);
    if (!condition) {
      return value;
    }
    const conditionDTO: DatabaseConditionDTO[] = condition.map(
      ({ left, operator, right }) => [
        left
          ? {
              name: 'left',
              input: {
                type: 'string',
                value: { type: ValueExpressionType.LITERAL, content: left },
              },
            }
          : undefined,
        operator
          ? {
              name: 'operation',
              input: {
                type: 'string',
                value: { type: ValueExpressionType.LITERAL, content: operator },
              },
            }
          : undefined,
        right
          ? {
              name: 'right',
              input: this.valueExpressionService.toDTO(right, node),
            }
          : undefined,
      ],
    );
    set(value, name, conditionDTO);
    return value;
  }

  public convertConditionLogicDTOToConditionLogic(name: string, value: any) {
    const conditionLogicDTO: ConditionLogicDTO = get(value, name);
    const logic: ConditionLogic =
      conditionLogicDTO === ConditionLogicDTO.OR
        ? ConditionLogic.OR
        : ConditionLogic.AND;
    set(value, name, logic);
    return value;
  }

  public convertConditionLogicToConditionLogicDTO(name: string, value: any) {
    const logic: ConditionLogic = get(value, name);
    const dto: ConditionLogicDTO =
      logic === ConditionLogic.OR
        ? ConditionLogicDTO.OR
        : ConditionLogicDTO.AND;
    set(value, name, dto);
    return value;
  }

  public checkConditionOperatorNoNeedRight(
    conditionOperator?: ConditionOperator,
  ) {
    return ['IS_NULL', 'IS_NOT_NULL'].includes(conditionOperator || '');
  }

  get state() {
    return this.store.getState();
  }

  set loading(v: boolean) {
    this.store.setState({ loading: v });
  }

  async load(ref?: DatasourceRef, forceRefresh = false) {
    const key = datasourceCacheKey(ref);
    if (!key || !ref?.connectionID) {
      return;
    }
    if (!forceRefresh && this.state.getData(key) && !this.state.getError(key)) {
      return;
    }
    try {
      this.loading = true;
      this.state.clearError(key);
      if (ref.tableID) {
        const resp = await datasourceApi.describeTable({
          table_id: ref.tableID,
          force_refresh: forceRefresh,
        });
        this.state.setData(key, {
          connectionID: resp.table.connection_id,
          connectionName: resp.connection?.name,
          dbType: resp.connection?.db_type,
          host: resp.connection?.host,
          port: resp.connection?.port,
          databaseName: resp.connection?.database_name,
          iconUrl: resp.connection?.icon_url,
          tableID: resp.table.id,
          schemaName: resp.table.schema_name,
          tableName: resp.table.table_name,
          fields: (resp.columns || []).map(c => ({
            name: c.name,
            rawType: c.raw_type,
            type: mapNormalizedType(c.normalized_type),
            required: !c.nullable && !c.is_primary_key,
            nullable: c.nullable,
            isPrimaryKey: c.is_primary_key,
            description: c.comment,
          })),
        });
      } else {
        const resp = await datasourceApi.getConnection(ref.connectionID);
        const conn = resp.connection;
        this.state.setData(key, {
          connectionID: conn.id,
          connectionName: conn.name,
          dbType: conn.db_type,
          host: conn.host,
          port: conn.port,
          databaseName: conn.database_name,
          iconUrl: conn.icon_url,
          fields: [],
        });
      }
    } catch (error) {
      // Preserve existing metadata / saved fieldName config; only record the error for retry banner.
      this.state.setError(
        key,
        (error as Error)?.message ||
          tr('获取表结构失败', 'Failed to fetch table schema'),
      );
    } finally {
      this.loading = false;
    }
  }

  clearDatabaseError(key: string) {
    this.state.clearError(key);
  }
}
