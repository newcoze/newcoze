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

import { useEffect } from 'react';

import { useFieldArray } from '@/form';

import { useQueryFieldIDs } from './use-query-field-ids';
import { type OrderByFieldSchema } from './types';

export const useValidateOrderFields = () => {
  const { value, onChange } = useFieldArray<OrderByFieldSchema>();
  const queryFieldNames = useQueryFieldIDs();
  useEffect(() => {
    if (!queryFieldNames) {
      return;
    }
    const filtered = value?.filter(({ fieldName }) =>
      queryFieldNames.includes(fieldName),
    );
    if (filtered?.length !== value?.length) {
      onChange(filtered || []);
    }
  }, [queryFieldNames?.join(',')]);
};
