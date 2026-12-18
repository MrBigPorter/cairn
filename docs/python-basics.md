# Python 基础课：读懂你自己的 150 行

教材：`python/src/agentlab/` + `python/scripts/01_hello.py` + `python/tests/`。
节奏：每节 讲解 15–20 分钟 → 练习 20–30 分钟 → 你来讲 5 分钟。
运行约定：所有命令在 `python/` 下执行，用 `uv run`。

## L0 把程序跑起来

### 先跑，再读

这一节不读代码，只让整个链路转起来。之后每一节的代码，你都见过它实际运行时的样子。

### 两个进程

```text
终端 A：mock 服务（假装是 DeepSeek）  ←  127.0.0.1:8787
终端 B：01_hello.py                  →  发 HTTP 请求给 A
```

### uv 与 pyproject.toml

- `pyproject.toml` 声明依赖：`httpx`、`pydantic`、`python-dotenv`。
- `uv sync` 按它装依赖、建虚拟环境。
- `uv run 脚本.py` 在虚拟环境里运行脚本，不用手动 activate。

Go 对照：`uv sync` ≈ `go mod download`，`uv run` ≈ `go run`，`pyproject.toml` ≈ `go.mod`。

### Makefile 的四个目标

| 目标 | 命令 | 作用 |
|---|---|---|
| `make sync` | `cd python && uv sync` | 装依赖 |
| `make test` | `cd python && uv run pytest -q` | 跑测试 |
| `make mock` | `python3 mock/server.py` | 启动 mock |
| `make i1` | `cd python && uv run scripts/01_hello.py "$(Q)"` | 单轮对话 |

### .env 的优先级

`Settings.from_env()` 先 `load_dotenv`，再 `os.getenv`。已存在的环境变量优先，文件里的值兜底。

### 全景（先不展开）

`01_hello.py "你好"` → 构造 messages → 读配置 → POST /v1/chat/completions → 取 choices[0].message.content → 打印到 stdout，tokens 打印到 stderr。

之后 L1–L5 会把这条链上的每一段拆开讲。

### 本节验收

- mock 与客户端两个终端都跑起来
- `make i1 Q="你好"` 输出 `[mock] 收到 1 条消息，最后一条是：你好`
- `make test` 全绿
- 你能用一句话说出「这条命令做了什么」

## L1 config.py 上半：import 与 Path

这一节读 [python/src/agentlab/config.py](python/src/agentlab/config.py) 的第 1–15 行。

### 这个文件在解决什么

把「模型地址、API key、超时」这些散落的东西收进一个 `Settings`，从 `.env` 或环境变量读，缺了就给可操作的提示。L1 先看它怎么定位文件，L2 再看怎么校验。

### 1. 模块、包、import

- **模块**：一个 `.py` 文件。
- **包**：一个带 `__init__.py` 的目录，`agentlab` 就是包。
- `from agentlab.config import Settings`：从 `agentlab` 包里的 `config` 模块，导入 `Settings` 这个名字。
- import 通常分组：标准库 → 第三方 → 项目自己的，组间空一行。

`from __future__ import annotations`：让类型注解延迟成字符串，避免循环引用、兼容新语法。必须放在文件最前面。

Go 对照：`import "agentlab/config"` 必须带包名前缀；Python 的 `from ... import ...` 可以只带名字进来。

### 2. `__file__` 与 `Path`

```python
ENV_FILE = Path(__file__).resolve().parents[2] / ".env"
```

- `__file__`：当前文件的路径，Python 自动提供。
- `resolve()`：转成绝对路径。
- `parents[0]` 是父目录，`[1]` 再上一级……这里是 `config.py → agentlab → src → python`。
- `/`：`Path` 重载了除法运算符，用来拼路径。

Go 对照：Go 没有 `__file__`，得用 `runtime.Caller` 或注入路径；拼路径用 `filepath.Join`。

### 3. 常量

`ENV_FILE` 全大写，是「这是常量，别改」的约定。Python 不强制。

### 4. 类型注解

```python
api_key: str
def from_env(cls) -> "Settings":
```

注解是给人和工具看的，**运行时不校验**。`str | None` 表示「字符串或 None」。

Go 对照：Go 的类型写在名字后面，是编译器强制的；Python 的注解不拦任何东西。

### 5. 默认参数

```python
base_url: str = "https://api.deepseek.com/v1"
```

不传就用默认值。默认值在**定义时**求值一次。

### 本节练习

1. 做完 `python/scripts/exercises/01_imports_paths.py` 里的 4 个 TODO：

```bash
cd python && uv run python scripts/exercises/01_imports_paths.py
```

看到 `L1 通过 ✅` 就算过。

2. 把 `config.py` 的默认 model 临时改成 `"deepseek-reasoner"`，用这条命令验证，再改回去：

```bash
cd python && uv run python -c "from agentlab.config import Settings; print(Settings(api_key='x').model)"
```

### 你来讲

`parents[2]` 为什么指向的是 `python/` 目录？从 `config.py` 出发数一遍。

### 练习答案（先做再看）

<details>
<summary>点开看参考实现</summary>

```python
from agentlab.config import ENV_FILE

def posix(path: Path) -> str:
    return path.as_posix()

def parent_name(path: Path) -> str:
    return path.parent.name

def env_file_for(base: Path) -> Path:
    return base / ".env"
```

</details>

## L2 config.py 下半：类、pydantic、异常

这一节读 [python/src/agentlab/config.py](python/src/agentlab/config.py) 的第 18–55 行——从 `ConfigError` 到 `from_env` 的 `return`。

### 1. `class Settings(BaseModel)`：类的三个问题

```python
class Settings(BaseModel):
    api_key: str = Field(min_length=1)
    base_url: str = "https://api.deepseek.com/v1"
    model: str = "deepseek-chat"
    timeout: float = 60.0
```

- **类体里写 `名字: 类型 = 默认值`，就是字段声明。** 不是普通变量赋值——pydantic 的 `ModelMetaclass` 读走这些声明，不留在类上。
- `Settings(api_key="x")` 调用的是 pydantic 生成的 `__init__`，会在**构造时**校验：类型不对、`min_length` 不满足，都当场抛 `ValidationError`。
- 每个实例的字段互相独立，`s1.timeout = 1` 不会影响 `s2.timeout`。

Go 对照：

```go
type Settings struct {
    APIKey  string
    BaseURL string
}
func NewSettings(apiKey string) (Settings, error) { ... }  // 手写校验
```

Python 把「结构体 + 手写校验构造器」压成了一行声明。

### 2. pydantic 什么时候报错

只在**构造时**：

```python
Settings(api_key="")   # ValidationError: String should have at least 1 character
```

`ValidationError` 是 **`ValueError` 的子类**——所以练习里 `except ValueError` 能接住它。这是 Python 异常体系里很重要的一个习惯：接宽一点，兼容更多调用方式。

### 3. `@classmethod` 与 `cls`

```python
@classmethod
def from_env(cls) -> "Settings":
```

