/*
 * Copyright 2025 coze-dev Authors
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

import React from 'react';

import { StandardNodeType } from '@newcoze-workflow/base';
import { I18n } from '@newcoze-arch/i18n';
import { useCurrentEntity } from '@flowgram-adapter/free-layout-editor';

import { type ErrorFormPropsV2 } from '../../types';
import { FormCard } from '../../../form-card';
import { useExpand } from './use-exapand';
import { ErrorFormContent } from './content';

export const ErrorFormCard: React.FC<ErrorFormPropsV2> = ({
  isOpen = false,
  onSwitchChange,
  json,
  onJSONChange,
  readonly,
  errorMsg,
  defaultValue,
  noPadding,
  ...props
}) => {
  let tooltip = I18n.t(
    'workflow_250421_03',
    undefined,
    '可配置超时、重试与异常处理方式。',
  );
  const node = useCurrentEntity();
  if (node.flowNodeType === StandardNodeType.LLM) {
    tooltip += I18n.t(
      'workflow_250416_03',
      undefined,
      '开启流式输出后，一旦开始接收数据，即使出错也无法重试或跳转到异常分支。',
    );
  }
  const expand = useExpand(props.value);

  return (
    <FormCard
      header={I18n.t('workflow_250416_01')}
      tooltip={tooltip}
      noPadding={noPadding}
      defaultExpand={expand}
      testId="setting-on-error"
    >
      <ErrorFormContent
        isOpen={isOpen}
        onSwitchChange={onSwitchChange}
        json={json}
        onJSONChange={onJSONChange}
        readonly={readonly}
        errorMsg={errorMsg}
        defaultValue={defaultValue}
        noPadding={noPadding}
        {...props}
      />
    </FormCard>
  );
};
