# Newcoze OpenAPI v1 规范

本文档定义 Newcoze 对外开放的唯一权威 OpenAPI 契约（机器可读规范见 [openapi.yaml](./openapi.yaml)），作为主服务后端、前端调试客户端以及全部多语言 SDK（Go / Python / JS & TS / Java / C）与 MCP Server 的统一对齐基准。

## 设计原则

- **职责分离**：资源编排、知识库文档/分片/图片管理与测试发布均在 Studio（`/api/*`）完成；OpenAPI（`/v1/*`）仅提供生产态**运行时调用**与**外部 AI 工具/MCP 参数自发现**能力。
- **三大一等业务单元**：**工作流（Workflow）**、**对话流（ChatFlow）**、**知识库（Dataset）** 同等优先级，均归口统一复数 RESTful 路径 `/v1/workflows/*` 与 `/v1/datasets*`（无 `/open_api/*`、无单数 `/v1/workflow/*`、无独立会话/消息 CRUD 接口）。
- **零 `bot_id` / 零 `user_id`**：鉴权采用空间绑定 API Key，服务端自动推导 `space_id`；所有请求/响应均不携带 `user_id`、`bot_id`、`app_id`、`connector_id`、`space_id`/`workspace_id`。
- **64 位整数 ID 序列化**：所有资源 ID（`workflow_id`、`execute_id`、`conversation_id`、`section_id`、`dataset_id`、`release_id`、`document_id`、`slice_id`、`id`）在 JSON 中均以**字符串**表示，避免前端与跨语言精度丢失。
- **仅暴露可对外服务的资源**：OpenAPI 仅返回**已发布**（`published_online`）的工作流/对话流与**已启用且已发布稳态版本**（或外部库）的知识库；未发布草稿不出现在工作流列表且详情默认拒绝，禁用或未发布版本的知识库不出现在知识库列表且检索返回错误。资源详情响应只返回必要业务字段，不返回 `icon_uri`、`icon_url`、`created_at`、`updated_at` 等展示/时间字段（运行记录与版本发布时间字段除外）。

---

## 鉴权、作用域与通用约定

### 鉴权 Header 与 API Key 格式
```http
Authorization: Bearer sk-<space_api_key>
Content-Type: application/json
```
- 生产态空间 API Key 统一以 **`sk-`** 为前缀，在管理后台 `/admin/api-keys` 创建。
- 每个 API Key 可配置 **`scopes`**（默认 `["*"]` 表示全量权限），支持精确匹配与 `<domain>:*` 通配：
  - `workflows:read`：`GET /v1/workflows`、`GET /v1/workflows/:workflow_id`、`GET /v1/workflows/:workflow_id/run_histories/:execute_id`
  - `workflows:run`：`POST /v1/workflows/run`、`stream_run`、`resume`、`stream_resume`、`chat`、`chat/clear`
  - `datasets:read`：`GET /v1/datasets`、`GET /v1/datasets/:dataset_id/versions`
  - `datasets:retrieve`：`POST /v1/datasets/retrieval`
- 内部 Web Studio 临时调试令牌使用 `nczweb_` 前缀（最长 15 分钟，强绑定用户在线状态与空间成员角色；空间 `viewer` 角色严禁调用执行/清理类接口）。生产态 `sk-` API Key **严禁**使用 `is_debug=true` 或 `execute_mode="DEBUG"`，传入一律返回 `403 Forbidden`。

### 链路追踪与响应头
- 所有 `/v1/*` 响应（含成功、错误、SSE 流式响应）均携带 **`X-Log-ID`** 响应头，同时 JSON 响应体中包含 `detail.logid` 字段用于全链路排查。
- 幂等与限流约定：
  - 客户端可按需传递 `Idempotency-Key` 请求头以便上层网关/代理去重；
  - 触发限流时返回 `429 Too Many Requests`，并携带 `Retry-After`、`X-RateLimit-Limit`、`X-RateLimit-Remaining` 响应头。

### HTTP 状态码与错误约定

