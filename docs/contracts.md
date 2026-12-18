# Python ↔ Go 契约

原则：

- 传输：HTTP + JSON；流式统一用 SSE。
- 每次请求带 `X-Request-Id`，两端日志都带同一个 id。
- 工具 schema 就是契约：Go 侧按 schema 校验入参，Python 侧按 schema 生成给模型的定义。
- Go 负责连接生命周期（鉴权、超时、取消）；Python 负责模型调用与控制循环。

## 职责分工（I4 起生效，后续迭代在表里追加）

先定边界，再写实现。判断某个逻辑放哪边，按「关注点」而不是「哪个语言顺手」：

| 关注点 | 归谁 | 说明 |
|---|---|---|
| 对外连接、鉴权、限流、超时、取消传播、request id、SSE 透传 | Go | 所有外部请求只进 Go；这些是连接生命周期，不是业务 |
| 模型调用（chat / embedding / rerank）、prompt、工具循环、Agent 决策 | Python | 模型 API key 只在 Python 侧 |
| 工具 schema 定义与「要不要调工具」 | Python | 发给模型的 `tools` 由 Python 生成 |
| 工具的真实执行 + 后端资源访问（DB、文件索引、数据库查询） | Go 工具服务（I5 起） | Python 不直接连 Go 拥有的库，通过 HTTP 工具契约调用 |
| 数据写入 | **单写者原则**：每个库/存储只有一个服务写 | 业务数据、文档元数据、任务状态、SQLite（含 I6 向量列）归 Go；Python 只通过 Go 的 API 读写 |
| 模型侧计算（切分策略、embedding 编排、余弦相似度、rerank、引用组装） | Python | 算完的向量/候选通过契约交给数据拥有者；Python 不直连数据库 |
| 密钥与凭据 | 按用途隔离 | 模型 API key 只放 Python；数据库凭据/网关 token 只放 Go |
| 长任务、队列、断线重连、可观测性、部署 | Go（I7） | Python 提供同步/流式模型步骤，Go 管任务生命周期 |

**派生规则：**

1. 对外只有一个入口：Go 网关。Python 服务不直接暴露给客户端。
2. 任何跨服务调用都带 `X-Request-Id`；取消/超时沿 HTTP 连接传播。
3. 一个存储只有一个写入者；跨服务写数据走对方暴露的契约，不共享数据库连接。
4. 工具报错在工具边界（Python 的 `execute_tool` 或 Go 工具服务）转成结构化错误，不打断 Agent 循环。
5. 后续迭代（I5 工具服务、I6 embedding/入库、I7 长任务）开工前，先在本表确认归属和契约，再写代码。

### 各迭代落点

| 迭代 | Go | Python | 契约 |
|---|---|---|---|
| I4 | SSE 网关：转发、鉴权（可选）、超时、取消、request id | FastAPI 服务：工具循环、流式模型调用 | `POST /v1/chat`（SSE） |
| I5 | `go/toolsvc`：执行工具、SQLite/文件索引、限流、幂等键 | 并发调用工具（`asyncio.gather`）、部分失败、重试 | `POST /v1/tools/{name}` |
| I6 | 文档上传/入库 API、SQLite 存储（含向量列）、读取候选 | 文本切分、调 embedding API、余弦相似度、引用 | 文档 API + embed/检索契约 |
| I7 | 长任务队列、进度 SSE、重连、trace、compose | 结构化日志、退避重试、预算守卫 | 任务 API |

## `POST /v1/chat`（I4）

外部只访问 Go 网关（默认 `127.0.0.1:8080`），Go 原样转发到 Python 服务（默认 `127.0.0.1:8000`）的同一路径。

### 请求

```http
POST /v1/chat
Content-Type: application/json
X-Request-Id: <可选；缺省由 Go 生成 8 字节随机数的 16 位 hex>

{"question": "计算 2+3*4"}
```

`question` 必填、非空字符串，否则返回 `400`。

### 响应（成功）

`200 OK`，`Content-Type: text/event-stream`。每个事件：

```
event: <name>
data: <JSON>

```

| event | data | 含义 |
|---|---|---|
| `delta` | `{"text": "..."}` | 模型文本增量，可多次 |
| `tool_call` | `{"id": "call_1", "name": "calculator", "arguments": "{\"expression\": \"2+3\"}", "result": "5"}` | 一次工具调用及其执行结果（`result` 为工具返回字符串，报错时以 `错误：` 开头） |
| `done` | `{"text": "<最终回答>", "rounds": 1}` | 流正常结束；`text` 是最后一轮完整文本，`rounds` 是模型调用轮数 |
| `error` | `{"message": "..."}` | 生成中途出错；发出后关闭连接 |

事件顺序：若干 `tool_call` / `delta` 交替，最终以 `done` 或 `error` 结束。

### 请求头与错误

- `X-Request-Id`：客户端可传，网关沿用；没传则网关生成。响应头回写，转发给 Python，两端日志都用 `[<request-id>]` 前缀。
- 流开始前的错误使用普通 HTTP 状态码 + JSON `{"error": "..."}`：

| 状态码 | 场景 |
|---|---|
| `400` | 请求体不是合法 JSON 或 `question` 为空 |
| `401` | 网关配置了 `GATEWAY_API_KEY` 且 `Authorization: Bearer <key>` 不匹配 |
| `502` | Go 连不上 Python 服务 |
| `504` | Go 超时且尚未开始向客户端发送流 |

- 已经开始 SSE 之后发生的错误（模型报错、网关超时）不再改 HTTP 状态码，而是发 `event: error`。
- 客户端断开：Go 取消上游请求，Python 停止生成并在日志记录 `client disconnected`。

## `GET /health`

Python 服务与 Go 网关均提供，返回 `200 {"status": "ok"}`。

## `POST /v1/tools/{name}`（I5，待定义）

工具服务请求/响应形状与幂等键，I5 再定。
