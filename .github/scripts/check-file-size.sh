#!/bin/bash
#
# Copyright 2025 coze-dev Authors
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#
# This file has been modified by newcoze Authors ("newcoze Modifications").
# All newcoze Modifications are Copyright 2026 newcoze Authors.
#


# Set default value
TARGET_BRANCH=${targetBranch}
CI_MODE=${CI:-false}

# Specify the pattern you want to exclude
EXCLUDE_PATTERNS=(
  '**/pnpm-lock.yaml'
  'backend/api/model/**'
  'backend/api/router/newcoze/**'
  'packages/arch/bot-api/src/auto-generate/**'
  'apps/bot-op/src/services/bam-auto-generate/**'
  'apps/prompt-platform/src/services/auto-generate/**'
  "**/lib/**"
  "**/.*/**"
  '**/__tests__/**'
  '**/__test__/**'
  "**/__mocks__/**"
  "**/__mock__/**"
  "**/*.test.*/**"
  "**/*.spec.*/**"
  "**/__snapshots__/**"
  "**/*.snap"
  '**/e2e/**'
  'common/changes/**'
  'apps/fornax/**'
  "packages/arch/semi-theme-hand01"
  "frontend/packages/arch/resources/studio-i18n-resource/src/**"
)

EXCLUDE_ARGS=()
for pattern in "${EXCLUDE_PATTERNS[@]}"; do
  EXCLUDE_ARGS+=(":(exclude)$pattern")
done

if [ "$CI_MODE" = true ]; then
  DIFF_RANGE=("origin/$TARGET_BRANCH...")
else
  DIFF_RANGE=("--cached")
fi

# The volume limit is 512KB.
size_limit=$((512))

large_files_info=$(
  git diff --name-only -z --diff-filter=AM "${DIFF_RANGE[@]}" -- "${EXCLUDE_ARGS[@]}" |
    python3 -c '
import os
import sys

size_limit = int(sys.argv[1])
data = sys.stdin.buffer.read()
files = [p.decode("utf-8", errors="surrogateescape") for p in data.split(b"\0") if p]

large = []
for f in files:
    try:
        size_kb = os.path.getsize(f) // 1024
    except OSError:
        print(f"错误: 无法获取文件 '\''{f}'\'' 的大小", file=sys.stderr)
        continue
    if size_kb > size_limit:
        large.append(f"- `{f}` ({size_kb} KB)")

if large:
    print("\n".join(large))
else:
    print(f"Checked {len(files)} staged file(s), all within {size_limit}KB limit.", file=sys.stderr)
' "$size_limit"
)

output_conclusion() {
  local conclusion="$1"
  echo "$conclusion" >check-file-size.log
  echo "::update-check-run::check-file-size.log"
}

if [ -n "$large_files_info" ]; then
  if [ "$CI_MODE" = true ]; then
    large_files_escaped=$(printf '%s' "$large_files_info" | python3 -c 'import json,sys; print(json.dumps(sys.stdin.read())[1:-1])')
    CONCLUSION="{
      \"name\": \"文件体积\",
      \"conclusion\": \"failed\",
      \"output\": {
        \"summary\": \"<h1>错误: 文件体积过大</h1> <br />  以下文件体积超过限制 (${size_limit}KB): \\n \\n $large_files_escaped  \\n \\n <br /> \"
      }
    }"
    output_conclusion "$CONCLUSION"
  else
    echo "错误: 以下文件体积超过限制 (${size_limit}KB):"
    echo "$large_files_info"
    exit 1
  fi
else
  if [ "$CI_MODE" = true ]; then
    CONCLUSION="{
      \"name\": \"文件体积\",
      \"conclusion\": \"success\",
      \"output\": {
        \"summary\": \"GOOD\"
      }
    }"
    output_conclusion "$CONCLUSION"
  fi
fi
