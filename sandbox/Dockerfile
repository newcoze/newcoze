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

# Standalone, stateless execution sandbox service (newcoze-sandbox).
# Intentionally contains NO .env, NO database/Redis drivers or credentials,
# and NO shared business file mounts. Can be scaled horizontally across
# multiple dedicated hosts behind any HTTP load balancer or endpoint list.

# Stage 1: Build Go sandbox daemon
FROM golang:1.27-alpine AS builder

WORKDIR /src

RUN apk add --no-cache git

COPY backend/go.mod backend/go.sum ./
ARG GOPROXY=https://proxy.golang.org,direct
ARG GOSUMDB=sum.golang.org
ENV GOPROXY=${GOPROXY} \
    GOSUMDB=${GOSUMDB}
RUN go mod download

COPY backend/pkg/sandboxproto ./pkg/sandboxproto
COPY backend/sandboxd ./sandboxd
COPY backend/cmd/sandbox ./cmd/sandbox

RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /app/newcoze-sandbox ./cmd/sandbox

# Stage 2: Isolated execution runtime (bubblewrap + Python 3 + Node.js)
FROM alpine:3.22.0

WORKDIR /app

RUN apk add --no-cache bubblewrap python3 python3-dev nodejs ca-certificates curl tzdata

ARG PIP_INDEX_URL=""
ARG PIP_TRUSTED_HOST=""
ENV PIP_INDEX_URL=${PIP_INDEX_URL} \
    PIP_TRUSTED_HOST=${PIP_TRUSTED_HOST} \
    PIP_TIMEOUT=120 \
    PIP_RETRIES=5

RUN apk add --no-cache --virtual .py-build build-base py3-pip && \
    python3 -m venv --copies --upgrade-deps /app/.venv && \
    . /app/.venv/bin/activate && \
    pip install --no-cache-dir httpx==0.29.0 numpy==2.5.5 pillow==13.0.0 pyyaml==6.0.2 openpyxl==3.1.5 && \
    apk del .py-build

COPY --from=builder /app/newcoze-sandbox /app/newcoze-sandbox

ENV PATH="/app/.venv/bin:${PATH}" \
    SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt \
    SANDBOX_LISTEN_ADDR=":9000" \
    SANDBOX_CACHE_DIR="/var/cache/newcoze-sandbox" \
    SANDBOX_WORK_ROOT="/tmp/newcoze-sandbox-runs" \
    SANDBOX_MAX_CONCURRENCY="8" \
    SANDBOX_CACHE_MAX_MB="2048"

RUN mkdir -p /var/cache/newcoze-sandbox /tmp/newcoze-sandbox-runs && \
    chmod +x /app/newcoze-sandbox

EXPOSE 9000

HEALTHCHECK --interval=10s --timeout=5s --retries=6 --start-period=5s \
  CMD curl -fsS http://127.0.0.1:9000/healthz >/dev/null || exit 1

CMD ["/app/newcoze-sandbox"]