| HTTP 状态码 | 典型场景 | 响应体特征 |
|---|---|---|
| `200 OK` | 请求成功，或业务级错误（如工作流未发布/执行失败） | `{"code":0,"msg":"","data":...,"detail":{"logid":"..."}}` 或业务错误码 `code != 0` |
| `400 Bad Request` | JSON 语法错误、字段类型不匹配、参数校验失败 | `{"code":400,"msg":"...","detail":{"logid":"..."}}`（检索接口同时含 `error_code`/`error_msg`） |
| `401 Unauthorized` | 缺少或无效/过期/已吊销的 Bearer Token | `{"code":401,"msg":"...","detail":{"logid":"..."}}` |
| `403 Forbidden` | 跨空间访问、API Key `scopes` 不足、或生产 `sk-` Key 传入 `is_debug=true` / `execute_mode="DEBUG"` | `{"code":403,"msg":"...","detail":{"logid":"..."}}` |
| `404 Not Found` | 路径不存在、知识库或发布版本不存在 | `{"code":404,"msg":"...","detail":{"logid":"..."}}` |
| `429 Too Many Requests` | 触发频率限制 | 含 `Retry-After` / `X-RateLimit-*` 响应头 |
| `500 Internal Server Error` | 服务内部异常 | `{"code":500,"msg":"internal server error","detail":{"logid":"..."}}` |

### 通用响应结构（非流式）
```json
{
  "code": 0,
  "msg": "",
  "data": {},
  "detail": {
    "logid": "550e8400-e29b-41d4-a716-446655440000"
  }
}
```
- `code = 0` 表示成功；非 `0` 表示失败，`msg` 为错误描述。
- `detail.logid` 与响应头 `X-Log-ID` 一致，用于链路排查。

### 通用子对象

#### `Usage`
```json
{
  "input_count": 50,
  "output_count": 100,
  "token_count": 150
}
```

#### `InterruptData`
```json
{
  "event_id": "7404831988202520614/6302059919516746633",
  "type": 2,
  "data": "{\"content_type\":\"text\",\"content\":\"请输入您的姓名\"}",
  "required_parameters": {
    "name": {
      "type": "string",
      "required": true,
      "description": "用户姓名"
    }
  }
}
```
- `type`：`2` = 问答节点中断，`5` = 输入节点中断。

---

## 端点总览（共 12 个）

| 业务单元 | # | Method | Path | 所需 Scope | 用途 |
|---|---|---|---|---|---|
| **工作流** | 1 | `GET` | `/v1/workflows` | `workflows:read` | 发现空间内已发布的工作流与对话流列表 |
| | 2 | `GET` | `/v1/workflows/:workflow_id` | `workflows:read` | 查询已发布工作流详情及输入/输出参数 Schema |
| | 3 | `POST` | `/v1/workflows/run` | `workflows:run` | 同步或异步执行工作流 |
| | 4 | `POST` | `/v1/workflows/stream_run` | `workflows:run` | 流式执行工作流（SSE） |
| | 5 | `POST` | `/v1/workflows/resume` | `workflows:run` | 非流式恢复中断的工作流 |
| | 6 | `POST` | `/v1/workflows/stream_resume` | `workflows:run` | 流式恢复中断的工作流（SSE） |
| | 7 | `GET` | `/v1/workflows/:workflow_id/run_histories/:execute_id` | `workflows:read` | 查询异步工作流执行结果 |
| **对话流** | 8 | `POST` | `/v1/workflows/chat` | `workflows:run` | 流式执行对话流（SSE），自动建会话或复用会话 |
| | 9 | `POST` | `/v1/workflows/chat/clear` | `workflows:run` | 清除指定会话上下文（重置 `section_id`） |
| **知识库** | 10 | `GET` | `/v1/datasets` | `datasets:read` | 发现空间内已启用的知识库列表（含自建已发布库与外部库） |
| | 11 | `POST` | `/v1/datasets/retrieval` | `datasets:retrieve` | 知识库 RAG 检索召回（兼容 Dify External Knowledge API + 版本号） |
| | 12 | `GET` | `/v1/datasets/:dataset_id/versions` | `datasets:read` | 查询知识库可用发布版本列表（`vX.Y.Z`） |

