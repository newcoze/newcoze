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
- 内部 Web Studio 临时调试令牌使用 `nczweb_` 前缀（最长 15 分钟，强绑定用户在线状态与空间成员角色；空间 `viewer` 角色严禁调用执行/清理类接口）。
- 生产态 `sk-` API Key **严禁**使用调试参数，以下场景一律返回 **`403 Forbidden`**（响应体 `code` 为 `403`，`msg` 如 `debug mode is not allowed with production API key`）：
  - `GET /v1/workflows/:workflow_id` 携带 `is_debug=true`（query 参数）；
  - `POST /v1/workflows/run`、`stream_run`、`resume`、`stream_resume`、`chat` 请求体携带 `"is_debug": true`（含字符串 `"true"`）或 `"execute_mode": "DEBUG"`（大小写不敏感）。
- API Key 被禁用、吊销或超过有效期（创建时可指定 `expired_days`，见文末附录）时，调用 OpenAPI 返回 **`401 Unauthorized`**。
- 只读 API Key（仅具备 `:read` / `datasets:retrieve` 等只读 scope，或未授予写 scope）调用 `run` / `stream_run` / `resume` / `stream_resume` / `chat` / `chat/clear` 返回 **`403 Forbidden`**。

### 链路追踪与响应头
- 所有 `/v1/*` 响应（含成功、错误、SSE 流式响应）均携带 **`X-Log-ID`** 响应头，用于全链路排查。
- `logid` 获取规则：
  - 非流式 JSON 成功响应（`POST /v1/datasets/retrieval` 除外）与 JSON 错误响应体包含 `detail.logid`（部分错误响应同时附带顶层 `logid` 字段，二者一致）；
  - **`POST /v1/datasets/retrieval` 成功响应体不包装 `code`/`detail`，请直接从响应头 `X-Log-ID` 获取 `logid`**（其错误响应体含 `detail.logid`）；
  - SSE 流式响应的 `logid` 以响应头 `X-Log-ID` 为准（SSE `Error` 事件体中的 `logid` 字段如有，与之一致）。
- 幂等与限流约定：
  - 客户端可按需传递 `Idempotency-Key` 请求头以便上层网关/代理去重；
  - 触发限流时返回 `429 Too Many Requests`，并携带 `Retry-After`、`X-RateLimit-Limit`、`X-RateLimit-Remaining` 响应头。

### HTTP 状态码与错误约定

**前置错误一律返回真实非 2xx HTTP 状态码 + `application/json` 错误体**，包括流式接口（`stream_run`、`stream_resume`、`chat`）在开始推送 SSE 之前发生的前置错误——**绝不返回 HTTP 200 包装的前置错误，也不将前置鉴权/参数/未发布错误伪装成 SSE 流内事件**。

| HTTP 状态码 | 典型场景 | 响应体特征（`msg` 均已脱敏，不含 Go 堆栈） |
|---|---|---|
| `200 OK` | 请求成功；或非流式 `/v1/workflows/run`、`/resume` **进入执行后**的运行期节点失败 | 成功：`{"code":0,"msg":"","data":...,"detail":{"logid":"..."}}`（retrieval 成功体见第 11 节）；运行期业务失败：HTTP 200 且 `code != 0`、`msg` 为脱敏错误描述 |
| `400 Bad Request` | JSON 语法错误、字段类型不匹配、缺少必填参数（如 `workflow_id`）、`workflow_id` 非数字、`parameters` 无法解析；**工作流未发布或无可用发布版本**（`msg` 含 `not published`，如 `workflow is not published or no available release version`）；`event_id` 为空或格式非法（非 `<execute_id>/<event_id>` 正整数对）、`event_id` 与 `workflow_id` 不匹配、目标执行不处于中断态/重复恢复、输入恢复文本无法归属参数；对非 `chatflow` 调 `chat`；检索 `top_k` 不在 1~50 或 `score_threshold` 不在 0~1 | 工作流类：`{"code":400,"msg":"...","detail":{"logid":"..."},"logid":"..."}`；检索接口同时含 `code`（业务错误码，如 `105000xxx`）/`msg` 与 Dify 兼容 `error_code`/`error_msg`（见第 11 节） |
| `401 Unauthorized` | 缺少 `Authorization` 头、无效/已禁用/已过期/已吊销的 Bearer Token、API Key 未绑定有效空间 | `{"code":401,"msg":"authentication failed: ...","detail":{"logid":"..."},"logid":"..."}` |
| `403 Forbidden` | 跨空间访问（`msg` 如 `forbidden: no permission to access this resource`）、API Key `scopes` 不足或只读 Key 调写操作、`nczweb_` 令牌无对应角色权限、生产 `sk-` Key 传入 `is_debug=true` / `execute_mode="DEBUG"` | `{"code":403,"msg":"...","detail":{"logid":"..."},"logid":"..."}`（检索接口另含 `error_code` 1002/2002） |
| `404 Not Found` | 路径不存在；工作流 ID、指定 `workflow_version`、知识库、知识库发布版本、会话不存在；**`event_id` 格式合法但对应执行或中断事件不存在**（`msg` 含 `not found`，如 `event_id ... not found: execution ... does not exist`） | `{"code":404,"msg":"...","detail":{"logid":"..."},"logid":"..."}`（检索接口另含 `error_code` 2001） |
| `429 Too Many Requests` | 触发频率限制 | 含 `Retry-After` / `X-RateLimit-*` 响应头及 JSON 错误体 |
| `500 Internal Server Error` | 服务内部异常（`msg` 已脱敏） | `{"code":500,"msg":"...","detail":{"logid":"..."},"logid":"..."}` |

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
- 除「HTTP 200 + `code != 0` 的非流式运行期业务失败」外，所有前置/协议/权限/资源错误均以**非 2xx HTTP 状态码 + `code != 0` JSON 体**返回（此时 `code` 通常等于 HTTP 状态码 `400`/`401`/`403`/`404`）。
- `detail.logid` 与响应头 `X-Log-ID` 一致，用于链路排查；建议调用方优先读取响应头 `X-Log-ID` 并兼容 `detail.logid`（Python/JS/Go/Java/C 各 SDK 均已自动完成该兜底）。

### 流式接口错误契约（前置 JSON 错误 vs 流内 SSE Error 事件）

流式端点（`stream_run`、`stream_resume`、`chat`）存在两类互斥的错误形态：