- `@classmethod`：**第一个参数是类本身**（约定叫 `cls`），不是实例。
- 所以 `Settings.from_env()` 不用先建实例；`cls(...)` 就是 `Settings(...)`。
- 为什么用类方法：它是个「从环境变量造出一个 Settings」的**备用构造器**，产出新对象，和 `__init__` 平级，自然属于类。

Go 对照：≈ `func FromEnv() (Settings, error)`——但 Go 只能写成包级函数，Python 可以挂在类上，调用处更整齐。

### 4. 自定义异常 `ConfigError`

```python
class ConfigError(RuntimeError):
    """配置缺失或非法，给使用者可操作的提示。"""
```

- 只留一个 `pass`（文档字符串）就够了：`args`、`str()`、`__mro__` 全从 `BaseException` 继承。
- 用途：**让调用方能按错误类型分支**。`01_hello.py` 里 `except ConfigError` 就打印友好提示，`except LLMError` 走另一条路，其它异常才打印 traceback。

Go 对照：≈ 定义 `var ErrConfig = errors.New(...)` + `errors.Is` / `errors.As`。

### 5. `from_env` 里的读值写法

```python
api_key = os.getenv("DEEPSEEK_API_KEY") or os.getenv("AGENTLAB_API_KEY")
base_url = os.getenv("AGENTLAB_BASE_URL", "https://api.deepseek.com/v1")
```

- `os.getenv(k)`：没设返回 `None`。
- `a or b`：`a` 为假值（`None`、`""`）就取 `b`，否则取 `a`。**返回的是操作数本身，不是 bool。**
- `os.getenv(k, default)`：第二个参数是默认值，一行搞定。

### 6. `raise ... from exc` 保留异常链

```python
except ValueError as exc:
    raise ConfigError(
        f"AGENTLAB_TIMEOUT 必须是数字，当前是：{timeout_raw!r}\n"
        "  例：AGENTLAB_TIMEOUT=30"
    ) from exc
```

- 这里是本节新加的：非法超时值给出**可操作**的报错。
- `from exc` 把原始 `ValueError` 挂在新异常的 `__cause__` 上，traceback 里会显示「The above exception was the direct cause…」。
- `{timeout_raw!r}` 的 `!r` 是 `repr()`，字符串会带引号，方便看出是 `'abc'` 还是空。

Go 对照：`fmt.Errorf("...: %w", err)`——都强调「保留底层错误，别吞掉」。

### 本节练习

做完 `python/scripts/exercises/02_class_and_errors.py` 里的 3 个 TODO：

```bash
cd python && uv run python scripts/exercises/02_class_and_errors.py
```

看到 `L2 通过 ✅` 就算过。

### 你来讲

`Settings.from_env()` 在缺 API key 时，用户看到的是三行中文提示，而不是一大段 traceback。这是哪几行代码的功劳？为什么 `except ConfigError` 能接住它？

### 练习答案（先做再看）

<details>
<summary>点开看参考实现</summary>

```python
def make_settings() -> Settings:
    return Settings(api_key="x")

def rejects_empty_key() -> bool:
    try:
        Settings(api_key="")
    except ValueError:
        return True
    return False

class TimeoutTooLong(ConfigError):
    """超时配置过长。"""

def check_timeout(t: float) -> float:
    if t > 120:
        raise TimeoutTooLong("超时不能超过 120 秒")
    return t
```

</details>

## L3 llm.py 上半：dataclass 与函数签名

这一节读 [python/src/agentlab/llm.py](python/src/agentlab/llm.py) 的第 1–40 行，并给 `ChatResult` 加一个 `total_tokens` 字段。

### 1. `@dataclass` 自动生成三个方法

```python
@dataclass
class ChatResult:
    text: str
    prompt_tokens: int = 0
    completion_tokens: int = 0
    total_tokens: int = 0
```

`@dataclass` 是装饰器，读完类声明后自动补上：

| 自动生成 | 作用 | Go 对照 |
|---|---|---|
| `__init__` | `ChatResult(text="hi")` 能构造 | `ChatResult{Text: "hi"}` |
| `__eq__` | `a == b` 按字段逐个比较 | `==` 比较 struct 值 |
| `__repr__` | `print(r)` 显示 `ChatResult(text='hi', ...)` | `%+v` |

手写这三样要几十行，`@dataclass` 一行声明就给你了。

注意默认值规则：**有默认值的字段必须排在没默认值的后面**——`text: str` 在前，`prompt_tokens: int = 0` 在后。和 Go 一样，Python 不允许「默认参数后面跟必需的」。

### 2. `is not` 与 `==` 是两回事

```python
a == b       # 值相等：字段都一样
a is not b   # 不是同一个对象：内存地址不同
```

练习里 `add_usage(u1, u2) is not u1` 是在要求：**返回新对象，别就地改传进来的**。

Go 对照：struct 是值类型，传参自动拷贝；Python 的对象是引用，默认传引用，所以「返回新对象」需要你显式构造。这是两种语言在「值 vs 引用」上的根本差异。

### 3. `chat()` 的函数签名

```python
def chat(
    messages: list[dict],
    settings: Settings | None = None,
    *,
    transport: httpx.BaseTransport | None = None,
) -> ChatResult:
```

- `messages: list[dict]`：`list[dict]` 就是「列表，里面是字典」——消息数组。
- `settings: Settings | None = None`：可以不传；不传时函数里 `settings = settings or Settings.from_env()` 兜底。
- `*`：星号之后**只能按关键字传**。`chat(msgs, settings, transport)` 这种按位置传 `transport` 会被拒绝，必须写 `transport=...`。

为什么 `transport` 要加 `*`：防止调用方误把第三个位置参数当成 transport 传进来。它只是测试注入点，生产调用永远不该出现。Go 没有「可选参数」，通常靠 option struct；Python 用默认参数 + `*` 表达「这个参数只能显式点名传」。

### 4. dict 字面量与 f-string

```python
payload = {
    "model": settings.model,
    "messages": messages,
    "stream": False,
}
url = f"{settings.base_url.rstrip('/')}/chat/completions"
```

- `{"key": value}` = dict 字面量。`json=` 传给 httpx 时，库帮你转成 JSON 文本。
- `f"..."` 里的 `{}` 是插值；`rstrip('/')` 把尾部所有 `/` 去掉，避免拼出 `//chat/completions`。

Go 对照：`map[string]any{...}` ≈ dict 字面量；但 Go 没有 f-string，得 `fmt.Sprintf`。

### 5. 从嵌套 dict 取值

```python
choices = data.get("choices") or []
content = (choices[0].get("message") or {}).get("content")
usage = data.get("usage") or {}
```

`response.json()` 返回的是一层层嵌套的 dict。`.get()` 取不到返回 `None`，再用 `or {}` 转成空 dict 继续 `.get()`——避免 `KeyError` 和 `None.get(...)`。

本节新增的 `total_tokens` 就是在 `usage` 里多 `.get` 一项。

