<div align="center">

<img src="frontend/packages/components/bot-icons/src/assets/icons/icon_newcoze_logo.svg" alt="Newcoze Logo" width="76" height="76" />

# Newcoze（纽扣）

**面向企业内部自建 AI 应用的产研协同低代码平台**

<p>
  <a href="#定位与核心价值">定位与价值</a> •
  <a href="#架构简化">极简架构</a> •
  <a href="#功能清单">功能清单</a> •
  <a href="#快速开始">快速开始</a> •
  <a href="#开发指南">开发指南</a> •
  <a href="#开源协议与版权声明">开源声明</a>
</p>
<p>
  <img alt="License" src="https://img.shields.io/badge/license-Apache%202.0-2B5CFF.svg">
  <img alt="Go Version" src="https://img.shields.io/badge/Go-%3E%3D%201.27-2B5CFF.svg">
  <img alt="Node Version" src="https://img.shields.io/badge/Node.js-%3E%3D%2024-2B5CFF.svg">
  <img alt="Infra" src="https://img.shields.io/badge/Infra-PostgreSQL%20%2B%20Redis-2B5CFF.svg">
</p>

中文 | [English](README.en.md)

</div>

## 定位与核心价值

**Newcoze（纽扣）** 是基于 Apache-2.0 开源项目 [Coze Studio](https://github.com/coze-dev/coze-studio) 深度重构与持续演进的企业级 AI 应用开发平台。

在企业内部自建 AI 应用的真实场景中，往往存在典型的产研协同痛点：
- 产品团队需要频繁调整提示词（Prompt）、模型参数、知识库切分策略与多步工作流，并在不同模型间对比评测效果，但不应每次微调都排队等待研发发版；
- 研发团队擅长业务系统架构、权限安全、稳定性保障与工程集成，但不应把大量精力消耗在反复修改提示词、调参和手工测模型效果等低工程价值工作上。

**Newcoze 的核心理念是让产品团队与研发团队各司其职**：
- **产品团队在低代码 Studio 专注 AI 编排与调试**：围绕**工作流、对话流、知识库**三大核心能力及插件、提示词、数据库资源，按空间严格隔离管理并支持空间内共享星标置顶；
- **研发团队通过 OpenAPI 与空间级 API Key 专注产品集成**：由管理员在管理后台统一生成绑定空间的 API Key，以稳定契约调用已发布的工作流/对话流 API，空间成员仅在界面编排调试、无法获取 API Key。

## 架构简化

相比原版依赖 MySQL、Elasticsearch、Milvus、MinIO、NSQ、Etcd 等近十种外部中间件的重型部署，Newcoze 将运行期外部基础设施彻底收敛为 **仅依赖 PostgreSQL 与 Redis**：

| 能力维度 | 原版依赖 | Newcoze 架构 |
| --- | --- | --- |
| 业务数据库 | MySQL 8.4 | **PostgreSQL 18** |
| 向量检索（RAG） | Milvus | **PostgreSQL (`pgvector` HNSW)** |
| 全文检索 | Elasticsearch + SmartCN | **PostgreSQL (`pg_trgm` GIN 直查业务主表，零冗余索引表)** |
| 异步事件队列 | NSQ / RocketMQ / Kafka / Pulsar / NATS | **PostgreSQL (`sys_event_queue` `SKIP LOCKED` + `LISTEN/NOTIFY`)** |
| 分布式 ID | Redis | **PostgreSQL Leaf 号段表 (`sys_id_segment`)** |
| 缓存与工作流断点 | Redis | **Redis 7.4**（唯一另一必需外部依赖） |
| 文件与图标存储 | MinIO / S3 / TOS | 可视化热切换 **localfs**（内置 HMAC 签名，开箱即用）或 **S3 兼容存储**（切换不自动迁移历史文件） |
| Office 文档预览 | 商业服务 | 前端纯浏览器渲染 `.docx`（`docx-preview`）+ `pdfjs` 静态资源本地化（零额外容器与外网 CDN） |

## 功能清单

| **功能模块** | **功能点** |
| --- | --- |
| 工作流与对话流 | 拖拽式 DAG 编排（LLM、条件分支、循环、批处理、代码节点、HTTP、数据库等），支持只读成员试运行/调试 |
| 知识库与数据 | 文档/表格/图片知识库（`pgvector` + `pg_trgm` 混合检索）、自定义插件、提示词与结构化数据库，6 类资源独立列表管理 + 空间共享星标 |
| 管理后台 (`/admin`) | 统一 React + Semi 设计风格：用户管理（关闭自主注册）、空间与成员（编辑/只读，管理员不自动加入所有空间）、空间 API Key、模型管理、知识库配置、对象存储、代码沙箱、插件市场配置、系统与 SSRF 安全 |
| OpenAPI | 提供工作流/对话流执行与知识库检索（`/v1/workflows/run`、`/v1/workflows/stream_run`、`/v1/workflows/chat`、`/v1/datasets/retrieval` 等，规范见 [docs/openapi.md](docs/openapi.md) 与 [docs/openapi.yaml](docs/openapi.yaml)），仅允许空间级 `sk-` API Key 调用（支持 `scopes` 细粒度授权） |

## 快速开始

### 环境要求
- 最低配置：2 Core CPU、4 GB RAM
- 已安装 Docker 与 Docker Compose

### 一键部署（仅启动 PostgreSQL + Redis + 后端 + 前端）

1. 获取源码：
   ```bash
   git clone https://github.com/newcoze/newcoze.git
   cd newcoze
   ```

2. 准备环境变量并启动服务（前后端镜像均由本仓库源码本地构建）：
   ```bash
   # Linux / macOS
   make web

   # Windows 或手动执行
   cp ./docker/.env.example ./docker/.env
   # 建议先修改 docker/.env 中的 CONFIG_ENCRYPT_KEY、INIT_ADMIN_PASSWORD 和数据库密码
   # 如需内置 HTTPS，可设置 USE_SSL=1、TLS_CERT_FILE 与 TLS_KEY_FILE
   docker compose -f ./docker/docker-compose.yml up -d --build
   ```

3. 登录管理后台并初始化空间：
   - 启动时 `migrate` init 容器自动执行数据库迁移（本地开发可运行 `cd backend && go run ./cmd/migrate`）；
   - 首次空库自动创建默认管理员：邮箱 `admin@newcoze.local`（通过 `INIT_ADMIN_EMAIL` / `INIT_ADMIN_PASSWORD` 配置，未设置密码时会在启动日志生成随机高强度密码）；
   - 访问 `http://localhost:8888/sign` 登录（已移除用户自主注册）；
   - 从左下角「管理后台」（仅管理员可见）进入 `/admin`，创建用户、空间、分配成员角色（编辑/只读）、生成空间 API Key 并配置模型/知识库（Embedding 与 Rerank）/对象存储/代码沙箱/系统设置（Server Host、文档入口、默认语言）/安全设置（登录会话、Cookie、CORS、SSRF 与外部数据库白名单）；
   - 访问 `http://localhost:8888/` 开始使用 Newcoze（未加入空间的用户会进入「未加入空间」提示页）。

> [!WARNING]
> **企业生产部署安全建议**：部署到公网或企业内网前，请务必修改 `docker/.env` 中的 `CONFIG_ENCRYPT_KEY`（32 字节随机主密钥）、`INIT_ADMIN_PASSWORD` 与数据库默认密码；在 `/admin/security` 限制 CORS 白名单、配置 Cookie `SameSite`/`Secure` 与审查 SSRF 策略；在 `/admin/storage` 配置对象存储（本地存储首次启动会自动生成随机 HMAC 签名密钥并加密入库），并优先使用托管的高可用 PostgreSQL + Redis 与 HTTPS 反向代理。

## 开发指南

### 技术栈
- **后端**：Go 1.27、CloudWeGo Hertz、CloudWeGo Eino、GORM + pgx/v5、go-redis/v9，遵循领域驱动设计（DDD）
- **前端**：Node.js 24、Rush 5.182 + pnpm 12、React 18.3、TypeScript 5.9、Rsbuild 1.7、Semi Design 2.105、Tailwind CSS 3.4、FlowGram

### 常用开发命令
```bash
# 安装前端依赖
rush update

# 构建前端并复制到本地后端静态目录
make fe

# 本地编译并运行后端服务（需本地或容器启动 PostgreSQL 与 Redis）
make server

# 仅编译后端二进制
make build_server

# 运行后端单元测试
cd backend && go test ./...

# 运行前端测试与代码检查
rush test
rush lint
```

更多迁移细节与 PostgreSQL 架构说明可参阅 [docs/postgres-migration.md](docs/postgres-migration.md) 与 [CLAUDE.md](CLAUDE.md)。

## 开源协议与版权声明

本项目遵循 **Apache License 2.0** 开源协议，完整协议文本见 [LICENSE](LICENSE)（及 [LICENSE-APACHE](LICENSE-APACHE)）。

- **上游来源**：Newcoze（纽扣）是 [Coze Studio](https://github.com/coze-dev/coze-studio)（`Copyright 2025 coze-dev Authors`）的修改衍生分支。
- **版权与修改声明规范（遵循 Apache-2.0 第 4(b)、4(c)、4(d) 条）**：
  - 所有继承自原项目的源文件均完整保留原始版权声明（`Copyright 2025 coze-dev Authors`）；
  - 分支整体修改说明记录在 [NOTICE](NOTICE) 与 Git 历史中，重大重写的上游源文件还会在文件头显著位置附带 Newcoze 修改声明（`This file has been modified by newcoze Authors ("newcoze Modifications"). All newcoze Modifications are Copyright 2026 newcoze Authors.`）；常规修改不改动原文件头；
  - 本分支全新创建的源文件使用 `Copyright 2026 newcoze Authors`；
  - 完整修改清单与说明详见 [NOTICE](NOTICE)，贡献者名单详见 [AUTHORS](AUTHORS)。

"Coze" 及相关名称、标识为其各自权利人的商标；本分支为独立维护的开源项目，与原项目及其维护者无任何隶属、合作或背书关系。

## 参与贡献与安全反馈

- **问题与贡献**：欢迎通过 [GitHub Issues](https://github.com/newcoze/newcoze/issues) 和 [Pull Requests](https://github.com/newcoze/newcoze/pulls) 参与共建，详情请参阅 [CONTRIBUTING.md](CONTRIBUTING.md) 与 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。
- **安全漏洞报告**：请勿在公开 Issue 中披露安全漏洞，请通过 GitHub Private Vulnerability Reporting 或邮件联系 [security@newcoze.com](mailto:security@newcoze.com)。

## 致谢

特别感谢以下优秀开源项目与社区：
- [Coze Studio](https://github.com/coze-dev/coze-studio) — 本项目的上游开源起点
- [CloudWeGo Eino](https://github.com/cloudwego/eino) — 智能体与工作流编排运行时框架
- [CloudWeGo Hertz](https://github.com/cloudwego/hertz) — 高性能 Go HTTP 框架
- [FlowGram](https://github.com/bytedance/flowgram.ai) — 工作流可视化画布引擎
- [pgvector](https://github.com/pgvector/pgvector) — PostgreSQL 向量检索扩展
