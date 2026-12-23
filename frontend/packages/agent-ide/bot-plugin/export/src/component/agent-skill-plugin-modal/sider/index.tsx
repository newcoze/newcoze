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

import {
  UICompositionModalSider,
  UIResourcePickerSider,
} from '@newcoze-arch/bot-semi';

import s from './index.module.less';

export interface PluginModalSiderProp {
  spaceId: string;
  value: string;
  onChange: (value: string) => void;
}

/**
 * The left side of the plugin picker only shows the condition groups and the
 * custom groups of the space. The search box lives in the header of the list
 * and there is no create entry inside the picker.
 */
export const PluginModalSider: FC<PluginModalSiderProp> = ({
  spaceId,
  value,
  onChange,
}) => (
  <UICompositionModalSider style={{ paddingTop: 0 }} className={s.sider}>
    <UICompositionModalSider.Content>
      <UIResourcePickerSider
        spaceId={spaceId}
        kind="plugins"
        value={value}
        onChange={onChange}
      />
    </UICompositionModalSider.Content>
  </UICompositionModalSider>
);