### 本节练习

做完 `python/scripts/exercises/03_dataclass_usage.py` 里的 2 个 TODO：

```bash
cd python && uv run python scripts/exercises/03_dataclass_usage.py
```

看到 `L3 通过 ✅` 就算过。

### 你来讲

`chat()` 的 `transport` 参数前面为什么有个 `*`？如果没有 `*`，调用方可能犯什么错？

### 练习答案（先做再看）

<details>
<summary>点开看参考实现</summary>

```python
@dataclass
class Usage:
    prompt_tokens: int
    completion_tokens: int
    total_tokens: int = 0

def add_usage(a: Usage, b: Usage) -> Usage:
    return Usage(
        prompt_tokens=a.prompt_tokens + b.prompt_tokens,
        completion_tokens=a.completion_tokens + b.completion_tokens,
        total_tokens=a.total_tokens + b.total_tokens,
    )
```

</details>

## L4 llm.py 下半：with、异常链、状态码分支

这一节读 [python/src/agentlab/llm.py](python/src/agentlab/llm.py) 的第 46–74 行，并给 5xx 加单独的错误分支。

### 1. `with ... as`：自动收尾

```python
with httpx.Client(timeout=settings.timeout, transport=transport) as client:
    response = client.post(url, json=payload, headers=headers)
```

`with` 块结束时，`client.close()` 会被**自动调用**——即使里面抛了异常也一样。这叫「上下文管理器」。

Go 对照：`defer resp.Body.Close()`——都是「离开这段就清理」，区别是 Go 要你记得写 `defer`，Python 由 `with` 保证。

### 2. `try/except` 的顺序

```python
try:
    with httpx.Client(...) as client:
        response = client.post(...)
except httpx.TimeoutException as exc:
    raise LLMError(...) from exc
except httpx.HTTPError as exc:
    raise LLMError(...) from exc
```

- 从上到下匹配，**先具体、后宽泛**。`TimeoutException` 是 `HTTPError` 的子类，所以必须先写。
- 都没匹配的异常会继续往上冒。

### 3. `raise ... from exc` 和 `__cause__`

```python
except httpx.TimeoutException as exc:
    raise LLMError(f"请求超时（{settings.timeout}s）：{url}") from exc
```

- 对外抛 `LLMError`，对内用 `from` 挂上原始异常。
- 原始异常存在 `exc.__cause__` 里，traceback 会显示「direct cause」。
- Go 对照：`fmt.Errorf("请求超时: %w", err)`——不吞底层错误。

### 4. 状态码分支：给每种错误一个归属

```python
if response.status_code == 401:
    raise LLMError("鉴权失败（401）：检查 DEEPSEEK_API_KEY ...")
if response.status_code == 429:
    raise LLMError("被限流（429）：稍后重试 ...")
if response.status_code >= 500:
    raise LLMError(f"模型服务端错误（{response.status_code}）：{body}")
if response.status_code >= 400:
    raise LLMError(f"模型返回 HTTP {response.status_code}：{body}")
```

| 状态码 | 谁的错 | 用户该做什么 |
|---|---|---|
| 401 | 配置 | 查 key |
| 429 | 额度/频率 | 等一等 |
| 5xx | 服务端 | 重试、等修复 |
| 其它 4xx | 请求 | 原样看响应 |

本节新增的就是 5xx 分支：在通用 `>= 400` 之前拦截，让「服务端错误」和「请求有问题」在提示上分开。

### 5. 嵌套 dict 的安全取值

```python
choices = data.get("choices") or []
content = (choices[0].get("message") or {}).get("content")
if not isinstance(content, str):
    raise LLMError(...)
```

- `.get()` 取不到返回 `None`；`or {}` 保证下一个 `.get()` 有对象可点。
- `isinstance(content, str)` 比 `if content` 更严谨：`""` 也是 falsy，但这里是合法的空字符串吗？——不是，正常回答不会是空串，所以直接判类型。

### 本节练习

做完 `python/scripts/exercises/04_exceptions.py` 里的 2 个 TODO：

```bash
cd python && uv run python scripts/exercises/04_exceptions.py
```

看到 `L4 通过 ✅` 就算过。

### 你来讲

401 和 503 为什么给两种不同的提示？分别想让用户做什么？

### 练习答案（先做再看）

<details>
<summary>点开看参考实现</summary>

```python
def explain() -> None:
    try:
        raise ValueError("bad json")
    except ValueError as exc:
        raise UpstreamError("解析失败") from exc

def first_item(data: dict) -> dict | None:
    items = data.get("items") or []
    return items[0] if items else None
```

</details>

## L5 入口脚本与测试：argv、返回码、--verbose

这一节读 [python/scripts/01_hello.py](python/scripts/01_hello.py)，并给它加一个 `--verbose` 开关。

### 1. `if __name__ == "__main__":` 的意义

```python
if __name__ == "__main__":
    raise SystemExit(main())
```

- 直接 `python scripts/01_hello.py` 运行时，`__name__ == "__main__"` → 执行 `main()`。
- 被 `import` 时，`__name__` 是模块名 → **不执行**，只是把函数暴露出去。
- Go 里 `func main()` 只有 `package main` 才有，且总会被调用；Python 靠这个守卫来区分「运行」和「被导入」。

`raise SystemExit(main())`：`main()` 返回的整数就是**进程返回码**——相当于 Go `os.Exit(code)`，但走的是异常机制（`SystemExit` 是特殊异常）。

### 2. `sys.argv` 的形状

```python
argv = sys.argv[1:]     # 扔掉脚本名，只留用户参数
```

`sys.argv[0]` 是脚本路径；从 `[1:]` 开始才是用户输入。`["-v", "你好"]` 切片后就是 `["-v", "你好"]`。

`" ".join(parts)` 把列表拼成字符串——Go 里对应 `strings.Join(parts, " ")`。

### 3. 返回码约定

| 返回码 | 含义 |
|---|---|
| 0 | 成功 |
| 1 | 业务失败（配置错、调用失败） |
| 2 | 用法错误（没给问题） |

调用方、shell、CI 都靠返回码判断成功与否。

### 4. 本节的 `--verbose`

新增逻辑：

```python
argv = sys.argv[1:]
verbose = "-v" in argv or "--verbose" in argv
question_parts = [a for a in argv if a not in ("-v", "--verbose")]

if not question_parts:
    print('用法: uv run scripts/01_hello.py [-v|--verbose] "你的问题"', file=sys.stderr)
    return 2

question = " ".join(question_parts).strip()
messages = [{"role": "user", "content": question}]

if verbose:
    print("[messages] " + json.dumps(messages, ensure_ascii=False), file=sys.stderr)
```

- `[a for a in argv if ...]` 是列表推导：过滤掉 `-v`/`--verbose`。
- `json.dumps(..., ensure_ascii=False)`：转成 JSON 文本，中文不转义。
- 打到 **stderr**：调试信息不污染 stdout（stdout 是给程序用的回答，stderr 是给人看的诊断）。

