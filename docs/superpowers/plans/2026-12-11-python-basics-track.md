# Python 基础课（以 I1 代码为教材）实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 用 7 节课带用户逐行读懂 I1 的 150 行 Python，并通过小改动和毕业考建立可迁移的基础。

**Architecture:** 每节课 = 讲义一节（追加到 `docs/python-basics.md`）+ 一个 `assert` 自测练习文件 + 一个源码小改动（按节递增）。L6 收口：独立功能改动、跑通 mock 链路、补 learning-log。这是交互式授课，执行方式应为 native（用户本人参与练习和复述），不适合子代理代跑。

**Tech Stack:** Python 3.12、uv、pytest、httpx、pydantic、python-dotenv、标准库 `pathlib` / `dataclasses` / `sys` / `time`。

**Spec:** `docs/superpowers/specs/2026-12-11-python-basics-track-design.md`

## Global Constraints

- 每节 45–60 分钟；L0–L6 共 7 节。
- 教材只用现有代码：`python/src/agentlab/config.py`、`python/src/agentlab/llm.py`、`python/scripts/01_hello.py`、`python/tests/`。
- 练习文件放 `python/scripts/exercises/`；讲义只追加到 `docs/python-basics.md`。
- 中文讲解，每节至少 1 处 Go 对照。
- 不新增依赖；练习只用标准库 + 现有依赖，用 `assert` 自测。
- 不碰 I2、不加 Agent 功能；不改业务代码，除非本节步骤明确写了改什么。
- 所有 Python 命令在 `python/` 目录下执行，用 `uv run`。
- 参考答案只放在讲义每节末尾，练习文件里只留 TODO；先做后看。
- 提交只在用户明确同意后做，本计划不自动 commit。

## Review Focus

- `.env` 里是 mock 或真实 key；`.gitignore` 已覆盖 `.env`。每次提交前跑 `git status --short`，确认没有敏感文件。
- mock 没启动时 `make i1` 会报「网络请求失败」。L0 和 L6 的验收必须先启动 mock，否则用户会以为代码坏了。
- 用户做完练习改了源码，但没跑全量测试。每节结束都跑 `make test`，确保仍是全绿。
- 练习文件的答案解析直接可见会毁掉练习。答案只放讲义折叠区，练习文件保持 TODO 状态。
- 用户口头讲不出本节内容却进入下一节。每节最后的「你来讲」是硬门槛，讲不出就留在本节。

---

### Task 1: L0 把程序跑起来

**Files:**
- Create: `docs/python-basics.md`
- Create: `python/.env`（从 `.env.example` 复制，已被 gitignore）

**Interfaces:**
- Produces: `docs/python-basics.md` 的文件骨架；后续 6 节都往它末尾追加。
- Produces: 可用的 mock 环境，后续每节的验收都依赖它。

- [ ] **Step 1: 创建讲义骨架**

写入 `docs/python-basics.md`：

```markdown
# Python 基础课：读懂你自己的 150 行

教材：`python/src/agentlab/` + `python/scripts/01_hello.py` + `python/tests/`。
节奏：每节 讲解 15–20 分钟 → 练习 20–30 分钟 → 你来讲 5 分钟。
运行约定：所有命令在 `python/` 下执行，用 `uv run`。

## L0 把程序跑起来
```

- [ ] **Step 2: 配置 mock 环境**

```bash
cp python/.env.example python/.env
```

编辑 `python/.env`，只保留 mock 三行生效：

```
# DEEPSEEK_API_KEY=sk-你的key
# AGENTLAB_BASE_URL=https://api.deepseek.com/v1
# AGENTLAB_MODEL=deepseek-chat
AGENTLAB_API_KEY=mock
AGENTLAB_BASE_URL=http://127.0.0.1:8787/v1
AGENTLAB_MODEL=mock
```

- [ ] **Step 3: 启动 mock 并跑通**

终端 A（仓库根目录）：`make mock`

终端 B（仓库根目录）：`make i1 Q="你好"`

预期：stdout 打印 `[mock] 收到 1 条消息，最后一条是：你好`，stderr 打印 `[tokens] prompt=10 completion=...`。

- [ ] **Step 4: 跑测试基线**

```bash
make test
```