---

## 一、工作流（Workflows）

### 1. 查询工作流/对话流列表
`GET /v1/workflows`

**Query 参数**
| 参数 | 类型 | 必选 | 默认值 | 说明 |
|---|---|---|---|---|
| `workflow_mode` | string | 否 | 空（全部） | `workflow` \| `chatflow` |
| `page_num` | integer | 否 | `1` | 页码（≥ 1） |
| `page_size` | integer | 否 | `20` | 每页数量（1 ~ 100） |

**响应 `data`**
```json
{
  "items": [
    {
      "workflow_id": "7507120000000000001",
      "workflow_name": "weather_query",
      "workflow_mode": "workflow",
      "description": "查询指定城市天气",
      "latest_version": "v0.0.1"
    }
  ],
  "has_more": false,
  "total_count": 1
}
```

> 列表**仅返回已发布（`published_online`）**的工作流/对话流；草稿、未发布工作流不会出现在列表中。列表不再支持 `publish_status` 参数（传入会被忽略），也不返回 `icon_url`、`created_at`、`updated_at`。

---

### 2. 查询工作流/对话流详情与参数 Schema
`GET /v1/workflows/:workflow_id`

仅可查询**已发布**的工作流/对话流；未发布工作流在非调试模式下返回业务错误（Workflow not published）。

**Query 参数**
| 参数 | 类型 | 必选 | 默认值 | 说明 |
|---|---|---|---|---|
| `include_input_output` | boolean | 否 | `false` | 为 `true` 时返回开始节点 `input` 与结束节点 `output` Schema，供外部 AI 工具自动构造调用参数 |
| `is_debug` | boolean | 否 | `false` | Studio 内部试运行读取草稿及对话流角色配置（**严格限定 `nczweb_` 令牌**，生产 `sk-` Key 传入返回 `403 Forbidden`） |

**响应 `data`**
```json
{
  "workflow_detail": {
    "workflow_id": "7507120000000000001",
    "workflow_name": "customer_support",
    "workflow_mode": "chatflow",
    "description": "智能客服对话流",
    "latest_version": "v0.0.2"
  },
  "input": {
    "parameters": {
      "USER_INPUT": {
        "type": "string",
        "required": true,
        "description": "用户输入"
      },
      "CONVERSATION_ID": {
        "type": "string",
        "required": false,
        "description": "会话 ID（运行时由系统自动注入）"
      },
      "order_id": {
        "type": "string",
        "required": false,
        "description": "订单号",
        "default_value": ""
      }
    }
  },
  "output": {
    "terminate_plan": "return_variables",
    "parameters": {
      "reply": { "type": "string" }
    },
    "content": ""
  },
  "chat_flow_role": {}
}
```
> `input` 与 `output` 仅在 `include_input_output=true` 时返回；`chat_flow_role` 仅在对话流配置了角色/开场白时返回（且不包含内部 `connector_id` 字段）。详情响应不再返回 `icon_url`、`created_at`、`updated_at`。

---

### 3. 执行工作流（同步 / 异步）
`POST /v1/workflows/run`

**Request Body**
| 参数 | 类型 | 必选 | 说明 |
|---|---|---|---|
| `workflow_id` | string | 是 | 已发布的工作流 ID |
| `parameters` | object \| string | 否 | 开始节点输入参数（支持 JSON 对象或 JSON 字符串） |
| `is_async` | boolean | 否 | 默认 `false`（同步）；`true` 为异步执行，立即返回 `execute_id` |
| `workflow_version` | string | 否 | 指定已发布版本号；省略则执行最新已发布版本 |

**响应**
```json
{
  "code": 0,
  "msg": "",
  "data": "{\"output\":\"杭州今天小雨\"}",
  "execute_id": "7431040978805850001",
  "debug_url": "https://host/work_flow?execute_id=...&space_id=...&workflow_id=...",
  "usage": { "input_count": 50, "output_count": 100, "token_count": 150 },
  "interrupt_data": null,
  "detail": { "logid": "..." }
}
```
- 异步模式下 `data` 为空，通过 `GET /v1/workflows/:workflow_id/run_histories/:execute_id` 轮询结果。
- 同步模式触发中断时，返回 `interrupt_data`（调用 `POST /v1/workflows/resume` 恢复）。

