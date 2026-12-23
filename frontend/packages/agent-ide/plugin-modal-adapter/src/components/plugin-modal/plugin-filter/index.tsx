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
import { type ReactNode } from 'react';

import classNames from 'classnames';
import { I18n } from '@newcoze-arch/i18n';
import { useSpaceStore } from '@newcoze-arch/bot-studio-store';
import { IconMyTools, IconTeamTools } from '@newcoze-arch/bot-icons';
import { type Int64, SpaceType } from '@newcoze-arch/bot-api/developer_api';
import { PluginFilterType, From } from '@newcoze-agent-ide/plugin-shared';

import s from './plugin-filter.module.less';

export interface PluginFilterProps {
  isSearching: boolean;
  type: Int64;
  onChange: (type: Int64) => void;
  projectId?: string;
  from?: From;
}

export const PluginFilter: React.FC<PluginFilterProps> = ({
  isSearching,
  type,
  onChange,
  projectId,
  from,
}) => {
  const spaceType = useSpaceStore(store => store.space.space_type);

  const onChangeAfterDiff = (freshType: typeof type) => {
    // If you are searching, leave the search blank
    if (isSearching) {
      onChange(freshType);
      return;
    }
    if (freshType === type) {
      return;
    }
    onChange(freshType);
  };

  const groups: Array<{
    key: string;
    type: Int64;
    label: string;
    icon: ReactNode;
    dataTestId?: string;
  }> = [
    {
      key: 'all',
      type: '',
      label: I18n.t('plugin_modal_group_all', {}, '全部工具'),
      icon: <IconMyTools className={s['tool-tag-list-cell-icon']} />,
      dataTestId: 'plugin.modal.filter.option.all',
    },
  ];

  if (spaceType === SpaceType.Personal) {
    groups.push({
      key: 'mine',
      type: PluginFilterType.Mine,
      label: I18n.t('plugin_modal_group_mine', {}, '我的工具'),
      icon: <IconMyTools className={s['tool-tag-list-cell-icon']} />,
      dataTestId: 'plugin.modal.filter.option.mine',
    });
  }

  if (spaceType === SpaceType.Team) {
    groups.push({
      key: 'team',
      type: PluginFilterType.Team,
      label: I18n.t('plugin_modal_group_team', {}, '空间工具'),
      icon: <IconTeamTools className={s['tool-tag-list-cell-icon']} />,
      dataTestId: 'plugin.modal.filter.option.team',
    });
  }

  if (projectId && from === From.ProjectWorkflow) {
    groups.push({
      key: 'project',
      type: PluginFilterType.Project,
      label: I18n.t('plugin_modal_group_project', {}, '项目工具'),
      icon: <IconTeamTools className={s['tool-tag-list-cell-icon']} />,
      dataTestId: 'plugin.modal.filter.option.project',
    });
  }

  return (
    <div className={s['tool-tag-list']}>
      {groups.map(group => (
        <div
          key={group.key}
          data-testid={group.dataTestId}
          className={classNames(s['tool-tag-list-cell'], {
            [s.active]: type === group.type,
          })}
          onClick={() => onChangeAfterDiff(group.type)}
        >
          {group.icon}
          {group.label}
        </div>
      ))}
    </div>
  );
};