预期：`5 passed`。

- [ ] **Step 5: 写 L0 讲义并授课**

追加到 `docs/python-basics.md`，覆盖：
- `uv` 与 `pyproject.toml` 的分工；Go 对照：`uv sync` ≈ `go mod download`，`uv run` ≈ `go run`。
- `Makefile` 里 `sync` / `test` / `mock` / `i1` 四个目标分别做什么。
- `.env` 如何被读到：环境变量优先，文件兜底。
- `01_hello.py "你好"` 这一条命令，从参数到打印，先只给全景，不展开。

授课时让用户亲手上一步的两条命令。最后让用户用自己的话讲：这条命令做了什么。讲不出就留在本节。

- [ ] **Step 6: 停掉 mock**

停止终端 A 里的 mock 进程。

---

### Task 2: L1 读 config.py 上半（import 与 Path）

**Files:**
- Modify: `docs/python-basics.md`（追加 L1）
- Create: `python/scripts/exercises/01_imports_paths.py`
- Modify: `python/src/agentlab/config.py:27`（练习用的默认 model，验证后改回）

**Interfaces:**
- Consumes: `docs/python-basics.md` 骨架（Task 1）。
- Produces: `exercises/01_imports_paths.py`，运行成功打印 `L1 通过 ✅`。

- [ ] **Step 1: 写练习文件**

`python/scripts/exercises/01_imports_paths.py`：

```python
"""L1 练习：import 与 pathlib.Path。

填完 4 个 TODO，运行：uv run python scripts/exercises/01_imports_paths.py
"""

from pathlib import Path

# TODO 1：从 agentlab.config 导入 ENV_FILE，把下面这行换成 import
ENV_FILE = None

# TODO 2：返回 path 的 POSIX 字符串（用 str 或 as_posix）
def posix(path: Path) -> str:
    ...

# TODO 3：返回 path 的上一级目录名（用 .parent 和 .name）
def parent_name(path: Path) -> str:
    ...

# TODO 4：返回 base 目录下的 ".env" 路径（用 / 运算符）
def env_file_for(base: Path) -> Path:
    ...


assert ENV_FILE is not None, "TODO 1：还没导入 ENV_FILE"
assert ENV_FILE.name == ".env", "TODO 1：导入的 ENV_FILE 不对"
assert posix(ENV_FILE).endswith("/python/.env"), "TODO 2"
assert parent_name(ENV_FILE) == "python", "TODO 3"
assert env_file_for(Path("/tmp")) == Path("/tmp/.env"), "TODO 4"

print("L1 通过 ✅")
```

- [ ] **Step 2: 验证参考答案可运行**

把练习文件临时填成参考答案（`from agentlab.config import ENV_FILE`、`return path.as_posix()`、`return path.parent.name`、`return base / ".env"`），运行：

```bash
cd python && uv run python scripts/exercises/01_imports_paths.py
```

预期：`L1 通过 ✅`。然后把文件还原成 TODO 版本。

- [ ] **Step 3: 写 L1 讲义并授课**

追加到 `docs/python-basics.md`，覆盖并逐行对应 `config.py`：
- 模块与 import：`from __future__ import annotations` 解决什么；`from .config import Settings` 里的点。
- `Path(__file__).resolve().parents[2]`：`__file__`、`resolve()`、`parents[2]` 各是什么。
- 常量 `ENV_FILE` 的命名习惯。
- 类型注解 `api_key: str`、`-> str`；Go 对照：`func f() string` 与注解只管提示、不运行时强制。
- 默认参数与 `Field(min_length=1)` 的差别（本节点到为止，pydantic 下节展开）。

授课流程：先讲，再让用户做练习，跑到 `L1 通过 ✅`，最后让用户复述 `parents[2]` 为什么是 `python/` 目录。

- [ ] **Step 4: 练习——改默认 model**

把 `config.py` 里 `model: str = "deepseek-chat"` 改成 `"deepseek-reasoner"`，验证：

```bash
cd python && uv run python -c "from agentlab.config import Settings; print(Settings(api_key='x').model)"
```

预期：`deepseek-reasoner`。验证后改回 `"deepseek-chat"`。

- [ ] **Step 5: 回归测试（仓库根目录）**