### 5. 测试的三个解剖点

`python/tests/test_llm.py` 里的测试：

```python
def test_401_raises_friendly_error() -> None:      # ① 函数名 test_
    transport = httpx.MockTransport(lambda request: httpx.Response(401, text="bad key"))  # ② 假网络
    with pytest.raises(LLMError, match="401"):     # ③ assert 的变体
        chat(...)
```

- ① pytest 自动发现 `test_` 开头的函数。
- ② `MockTransport` 拦截请求，返回假响应——不发真实网络。
- ③ `pytest.raises` 断言「必须抛这个错」。

Go 对照：`httptest.Server` ≈ `MockTransport`；Go 的 `flag` 包 ≈ 手写 argv 过滤。

### 本节练习

做完 `python/scripts/exercises/05_argv.py` 里的 3 个 TODO：

```bash
cd python && uv run python scripts/exercises/05_argv.py
```

看到 `L5 通过 ✅` 就算过。然后自己试一次：

```bash
make mock    # 终端 A
cd python && uv run scripts/01_hello.py --verbose "测试"   # 终端 B
```

### 你来讲

`chat()` 为什么要接受 `transport` 参数？生产代码会不会传它？

### 练习答案（先做再看）

<details>
<summary>点开看参考实现</summary>

```python
def has_verbose(argv: list[str]) -> bool:
    return "-v" in argv or "--verbose" in argv

def split_question(argv: list[str]) -> str:
    return " ".join(a for a in argv if a not in ("-v", "--verbose"))

def exit_code(ok: bool) -> int:
    return 0 if ok else 1
```

</details>

## L6 毕业考：独立改动与全链路

### 毕业考任务

不看讲义，独立在 `01_hello.py` 里加耗时统计：

```python
import time

start = time.perf_counter()
try:
    result = chat(messages)
    elapsed = time.perf_counter() - start
    print(f"\n[耗时] {elapsed:.2f}s", file=sys.stderr)
except ...
```

验收：stdout 有 mock 回答，stderr 有 `[tokens]` 和 `[耗时] 0.xxs`，返回码 0。

### I1 调用链（一张图记住）

```text
sys.argv[1:]
  → 过滤 -v/--verbose → " ".join → question
  → messages = [{"role": "user", "content": question}]
  → chat(messages)
       settings = settings or Settings.from_env()   # .env / 环境变量
       url = f"{base_url.rstrip('/')}/chat/completions"
       headers: Authorization: Bearer <key>
       payload: {model, messages, stream: False}
       with httpx.Client(...) as client:            # 退出自动 close
           POST
       401 → 查 key；429 → 等；5xx → 等修复；其它 4xx → 原样
       data = response.json()
       content = (choices[0].get("message") or {}).get("content")
  → print(result.text)                              # stdout
  → [tokens] / [耗时]                               # stderr
  → 返回码：0 成功 / 1 业务失败 / 2 用法错误
```

### 已掌握的清单

- 模块、包、import、`__name__` 守卫
- `pathlib.Path`：`__file__`、`resolve()`、`parents[N]`、`/`
- 类、继承、pydantic 校验、`@classmethod`
- 自定义异常、`raise`、`except`、`from exc`、`__cause__`
- `@dataclass`、`==` 与 `is`、默认字段顺序
- 函数签名：默认参数、`| None`、`*` 关键字专用、`*args`
- `with` 上下文管理器
- dict 字面量、`.get()` 链、f-string、列表推导、三元表达式
- `sys.argv`、返回码、stdout/stderr
- pytest：`test_` 函数、`assert`、`mock`、`MockTransport`、`monkeypatch`

### 下一站：I2

I2 会把单轮改成多轮 + 流式，用到的新东西：

- `while` 循环与 REPL
- 生成器与 `yield`（流式响应逐块到达）
- `with` 的更多用法
- `argparse`（正式的命令行参数解析）
- SSE（Server-Sent Events）协议

基础课到此结束。之后读 I2 的代码，遇到新的语法点再按同样方式拆。

## I2 多轮 + 流式：while、yield、SSE、argparse

这一节配合 [02_chat.py](python/scripts/02_chat.py)、[llm.py](python/src/agentlab/llm.py) 的 `chat_stream`、[mock/server.py](mock/server.py) 的 `_send_stream` 一起读。

### 1. `while` + `input()`：REPL 的骨架

```python
while True:
    try:
        user = input("你> ")
    except EOFError:
        break
    except KeyboardInterrupt:
        print()
        break
```

- `input()` 读一行，返回字符串（不含换行）；参数是提示符。
- 用户按 Ctrl-D → `EOFError`；按 Ctrl-C → `KeyboardInterrupt`。
- 两个都接住，程序就能**干净退出**，不打印 traceback。

Go 对照：`bufio.Scanner` 循环 + `scanner.Scan()`，EOF 用 `Scan()` 返回 false 判断；Ctrl-C 要 `signal.NotifyContext` 处理。

### 2. 生成器 `yield`：一次产出一个

```python
def countdown(n: int):
    for i in range(n, 0, -1):
        yield i

for x in countdown(3):   # 3 2 1
    ...
```

- `yield` 让函数**暂停**，把值交给调用方；下次再要，从暂停处继续。
- 函数体里有 `yield` → 它是**生成器函数**，调用它不执行函数体，而是返回一个迭代器。
- `list(countdown(3))` 才把全部值取完。

Go 对照：≈ channel 的生产者 goroutine——产出方和消费方可以交错；区别是生成器是**懒**的，不提前算。

### 3. SSE：一行一块

```text
data: {"choices":[{"delta":{"content":"你"}}]}

data: {"choices":[{"delta":{"content":"好"}}]}

data: [DONE]
```

- 每个事件以 `data: ` 开头，空行分隔。
- 内容是 JSON；`choices[0].delta.content` 是本块文本。
- `[DONE]` 表示结束。
- 不能用 `json.loads(整个响应)`——响应是**多行**的，不是一个大 JSON。

`chat_stream` 里：

```python
for line in response.iter_lines():
    if not line.startswith("data:"):
        continue
    data = line[len("data:"):].strip()
    if data == "[DONE]":
        break
    chunk = json.loads(data)
    ...
    yield content
```

`iter_lines()` 按行产出，边收边解析——这就是「首 token 早于整段结束」的原因。

### 4. `argparse`

```python
parser = argparse.ArgumentParser(description="多轮流式对话")
parser.add_argument("--no-stream", action="store_true", help="关闭流式输出")
parser.add_argument("--max-history", type=int, default=20)
args = parser.parse_args()
```

- `action="store_true"` → 出现即 `True`。
- `type=int` → 自动转换。
- 比手写 `sys.argv` 过滤多出：`--help`、类型错误提示、参数校验。

Go 对照：标准库 `flag` 包最接近；`--long` 形式在 Go 里要自己处理或换库。

### 5. 历史裁剪

