# CLAUDE.md

This file provides guidance to AI coding assistants when working with code in this repository.

## Project Overview

Newcoze (纽扣) is an open-source, enterprise-focused AI application building and orchestration platform (a modified Apache-2.0 fork of Coze Studio) with a React + TypeScript frontend monorepo (Rush.js, 135+ packages) and a Go backend.

Core product positioning:
- **Product teams** iterate on **Workflows**, **Chatflows**, **Knowledge Bases**, **Plugins**, **Prompts**, and **Databases** inside strict space-isolated lists with space-shared stars.
- **Engineering teams** integrate published workflows, chatflows, and knowledge datasets via OpenAPI (`/v1/*`, spec in `docs/openapi.md` & `docs/openapi.yaml`) authenticated exclusively by **space-bound `sk-` API keys** with optional scopes (managed in `/admin/api-keys`).
- **Admin Console (`/admin/*`)**: Unified React + Semi Design (`#2B5CFF`) console for Users (no self-registration; initial admin `admin@newcoze.local` with random generated password when `INIT_ADMIN_PASSWORD` is unset), Spaces & Members (`editor=1`, `viewer=2`; admins are not auto-added to spaces), Space API Keys (`sk-`, scopes), Models (encrypted API keys), Knowledge Embedding, Object Storage (`localfs` ↔ `s3` hot-reload with risk warning modal, no auto-migration), Code Sandbox, and System/SSRF settings.
- **Minimal infrastructure**: Only **PostgreSQL 18** (`pgvector` + `pg_trgm`) and **Redis 7.4** are required external services.

## Development Commands

### Environment Setup
```bash
# Clone and setup
git clone https://github.com/newcoze/newcoze.git
cd newcoze

# Install frontend dependencies (Node.js 24+, Rush 5.182.2 / pnpm 12.29.0)
rush update

# For Docker-based development (PostgreSQL + Redis + migrate + server + web)
cp docker/.env.example docker/.env
# Update CONFIG_ENCRYPT_KEY / INIT_ADMIN_PASSWORD / DB credentials in docker/.env;
# optional native TLS uses USE_SSL=1 + TLS_CERT_FILE + TLS_KEY_FILE.
# Configure models, embedding/rerank, storage, sandbox, CORS, Cookie & SSRF in /admin after startup.
make web
# Access at http://localhost:8888
```

### Development Workflow
```bash
# Build local images and start PostgreSQL + Redis + server + web
make web

# Stop the stack
make down

# Start Go backend locally (after frontend bundle exists)
make server

# Build Go server binary only
make build_server

# Start frontend development server
cd frontend/apps/newcoze
npm run dev
```

### Build & Test Commands
```bash
# Build frontend bundle locally
make fe

# Rush monorepo commands
rush build                    # Build all packages
rush rebuild -o @newcoze/app  # Build specific package
rush test                     # Run all frontend tests (Vitest)
rush lint                     # Lint all packages

# Backend tests (Go 1.27+)
cd backend && go test ./...

# PostgreSQL integration tests (requires running PG with infra_schema.sql & schema.sql)
cd backend && PG_TEST_DSN="postgres://newcoze:newcoze123@127.0.0.1:5432/newcoze?sslmode=disable" go test ./...
```

## Architecture Overview

### Frontend Architecture
- **Monorepo**: Rush.js 5.182.2 + pnpm 12.29.0 with 135+ packages across 4 dependency levels
- **Build System**: Rsbuild 1.7 (Rspack-based)
- **UI Framework**: React 18.3 + TypeScript 5.9 + Semi Design 2.105 + Tailwind CSS 3.4
- **Brand Palette**: Primary `#2B5CFF` (`--newcoze-brand-5`, aliased to `--coze-*` in `frontend/config/tailwind-config/src/newcoze.js` for third-party design system compatibility)
- **State Management**: Zustand
- **Package Organization**:
  - `arch/`: Core infrastructure (level-1)
  - `common/`: Shared components and utilities (level-2)
  - `agent-ide/`, `workflow/`, `studio/`: Feature domains (level-3)
  - `apps/newcoze`: Main application (level-4)

### Backend Architecture (Go 1.27)
- **Framework**: CloudWeGo Hertz HTTP framework + CloudWeGo Eino AI runtime
- **Architecture**: Domain-Driven Design (DDD)
- **Structure**:
  - `domain/`: Business logic and entities
  - `application/`: Application services and use cases (`application/base/appinfra` wires all infrastructure)
  - `api/`: HTTP handlers, middleware, and routing (`/healthz`, `/readyz`, `/api/*`, `/v1/*`, `/admin`)
  - `cmd/migrate/`: Standalone SQL migration CLI (`go run ./cmd/migrate`, also run as the `migrate` init container in `docker/docker-compose.yml`)
  - `infra/`: Infrastructure implementations
  - `crossdomain/`: Cross-domain contracts

## Database & Infrastructure (PostgreSQL + Redis Only)

### Required Services
- **PostgreSQL 18 (`pgvector/pgvector:pg18`)**:
  - Business OLTP tables (`docker/volumes/postgres/schema.sql`), direct PG resource queries with `pg_trgm` GIN indexes + `space_resource_star`
  - Vector & hybrid RAG retrieval (`pgvector` + `pg_trgm` on `sys_knowledge_chunks`)
  - Async task / event queue (`sys_event_queue` with `FOR UPDATE SKIP LOCKED`, sharding-key ordering, and `LISTEN`/`NOTIFY`)
  - Distributed Leaf-style ID generator (`sys_id_segment`)
- **Redis 7.4 (`redis:7.4-alpine`)**:
  - Multi-device user sessions (`ncz:session:<sha256>`), runtime cache, config reload pub/sub (`newcoze:config:reload`), workflow checkpoints, and cancel/interrupt signals (startup fails fast if `REDIS_ADDR` is unreachable)
- **Object Storage**:
  - Default `localfs` (HMAC-signed `/api/static/*` served from shared volume `/data/newcoze-files`, with automatic startup seeding from `backend/conf/static_assets/`).
  - Hot-switchable to S3-compatible storage visually in `/admin/storage` (no automatic historical file migration).
- **Document Preview**:
  - `.docx` files are rendered purely in the browser via `docx-preview` (legacy binary `.doc` degrades gracefully to the unavailable placeholder); no Gotenberg/LibreOffice container is used.
  - `pdfjs-dist` worker and `cmaps` assets are self-hosted locally under `/static/pdfjs-react/` and `/static/pdfjs-shadow/` via Rsbuild `output.copy` (zero external CDN requests).

## Open-Source License & Copyright Policy (Apache-2.0)

- Inherited upstream files keep `Copyright 2025 coze-dev Authors` verbatim (§4(c)); routine edits do not auto-append per-file modification notices (overall changes are documented in `NOTICE` and Git history, with optional `ADD_MOD_NOTICE=1` for major rewrites).
- Brand-new files created in this fork carry `Copyright 2026 newcoze Authors`.
- Enforced by `scripts/hooks/add-license-header.sh` and `.github/workflows/license-check.yaml` (`.github/.licenserc.yaml`).

## IDL and Code Generation

- Thrift IDL files live in `idl/`
- Frontend code generation via `@newcoze-arch/idl2ts-*` packages
- Backend generated Go structs live in `backend/api/model/` and `backend/api/router/`
