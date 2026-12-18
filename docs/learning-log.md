# 学习日志

每轮结束时写 3 行，不写长篇。目的是让"Python 新点"和"Go 对照"沉淀下来，下次会话先看这里。

模板：

```
## Ix 名称（日期）

- 新 Python 点：
- 踩坑 / 失败模式：
- Go 对照：
```

---

## I1 单轮对话 CLI（2026-12-12）

- 新 Python 点：模块与 import、`__name__ == "__main__"` 守卫、pathlib.Path（`__file__`/`parents[N]`/`/` 运算符）、pydantic 构造时校验、`@classmethod` 备用构造器、自定义异常与 `raise ... from exc` 异常链、`@dataclass` 自动生成 `__init__/__eq__/__repr__`、`*` 关键字专用参数、`with` 上下文管理器、`sys.argv` 与返回码 0/1/2、列表推导、f-string 格式化（`.2f`）。
- 踩坑 / 失败模式：函数忘写 `return` 会静默返回 `None`，错误延迟到使用处才爆（AttributeError）；`...` 不是「待填占位」，函数体只有它时返回 `None`；`Path` 是类、`base` 才是实例；字段声明用 `:`、调用传参用 `=`；布尔值必须大写 `True/False`；mock 没启动 → `Connection refused`；缩进决定代码是否执行——`start` 定义在 `if verbose:` 里，非 verbose 时 `NameError`。
- Go 对照：`uv` ≈ `go mod`、`with` ≈ `defer`、异常自动上冒 vs `if err != nil` 层层检查、`@dataclass` ≈ struct + 生成方法、`MockTransport` ≈ `httptest.Server`、`*args` ≈ `...T`、Python 三元表达式 `A if c else B`（Go 没有）、`"x" in list` ≈ `slices.Contains`。

## I2 多轮 + 流式 REPL（2026-12-12）

- 新 Python 点：生成器与 `yield`（暂停/恢复、迭代器、`list()` 消费）、SSE 行格式（`data:` 前缀、空行分隔、`[DONE]` 终止）、`while True` + `input()`、`EOFError`/`KeyboardInterrupt` 干净退出、`argparse`（`action="store_true"`/`type=int`/`default`）、字符串切片 `line[len("data:"):].strip()`、`json.loads`/`json.dumps`、`.get()` 链防御取值、`print(end="", flush=True)` 打字机输出、ruff（format + lint，≈ gofmt + go vet）。
- 踩坑 / 失败模式：`parse_sse` 里写了 `yield` 后函数变成生成器，不再返回列表 → `assert 生成器 == 列表` 永远失败；`return` 缩进留在 `for` 循环体内 → 第一轮就返回、只拿到一项；`def f(): ...` 仍是返回 `None` 的占位；`from json import JSONDecodeError` 只导入一个名字，`json.loads` 不可用；字符串不能按字段下标取（`string indices must be integers`）——必须先 `json.loads` 成 dict；工具不会提示「`return` 写在循环里」这种逻辑错误，只能靠测试/断言抓。
- Go 对照：`yield` ≈ channel 生产者 goroutine（但生成器单线程、懒）、`range(n, 0, -1)` ≈ `for i := n; i > 0; i--`、`EOFError`/`KeyboardInterrupt` ≈ `scanner.Scan()` 返回 false + `signal.Notify`、dict 缺键抛 `KeyError` vs Go map 返回零值（所以 Python 用 `.get()`）、`json.loads` ≈ `json.Unmarshal`（直接得 dict，不用预定义 struct）、字符串切片 `line[5:]` 两边都返回字符串、`argparse` ≈ `flag` 包。

## I3 手写工具循环（2026-12-15）

- 新 Python 点：`**kwargs` 把多出来的具名参数收成 dict、`fn(**args)` 拆包调用、JSON Schema 描述工具参数、`json.loads` / `json.dumps(..., ensure_ascii=False)` 往返、`ast.parse(..., mode="eval")` + 白名单递归求值（安全替代 `eval`）、`Path.resolve()` + `is_relative_to` 防路径越界、装饰器 `@xxx` 会用层（`@classmethod`/`@dataclass` 都是）、工具边界 `except Exception` 变错误字符串、`range(1, max_rounds + 1)` 兜底上限。
- 踩坑 / 失败模式：模型只回 `tool_calls` 时 `content` 是 `None`，旧 `chat()` 直接抛 LLMError——必须允许「无文本、有工具调用」；`arguments` 是 JSON 字符串不是 dict，`**args` 前要先 `json.loads`；工具异常若任意外抛会打断整个循环、模型看不到错误，必须在工具边界 catch 成 `"错误：..."` 回填；`read_file` 直接拼路径会被 `../` 或绝对路径逃逸，`resolve()` 后必须校验 `is_relative_to`；`eval` 能执行任意代码，改用 `ast` 白名单。
- Go 对照：`**kwargs` ≈ 参数结构体 / option funcs、`execute_tool` 的 catch-all ≈ handler 里把 `err` 转成 JSON 错误字段而不是 panic、工具注册表 `dict[str, Callable]` ≈ `map[string]func`、`is_relative_to` 校验 ≈ `filepath.Rel` 检查 `..`、装饰器 ≈ 中间件包装 / 代码生成（Go 无语法对应）。

## I4 打成服务 + Go 外壳（2026-12-16）

- 新 Python 点：FastAPI 路由与 pydantic 请求校验（`RequestValidationError` 转 400）、`StreamingResponse` + 异步生成器推送 SSE、`httpx.AsyncClient` 异步流式、跨 chunk 按 `index` 拼接 `delta.tool_calls`、`asyncio.CancelledError` 触发 `async with` 关闭上游连接。
- 踩坑 / 失败模式：mock 的 `[DONE]` 被 `json.dumps` 写成 `data: "[DONE]"`，客户端把它解析成 str 后调用 `.get()` 报 `'str' object has no attribute 'get'`——SSE 终止标记必须是裸 `[DONE]`；FastAPI 校验失败默认 422，要按契约返回 400 需注册 `RequestValidationError` 处理器；流式工具调用参数是分片字符串，必须按 `index` 拼接而不是把每个 delta 当完整调用。
- Go 对照：`context.WithTimeout(r.Context(), timeout)` 把客户端断开与超时统一成 ctx 取消，和 Python 的 `CancelledError` 双向传播是一回事；`bufio.Reader.ReadBytes('\n')` + `http.Flusher` 逐行透传 SSE ≈ Python `StreamingResponse` 逐次 yield；Go 不设 `http.Client.Timeout` 而用请求 ctx，否则会把长流拦腰截断。