```python
def trim(messages: list[dict], max_len: int) -> list[dict]:
    while len(messages) > max_len and len(messages) >= 2:
        messages = messages[2:]
    return messages
```

每次丢弃最旧的 **user/assistant 一对**，保持对话结构完整。真实产品会按 token 数裁剪，这里只做条数上限。

### 本节练习

做完 `python/scripts/exercises/06_stream_and_yield.py` 里的 2 个 TODO：

```bash
cd python && uv run python scripts/exercises/06_stream_and_yield.py
```

看到 `I2 练习通过 ✅` 就算过。

### 你来讲

`chat_stream()` 为什么返回**生成器**而不是像 `chat()` 那样返回一个 `ChatResult`？这对「首 token 更早出现」有什么关系？

### 练习答案（先做再看）

<details>
<summary>点开看参考实现</summary>

```python
import json

def parse_sse(lines: list[str]) -> list[str]:
    out = []
    for line in lines:
        if not line.startswith("data:"):
            continue
        data = line[len("data:"):].strip()
        if data == "[DONE]":
            continue
        chunk = json.loads(data)
        choices = chunk.get("choices") or []
        if not choices:
            continue
        content = (choices[0].get("delta") or {}).get("content")
        if isinstance(content, str) and content:
            out.append(content)
    return out

def countdown(n: int):
    for i in range(n, 0, -1):
        yield i
```

</details>

## I3 手写工具循环：function calling、**kwargs、异常变字符串

配合 [03_tool_agent.py](python/scripts/03_tool_agent.py)、[agent.py](python/src/agentlab/agent.py)、[tools.py](python/src/agentlab/tools.py) 一起读。

### 1. function calling 的回合流程

```
user: "计算 2+3*4"
  ↓ 请求里带 tools: [三个工具的 schema]
assistant: content=null,
           tool_calls=[{id:"call_1", function:{name:"calculator", arguments:'{"expression":"2+3*4"}'}}]
  ↓ 你执行 execute_tool → 把结果作为 tool 消息回填进 messages
{"role":"tool","tool_call_id":"call_1","content":"14"}
  ↓ 再请求（带着完整历史）
assistant: content="[mock] 工具结果是：14"   ← 最终回答，循环结束
```

循环条件很简单：**还有 `tool_calls` 就执行、回填、继续；没有就是最终回答**。模型不知道你的工具怎么实现，它只知道 schema 和回填的字符串。

### 2. tool schema：用 JSON 描述参数

```python
{
    "type": "function",
    "function": {
        "name": "calculator",
        "description": "计算数学表达式，支持 + - * / // % ** 和括号",
        "parameters": {
            "type": "object",
            "properties": {"expression": {"type": "string"}},
            "required": ["expression"],
        },
    },
}
```

- `parameters` 是一段 **JSON Schema**：描述「参数是一个对象，有哪些字段、什么类型、哪些必填」。
- 模型照着 schema 生成 `arguments`——注意 **`arguments` 是字符串**（`'{"expression":"2+3*4"}'`），不是 dict，所以要 `json.loads` 才能用。
- **Go 对照**：schema ≈ 接口契约/校验规则；解析 `arguments` ≈ `json.Unmarshal` 到 struct，只是 Python 直接得到 dict。

### 3. 关键字参数与 `**kwargs`

```python
def build_schema(name: str, description: str, **properties: str) -> dict:
    # properties 收集所有没被 name/description 接住的具名参数
    ...

build_schema("calculator", "算数", expression="string")
# properties == {"expression": "string"}
```

- `**kwargs`：把「多出来的具名参数」收进一个 **dict**。
- 反向操作 `fn(**args)`：把 dict **拆开**成具名参数传进去——`execute_tool` 里就是 `_TOOLS[name](**args)`，`args = {"expression": "2+3*4"}` 变成 `calculator(expression="2+3*4")`。
- 别忘了区分：`def f(a, *, b)` 里的 `*` 表示「后面的参数必须写成关键字传」，`**kwargs` 是「收集任意关键字参数」。
- **Go 对照**：Go 没有 `**kwargs`；最接近的是传一个参数结构体（`opts Options`）或 option funcs（`WithTimeout(5)`）。

### 4. 异常变成字符串：为什么不崩？

```python
def execute_tool(name: str, arguments: str) -> str:
    ...
    try:
        return _TOOLS[name](**args)
    except Exception as exc:
        return f"错误：{exc}"
```

工具失败（除零、文件不存在、路径越权）时**不往外抛**，而是变成 `"错误：..."` 字符串回填给模型。模型看不到 Python traceback，它只能看到 `role=tool` 的消息内容——所以把错误写成它看得懂的文字，它下一轮就能换参数、或向用户解释原因（自纠错）。

如果让异常直接冒出去，整个进程就崩了，模型根本没有第二次机会。

**Go 对照**：≈ handler 里把 `err` 转成 `{"error": "..."}` 返回，而不是 `panic`。`except Exception` 在这里是**故意的边界**：工具是可插拔的第三方代码，边界上兜底。

### 5. JSON 往返

```python
args = json.loads(arguments)          # 字符串 → dict
fn(**args)                            # 执行
json.dumps(obj, ensure_ascii=False)   # dict → 字符串（中文不转 \uXXXX）
```

协议里 `arguments` 是字符串，所以「字符串 ↔ dict」的往返每轮都在发生。

### 6. 装饰器「会用」层

`@classmethod`、`@dataclass`、`@staticmethod` 都是**装饰器**：

```python
@dataclass
class Usage: ...

# 大致等价于
class Usage: ...
Usage = dataclass(Usage)
```

`@名字` 写在 `def`/`class` 上面，就是「把下面的定义交给这个名字的函数加工一下，再用结果替换它」。我们只要求**看得懂 `@xxx` 是标记/加工**，不要求自己写。Go 没有对应语法，接近的是中间件包装或代码生成。

### 7. 给循环加上限

```python
for round_no in range(1, max_rounds + 1):
    ...
raise LLMError(f"工具调用轮数超过上限（{max_rounds}）")
```

模型理论上可能一直要工具；`max_rounds` 是兜底。I2 的 `while True` 靠用户退出，这里靠明确的上限。

### 本节练习

做完 `python/scripts/exercises/07_tools_and_json.py` 里的 3 个 TODO：

```bash
cd python && uv run python scripts/exercises/07_tools_and_json.py
```

看到 `I3 练习通过 ✅` 就算过。

### 你来讲

工具执行报错时，为什么不让程序崩掉，而是把错误变成字符串写回对话？

### 练习答案（先做再看）

<details>
<summary>点开看参考实现</summary>

```python
import json


def build_schema(name: str, description: str, **properties: str) -> dict:
    return {
        "type": "function",
        "function": {
            "name": name,
            "description": description,
            "parameters": {
                "type": "object",
                "properties": {key: {"type": value} for key, value in properties.items()},
                "required": list(properties),
            },
        },
    }


def round_trip(obj):
    return json.loads(json.dumps(obj))


def safe_call(fn, **kwargs) -> str:
    try:
        return f"ok: {fn(**kwargs)}"
    except Exception as exc:
        return f"错误：{exc}"
```

