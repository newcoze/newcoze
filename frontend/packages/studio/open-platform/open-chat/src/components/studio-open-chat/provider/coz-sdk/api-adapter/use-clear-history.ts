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

import { useMemo } from 'react';

import { type SceneConfig } from '@newcoze-common/chat-core';

import { type ChatProviderFunc } from '../type';

export const useClearHistoryAdapter = ({
  refChatFunc,
}: {
  refChatFunc?: React.MutableRefObject<ChatProviderFunc | undefined>;
}): SceneConfig =>
  useMemo(() => {
    const onAfterResponse = [
      response => {
        const { data: resClear } = response || {};
        const { code, data: clearData } = resClear || {};
        const sectionId = clearData?.id || '';
        // Reset conversation_id to empty so the next turn starts a fresh conversation.
        refChatFunc?.current?.setConversationId('', sectionId);
        return {
          ...response,
          data: {
            code: code ?? 0,
            new_section_id: sectionId,
          },
        };
      },
    ];
    return {
      url: '/v1/workflows/chat/clear',
      method: 'POST',
      hooks: {
        onBeforeRequest: [
          requestConfig => ({
            ...requestConfig,
            url: '/v1/workflows/chat/clear',
            data: {
              conversation_id: requestConfig.data?.conversation_id || '',
              workflow_id: requestConfig.data?.workflow_id,
            },
          }),
        ],
        onErrorResponse: onAfterResponse,
        onAfterResponse,
      },
    };
  }, []);
