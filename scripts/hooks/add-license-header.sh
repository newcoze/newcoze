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

exec python3 - <<'PYEOF'
import fnmatch
import os
import re
import stat
import subprocess
import sys
import tempfile

# Clean header for headerless upstream files (Apache-2.0 §4(c)).
LEGACY_C_HEADER = """/*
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
 */"""

LEGACY_HASH_HEADER = """#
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
#"""

# Header for upstream files modified in this fork (Apache-2.0 §4(b) + §4(c)):
# keeps the original "Copyright 2025 coze-dev Authors" notice verbatim and
# adds a prominent modification notice at the bottom of the header comment.
LEGACY_MODIFIED_C_HEADER = """/*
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
 *
 * This file has been modified by newcoze Authors ("newcoze Modifications").
 * All newcoze Modifications are Copyright 2026 newcoze Authors.
 */"""

LEGACY_MODIFIED_HASH_HEADER = """#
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
#"""

# Header for files newly created in this fork.
NEWCOZE_C_HEADER = """/*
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
 */"""

NEWCOZE_HASH_HEADER = """#
# Copyright 2026 newcoze Authors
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
#"""

FILE_EXTENSIONS = {"go", "ts", "tsx", "js", "jsx", "sh", "py"}
C_EXTENSIONS = {"go", "ts", "tsx", "js", "jsx"}
HASH_EXTENSIONS = {"sh", "py"}

EXCLUDE_PATTERNS = (
    "common/scripts/*",
    "backend/api/model/*",
    "backend/api/router/newcoze/*",
    "backend/internal/mock/*",
    "*/mock/*",
    "*/testdata/*",
    "*/gorm_gen/*",
    "*/kitex_gen/*",
    "*.gen.go",
    "*/gen.go",
    "*_mock.go",
)

NEWCOZE_NOTICE_RE = re.compile(r"newcoze Authors|newcoze Modifications")
ANY_LICENSE_RE = re.compile(
    r"Copyright\s+(?:\(c\)\s+)?[0-9]{4}|SPDX-License-Identifier:|Licensed under the Apache License",
    re.IGNORECASE,
)

BATCH_SIZE = 500
VERBOSE = os.environ.get("VERBOSE") == "1"
ADD_MOD_NOTICE = os.environ.get("ADD_MOD_NOTICE") == "1"


def get_ext(path: str) -> str:
    _, ext = os.path.splitext(path)
    return ext[1:] if ext.startswith(".") else ext


def should_process_file(path: str) -> bool:
    ext = get_ext(path)
    if ext not in FILE_EXTENSIONS:
        return False
    for pattern in EXCLUDE_PATTERNS:
        if fnmatch.fnmatch(path, pattern):
            return False
    return True


def parse_staged_entries() -> list[tuple[str, bool]]:
    proc = subprocess.run(
        ["git", "diff", "--cached", "--name-status", "-z", "-M", "--diff-filter=ACMR"],
        capture_output=True,
        check=True,
    )
    raw = proc.stdout
    if not raw:
        return []

    tokens = raw.split(b"\0")
    entries: list[tuple[str, bool]] = []
    i = 0
    total = len(tokens)
    while i < total:
        status_b = tokens[i]
        if not status_b:
            i += 1
            continue
        status = status_b.decode("utf-8", errors="surrogateescape")
        i += 1
        if status.startswith(("R", "C")):
            if i + 1 >= total:
                break
            # old_path = tokens[i]
            new_path = tokens[i + 1].decode("utf-8", errors="surrogateescape")
            i += 2
            # Skip pure renames (100% similarity, no content modification)
            if status == "R100":
                continue
            entries.append((new_path, False))
        else:
            if i >= total:
                break
            path = tokens[i].decode("utf-8", errors="surrogateescape")
            i += 1
            entries.append((path, status == "A"))
    return entries


def append_modification_notice(content: str, ext: str) -> str | None:
    if ext in C_EXTENSIONS:
        marker = " * limitations under the License.\n */"
        replacement = (
            " * limitations under the License.\n"
            " *\n"
            ' * This file has been modified by newcoze Authors ("newcoze Modifications").\n'
            " * All newcoze Modifications are Copyright 2026 newcoze Authors.\n"
            " */"
        )
        if marker in content:
            return content.replace(marker, replacement, 1)
        return None
    if ext in HASH_EXTENSIONS:
        marker = "# limitations under the License.\n#"
        replacement = (
            "# limitations under the License.\n"
            "#\n"
            '# This file has been modified by newcoze Authors ("newcoze Modifications").\n'
            "# All newcoze Modifications are Copyright 2026 newcoze Authors.\n"
            "#"
        )
        if marker in content:
            return content.replace(marker, replacement, 1)
        marker2 = "# limitations under the License.\n"
        if marker2 in content:
            return content.replace(
                marker2,
                "# limitations under the License.\n"
                "#\n"
                '# This file has been modified by newcoze Authors ("newcoze Modifications").\n'
                "# All newcoze Modifications are Copyright 2026 newcoze Authors.\n",
                1,
            )
        return None
    return None