</details>

## 基础补强 S1：async/await 与事件循环（Go goroutine 对照）

I4 的 FastAPI / SSE 会用到 `async`/`await`，先把这个心智模型立起来。配合 `python/scripts/exercises/08_async_basics.py` 看。

### 1. `async def` 与 `await`

```python
async def slow(name: str) -> str:
    await asyncio.sleep(0.2)
    return name

coro = slow("a")      # 只是创建协程对象，函数体一行都没执行
result = await coro   # 这时才真正开始跑
```

- `async def` 定义的函数叫**协程函数**；调用它返回一个 coroutine 对象，**不执行函数体**。忘了 `await` 会看到警告 `coroutine was never awaited`。
- `await` 只能写在 `async def` 里。`await` 一个协程：运行它、等它完成；遇到 `await asyncio.sleep(...)` 这类可等待操作时，**把控制权交回事件循环**。
- Go 对照：`go f()` 一调用就启动 goroutine；Python 的 `async def` 只是造了个「待跑」的协程，`await` 才真正接上调度。

### 2. 事件循环：单线程的调度器

```python
asyncio.run(main())
```

`asyncio.run` 做三件事：创建事件循环 → 跑 `main()` 直到结束 → 关闭循环。

- **单线程、协作式**：同一时刻只有一个协程在跑；协程只在 `await` 处主动暂停，事件循环趁机去跑别的协程。
- 没有 CPU 并行；「并发」来自等 I/O 时切出去做别的事。
- Go 对照：goroutine 由 runtime 调度，可抢占、可分布在多个 OS 线程上真正并行；asyncio 的协程必须自己让出（只能靠 `await`），且全在一个线程里。

### 3. `gather` 与 `create_task`：并发

```python
results = await asyncio.gather(slow("a"), slow("b"), slow("c"))
# 三个同时等；结果顺序 = 传入顺序，和谁先完成无关

task = asyncio.create_task(slow("x"))
await task   # 后台已经在跑，需要结果时再 await
```

- `asyncio.gather(...)`：并发跑多个协程，全部完成后返回结果列表，顺序固定按传入顺序。
- `asyncio.create_task(coro)`：把协程交给事件循环立即开始，返回 `Task`，稍后可以 `await task` 取结果。
- Go 对照：`gather` ≈ `errgroup.Group` + `g.Wait()`（结果顺序要自己按 slice 收）；`create_task` ≈ `go f()` 后再从 channel / WaitGroup 取结果。

### 4. 最经典的坑：`time.sleep` 会卡死整个事件循环

```python
async def bad():
    time.sleep(1)           # 整个线程睡了 1s，所有协程全停

async def good():
    await asyncio.sleep(1)  # 只暂停当前协程，事件循环去跑别的
```

- 事件循环只有一个线程：任何**同步阻塞**调用（`time.sleep`、慢的同步 HTTP、大文件读）都会卡住所有任务，不只是当前协程。
- Go 对照：goroutine 里 `time.Sleep` 只睡自己，别的 goroutine 照跑；Python 里协程不是独立线程，没有这层隔离。要跑阻塞代码：`await asyncio.to_thread(func, ...)`（≈ 丢给线程池执行）。
- FastAPI 提醒：`async def` 端点里调用同步阻塞代码会拖慢整个服务。

### 5. 超时与取消

```python
try:
    result = await asyncio.wait_for(coro, timeout=1)
except TimeoutError:
    ...

task.cancel()
try:
    await task
except asyncio.CancelledError:
    ...
```

- `asyncio.wait_for(coro, timeout=...)`：超时后自动取消内部协程并抛 `TimeoutError`（3.11+ 就是内置 `TimeoutError`）。
- `task.cancel()`：给协程发取消信号，它会在下一个 `await` 处抛 `asyncio.CancelledError`。
- 注意：`CancelledError` 继承自 `BaseException`，**`except Exception` 接不住**——取消不能被普通错误处理吞掉。
- Go 对照：超时 ≈ `context.WithTimeout` + `select ctx.Done()`；取消 ≈ ctx cancel。I4 里「客户端断开 → 停止生成」就靠这套。

### 本节练习

做完 `python/scripts/exercises/08_async_basics.py` 里的 3 个 TODO：

```bash
cd python && uv run python scripts/exercises/08_async_basics.py
```

看到 `S1 练习通过 ✅` 就算过。

### 你来讲

`asyncio.gather` 里三个 `asyncio.sleep(0.2)` 为什么总共约 0.2s 而不是 0.6s？如果把里面的 `await asyncio.sleep` 换成 `time.sleep` 会怎样？

### 练习答案（先做再看）

<details>
<summary>点开看参考实现</summary>

```python
async def gather_values() -> list[str]:
    return await asyncio.gather(
        slow("a", 0.2, "A"),
        slow("b", 0.2, "B"),
        slow("c", 0.2, "C"),
    )

async def wait_with_timeout(coro, seconds: float) -> str:
    try:
        return await asyncio.wait_for(coro, timeout=seconds)
    except TimeoutError:
        return "超时"

async def stop_early() -> str:
    task = asyncio.create_task(slow("x", 10, "X"))
    await asyncio.sleep(0.01)
    task.cancel()
    try:
        await task
    except asyncio.CancelledError:
        return "已取消"
    return "没取消掉"
```

</details>

## 基础补强 S2：闭包、延迟绑定与可变默认参数

配合 `python/scripts/exercises/09_closures_defaults.py` 看。这两个是 Python 最经典的两个坑，I4 以后写回调、工具注册、缓存时都会碰到。

### 1. 闭包：函数能「记住」外层变量

```python
def make_adder(n: int):
    def add(x: int) -> int:
        return n + x
    return add

add2 = make_adder(2)
add2(3)      # 5 —— n 被 add 记住了
```

- 函数里再定义函数、内层函数引用了外层变量，这个内层函数带上变量就叫**闭包**（closure）。
- 外层函数返回后，`n` 不会消失——它被内层函数引用着，活在闭包里。
- 函数在 Python 里是一等公民：能赋值、传参、返回、放进列表/字典（`_TOOLS` 注册表就是）。

Go 对照：Go 也有闭包，`func(x int) int` 同理；Python 的 `lambda x: n + x` 是匿名函数的简写（只能写一个表达式）。

### 2. 延迟绑定：闭包抓的是「变量」，不是定义时的「值」

```python
funcs = [lambda: i for i in range(3)]
[f() for f in funcs]     # [2, 2, 2]，不是 [0, 1, 2]！
```

- 闭包捕获的是变量名指向的**绑定（单元格）**，调用时才去查当前值；循环结束后 `i` 的最终值是 `2`，所以三个 lambda 全返回 2。
- 修复办法一：用默认参数「当场拍快照」（默认值在定义时求值）：

```python
funcs = [lambda i=i: i for i in range(3)]   # [0, 1, 2]
```