1. **前置错误（流尚未开始）**：返回非 2xx 状态码与 `Content-Type: application/json` 错误 JSON（见上节表格）。各语言 SDK 在建立流时即同步抛出异常（Python `NewcozeAPIError`、JS/TS `APIError` 子类如 `AuthenticationError`/`PermissionDeniedError`/`BadRequestError` 且 `.status` 为真实 HTTP 状态码、Go `*newcoze.Error`、Java `NewcozeApiException`、C 返回 `NEWCOZE_ERROR_API`），异常中保留服务端 JSON 的 `code`/`msg` 与 `logid`（`detail.logid` 或 `X-Log-ID`）。
2. **流内错误（HTTP 200 SSE 已开始推送）**：业务节点执行中途失败时，服务端下发 SSE 错误事件并结束流。所有 SSE 错误事件的 `data` **均为合法 JSON 对象，绝不返回裸文本错误，也不包含 Go 堆栈**。
   - **`stream_run` / `stream_resume`**：`event: Error`
     ```json
     {
       "error_code": 305000002,
       "error_message": "节点执行失败的具体脱敏原因",
       "debug_url": "https://host/work_flow?execute_id=7431040978805850001&space_id=123456789&workflow_id=7507120000000000001",
       "logid": "550e8400-e29b-41d4-a716-446655440000"
     }
     ```
     - `error_code`（整数）：业务错误码（非 0）。
     - `error_message`（字符串）：脱敏后的错误描述。
     - `debug_url`（字符串）：包含**真实非 0 的 `workflow_id`、`space_id`、`execute_id` 三元组**参数的定位链接，不再是全 0 占位。
     - `logid`（字符串）：链路 ID（流读取器兜底错误帧可能仅含 `error_code`/`error_message`，请对 `logid`/`debug_url` 做可选兼容，缺失时回退读取响应头 `X-Log-ID`）。
     - 正常结束事件为 `event: Done`，`data` 为 `{"debug_url":"..."}`；中断事件为 `event: Interrupt`。
   - **`chat`**：`event: error`（小写）
     ```json
     {
       "code": 305000002,
       "msg": "节点执行失败的具体脱敏原因",
       "debug_url": "https://host/work_flow?execute_id=7431040978805850001&space_id=123456789&workflow_id=7507120000000000001"
     }
     ```
     - `code`（整数）、`msg`（字符串，已脱敏），`debug_url` 含真实三元组；执行失败时服务端先发送 `conversation.chat.failed`（`status: "failed"`），随后发送 `error` 事件（不保证随后还有 `done`）。`logid` 从响应头 `X-Log-ID` 获取（部分实现亦在 `data` 中带 `logid` 字段，SDK 已做兼容）。流读取器兜底错误帧至少包含 `code`/`msg`。

#### 各语言 SDK 遇错即抛默认行为与开关（默认全部开启）

**默认情况下，各语言 SDK 在流式迭代/接收过程中遇到上述 SSE `Error`/`error` 事件即抛出异常/错误，不会静默当成正常消息产出。** 若业务需要自行消费原始 Error 事件，可显式关闭该开关：

| 语言 / 客户端 | 默认行为（开启遇错即抛） | 异常类型与关键字段 | 关闭遇错即抛的精确参数与用法 | 关闭后 Error 事件的产出形态 |
|---|---|---|---|---|
| **Python**（`Client` / `AsyncClient`） | `workflows.runs.stream(...)`、`workflows.runs.stream_resume(...)`、`workflows.chat.stream(...)` 的 `raise_on_error: bool = True` | `NewcozeAPIError`：`code`（对应 `error_code` 或 `code`）、`msg`、`.message`（等于 `msg`）、`.logid`、`.debug_url`、`.response` | 关键字参数 **`raise_on_error=False`**，如 `client.workflows.runs.stream(..., raise_on_error=False)`、`client.workflows.chat.stream(..., raise_on_error=False)`（同步与 `AsyncClient` 一致） | 工作流产出 `WorkflowEvent`（`event == WorkflowEventType.ERROR`，错误详情在 `.error`：`error_code`/`error_message`/`debug_url`/`logid`）；对话流产出 `ChatEvent`（`event == ChatEventType.ERROR`，错误详情在 `.error`：`code`/`msg`/`debug_url`/`logid`） |
| **JS/TS**（`NewcozeAPI`） | `workflows.runs.stream(params, options?)`、`workflows.runs.streamResume(params, options?)`、`workflows.chat.stream(params, options?)` 中 `options.raiseOnError` 默认 **`true`** | `APIError`（`err instanceof APIError`）：`status`（流内错误为 `200`，前置错误为真实 HTTP 状态码，子类不再硬编码）、`code`、`msg`、`message`、`logid`、`debug_url` | 第二参数 `options` 传 **`{ raiseOnError: false }`**（`RequestOptions.raiseOnError?: boolean`），如 `client.workflows.runs.stream(params, { raiseOnError: false })`；该选项由 SDK 内部消费，不会发送给后端 | 工作流产出 `WorkflowEvent`（`event.event === WorkflowEventType.ERROR`（`'Error'`），详情在 `event.data`：`error_code`/`error_message`/`debug_url`）；对话流产出 `{ event: ChatEventType.ERROR, data }`（`data` 含 `code`/`msg` 等） |
| **Go**（`newcoze.API`） | `Workflows.Runs.Stream`、`Workflows.Runs.StreamResume`、`Workflows.Chat.Stream` 的 `raiseOnError` 默认 **`true`**，`Recv()` 返回 error | `*newcoze.Error`（可用 `newcoze.AsError(err)` 提取）：`Code`、`Message`、`LogID` | `newcoze.WithRaiseOnError(false)`：可传给 `newcoze.NewAPI(auth, baseURL, newcoze.WithRaiseOnError(false))` 全局设置，或单次调用传入，如 `client.Workflows.Runs.Stream(ctx, req, newcoze.WithRaiseOnError(false))` | 正常返回事件对象：工作流 `event.Event == newcoze.WorkflowEventTypeError`（详情 `event.Error`），对话流 `event.Event == newcoze.ChatEventError`（详情 `event.Error`） |
| **Java**（`NewcozeAPI`） | `workflows().runs().stream(req)`、`streamResume(req)`、`workflows().chat().stream(req)` 的 `raiseOnError` 默认 **`true`**，RxJava `Flowable` 触发 `onError` | `com.newcoze.openapi.client.exception.NewcozeApiException`：`getCode()`、`getMsg()`、`getLogID()`（`getMessage()` 含 code/msg/logid 摘要） | 调用双参重载并传 **`false`**：`stream(req, false)`、`streamResume(req, false)`、`workflows().chat().stream(req, false)` | 通过 `Flowable` 正常元素发出 `WorkflowEvent`（`event = Error`）/ `ChatEvent`（`event = error`） |
| **C**（`newcoze_*` 流式函数） | `newcoze_workflows_runs_stream`、`newcoze_workflows_runs_stream_resume`、`newcoze_workflows_chat_stream` 遇 `Error`/`error` 事件返回非 `NEWCOZE_OK` | 流内 Error 返回 `newcoze_error_t` 错误码 `NEWCOZE_ERR_STREAM_FAILED`（值 5）；前置非 2xx/业务 API 错误为 `NEWCOZE_ERROR_API`（值 3），网络错误为 `NEWCOZE_ERROR_NETWORK`（值 2）；`newcoze_response_t` 输出参数填充 `code`、`msg`、`logid` | **不提供关闭参数（固定安全行为）**：**先将该 `Error`/`error` 事件通过 `newcoze_sse_callback_t` 回调正常派发给调用方，随后停止读取流并从函数返回非 `NEWCOZE_OK`（`NEWCOZE_ERR_STREAM_FAILED`）** | 回调内收到 `event`（工作流 `event == "Error"`，宏 `NEWCOZE_WORKFLOW_EVENT_TYPE_ERROR`；对话流 `event == "error"`，宏 `NEWCOZE_CHAT_EVENT_ERROR`），`data_json` 为原始错误 JSON；外层函数最终返回非 `NEWCOZE_OK` |

