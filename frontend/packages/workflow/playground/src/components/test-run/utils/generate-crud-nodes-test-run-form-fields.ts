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

import { type DatabaseCondition } from '@newcoze-workflow/base';

import { generateArrayInputParameters } from './generate-test-form-fields';

export async function generateDatabaseCreateTestRunFormFields(
  formData,
  context,
) {
  const fieldInfo = formData?.inputs?.insertParam?.fieldInfo ?? [];
  const fieldInfoParams = convertFieldInfoToParams(fieldInfo);
  return generateArrayInputParameters(fieldInfoParams, context);
}

export async function generateDatabaseUpdateTestRunFormFields(
  formData,
  context,
) {
  const fieldInfo = formData?.inputs?.updateParam?.fieldInfo ?? [];
  const fieldInfoParams = convertFieldInfoToParams(fieldInfo);
  const conditionList =
    formData?.inputs?.updateParam?.condition?.conditionList ?? [];
  const conditionListParams = convertConditionListToParams(conditionList);
  return generateArrayInputParameters(
    [...fieldInfoParams, ...conditionListParams],
    context,
  );
}

export function generateDatabaseDeleteTestRunFormFields(formData, context) {
  const conditionList =
    formData?.inputs?.deleteParam?.condition?.conditionList ?? [];
  return generateArrayInputParameters(
    convertConditionListToParams(conditionList),
    context,
  );
}

export function generateDatabaseQueryTestRunFormFields(formData, context) {
  const conditionList =
    formData?.inputs?.selectParam?.condition?.conditionList ?? [];
  return generateArrayInputParameters(
    convertConditionListToParams(conditionList),
    context,
  );
}

function convertFieldInfoToParams(fieldInfo) {
  return fieldInfo.map(item => ({
    name: `__setting_field_${item?.fieldName}`,
    label: item?.fieldName,
    input: item?.fieldValue,
  }));
}

function convertConditionListToParams(conditionList: DatabaseCondition[]) {
  return conditionList.map((item, index) => ({
    name: `__condition_right_${index}`,
    label: `${item.left}`,
    input: item.right,
  }));
}
