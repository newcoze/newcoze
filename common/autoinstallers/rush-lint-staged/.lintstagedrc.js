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

const {
  excludeIgnoredFileList,
  getSafeConcurrency,
  getMaxLintPackages,
  withProjectFolder,
  groupChangedFilesByProject,
  getRushConfiguration,
} = require('./utils');
const micromatch = require('micromatch');
const path = require('path');
const fs = require('fs');

module.exports = {
  '**/*.{ts,tsx,js,jsx,mjs}': async files => {
    const match = micromatch.not(files, [
      '**/common/_templates/!(_*)/**/(.)?*',
    ]);
    const changedFileGroup = await groupChangedFilesByProject(match);
    const eslintCmds = Object.entries(changedFileGroup)
    .filter(([packageName]) =>
      packageName !== '@coze-arch/arco-icon' && packageName !== '@coze-arch/arco-illustration')
    .map(
      ([packageName, changedFiles]) => {
        const rushConfiguration = getRushConfiguration();
        const { projectFolder, packageName: name } =
          rushConfiguration.getProjectByName(packageName);
        const filesToCheck = changedFiles
          .map(f => path.relative(projectFolder, f))
          .join(' ');
        // Prefer the package's installed eslint binary to stay aligned with workspace plugins
        // (rush-lint-staged may ship an older eslint version).
        const localEslint = path.join(
          projectFolder,
          'node_modules',
          '.bin',
          'eslint',
        );
        const eslintBin = fs.existsSync(localEslint) ? localEslint : 'eslint';
        // TSESTREE_SINGLE_RUN doc https://typescript-eslint.io/packages/parser/#allowautomaticsingleruninference
        // Switch to the project folder and run the ESLint command
        const cmd = [
          `cd ${projectFolder}`,
          `TSESTREE_SINGLE_RUN=true ${eslintBin} --fix --cache ${filesToCheck} --no-error-on-unmatched-pattern`,
        ].join(' && ');
        return {
          name,
          cmd,
        };
      },
    );

    if (!eslintCmds.length) return [];

    const maxPackages = getMaxLintPackages();
    if (eslintCmds.length > maxPackages) {
      console.log(
        `For performance reason, skip ESlint detection due to ${eslintCmds.length} eslint commands (limit: ${maxPackages}).`,
      );
      return [];
    }

    const concurrency = getSafeConcurrency();
    if (concurrency <= 1 || eslintCmds.length === 1) {
      // Execute sequentially via lint-staged without spawning concurrently.
      return eslintCmds.map(r => r.cmd);
    }

    return [
      // The eslintCmds array cannot be returned directly here, because lint-staged executes each command in sequence
      // And concurrently executes multiple commands in parallel
      `concurrently --max-processes ${concurrency} --names ${eslintCmds
        .map(r => `${r.name}`)
        .join(',')} --kill-others-on-fail ${eslintCmds
        .map(r => `"${r.cmd}"`)
        .join(' ')}`,
    ];
  },
  '**/*.{less,scss,css}': files => {
    // It is only repaired for the time being, and no errors are reported.
    return [`stylelint ${files.join(' ')} --fix || exit 0`];
  },
  '**/package.json': async files => {
    const match = micromatch.not(files, [
      '**/common/_templates/!(_*)/**/(.)?*',
    ]);
    const projectFiles = withProjectFolder(match).map(item => item.file);
    if (!projectFiles.length) return [];

    const maxPackages = getMaxLintPackages();
    if (projectFiles.length > maxPackages) {
      console.log(
        `For performance reason, skip package.json ESLint detection due to ${projectFiles.length} package.json files.`,
      );
      return [`prettier ${projectFiles.join(' ')} --write`];
    }

    const filesToLint = await excludeIgnoredFileList(projectFiles);
    if (!filesToLint.length) return [];
    return [
      // https://eslint.org/docs/latest/flags/#enable-feature-flags-with-the-cli
      // Eslint v9 finds the configuration from cwd by default. You need to use unstable_config_lookup_from_file configuration here, otherwise an error will be reported.
      // Execute ESLint sequentially per file so each process loads only one package's flat config.
      ...filesToLint.map(f => {
        const localEslint = path.join(
          path.dirname(f),
          'node_modules',
          '.bin',
          'eslint',
        );
        const eslintBin = fs.existsSync(localEslint) ? localEslint : 'eslint';
        return `${eslintBin} --cache ${f} --flag unstable_config_lookup_from_file`;
      }),
      `prettier ${filesToLint.join(' ')} --write`,
    ];
  },
  '**/!(package).json': 'prettier --write',
};
