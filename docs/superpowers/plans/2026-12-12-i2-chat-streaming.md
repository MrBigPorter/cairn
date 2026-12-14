# I2 多轮 + 流式 REPL 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 交付 `02_chat.py` 多轮流式 REPL：记住上下文、逐块打印、Ctrl-C 干净退出；同时把这轮新语法讲透。

**Architecture:** 三个改动点：`llm.chat_stream()`（生成器解析 SSE）、mock 的 `stream: true` 分支、`02_chat.py`（argparse + while + input + 历史裁剪）。教学沿用「讲义 + assert 练习 + 源码小改动」。

**Tech Stack:** Python 3.12、uv、httpx（流式）、argparse、pytest。

**Spec:** `docs/superpowers/specs/2026-12-12-i2-chat-streaming-design.md`

## Global Constraints

- 不新增依赖；不碰 I3；不改 `01_hello.py` 既有行为。
- 每步先写测试/验证，再实现；所有 `Expected:` 必须对照真实输出。
- mock 默认非流式，`stream: true` 才走 SSE。
- 提交需用户明确同意，本计划不自动 commit；进度记在 ledger。

## Review Focus

- SSE 行尾 `\r\n`/空行/非 `data:` 行：解析要宽容，不能因一行杂音崩掉。
- 流中途网络断开：`httpx.HTTPError` 要在生成器迭代时正确转换成 `LLMError`。
- Ctrl-C 发生在流式生成中：不能留下半行或 traceback。
- 历史无限增长：`--max-history` 必须真的裁剪，且保持 user/assistant 成对。
- `--no-stream` 路径不能因为新代码回归。

---

### Task 1: `chat_stream` 生成器（TDD）

**Files:**
- Modify: `python/src/agentlab/llm.py`
- Test: `python/tests/test_llm.py`

**Interfaces:**
- Consumes: `Settings`、`LLMError`、`httpx`。
- Produces: `chat_stream(messages: list[dict], settings: Settings | None = None, *, transport: httpx.BaseTransport | None = None) -> Iterator[str]`，逐块 `yield` 文本增量。

- [ ] **Step 1: 写失败测试（增量序列 + [DONE] 终止）**

追加到 `python/tests/test_llm.py`：

```python
def test_chat_stream_yields_deltas() -> None:
    sse = (
        'data: {"choices":[{"delta":{"content":"你"}}]}\n\n'
        'data: {"choices":[{"delta":{"content":"好"}}]}\n\n'
        "data: [DONE]\n\n"
    )
    transport = httpx.MockTransport(lambda request: httpx.Response(200, text=sse))

    chunks = list(chat_stream([{"role": "user", "content": "hi"}], settings=SETTINGS, transport=transport))

    assert chunks == ["你", "好"]
```

- [ ] **Step 2: 跑测试确认失败**

Run: `cd python && uv run pytest tests/test_llm.py::test_chat_stream_yields_deltas -q`
Expected: FAIL，`NameError`/`ImportError`：没有 `chat_stream`。

- [ ] **Step 3: 实现 `chat_stream`**

在 `llm.py` 中、`chat()` 之后添加（要点：`client.stream` + `iter_lines` + 跳过非 `data:` 行 + `[DONE]` 终止 + 401/429/5xx/4xx 复用 `chat()` 的文案）：

```python
def chat_stream(
    messages: list[dict],
    settings: Settings | None = None,
    *,
    transport: httpx.BaseTransport | None = None,
):
    """流式发送一轮对话，逐块 yield 文本增量。"""
    settings = settings or Settings.from_env()
    url = f"{settings.base_url.rstrip('/')}/chat/completions"
    payload = {"model": settings.model, "messages": messages, "stream": True}
    headers = {
        "Authorization": f"Bearer {settings.api_key}",
        "Content-Type": "application/json",
    }

    try:
        with httpx.Client(timeout=settings.timeout, transport=transport) as client:
            with client.stream("POST", url, json=payload, headers=headers) as response:
                if response.status_code == 401:
                    raise LLMError("鉴权失败（401）：检查 DEEPSEEK_API_KEY 是否正确、是否过期。")
                if response.status_code == 429:
                    raise LLMError("被限流（429）：稍后重试，或检查账户额度。")
                if response.status_code >= 500:
                    raise LLMError(f"模型服务端错误（{response.status_code}）")
                if response.status_code >= 400:
                    raise LLMError(f"模型返回 HTTP {response.status_code}")

                for line in response.iter_lines():
                    if not line.startswith("data:"):
                        continue
                    data = line[len("data:"):].strip()
                    if data == "[DONE]":
                        break
                    try:
                        chunk = json.loads(data)
                    except ValueError as exc:
                        raise LLMError(f"流式响应不是合法 JSON：{data[:100]}") from exc
                    choices = chunk.get("choices") or []
                    if not choices:
                        continue
                    content = (choices[0].get("delta") or {}).get("content")
                    if isinstance(content, str) and content:
                        yield content
    except httpx.TimeoutException as exc:
        raise LLMError(f"请求超时（{settings.timeout}s）：{url}") from exc
    except httpx.HTTPError as exc:
        raise LLMError(f"网络请求失败：{exc}") from exc
```