```bash
make test
```

预期：`5 passed`。

---

### Task 3: L2 读 config.py 下半（类、pydantic、异常）并加超时配置

**Files:**
- Modify: `python/src/agentlab/config.py:31-49`
- Modify: `python/tests/test_config.py`（追加两个测试）
- Modify: `docs/python-basics.md`（追加 L2）
- Create: `python/scripts/exercises/02_class_and_errors.py`

**Interfaces:**
- Consumes: `Settings`、`ConfigError`（Task 1–2 已读）。
- Produces: `Settings.from_env()` 读取 `AGENTLAB_TIMEOUT`（float，默认 60.0），非法值抛 `ConfigError`，错误信息含 `AGENTLAB_TIMEOUT`。
- Produces: `exercises/02_class_and_errors.py`，运行成功打印 `L2 通过 ✅`。

- [ ] **Step 1: 写失败测试**

追加到 `python/tests/test_config.py`：

```python
def test_timeout_read_from_env(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("DEEPSEEK_API_KEY", "sk-test")
    monkeypatch.setenv("AGENTLAB_TIMEOUT", "5")
    assert Settings.from_env().timeout == 5.0


def test_invalid_timeout_raises_actionable_error(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("DEEPSEEK_API_KEY", "sk-test")
    monkeypatch.setenv("AGENTLAB_TIMEOUT", "abc")
    with pytest.raises(ConfigError, match="AGENTLAB_TIMEOUT"):
        Settings.from_env()
```

- [ ] **Step 2: 跑测试确认失败**

```bash
cd python && uv run pytest tests/test_config.py -q
```

预期：两个新测试 FAIL（timeout 仍是 60.0；`abc` 不抛 `ConfigError`）。

- [ ] **Step 3: 实现**

在 `config.py` 的 `from_env` 里、`return cls(...)` 之前加入：

```python
        timeout_raw = os.getenv("AGENTLAB_TIMEOUT")
        try:
            timeout = float(timeout_raw) if timeout_raw is not None else 60.0
        except ValueError as exc:
            raise ConfigError(
                f"AGENTLAB_TIMEOUT 必须是数字，当前是：{timeout_raw!r}\n"
                "  例：AGENTLAB_TIMEOUT=30"
            ) from exc
```

并把 `return cls(...)` 改为传入 `timeout=timeout`。

- [ ] **Step 4: 跑测试确认通过**

```bash
cd python && uv run pytest tests/test_config.py -q
```

预期：两个新测试 PASS。再回到仓库根目录跑全量：

```bash
make test
```

预期：`7 passed`。

- [ ] **Step 5: 写练习文件**

`python/scripts/exercises/02_class_and_errors.py`：

```python
"""L2 练习：类、pydantic 校验、自定义异常。

填完 3 个 TODO，运行：uv run python scripts/exercises/02_class_and_errors.py
"""

from agentlab.config import ConfigError, Settings

# TODO 1：返回一个 api_key="x" 的 Settings 实例
def make_settings() -> Settings:
    ...

# TODO 2：用 try/except ValueError 检测 Settings(api_key="") 是否报错；报错返回 True，否则 False
def rejects_empty_key() -> bool:
    ...

# TODO 3：定义 TimeoutTooLong(ConfigError)；check_timeout(t) 在 t > 120 时
#          raise TimeoutTooLong("超时不能超过 120 秒")，否则返回 t
class TimeoutTooLong(ConfigError):
    ...


def check_timeout(t: float) -> float:
    ...


assert make_settings().api_key == "x", "TODO 1"
assert make_settings().model == "deepseek-chat", "TODO 1"
assert rejects_empty_key() is True, "TODO 2"
assert check_timeout(30) == 30, "TODO 3"
try:
    check_timeout(300)
except TimeoutTooLong as exc:
    assert "120" in str(exc), "TODO 3"
else:
    raise AssertionError("TODO 3：300 应该被拒绝")

print("L2 通过 ✅")
```

- [ ] **Step 6: 验证参考答案并还原 TODO**

临时填写后运行：

```bash
cd python && uv run python scripts/exercises/02_class_and_errors.py
```

预期：`L2 通过 ✅`。还原成 TODO 版本。

- [ ] **Step 7: 写 L2 讲义并授课**