---

### 4. 执行工作流（流式响应）
`POST /v1/workflows/stream_run`

**Request Body**
| 参数 | 类型 | 必选 | 说明 |
|---|---|---|---|
| `workflow_id` | string | 是 | 已发布的工作流 ID |
| `parameters` | object \| string | 否 | 开始节点输入参数 |
| `workflow_version` | string | 否 | 指定已发布版本号 |

**SSE 响应事件（`text/event-stream`）**
| `event` | `data` JSON 结构 |
|---|---|
| `Message` | `{"content":"...","content_type":"text","node_id":"...","node_title":"...","node_type":"...","node_seq_id":"0","node_is_finish":false,"usage":{...}}` |
| `Interrupt` | `{"interrupt_data":{"event_id":"...","type":2,"data":"...","required_parameters":{...}}}` |
| `Error` | `{"error_code":4000,"error_message":"...","debug_url":"..."}` |
| `Done` | `{"debug_url":"..."}` |

> 所有 SSE `Error` 事件的 `data` 均为合法 JSON 对象，绝不返回裸文本错误。

---

### 5. 恢复运行工作流（非流式）
`POST /v1/workflows/resume`

**Request Body**
| 参数 | 类型 | 必选 | 说明 |
|---|---|---|---|
| `workflow_id` | string | 是 | 工作流 ID |
| `event_id` | string | 是 | 中断事件 ID（来自 `interrupt_data.event_id`） |
| `resume_data` | string | 是 | 恢复输入数据 |
| `interrupt_type` | integer | 是 | 中断类型（来自 `interrupt_data.type`） |

**响应**：与 `POST /v1/workflows/run` 结构完全一致（原执行为同步则同步返回，原执行为异步则异步返回 `execute_id`）。

---

### 6. 恢复运行工作流（流式响应）
`POST /v1/workflows/stream_resume`

**Request Body**：与 `POST /v1/workflows/resume` 相同。  
**SSE 响应事件**：与 `POST /v1/workflows/stream_run` 相同。

---

### 7. 查询工作流异步执行结果
`GET /v1/workflows/:workflow_id/run_histories/:execute_id`

**响应 `data`**（数组，兼容标准历史结构）
```json
{
  "code": 0,
  "msg": "",
  "data": [
    {
      "execute_id": "7431040978805850001",
      "workflow_id": "7507120000000000001",
      "execute_status": "Success",
      "run_mode": 2,
      "create_time": 1752060786,
      "update_time": 1752060790,
      "input": "{\"city\":\"杭州\"}",
      "output": "{\"output\":\"杭州今天小雨\"}",
      "usage": { "input_count": 50, "output_count": 100, "token_count": 150 },
      "debug_url": "...",
      "error_code": "",
      "error_message": "",
      "logid": "..."
    }
  ],
  "detail": { "logid": "..." }
}
```
- `execute_status`：`Running` \| `Success` \| `Fail` \| `Interrupted`。
- `run_mode`：`0` = Sync，`1` = Stream，`2` = Async。

---

## 二、对话流（ChatFlows）

对话流复用上述 `GET /v1/workflows?workflow_mode=chatflow` 与 `GET /v1/workflows/:workflow_id?include_input_output=true` 进行自发现与参数探测。所有对话均直接从 `POST /v1/workflows/chat` 发起，服务端自动管理会话生命周期与编排上下文。

### 8. 执行对话流（流式响应）
`POST /v1/workflows/chat`