注意：`llm.py` 顶部补 `import json`。

- [ ] **Step 4: 跑测试确认通过**

Run: `cd python && uv run pytest tests/test_llm.py -q`
Expected: 全部 PASS（含新测试）。

- [ ] **Step 5: 加 401 流式测试（第二个行为）**

追加到 `python/tests/test_llm.py`：

```python
def test_chat_stream_401_raises_friendly_error() -> None:
    transport = httpx.MockTransport(lambda request: httpx.Response(401, text="bad key"))

    with pytest.raises(LLMError, match="401"):
        list(chat_stream([{"role": "user", "content": "hi"}], settings=SETTINGS, transport=transport))
```

Run: `cd python && uv run pytest tests/test_llm.py -q`
Expected: PASS（因 Step 3 已实现，此测试应直接绿；若红，说明状态码分支没进流式路径，修正）。

- [ ] **Step 6: 全量回归**

Run: `cd .. && make test`
Expected: `9 passed`。

---

### Task 2: mock 流式支持

**Files:**
- Modify: `mock/server.py`

**Interfaces:**
- Consumes: 请求体里的 `stream` 布尔值。
- Produces: `text/event-stream` 响应，`data: {...}` 分块 + `data: [DONE]`。

- [ ] **Step 1: 实现流式分支**

在 `do_POST` 里、构造 `text` 之后：

```python
        if body.get("stream"):
            self._send_stream(text)
            return
```

新增方法：

```python
    def _send_stream(self, text: str) -> None:
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream; charset=utf-8")
        self.send_header("Cache-Control", "no-cache")
        self.end_headers()
        for i in range(0, len(text), 4):
            piece = text[i:i + 4]
            event = {"choices": [{"delta": {"content": piece}}]}
            self.wfile.write(f"data: {json.dumps(event, ensure_ascii=False)}\n\n".encode())
            self.wfile.flush()
        self.wfile.write(b"data: [DONE]\n\n")
        self.wfile.flush()
```

- [ ] **Step 2: 手工验证**

终端 A（仓库根目录）：`make mock`
终端 B：

```bash
curl -N -X POST http://127.0.0.1:8787/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"mock","stream":true,"messages":[{"role":"user","content":"你好"}]}'
```

Expected: 多行 `data: {"choices":[{"delta":{"content":"..."}}]}`，最后 `data: [DONE]`；分块不是一次性出现。

- [ ] **Step 3: 非流式回归**

```bash
curl -s -X POST http://127.0.0.1:8787/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"mock","messages":[{"role":"user","content":"你好"}]}'
```

Expected: 仍返回完整 JSON（`choices[0].message.content`）。

---

### Task 3: `02_chat.py` REPL

**Files:**
- Create: `python/scripts/02_chat.py`

**Interfaces:**
- Consumes: `chat_stream()`、`chat()`、`ConfigError`、`LLMError`。
- Produces: 交互式多轮 REPL，流式默认，`--no-stream` 切换，`--max-history N` 裁剪。

- [ ] **Step 1: 写脚本**

结构（要点）：

```python
"""I2 交付物：多轮流式 REPL。"""

import argparse
import sys

from agentlab.config import ConfigError
from agentlab.llm import LLMError, chat, chat_stream


def trim(messages: list[dict], max_len: int) -> list[dict]:
    """超过上限时丢最旧的 user/assistant 对，保留 system。"""
    while len(messages) > max_len and len(messages) >= 2:
        messages = messages[2:]
    return messages


def main() -> int:
    parser = argparse.ArgumentParser(description="多轮流式对话")
    parser.add_argument("--no-stream", action="store_true", help="关闭流式")
    parser.add_argument("--max-history", type=int, default=20)
    args = parser.parse_args()

    messages: list[dict] = []
    try:
        while True:
            try:
                user = input("你> ")
            except EOFError:
                break
            except KeyboardInterrupt:
                print()
                break
            if user.strip().lower() in ("exit", "quit"):
                break
            if not user.strip():
                continue

            messages.append({"role": "user", "content": user})
            print("AI> ", end="", flush=True)
            try:
                if args.no_stream:
                    result = chat(messages)
                    print(result.text)
                    messages.append({"role": "assistant", "content": result.text})
                else:
                    parts: list[str] = []
                    for piece in chat_stream(messages):
                        parts.append(piece)
                        print(piece, end="", flush=True)
                    print()
                    messages.append({"role": "assistant", "content": "".join(parts)})
            except ConfigError as exc:
                print(f"\n配置错误：\n{exc}", file=sys.stderr)
                return 1
            except LLMError as exc:
                print(f"\n调用失败：{exc}", file=sys.stderr)
                return 1
            except KeyboardInterrupt:
                print("\n[已中断本轮]")
            messages = trim(messages, args.max_history)
    finally:
        print("\n再见")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
```

