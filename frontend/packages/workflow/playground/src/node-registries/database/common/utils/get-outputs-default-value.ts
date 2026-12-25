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

import { nanoid } from 'nanoid';
import {
  SettingOnErrorProcessType,
  type SettingOnErrorVO,
} from '@newcoze-workflow/nodes';
import { ViewVariableType } from '@newcoze-workflow/base';

export const DATABASE_DEFAULT_TIMEOUT_MS = 30000;
export const DATABASE_DEFAULT_DATA_ON_ERR = '{"outputList":[],"rowNum":0}';

/**
 * Default exception handling policy (DTO shape) for newly created database nodes:
 * ReturnDefaultData with outputList=[] and rowNum=0, 30s timeout, 0 retries.
 */
export function getDatabaseDefaultSettingOnError() {
  return {
    switch: true,
    processType: SettingOnErrorProcessType.RETURN,
    timeoutMs: DATABASE_DEFAULT_TIMEOUT_MS,
    retryTimes: 0,
    dataOnErr: DATABASE_DEFAULT_DATA_ON_ERR,
  };
}

/**
 * Default exception handling policy (VO shape) for flattened formMeta.defaultValues.
 */
export function getDatabaseDefaultSettingOnErrorVO(): SettingOnErrorVO {
  return {
    settingOnErrorIsOpen: true,
    processType: SettingOnErrorProcessType.RETURN,
    timeoutMs: DATABASE_DEFAULT_TIMEOUT_MS,
    retryTimes: 0,
    settingOnErrorJSON: DATABASE_DEFAULT_DATA_ON_ERR,
  };
}

export function getOutputsDefaultValue() {
  return [
    {
      key: nanoid(),
      name: 'outputList',
      type: ViewVariableType.ArrayObject,
    },
    {
      key: nanoid(),
      name: 'rowNum',
      type: ViewVariableType.Integer,
    },
  ];
}
