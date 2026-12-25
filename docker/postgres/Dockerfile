# 不写 # syntax=docker/dockerfile:1：该指令会强制 BuildKit 联网拉取 docker.io/docker/dockerfile 前端，
# 内网/国内部署机无法访问 registry-1.docker.io 时会在第 0 步超时失败；本文件仅用标准 Dockerfile 语法，内置解析器即可。
# Newcoze PostgreSQL 18 image: pgvector (builtin) + pg_textsearch 1.6.1 + zhparser 2.3 (SCWS 1.2.3)
# Licenses: pgvector / pg_textsearch = PostgreSQL License; zhparser = PostgreSQL-style license; SCWS = BSD-3-Clause.
# 构建前先在仓库根目录运行：bash scripts/fetch-pg-ext.sh

FROM pgvector/pgvector:pg18 AS builder
USER root

# 可选：--build-arg APT_MIRROR=mirrors.aliyun.com 加速 Debian 源（可传裸主机名或带 http(s):// 前缀，均只取主机名）。
# 只替换主机名、保留 sources 原有 http:// scheme：deb822 的 URIs 必须带协议，且安装 ca-certificates 前走 http 避免证书校验失败。
ARG APT_MIRROR=""
RUN set -eux; \
    if [ -n "$APT_MIRROR" ]; then \
      mirror_host="$(echo "$APT_MIRROR" | sed -e 's|^https\?://||' -e 's|/.*$||')"; \
      sed -i "s|deb.debian.org|$mirror_host|g; s|security.debian.org|$mirror_host|g" \
        /etc/apt/sources.list /etc/apt/sources.list.d/*.sources /etc/apt/sources.list.d/*.list 2>/dev/null || true; \
    fi; \
    apt-get update; \
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      ca-certificates build-essential bzip2 xz-utils postgresql-server-dev-18; \
    rm -rf /var/lib/apt/lists/*

COPY vendor/ /tmp/vendor/

# 1) 解压预编译 pg_textsearch deb（不用 dpkg -i，避免 Depends: timescaledb-2-postgresql-18 | postgresql-18 检查失败；
#    已实测 ldd 仅需 libc.so.6，解包后与 pgvector 源码安装的 PG 18.7 完全兼容）
# 2) 源码编译 SCWS 1.2.3 到 /usr/local
# 3) 用 PGDG postgresql-server-dev-18 提供的 pg_config 与头文件编译 zhparser 2.3（含词典与扩展 SQL）
RUN set -eux; \
    mkdir -p /tmp/stage /tmp/build; \
    dpkg -x /tmp/vendor/pg-textsearch-postgresql-18_1.6.1-1_amd64.deb /tmp/stage; \
    cd /tmp/build; \
    tar -xjf /tmp/vendor/scws-1.2.3.tar.bz2; \
    cd scws-1.2.3; \
    ./configure --prefix=/usr/local --disable-dependency-tracking; \
    make -j"$(nproc)"; \
    make DESTDIR=/tmp/stage install; \
    cd /tmp/build; \
    tar -xzf /tmp/vendor/zhparser-v2.3.tar.gz; \
    cd zhparser-2.3; \
    # 注意：SCWS 安装在 /tmp/stage 暂存目录而非 builder 根目录，编译 zhparser 时 -I/-L 必须指向 /tmp/stage，
    # 运行时链接路径用 -Wl,-rpath,/usr/local/lib（最终镜像 COPY /tmp/stage/ / 后 libscws.so 位于 /usr/local/lib）。
    PG_CONFIG_BIN="$(command -v pg_config)"; \
    make PG_CONFIG="$PG_CONFIG_BIN" \
      PG_CPPFLAGS="-I/tmp/stage/usr/local/include/scws" \
      SHLIB_LINK="-L/tmp/stage/usr/local/lib -lscws -Wl,-rpath,/usr/local/lib -lm" \
      -j"$(nproc)"; \
    make PG_CONFIG="$PG_CONFIG_BIN" \
      PG_CPPFLAGS="-I/tmp/stage/usr/local/include/scws" \
      SHLIB_LINK="-L/tmp/stage/usr/local/lib -lscws -Wl,-rpath,/usr/local/lib -lm" \
      DESTDIR=/tmp/stage install; \
    mkdir -p /tmp/stage/usr/share/doc/newcoze-ext-licenses; \
    cp COPYING /tmp/stage/usr/share/doc/newcoze-ext-licenses/zhparser-COPYRIGHT 2>/dev/null || cp COPYRIGHT /tmp/stage/usr/share/doc/newcoze-ext-licenses/zhparser-COPYRIGHT; \
    cp /tmp/build/scws-1.2.3/COPYING /tmp/stage/usr/share/doc/newcoze-ext-licenses/SCWS-COPYING; \
    cp /tmp/vendor/pg_textsearch-LICENSE /tmp/stage/usr/share/doc/newcoze-ext-licenses/pg_textsearch-LICENSE; \
    test -f /tmp/stage/usr/lib/postgresql/18/lib/zhparser.so; \
    test -f /tmp/stage/usr/lib/postgresql/18/lib/pg_textsearch.so; \
    test -f /tmp/stage/usr/local/lib/libscws.so.1.1.0; \
    ls /tmp/stage/usr/share/postgresql/18/tsearch_data/dict.utf8.xdb; \
    ls /tmp/stage/usr/share/postgresql/18/extension/zhparser*.sql; \
    ls /tmp/stage/usr/share/postgresql/18/extension/pg_textsearch*.sql

FROM pgvector/pgvector:pg18
USER root
COPY --from=builder /tmp/stage/ /
RUN ldconfig