**Request Body**
| 参数 | 类型 | 必选 | 说明 |
|---|---|---|---|
| `workflow_id` | string | 是 | 对话流 ID（须为 `chatflow` 模式） |
| `message` | object | 是 | 本轮单条用户输入：`{"content":"你好","content_type":"text","meta_data":{}}`。`content_type` 默认 `"text"`，也支持 `"object_string"`（JSON 数组，项含 `type`、`text` 或 `file_url` / 空间内 `file_id`） |
| `conversation_id` | string | 否 | 省略则自动新建会话并在 SSE 事件中返回 `conversation_id`；传入则校验归属该空间与对话流并复用上下文 |
| `parameters` | object \| string | 否 | 除 `USER_INPUT`、`CONVERSATION_ID` 外的自定义开始节点入参 |
| `workflow_version` | string | 否 | 指定已发布版本号；省略则执行最新已发布版本 |
| `execute_mode` | string | 否 | 内部调试保留字段（`"DEBUG"` 表示试运行草稿，**严格限定 `nczweb_` 令牌**，生产 `sk-` Key 传入返回 `403 Forbidden`） |
| `suggest_reply_info` | object | 否 | 推荐回复配置（`suggest_reply_mode`、`customized_suggest_prompt`） |

> 服务端自动将 `message` 注入开始节点 `USER_INPUT`，并将新建或复用的 `conversation_id` 注入开始节点 `CONVERSATION_ID`。若该会话处于中断等待恢复状态，再次调用本接口将自动恢复中断执行。

**SSE 响应事件（`text/event-stream`）**
| `event` | `data` JSON 示例 |
|---|---|
| `conversation.chat.created` | `{"id":"<run_id>","conversation_id":"<conv_id>","workflow_id":"<wf_id>","section_id":"<sec_id>","execute_id":"<exec_id>","status":"created"}` |
| `conversation.chat.in_progress` | `{"id":"<run_id>","conversation_id":"<conv_id>","workflow_id":"<wf_id>","section_id":"<sec_id>","execute_id":"<exec_id>","status":"in_progress"}` |
| `conversation.message.delta` | `{"id":"<msg_id>","chat_id":"<run_id>","conversation_id":"<conv_id>","workflow_id":"<wf_id>","section_id":"<sec_id>","role":"assistant","type":"answer","content":"你","content_type":"text"}` |
| `conversation.message.completed` | `{"id":"<msg_id>","chat_id":"<run_id>","conversation_id":"<conv_id>","workflow_id":"<wf_id>","section_id":"<sec_id>","role":"assistant","type":"answer","content":"你好！","content_type":"text"}`（推荐回复时 `type="follow_up"`） |
| `conversation.chat.requires_action` | `{"id":"<run_id>","conversation_id":"<conv_id>","workflow_id":"<wf_id>","section_id":"<sec_id>","execute_id":"<exec_id>","status":"requires_action"}` |
| `conversation.chat.completed` | `{"id":"<run_id>","conversation_id":"<conv_id>","workflow_id":"<wf_id>","section_id":"<sec_id>","execute_id":"<exec_id>","status":"completed","usage":{"input_count":50,"output_count":100,"token_count":150}}` |
| `conversation.chat.failed` | `{"id":"<run_id>","conversation_id":"<conv_id>","workflow_id":"<wf_id>","section_id":"<sec_id>","execute_id":"<exec_id>","status":"failed"}` |
| `error` | `{"code":4000,"msg":"...","debug_url":"..."}`（`code` 为整数） |
| `done` | `{"debug_url":"..."}` |

---

### 9. 清除对话流会话上下文
`POST /v1/workflows/chat/clear`

为指定会话生成新的 `section_id`，使后续多轮编排节点不再携带之前的历史上下文。

**Request Body**
| 参数 | 类型 | 必选 | 说明 |
|---|---|---|---|
| `conversation_id` | string | 是 | 待清除上下文的会话 ID |
| `workflow_id` | string | 否 | 若传入，额外校验该会话归属于此对话流 |

**响应**
```json
{
  "code": 0,
  "msg": "",
  "data": {
    "id": "7563957783431749999",
    "conversation_id": "7563957783431741441",
    "workflow_id": "7507120000000000001"
  },
  "detail": { "logid": "..." }
}
```
- `data.id` 为新生成的 `section_id`。

---

