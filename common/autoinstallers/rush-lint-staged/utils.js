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

const os = require('os');
const path = require('path');

const { ESLint } = require('eslint');
const { RushConfiguration } = require('@microsoft/rush-lib');

const getRushConfiguration = (function () {
  let rushConfiguration = null;
  return function () {
    // eslint-disable-next-line
    return (rushConfiguration ||= RushConfiguration.loadFromDefaultLocation({
      startingFolder: process.cwd(),
    }));
  };
})();

// Get the project path where the change file is located
function withProjectFolder(changedFiles) {
  const projectFolders = [];

  try {
    const rushConfiguration = getRushConfiguration();
    const { rushJsonFolder } = rushConfiguration;
    const lookup = rushConfiguration.getProjectLookupForRoot(rushJsonFolder);

    for (const file of changedFiles) {
      const project = lookup.findChildPath(path.relative(rushJsonFolder, file));
      // Ignore items not defined in rush.json
      if (project) {
        const projectFolder = project?.projectFolder ?? rushJsonFolder;
        const packageName = project?.packageName;
        projectFolders.push({
          file,
          projectFolder,
          packageName,
        });
      }
    }
  } catch (e) {
    console.error(e);
    throw e;
  }

  return projectFolders;
}

function parsePositiveInt(value) {
  if (!value) return null;
  const parsed = Number.parseInt(value, 10);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : null;
}

function getSafeConcurrency() {
  const override = parsePositiveInt(process.env.LINT_STAGED_CONCURRENCY);
  if (override !== null) return override;
  const cpuLimit = Math.max(1, Math.min(4, os.cpus().length - 1 || 1));
  const memLimit = Math.max(
    1,
    Math.floor(os.totalmem() / (2 * 1024 * 1024 * 1024)),
  );
  return Math.min(cpuLimit, memLimit);
}

function getMaxLintPackages() {
  const override = parsePositiveInt(process.env.LINT_STAGED_MAX_PACKAGES);
  if (override !== null) return override;
  return os.totalmem() < 4 * 1024 * 1024 * 1024 ? 8 : 16;
}

async function excludeIgnoredFileList(changedFiles) {
  try {
    const grouped = new Map();
    for (const { file, projectFolder } of withProjectFolder(changedFiles)) {
      if (!grouped.has(projectFolder)) {
        grouped.set(projectFolder, []);
      }
      grouped.get(projectFolder).push(file);
    }

    const kept = [];
    for (const [projectFolder, files] of grouped.entries()) {
      const eslint = new ESLint({ cwd: projectFolder });
      for (const file of files) {
        if (!(await eslint.isPathIgnored(file))) {
          kept.push(file);
        }
      }
    }

    return kept;
  } catch (e) {
    console.error(e);
    throw e;
  }
}

async function excludeIgnoredFiles(changedFiles) {
  const kept = await excludeIgnoredFileList(changedFiles);
  return kept.join(' ');
}

// Get the project path that changed
function getChangedProjects(changedFiles) {
  const changedProjectFolders = new Set();
  const changedProjects = new Set();

  withProjectFolder(changedFiles).forEach(({ projectFolder, packageName }) => {
    if (!changedProjectFolders.has(projectFolder)) {
      changedProjectFolders.add(projectFolder);
      changedProjects.add({
        packageName,
        projectFolder,
      });
    }
  });

  return [...changedProjects];
}

const groupChangedFilesByProject = changedFiles => {
  const changedFilesMap = withProjectFolder(changedFiles);
  const result = changedFilesMap.reduce((pre, cur) => {
    pre[cur.packageName] ||= [];
    pre[cur.packageName].push(cur.file);
    return pre;
  }, {});
  return result;
};

exports.withProjectFolder = withProjectFolder;
exports.excludeIgnoredFileList = excludeIgnoredFileList;
exports.excludeIgnoredFiles = excludeIgnoredFiles;
exports.getSafeConcurrency = getSafeConcurrency;
exports.getMaxLintPackages = getMaxLintPackages;
exports.getRushConfiguration = getRushConfiguration;
exports.getChangedProjects = getChangedProjects;
exports.groupChangedFilesByProject = groupChangedFilesByProject;