- [ ] **Step 2: 多轮验收（mock 运行中）**

终端 A：`make mock`
终端 B：`cd python && uv run scripts/02_chat.py`

输入两次：`你好`、`我叫张三`。
Expected:
- 每次 `AI>` 后逐块出现回复。
- 第二次回复是 `[mock] 收到 3 条消息，最后一条是：我叫张三`（历史真的带上了）。

- [ ] **Step 3: 非流式对比**

`uv run scripts/02_chat.py --no-stream`，输入 `你好`。
Expected: 一次性出现完整回答，然后换行。

- [ ] **Step 4: Ctrl-C / Ctrl-D 验收**

- 在 `你>` 处按 Ctrl-C：换行 + `再见`，返回码 0。
- Ctrl-D：同样干净退出。

- [ ] **Step 5: 回归**

Run: `cd .. && make test`
Expected: `9 passed`。

---

### Task 4: I2 讲义与练习

**Files:**
- Create: `python/scripts/exercises/06_stream_and_yield.py`
- Modify: `docs/python-basics.md`（追加 I2 一节）

- [ ] **Step 1: 写练习**

```python
"""I2 练习：while、生成器 yield、SSE 解析。

填完 2 个 TODO，运行：uv run python scripts/exercises/06_stream_and_yield.py
"""

# TODO 1：解析 SSE 行列表，返回所有 delta.content 文本（跳过 [DONE] 与杂音行）
def parse_sse(lines: list[str]) -> list[str]:
    ...

# TODO 2：生成器 countdown(n)：从 n 数到 1，逐个 yield
def countdown(n: int):
    ...


assert parse_sse([
    'data: {"choices":[{"delta":{"content":"你"}}]}',
    'data: {"choices":[{"delta":{"content":"好"}}]}',
    "data: [DONE]",
    "",
]) == ["你", "好"]
assert list(countdown(3)) == [3, 2, 1]
assert list(countdown(0)) == []

print("I2 练习通过 ✅")
```

- [ ] **Step 2: 验证参考答案并还原 TODO**

参考答案要点：`parse_sse` 用 `json.loads` 解析 `data:` 行，取 `choices[0].delta.content`；`countdown` 用 `for i in range(n, 0, -1): yield i`。

Run: `cd python && uv run python scripts/exercises/06_stream_and_yield.py`
Expected: `I2 练习通过 ✅`，然后还原 TODO 版。

- [ ] **Step 3: 写 I2 讲义并授课**

追加到 `docs/python-basics.md`：
- `while` 与 `input()`/`EOFError`/`KeyboardInterrupt`。
- 生成器：`yield` 暂停/恢复；迭代器；Go 对照：生产者 channel。
- SSE 格式：`data: JSON`、空行分隔、`[DONE]`；为什么不能用 `json.loads` 直接解整个响应。
- `argparse`：`add_argument`、`--no-stream`、`--max-history`。
- 历史裁剪：成对丢弃。
- 授课流程：讲 → 用户做练习 → 用户复述「为什么 `chat_stream` 返回的是生成器而不是列表」。

---

### Task 5: 验收与收尾

- [ ] **Step 1: 全链路验收**

- 多轮记忆（第二条回复消息数为 3）。
- 流式首块早于整段结束。
- Ctrl-C/Ctrl-D 干净退出。
- `--no-stream` 正常。
- `make test` → `9 passed`。

- [ ] **Step 2: 填 learning-log**

在 `docs/learning-log.md` 增加 I2 三行（新 Python 点 / 踩坑 / Go 对照）。

- [ ] **Step 3: 最终检查**

```bash
make test
git status --short
```

Expected: `9 passed`；没有 `.env`。

- [ ] **Step 4: 提交（需用户同意）**

仅在用户明确说「提交」后执行。
