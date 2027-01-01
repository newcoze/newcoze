<div align="center">

<img src="frontend/packages/components/bot-icons/src/assets/icons/icon_newcoze_logo.svg" alt="Newcoze Logo" width="76" height="76" />

# Newcoze

**Low-Code AI Application Orchestration and Open Platform for Enterprises**

<p>
  <img alt="License" src="https://img.shields.io/badge/license-Apache%202.0-2B5CFF.svg">
  <img alt="Go Version" src="https://img.shields.io/badge/Go-1.27.3-2B5CFF.svg">
  <img alt="Node Version" src="https://img.shields.io/badge/Node.js-24-2B5CFF.svg">
  <img alt="Infra" src="https://img.shields.io/badge/Infra-PostgreSQL%2018%20%2B%20Redis%207-2B5CFF.svg">
</p>

[中文](./README.md) | English

</div>

## Overview

**Newcoze** is an enterprise AI application development and runtime platform deeply refactored and evolved from the Apache-2.0 open-source project [Coze Studio](https://github.com/coze-dev/coze-studio).

- **Low-code Studio orchestration**: Build and version workflows, chatflows, knowledge bases, MCP tools, Skills, file libraries (FileBox), and external database connections in a workspace-isolated web console.
- **Minimal infrastructure**: Runtime infrastructure is consolidated into **PostgreSQL 18 + Redis 7**. Vector indexes, Chinese full-text search (BM25), async task queues, and distributed ID segments all run inside PostgreSQL — no Elasticsearch, Milvus, MinIO, NSQ/Kafka, or Etcd required.
- **Stable OpenAPI v1 contract**: Exposes 12 `/v1/*` endpoints secured by workspace-scoped API keys (`sk-...`) with granular scopes, backed by official SDKs in five languages (Python, JavaScript/TypeScript, Go, Java, C) and an MCP Server.

> **Documentation site status**: The official documentation site is planned for Cloudflare Pages at `https://docs.newcoze.com/` (Chinese default) and `https://docs.newcoze.com/en/` (English). **The domain is currently reserved/planned and is not yet deployed.** The deep links below will work once it goes live. The authoritative OpenAPI spec in this repository is [`docs/openapi.yaml`](./docs/openapi.yaml).

## Current Feature Modules

### Core Business Modules (actually present in the current Web UI)

| Module | Current capabilities |
| --- | --- |
| **Workflows** | Visual node orchestration, version publishing, sync/async/streaming execution, human-in-the-loop interrupt & resume (question/input nodes), run history and debug traces |
| **Chatflows** | Conversational orchestration mode with multi-turn memory via `conversation_id` and `section_id`, SSE streaming replies, and context reset |
| **Knowledge (Datasets)** | Built-in and external knowledge bases; version publishing, quality gates, retrieval testing; semantic (vector), full-text, and hybrid search with optional Rerank and version pinning |
| **MCP** | Connect remote MCP servers (Streamable HTTP / SSE) and discover/test tools in the console for use in orchestrations |
| **Skills** | Versioned `SKILL.md` skill packages — packaging, publishing, and mounting |
| **FileBox (File Library)** | Centralized file asset management, mountable read-only into Agents/sandboxes (downloaded via HMAC-signed URLs) |
| **Databases** | Connect external **PostgreSQL / MySQL / SQL Server / Oracle** databases with table CRUD and guarded custom SQL queries |

> **Difference from older READMEs**: The current UI does **not** include standalone Bot (bot store / single-bot app) pages, a Prompt marketplace, or a Plugin marketplace page. References to those pages in legacy Coze Studio READMEs are outdated — refer to the actual console menus.

### Admin Console (`/admin`)

Business and security settings are configured visually in the Admin Console and persisted in PostgreSQL (secrets are encrypted with `CONFIG_ENCRYPT_KEY`):

- **Workspaces**: Create workspaces and manage members/resource ownership.
- **Users**: Manage platform users (self-registration is disabled by default; admins create users and assign workspaces).
- **API Keys**: Create, disable, and revoke workspace API keys; configure expiry and scopes.
- **Models** (`/admin/models`): Model groups and underlying LLM models (provider API keys, connection settings).
- **Knowledge Retrieval** (`/admin/knowledge`): Embedding models and Rerank models.
- **Object Storage** (`/admin/storage`): `localfs` shared file storage by default (auto-generates an HMAC secret on first boot), or S3.
- **Security Settings**: Security and access-control settings.
- **Code Sandbox** (`/admin/sandbox`): Sandbox cluster endpoints, concurrency, timeouts, memory, and network policies.
- **System Settings** (`/admin/system`): Server host, docs URL, default locale, session TTL, cookie attributes, CORS allowlist, outbound SSRF policy, and external database allowlist.

## Tech Stack and Architecture

- **Backend**: Go `1.27.3` (`backend/go.mod`); Docker image builds on `golang:1.27-alpine`.
- **Frontend**: React / TypeScript SPA; Node.js `24` (`.nvmrc` is `24`, `frontend/Dockerfile` uses `node:24-alpine`, `rush.json` declares `nodeSupportedVersionRange: ">=21"`), Rush `5.182.2`, pnpm `12.29.0`.
- **Infrastructure**: Docker only (with `docker compose` v2). Linux hosts or Windows with the WSL2 backend are recommended (the code sandbox relies on Linux `bubblewrap` isolation).

### Docker Compose Topology (6 services)

| Compose service | Image / build | Ports, networks & storage | Role |
| --- | --- | --- | --- |
| `postgres` | Built locally `newcoze-postgres:pg18` (based on `pgvector/pgvector:pg18` + extensions below) | Internal `newcoze-network` only; bind mount `./data/postgres` relative to `docker/` (i.e. host `docker/data/postgres`) | Business data, vectors (`vector`), trigram search (`pg_trgm`), Chinese segmentation & BM25 full-text search (`zhparser` + `pg_textsearch`, config `public.nc_zh`), task queue (`sys_event_queue`), and ID segments (`sys_id_segment`) |
| `redis` | `redis:7.4-alpine` | Internal `newcoze-network` only; bind mount `./data/redis` | Runtime cache, sessions, workflow checkpoints, and signal store; AOF enabled; optional `REDIS_PASSWORD` |
| `migrate` | Built locally `newcoze-server:local` | `newcoze-network` | **One-shot migration job** (`restart: "no"`). Runs idempotent, advisory-locked schema migrations once PostgreSQL is healthy, then exits (`Exited (0)` is normal) |
| `newcoze-server` | Built locally `newcoze-server:local` | Listens on `:8888` inside containers; attached to both `newcoze-network` and `newcoze-sandbox-network`; mounts named volume `newcoze-files:/data/newcoze-files`; **no direct host port mapping** | Go backend API server. Starts after `postgres` (healthy), `redis` (healthy), and `migrate` (completed successfully) |
| `newcoze-sandbox` | Built locally `newcoze-sandbox:local` | **Only** on isolated `newcoze-sandbox-network` (`:9000`); **no `.env` or business files mounted**, cannot reach PostgreSQL/Redis | Standalone, stateless code & skill script sandbox (bubblewrap + Python + Node.js) using `SYS_ADMIN` and a dedicated tmpfs mount; horizontally scalable |
| `newcoze-web` | Built locally `newcoze-web:local` | `${WEB_LISTEN_ADDR:-127.0.0.1:8888}:80` (nginx) | Frontend SPA + API reverse proxy. **All external traffic enters through this mapping**; nginx proxies API requests to `newcoze-server:8888` |

PostgreSQL extensions and schema objects are initialized via `docker/postgres/Dockerfile` and `docker/volumes/postgres/*.sql`:

- `vector` (pgvector HNSW indexes), `pg_trgm`
- `zhparser` (SCWS Chinese tokenizer) + `pg_textsearch` (BM25 ranking, Chinese text search config `nc_zh`)
- `sys_event_queue`: multi-instance-safe async task queue built on `SKIP LOCKED` (with lease timeouts and `LISTEN/NOTIFY` notifications)
- `sys_id_segment`: Leaf segment-based distributed ID generation

## Quickstart (Docker Compose)

### 1. Prerequisites

- **Hardware**: Minimum **2 vCPU / 4 GB RAM** (frontend build scripts automatically switch to low-memory settings on <=4 GB machines). For production, **>= 4 vCPU / 8 GB RAM** is recommended. Reserve at least 20 GB disk for images and data.
- **Software**: Docker Engine / Docker Desktop (with `docker compose` and BuildKit), Git, and `bash` (native on Linux/macOS; WSL2 recommended on Windows). `openssl` is recommended for generating secrets.

### 2. Clone the Repository

```bash
git clone https://github.com/newcoze/newcoze.git
cd newcoze
```

### 3. Configure `docker/.env`

The example file is located at **`docker/.env.example`** (there is **no** `.env.example` at the repository root). Copy it to **`docker/.env`**:

```bash
# Linux / macOS / WSL
cp docker/.env.example docker/.env
```

```powershell
# Windows PowerShell
Copy-Item docker/.env.example docker/.env
```

Edit `docker/.env` and review these settings:

| Variable | Default | Notes |
| --- | --- | --- |
| `CONFIG_ENCRYPT_KEY` | `CHANGE_ME_...` (placeholder) | **Required — must change for real deployments.** 32-byte master key encrypting secrets in PostgreSQL (LLM API keys, storage secrets, etc.). Generate with `openssl rand -hex 32`. **Back it up safely**: if lost or rotated without fallback keys, previously encrypted settings cannot be decrypted. |
| `POSTGRES_PASSWORD` | `newcoze123` | PostgreSQL password. Set a strong password. After first initialization it is persisted in the PG data directory — later edits to `.env` must match the database password (or be applied on a fresh data directory). |
| `WEB_LISTEN_ADDR` | `127.0.0.1:8888` | Host listen address/port for `newcoze-web`. **Defaults to loopback `127.0.0.1` only, so remote machines cannot reach it!** Set `WEB_LISTEN_ADDR="0.0.0.0:8888"` for LAN/remote access (or front it with a reverse proxy and firewall rules). Access URL becomes `http://<host-ip>:8888`. |
| `INIT_ADMIN_EMAIL` | `admin@newcoze.local` | Initial admin email. Created once only when the `user` table is empty. |
| `INIT_ADMIN_PASSWORD` | empty | Initial admin password. **If left empty, a random 16-character password is generated on first boot and logged once.** Only applies on empty-DB initialization — changing it later in `.env` does not reset existing passwords. |
| `SANDBOX_AUTH_TOKEN` | empty | Optional shared Bearer token between `newcoze-server` and `newcoze-sandbox`. Recommended in production. |

Generate `CONFIG_ENCRYPT_KEY`:

```bash
openssl rand -hex 32
```

Optional build mirror for mainland China networks: set `PG_APT_MIRROR=mirrors.aliyun.com` in `docker/.env` to replace the apt mirror hostname during the PostgreSQL image build.

> Model API keys, Embedding/Rerank settings, and storage secrets are **not** stored in `.env` — configure them in `/admin` after the stack starts.

### 4. Fetch PostgreSQL Extension Vendor Packages (Required Before First Build)

`docker/postgres/Dockerfile` runs `COPY vendor/` and installs extension packages that are **not** committed to Git. Download and verify them before building:

```bash
bash scripts/fetch-pg-ext.sh
```

- Downloads `pg_textsearch` v1.6.1, `zhparser` v2.3 (with SCWS 1.2.3), and their licenses into `docker/postgres/vendor/` with SHA256 verification. Already-cached files that pass verification are skipped.
- By default it uses `https://gh-proxy.com/` to accelerate GitHub Release downloads. For networks with direct GitHub access:
  ```bash
  GITHUB_PROXY="" bash scripts/fetch-pg-ext.sh
  ```
- **CPU architecture note**: The prebuilt `pg_textsearch` `.deb` fetched by the script is **`amd64`** only. On ARM64 hosts (e.g., Apple Silicon), either build/run under amd64 emulation (e.g. `export DOCKER_DEFAULT_PLATFORM=linux/amd64`) or supply matching-architecture vendor packages yourself.

### 5. Build and Start the Stack

#### Option A: Using Make (recommended)

```bash
make web
```

`make web`:
1. Creates `docker/.env` from `docker/.env.example` if missing (`make env`).
2. Runs `docker compose -f docker/docker-compose.yml --env-file ./docker/.env up -d --build` — including **both `--env-file` and `--build`**.

#### Option B: Direct `docker compose`

Because the compose file lives inside `docker/`, running from the repository root **requires `--env-file docker/.env`**:

```bash
docker compose -f docker/docker-compose.yml --env-file docker/.env up -d --build
```

Or change into `docker/` first (where `.env` sits next to the compose file):

```bash
cd docker
docker compose --env-file .env up -d --build
```

> **Why bare `docker compose -f docker/docker-compose.yml up` fails or misbehaves**:
> - Compose resolves `${VAR}` interpolations from `.env` in your **current working directory** by default, so from the repo root it ignores `docker/.env` and falls back to defaults for `POSTGRES_PASSWORD`, `WEB_LISTEN_ADDR`, `SANDBOX_AUTH_TOKEN`, etc.
> - Without `--build`, the locally built images (`newcoze-server:local`, `newcoze-web:local`, `newcoze-postgres:pg18`, `newcoze-sandbox:local`) do not exist yet.
> - The current `Makefile` has **no `make up` target** (run `make help` to list targets: use `make web` to start, `make down` to stop).

### 6. Verify and Log In

```bash
# Check service status (migrate showing Exited (0) means migrations succeeded)
docker compose -f docker/docker-compose.yml --env-file docker/.env ps

# Follow backend logs (if INIT_ADMIN_PASSWORD was left empty, the generated password appears here on first boot)
docker compose -f docker/docker-compose.yml --env-file docker/.env logs -f newcoze-server
```

Open `http://localhost:8888` (or the address/port in `WEB_LISTEN_ADDR`) in a browser and sign in with `INIT_ADMIN_EMAIL` and `INIT_ADMIN_PASSWORD`.

Recommended first-time setup:

1. `/admin/models`: Add and configure at least one LLM (and model group).
2. `/admin/knowledge`: Configure an Embedding model (required for knowledge bases) and optionally a Rerank model.
3. Create and test a workflow or chatflow in your target workspace, then click **Publish** (OpenAPI can only call published versions).
4. `/admin/api-keys`: Create a workspace API key (`sk-...`) for that workspace.

### Day-to-Day Operations and Data Safety

```bash
# Stop and remove containers (keeps docker/data and named volumes intact)
make down
# Equivalent to:
docker compose -f docker/docker-compose.yml --env-file docker/.env down

# Rebuild and update after pulling new code
make web
```

- **Where data lives**: `docker/data/postgres` (PostgreSQL), `docker/data/redis` (Redis AOF), and Docker named volume `newcoze-files` (business files in `localfs` mode). Back these up regularly along with `CONFIG_ENCRYPT_KEY` from `.env`.
- **DANGER — `make clean` deletes all local database data**: `make clean` runs `down` and then **`rm -rf ./docker/data`**, **permanently deleting all local PostgreSQL and Redis data**. Only use it when you intentionally want to wipe and reset a local environment — never on production or machines holding important data.

## Local Source Development

For debugging the Go backend or frontend directly on your machine, install:

- **Go `1.27.3`** (matching `backend/go.mod`)
- **Node.js `24`** and Rush `5.182.2` (`rush.json` pins pnpm `12.29.0`, which Rush manages automatically)
- Reachable **PostgreSQL 18 (with the extensions above)** and **Redis 7**, plus optionally a local sandbox service

From the repository root:

```bash
# 1. Prepare docker/.env (note: POSTGRES_HOST / REDIS_ADDR default to compose service names
#    "postgres" / "redis"; change them to reachable host addresses such as "127.0.0.1" with mapped ports)
make env

# 2. Build frontend assets (Rush build of @newcoze/app; copies bundle into bin/resources/static and backend/static)
make fe

# 3. Run database migrations (loads docker/.env, then runs `cd backend && go run ./cmd/migrate`)
make migrate

# 4. Build and start the backend server (runs `make fe` first if static assets are missing)
make server
```

Other useful Make targets (see `Makefile` and `make help`):

- `make build_server`: Build the backend binary only (`scripts/setup/server.sh`) without starting it.
- `make python`: Run `scripts/setup/python.sh` to set up the Python environment.
- `cd backend && go run ./cmd/migrate`: Run migrations directly (export env vars first, e.g. `set -a && . ./docker/.env && set +a`).

## OpenAPI v1 and Ecosystem

### Authentication and Scopes

OpenAPI authenticates with a workspace-bound API key:

```http
Authorization: Bearer sk-your-api-key
```

- **Base URL**: `NEWCOZE_API_BASE=http://localhost:8888` (SDKs append `/v1/...` themselves — **do not** include `/v1` in the base URL).
- **Published resources only**: Workflows/chatflows must be published (drafts return HTTP 400 and do not appear in `workflows.list`). Built-in datasets must be enabled with at least one published version; external datasets use version `external`. Passing `version = "draft"` is rejected.
- **API boundary**: OpenAPI and the SDKs cover only the 12 `/v1/*` endpoints below. Studio's internal `/api/*` endpoints use browser session cookies and are not part of OpenAPI — they do not accept `sk-` API keys.

| Scope | Endpoints covered |
| --- | --- |
| `workflows:read` | Workflow/chatflow list, detail, and run histories (`run_histories`) |
| `workflows:run` | Run, stream run, resume, stream resume, chat, clear chat context |
| `datasets:read` | Dataset list and dataset version list (**does NOT include retrieval**) |
| `datasets:retrieve` | Dataset retrieval (`/v1/datasets/retrieval`) — **independent of `datasets:read`** |
| `*` (`["*"]`) | All of the above (wildcard) |

> Least-privilege note: The current Admin Console "create API key" dialog does not expose a scope selector, so keys created there default to `["*"]`. For restricted keys with least privilege, create them via the admin API with explicit `scopes` (e.g. `"scopes": ["workflows:read", "workflows:run"]`).

### The 12 OpenAPI Endpoints

| # | Method | Path | Scope |
| --- | --- | --- | --- |
| 1 | `GET` | `/v1/workflows` | `workflows:read` |
| 2 | `GET` | `/v1/workflows/{workflow_id}` | `workflows:read` |
| 3 | `POST` | `/v1/workflows/run` | `workflows:run` |
| 4 | `POST` | `/v1/workflows/stream_run` | `workflows:run` |
| 5 | `POST` | `/v1/workflows/resume` | `workflows:run` |
| 6 | `POST` | `/v1/workflows/stream_resume` | `workflows:run` |
| 7 | `GET` | `/v1/workflows/{workflow_id}/run_histories/{execute_id}` (note `{workflow_id}` in path) | `workflows:read` |
| 8 | `POST` | `/v1/workflows/chat` (**always SSE**; request body has **no** `stream` field) | `workflows:run` |
| 9 | `POST` | `/v1/workflows/chat/clear` | `workflows:run` |
| 10 | `GET` | `/v1/datasets` | `datasets:read` |
| 11 | `POST` | `/v1/datasets/retrieval` | `datasets:retrieve` |
| 12 | `GET` | `/v1/datasets/{dataset_id}/versions` | `datasets:read` |

Key contract details:

- **Non-stream `data` is a JSON string**: `POST /v1/workflows/run` and `/resume` return the top-level envelope `{ code, msg, data, execute_id, debug_url, usage, ... }`, where `data` is a JSON-encoded **string** (e.g. `"{\"output\":\"...\"}"`) that must be parsed a second time.
- **HTTP 200 can still be a business failure**: Node-level execution failures return HTTP 200 with `code = 305000002` (or an in-stream `Error` / `error` SSE event). Always check `code` (official SDKs raise/return errors by default), and record `logid` (`X-Log-ID` header or `detail.logid`) for troubleshooting.
- **Resume request body**: `/v1/workflows/resume` and `/stream_resume` require `workflow_id`, `event_id` (from `interrupt_data.event_id`), `resume_data` (string — pass a JSON object string such as `"{\"reason\":\"device not charging\"}"` for input nodes), and `interrupt_type` (integer, e.g. `5` for input interrupt, `2` for question interrupt).

### Quick Verification with curl

Assuming default port mapping on `localhost:8888` (adjust if you changed `WEB_LISTEN_ADDR`):

```bash
export NEWCOZE_API_BASE="http://localhost:8888"
export NEWCOZE_API_TOKEN="sk-your-api-key"
export WORKFLOW_ID="your-published-workflow-id"

# 1. List published workflows
curl -sS "$NEWCOZE_API_BASE/v1/workflows?page_num=1&page_size=10" \
  -H "Authorization: Bearer $NEWCOZE_API_TOKEN"

# 2. Run a workflow synchronously (parameters keys must match Start node variables)
curl -sS -X POST "$NEWCOZE_API_BASE/v1/workflows/run" \
  -H "Authorization: Bearer $NEWCOZE_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"workflow_id\":\"$WORKFLOW_ID\",\"parameters\":{\"query\":\"What is the headphone warranty?\"}}"

# 3. Stream-run a workflow (SSE)
curl -N -sS -X POST "$NEWCOZE_API_BASE/v1/workflows/stream_run" \
  -H "Authorization: Bearer $NEWCOZE_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"workflow_id\":\"$WORKFLOW_ID\",\"parameters\":{\"query\":\"What is the headphone warranty?\"}}"

# 4. Resume an interrupted workflow (resume_data is a string)
curl -sS -X POST "$NEWCOZE_API_BASE/v1/workflows/resume" \
  -H "Authorization: Bearer $NEWCOZE_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"workflow_id":"your-published-workflow-id","event_id":"interrupted-event-id","resume_data":"{\"reason\":\"not charging\"}","interrupt_type":5}'

# 5. Chat with a chatflow (always SSE; chatflow ID only)
curl -N -sS -X POST "$NEWCOZE_API_BASE/v1/workflows/chat" \
  -H "Authorization: Bearer $NEWCOZE_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"workflow_id":"your-published-chatflow-id","message":{"content":"Hello","content_type":"text"}}'

# 6. Retrieve from a dataset (nested retrieval_setting + datasets:retrieve scope)
curl -sS -X POST "$NEWCOZE_API_BASE/v1/datasets/retrieval" \
  -H "Authorization: Bearer $NEWCOZE_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"knowledge_id":"your-dataset-id","query":"warranty policy","retrieval_setting":{"top_k":3,"score_threshold":0},"search_type":"semantic"}'
```

Retrieval gotchas: The server only reads `retrieval_setting.top_k` and `retrieval_setting.score_threshold` — top-level `top_k` in raw JSON is silently ignored. With explicit `search_type: "hybrid"`, `score_threshold` must be `0` unless `enable_rerank` is `true`.

### Official SDKs and MCP Server

> **Package registry status (important)**: None of the SDKs or the MCP Server are published to public package registries yet (verified: npm `@newcoze/api`, PyPI `newcoze` and `newcoze-mcp-server`, and Maven Central `com.newcoze:newcoze-api` all return 404). All GitHub repositories below are public (default branch `main`, no Git tags yet). Install from source as described in each repository's README; registry publication is planned for a future release.

| Language / Component | Package / Coordinate | Repository | Install summary | Docs (planned domain, active once deployed) |
| --- | --- | --- | --- | --- |
| Python | `newcoze` 1.0.0 | [newcoze-py](https://github.com/newcoze/newcoze-py) | `pip install git+https://github.com/newcoze/newcoze-py.git` | [English](https://docs.newcoze.com/en/sdk/python/quickstart) / [中文](https://docs.newcoze.com/sdk/python/quickstart) |
| JavaScript / TypeScript | `@newcoze/api` 1.0.0 | [newcoze-js](https://github.com/newcoze/newcoze-js) | Clone, `npm install && npm run build`, then install via `npm pack` or `--install-links` | [English](https://docs.newcoze.com/en/sdk/js/quickstart) / [中文](https://docs.newcoze.com/sdk/js/quickstart) |
| Go | `github.com/newcoze/newcoze-go` | [newcoze-go](https://github.com/newcoze/newcoze-go) | `go get github.com/newcoze/newcoze-go@main` (pseudo-version) | [English](https://docs.newcoze.com/en/sdk/go/quickstart) / [中文](https://docs.newcoze.com/sdk/go/quickstart) |
| Java | `com.newcoze:newcoze-api:1.0.0` | [newcoze-java](https://github.com/newcoze/newcoze-java) | Clone and `mvn install` to your local Maven repository | [English](https://docs.newcoze.com/en/sdk/java/quickstart) / [中文](https://docs.newcoze.com/sdk/java/quickstart) |
| C | `libnewcoze_api.a` (1.0.0) | [newcoze-c](https://github.com/newcoze/newcoze-c) | Recursive clone (submodule), then CMake `add_subdirectory` or `install` + `find_package` | [English](https://docs.newcoze.com/en/sdk/c/quickstart) / [中文](https://docs.newcoze.com/sdk/c/quickstart) |
| MCP Server | `newcoze-mcp-server` 1.0.0 | [newcoze-mcp-server](https://github.com/newcoze/newcoze-mcp-server) | Install together with `newcoze-py` in **one pip command** from source; stdio transport, 8 tools | [English](https://docs.newcoze.com/en/sdk/mcp-server) / [中文](https://docs.newcoze.com/sdk/mcp-server) |

Cross-language conventions:

- **Chat is streaming-only**: `/v1/workflows/chat` itself only returns SSE. All five language SDKs expose **only a streaming chat method** (Python `chat.stream`, JS `workflows.chat.stream`, Go `Workflows.Chat.Stream`, Java `chat().stream`, C `newcoze_workflows_chat_stream`). Aggregate delta messages or read the `completed` event if you need a complete response at once.
- See each SDK's repository README and the deep links above for verified parameters and pitfalls.

## Documentation and References

> All `docs.newcoze.com` URLs below are planned official documentation addresses (targeted at Cloudflare Pages, not yet live):

- Documentation home: [English](https://docs.newcoze.com/en/) | [中文](https://docs.newcoze.com/)
- Installation guide: [English](https://docs.newcoze.com/en/guide/installation) | [中文](https://docs.newcoze.com/guide/installation)
- Quickstart guide: [English](https://docs.newcoze.com/en/guide/quickstart) | [中文](https://docs.newcoze.com/guide/quickstart)
- OpenAPI overview & authentication: [API Overview](https://docs.newcoze.com/en/api/) | [Authentication](https://docs.newcoze.com/en/api/authentication) | [中文](https://docs.newcoze.com/api/)
- SDK overview & selection: [English](https://docs.newcoze.com/en/sdk/) | [中文](https://docs.newcoze.com/sdk/)
- In-repo OpenAPI specification: [`docs/openapi.yaml`](./docs/openapi.yaml)

## License and Open-Source Notice

This project is licensed under the **Apache License 2.0** (see [`LICENSE`](./LICENSE)). It is derived from [Coze Studio](https://github.com/coze-dev/coze-studio) with substantial modifications (`Newcoze Modifications`); file headers preserve the original `coze-dev Authors` copyright notices alongside `newcoze Authors` notices.

The five language SDK repositories and the MCP Server repository are licensed under the **MIT License**.
