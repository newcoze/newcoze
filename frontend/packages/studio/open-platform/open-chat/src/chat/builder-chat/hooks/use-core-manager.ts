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

import { useMemo, useRef } from 'react';

import {
  RequestScene,
  type RequestManagerOptions,
} from '@newcoze-common/chat-core';

import { openApiHostByRegionWithToken } from '@/util/env';

import { type IBuilderChatProps } from '../type';
import { useGetAppDataCombineWithProps } from '../context/builder-chat-context';

export const useCoreManager = (
  props: IBuilderChatProps,
): RequestManagerOptions => {
  const refProps = useRef(props);
  const appData = useGetAppDataCombineWithProps();
  const refAppData = useRef(appData);
  refProps.current = props;
  refAppData.current = appData;
  return useMemo(
    () => ({
      scenes: {
        [RequestScene.SendMessage]: {
          hooks: {
            onBeforeSendMessage: [
              requestConfig => {
                const { body } = requestConfig;
                const bodyDataOld = JSON.parse(body || '{}');
                const firstMsg =
                  bodyDataOld.message ||
                  bodyDataOld.additional_messages?.[0] ||
                  {};
                const conversationId =
                  new URL(requestConfig.url).searchParams.get(
                    'conversation_id',
                  ) || '';

                const bodyData: Record<string, unknown> = {
                  workflow_id: refProps?.current?.workflow?.id,
                  message: {
                    content: firstMsg.content ?? '',
                    content_type: firstMsg.content_type || 'text',
                    meta_data: firstMsg.meta_data,
                  },
                  parameters: refProps?.current?.workflow?.parameters,
                  workflow_version:
                    refProps?.current?.project?.version || undefined,
                  execute_mode:
                    refProps?.current?.project?.mode === 'draft'
                      ? 'DEBUG'
                      : undefined,
                  suggest_reply_info: refAppData.current?.suggestPromoteInfo
                    ? {
                        suggest_reply_mode:
                          refAppData.current?.suggestPromoteInfo
                            ?.suggestReplyMode,
                        customized_suggest_prompt:
                          refAppData.current?.suggestPromoteInfo
                            ?.customizedSuggestPrompt,
                      }
                    : undefined,
                };
                if (conversationId) {
                  bodyData.conversation_id = conversationId;
                }

                requestConfig.body = JSON.stringify(bodyData);
                requestConfig.url = `${openApiHostByRegionWithToken}/v1/workflows/chat`;
                requestConfig.headers.push(
                  ...Object.entries(refProps.current?.workflow?.header || {}),
                );

                return {
                  ...requestConfig,
                };
              },
            ],
          },
        },
        [RequestScene.ClearHistory]: {
          hooks: {
            onBeforeRequest: [
              requestConfig => {
                requestConfig.url = '/v1/workflows/chat/clear';
                requestConfig.data = {
                  conversation_id: requestConfig.data?.conversation_id || '',
                  workflow_id: refProps?.current?.workflow?.id,
                };
                return {
                  ...requestConfig,
                };
              },
            ],
          },
        },
      },
    }),
    [],
  );
};
