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
