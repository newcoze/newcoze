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

import type { Config } from 'tailwindcss';
import path from 'node:path';
import {
  designTokenToTailwindConfig,
  getTailwindContents,
} from '@newcoze-arch/tailwind-config/design-token';
import json from '@coze-arch/semi-theme-hand01/raw.json';
import { SCREENS_TOKENS } from '@newcoze-arch/responsive-kit/constant';

// The shared helper only collects the *dependencies* of the app, so the
// app's own sources would never be scanned and every utility class used
// inside `apps/newcoze/src` would silently disappear from the bundle.
const contents = [
  ...getTailwindContents('@newcoze/app'),
  path.resolve(__dirname, 'src/**/*.{ts,tsx}'),
];
console.log(`Got ${contents.length} contents for tailwind`);

export default {
  content: contents,
  // Safelist content can allow dynamic tailwind className
  safelist: [
    {
      pattern: /^(grid-cols-([1-9]|1[0-2])|gap(-[xy])?-([0-9]|1[0-6]))$/,
      variants: ['sm', 'md', 'lg', 'xl', '2xl'],
    },
  ],
  important: '',
  // eslint-disable-next-line @typescript-eslint/no-require-imports
  presets: [require('@newcoze-arch/tailwind-config')],
  theme: {
    screens: {
      mobile: { max: '1200px' },
    },
    extend: {
      screens: SCREENS_TOKENS,
      ...designTokenToTailwindConfig(json),
    },
  },
  corePlugins: {
    preflight: false, // Turn off @tailwind base default styles to avoid affecting existing styles
  },
  // eslint-disable-next-line @typescript-eslint/no-require-imports
  plugins: [require('@newcoze-arch/tailwind-config/newcoze')],
} satisfies Config;
