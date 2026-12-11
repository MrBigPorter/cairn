# 课表：7 个迭代，从单轮对话到可上线的 Agent

每个迭代按 2–5 次会话（每次 1–2 小时）估算，总计约 5–7 周。切分依据是**交付物**，不是天数；一次会话可以停在验收前的半步。

固定节奏见 `README.md` 的"每轮固定仪式"。每轮结束打 tag：`i1-hello`、`i2-chat`、`i3-tools`、`i4-gateway`、`i5-concurrency`、`i6-rag`、`i7-up`。

---

## I1 单轮对话 CLI（2–3 次）

- **Python 新点**：变量与类型、dict/list、f-string、函数、`if __name__ == "__main__"`、异常、uv/pyproject、httpx POST、`.env`
- **Agent 概念**：一次 chat completions 调用；messages 数组的形状；token 与成本
- **交付物**：`python/scripts/01_hello.py`
- **验收**：
  - `make i1 Q="..."` 打印模型回答
  - key 只从 `.env` 读，代码里没有
  - 401 / 网络错误给出可操作提示，不是 traceback
  - mock 模式下同样跑通
- **Go 对照**：`uv` ≈ `go mod`；`Settings` ≈ 带校验的 Config struct

## I2 多轮 + 流式（2–3 次）

- **Python 新点**：循环、列表追加、生成器 `yield`、`with`、argparse、pydantic 配置
- **Agent 概念**：对话历史、SSE `data:` 解析、流式输出、按 token 裁剪历史
- **交付物**：`python/scripts/02_chat.py` REPL
- **验收**：
  - 连续多轮能记住上下文
  - 首 token 明显早于整段结束
  - Ctrl-C 干净退出
- **Go 对照**：`yield` ≈ channel 的生产者；`with` ≈ `defer`

## I3 手写工具循环（3–4 次，核心）

- **Python 新点**：关键字参数/`**kwargs`、dict schema、装饰器"会用"层、异常→tool_result、JSON 往返
- **Agent 概念**：function calling、`while` 控制循环、工具结果回填、工具报错让模型自我纠正
- **交付物**：`python/scripts/03_tool_agent.py`，3 个工具：计算器、`read_file`、HTTP GET
- **验收**：
  - 多步任务一次跑完
  - 工具抛错不崩，错误被写回对话并触发自我纠正
  - 每轮 messages 可 trace（`--verbose`）
- **Go 对照**：工具分发 ≈ `map[string]func`；tool schema ≈ 接口约定
- **选做（1 次）**：用 Python LangGraph 重写这个循环，在 learning-log 写一页"框架替你做了什么"

## I4 打成服务 + Go 外壳（3–4 次）

- **Python 新点**：FastAPI 最小服务、async/await 入门、SSE 响应
- **Go 新点**：`net/http` SSE、`context` 取消、超时、request id
- **交付物**：Python agent 服务 + `go/gateway`；外部只访问 Go
- **契约**：`POST /v1/chat`，SSE 事件 `delta` / `tool_call` / `done` / `error`，请求头 `X-Request-Id`
- **验收**：
  - 客户端断开 → Python 停止生成
  - Go 超时生效
  - 同一个 request id 串起两侧日志
- **分工确认**：Go 拥有连接、鉴权、取消；Python 拥有循环与模型调用

## I5 工具并发 + Go 工具服务（3–4 次）

- **Python 新点**：`asyncio.gather`、超时、部分失败、重试
- **Go 新点**：工具服务（本地 SQLite / 文件索引）、连接池、限流、幂等键
- **交付物**：3 个工具并发执行，经 `go/toolsvc`
- **验收**：
  - 总耗时 ≈ 最慢那个工具
  - 限流与超时生效
  - 单工具失败以 `tool_result` 返回，不拖垮整轮
- **Go 对照**：`gather` ≈ errgroup；`asyncio.wait_for` ≈ context.WithTimeout

## I6 记忆与最小 RAG（4–5 次）

- **Python 新点**：文本切分、embedding、余弦相似度、检索工具、引用
- **Go 新点**：文档上传/入库 API、存储（SQLite + 向量列或内存索引）
- **交付物**：上传 3–5 篇 markdown → agent 带引用问答
- **验收**：
  - 问题命中正确片段
  - 没有答案时明确说"不知道"
  - 引用可回溯原文
- **embedding**：本地 `sentence-transformers`（bge-small-zh）；装不动就退回一个 OpenAI 兼容 embedding 服务，契约不变
- **范围控制**：只做"切分 → embedding → 检索 → 引用"，评估与重排留到 I7 之后

## I7 长任务、可观测、上线（4–5 次）

- **Python 新点**：结构化日志、trace id 透传、退避重试、预算守卫
- **Go 新点**：异步任务 + 进度 SSE、断线重连、trace 聚合、docker-compose
- **交付物**：提交长任务 → 进度流式 → 产出结果；`docker compose up` 一键起
- **验收**：
  - 断线重连可续
  - 同一任务幂等
  - 注入工具失败后优雅降级
  - trace 串起全部服务