## 三、知识库（Datasets）

知识库文档、分片与版本发布在 Studio 中完成；OpenAPI 仅提供运行时自发现、版本列表查询与稳态版本 RAG 检索召回接口。

### 10. 查询知识库列表
`GET /v1/datasets`

**Query 参数**
| 参数 | 类型 | 必选 | 默认值 | 说明 |
|---|---|---|---|---|
| `name` | string | 否 | 空 | 按名称模糊搜索 |
| `page_num` | integer | 否 | `1` | 页码（≥ 1） |
| `page_size` | integer | 否 | `20` | 每页数量（1 ~ 100） |

**响应 `data`**
```json
{
  "dataset_list": [
    {
      "dataset_id": "7446689358658300001",
      "name": "产品手册",
      "description": "面向客户的产品使用指南",
      "source_type": 0,
      "latest_version": "v1.0.0",
      "latest_release_id": "9001",
      "doc_count": 12,
      "slice_count": 340
    }
  ],
  "total_count": 1,
  "has_more": false
}
```

> 仅返回 `status=1`（启用）且具备已发布稳态版本（或 `source_type=1` 外部知识库）的知识库；未发布草稿或已禁用知识库不会出现在列表中。列表不返回 `icon_uri`、`status`、`created_at`、`updated_at`。
> - `source_type`：`0` = 内置向量知识库，`1` = 外部知识库（此时 `latest_version` 固定为 `"external"`）。

---

### 11. 知识库检索召回（兼容 Dify External Knowledge API + 稳态版本号）
`POST /v1/datasets/retrieval`

兼容 **Dify External Knowledge API** 协议（标准客户端可直接配置 Endpoint 为 `https://<host>/v1/datasets`，自动请求 `/v1/datasets/retrieval`），并在请求与响应中增加了 Newcoze 稳态发布版本号字段。

**Request Body**
| 参数 | 类型 | 必选 | 默认值 | 说明 |
|---|---|---|---|---|
| `knowledge_id` | string | 是 | - | 知识库 ID（也支持 `<id>@<version>` 简写，便于无独立版本框的第三方 Dify 客户端锁定版本） |
| `version` | string | 否 | `"latest"` | 稳态发布版本选择器：`vX.Y.Z` / `"latest"` / `"external"`（外部知识库） |
| `query` | string | 是 | - | 检索查询语句 |
| `retrieval_setting` | object | 否 | - | 检索参数：`{ "top_k": 5, "score_threshold": 0.5 }`（`top_k` 范围 1~50，`score_threshold` 范围 0~1） |
| `search_type` | string | 否 | 自动 | Newcoze 扩展：`semantic` \| `full_text` \| `hybrid`（未传且 `score_threshold > 0` 时默认 `semantic`，否则 `hybrid`） |
| `enable_rerank` | boolean | 否 | `false` | Newcoze 扩展：是否启用重排模型 |

**响应**
```json
{
  "records": [
    {
      "content": "通过空间 API Key 即可调用 /v1/workflows/chat 发起对话……",
      "score": 0.892,
      "title": "快速入门.md",
      "metadata": {
        "slice_id": "7500000000000000101",
        "document_id": "750000000000000010",
        "knowledge_id": "7446689358658300001",
        "version": "v1.0.0",
        "release_id": "9001",
        "manifest_hash": "a1b2c3..."
      }
    }
  ],
  "knowledge_id": "7446689358658300001",
  "version": "v1.0.0",
  "release_id": "9001",
  "manifest_hash": "a1b2c3..."
}
```

**错误响应（兼容 Dify `error_code`/`error_msg` 与 Newcoze `code`/`msg` + `detail.logid`）**
```json
{
  "error_code": 1001,
  "error_msg": "invalid knowledge version selector: draft",
  "code": 105000045,
  "msg": "invalid knowledge version selector: draft",
  "detail": {
    "logid": "550e8400-e29b-41d4-a716-446655440000"
  }
}
```

---

### 12. 查询知识库发布版本列表
`GET /v1/datasets/:dataset_id/versions`

