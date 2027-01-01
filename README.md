<div align="center">

<img src="frontend/packages/components/bot-icons/src/assets/icons/icon_newcoze_logo.svg" alt="Newcoze Logo" width="76" height="76" />

# Newcoze（纽扣）

**面向企业自建 AI 应用的低代码编排与开放平台**

<p>
  <img alt="License" src="https://img.shields.io/badge/license-Apache%202.0-2B5CFF.svg">
  <img alt="Go Version" src="https://img.shields.io/badge/Go-1.27.3-2B5CFF.svg">
  <img alt="Node Version" src="https://img.shields.io/badge/Node.js-24-2B5CFF.svg">
  <img alt="Infra" src="https://img.shields.io/badge/Infra-PostgreSQL%2018%20%2B%20Redis%207-2B5CFF.svg">
</p>

中文 | [English](./README.en.md)

</div>

## 项目简介

**Newcoze（纽扣）** 是基于 Apache-2.0 开源项目 [Coze Studio](https://github.com/coze-dev/coze-studio) 深度重构与持续演进的企业级 AI 应用开发与运行平台。

- **低代码 Studio 编排**：产品、运营与研发在 Web 控制台编排工作流、对话流、知识库、MCP 工具、Skills、文件与外部数据库资源，按工作空间隔离并发布稳定版本。
- **精简基础设施**：运行期外部依赖收敛为 **PostgreSQL 18 + Redis 7**。向量索引、中文全文检索（BM25）、异步任务队列与分布式 ID 号段全部运行在 PostgreSQL 内，无需额外部署 Elasticsearch、Milvus、MinIO、NSQ/Kafka 或 Etcd。
- **稳定的 OpenAPI v1 契约**：通过空间级 API Key（`sk-...`）和细粒度 Scope 对外开放 12 个 `/v1/*` 接口，并提供 Python、JavaScript/TypeScript、Go、Java、C 五种语言的官方 SDK 与 MCP Server。

> **文档站说明**：官方文档规划部署在 Cloudflare Pages，域名为 `https://docs.newcoze.com/`（中文默认）与 `https://docs.newcoze.com/en/`（English）。**域名当前为预留规划，尚未正式部署上线**；部署后可通过下方深链访问对应章节。本仓库内的权威接口定义见 [`docs/openapi.yaml`](./docs/openapi.yaml)。

## 当前功能模块

### 核心业务模块（当前 Web UI 实际提供）

| 模块 | 当前能力 |
| --- | --- |
| **工作流（Workflow）** | 可视化节点编排、版本发布、同步/异步/流式运行、人机交互中断与恢复（问答/输入节点）、运行历史与调试链路查看 |
| **对话流（Chatflow）** | 面向多轮对话的编排模式，基于 `conversation_id` 与 `section_id` 的会话记忆、SSE 流式回复、清空上下文 |
| **知识库（Knowledge）** | 自建知识库与外部知识库接入；版本发布、质量门禁、命中测试；语义（向量）、全文与混合检索，支持 Rerank 重排与版本锁定 |
| **MCP** | 接入远程 MCP 服务（Streamable HTTP / SSE），在控制台进行工具发现与联调，供编排流程调用 |
| **Skills** | 版本化 `SKILL.md` 技能包管理、发布与挂载 |
| **文件库（FileBox）** | 统一管理文件资产，支持以只读方式挂载给 Agent/沙箱使用（通过 HMAC 签名 URL 下载） |
| **数据库（Database）** | 连接外部 **PostgreSQL / MySQL / SQL Server / Oracle** 数据库，提供表数据 CRUD 与带安全护栏的自定义 SQL 查询 |

> **与旧版说明的区别**：当前版本 UI **不提供**独立的 Bot（机器人广场/单 Bot 应用页）、Prompt 模板库或插件市场页面。早期 README 中关于这些独立页面的描述已过时，请以当前控制台实际菜单为准。

### 管理后台（`/admin`）

业务与安全配置在管理后台可视化完成，敏感信息使用 `CONFIG_ENCRYPT_KEY` 加密后持久化到 PostgreSQL：

- **工作空间**：空间创建与成员/资源归属管理
- **用户**：平台用户管理（自助注册默认关闭，由管理员创建用户并分配空间）
- **API Key**：创建、禁用与吊销空间级 API Key，配置有效期与权限范围（Scope）
- **模型**：模型分组与底层模型配置（管理 LLM API Key、接入参数等，路径 `/admin/models`）
- **知识库检索**：Embedding 向量模型与 Rerank 重排模型配置（路径 `/admin/knowledge`）
- **对象存储**：默认 `localfs` 本地共享文件存储（首启自动生成 HMAC 密钥），也可切换为 S3（路径 `/admin/storage`）
- **安全设置**：安全与访问控制相关配置
- **代码沙箱**：沙箱集群端点、并发、超时、内存与网络策略（路径 `/admin/sandbox`）
- **系统设置**：Server Host、文档站 URL、默认语言、会话 TTL、Cookie 属性、CORS 白名单、出站 SSRF 防护策略与外部数据库连接白名单（路径 `/admin/system`）

## 技术栈与部署架构

- **后端**：Go `1.27.3`（见 `backend/go.mod`），Docker 构建使用 `golang:1.27-alpine`。
- **前端**：React / TypeScript 单页应用；Node.js `24`（`.nvmrc` 为 `24`，`frontend/Dockerfile` 使用 `node:24-alpine`，`rush.json` 声明 `nodeSupportedVersionRange: ">=21"`），Rush `5.182.2`，pnpm `12.29.0`。
- **基础设施**：仅需 Docker（支持 `docker compose` v2）。推荐 Linux 主机或 Windows WSL2 容器后端（代码沙箱依赖 Linux `bubblewrap` 隔离）。

### Docker Compose 服务拓扑（共 6 个服务）

| Compose 服务 | 镜像 / 构建 | 端口与网络 | 说明 |
| --- | --- | --- | --- |
| `postgres` | 本地构建 `newcoze-postgres:pg18`（基于 `pgvector/pgvector:pg18`，扩展见下） | 仅内部网络 `newcoze-network`；数据绑定挂载 `./data/postgres`（相对 `docker/` 目录，即宿主机 `docker/data/postgres`） | 业务数据、向量（`vector`）、三元组/模糊匹配（`pg_trgm`）、中文分词与 BM25 全文检索（`zhparser` + `pg_textsearch`，文本配置 `public.nc_zh`）、任务队列（`sys_event_queue`）与 ID 号段（`sys_id_segment`） |
| `redis` | `redis:7.4-alpine` | 仅内部网络 `newcoze-network`；数据绑定挂载 `./data/redis` | 运行期缓存、会话、工作流检查点与信号存储；开启 AOF，可选 `REDIS_PASSWORD` |
| `migrate` | 本地构建 `newcoze-server:local` | `newcoze-network` | **一次性迁移任务**（`restart: "no"`），等待 PostgreSQL 健康后幂等执行数据库 schema 迁移（带咨询锁），成功后退出（`Exited (0)` 属正常状态） |
| `newcoze-server` | 本地构建 `newcoze-server:local` | 容器内监听 `:8888`；同时接入 `newcoze-network` 与 `newcoze-sandbox-network`；挂载命名卷 `newcoze-files:/data/newcoze-files`；**不直接映射宿主机端口** | Go 后端 API 服务；依赖 `postgres`（healthy）、`redis`（healthy）与 `migrate`（成功完成）后启动 |
| `newcoze-sandbox` | 本地构建 `newcoze-sandbox:local` | 仅接入隔离网络 `newcoze-sandbox-network`（`:9000`）；**不挂载 `.env` 或业务文件**，无法访问 PostgreSQL/Redis | 独立无状态代码与技能脚本沙箱（bubblewrap + Python + Node.js），使用 `SYS_ADMIN` capability 与独立 tmpfs 目录；支持横向扩容多节点 |
| `newcoze-web` | 本地构建 `newcoze-web:local` | `${WEB_LISTEN_ADDR:-127.0.0.1:8888}:80`（nginx） | 前端静态页面 + API 反向代理入口；**外部访问统一走这个端口映射**，nginx 将 API 请求转发给 `newcoze-server:8888` |

PostgreSQL 扩展由 `docker/postgres/Dockerfile` 与 `docker/volumes/postgres/` 下的初始化 SQL 共同完成：

- `vector`（pgvector HNSW 向量索引）、`pg_trgm`
- `zhparser`（SCWS 中文分词）+ `pg_textsearch`（BM25 排序，中文检索配置 `nc_zh`）
- `sys_event_queue`：基于 `SKIP LOCKED`（配合租约超时与 `LISTEN/NOTIFY` 唤醒）的多实例安全异步任务队列
- `sys_id_segment`：Leaf 号段模式分布式 ID 生成

## 快速开始（Docker Compose）

### 1. 前置要求

- **硬件**：最低 **2 核 CPU / 4GB 内存**（低内存机器构建前端时脚本会自动启用低内存参数），生产环境建议 **>= 4 核 CPU / 8GB 内存**。本地磁盘建议预留 20GB 以上用于镜像与数据。
- **软件**：Docker Engine / Docker Desktop（支持 `docker compose` 子命令与 BuildKit）、Git、`bash`（Linux/macOS 原生；Windows 建议 WSL2）。若需生成随机密钥建议具备 `openssl`。

### 2. 克隆仓库

```bash
git clone https://github.com/newcoze/newcoze.git
cd newcoze
```

### 3. 配置环境变量 `docker/.env`

环境变量示例文件位于 **`docker/.env.example`**（仓库根目录没有 `.env.example`）。请复制为 **`docker/.env`**：

```bash
# Linux / macOS / WSL
cp docker/.env.example docker/.env
```

```powershell
# Windows PowerShell
Copy-Item docker/.env.example docker/.env
```

编辑 `docker/.env`，重点检查以下项：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `CONFIG_ENCRYPT_KEY` | `CHANGE_ME_...`（占位值） | **必填，生产必须修改**。32 字节主密钥，用于加密数据库中存储的模型 Key、存储密钥等机密。用 `openssl rand -hex 32` 生成。**请务必备份该密钥**：更换或丢失后，已加密的配置将无法解密 |
| `POSTGRES_PASSWORD` | `newcoze123` | PostgreSQL 密码。请改为强密码；首次初始化后持久化在 PG 数据目录中，后续修改需与数据库内密码保持一致（或在重置数据卷时一并修改） |
| `WEB_LISTEN_ADDR` | `127.0.0.1:8888` | `newcoze-web` 在宿主机上的监听地址与端口。**默认只绑定 `127.0.0.1` 回环地址，远程机器无法直接访问！** 局域网/公网访问请改为 `WEB_LISTEN_ADDR="0.0.0.0:8888"`（或前置反向代理 + 防火墙限制），访问入口为 `http://<主机IP>:8888` |
| `INIT_ADMIN_EMAIL` | `admin@newcoze.local` | 初始管理员邮箱，仅在数据库 `user` 表为空时创建一次 |
| `INIT_ADMIN_PASSWORD` | 空 | 初始管理员密码。**留空时首次启动自动生成 16 位随机密码并仅在日志中打印一次**。只在空库首次初始化时生效，之后修改 `.env` 不会重置已有账号密码 |
| `SANDBOX_AUTH_TOKEN` | 空 | 可选，`newcoze-server` 与 `newcoze-sandbox` 之间共享的 Bearer Token，生产环境建议设置 |

生成 `CONFIG_ENCRYPT_KEY` 示例：

```bash
openssl rand -hex 32
```

可选镜像加速参数（国内网络）：在 `docker/.env` 中设置 `PG_APT_MIRROR=mirrors.aliyun.com` 可替换 PostgreSQL 镜像构建时的 apt 源主机名。

> 模型 API Key、Embedding/Rerank 模型、对象存储密钥等**不写在 `.env` 中**，部署完成后在 `/admin` 管理后台配置。

### 4. 拉取 PostgreSQL 扩展依赖包（首次构建前必须执行）

`docker/postgres/Dockerfile` 构建镜像时会执行 `COPY vendor/` 并安装本地扩展包，而这些包不直接提交到 Git，必须先下载并校验 SHA256：

```bash
bash scripts/fetch-pg-ext.sh
```

- 脚本将 `pg_textsearch` v1.6.1、`zhparser` v2.3（含 SCWS 1.2.3）及相关许可证下载到 `docker/postgres/vendor/`，并逐个做 SHA256 校验。已缓存且校验通过的文件会自动跳过。
- 默认使用 `https://gh-proxy.com/` 代理加速 GitHub Release 下载。海外或直连 GitHub 稳定的网络可执行：
  ```bash
  GITHUB_PROXY="" bash scripts/fetch-pg-ext.sh
  ```
- **CPU 架构注意**：脚本下载的 `pg_textsearch` 预编译 `.deb` 固定为 **`amd64`**。在 ARM64（如 Apple Silicon）主机上部署时，需使用 amd64 仿真平台构建运行（例如 `export DOCKER_DEFAULT_PLATFORM=linux/amd64`），或自行替换为对应架构的 vendor 包。

### 5. 构建并启动服务

#### 方式 A：使用 Makefile（推荐）

```bash
make web
```

`make web` 会：
1. 若 `docker/.env` 不存在则自动从 `docker/.env.example` 复制（`make env`）；
2. 执行 `docker compose -f docker/docker-compose.yml --env-file ./docker/.env up -d --build` —— **同时带有 `--env-file` 与 `--build`**。

#### 方式 B：直接执行 `docker compose`

由于 compose 文件在 `docker/` 子目录中，在仓库根目录执行时**必须显式指定 `--env-file docker/.env`**：

```bash
docker compose -f docker/docker-compose.yml --env-file docker/.env up -d --build
```

或者进入 `docker/` 目录执行（此时 compose 文件同目录下的 `.env` 可被自动识别）：

```bash
cd docker
docker compose --env-file .env up -d --build
```

> **为什么不能直接裸跑 `docker compose -f docker/docker-compose.yml up`？**
> - Compose 的 `${VAR}` 变量插值默认从当前工作目录的 `.env` 读取，在仓库根目录裸跑不会加载 `docker/.env`，导致 `POSTGRES_PASSWORD`、`WEB_LISTEN_ADDR`、`SANDBOX_AUTH_TOKEN` 等使用默认值。
> - 不带 `--build` 时不会构建本地镜像 `newcoze-server:local`、`newcoze-web:local`、`newcoze-postgres:pg18` 等，导致启动报镜像不存在。
> - 当前 `Makefile` **没有 `make up` 目标**（可用目标见 `make help`：启动用 `make web`，停止用 `make down`）。

### 6. 验证启动与首次登录

```bash
# 查看服务状态（migrate 显示 Exited (0) 即迁移成功）
docker compose -f docker/docker-compose.yml --env-file docker/.env ps

# 跟踪后端日志（若 INIT_ADMIN_PASSWORD 留空，可在此看到首次生成的随机密码）
docker compose -f docker/docker-compose.yml --env-file docker/.env logs -f newcoze-server
```

浏览器访问 `WEB_LISTEN_ADDR` 对应的地址（本机默认 **`http://localhost:8888`**），使用 `INIT_ADMIN_EMAIL` 与 `INIT_ADMIN_PASSWORD` 登录。

登录后建议按顺序完成：

1. `/admin/models`：添加并配置可用的大语言模型（及模型分组）。
2. `/admin/knowledge`：配置 Embedding 模型（知识库必需）与 Rerank 模型（可选）。
3. 在目标工作空间创建工作流或对话流，调试通过后点击**发布**（OpenAPI 只能调用已发布版本）。
4. `/admin/api-keys`：创建绑定该工作空间的 API Key（形如 `sk-...`）。

### 日常运维与数据安全

```bash
# 停止并删除容器（保留 docker/data 与命名卷中的数据）
make down
# 等价于：
docker compose -f docker/docker-compose.yml --env-file docker/.env down

# 拉取代码更新后重新构建并滚动更新
make web
```

- **数据持久化位置**：`docker/data/postgres`（PostgreSQL 数据）、`docker/data/redis`（Redis AOF 数据）、Docker 命名卷 `newcoze-files`（localfs 模式业务文件）。生产环境请定期备份这些内容以及 `.env` 中的 `CONFIG_ENCRYPT_KEY`。
- **`make clean` 高危警告**：`make clean` 会停止容器并执行 **`rm -rf ./docker/data`**，**永久删除本机 PostgreSQL 与 Redis 的全部数据**！仅在你明确要清空重置本地环境时使用，切勿在生产或存有重要数据的机器上执行。

## 源码本地开发

适用于需要直接调试 Go 后端或前端代码的场景。你需要本机已安装：

- **Go `1.27.3`**（与 `backend/go.mod` 一致）
- **Node.js `24`** 与 Rush `5.182.2`（`rush.json` 指定 pnpm `12.29.0`，Rush 会自动管理 pnpm 版本）
- 可访问的 **PostgreSQL 18（含上述扩展）** 与 **Redis 7**，以及（可选）本地沙箱服务

在仓库根目录执行：

```bash
# 1. 准备 docker/.env（注意：在宿主机直接运行时，POSTGRES_HOST / REDIS_ADDR 默认为 compose 服务名
#    "postgres" / "redis"，需改为宿主机可达地址，如 "127.0.0.1" 及对应映射端口）
make env

# 2. 构建前端产物（通过 Rush 构建 @newcoze/app，并复制到 bin/resources/static 与 backend/static）
make fe

# 3. 执行数据库迁移（加载 docker/.env 后执行 cd backend && go run ./cmd/migrate）
make migrate

# 4. 编译并启动后端服务（若缺少前端静态产物会先自动执行 make fe）
make server
```

其他常用目标（详见 `Makefile` 与 `make help`）：

- `make build_server`：只编译后端二进制（`scripts/setup/server.sh`），不启动。
- `make python`：运行 `scripts/setup/python.sh` 准备 Python 环境。
- `cd backend && go run ./cmd/migrate`：手动跑迁移（需先导出环境变量，例如 `set -a && . ./docker/.env && set +a`）。

## OpenAPI v1 与生态

### 鉴权与 Scope

OpenAPI 使用空间级 API Key 鉴权：

```http
Authorization: Bearer sk-your-api-key
```

- **服务地址**：`NEWCOZE_API_BASE=http://localhost:8888`（SDK 会自动拼接 `/v1/...`，传入地址末尾**不要**带 `/v1`）。
- **只开放已发布资源**：工作流/对话流必须已发布（草稿返回 HTTP 400，也不会出现在 `workflows.list` 中）；自建知识库必须已启用且存在已发布版本（外部知识库版本标识为 `external`）。`version` 不允许传 `"draft"`。
- **接口边界**：SDK 与 OpenAPI 只覆盖下表 12 个 `/v1/*` 端点。控制台网页内部使用的 `/api/*` 是基于登录会话 Cookie 的内部 Web 接口，不属于 OpenAPI，也不支持 `sk-` Key 调用。

| Scope | 允许的接口 |
| --- | --- |
| `workflows:read` | 工作流/对话流列表、详情、运行历史（`run_histories`） |
| `workflows:run` | 运行、流式运行、恢复、流式恢复、对话（chat）、清除对话上下文 |
| `datasets:read` | 知识库列表、知识库版本列表（**不包含检索**！） |
| `datasets:retrieve` | 知识库检索（`/v1/datasets/retrieval`），**独立于 `datasets:read`** |
| `*`（`["*"]`） | 以上全部权限（通配） |

> 最小权限提示：当前控制台创建 Key 的弹窗未提供 Scope 勾选（创建的 Key 默认 `["*"]`）。如需受限权限 Key，请通过支持显式指定 `scopes` 的管理接口创建（例如 `"scopes": ["workflows:read", "workflows:run"]`），并按最小必要原则授权。

### 12 个 OpenAPI 端点

| # | 方法 | 路径 | Scope |
| --- | --- | --- | --- |
| 1 | `GET` | `/v1/workflows` | `workflows:read` |
| 2 | `GET` | `/v1/workflows/{workflow_id}` | `workflows:read` |
| 3 | `POST` | `/v1/workflows/run` | `workflows:run` |
| 4 | `POST` | `/v1/workflows/stream_run` | `workflows:run` |
| 5 | `POST` | `/v1/workflows/resume` | `workflows:run` |
| 6 | `POST` | `/v1/workflows/stream_resume` | `workflows:run` |
| 7 | `GET` | `/v1/workflows/{workflow_id}/run_histories/{execute_id}`（注意路径包含 `{workflow_id}`） | `workflows:read` |
| 8 | `POST` | `/v1/workflows/chat`（**始终返回 SSE 流**，请求体**没有** `stream` 开关） | `workflows:run` |
| 9 | `POST` | `/v1/workflows/chat/clear` | `workflows:run` |
| 10 | `GET` | `/v1/datasets` | `datasets:read` |
| 11 | `POST` | `/v1/datasets/retrieval` | `datasets:retrieve` |
| 12 | `GET` | `/v1/datasets/{dataset_id}/versions` | `datasets:read` |

关键契约细节：

- **非流式运行/恢复的 `data` 是 JSON 字符串**：`POST /v1/workflows/run` 与 `/resume` 返回顶层信封 `{ code, msg, data, execute_id, debug_url, usage, ... }`，其中 `data` 是字符串（如 `"{\"output\":\"...\"}"`），需二次 JSON 解析。
- **HTTP 200 也可能是业务失败**：运行期节点执行失败时服务端返回 HTTP 200 但 `code = 305000002`（或流内 `Error` / `error` 事件）。务必检查 `code`（官方 SDK 默认会将其转为异常/错误返回），排障请记录 `logid`（`X-Log-ID` 响应头或 `detail.logid`）。
- **中断恢复请求体**：`/v1/workflows/resume` 与 `/stream_resume` 必填 `workflow_id`、`event_id`（来自 `interrupt_data.event_id`）、`resume_data`（字符串；输入节点传 JSON 对象字符串如 `"{\"reason\":\"无法充电\"}"`）、`interrupt_type`（整数，如 `5` 输入中断、`2` 问答中断）。

### curl 快速验证

以下示例假设已按上述默认映射在本机 `8888` 端口启动服务（若修改了 `WEB_LISTEN_ADDR` 请相应调整端口）：

```bash
export NEWCOZE_API_BASE="http://localhost:8888"
export NEWCOZE_API_TOKEN="sk-your-api-key"
export WORKFLOW_ID="你的已发布工作流ID"

# 1. 列出已发布工作流
curl -sS "$NEWCOZE_API_BASE/v1/workflows?page_num=1&page_size=10" \
  -H "Authorization: Bearer $NEWCOZE_API_TOKEN"

# 2. 同步运行工作流（parameters 键名对应开始节点定义的变量名）
curl -sS -X POST "$NEWCOZE_API_BASE/v1/workflows/run" \
  -H "Authorization: Bearer $NEWCOZE_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"workflow_id\":\"$WORKFLOW_ID\",\"parameters\":{\"query\":\"耳机保修多久？\"}}"

# 3. 流式运行工作流（SSE）
curl -N -sS -X POST "$NEWCOZE_API_BASE/v1/workflows/stream_run" \
  -H "Authorization: Bearer $NEWCOZE_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"workflow_id\":\"$WORKFLOW_ID\",\"parameters\":{\"query\":\"耳机保修多久？\"}}"

# 4. 中断恢复（resume_data 为 JSON 字符串）
curl -sS -X POST "$NEWCOZE_API_BASE/v1/workflows/resume" \
  -H "Authorization: Bearer $NEWCOZE_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"workflow_id":"你的已发布工作流ID","event_id":"中断返回的event_id","resume_data":"{\"reason\":\"无法充电\"}","interrupt_type":5}'

# 5. 对话流对话（始终为 SSE，仅接受对话流 ID）
curl -N -sS -X POST "$NEWCOZE_API_BASE/v1/workflows/chat" \
  -H "Authorization: Bearer $NEWCOZE_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"workflow_id":"你的已发布对话流ID","message":{"content":"你好","content_type":"text"}}'

# 6. 知识库检索（注意 retrieval_setting 嵌套与 datasets:retrieve 权限）
curl -sS -X POST "$NEWCOZE_API_BASE/v1/datasets/retrieval" \
  -H "Authorization: Bearer $NEWCOZE_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"knowledge_id":"你的知识库ID","query":"保修政策","retrieval_setting":{"top_k":3,"score_threshold":0},"search_type":"semantic"}'
```

知识库检索注意：服务端只读取 `retrieval_setting.top_k` 与 `retrieval_setting.score_threshold`，放在 JSON 顶层的 `top_k` 会被忽略。显式指定 `search_type: "hybrid"` 时若未开启 `enable_rerank`，`score_threshold` 必须保持为 `0`。

### 官方 SDK 与 MCP Server

> **包注册中心发布状态（重要）**：以下所有 SDK 与 MCP Server 目前均**尚未发布到公共包注册中心**（实测 npm `@newcoze/api`、PyPI `newcoze` 与 `newcoze-mcp-server`、Maven Central `com.newcoze:newcoze-api` 均返回 404）。GitHub 仓库均已公开（默认分支 `main`，暂无 Release Tag）。请按各仓库 README 的**源码安装**说明安装；注册中心发布计划仅为后续规划。

| 语言 / 组件 | 包名 / 坐标 | 仓库 | 安装方式概要 | 在线文档（规划域名，部署后生效） |
| --- | --- | --- | --- | --- |
| Python | `newcoze` 1.0.0 | [newcoze-py](https://github.com/newcoze/newcoze-py) | `pip install git+https://github.com/newcoze/newcoze-py.git` | [中文](https://docs.newcoze.com/sdk/python/quickstart) / [English](https://docs.newcoze.com/en/sdk/python/quickstart) |
| JavaScript / TypeScript | `@newcoze/api` 1.0.0 | [newcoze-js](https://github.com/newcoze/newcoze-js) | 克隆后 `npm install && npm run build`，再 `npm pack` 或 `--install-links` 安装 | [中文](https://docs.newcoze.com/sdk/js/quickstart) / [English](https://docs.newcoze.com/en/sdk/js/quickstart) |
| Go | `github.com/newcoze/newcoze-go` | [newcoze-go](https://github.com/newcoze/newcoze-go) | `go get github.com/newcoze/newcoze-go@main`（伪版本） | [中文](https://docs.newcoze.com/sdk/go/quickstart) / [English](https://docs.newcoze.com/en/sdk/go/quickstart) |
| Java | `com.newcoze:newcoze-api:1.0.0` | [newcoze-java](https://github.com/newcoze/newcoze-java) | 克隆后本地 `mvn install` 到本地仓库 | [中文](https://docs.newcoze.com/sdk/java/quickstart) / [English](https://docs.newcoze.com/en/sdk/java/quickstart) |
| C | `libnewcoze_api.a`（1.0.0） | [newcoze-c](https://github.com/newcoze/newcoze-c) | 递归克隆子模块后 CMake `add_subdirectory` 或 `install` + `find_package` | [中文](https://docs.newcoze.com/sdk/c/quickstart) / [English](https://docs.newcoze.com/en/sdk/c/quickstart) |
| MCP Server | `newcoze-mcp-server` 1.0.0 | [newcoze-mcp-server](https://github.com/newcoze/newcoze-mcp-server) | 与 `newcoze-py` 在**同一条 pip 命令**中从源码安装；stdio 传输，提供 8 个工具 | [中文](https://docs.newcoze.com/sdk/mcp-server) / [English](https://docs.newcoze.com/en/sdk/mcp-server) |

跨语言通用约定：

- **对话接口均为流式**：底层 `/v1/workflows/chat` 只提供 SSE。所有 5 个语言 SDK 的对话方法都只暴露流式调用（Python `chat.stream`、JS `workflows.chat.stream`、Go `Workflows.Chat.Stream`、Java `chat().stream`、C `newcoze_workflows_chat_stream`）。需要一次性完整回复时请聚合增量消息或 `completed` 事件。
- 各 SDK 的详细参数与踩坑点见各自仓库 README 及上方文档深链。

## 文档与参考链接

> 以下 `docs.newcoze.com` 链接为官方文档站规划地址（计划部署于 Cloudflare Pages，当前尚未正式上线）：

- 文档首页：[中文](https://docs.newcoze.com/) | [English](https://docs.newcoze.com/en/)
- 安装与部署指南：[中文](https://docs.newcoze.com/guide/installation) | [English](https://docs.newcoze.com/en/guide/installation)
- 快速入门指南：[中文](https://docs.newcoze.com/guide/quickstart) | [English](https://docs.newcoze.com/en/guide/quickstart)
- OpenAPI 接口概览与认证：[API 概览](https://docs.newcoze.com/api/) | [认证与鉴权](https://docs.newcoze.com/api/authentication) | [English](https://docs.newcoze.com/en/api/)
- SDK 总览与选型：[中文](https://docs.newcoze.com/sdk/) | [English](https://docs.newcoze.com/en/sdk/)
- 本仓库离线 OpenAPI 规范文件：[`docs/openapi.yaml`](./docs/openapi.yaml)

## 开源协议与版权声明

本项目基于 **Apache License 2.0** 开源（见 [`LICENSE`](./LICENSE)）。项目源于 [Coze Studio](https://github.com/coze-dev/coze-studio) 并进行了大量修改（`Newcoze Modifications`），各文件头部保留了原始 `coze-dev Authors` 与 `newcoze Authors` 的版权与修改声明。

各语言 SDK 与 MCP Server 仓库采用 **MIT License** 开源。
