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

import { DocumentSource } from '@newcoze-arch/bot-api/knowledge';
import { isFeishuOrLarkDocumentSource } from '@newcoze-data/utils';
import { IconUnitsFile } from '@newcoze-arch/bot-icons';

import { IconWithSuffix } from './suffix';

// Get icon
export const RenderDocumentIcon = ({
  sourceType,
  isDisconnect,
  className,
  iconSuffixClassName,
}: {
  sourceType?: DocumentSource;
  isDisconnect?: boolean;
  className?: string;
  iconSuffixClassName?: string;
}) => {
  if (
    sourceType &&
    ([(-1 as number), (-1 as number)].includes(sourceType) ||
      isFeishuOrLarkDocumentSource(sourceType))
  ) {
    return (
      <IconWithSuffix
        hasSuffix={!!isDisconnect}
        className={iconSuffixClassName}
      />
    );
  } else {
    return <IconUnitsFile className={className} />;
  }
};
