<div align="center">

<img src="frontend/packages/components/bot-icons/src/assets/icons/icon_newcoze_logo.svg" alt="Newcoze Logo" width="76" height="76" />

# Newcoze (纽扣)

**Low-Code AI Application Platform Built for Enterprise Product & Engineering Collaboration**

<p>
  <a href="#why-newcoze">Why Newcoze</a> •
  <a href="#simplified-architecture">Simplified Architecture</a> •
  <a href="#feature-list">Features</a> •
  <a href="#quickstart">Quickstart</a> •
  <a href="#developer-guide">Developer Guide</a> •
  <a href="#license--open-source-notice">License & Notice</a>
</p>
<p>
  <img alt="License" src="https://img.shields.io/badge/license-Apache%202.0-2B5CFF.svg">
  <img alt="Go Version" src="https://img.shields.io/badge/Go-%3E%3D%201.27-2B5CFF.svg">
  <img alt="Node Version" src="https://img.shields.io/badge/Node.js-%3E%3D%2024-2B5CFF.svg">
  <img alt="Infra" src="https://img.shields.io/badge/Infra-PostgreSQL%20%2B%20Redis-2B5CFF.svg">
</p>

[中文](README.md) | English

</div>

## Why Newcoze?

**Newcoze (纽扣)** is an enterprise-focused, self-hosted AI application platform built as an actively maintained Apache-2.0 derivative fork of [Coze Studio](https://github.com/coze-dev/coze-studio).

When enterprises build internal AI applications with both product and engineering teams, a familiar friction emerges:
- Product managers need to rapidly iterate on prompts, model parameters, RAG knowledge chunking, and multi-step workflows across different LLMs—without waiting on backend release cycles.
- Engineers excel at system architecture, security, reliability, and product integration—and should not spend their days tweaking prompts and manually comparing LLM outputs.

**Newcoze separates AI iteration from product engineering so each team focuses on what it does best:**
- **Product teams** design, evaluate, and version-publish **Workflows**, **Chatflows**, **Knowledge Bases**, **Plugins**, **Prompts**, and **Databases** inside strictly isolated spaces with space-shared stars.
- **Engineering teams** integrate published workflows and chatflows through stable **OpenAPI** endpoints authenticated exclusively by **space-bound API keys** issued from the Admin Console (`/admin/api-keys`).

## Simplified Architecture

Instead of operating MySQL, Elasticsearch, Milvus, MinIO, NSQ, and Etcd, Newcoze consolidates all required external infrastructure down to **PostgreSQL and Redis only**:

| Capability | Upstream Stack | Newcoze Stack |
| --- | --- | --- |
| Primary Database | MySQL 8.4 | **PostgreSQL 18** |
| Vector Store (RAG) | Milvus | **PostgreSQL (`pgvector` HNSW)** |
| Full-Text Search | Elasticsearch + SmartCN | **PostgreSQL (`pg_trgm` GIN directly on primary tables, zero side index tables)** |
| Async Event Queue | NSQ / RocketMQ / Kafka / Pulsar / NATS | **PostgreSQL (`sys_event_queue` `SKIP LOCKED` + `LISTEN/NOTIFY`)** |
| Distributed ID Generator | Redis | **PostgreSQL Leaf segment table (`sys_id_segment`)** |
| Cache & Workflow Checkpoints | Redis | **Redis 7.4** (the only other required runtime service) |
| Object & Icon Storage | MinIO / S3 / TOS | Visual hot-switchable **localfs** (HMAC-signed) or **S3-compatible storage** (no auto-migration of historical files) |
| Office Doc Preview | Proprietary service | Pure browser-side `.docx` rendering (`docx-preview`) + self-hosted `pdfjs` assets (zero extra services / CDN) |

## Feature List

| **Module** | **Capabilities** |
| --- | --- |
| Workflows & Chatflows | Drag-and-drop DAG builder (LLM, branching, loops, batch, code sandbox, HTTP, database) with read-only viewer debug support |
| Knowledge & Resources | Document/table/image RAG (`pgvector` + `pg_trgm`), plugins, prompts, and databases across 6 dedicated space-isolated lists with space-shared stars |
| Admin Console (`/admin`) | Unified React + Semi Design console: Users (no self-registration), Spaces & Members (`editor`/`viewer`, admins not auto-added), Space API Keys, Models, Knowledge Config, Storage, Sandbox, SaaS Plugin Market, System & SSRF |
| OpenAPI | Workflow & chatflow execution and versioned dataset retrieval (`/v1/workflows/run`, `/v1/workflows/stream_run`, `/v1/workflows/chat`, `/v1/datasets/retrieval`, etc.; see [docs/openapi.md](docs/openapi.md) & [docs/openapi.yaml](docs/openapi.yaml)) scoped strictly to space-bound `sk-` API keys with optional scopes |

## Quickstart

### Prerequisites
- Minimum resources: 2 CPU cores, 4 GB RAM
- Docker and Docker Compose installed

### Launch the Minimal Stack (PostgreSQL + Redis + Server + Web)

1. Clone the repository:
   ```bash
   git clone https://github.com/newcoze/newcoze.git
   cd newcoze
   ```

2. Build images locally and start the stack:
   ```bash
   # Linux / macOS
   make web

   # Windows (or manual startup)
   cp ./docker/.env.example ./docker/.env
   # Review docker/.env (update CONFIG_ENCRYPT_KEY, INIT_ADMIN_PASSWORD, and DB password)
   # For native TLS, configure USE_SSL=1, TLS_CERT_FILE, and TLS_KEY_FILE
   docker compose -f ./docker/docker-compose.yml up -d --build
   ```

3. Initial setup:
   - The `migrate` init container automatically applies SQL migrations on startup (or run `cd backend && go run ./cmd/migrate` locally).
   - On an empty database, the backend initializes one default admin: `admin@newcoze.local` (configure via `INIT_ADMIN_EMAIL` / `INIT_ADMIN_PASSWORD`; when password is unset, a random password is generated and logged at startup).
   - Sign in at `http://localhost:8888/sign` (self-registration is disabled).
   - Open the Admin Console at `/admin` (visible only to admins in the bottom-left rail) to create users, spaces, assign members (`editor`/`viewer`), generate space API keys, and configure models, knowledge (embedding & rerank), storage, sandbox, system settings (Server Host, docs link, default locale), and security settings (session, Cookie, CORS, SSRF & external DB allowlist).
   - Open Newcoze Studio at `http://localhost:8888/` (users with zero spaces see the `/no-space` prompt).

> [!WARNING]
> **Production Security Checklist**: Before exposing Newcoze on a corporate or public network, replace `CONFIG_ENCRYPT_KEY` (32-byte random master key), `INIT_ADMIN_PASSWORD`, and default database credentials in `docker/.env`; configure CORS allowlist, Cookie `SameSite`/`Secure`, and SSRF policies in `/admin/security`; manage object storage in `/admin/storage` (localfs auto-generates an encrypted random HMAC secret on first boot); and place TLS termination in front of the service.

## Developer Guide

### Tech Stack
- **Backend**: Go 1.27, CloudWeGo Hertz, CloudWeGo Eino, GORM + pgx/v5, go-redis/v9 (DDD architecture)
- **Frontend**: Node.js 24, Rush 5.182 + pnpm 12, React 18.3, TypeScript 5.9, Rsbuild 1.7, Semi Design 2.105, Tailwind CSS 3.4, FlowGram

### Common Commands
```bash
# Install frontend monorepo dependencies
rush update

# Build frontend bundle locally
make fe

# Build and start Go backend locally (requires PostgreSQL + Redis)
make server

# Build Go backend binary only
make build_server

# Run backend unit tests
cd backend && go test ./...

# Run frontend tests & linting
rush test
rush lint
```

See [docs/postgres-migration.md](docs/postgres-migration.md) and [CLAUDE.md](CLAUDE.md) for architecture and migration details.

## License & Open Source Notice

This project is licensed under the **Apache License, Version 2.0** (see [LICENSE](LICENSE) and [LICENSE-APACHE](LICENSE-APACHE)).

- **Upstream Lineage**: Newcoze (纽扣) is a modified derivative fork of [Coze Studio](https://github.com/coze-dev/coze-studio) (`Copyright 2025 coze-dev Authors`).
- **Copyright & Modification Policy (Apache-2.0 §4(b), §4(c), §4(d))**:
  - Original upstream files retain `Copyright 2025 coze-dev Authors` verbatim.
  - Fork-wide modifications are documented in [NOTICE](NOTICE) and Git history; substantially rewritten upstream source files additionally carry a prominent modification notice (`This file has been modified by newcoze Authors ("newcoze Modifications"). All newcoze Modifications are Copyright 2026 newcoze Authors.`). Routine edits leave the original header intact.
  - Newly created source files carry `Copyright 2026 newcoze Authors`.
  - See [NOTICE](NOTICE) for the full list of modifications and [AUTHORS](AUTHORS) for contributor attributions.

"Coze" and related names or logos are trademarks of their respective owners. This fork is independently maintained and is not affiliated with or endorsed by the original project or its maintainers.

## Contributing & Security

- **Contributions**: Issues and Pull Requests are welcome via [GitHub Issues](https://github.com/newcoze/newcoze/issues) and [Pull Requests](https://github.com/newcoze/newcoze/pulls). Please read [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
- **Security Disclosures**: Please do **not** open public issues for security vulnerabilities. Use GitHub Private Vulnerability Reporting or email [security@newcoze.com](mailto:security@newcoze.com).

## Acknowledgments

Special thanks to the open-source projects that make Newcoze possible:
- [Coze Studio](https://github.com/coze-dev/coze-studio) — upstream open-source foundation
- [CloudWeGo Eino](https://github.com/cloudwego/eino) — agent and workflow orchestration runtime
- [CloudWeGo Hertz](https://github.com/cloudwego/hertz) — high-performance Go HTTP framework
- [FlowGram](https://github.com/bytedance/flowgram.ai) — visual workflow canvas editor
- [pgvector](https://github.com/pgvector/pgvector) — vector similarity search for PostgreSQL