def prepend_license_header(content: str, ext: str, is_added: bool) -> str:
    if ext in C_EXTENSIONS:
        if is_added:
            header = NEWCOZE_C_HEADER
        else:
            header = LEGACY_MODIFIED_C_HEADER if ADD_MOD_NOTICE else LEGACY_C_HEADER
        return f"{header}\n\n{content}"

    if is_added:
        header = NEWCOZE_HASH_HEADER
    else:
        header = LEGACY_MODIFIED_HASH_HEADER if ADD_MOD_NOTICE else LEGACY_HASH_HEADER
    if content.startswith("#!"):
        newline_idx = content.find("\n")
        if newline_idx != -1:
            shebang = content[: newline_idx + 1]
            rest = content[newline_idx + 1 :]
            return f"{shebang}{header}\n\n{rest}"
        return f"{content}\n{header}\n"
    return f"{header}\n\n{content}"


def write_preserving_mode(path: str, content: str) -> None:
    mode = stat.S_IMODE(os.stat(path).st_mode)
    directory = os.path.dirname(path) or "."
    fd, tmp_path = tempfile.mkstemp(dir=directory, prefix=".license-tmp-")
    try:
        with os.fdopen(fd, "w", encoding="utf-8", newline="") as f:
            f.write(content)
        os.chmod(tmp_path, mode)
        os.replace(tmp_path, path)
    except Exception:
        try:
            os.unlink(tmp_path)
        except OSError:
            pass
        raise


def main() -> int:
    entries = parse_staged_entries()
    if not entries:
        print("No staged files to process")
        return 0

    candidates = [
        (path, is_added)
        for path, is_added in entries
        if should_process_file(path) and os.path.isfile(path) and not os.path.islink(path)
    ]

    if not candidates:
        print("No staged source files require license header checks.")
        return 0

    print(f"Checking license headers for {len(candidates)} staged file(s)...")

    modified_files: list[str] = []
    warnings = 0

    for path, is_added in candidates:
        if VERBOSE:
            print(f"Checking: {path}")

        try:
            with open(path, "r", encoding="utf-8", newline="") as f:
                content = f.read()
        except UnicodeDecodeError:
            print(f"  ! Skipping non-UTF-8 file: {path}")
            warnings += 1
            continue

        top_lines = "".join(content.splitlines(keepends=True)[:30])
        ext = get_ext(path)

        has_coze_dev = "Copyright 2025 coze-dev Authors" in top_lines
        has_newcoze = bool(NEWCOZE_NOTICE_RE.search(top_lines))
        has_any_license = bool(ANY_LICENSE_RE.search(top_lines))

        if has_coze_dev:
            if not ADD_MOD_NOTICE or has_newcoze:
                if VERBOSE:
                    print("  ✓ License header preserved")
                continue
            updated = append_modification_notice(content, ext)
            if updated is None:
                print(
                    f"  ! Could not auto-append modification notice (non-standard header): {path}"
                )
                warnings += 1
                continue
            write_preserving_mode(path, updated)
            modified_files.append(path)
            print(f"  + Added Apache-2.0 §4(b) modification notice: {path}")
        elif has_any_license:
            if VERBOSE:
                print("  ✓ Existing license header preserved")
            continue
        else:
            updated = prepend_license_header(content, ext, is_added)
            write_preserving_mode(path, updated)
            modified_files.append(path)
            kind = "new" if is_added else "legacy"
            print(f"  + Added license header ({kind}): {path}")

    if modified_files:
        for i in range(0, len(modified_files), BATCH_SIZE):
            batch = modified_files[i : i + BATCH_SIZE]
            subprocess.run(["git", "add", "--", *batch], check=True)
        print(
            f"\nUpdated license headers in {len(modified_files)} file(s) and re-staged them for commit."
        )
    else:
        print("\nAll staged files already have proper license headers.")

    if warnings > 0:
        print(f"Warnings: {warnings} file(s) skipped.")

    return 0


if __name__ == "__main__":
    sys.exit(main())
PYEOF
