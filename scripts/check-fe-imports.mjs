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

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);
const repoRoot = path.resolve(__dirname, '..');

const TARGET_DIRS = [
  path.join(repoRoot, 'frontend', 'packages'),
  path.join(repoRoot, 'frontend', 'apps', 'newcoze', 'src'),
];

const CHECKED_EXTS = new Set(['.css', '.less', '.jsx', '.tsx', '.ts', '.js']);

const SKIP_DIR_NAMES = new Set([
  'node_modules',
  'dist',
  'lib',
  '.rush',
  'rush-logs',
  '__tests__',
  '__test__',
]);

const SKIP_REL_PREFIXES = [
  'frontend/packages/arch/i18n/',
  'frontend/packages/arch/bot-env/',
  'frontend/config/',
];

const SKIP_REL_FILES = new Set([
  'frontend/apps/newcoze/src/index.less',
  'frontend/apps/newcoze/src/index.css',
  // Pre-existing standalone Tailwind entry files not imported by @newcoze/app
  'frontend/packages/common/assets/style/tailwind.less',
  'frontend/packages/common/chat-area/chat-uikit/src/main.css',
]);

const RULES = [
  {
    regexp: /@tailwind utilities/,
    message: '引入了多余的 @tailwind utilities,请删除',
  },
  {
    regexp: /@ies\/starling_intl/,
    message: '请使用@newcoze-arch/i18n代替直接引入@ies/starling_intl',
  },
  {
    regexp: /\@newcoze-arch\/bot-env(?:['"]|(?:\/(?!runtime).*)?$)/,
    message:
      '请勿在web中引入@newcoze-arch/bot-env。GLOBAL_ENV已注入到页面中,直接使用变量即可(例: GLOBAL_ENVS.IS_BOE❌ IS_BOE✅)',
  },
];

const violations = [];

function walk(dir) {
  if (!fs.existsSync(dir)) {
    return;
  }
  const entries = fs.readdirSync(dir, { withFileTypes: true });
  for (const entry of entries) {
    const fullPath = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      if (SKIP_DIR_NAMES.has(entry.name)) {
        continue;
      }
      const relDir = path.relative(repoRoot, fullPath).replaceAll(path.sep, '/') + '/';
      if (SKIP_REL_PREFIXES.some(prefix => relDir.startsWith(prefix))) {
        continue;
      }
      walk(fullPath);
      continue;
    }
    if (!entry.isFile()) {
      continue;
    }
    if (!CHECKED_EXTS.has(path.extname(entry.name))) {
      continue;
    }
    const relFile = path.relative(repoRoot, fullPath).replaceAll(path.sep, '/');
    if (
      SKIP_REL_FILES.has(relFile) ||
      SKIP_REL_PREFIXES.some(prefix => relFile.startsWith(prefix))
    ) {
      continue;
    }
    const content = fs.readFileSync(fullPath, 'utf8');
    for (const rule of RULES) {
      if (rule.regexp.test(content)) {
        violations.push(`${relFile}: ${rule.message}`);
      }
    }
  }
}

for (const dir of TARGET_DIRS) {
  walk(dir);
}

if (violations.length > 0) {
  console.error(`Found ${violations.length} forbidden import violation(s):`);
  for (const item of violations) {
    console.error(`  - ${item}`);
  }
  process.exit(1);
}

console.log('Frontend import check passed (0 violations).');
