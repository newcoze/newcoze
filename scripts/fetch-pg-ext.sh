#!/usr/bin/env bash
# Copyright 2026 newcoze Authors
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VENDOR_DIR="$ROOT_DIR/docker/postgres/vendor"
mkdir -p "$VENDOR_DIR"
cd "$VENDOR_DIR"

# 默认走 gh-proxy.com 加速 GitHub release 下载（直连不稳定时会 SSL EOF）；
# 海外或直连环境可执行：GITHUB_PROXY="" bash scripts/fetch-pg-ext.sh
GITHUB_PROXY="${GITHUB_PROXY-https://gh-proxy.com/}"

fetch() {
  local out="$1" url="$2" sha="$3"
  if [ -f "$out" ] && echo "$sha  $out" | sha256sum -c - >/dev/null 2>&1; then
    echo "[skip] $out already cached and sha256 verified"
    return 0
  fi
  rm -f "$out" "$out.part"
  echo "[fetch] $out <- $url"
  curl -fL --retry 4 --retry-all-errors --connect-timeout 20 -o "$out.part" "$url"
  echo "$sha  $out.part" | sha256sum -c -
  mv "$out.part" "$out"
}

# 1. pg_textsearch v1.6.1：先钉死 zip SHA256，再解出 deb 并二次校验 deb SHA256
ZIP_NAME="pg-textsearch-v1.6.1-pg18-amd64.zip"
ZIP_SHA="752454dbdd822042320ed8476d40b1607ef5ec8b3c38dcb869828eee603a4994"
DEB_NAME="pg-textsearch-postgresql-18_1.6.1-1_amd64.deb"
DEB_SHA="d7299d65a140f9fc561c82f2b2ecbd84de5a3397636ed3344d90bdcf9cff2421"

fetch "pg-textsearch.zip" "${GITHUB_PROXY}https://github.com/timescale/pg_textsearch/releases/download/v1.6.1/${ZIP_NAME}" "$ZIP_SHA"
if ! echo "$DEB_SHA  $DEB_NAME" | sha256sum -c - >/dev/null 2>&1; then
  rm -f "$DEB_NAME"
  python3 - "$DEB_NAME" <<'PY'
import sys, zipfile
name = sys.argv[1]
with zipfile.ZipFile("pg-textsearch.zip") as z:
    matches = [n for n in z.namelist() if n.endswith(".deb")]
    assert len(matches) == 1, f"expected 1 deb in zip, got {z.namelist()}"
    open(name, "wb").write(z.read(matches[0]))
PY
fi
echo "$DEB_SHA  $DEB_NAME" | sha256sum -c -
rm -f pg-textsearch.zip

# 2. zhparser v2.3 源码（手工链接 SCWS 编译，许可证 PostgreSQL 风格）
fetch "zhparser-v2.3.tar.gz" \
  "${GITHUB_PROXY}https://github.com/amutu/zhparser/archive/refs/tags/v2.3.tar.gz" \
  "96fe19f1b72c922eab19ecfc305384381562ff840da4d3b77452e21fefe8f0d2"

# 3. SCWS 1.2.3 源码（BSD-3-Clause；官方地址是 /scws/down/ 而非 /scws/download/）
fetch "scws-1.2.3.tar.bz2" \
  "https://www.xunsearch.com/scws/down/scws-1.2.3.tar.bz2" \
  "60d50ac3dc42cff3c0b16cb1cfee47d8cb8c8baa142a58bc62854477b81f1af5"

# 4. pg_textsearch 许可证原文（随镜像分发合规）
fetch "pg_textsearch-LICENSE" \
  "${GITHUB_PROXY}https://raw.githubusercontent.com/timescale/pg_textsearch/v1.6.1/LICENSE" \
  "d33de21a123ce25b41722a5d10750984cb9c844c4d9b01add9e1b31f3ff452e5"

cat > "$VENDOR_DIR/.gitignore" <<'EOF'
*
!.gitignore
!.gitkeep
EOF
touch "$VENDOR_DIR/.gitkeep"
echo "All vendor packages ready and sha256 verified in $VENDOR_DIR"
