# I2 多轮 + 流式 REPL 设计（短设计）

## 意图

在 I1 单轮 CLI 的基础上，做出 `python/scripts/02_chat.py`：一个能记住上下文的交互式 REPL，回答以流式方式逐块打印。同时用它作为教材，学习 `while`、生成器 `yield`、SSE 解析、`argparse`、`with` 流式用法。

## 目标

- 连续多轮对话能带上历史。
- 流式：首 token 明显早于整段结束；`--no-stream` 可切回非流式对比。
- Ctrl-C / Ctrl-D 干净退出，不打印 traceback。
- mock 模式即可完整验收，不依赖真实 key。
- 全程有测试：`chat_stream` 的单测 + 既有测试保持全绿。

## 非目标

- 不做 I3 的工具调用。
- 不做精确 token 计数与裁剪；只做「最多保留 N 条消息」的简单上限。
- 不引入新依赖，不用 OpenAI SDK。
- 不改 I1 CLI（`01_hello.py`）的既有行为。

## 约束

- Python 3.12 + uv；`httpx` 流式、`argparse`、标准库即可。
- mock 需要补 `stream: true` 支持，默认仍按非流式返回。
- 所有验证在 `python/` 下用 `uv run`；mock 由 `make mock` 启动。

## 方案（已选 A）

A. **手写全链路**：`llm.chat_stream()` 生成器解析 SSE；mock 发 SSE 分块；`02_chat.py` 用 `while` + `input()` 组成 REPL。
- 优点：`yield`、SSE、`with` 都能亲手实现。
- 代价：代码量最大，但每块都可单测。

被否：
- B 先玩具后接入：多一轮，最终仍要做 A。
- C 用 SDK：加依赖，且把要学的解析藏起来。

## 设计决定

1. `llm.chat_stream(messages, settings=None, *, transport=None)` 是生成器，逐次 `yield` 文本增量（`str`）。错误处理沿用 `chat()`：401/429/5xx/其它 4xx/网络错误都抛 `LLMError`，提示文案一致。
2. `chat()` 保持不变；`02_chat.py` 默认流式，`--no-stream` 用 `chat()`。
3. mock：`body["stream"] is True` 时返回 `text/event-stream`，把回答文本按小块发送：
   `data: {"choices":[{"delta":{"content":"..."}}]}\n\n`，最后 `data: [DONE]\n\n`。
4. REPL：
   - `argparse` 提供 `--no-stream`、`--max-history`（默认 20 条）。
   - `input("你> ")` 读一行；`exit`/`quit` 或 Ctrl-D 退出；Ctrl-C 打印换行后退出 0。
   - 每轮：追加 user 消息 → 流式打印 → 追加 assistant 消息 → 超上限时丢弃最旧的成对消息。
5. 测试：`chat_stream` 用 `httpx.MockTransport` 返回 SSE 文本，断言增量序列、`[DONE]` 终止、401 抛错。REPL 以 mock 手工验收（多轮计数、首块延迟、Ctrl-C）。

## 交给实现者的空间

- mock 分块的粒度（逐字/词/固定长度）自定，只要能观察到「先来一块」。
- REPL 提示符文案、退出提示文案自定。
- 历史裁剪的实现位置自定（函数内或独立小函数），但要可读。
