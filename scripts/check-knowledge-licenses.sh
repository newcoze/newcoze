#!/usr/bin/env bash
# Copyright 2026 newcoze Authors
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"
IMAGE="${1:-newcoze-postgres:pg18}"

# 1. 禁止引入 AGPL/商业受限的 pg_search 或 jieba 类扩展（扫描 docker 与 backend）
if grep -RInE "paradedb|pg_search|pg_jieba" docker/ backend/ 2>/dev/null; then
  echo "FAIL: forbidden extension reference found" >&2
  exit 1
fi

# 2. fetch-pg-ext.sh 中 5 个钉死的 SHA256 必须原样存在
for sha in \
  752454dbdd822042320ed8476d40b1607ef5ec8b3c38dcb869828eee603a4994 \
  d7299d65a140f9fc561c82f2b2ecbd84de5a3397636ed3344d90bdcf9cff2421 \
  96fe19f1b72c922eab19ecfc305384381562ff840da4d3b77452e21fefe8f0d2 \
  60d50ac3dc42cff3c0b16cb1cfee47d8cb8c8baa142a58bc62854477b81f1af5 \
  d33de21a123ce25b41722a5d10750984cb9c844c4d9b01add9e1b31f3ff452e5; do
  grep -q "$sha" scripts/fetch-pg-ext.sh || { echo "FAIL: missing pinned sha256 $sha" >&2; exit 1; }
done

# 3. Dockerfile 不得含会拉取 BuildKit 外网前端的 syntax 指令
if grep -q '^# syntax=' docker/postgres/Dockerfile; then
  echo "FAIL: Dockerfile must not declare # syntax directive" >&2
  exit 1
fi

# 4. 镜像内 3 个扩展许可证文件齐全（pgvector 自带 PostgreSQL License 文本由基础镜像 /usr/share/doc 保留）
docker run --rm --entrypoint ls "$IMAGE" \
  /usr/share/doc/newcoze-ext-licenses/zhparser-COPYRIGHT \
  /usr/share/doc/newcoze-ext-licenses/SCWS-COPYING \
  /usr/share/doc/newcoze-ext-licenses/pg_textsearch-LICENSE >/dev/null

echo "License compliance check PASSED for $IMAGE"
