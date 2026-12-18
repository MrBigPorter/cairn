# I4 服务化 + Go SSE 网关设计（短设计）

## 意图

把 I3 的工具循环搬到服务里：Python 用 FastAPI 暴露流式 Agent 服务，Go 写一个只用标准库的 SSE 网关作为唯一对外入口。外部只访问 Go（`:8080`），Go 负责请求 id、超时、取消传播；Python 负责模型调用与工具循环。

## 目标

- `POST /v1/chat` 请求 `{"question": "..."}`，SSE 事件 `delta` / `tool_call` / `done` / `error`，请求头 `X-Request-Id` 两端日志可串。
- 流式工具循环：模型的文本增量实时以 `delta` 转发；工具调用以 `tool_call` 事件（含执行结果）通知；最后发 `done`。
- 客户端断开 → Go 的 `r.Context()` 取消 → 上游 Python 请求取消 → httpx 上游模型连接关闭，Python 打日志「client disconnected」并停止生成。
- Go 超时生效：超过 `GATEWAY_TIMEOUT`（默认 30s）后向客户端发 `error` 事件并关闭上游。
- mock 即可完整验收（`mock/server.py` 支持流式工具调用与慢输出）；真实 DeepSeek 兼容 OpenAI SSE。
- 全程有测试：Python 异步流解析/服务接口/取消；Go 网关转发、取消、超时。

## 非目标

- 不做鉴权（`GATEWAY_API_KEY` 可选最小 Bearer 校验，不设即关闭）。
- 不做并发工具执行（I5）。
- 不做断线重连/任务队列（I7）。
- 不引入 Go 第三方依赖；Python 只新增 `fastapi`、`uvicorn`。

## 契约（写入 docs/contracts.md）

- 两端都实现 `POST /v1/chat`，请求体 `{"question": string}`。
- SSE 帧格式：`event: <name>\ndata: <json>\n\n`。
  - `delta`: `{"text": "..."}`
  - `tool_call`: `{"id": "...", "name": "...", "arguments": "<json 字符串>", "result": "<工具输出>"}`
  - `done`: `{"text": "<最终回答>", "rounds": <int>}`
  - `error`: `{"message": "..."}`
- `X-Request-Id`：网关透传客户端值，缺省生成 8 字节随机数的 16 位 hex；响应头回写；转发给 Python。
- 流开始前的错误用普通 HTTP 状态码 + JSON `{"error": "..."}`：400 请求体非法、401 鉴权失败（可选）、502 上游连不上、504 网关超时且尚未开始流。

## 设计决定

1. **`llm.chat_stream_async`**（新增，保留同步 `chat_stream` 不动）
   - `async def chat_stream_async(messages, settings=None, *, tools=None, transport=None)`，async generator。
   - 产出 `StreamDelta(text)` 与结束时 `StreamDone(message, text, tool_calls)`。
   - 流式累积 `delta.tool_calls`：按 `index` 合并 `id` / `function.name` / `function.arguments` 字符串片段；结束时组装成完整 `tool_calls` 列表，`message` 可直接回填历史（有工具调用时 `content` 为 `None` 或文本）。
   - 错误映射与 `chat()` 一致（401/429/5xx、超时、网络），抛 `LLMError`。
   - 用 `httpx.AsyncClient`，请求带 `tools` 时放入 payload。
2. **`agent.run_agent_stream`**（新增 async generator）
   - 产出 `(event_name, data_dict)` 元组：`delta` / `tool_call` / `done`。
   - 每轮：`async for ev in chat_stream_async(..., tools=TOOL_SCHEMAS)`；`delta` 立即向上产出并累积文本；结束后把 `message` 追加进 messages。
   - 有 `tool_calls`：顺序执行 `execute_tool`，追加 `role=tool` 消息，产出 `tool_call` 事件，进入下一轮。
   - 无 `tool_calls`：产出 `done`（`text` 为该轮文本，`rounds` 为轮次）并返回。
   - 超过 `max_rounds` 抛 `LLMError`。
3. **`agentlab/server.py`**
   - `create_app(settings=None, transport=None) -> FastAPI`；模块级 `app = create_app()`。
   - `GET /health` → `{"status": "ok"}`。
   - `POST /v1/chat`：pydantic `ChatRequest(question: str, min_length=1)`；缺 `X-Request-Id` 自己生成。
   - 返回 `StreamingResponse`，`media_type="text/event-stream"`，头 `Cache-Control: no-cache`、`X-Accel-Buffering: no`、`X-Request-Id`。
   - 生成器 `except asyncio.CancelledError`：打日志 `[req] client disconnected` 后 `raise`；`except LLMError` → 发 `error` 事件；其他异常打日志并发 `error`。
   - 日志统一带 `[req_id]` 前缀。
4. **`go/gateway`**
   - 标准库 `net/http`；`module agentlab` 放在仓库根 `go.mod`。
   - 配置来自环境变量：`GATEWAY_ADDR`（默认 `127.0.0.1:8080`）、`AGENTLAB_PY_URL`（默认 `http://127.0.0.1:8000`）、`GATEWAY_TIMEOUT`（默认 `30s`）、`GATEWAY_API_KEY`（可选）。
   - 入口 `main`：`POST /v1/chat`、`GET /health`。
   - 请求 id：取客户端的 `X-Request-Id`，无则 `crypto/rand` 生成；两端日志同 id。
   - 用 `context.WithTimeout(r.Context(), timeout)` 派生上游请求；客户端断开时 `r.Context()` 取消自动传到 Python。
   - 流式转发：`http.NewRequestWithContext` + `client.Do`；逐行读上游 SSE 并 `Flush`；读错误时若超时且客户端还在 → 写 `error` 事件 `{"message":"gateway timeout"}`；若客户端已断开 → 记日志直接返回。
5. **mock（`mock/server.py`）**
   - 流式请求带 `tools` 且命中工具场景时：把脚本化响应转成 SSE（`delta.tool_calls` 分片累积，或文本分片）。
   - 新增慢场景：首个 user 消息含 `慢` → 分片慢速输出（每片 0.1s），用于验收断开与超时。
6. **验收命令**
   - `make test` / `make lint` 全绿。
   - 终端 A `make mock`；终端 B `make serve-py`；终端 C `make serve-go`。
   - `curl -N -H 'X-Request-Id: demo-1' -d '{"question":"计算 2+3*4"}' http://127.0.0.1:8080/v1/chat` → 看到 `tool_call`、`delta`、`done`，两端日志都有 `[demo-1]`。
   - 断开测试：`curl -N --max-time 1 -d '{"question":"慢"}' http://127.0.0.1:8080/v1/chat`，Python 日志出现 `client disconnected`。
   - 超时测试：`GATEWAY_TIMEOUT=1s make serve-go`，请求 `慢` → 1s 左右收到 `error` 事件（gateway timeout）。
   - 真实模型：`python/.env` 配 DeepSeek key（或复用已有 key）后同样请求能答。
