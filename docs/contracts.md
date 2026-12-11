# Python ↔ Go 契约

第 4 轮（I4）起草。原则：

- 传输：HTTP + JSON；流式统一用 SSE。
- 每次请求带 `X-Request-Id`，两端日志都带同一个 id。
- 工具 schema 就是契约：Go 侧按 schema 校验入参，Python 侧按 schema 生成给模型的定义。
- Go 负责连接生命周期（鉴权、超时、取消）；Python 负责模型调用与控制循环。

## 待定义（I4）

- `POST /v1/chat` 请求体与 SSE 事件（`delta` / `tool_call` / `done` / `error`）
- `POST /v1/tools/{name}` 请求/响应形状与幂等键（I5）