追加到 `docs/python-basics.md`，覆盖：
- `class Settings(BaseModel)`：类、继承、字段声明即校验；Go 对照：带校验的 struct + 构造器。
- pydantic 什么时候报错（构造时），`ValidationError` 是 `ValueError` 的子类。
- `@classmethod` 与 `cls`；`from_env` 为什么是类方法。
- 自定义异常 `ConfigError(RuntimeError)` 的用途：让调用方按错误类型分支。
- `os.getenv(...) or os.getenv(...)` 的短路；`dict.get` 与默认值。
- `raise ... from exc` 保留原始异常链（本节只提，L4 展开）。

授课流程：讲 → 用户做练习跑到 `L2 通过 ✅` → 用户复述「为什么缺 key 时看到的是可操作提示而不是 traceback」（对应 `from_env` 里的 `raise ConfigError`）。

- [ ] **Step 8: 回归测试（仓库根目录）**

```bash
make test
```

预期：`7 passed`。

> 与设计的差异：设计里 L2 练习写的是「加一个必填项」。加真正的必填字段会破坏现有 mock/真实两条链路，所以改为加 `AGENTLAB_TIMEOUT` 配置项，并让非法值给出可操作的 `ConfigError`——同样练到类、校验、自定义异常，且不破坏已有流程。

---

### Task 4: L3 读 llm.py 上半（dataclass、函数签名）并加 total_tokens

**Files:**
- Modify: `python/src/agentlab/llm.py:20-25,75-80`
- Modify: `python/tests/test_llm.py:14-34`
- Modify: `docs/python-basics.md`（追加 L3）
- Create: `python/scripts/exercises/03_dataclass_usage.py`

**Interfaces:**
- Consumes: `ChatResult`（现状：`text`、`prompt_tokens`、`completion_tokens`）。
- Produces: `ChatResult.total_tokens: int = 0`；`chat()` 从 `usage.total_tokens` 填充。
- Produces: `exercises/03_dataclass_usage.py`，运行成功打印 `L3 通过 ✅`。

- [ ] **Step 1: 改测试为失败**

在 `python/tests/test_llm.py` 的 `test_chat_returns_text_and_usage` 里：
1. 把 handler 返回的 `usage` 改成 `{"prompt_tokens": 7, "completion_tokens": 3, "total_tokens": 10}`。
2. 末尾追加 `assert result.total_tokens == 10`。

- [ ] **Step 2: 跑测试确认失败**

```bash
cd python && uv run pytest tests/test_llm.py -q
```

预期：FAIL，`ChatResult` 没有 `total_tokens`。

- [ ] **Step 3: 实现**

`llm.py` 的 `ChatResult` 加字段 `total_tokens: int = 0`；`chat()` 返回处加：

```python
        total_tokens=int(usage.get("total_tokens", 0)),
```

- [ ] **Step 4: 跑测试确认通过**

```bash
cd python && uv run pytest tests/test_llm.py -q
```

预期：PASS。再回仓库根目录跑 `make test`，预期 `7 passed`。

- [ ] **Step 5: 写练习文件**

`python/scripts/exercises/03_dataclass_usage.py`：

```python
"""L3 练习：dataclass、类型注解、默认值。

填完 2 个 TODO，运行：uv run python scripts/exercises/03_dataclass_usage.py
"""

from dataclasses import dataclass

# TODO 1：定义 dataclass Usage，字段：
#         prompt_tokens: int、completion_tokens: int、total_tokens: int = 0
@dataclass
class Usage:
    ...

# TODO 2：逐字段相加两个 Usage，返回新的 Usage（total_tokens 也要相加）
def add_usage(a: Usage, b: Usage) -> Usage:
    ...


u1 = Usage(prompt_tokens=3, completion_tokens=2, total_tokens=5)
u2 = Usage(prompt_tokens=2, completion_tokens=3, total_tokens=5)

assert u1.total_tokens == 5, "TODO 1"
assert Usage(prompt_tokens=1, completion_tokens=1).total_tokens == 0, "TODO 1：默认值"
assert add_usage(u1, u2) == Usage(prompt_tokens=5, completion_tokens=5, total_tokens=10), "TODO 2"
assert add_usage(u1, u2) is not u1, "TODO 2：要返回新对象"

print("L3 通过 ✅")
```

