# Python 工程规范

本文件把 Python Agent 侧的分层、异步、错误、配置、类型与工具约定固化下来；与 [naming-conventions.md](naming-conventions.md)、[architecture.md](../architecture.md) §7 配合使用。目录与命名以 `architecture.md` §7.2 和 `naming-conventions.md` 为准。

## 1. 分层与依赖

- 目标分层：`api/`（协议）→ `services/`（用例）→ `domain/`（纯领域）← `infrastructure/`（适配器）；`eval/` 放评测。
- **Domain**：纯实体/值对象/状态机/规则/错误/端口 `Protocol`；不 import FastAPI、httpx、pydantic 请求模型或基础设施；不做 IO、不读环境变量。
- **Services**：编排用例、超时/取消/预算/重试策略、调用端口接口；依赖注入构造器，不直接创建客户端/连接/读全局配置。
- **API**：`api/routers/<resource>_router.py` 只做 DTO 校验、从请求上下文取 `req_id/session_id/deadline/principal`、调用一个 service、映射响应/异常；不放业务分支、不写 SQL、不直调模型 SDK。
- **Infrastructure**：LLM/embedding 客户端、工具服务客户端、RAG 客户端、配置加载、日志与脱敏、存储适配器；实现 domain 端口，翻译 SDK/httpx/校验错误为 `AppError`。
- **Composition root**：`api/app.py` 的 `create_app()` 显式构造注入；禁止模块导入时读环境变量、连服务、启动后台任务；禁止包级可变单例/隐式 service locator。
- 依赖方向：`api → services → domain ← infrastructure`；用 `import-linter` 等架构测试强制（接入 `make check`），禁止 domain 依赖上层或 infrastructure 依赖 api。
- 跨服务访问走契约（HTTP/内部令牌/deadline），Python 不直连 Go 拥有的数据库；单写者原则见 `architecture.md` §7.1。

## 2. 异步与并发

- 全部 I/O 使用 `async`/`await`；`httpx.AsyncClient` 复用连接池，客户端实例由 composition root 创建并在关闭时 `aclose()`，不在每个请求里新建。
- 每次外部调用都必须有超时（`httpx.Timeout` 或 `asyncio.timeout`）并受剩余 `deadline` 约束；取消时 `asyncio.CancelledError` 必须原样重抛（`except Exception` 不会捕获它，但不要用裸 `except` 吞掉）。
- 禁止在事件循环里做阻塞调用（同步文件 IO、阻塞 HTTP、`time.sleep`）；必须时用 `asyncio.to_thread` 并有超时。
- 并发编排用 `asyncio.gather`/`TaskGroup` + `asyncio.Semaphore` 限制并发度；结果按输入顺序回填，明确部分失败策略（隔离 vs fail-fast）并写测试。
- 后台任务必须持有引用、处理异常、在优雅关闭时取消并等待；禁止 fire-and-forget 无追踪任务。
- 流式响应（SSE）逐事件 flush；客户端断开传播取消上游；终态唯一，流开始后不重试。

## 3. 错误处理

- `domain/errors.py` 定义 `AppError` 层级（Validation/Auth/Forbidden/NotFound/Conflict/RateLimited/BudgetExceeded/Tool/UpstreamTimeout/UpstreamUnavailable/Cancelled/Internal），错误码与 `docs/contracts.md`/`contracts/error-codes.json` 一致。
- adapter 边界翻译 `httpx`/SDK/校验/超时错误为对应 `AppError`；service 补充上下文不丢类别；`api/exception_handlers.py` 集中映射 HTTP 与 SSE `error`。
- 禁止裸 `except:` 或吞掉异常后返回成功；未知异常由中央处理器输出统一 500，细节只进内部日志。
- 对外错误体字段固定（`code/message/request_id/retryable/details?`），不泄露堆栈、密钥、内部 URL、完整 prompt；`details` 不含内部实现细节。
- 超时/取消必须保留语义，不映射成 Internal；流开始后的错误走 SSE 错误事件而不是再改 HTTP 状态码。

## 4. 配置与密钥

- 配置在 composition root 一次性加载为强类型对象（pydantic/dataclass）并校验；校验失败 fail-fast，错误一次性报告全部非法项。
- 环境变量命名遵循 `naming-conventions.md` §6 与 `architecture.md` 环境矩阵；不新增未登记的变量；默认值只用于 dev，prod 必填缺失直接拒绝。
- `APP_ENV=prod` 安全闸门：禁止 mock LLM/embedding、禁止 debug、拒绝弱/缺失密钥、JSON 日志；在配置测试中覆盖拒绝路径。
- 密钥/PII 不写入代码、日志、错误体、测试 fixture 或提交的配置文件；测试用合成标记值并扫描日志/响应确认不泄漏。
- 配置对象作为依赖注入，不在模块顶层实例化；测试能替换配置与 logger，不依赖进程环境。

## 5. 类型与代码风格

- Python 3.12；公共函数/方法/端口写类型注解；端口用 `typing.Protocol`，类名 PascalCase，常量 UPPER_SNAKE_CASE。
- DTO（pydantic）与 domain 模型分离，有显式转换；不把请求 schema 直接传给 domain/service。
- 使用 `ruff`（format + lint）统一格式与静态检查；不手工绕过规则；确需忽略（`# noqa`）必须写明原因并局部限定。
- 导出模块/类/函数写英文 docstring（简洁说明职责与边界）；代码注释、TODO/FIXME 与 commit message 全部英文；注释解释为什么，不逐行复述。
- 日志字段与 Go 完全一致（snake_case：`req_id/session_id/error_code/duration_ms` 等），事件名 `snake_case`；request-scoped logger 通过请求上下文传递；不把高基数 ID、邮箱、token、消息体放进指标标签。
- 测试写法、覆盖率与门禁见 [testing-standards.md](testing-standards.md)。
