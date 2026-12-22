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

// Cross-platform launcher for `rush lint-staged`.
//
// The lint-staged tasks are written as POSIX shell snippets
// ("cd <dir> && VAR=value <cmd>"), so they need a POSIX shell. The rush
// command previously hardcoded `--shell '/bin/bash'`, which only exists on
// Linux and macOS; on Windows Git Bash ships bash.exe under a different
// path, and lint-staged rejected the value before running any task.
//
// This wrapper resolves an appropriate shell for the current platform and
// then delegates to lint-staged with the same options the rush command
// used.

const { spawnSync } = require('child_process');
const fs = require('fs');
const path = require('path');

const REPO_ROOT = path.resolve(__dirname, '..', '..');
const LINT_STAGED_CONFIG = path.join(
  'common',
  'autoinstallers',
  'rush-lint-staged',
  '.lintstagedrc.js',
);

// Common Git Bash / MSYS2 install locations on Windows.
const WINDOWS_BASH_CANDIDATES = [
  'C:\\Program Files\\Git\\bin\\bash.exe',
  'C:\\Program Files\\Git\\usr\\bin\\bash.exe',
  'C:\\Program Files (x86)\\Git\\bin\\bash.exe',
  'C:\\msys64\\usr\\bin\\bash.exe',
];

/**
 * Resolve the POSIX shell used to execute lint-staged tasks.
 * @returns {string | undefined} An existing shell path, or undefined when none is found.
 */
function resolveShell() {
  if (process.platform !== 'win32') {
    // Linux and macOS both ship /bin/bash.
    return fs.existsSync('/bin/bash') ? '/bin/bash' : undefined;
  }

  for (const candidate of WINDOWS_BASH_CANDIDATES) {
    if (fs.existsSync(candidate)) {
      return candidate;
    }
  }

  // Fall back to a bash.exe found on PATH.
  const probe = spawnSync('where', ['bash.exe'], { encoding: 'utf8' });
  if (probe.status === 0) {
    const found = probe.stdout
      .split(/\r?\n/)
      .map(line => line.trim())
      .find(line => line && fs.existsSync(line));
    if (found) {
      return found;
    }
  }

  return undefined;
}

function main() {
  const shell = resolveShell();
  if (!shell) {
    console.error(
      '[lint-staged] Could not locate a POSIX shell (bash). ' +
        'Install Git for Windows or set up bash on PATH, then retry the commit.',
    );
    process.exit(1);
  }

  const lintStagedBin = path.join(
    REPO_ROOT,
    'common',
    'autoinstallers',
    'rush-lint-staged',
    'node_modules',
    'lint-staged',
    'bin',
    'lint-staged.js',
  );

  if (!fs.existsSync(lintStagedBin)) {
    console.error(
      '[lint-staged] lint-staged is not installed. Run "rush install" first.',
    );
    process.exit(1);
  }

  const result = spawnSync(
    process.execPath,
    [
      lintStagedBin,
      '--config',
      LINT_STAGED_CONFIG,
      '--shell',
      shell,
      '--concurrent',
      '1',
    ],
    {
      cwd: REPO_ROOT,
      stdio: 'inherit',
      env: withAutoinstallerBinOnPath(process.env),
    },
  );

  process.exit(result.status === null ? 1 : result.status);
}

/**
 * Rush normally prepends the autoinstaller's node_modules/.bin to PATH when
 * it runs a global command. The lint-staged tasks call helper binaries such
 * as `prettier` by bare name, so those directories have to be on PATH for
 * the tasks to resolve them.
 * @param {NodeJS.ProcessEnv} env
 * @returns {NodeJS.ProcessEnv} The environment with the autoinstaller bin dirs added.
 */
function withAutoinstallerBinOnPath(env) {
  const binDirs = [
    path.join(
      REPO_ROOT,
      'common',
      'autoinstallers',
      'rush-lint-staged',
      'node_modules',
      '.bin',
    ),
    path.join(
      REPO_ROOT,
      'common',
      'autoinstallers',
      'rush-commitlint',
      'node_modules',
      '.bin',
    ),
  ];

  const existing = env.PATH || env.Path || '';
  const separator = process.platform === 'win32' ? ';' : ':';
  const missing = binDirs.filter(dir => !existing.split(separator).includes(dir));

  return {
    ...env,
    PATH: [...missing, existing].filter(Boolean).join(separator),
  };
}

main();
