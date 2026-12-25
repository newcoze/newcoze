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

import { useNodeTestId } from '@newcoze-workflow/base';
import { I18n } from '@newcoze-arch/i18n';

import {
  DatabaseSelectField,
  OutputsField,
} from '@/node-registries/database/common/fields';
import { NodeConfigForm } from '@/node-registries/common/components';
import { Section } from '@/form';

import { InputsParametersField } from '../../common/fields';
import { SqlField } from './components/sql-field';

const Render = () => {
  const { getNodeSetterId } = useNodeTestId();
  const setterTestId = getNodeSetterId('');

  return (
    <NodeConfigForm>
      <InputsParametersField
        testId={setterTestId}
        name="inputParameters"
        tooltip={I18n.t(
          'workflow_240218_07',
          {},
          '需要添加的输入变量，SQL 中可直接通过 {{变量名}} 参数化引用',
        )}
      />
      <DatabaseSelectField name="datasourceRef" mode="connection" />
      <Section
        title={I18n.t('workflow_240218_09', {}, 'SQL')}
        tooltip={I18n.t(
          'workflow_240218_10',
          {},
          '要执行的 SQL 语句，所有 {{var}} 均会自动转换为参数化占位符防止 SQL 注入。访问范围由外部数据库账号权限控制。',
        )}
      >
        <SqlField name="sql" />
      </Section>
      <OutputsField name="outputs" />
    </NodeConfigForm>
  );
};

export default Render;
