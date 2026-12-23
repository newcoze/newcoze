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

import { type FC } from 'react';

import { useDebounceFn } from 'ahooks';
import { UISearch } from '@newcoze/components';
import { I18n } from '@newcoze-arch/i18n';
import { type PluginQuery } from '@newcoze-agent-ide/plugin-shared';

const MAX_SEARCH_LENGTH = 100;

export interface PluginModalFilterHeaderProps {
  query: PluginQuery;
  setQuery: (value: Partial<PluginQuery>, refreshPage?: boolean) => void;
}

/**
 * The header of the plugin picker only carries the search box. The condition
 * filters live in the left navigation and there is no create entry inside
 * the picker.
 */
export const PluginModalFilterHeader: FC<PluginModalFilterHeaderProps> = ({
  query,
  setQuery,
}) => {
  const updateSearchQuery = (search?: string) => {
    setQuery({
      search: search ?? '',
    });
  };
  const { run: debounceChangeSearch, cancel } = useDebounceFn(
    (search: string) => {
      updateSearchQuery(search);
    },
    { wait: 300 },
  );

  return (
    <div className="flex flex-1 items-center gap-[12px] min-w-0">
      <div className="w-[220px] flex-shrink-0">
        <UISearch
          tabIndex={-1}
          value={query.search}
          maxLength={MAX_SEARCH_LENGTH}
          onSearch={search => {
            if (!search) {
              // If the search is empty, update the query immediately
              cancel();
              updateSearchQuery(search);
            } else {
              // If search has a value, then anti-shake update
              debounceChangeSearch(search);
            }
          }}
          placeholder={I18n.t('Search')}
          data-testid="plugin.modal.search"
        />
      </div>
    </div>
  );
};