- [ ] **Step 6: 验证参考答案并还原 TODO**

临时填写后运行：

```bash
cd python && uv run python scripts/exercises/03_dataclass_usage.py
```

预期：`L3 通过 ✅`。还原成 TODO 版本。

- [ ] **Step 7: 写 L3 讲义并授课**

追加到 `docs/python-basics.md`，覆盖：
- `@dataclass` 自动生成 `__init__` / `__eq__` / `__repr__`；`is not` 与 `==` 的区别。
- `llm.py` 的函数签名：`messages: list[dict]`、`settings: Settings | None = None`、`*` 之后的参数只能按关键字传（`transport`）。
- `transport` 为什么默认 `None`：生产不传，测试注入。
- dict 字面量与 f-string；Go 对照：struct literal ≈ dict 字面量，`ChatResult` ≈ struct，`*` ≈ Go 的无「可选参数」→ 用 option struct / 关键字参数。
- `response.json()` 返回的 dict 嵌套结构，`.get()` 链。

授课流程：讲 → 用户做练习 → 用户复述「`transport` 为什么要带 `*`」（防止调用方误把第 3 个位置参数当 transport）。

- [ ] **Step 8: 回归测试（仓库根目录）**

```bash
make test
```

预期：`7 passed`。

---

### Task 5: L4 读 llm.py 下半（with、异常、错误分支）并细化 5xx

**Files:**
- Modify: `python/src/agentlab/llm.py:46-60`
- Modify: `python/tests/test_llm.py`（追加测试）
- Modify: `docs/python-basics.md`（追加 L4）
- Create: `python/scripts/exercises/04_exceptions.py`

**Interfaces:**
- Consumes: `chat()` 的错误分支（401 / 429 / 其它 4xx）。
- Produces: 5xx 走单独分支，错误信息含「服务端」，不再落到通用的 `HTTP {status}` 文案。

- [ ] **Step 1: 写失败测试**

追加到 `python/tests/test_llm.py`：

```python
def test_5xx_mentions_server_side() -> None:
    transport = httpx.MockTransport(lambda request: httpx.Response(503, text="down"))

    with pytest.raises(LLMError, match="服务端"):
        chat([{"role": "user", "content": "hi"}], settings=SETTINGS, transport=transport)
```

- [ ] **Step 2: 跑测试确认失败**

```bash
cd python && uv run pytest tests/test_llm.py -q
```

预期：FAIL，错误信息是「模型返回 HTTP 503」而不是「服务端」。

- [ ] **Step 3: 实现**

在 429 分支之后、通用 `>= 400` 之前插入：

```python
    if response.status_code >= 500:
        body = response.text[:300]
        raise LLMError(f"模型服务端错误（{response.status_code}）：{body}")
```

- [ ] **Step 4: 跑测试确认通过**

```bash
cd python && uv run pytest tests/test_llm.py -q
```

预期：PASS。再回仓库根目录跑 `make test`，预期 `8 passed`。

- [ ] **Step 5: 写练习文件**

`python/scripts/exercises/04_exceptions.py`：

```python
"""L4 练习：with、try/except、raise from、.get 链。

填完 2 个 TODO，运行：uv run python scripts/exercises/04_exceptions.py
"""


class UpstreamError(RuntimeError):
    """上游服务错误。"""


# TODO 1：触发 ValueError("bad json")，把它包成 UpstreamError("解析失败")，
#         用 from 保留原始异常链
def explain() -> None:
    ...

# TODO 2：返回 data["items"] 的第一个元素；没有 items 或为空返回 None。
#         用 data.get("items") or []，不要用 data["items"]
def first_item(data: dict) -> dict | None:
    ...


try:
    explain()
except UpstreamError as exc:
    assert isinstance(exc.__cause__, ValueError), "TODO 1：要用 raise ... from"
    assert "解析失败" in str(exc), "TODO 1"
else:
    raise AssertionError("TODO 1：explain() 应该抛 UpstreamError")

assert first_item({}) is None, "TODO 2"
assert first_item({"items": []}) is None, "TODO 2"
assert first_item({"items": [{"id": 1}]}) == {"id": 1}, "TODO 2"

print("L4 通过 ✅")
```