- 修复办法二：用工厂函数每次调用造一个新作用域：

```python
def make(i):
    return lambda: i
funcs = [make(i) for i in range(3)]
```

- Go 对照：Go 闭包同样按引用捕获循环变量（Go 1.22 起 `for range` 改为每次迭代新变量，这个坑基本消失了）；Python 的 `for` 始终复用同一个变量，坑一直都在，只能用默认参数/工厂函数绕开。

### 3. 可变默认参数：默认值只在定义时求值一次

```python
def append_item(x: int, bucket: list = []) -> list:
    bucket.append(x)
    return bucket

append_item(1)   # [1]
append_item(2)   # [1, 2]  ← 坑：上一次的结果还在
```

- 函数定义时 `[]` **只求值一次**，存进函数的 `__defaults__`；之后每次不传 `bucket` 都用同一个列表对象。
- 任何可变对象（list/dict/set）都不能直接当默认值。
- 正确写法：默认 `None`，函数体里再创建：

```python
def append_item(x: int, bucket: list | None = None) -> list:
    if bucket is None:
        bucket = []
    bucket.append(x)
    return bucket
```

- `@dataclass` 里的列表字段同理，用 `field(default_factory=list)`（每个实例调用一次工厂）。
- Go 对照：Go 没有默认参数，一般用 `nil` slice 或 option 结构体；Python 因为默认参数在定义时求值，才会出现这个经典坑。

### 本节练习

做完 `python/scripts/exercises/09_closures_defaults.py` 里的 3 个 TODO：

```bash
cd python && uv run python scripts/exercises/09_closures_defaults.py
```

看到 `S2 练习通过 ✅` 就算过。

### 你来讲

`funcs = [lambda: i for i in range(3)]` 为什么三个函数都返回 2？`lambda i=i: i` 为什么能修好？`bucket=[]` 和 `bucket=None` 两种写法的内存行为有什么不同？

### 练习答案（先做再看）

<details>
<summary>点开看参考实现</summary>

```python
def make_adder(n: int):
    def add(x: int) -> int:
        return n + x
    return add

def make_callbacks() -> list:
    return [lambda i=i: i for i in range(3)]

def append_item(x: int, bucket: list | None = None) -> list:
    if bucket is None:
        bucket = []
    bucket.append(x)
    return bucket
```

</details>

## 基础补强 S3：类型注解进阶（`| None`、`TypedDict`、`Protocol`、泛型）

配合 `python/scripts/exercises/10_typing_basics.py` 看。前提先记住：**类型注解运行时只是标签，不拦任何东西**。`x: int = "hi"` 能正常运行；真正检查要靠静态工具（mypy / pyright / 编辑器），运行时校验那是 pydantic 的活。

### 1. `X | Y` 与 `str | None`（Optional）

```python
def greet(name: str | None = None) -> str:
    if name is None:
        return "你好，匿名"
    return f"你好，{name}"
```

- `str | None` 表示「字符串或 None」，老写法 `Optional[str]`；`int | str` 老写法 `Union[int, str]`。3.10+ 推荐 `|`。
- 类型检查器会看 `if name is None:` 之后的代码里 `name` 一定是 `str`（收窄/narrowing）。
- 和 Go 对照：类似 Go 里 `*string` 或 `sql.NullString` 表达「可能有值」，但 Python 注解不会强制；仅提示。

### 2. TypedDict：给 dict 定一个形状

```python
from typing import NotRequired, TypedDict

class Message(TypedDict):
    role: str
    content: str
    tool_calls: NotRequired[list[dict]]

msg: Message = {"role": "user", "content": "hi"}   # tool_calls 可省
```

- `TypedDict` 描述的 dict **运行时还是普通 dict**，没有任何校验、缺 key 不会报错；它只服务于静态检查器和 IDE 提示。
- `NotRequired[...]` 表示该 key 可缺省；`total=False` 表示整类默认都可缺省。
- Go 对照：≈ `struct` + json tag，但 Go 的字段/反序列化有真实类型约束；Python 里要运行时校验得用 pydantic（`class Message(BaseModel)`）——那是「带校验的结构体」。
- 你的 `messages`、请求 payload 的形状都可以用 TypedDict 写出来给类型检查器看。

### 3. Protocol：结构化接口（≈ Go interface）

```python
from typing import Protocol

class Greeter(Protocol):
    def greet(self, name: str) -> str: ...

def run(g: Greeter) -> str:
    return g.greet("world")

class Dog:
    def greet(self, name: str) -> str:
        return f"汪 {name}"

run(Dog())   # OK：Dog 没有继承 Greeter，也没声明实现
```

- 按「行为」匹配：只要对象有签名一致的方法就满足，这叫结构化类型（duck typing 的静态版）。
- Go 对照：几乎就是 Go 的 interface 隐式实现；区别是 Protocol 只在静态检查时生效，运行时不会强制（加 `@runtime_checkable` 后 `isinstance` 也只查方法名存在）。
- Protocol 里也可以写属性、`async def` 方法。

### 4. `Callable` 与泛型

```python
from collections.abc import Callable

_TOOLS: dict[str, Callable[..., str]] = {"calculator": calculator}

def first[T](items: list[T]) -> T:   # Python 3.12 语法
    return items[0]
```

- `Callable[[int, str], bool]` 表示「接收 int、str 返回 bool 的函数」；`Callable[..., str]` 参数任意、返回 str。`tools.py` 的 `_TOOLS` 注册表标的就是这个。
- `def first[T](...)` 是泛型函数（PEP 695），≈ Go 1.18 的 `func First[T any](items []T) T`；老写法要先 `T = TypeVar("T")`。业务代码里自己写泛型不多，看得懂就行。

### 本节练习

做完 `python/scripts/exercises/10_typing_basics.py` 里的 3 个 TODO：

```bash
cd python && uv run python scripts/exercises/10_typing_basics.py
```

看到 `S3 练习通过 ✅` 就算过。

### 你来讲

`TypedDict` 和 `pydantic.BaseModel` 有什么区别？`Protocol` 和「继承一个抽象基类」有什么区别（对应 Go 里的什么）？

### 练习答案（先做再看）

<details>
<summary>点开看参考实现</summary>

```python
class Message(TypedDict):
    role: str
    content: str
    tool_calls: NotRequired[list[dict]]


def make_user_message(text: str) -> Message:
    return {"role": "user", "content": text}


class Greeter(Protocol):
    def greet(self, name: str) -> str: ...


class Dog:
    def greet(self, name: str) -> str:
        return f"汪 {name}"


def greet_all(greeter: Greeter, names: list[str]) -> list[str]:
    return [greeter.greet(name) for name in names]


def display_name(name: str | None) -> str:
    if name is None:
        return "匿名"
    return name


def first[T](items: list[T]) -> T:
    return items[0]
```

</details>

## 基础补强 S4：上下文管理器（`with` 背后的机制）

配合 `python/scripts/exercises/11_context_managers.py` 看。你在 I1/I2 已经用过 `with httpx.Client(...) as client:`，这一节把它背后的协议拆开。