查询指定已启用知识库的稳态发布版本列表（按 `published_at DESC` 倒序）。

**Path / Query 参数**
| 参数 | 位置 | 类型 | 必选 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `dataset_id` | path | string | 是 | - | 知识库 ID |
| `page_num` | query | integer | 否 | `1` | 页码（≥ 1） |
| `page_size` | query | integer | 否 | `20` | 每页数量（1 ~ 100） |

**响应 `data`**
```json
{
  "versions": [
    {
      "dataset_id": "7446689358658300001",
      "version": "v1.0.0",
      "release_id": "9001",
      "doc_count": 12,
      "slice_count": 340,
      "manifest_hash": "a1b2c3...",
      "published_at": 1752060790000
    }
  ],
  "total_count": 1,
  "has_more": false
}
```

---

## SDK 方法映射约定

各语言 SDK（Go / Python / JS & TS / Java / C）均仅保留 `TokenAuth` 鉴权（`Authorization: Bearer sk-...`），自动读取 `X-Log-ID`，并按以下一致结构映射全部 12 个端点：

| 端点 | Go (`NewcozeAPI`) | Python (`Newcoze` / `AsyncNewcoze`) | JS/TS (`NewcozeAPI`) | Java (`NewcozeAPI`) | C (`newcoze_*`) | MCP Tool |
|---|---|---|---|---|---|---|
| `GET /v1/workflows` | `Workflows.List` | `workflows.list` | `workflows.list` | `workflows().list` | `newcoze_workflows_list` | `list_workflows` |
| `GET /v1/workflows/:id` | `Workflows.Retrieve` | `workflows.retrieve` | `workflows.retrieve` | `workflows().retrieve` | `newcoze_workflows_retrieve` | `get_workflow_info` |
| `POST /v1/workflows/run` | `Workflows.Runs.Create` | `workflows.runs.create` | `workflows.runs.create` | `workflows().runs().create` | `newcoze_workflows_runs_create` | `run_workflow` |
| `POST /v1/workflows/stream_run` | `Workflows.Runs.Stream` | `workflows.runs.stream` | `workflows.runs.stream` | `workflows().runs().stream` | `newcoze_workflows_runs_stream` | - |
| `POST /v1/workflows/resume` | `Workflows.Runs.Resume` | `workflows.runs.resume` | `workflows.runs.resume` | `workflows().runs().resume` | `newcoze_workflows_runs_resume` | - |
| `POST /v1/workflows/stream_resume` | `Workflows.Runs.StreamResume` | `workflows.runs.stream_resume` | `workflows.runs.streamResume` | `workflows().runs().streamResume` | `newcoze_workflows_runs_stream_resume` | - |
| `GET /v1/workflows/:id/run_histories/:exec` | `Workflows.Runs.Histories.Retrieve` | `workflows.runs.run_histories.retrieve` | `workflows.runs.history` | `workflows().runs().histories().retrieve` | `newcoze_workflows_runs_history` | - |
| `POST /v1/workflows/chat` | `Workflows.Chat.Stream` | `workflows.chat.stream` | `workflows.chat.stream` | `workflows().chat().stream` | `newcoze_workflows_chat_stream` | `chat_with_workflow` |
| `POST /v1/workflows/chat/clear` | `Workflows.Chat.Clear` | `workflows.chat.clear` | `workflows.chat.clear` | `workflows().chat().clear` | `newcoze_workflows_chat_clear` | `clear_chat_context` |
| `GET /v1/datasets` | `Datasets.List` | `datasets.list` | `datasets.list` | `datasets().list` | `newcoze_datasets_list` | `list_datasets` |
| `POST /v1/datasets/retrieval` | `Datasets.Retrieve` | `datasets.retrieve` | `datasets.retrieve` | `datasets().retrieve` | `newcoze_datasets_retrieve` | `retrieve_dataset` |
| `GET /v1/datasets/:id/versions` | `Datasets.ListVersions` | `datasets.list_versions` | `datasets.listVersions` | `datasets().listVersions` | `newcoze_datasets_list_versions` | `list_dataset_versions` |