- [ ] **Step 6: 验证参考答案并还原 TODO**

临时填写后运行：

```bash
cd python && uv run python scripts/exercises/04_exceptions.py
```

预期：`L4 通过 ✅`。还原成 TODO 版本。

- [ ] **Step 7: 写 L4 讲义并授课**

追加到 `docs/python-basics.md`，覆盖：
- `with httpx.Client(...) as client`：上下文管理器负责关闭连接；Go 对照：`defer resp.Body.Close()`。
- `try/except` 捕获顺序与具体异常优先；`httpx.HTTPError` 是哪些异常的基类。
- `raise ... from exc` 与 `__cause__`。
- 状态码分支的意义：401 可操作、429 可重试、5xx 服务端问题、其它 4xx 原样返回；Go 对照：`if err != nil` 分层。
- `(choices[0].get("message") or {}).get("content")` 链式取值；`isinstance(content, str)` 为什么比 `if content` 更严谨。

授课流程：讲 → 用户做练习 → 用户复述「401 和 503 为什么给两种不同的提示」。

- [ ] **Step 8: 回归测试（仓库根目录）**

```bash
make test
```

预期：`8 passed`。

---

### Task 6: L5 读入口脚本与测试，加 --verbose

**Files:**
- Modify: `python/scripts/01_hello.py:15-37`
- Modify: `docs/python-basics.md`（追加 L5）
- Create: `python/scripts/exercises/05_argv.py`

**Interfaces:**
- Consumes: `chat()`、`ConfigError`、`LLMError`（Task 1–5 已读）。
- Produces: `01_hello.py` 支持 `-v` / `--verbose`，在发请求前把 `messages` 以 JSON 打到 stderr；其余行为不变。

- [ ] **Step 1: 写练习文件**

`python/scripts/exercises/05_argv.py`：

```python
"""L5 练习：sys.argv、返回码、列表推导。

填完 3 个 TODO，运行：uv run python scripts/exercises/05_argv.py
"""

# TODO 1：argv 里出现 "-v" 或 "--verbose" 返回 True
def has_verbose(argv: list[str]) -> bool:
    ...

# TODO 2：过滤掉 -v/--verbose，剩余元素用空格连接成一个字符串
def split_question(argv: list[str]) -> str:
    ...

# TODO 3：ok 为 True 返回 0，否则返回 1
def exit_code(ok: bool) -> int:
    ...


assert has_verbose(["-v"]) is True, "TODO 1"
assert has_verbose(["--verbose", "x"]) is True, "TODO 1"
assert has_verbose(["x"]) is False, "TODO 1"
assert split_question(["--verbose", "你好", "世界"]) == "你好 世界", "TODO 2"
assert split_question(["--verbose"]) == "", "TODO 2"
assert exit_code(True) == 0, "TODO 3"
assert exit_code(False) == 1, "TODO 3"

print("L5 通过 ✅")
```

- [ ] **Step 2: 验证参考答案并还原 TODO**

临时填写后运行：

```bash
cd python && uv run python scripts/exercises/05_argv.py
```

预期：`L5 通过 ✅`。还原成 TODO 版本。

- [ ] **Step 3: 实现 --verbose**

在 `01_hello.py` 的 `main()` 里：
- `import json`。
- 解析 `argv = sys.argv[1:]`；`verbose = "-v" in argv or "--verbose" in argv`；`question_parts = [a for a in argv if a not in ("-v", "--verbose")]`。
- 没有 `question_parts` 时打印用法并返回 2（更新用法文案，提一下 `-v`）。
- `question = " ".join(question_parts).strip()`。
- 构造 `messages` 后，若 `verbose`：

```python
        print("[messages] " + json.dumps(messages, ensure_ascii=False), file=sys.stderr)
```

- [ ] **Step 4: 验证**

终端 A（仓库根目录）：`make mock`

终端 B（仓库根目录）：

```bash
cd python && uv run scripts/01_hello.py --verbose "测试"
```

预期：stderr 有 `[messages] [{"role": "user", "content": "测试"}]`；stdout 有 `[mock] 收到 1 条消息...`。

