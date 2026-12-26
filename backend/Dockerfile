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

# Stage 1: Builder for Go application
FROM golang:1.27-alpine AS builder

WORKDIR /app

# Install build dependencies for Go
RUN apk add --no-cache git gcc libc-dev

# Copy go.mod and go.sum first to leverage Docker cache
COPY backend/go.mod backend/go.sum ./
# Override with --build-arg GOPROXY=https://goproxy.cn,direct if building in mainland China.
ARG GOPROXY=https://proxy.golang.org,direct
ARG GOSUMDB=sum.golang.org
ENV GOPROXY=${GOPROXY} \
    GOSUMDB=${GOSUMDB}
RUN go mod download

# Copy the entire backend source code
COPY backend/ ./

# Build the Go server and standalone migration CLI
RUN go build -ldflags="-s -w" -o /app/newcoze main.go && \
    go build -ldflags="-s -w" -o /app/migrate ./cmd/migrate


# Stage 2: Final image
FROM alpine:3.22.0

WORKDIR /app

# Install runtime dependencies for Go app and base for Python
# pax-utils for scanelf, python3 for running Python, python3-dev for headers/shared libs
# bind-tools for nslookup etc., file for debugging file types
RUN apk add --no-cache pax-utils python3 python3-dev bind-tools file deno curl

ENV DENO_DIR=/app/.deno
RUN deno run -A --node-modules-dir=auto jsr:@langchain/pyodide-sandbox@0.0.4 -c "print('Hello, World')"

# Install Python build dependencies, create venv, install packages, then remove build deps.
# Override PIP_INDEX_URL / PIP_TRUSTED_HOST with --build-arg if a mirror is needed.
ARG PIP_INDEX_URL=""
ARG PIP_TRUSTED_HOST=""
ENV PIP_INDEX_URL=${PIP_INDEX_URL} \
    PIP_TRUSTED_HOST=${PIP_TRUSTED_HOST} \
    PIP_TIMEOUT=120 \
    PIP_RETRIES=5
RUN apk add --no-cache --virtual .python-build-deps build-base py3-pip git && \
    python3 -m venv --copies --upgrade-deps /app/.venv && \
    . /app/.venv/bin/activate && \
    pip install --no-cache-dir urllib3==2.8.1 && \
    pip install --no-cache-dir h11==0.16.0 httpx==0.29.0 pillow==13.0.0 pdfplumber==0.11.11 python-docx==1.2.0 numpy==2.5.5 && \
    apk del .python-build-deps

# Copy the built Go binaries from the builder stage
COPY --from=builder /app/newcoze /app/newcoze
COPY --from=builder /app/migrate /app/migrate

# Copy open-source license and attribution notices (Apache-2.0 §4(a) & §4(d))
COPY LICENSE LICENSE-APACHE NOTICE /app/

# Copy Python application scripts
COPY backend/infra/document/parser/impl/builtin/parse_pdf.py /app/parse_pdf.py
COPY backend/infra/document/parser/impl/builtin/parse_docx.py /app/parse_docx.py
COPY backend/infra/coderunner/impl/script/sandbox.py /app/sandbox.py

# Copy configuration and static assets (default icons are seeded on startup)
COPY backend/conf /app/resources/conf/
COPY docker/.env.example /app/.env.example

# Set PATH to prioritize venv's binaries
ENV PATH="/app/.venv/bin:${PATH}"

# Ensure python scripts and venv executables are executable, create non-root user and data directory
RUN chmod +x /app/parse_pdf.py /app/parse_docx.py /app/newcoze /app/migrate && \
    find /app/.venv/bin -type f -exec chmod +x {} \; && \
    addgroup -S newcoze && adduser -S -G newcoze newcoze && \
    mkdir -p /data/newcoze-files && \
    chown -R newcoze:newcoze /app /data/newcoze-files

EXPOSE 8888

ENV SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt

USER newcoze

CMD ["/app/newcoze"]