### 1. `with` 到底做了什么

```python
with cm as value:
    body
```

等价于：

```python
value = cm.__enter__()
try:
    body
finally:
    cm.__exit__(exc_type, exc_value, traceback)
```

- `__enter__`：进入代码块前调用，返回值给 `as` 接收。
- `__exit__`：离开代码块时**一定**调用——正常退出、`return`、抛异常都会走。
- `__exit__` 三个参数是异常信息（`exc_type, exc_value, traceback`）；没有异常时三个都是 `None`。
- **`__exit__` 返回 `True`** → 异常被「吞掉」，不再往外抛；返回 `False`/`None` → 异常继续往外冒。
- 所以 `with` = 自动化的 `try/finally` 资源收尾，比手写 `finally` 不容易忘。

Go 对照：≈ `defer`，但 Go 的 `defer` 在**函数结束**时执行，`with` 在**代码块结束**时执行；异常 + `__exit__` 返回 True 抑制异常，≈ Go 里 `recover()` 的一种用法（但 Python 是正常控制流）。

### 2. 手写一个类级上下文管理器

```python
class Trace:
    def __init__(self, events: list[str], name: str):
        self.events = events
        self.name = name

    def __enter__(self):
        self.events.append(f"enter:{self.name}")
        return self                      # 给 as 接收

    def __exit__(self, exc_type, exc, tb):
        self.events.append(f"exit:{self.name}")
        return False                     # 不吞异常
```

`with Trace(events, "a") as t:` 时，`t` 就是 `__enter__` 返回的 `self`；退出时不管有没有异常都会记下 `exit:a`。

### 3. `@contextmanager`：用生成器写上下文管理器

```python
from contextlib import contextmanager

@contextmanager
def span(events: list[str], name: str):
    events.append(f"enter:{name}")
    try:
        yield name              # yield 的值交给 as 接收
    finally:
        events.append(f"exit:{name}")
```

- `yield` **之前的代码** = `__enter__`
- `yield` **之后的代码**（放 `finally` 里）= `__exit__`，无论正常还是异常都执行
- `yield` 的值就是 `as` 拿到的值
- 想吞异常：`try: yield ... except SomeError: pass`，不重新抛就相当于 `__exit__` 返回 True
- 只能 `yield` 一次（多 yield 会报错 `generator didn't stop`）

Go 对照：这就是把「`defer` 式的收尾逻辑」写在同一个函数里，进了 `with` 就跑 `yield` 前面的、退出 `with` 就跑 `finally` 里的。

### 4. `contextlib` 常用小工具

```python
from contextlib import suppress, nullcontext

with suppress(FileNotFoundError):      # 指定异常被忽略
    os.remove("不存在.txt")

with nullcontext():                    # 什么都不做的上下文管理器（可选时占位）
    ...
```

### 5. 组合与嵌套

```python
with Trace(events, "outer"), Trace(events, "inner") as inner:
    ...
# 退出顺序与进入相反：inner 先 exit，然后 outer
```

多个 `with` 用逗号连写，等价于嵌套的 `with`；退出顺序是从内到外（和 Go 多个 `defer` 后进先出一样）。

### 本节练习

做完 `python/scripts/exercises/11_context_managers.py` 里的 3 个 TODO：

```bash
cd python && uv run python scripts/exercises/11_context_managers.py
```

看到 `S4 练习通过 ✅` 就算过。

### 你来讲

`with` 块里发生异常时，`__exit__` 会收到什么参数？如果 `__exit__` 返回 `True` 会发生什么？`@contextmanager` 里的 `yield` 前后代码分别对应什么？

### 练习答案（先做再看）

<details>
<summary>点开看参考实现</summary>

```python
class Trace:
    def __init__(self, events: list[str], name: str):
        self.events = events
        self.name = name

    def __enter__(self):
        self.events.append(f"enter:{self.name}")
        return self

    def __exit__(self, exc_type, exc, tb):
        self.events.append(f"exit:{self.name}")
        return False


@contextmanager
def span(events: list[str], name: str):
    events.append(f"enter:{name}")
    try:
        yield name
    finally:
        events.append(f"exit:{name}")


class IgnoreErrors:
    def __init__(self, exc_type: type[Exception]):
        self.exc_type = exc_type

    def __enter__(self):
        return self

    def __exit__(self, exc_type, exc, tb):
        return exc_type is not None and issubclass(exc_type, self.exc_type)
```

</details>


## I4 讲义：FastAPI 服务 + SSE 流式 + 取消传播

I4 把 I3 的同步工具循环改造成「流式服务」：

1. **`llm.chat_stream_async`**（`python/src/agentlab/llm.py`）
   - 和同步 `chat_stream` 的差别：用 `httpx.AsyncClient` 和 `async with client.stream(...)`；函数用 `async def` + `yield`，调用方用 `async for` 消费。
   - 流式工具调用不是一次给全的：`delta.tool_calls` 每个分片只带 `index` 和 `arguments` 的一段字符串，所以要按 `index` 维护 slot，把 `name` / `arguments` 累加，流结束再组装成完整 `tool_calls`。
   - Go 对照：`async for` 消费异步生成器 ≈ `for v := range ch`；`async with` 退出时自动 `aclose()` ≈ `defer resp.Body.Close()`。
2. **`agent.run_agent_stream`**（`python/src/agentlab/agent.py`）
   - 把每轮模型调用产出的 `StreamDelta` 直接转成 `("delta", {...})` 事件；收到工具调用就执行并产出 `("tool_call", {...})`；没有工具调用则产出 `("done", {...})` 结束。
   - 业务层不认识 SSE 字符串格式，只产出 `(事件名, dict)`，由 `server.py` 统一编码成 SSE。
3. **`agentlab/server.py`**
   - FastAPI 路由 `POST /v1/chat` 返回 `StreamingResponse`，异步生成器每 `yield` 一段 `event: ...\ndata: ...\n\n`，uvicorn 就flush 给客户端。
   - 客户端断开时 Starlette 取消生成器任务，生成器里抛出 `asyncio.CancelledError`（继承自 `BaseException`，不是 `Exception`，所以 `except Exception` 抓不到）；`except asyncio.CancelledError` 里记日志后必须 `raise`，同时 `async with` 会关闭上游 httpx 流，模型请求随之停止。
   - Go 对照：Go 里断开靠 `r.Context().Done()`/`ctx.Err()`；Python 里靠异常 `CancelledError`。一个用「检查状态」，一个用「抛出异常」，效果都是协作式取消。

### 你来讲

1. 为什么流式工具调用要按 `index` 累积，不能每个 `delta` 直接 `json.loads(arguments)`？
2. 客户端断开后，Python 服务是怎么「停止生成」的？是哪一行代码让上游模型请求也被关掉？
3. Go 网关里 `r.Context()` 和 `context.WithTimeout` 是什么关系？为什么客户端断开时上游请求会自动取消？
