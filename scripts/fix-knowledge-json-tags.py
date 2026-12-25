#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
Deterministic post-processor for vanilla thriftgo v0.4.1 output of knowledge models.

What it does (idempotent, offline, zero third-party deps):
1. Scans struct field lines in backend/api/model/data/knowledge/*.go whose Go type is
   scalar `int64` or `*int64` (excludes `[]int64`, `map[...]int64`, etc.).
2. Rewrites their json struct tag to carry the `string` option:
      `json:"dataset_id"`            -> `json:"dataset_id,string"`
      `json:"parent_id,omitempty"`   -> `json:"parent_id,string,omitempty"`
   and appends matching `form` / `query` tags to match the repository's existing model style.
   Because matching is driven by the Go field's actual type `int64`, an `i32` field named `code`
   (`int32`) is NEVER touched, and repeated runs produce identical bytes.
3. Prepends the repository Apache license header to generated files that lack one.

Pure Python 3.8+ standard library. Safe to run repeatedly with identical output.
"""
import pathlib
import re
import sys

LICENSE_HEADER = """/*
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

"""

SCALAR_I64_PREFIX_RE = re.compile(r"(?:^|\s)\*?int64\s*$")
TAG_RE = re.compile(r"`([^`]*)`")


def fix_tag(tag_body: str) -> str:
    m = re.search(r'json:"([^"]+)"', tag_body)
    if not m:
        return tag_body
    jval = m.group(1)
    parts = jval.split(",")
    name = parts[0]
    opts = [p for p in parts[1:] if p and p != "string" and p != "required"]
    opts = ["string"] + opts
    new_jval = ",".join([name] + opts)
    new_tag = tag_body[: m.start()] + 'json:"' + new_jval + '"' + tag_body[m.end():]
    if 'form:"' not in new_tag:
        new_tag += ' form:"' + name + '"'
    if 'query:"' not in new_tag:
        new_tag += ' query:"' + name + '"'
    return new_tag


def process_file(path: pathlib.Path) -> bool:
    src = path.read_text(encoding="utf-8")
    out_lines = []
    in_struct = False
    for line in src.splitlines():
        stripped = line.strip()
        if stripped.startswith("type ") and stripped.endswith(" struct {"):
            in_struct = True
            out_lines.append(line)
            continue
        if in_struct and stripped == "}":
            in_struct = False
            out_lines.append(line)
            continue
        if in_struct and "`" in line:
            before_tag = line[: line.index("`")]
            if SCALAR_I64_PREFIX_RE.search(before_tag):
                line = TAG_RE.sub(lambda m: "`" + fix_tag(m.group(1)) + "`", line)
        out_lines.append(line)
    out = "\n".join(out_lines) + "\n"
    if "Licensed under the Apache License" not in out[:1200]:
        out = LICENSE_HEADER + out.lstrip()
    if out != src:
        path.write_text(out, encoding="utf-8", newline="\n")
        return True
    return False


def main() -> int:
    repo_root = pathlib.Path(__file__).resolve().parent.parent
    go_dir = repo_root / "backend" / "api" / "model" / "data" / "knowledge"
    if not go_dir.is_dir():
        print(f"ERROR: expected generated model dir missing: {go_dir}", file=sys.stderr)
        return 2
    changed = []
    for go_file in sorted(go_dir.glob("*.go")):
        if process_file(go_file):
            changed.append(go_file.name)
    print(f"fix-knowledge-json-tags: modified {len(changed)} file(s): {changed}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
