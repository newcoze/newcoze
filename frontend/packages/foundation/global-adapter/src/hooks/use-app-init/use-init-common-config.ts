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

import { useEffect } from 'react';

import { useCommonConfigStore } from '@newcoze-foundation/global-store';

export const useInitCommonConfig = () => {
  const setInitialized = useCommonConfigStore(state => state.setInitialized);
  const updateCommonConfigs = useCommonConfigStore(
    state => state.updateCommonConfigs,
  );

  useEffect(() => {
    let active = true;
    fetch('/api/config/public', { credentials: 'include' })
      .then(res => (res.ok ? res.json() : null))
      .then(payload => {
        if (!active || !payload?.data) {
          return;
        }
        const cur = useCommonConfigStore.getState().commonConfigs;
        updateCommonConfigs({
          ...cur,
          docsUrl: payload.data.docs_url ?? '',
          defaultLocale: payload.data.default_locale || 'zh-CN',
        });
      })
      .catch(() => {
        // non-blocking bootstrap fallback
      })
      .finally(() => {
        if (active) {
          setInitialized();
        }
      });
    return () => {
      active = false;
    };
  }, []);
};
