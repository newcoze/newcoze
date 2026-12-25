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

import { FlowNodeFormData } from '@flowgram-adapter/free-layout-editor';

import {
  generateParametersToProperties,
  type NodeTestMeta,
} from '@/test-run-kit';

export const test: NodeTestMeta = {
  async generateFormInputProperties(node) {
    const formData = node
      .getData(FlowNodeFormData)
      .formModel.getFormItemValueByPath('/');
    const fieldInfo = formData?.inputs?.updateParam?.fieldInfo ?? [];
    const parameters = fieldInfo.map(item => ({
      name: `__setting_field_${item?.fieldName}`,
      title: item?.fieldName,
      input: item?.fieldValue,
    }));
    const conditionList = (
      formData?.inputs?.updateParam?.condition?.conditionList ?? []
    ).map((item, idx) => ({
      name: `__condition_right_${idx}`,
      title: `${item.left}`,
      input: item.right,
    }));
    return {
      ...generateParametersToProperties(conditionList, { node }),
      ...generateParametersToProperties(parameters, { node }),
    };
  },
};
