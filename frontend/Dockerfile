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

# Build stage
FROM node:24-alpine AS builder

WORKDIR /app

# Optional mirrors for mainland China builds, e.g.:
#   --build-arg ALPINE_MIRROR=mirrors.aliyun.com
#   --build-arg NPM_REGISTRY=https://registry.npmmirror.com
ARG ALPINE_MIRROR=""
ARG NPM_REGISTRY=""

RUN if [ -n "$ALPINE_MIRROR" ]; then sed -i "s/dl-cdn.alpinelinux.org/${ALPINE_MIRROR}/g" /etc/apk/repositories; fi

# Install bash git dos2unix for TypeScript compiler
RUN apk add --no-cache bash git dos2unix

RUN if [ -n "$NPM_REGISTRY" ]; then npm config set registry "$NPM_REGISTRY"; fi

# Copy rush.json from root directory first
COPY rush.json ./

# Install pinned Rush version matching rush.json
RUN npm install -g @microsoft/rush@5.182.2

# Copy the frontend source code (excluding node_modules and build artifacts)
COPY frontend/ ./frontend/

# Copy common directory for Rush
COPY common/ ./common/

# Copy scripts directory for Rush hooks
COPY scripts/ ./scripts/

# Convert line endings for shell scripts in scripts directory to Unix format
RUN find . -name "*.sh" -type f -exec dos2unix {} \;

# Install all dependencies
RUN chmod +x scripts/hooks/post-rush-install.sh && rm -rf /app/common/temp && rush install

# Use rush build to build the specific project
RUN rush build --to @newcoze/app

# Production image stage
FROM nginx:1.28-alpine

ARG ALPINE_MIRROR=""
RUN if [ -n "$ALPINE_MIRROR" ]; then sed -i "s/dl-cdn.alpinelinux.org/${ALPINE_MIRROR}/g" /etc/apk/repositories; fi
# Install necessary tools for SSL configuration
RUN apk add --no-cache bash

# Copy build artifacts and open-source notices (Apache-2.0 §4(a) & §4(d))
COPY --from=builder /app/frontend/apps/newcoze/dist /usr/share/nginx/html
COPY LICENSE LICENSE-APACHE NOTICE /usr/share/nginx/html/

EXPOSE 80

# Start nginx
CMD ["nginx", "-g", "daemon off;"]