> **重要提醒**：迭代结束或收到回调本身不必然代表业务成功。建议保持默认遇错即抛；若手动消费事件流，必须显式处理 Error 事件（Python `WorkflowEventType.ERROR` / `ChatEventType.ERROR`，JS `WorkflowEventType.ERROR` / `ChatEventType.ERROR`，对话流还需注意 `status == "failed"` 的 `conversation.chat.failed` 状态事件），C 语言调用方必须同时检查函数返回值是否等于 `NEWCOZE_OK`。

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

仅可查询**已发布**的工作流/对话流：
- 工作流未发布（非调试模式）返回 **HTTP 400**（`code: 400`，`msg` 含 `not published`）；
- 工作流不存在返回 **HTTP 404**（`code: 404`）；
- 生产 `sk-` Key 传入 `is_debug=true` 返回 **HTTP 403**（`code: 403`）。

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
  }
}
```
> `input` 与 `output` 仅在 `include_input_output=true` 时返回。详情响应不再返回 `icon_url`、`created_at`、`updated_at`。

---

### 3. 执行工作流（同步 / 异步）
`POST /v1/workflows/run`

**Request Body**
| 参数 | 类型 | 必选 | 说明 |
|---|---|---|---|
| `workflow_id` | string | 是 | 已发布的工作流 ID（字符串形式的 64 位整数） |
| `parameters` | object \| string | 否 | 开始节点输入参数（支持 JSON 对象或 JSON 字符串） |
| `is_async` | boolean | 否 | 默认 `false`（同步）；`true` 为异步执行，立即返回 `execute_id` |
| `workflow_version` | string | 否 | 指定已发布版本号；省略则执行最新已发布版本 |

> 调试参数 `is_debug`（boolean）/ `execute_mode`（string）仅供内部调试令牌使用；生产 `sk-` Key 传 `is_debug: true` 或 `execute_mode: "DEBUG"` 返回 HTTP 403。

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
- **错误区分**：前置错误（未发布、参数非法、401/403/404 等）返回对应非 2xx HTTP 状态码与 JSON 错误体（各 SDK 抛异常）；只有进入执行后的运行时节点失败才可能返回 HTTP 200 且 `code != 0`（`msg` 为脱敏描述，`debug_url` 含真实三元组）。Python/JS SDK 对非 2xx 或 `code != 0` 均会抛出携带 `code`/`msg`/`logid`（JS 还含真实 `status`）的异常。

---

### 4. 执行工作流（流式响应）
`POST /v1/workflows/stream_run`

**Request Body**
| 参数 | 类型 | 必选 | 说明 |
|---|---|---|---|
| `workflow_id` | string | 是 | 已发布的工作流 ID |
| `parameters` | object \| string | 否 | 开始节点输入参数 |
| `workflow_version` | string | 否 | 指定已发布版本号 |

**前置错误（非 2xx JSON）**：未发布（400，`msg` 含 `not published`）、参数非法（400）、无效 Key（401）、跨空间/只读 Key/生产 `sk-` Key 调试参数（403）、工作流不存在（404）均在返回 SSE 头之前以 **HTTP 400/401/403/404 + `{"code":...,"msg":"...","detail":{"logid":"..."}}`** 返回，`Content-Type` 为 `application/json`（响应头同时带 `X-Log-ID`）。各 SDK 直接抛出异常（含真实 `status`/`code`/`msg`/`logid`），不会进入事件迭代。

**SSE 响应事件（`text/event-stream`）**
| `event` | `data` JSON 结构 |
|---|---|
| `Message` | `{"content":"...","content_type":"text","node_id":"...","node_title":"...","node_type":"...","node_seq_id":"0","node_is_finish":false,"usage":{...}}` |
| `Interrupt` | `{"interrupt_data":{"event_id":"<execute_id>/<event_id>","type":2,"data":"...","required_parameters":{...}}}` |
| `Error` | `{"error_code":305000002,"error_message":"...","debug_url":"https://host/work_flow?execute_id=...&space_id=...&workflow_id=...","logid":"..."}` |
| `Done` | `{"debug_url":"..."}` |

> - 所有 SSE `Error` 事件的 `data` 均为合法 JSON 对象，绝不返回裸文本错误；`error_message` 已脱敏（不含 Go 堆栈）；`debug_url` 携带真实非 0 的 `workflow_id`/`space_id`/`execute_id` 三元组；`logid` 亦可从响应头 `X-Log-ID` 读取（流读取兜底错误帧可能不含 `debug_url`/`logid`，请做可选兼容）。
> - **各语言 SDK 默认遇到 `Error` 事件即抛出异常/错误**，可分别通过 Python `raise_on_error=False`、JS/TS `{ raiseOnError: false }`、Go `WithRaiseOnError(false)`、Java `stream(req, false)` 关闭（C 为先回调派发 Error 事件再返回非 `NEWCOZE_OK`，不可关闭）。详见上文[「各语言 SDK 遇错即抛默认行为与开关」](#各语言-sdk-遇错即抛默认行为与开关默认全部开启)。

---

### 5. 恢复运行工作流（非流式）
`POST /v1/workflows/resume`

**Request Body**
| 参数 | 类型 | 必选 | 说明 |
|---|---|---|---|
| `workflow_id` | string | 是 | 工作流 ID |
| `event_id` | string | 是 | 中断事件 ID（来自 `interrupt_data.event_id`，格式为 `"<execute_id>/<interrupt_event_id>"`） |
| `resume_data` | string | 是 | 恢复输入字符串（格式规则见下方说明；无待填参数时可传 `"{}"`） |
| `interrupt_type` | integer | 是 | 中断类型（来自 `interrupt_data.type`，如 `2` = 问答节点中断，`5` = 输入节点中断） |

**`resume_data` 输入格式与中断恢复规则**
- **纯工作流（`workflow` 模式）调用 `/resume`**：`resume_data` 需为 **JSON 对象字符串**（如 `"{\"name\":\"张三\"}"`），键名对应输入节点待收集参数；无待填参数时传 `"{}"`（空字符串或非法 JSON 会触发 400）。
- **对话流（`chatflow`）/ Agent 场景（含对对话流调用 `/resume` 与 `/stream_resume`）**：输入节点支持更宽松的自然语言与键值恢复格式（服务端自动归一化为 JSON）：
  1. **JSON 对象字符串**：以 `{` 开头且可解析为 JSON 对象时直接使用，如 `{"name":"张三"}`；
  2. **键值对多行文本**：支持 `key:value` 或全角冒号 `key：value`（半角/全角冒号均可），按换行分隔并自动忽略空行，如 `"name: 张三\nage: 18"`；仅匹配输入节点声明的参数名（未声明参数名的键或行按未指派文本处理）；
  3. **自然语言纯文本直填**：
     - 当输入节点**只有 1 个待收集参数**且尚未通过 `key:value` 填入时，直接传纯文本（如 `"张三"`），自动填入该参数；
     - 当存在**多个待收集参数**时，无冒号前缀的文本行按**参数名字典序排列的未填参数顺序**依次归属（建议显式使用 `参数名: 值` 避免多参数歧义）；若无法归属的多余行超出待填参数数量，返回 HTTP 400，`msg` 提示改用 `"参数名: 参数值"` 格式；
  4. **空白文本**：`resume_data` 去除首尾空白后为空字符串时按 `"{}"` 处理。
- **问答节点（QA，`interrupt_type = 2`）**：`resume_data` 直接传用户的回答文本（自由回答文本或所选选项文本，无需包装成 JSON），服务端将其追加为该轮回答并继续执行。
- **`event_id` 与恢复请求的前置错误码**（全部为非 2xx JSON，流式恢复在推送 SSE 前返回）：
  - `event_id` 缺失、无 `/`、两段非正整数 → **HTTP 400**（`msg` 含 `invalid event_id format`）；
  - `event_id` 格式合法但对应执行/中断事件不存在 → **HTTP 404**；
  - 该执行属于其他空间（跨空间）→ **HTTP 403**；属于另一 `workflow_id`、目标执行非中断态或已完成重复恢复 → **HTTP 400**；
  - 目标工作流未发布/无可用版本 → **HTTP 400**（`msg` 含 `not published`）；生产 `sk-` Key 带调试参数 → **HTTP 403**。

**响应**：与 `POST /v1/workflows/run` 结构完全一致（原执行为同步则同步返回，原执行为异步则异步返回 `execute_id`）。进入执行后的运行期业务失败与非流式 `/run` 规则一致（HTTP 200 且 `code != 0`，`msg` 脱敏）。

---

### 6. 恢复运行工作流（流式响应）
`POST /v1/workflows/stream_resume`

**Request Body**：与 `POST /v1/workflows/resume` 相同（`event_id`、`resume_data` 格式与恢复规则同上）。  
**前置错误**：与 `POST /v1/workflows/stream_run` 相同，在返回 SSE 流之前以真实 HTTP `400`/`401`/`403`/`404` + JSON `{code,msg,detail.logid}`（及 header `X-Log-ID`）返回。  
**SSE 响应事件**：与 `POST /v1/workflows/stream_run` 相同（`Message` / `Interrupt` / `Error` / `Done`），`Error` 事件字段与 `debug_url` 三元组契约一致；各 SDK 同样默认遇 `Error` 抛错，并支持 Python `raise_on_error=False`、JS `{ raiseOnError: false }`、Go `WithRaiseOnError(false)`、Java `streamResume(req, false)` 关闭。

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
| `execute_mode` | string | 否 | 内部调试保留字段（`"DEBUG"` 表示试运行草稿，**严格限定 `nczweb_` 令牌**；生产 `sk-` Key 传入 `"DEBUG"` 或请求体携带 `is_debug: true` 均返回 `403 Forbidden`） |
| `suggest_reply_info` | object | 否 | 推荐回复配置（`suggest_reply_mode`、`customized_suggest_prompt`） |

> - 服务端自动将 `message` 注入开始节点 `USER_INPUT`，并将新建或复用的 `conversation_id` 注入开始节点 `CONVERSATION_ID`。
> - **中断自动恢复**：若该会话处于中断等待恢复状态（上一轮流以 `conversation.chat.requires_action` 结束），携带同一 `conversation_id` 再次调用本接口即可**自动恢复中断执行**，无需手动调用 `/resume`，服务端自动将 `message.content` 作为本轮恢复输入（`resume_data`）：
>   - **问答节点（QA）**：直接传自由文本回答或所选选项文本（`message.content`），自动作为该问题答案恢复；
>   - **输入节点（输入收集）**：支持自然语言纯文本直填（单待填参数直接填该参数；多参数按未填参数名排序顺序归属）、`key:value` 或全角 `key：value` 多行文本、JSON 对象字符串（规则同第 5 节 `resume_data`）。
> - **前置错误**：工作流不存在（404）、未发布（400，`msg` 含 `not published`）、非 `chatflow` 模式（400）、`workflow_id` 非法（400）、无效/过期 Key（401）、跨空间/只读 Key/生产 `sk-` Key 传调试参数（403）均在推送 SSE 前返回 **真实 HTTP 400/401/403/404 + `application/json` `{code,msg,detail:{logid}}`**（响应头 `X-Log-ID`），各 SDK 直接抛出带真实 `status`/`code`/`msg`/`logid` 的异常。

**SSE 响应事件（`text/event-stream`）**
| `event` | `data` JSON 示例 |
|---|---|
| `conversation.chat.created` | `{"id":"<run_id>","conversation_id":"<conv_id>","workflow_id":"<wf_id>","section_id":"<sec_id>","execute_id":"<exec_id>","status":"created"}` |
| `conversation.chat.in_progress` | `{"id":"<run_id>","conversation_id":"<conv_id>","workflow_id":"<wf_id>","section_id":"<sec_id>","execute_id":"<exec_id>","status":"in_progress"}` |
| `conversation.message.delta` | `{"id":"<msg_id>","chat_id":"<run_id>","conversation_id":"<conv_id>","workflow_id":"<wf_id>","section_id":"<sec_id>","role":"assistant","type":"answer","content":"你","content_type":"text"}` |
| `conversation.message.completed` | `{"id":"<msg_id>","chat_id":"<run_id>","conversation_id":"<conv_id>","workflow_id":"<wf_id>","section_id":"<sec_id>","role":"assistant","type":"answer","content":"你好！","content_type":"text"}`（推荐回复时 `type="follow_up"`） |
| `conversation.chat.requires_action` | `{"id":"<run_id>","conversation_id":"<conv_id>","workflow_id":"<wf_id>","section_id":"<sec_id>","execute_id":"<exec_id>","status":"requires_action"}`（中断等待用户输入，可携 `conversation_id` 再次调 `/chat` 恢复） |
| `conversation.chat.completed` | `{"id":"<run_id>","conversation_id":"<conv_id>","workflow_id":"<wf_id>","section_id":"<sec_id>","execute_id":"<exec_id>","status":"completed","usage":{"input_count":50,"output_count":100,"token_count":150}}` |
| `conversation.chat.failed` | `{"id":"<run_id>","conversation_id":"<conv_id>","workflow_id":"<wf_id>","section_id":"<sec_id>","execute_id":"<exec_id>","status":"failed"}`（状态事件，随后紧跟 `error` 事件） |
| `error` | `{"code":305000002,"msg":"...","debug_url":"https://host/work_flow?...","logid":"..."}`（`code` 为整数，`msg` 已脱敏无堆栈；流读取兜底错误至少含 `code`/`msg`，`debug_url`/`logid` 可选） |
| `done` | `{"debug_url":"..."}` |

> **SDK 遇错即抛说明**：Python（`workflows.chat.stream`）、JS/TS（`workflows.chat.stream`）、Go（`Workflows.Chat.Stream`）、Java（`workflows().chat().stream`）默认在遇到 **`error` 事件**时抛出异常（Python `NewcozeAPIError`、JS `APIError`、Go `*newcoze.Error`、Java `NewcozeApiException`；`logid` 自动从事件或 `X-Log-ID` 响应头提取）。关闭开关分别为 Python `raise_on_error=False`、JS `{ raiseOnError: false }`、Go `WithRaiseOnError(false)`、Java `stream(req, false)`；关闭后 `conversation.chat.failed` 与 `error` 均作为普通事件产出（Python `ChatEvent` 详情在 `.error`；JS 为 `{event: ChatEventType.ERROR, data}`），调用方需自行检查。C `newcoze_workflows_chat_stream` 先将 `error` 事件交给回调，再返回非 `NEWCOZE_OK`。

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
| `retrieval_setting` | object | 否 | - | 检索参数：`{ "top_k": 5, "score_threshold": 0.5 }`（`top_k` 范围 1~50，越界返回 **HTTP 400**；`score_threshold` 范围 0~1，越界同样返回 **HTTP 400**） |
| `search_type` | string | 否 | 自动 | Newcoze 扩展：`semantic` \| `full_text` \| `hybrid`（未传且 `score_threshold > 0` 且未开 rerank 时默认 `semantic`，否则 `hybrid`） |
| `enable_rerank` | boolean | 否 | `false` | Newcoze 扩展：是否启用重排模型 |

**响应（HTTP 200）**

> **成功响应为 Dify 兼容的顶层平铺结构，不包装 `code`/`msg`/`data`/`detail.logid`**；链路 ID `logid` 通过响应头 **`X-Log-ID`** 获取。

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
        "manifest_hash": "a1b2c3...",
        "block_type": "text",
        "content_hash": "9f86d081...",
        "context_content": "（可选）表格/上下文增强文本"
      }
    }
  ],
  "knowledge_id": "7446689358658300001",
  "version": "v1.0.0",
  "release_id": "9001",
  "manifest_hash": "a1b2c3..."
}
```

**`records[].metadata` 字段说明**

| 字段 | 类型 | 是否固定返回 | 说明 |
|---|---|---|---|
| `knowledge_id` | string | 是 | 知识库 ID（字符串） |
| `version` | string | 是 | 实际命中的稳态发布版本（如 `"v1.0.0"`；外部知识库为 `"external"`） |
| `slice_id` | string | 切片存在时 | 切片 ID（64 位整数字符串） |
| `document_id` | string | 文档存在时 | 所属文档 ID（字符串） |
| `release_id` | string | 发布记录存在时 | 发布版本记录 ID（字符串） |
| `manifest_hash` | string | 非空时 | 发布清单哈希 |
| `block_type` | string | 常见（来自切片元数据） | 切片块类型，如 `"text"`、`"table"`、`"image"`（外部知识库切片为 `"external"`） |
| `content_hash` | string | 可选（来自切片元数据） | 切片内容哈希 |
| `context_content` | string | 可选（条件返回） | 上下文增强文本（如表格/图片的上下文描述）。**仅当存在独立上下文文本且与 `content` 不同时返回**；未返回时请直接使用 `content` |

> **兼容性要求**：`metadata` 会合并底层切片透传的扩展元数据（如 `block_type`、`content_hash`、`is_atomic_block`、`context_text` 等），字段集合可能随解析器/版本演进增加。调用方（含第三方 Dify 客户端与自研代码）**必须忽略未知 `metadata` 字段**，不要对 `metadata` 做「未知字段报错」式的严格反序列化。以上字段均不包含签名 URL 等敏感临时链接。

**错误响应（真实 HTTP 非 2xx 状态码；兼容 Dify `error_code`/`error_msg` 与 Newcoze `code`/`msg` + `detail.logid`）**

- 前置与业务错误均返回真实非 2xx HTTP 状态码（**不再返回 HTTP 200 包错误**），`Content-Type: application/json`，响应头携带 `X-Log-ID`。
- 错误体同时包含两套字段：`code`（Newcoze 业务码）/`msg` 与 Dify 兼容的 `error_code`/`error_msg`（整数 Dify 错误码），以及 `detail.logid`（有 `X-Log-ID` 时填充）：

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

| HTTP 状态码 | 典型场景 | `error_code`（Dify） | `code`（Newcoze）与 `msg` 说明 |
|---|---|---|---|
| `400 Bad Request` | 请求体 JSON 语法/类型错误、`knowledge_id`/`query` 缺失、`version` 选择器非法（如 `"draft"`）、**`top_k` 不在 1~50**（`msg` 如 `retrieval_setting.top_k must be in 1..50`）、`score_threshold` 不在 0~1 | `1001` | `code` 为业务错误码（通常为 `105000xxx` 参数错误码，**不要假定等于 400**；调用方与 SDK 以「HTTP 非 2xx 或 `code != 0`」判错），`msg` 为具体原因（如 `top_k` 越界时 `code` 亦可能由统一参数错误路径给出 `400`，两种 `code` 取值均应兼容） |
| `401 Unauthorized` | 缺失/无效/已过期 API Key（网关/鉴权中间件返回，体为 `{code,msg,detail.logid}`，可能不含 `error_code`） | 无（鉴权层错误体）或对应值 | `code: 401` |
| `403 Forbidden` | `datasets:retrieve` scope 不足、跨空间访问、知识库已禁用或发布版本已撤销 | `1002`（权限）/ `2002`（禁用或版本撤销） | 对应权限/知识库业务错误码（如 `105000xxx`），`msg` 为原因 |
| `404 Not Found` | 知识库不存在或未发布稳态版本、指定发布版本不存在 | `2001` | 对应知识库不存在/未发布业务错误码，`msg` 为原因 |
| `500 Internal Server Error` | 检索服务内部异常 | `2000` | 系统业务错误码（如 `105000xxx`），`msg` 为脱敏描述 |

> Python `datasets.retrieve` 与 JS/TS `datasets.retrieve` 在遇到上述非 2xx 响应时会抛出异常（分别为 `NewcozeAPIError` 与 `APIError`），异常的 `code`/`msg` 取自响应体 `code`/`msg`，`logid` 自动取 `detail.logid` 或响应头 `X-Log-ID`；JS 异常 `status` 为真实 HTTP 状态码（如 `400`/`403`/`404`），`.message`（Python）/`message`（JS）可直接用于日志展示。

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

## 附录：工作流编排与平台配套约定（面向调用方排障）

以下约定涉及工作流画布节点参数、平台管理接口或运行时行为，便于 OpenAPI 调用方理解与准备输入参数：

- **会话与消息节点的入参为 `conversationId`（字符串）**：画布中的会话节点（创建/查询/更新/删除会话等）与消息节点（创建/查询/编辑/删除消息等）在 `inputParameters` 中通过 **`conversationId`** 指定目标会话 ID（后端 `parseConversationIDInput` 只读取 `conversationId`），并已全面更新官方 `examples/conversation_manager/*.json` 与 `examples/message/*.json` 示例。
  - **`conversationName` 作为会话/消息目标入参已废弃**（后端目标会话解析只认 `conversationId`，传 `conversationName` 会被忽略）：请改用 `conversationId` 并显式引用上游会话节点输出的 `conversationId`（`ref` 的 `name` 为 `"conversationId"`）或开始节点传入的会话 ID 参数。若 `conversationId` 为空字符串 `""` 且处于对话流上下文中，后端会回退使用当前会话 ID（`execCtx.ExeCfg.ConversationID`）；若传入非数字的非空字符串（如用户聊天文本）会报 `invalid conversationId`，若既无有效 ID 也无当前会话上下文则报 `conversationId is required`。
  - 开始节点输出中的 `CONVERSATION_NAME` 是系统内置会话名称展示变量，可继续保留用于展示，但**不能替代会话/消息节点的 `conversationId` 入参**。
- **数据库 CRUD 节点与自定义 SQL 的安全默认值**：
  - CRUD 节点输出配置中的 `outputList`（自定义输出字段列表）为**可选**：未配置时节点正常执行并返回 `outputList: []`（同时正常返回 `rowNum`），不再因未填 `outputList` 报错。
  - 「删除数据」「更新数据」节点默认要求配置**非空过滤条件**（禁止全表无条件删除/更新）；如确需全表执行，必须在节点 `data.inputs.inputParameters` 中以**静态字面量**（`literal`）声明参数 `allow_full_table` 并赋布尔值 `true`（支持 `true` 或 `"true"/"yes"/"on"`），否则节点报错拒绝执行。该开关仅在节点编排解析阶段读取静态字面量配置，**不接受动态引用（`ref`）或运行时 `input` 覆盖**，也不是 `data.inputs` 顶层的静态 JSON 布尔字段。
  - 「自定义 SQL」节点默认**禁止高危 DDL**（`DROP` / `TRUNCATE` / `ALTER` 等，`CREATE` 建表语句默认放行），确需执行须在 `data.inputs.inputParameters` 中以**静态字面量**声明 **`allow_ddl: true`**；默认**禁止不带 `WHERE` 条件的 `UPDATE` / `DELETE`**，确需全表执行须以**静态字面量**声明 **`allow_full_table: true`**（声明方式同上，取值支持布尔 `true` 或 `"true"` 等字符串，动态 `ref` 或运行时 `input` 不会生效，且两项配置字段不会进入节点运行期输入 schema）。安全校验基于 SQL 模板原文。
- **创建 API Key 支持过期天数 `expired_days`**：管理端创建空间 API Key 接口 **`POST /api/admin/api_keys`**（需管理会话鉴权）的请求体支持可选字段 `expired_days`（整数，单位天）：正整数表示自创建起的有效天数（上限 `365000`），`0` 或缺省表示未指定过期天数（也可通过 `expired_at_ms` 指定毫秒时间戳；`expired_days > 0` 且未传 `expired_at_ms` 时优先按 `当前时间 + expired_days 天` 计算到期时间）；传负数返回 HTTP 400（`expired_days 必须为正整数，0 表示未指定`），超过 `365000` 返回 HTTP 400。已到期的 Key 在调用 OpenAPI 时一律返回 **HTTP 401**（服务端鉴权同时校验启停状态与过期时间），管理后台展示 Key 状态时应综合判断「已过期 / 已禁用 / 启用中」。

---

## SDK 方法映射约定

各语言 SDK（Go / Python / JS & TS / Java / C）均仅保留 `TokenAuth` 鉴权（`Authorization: Bearer sk-...`），自动读取 `X-Log-ID`，并按以下一致结构映射全部 12 个端点。下表中的类名、方法链与 C 函数名均已对照各 SDK 当前导出源码逐项核实：

| 端点 | Go (`newcoze.API`，包 `github.com/newcoze/newcoze-go`) | Python (`Client` / `AsyncClient`，包 `newcoze`) | JS/TS (`NewcozeAPI`，npm 包 `@newcoze/api`) | Java (`NewcozeAPI`) | C (`newcoze.h` 导出函数) | MCP Tool |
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
| `GET /v1/datasets/:id/versions` | `Datasets.ListVersions` | `datasets.list_versions` | `datasets.listVersions` | `datasets().listVersions` | `newcoze_datasets_versions` | `list_dataset_versions` |

> 命名要点（均与当前 SDK 导出源码一致）：
> - Python 客户端类名为 **`Client` / `AsyncClient`**（通过 `Client(auth=..., base_url=...)` 构造）；
> - Go 客户端结构体类型为 **`API`**（构造函数 `newcoze.NewAPI(auth, baseURL, opts...)` 返回 `API` 值，字段为 `Workflows`、`Datasets`）；
> - C 知识库版本列表函数为 **`newcoze_datasets_versions`**（对应请求结构体 `newcoze_datasets_versions_request_t`）；
> - JS/TS 历史查询方法名为 `workflows.runs.history(workflowId, executeId, options?)`，Python 为 `workflows.runs.run_histories.retrieve(workflow_id=..., execute_id=...)`，Go 为 `Workflows.Runs.Histories.Retrieve`。

### 客户端构造与公共字段约定（可直接运行的真实签名）

**Python**（包导出 `Client`、`AsyncClient`、`TokenAuth`、`AsyncTokenAuth`、`WorkflowMode`、`NewcozeAPIError`）：
```python
from newcoze import Client, AsyncClient, TokenAuth, AsyncTokenAuth, WorkflowMode, NewcozeAPIError

client = Client(auth=TokenAuth("sk-..."), base_url="https://your-newcoze-host")       # base_url 必填
async_client = AsyncClient(auth=AsyncTokenAuth("sk-..."), base_url="https://your-newcoze-host")

# WorkflowMode 是 (str, Enum) 形式的字符串枚举，str(WorkflowMode.WORKFLOW) == "workflow"，
# 传枚举成员或普通字符串 "workflow" 均可正确序列化为查询参数 workflow_mode=workflow：
page = client.workflows.list(workflow_mode=WorkflowMode.WORKFLOW, page_num=1, page_size=20)
# 分页对象、普通响应模型与流对象均可直接读取顶层 .logid（等价于 .response.logid）
logid = page.logid

# 流式执行（默认 raise_on_error=True，遇 SSE Error 抛 NewcozeAPIError）
try:
    for ev in client.workflows.runs.stream(workflow_id="7507120000000000001", parameters={"query": "杭州"}):
        print(ev.event, ev.message)
except NewcozeAPIError as e:
    print(e.code, e.msg, e.message, e.logid, e.debug_url)  # e.message 为 e.msg 的别名；e.response 为原始响应

# 如需自行消费 Error 事件而不抛异常：传 raise_on_error=False
for ev in client.workflows.runs.stream(
    workflow_id="7507120000000000001", parameters={"query": "杭州"}, raise_on_error=False
):
    if ev.error is not None:
        print("stream error event:", ev.error.error_code, ev.error.error_message, ev.error.debug_url)
```
- 公共错误字段：`NewcozeAPIError` 提供 `.code`（业务码；非 2xx 且 body 无 code 时回退为 HTTP 状态码）、`.msg`、`.message`（`.msg` 别名）、`.logid`（自动取响应头 `X-Log-ID` 或 `detail.logid`）、`.debug_url`、`.response`（原始 `httpx.Response`）。
- 版本号常量：`newcoze.version.VERSION`（包根亦导出 `VERSION`）为 **`"1.0.0"`**。

**Go**（模块 `github.com/newcoze/newcoze-go`，包名 `newcoze`）：
```go
auth := newcoze.NewTokenAuth("sk-...")
client := newcoze.NewAPI(auth, "https://your-newcoze-host") // 返回 newcoze.API，baseURL 必填

mode := newcoze.WorkflowModeWorkflow // newcoze.WorkflowMode("workflow")，*WorkflowMode 类型指针
page, err := client.Workflows.List(ctx, &newcoze.ListWorkflowReq{WorkflowMode: &mode})
stream, err := client.Workflows.Runs.Stream(ctx, &newcoze.RunWorkflowReq{
    WorkflowID: "7507120000000000001",
    Parameters: map[string]any{"query": "杭州"},
}) // 默认 WithRaiseOnError(true)：Recv() 遇 Error 事件返回 *newcoze.Error（含 Code、Message、LogID）
```
- 错误处理：API 与流内错误返回 `*newcoze.Error`，可通过 `errors.As(err, &apiErr)` 或 `newcoze.AsError(err)` 提取 `Code`、`Message`、`LogID`。

**JS/TS**（npm 包 `@newcoze/api`，仓库目录 `newcoze-js`，导出 `NewcozeAPI`、`APIError`、`NewcozeError`、`SDK_VERSION` 等）：
```ts
import { NewcozeAPI, APIError, SDK_VERSION } from '@newcoze/api';

const client = new NewcozeAPI({ token: 'sk-...', baseURL: 'https://your-newcoze-host' }); // baseURL 必填
// SDK_VERSION 与 package.json 的 "version" 一致，均为 '1.0.0'

for await (const ev of client.workflows.runs.stream(
  { workflow_id: '7507120000000000001', parameters: { query: '杭州' } },
  { raiseOnError: false }, // 可选：默认 { raiseOnError: true } 遇 Error 抛 APIError
)) {
  if (ev.event === 'Error') {
    console.log(ev.data); // { error_code, error_message, debug_url }
  }
}
```
- 公共错误字段：`APIError` 提供 `status`（**真实 HTTP 状态码**，前置 400/401/403/404 即为 400/401/403/404；HTTP 200 下业务错误或流内 Error 事件触发的异常 `status` 为 `200`，`BadRequestError` 等子类不再硬编码 `status`）、`code`、`msg`、继承的 `message`、`logid`（自动取 `detail.logid` 或 header `x-log-id`）、`debug_url`。
- 流式接口遇前置非 2xx（即使响应体返回为流对象）会先完整读取 body 文本并解析 JSON，保留 `code`/`msg`/`logid` 后抛出对应 `APIError` 子类；SSE 解析按帧独立重置字段缓冲（不跨帧残留 `id`/`event` 等字段），流读取异常不会被 `catch` 吞掉。

**Java**（`com.newcoze.openapi.service.service.NewcozeAPI`）：
```java
import com.newcoze.openapi.service.auth.TokenAuth;
import com.newcoze.openapi.service.service.NewcozeAPI;

NewcozeAPI client = new NewcozeAPI.Builder()
    .baseURL("https://your-newcoze-host") // 必填
    .auth(new TokenAuth("sk-..."))
    .build();

// 默认 raiseOnError=true：遇 SSE Error 通过 Flowable.onError 回调 NewcozeApiException
client.workflows().runs().stream(runReq).subscribe(event -> { /* 处理 Message/Interrupt 事件 */ });
// 关闭遇错即抛：
client.workflows().runs().stream(runReq, false).subscribe(event -> { /* 包含 Error 事件 */ });
```
- 流式异常类型为 `com.newcoze.openapi.client.exception.NewcozeApiException`（通过 RxJava `onError` 通知）：提供 `getCode()`、`getMsg()`、`getLogID()`（`logID` 自动取事件或响应头 `X-Log-ID`）。

**C**（头文件 `newcoze_api/include/newcoze.h`，宏 `NEWCOZE_SDK_VERSION` 为 `"1.0.0"`）：
- 所有请求结构体均必须显式设置 **`api_token`**（`"sk-..."`）与 **`api_base`**（如 `"https://your-newcoze-host"`，SDK 不内置默认 endpoint；为 `NULL` 或空串返回 `NEWCOZE_ERROR_INVALID_PARAM`）。
- 非 2xx / `code != 0` 返回 `NEWCOZE_ERROR_API`，并在 `newcoze_response_t` / `newcoze_json_response_t` 的 `code`、`msg` 及 `response.logid` 中填充服务端错误码、描述与 `logid`；使用后调用 `newcoze_free_*` 系列函数释放内存。

## 附录：原生 MCP Server（`/mcp`）

Newcoze 主服务内置 Stateless Streamable HTTP MCP Server，随主服务常驻启动（无独立开关），端点为 **`POST /mcp`**（经 Nginx 或 Rsbuild dev proxy 直接转发至后端）。

### 协议与鉴权
- 支持协议版本：`2025-06-18`（默认）与 `2025-03-26`；请求头 `MCP-Protocol-Version` 若显式携带且不受支持，返回 HTTP `400`；不支持 JSON-RPC Batch（返回 `-32600`）；所有无 `id` 的 Notification 一律返回 HTTP `202` 空响应体。
- 鉴权复用 OpenAPI API Key：请求头 `Authorization: Bearer sk-...` 及 `Content-Type: application/json`。**不支持** Web 调试临时票据 `nczweb_`（带此前缀一律返回 HTTP `401`）。
- `tools/list` 按当前 API Key 的 Scope 动态过滤；`tools/call` 越权调用返回 `isError: true`。
- Stateless 模式不签发 `Mcp-Session-Id`：`GET /mcp` 返回 `405`（`Allow: POST, DELETE`），`DELETE /mcp` 返回 `204`（兼容客户端断开清理）。跨域访问需在 `/admin/security` 配置 `CORSAllowOrigins`。

### 内置 8 个工具
| 工具 | 所需 Scope | 说明 |
| --- | --- | --- |
| `list_workflows` | `workflows:read` | 列出工作流/对话流（`workflow_mode`/`page_num`/`page_size`） |
| `get_workflow_info` | `workflows:read` | 获取元数据与输入/输出 Schema（`workflow_id`、`include_input_output`） |
| `run_workflow` | `workflows:run` | 同步运行已发布工作流（`workflow_id`、`parameters`、`workflow_version`） |
| `chat_with_workflow` | `workflows:run` | 与对话流对话（`workflow_id`、`content`、可选 `conversation_id`/`parameters`/`workflow_version`）；流内 `error`/`conversation.chat.failed`/读取异常返回 `isError: true` |
| `clear_chat_context` | `workflows:run` | 清空对话上下文（`conversation_id`、可选 `workflow_id`） |
| `list_datasets` | `datasets:read` | 列出知识库（`name`、`page_num`/`page_size`） |
| `list_dataset_versions` | `datasets:read` | 列出已发布有效版本（`dataset_id`、可选分页） |
| `retrieve_dataset` | `datasets:retrieve` | 检索知识库（`knowledge_id` 支持 `<id>` 或 `<id>@<version>`，`version` 支持 `latest`/`external`/`vX.Y.Z` 且禁止 `draft`，`top_k` 1..50，`score_threshold` 0..1） |

- ID 参数支持纯数字字符串或 `id:<id>` 前缀；参数类型错误与值域错误返回 `isError: true` 且文本为紧凑 JSON `{"error_code":"INVALID_PARAMS","error_msg":"..."}`；上游业务/权限/不存在错误同样返回 `isError: true` 并附带 `code`/`msg`/`logid`，响应头回写 `X-Log-ID`。

### 客户端配置与超时
- Cursor / Claude Desktop JSON：
  ```json
  {
    "mcpServers": {
      "newcoze": {
        "type": "http",
        "url": "https://your-domain/mcp",
        "headers": { "Authorization": "Bearer <YOUR_NEWCOZE_API_KEY>" }
      }
    }
  }
  ```
- Claude Code CLI：`claude mcp add --transport http newcoze https://your-domain/mcp --header "Authorization: Bearer sk-..."`
- **客户端超时提示**：Nginx `proxy_read_timeout` 为 `600s`，但部分 MCP 客户端单次 `tools/call` 默认超时较短（如 60s）。调用耗时较长的 `run_workflow` / `chat_with_workflow` 时请按客户端说明调大超时（如 Claude Code 环境变量 `MCP_TIMEOUT`）。
- 管理后台 `/admin/mcp-server` 提供服务状态、进程内协议自检、多客户端配置一键复制与全部工具 Schema 查看；`/admin/api-keys` 新建密钥弹窗内也可一键复制已填入明文的 MCP JSON 配置。
