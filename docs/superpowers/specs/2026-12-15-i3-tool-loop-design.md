# I3 手写工具循环设计（短设计）

## 意图

在 I1/I2 的对话客户端之上，做出 `python/scripts/03_tool_agent.py`：模型可以调用三个本地工具（计算器、`read_file`、HTTP GET），把工具结果回填进对话，循环到模型给出最终回答。它是 7 轮里的核心——第一次让模型「动手」，也是 I4 服务化的内核。

## 目标

- 多步任务一次跑完：模型一次请求可产生多个 `tool_calls`，或跨轮连续调用（例如先读文件、再算数）。
- 工具抛错不崩：错误作为 `tool_result` 写回对话，模型能看到并自我纠正。
- `--verbose` 能 trace 每一轮的 messages / 工具调用 / 工具结果。
- mock 模式即可完整验收，不依赖真实 key；I1/I2 的既有行为不回归。
- 全程有测试：`llm.chat` 工具调用解析、工具执行、agent 循环，既有测试保持全绿。

## 非目标

- 不做流式 tool_calls 累积（I4 做服务时再说）。
- 不做并发工具执行（I5）；本轮工具按顺序执行。
- 不做交互式 REPL（`02_chat.py` 已经是了）；本轮单次问答。
- 不引入新依赖，不用 OpenAI SDK。
- 不做权限系统/多 session/持久化。

## 约束

- Python 3.12 + uv；只用 `httpx` + 标准库（`ast`、`json`、`argparse`、`pathlib`）。
- OpenAI/DeepSeek 兼容的 function calling 协议：
  - 请求带 `tools: [{"type":"function","function":{name,description,parameters}}]`
  - 响应 `choices[0].message` 可能没有文本、只有 `tool_calls: [{id, type, function:{name, arguments}}]`，`finish_reason: "tool_calls"`
  - 回填消息：`{"role":"tool","tool_call_id":...,"content":"..."}`
- mock 默认行为保持不变（I1/I2 验收依赖它）；只在请求带 `tools` 且命中场景时走工具调用。
- 验证在 `python/` 下用 `uv run`；mock 由 `make mock` 启动。

## 方案（已选 A）

A. **手写循环 + 非流式 + 拆模块**：`llm.chat` 支持 `tools` 参数与 `tool_calls` 返回；新增 `agentlab/tools.py`（工具注册表 + 三个工具）与 `agentlab/agent.py`（控制循环）；`03_tool_agent.py` 是薄 CLI；mock 按关键词脚本化返回 `tool_calls`。

- 优点：协议最简单，核心循环看得清；模块拆分为 I4 服务化铺路；每层可单测。
- 代价：文件多一个，但每个都小。

被否：
- B 全流式累积 `delta.tool_calls`：协议拼装喧宾夺主，I3 学不到核心循环。
- C 全部塞进一个脚本：文件短，但 I4/I5 要拆出来。
- CLI 形式选**单次问答**（`03_tool_agent.py "问题"`），重点在循环；REPL 到 I4 再说。

## 设计决定

1. **`llm.chat(messages, settings=None, *, tools=None, transport=None)`**
   - `tools` 非空时加入 payload；为 `None` 时 payload 与现在完全一致。
   - `ChatResult` 新增：`tool_calls: list[dict] = []`、`message: dict = {}`（原样保留 assistant 消息，供回填历史）；`text` 在只有 tool_calls 时为 `""`。
   - 允许 `content` 为 `None`；若既无字符串 `content` 又无 `tool_calls` 才抛 `LLMError`。
