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
import {
  type ConditionOperator,
  type DatasourceRef,
} from '@newcoze-workflow/base';
import { type FlowNodeEntity } from '@flowgram-adapter/free-layout-editor';

export abstract class DatabaseNodeService {
  abstract convertSettingFieldToDTO(
    name: string,
    value: any,
    node: FlowNodeEntity,
  ): any;
  abstract convertSettingFieldDTOToField(name: string, value: any): any;
  abstract convertConditionDTOToCondition(name: string, value: any): any;
  abstract convertConditionLogicDTOToConditionLogic(
    name: string,
    value: any,
  ): any;
  abstract convertConditionLogicToConditionLogicDTO(
    name: string,
    value: any,
  ): any;
  abstract convertConditionToDTO(
    name: string,
    value: any,
    node: FlowNodeEntity,
  ): any;
  abstract checkConditionOperatorNoNeedRight(
    conditionOperator?: ConditionOperator,
  ): boolean;
  abstract store: any;
  abstract load(ref?: DatasourceRef, forceRefresh?: boolean): Promise<void>;
  abstract clearDatabaseError(key: string): void;
}