再验证无参数：`uv run scripts/01_hello.py` 返回码 2，打印用法。

- [ ] **Step 5: 写 L5 讲义并授课**

追加到 `docs/python-basics.md`，覆盖：
- `if __name__ == "__main__":` 的意义（被 import 时不执行）；`raise SystemExit(main())` 如何变成进程返回码。
- `sys.argv` 的形状（第一个是脚本名）；`" ".join(...)`。
- 返回码约定：0 成功、1 业务失败、2 用法错误。
- pytest 的三个解剖点：函数名 `test_`、`assert`、fixture `monkeypatch`。
- `MockTransport` 怎么让测试不发真实网络请求；Go 对照：`httptest.Server` ≈ `MockTransport`，`flag` 包 ≈ 手写 argv 过滤。

授课流程：讲 → 用户做练习 → 用户复述「为什么 `chat()` 要接受 `transport` 参数」。

- [ ] **Step 6: 回归测试（仓库根目录）**

```bash
make test
```

预期：`8 passed`。

---

### Task 7: L6 毕业考

**Files:**
- Modify: `python/scripts/01_hello.py`（加耗时输出）
- Modify: `docs/learning-log.md`（填 I1 三行）
- Modify: `docs/python-basics.md`（追加 L6）

**Interfaces:**
- Consumes: 前 6 节的全部内容。
- Produces: 用户能独立完成一个不在讲义里的小功能，并跑通 mock 全链路。

- [ ] **Step 1: 独立小功能**

让用户不看讲义，完成：在 `01_hello.py` 里记录请求耗时，成功后在 stderr 打印一行 `[耗时] 0.00s`。

参考实现（只在用户卡住超过 5 分钟时给出）：

```python
import time

start = time.perf_counter()
result = chat(messages)
elapsed = time.perf_counter() - start
print(f"\n[耗时] {elapsed:.2f}s", file=sys.stderr)
```

- [ ] **Step 2: 跑通全链路**

终端 A：`make mock`
终端 B：`make i1 Q="你好"`

预期：stdout 有 `[mock] 收到 1 条消息`，stderr 有 `[tokens] ...` 和 `[耗时] ...`。

- [ ] **Step 3: 讲清调用链（口头，硬门槛）**

用户按顺序讲出这 8 个点，讲不出的点回到对应节：
1. 命令行参数怎么变成 `messages`。
2. `Settings.from_env()` 从哪里读配置，缺 key 时发生什么。
3. 请求 URL、headers、payload 各是什么。
4. `with httpx.Client(...)` 做了什么。
5. 401 / 429 / 5xx / 其它错误分别怎么处理。
6. 怎么从 JSON 里取出回答文本。
7. stdout 和 stderr 分别打印什么，为什么 tokens 走 stderr。
8. 返回码 0/1/2 各代表什么。

- [ ] **Step 4: 填 learning-log**

把 `docs/learning-log.md` 的 I1 三行填上，内容由用户口述、AI 整理：

```
## I1 单轮对话 CLI（2026-12-11）

- 新 Python 点：
- 踩坑 / 失败模式：
- Go 对照：
```

建议引导：
- 新 Python 点：模块与 import、pydantic 校验、dataclass、`with`、异常链、argv。
- 踩坑：mock 要先起、`.env` 缺了会报什么、`transport` 的 `*`。
- Go 对照：`uv` ≈ `go mod`、`with` ≈ `defer`、`MockTransport` ≈ `httptest`。

- [ ] **Step 5: 写 L6 讲义并收尾**

追加到 `docs/python-basics.md`：一张「I1 调用链」图（文字版即可）+ 下一站（I2 会用到循环、生成器、`with`、argparse、SSE）。

- [ ] **Step 6: 最终回归（仓库根目录）**

```bash
make test
git status --short
```

预期：`8 passed`；`git status --short` 里没有 `.env`，只有讲义、练习、源码和 learning-log 的改动。

- [ ] **Step 7: 提交（需用户同意）**

仅在用户明确说「提交」后执行：

```bash
git add docs/python-basics.md docs/learning-log.md docs/superpowers/ python/scripts/exercises/ python/scripts/01_hello.py python/src/agentlab/ python/tests/
git commit -m "learn: python basics track (L0-L6)"
```