2. **`agentlab/tools.py`**
   - `TOOL_SCHEMAS: list[dict]`：三个工具的 OpenAI schema。
   - `execute_tool(name: str, arguments: str) -> str`：解析 JSON 参数；未知工具、非法 JSON、工具内部异常都**不抛出**，统一变成 `"错误：..."` 字符串回填给模型；成功返回结果字符串。
   - `calculator(expression)`：用 `ast.parse(..., mode="eval")` 白名单求值（Expression/BinOp `+ - * / // % **`/UnaryOp/数字常量），拒绝函数调用、变量、属性等；除零给中文错误；指数绝对值超过 100 拒绝（防 `9**999999`）。
   - `read_file(path)`：只允许仓库根目录内（`Path(__file__).resolve().parents[3]`，用 `resolve()` + `is_relative_to` 防 `../` 逃逸）；文件不存在/是目录给错误；内容超过 4000 字符截断。
   - `http_get(url)`：只允许 `http`/`https`；`httpx.get(timeout=5, follow_redirects=True)`；返回状态码 + 正文（截断 2000 字符）；网络异常变错误字符串。
3. **`agentlab/agent.py`**
   - `run_agent(question: str, settings=None, *, transport=None, verbose=False, max_rounds=8) -> str`。
   - 循环：`chat(messages, tools=TOOL_SCHEMAS)` → 追加 `result.message` → 若有 `tool_calls`，逐个 `execute_tool` 并把 `{"role":"tool","tool_call_id":...,"content":...}` 追加进 messages → 继续；无 `tool_calls` 则返回 `result.text`。
   - 超过 `max_rounds` 抛 `LLMError("工具调用轮数超过上限")`。
   - `verbose=True` 时把每轮 assistant 消息与每个工具结果打 JSON 到 `sys.stderr`（带 `[round N]` 前缀）；最终回答只走 stdout。
4. **`python/scripts/03_tool_agent.py`**
   - `argparse`：位置参数 `question`，`-v/--verbose`。
   - `ConfigError`/`LLMError` → stderr + 返回 1；成功返回 0。结构与 `01_hello.py` 一致。
5. **mock（`mock/server.py`）**
   - 仅当请求带 `tools` 且首个 user 消息命中关键词时才走工具场景；否则原行为不变。
   - 场景：
     - `计算 <表达式>` → 第 1 轮回 `tool_calls` 调 `calculator`；收到 tool 结果后回最终文本 `[mock] 工具结果是：<结果>`。
     - `读 <路径>` → `read_file` 同上。
     - `抓 <URL>` → `http_get` 同上。
     - `读 <路径> 然后计算 <表达式>` → 第 1 轮 `read_file`，收到结果后第 2 轮 `calculator`，再收到结果后回最终文本（演示跨轮多步）。
     - `重试`（如 `计算 重试`）→ 第 1 轮回 `calculator` 参数 `1/0`（必然报错）；tool 结果以 `错误：` 开头时第 2 轮回 `calculator` 参数 `6*7`；拿到结果后回最终文本（演示自我纠正）。
   - `tool_call_id` 用 `call_<N>` 递增；`message.content` 在工具调用轮为 `null`。
6. **测试**
   - `tests/test_llm.py`：带 `tools` 时请求体包含 schema；只返回 `tool_calls` 时解析出列表、`text == ""`、`message` 可回填。
   - `tests/test_tools.py`：计算器正常/除零/注入拒绝；`read_file` 读仓库内文件/路径逃逸拒绝；未知工具/坏 JSON 返回错误字符串。
   - `tests/test_agent.py`：用 `MockTransport` 脚本化「工具调用 → 工具结果 → 最终文本」两轮；工具报错回填后循环继续；轮数上限。
7. **验收命令**
   - `uv run scripts/03_tool_agent.py "计算 2+3*4"` → 最终文本含 `14`。
   - `uv run scripts/03_tool_agent.py "读 README.md 然后计算 1+1"` → 两步工具调用，最终文本含 `2`。
   - `uv run scripts/03_tool_agent.py "计算 重试"` → 第 1 次除零错误回填，第 2 次算出 `42`。
   - `uv run scripts/03_tool_agent.py -v "计算 2+3*4"` → stderr 有每轮 trace。
   - `make test` → 全绿；I1/I2 回归。

## 交给实现者的空间

- verbose trace 的具体排版（缩进/单行 JSON）自定，保证可读且只在 stderr。
- mock 关键词解析的容错细节（空格、中文标点）自定，覆盖验收命令即可。
- 工具 schema 的 description 文案自定，但要能看懂模型该何时调用。
