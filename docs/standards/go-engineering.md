# Go 工程规范

本文件把 Go 服务的启动、生命周期、中间件、响应、配置、SQL、日志与 lint 约定固化下来；与 [naming-conventions.md](naming-conventions.md)、[architecture.md](../architecture.md) §7 配合使用。目录与命名以 `architecture.md` §7.2 和 `naming-conventions.md` 为准。

## 1. 启动与生命周期

- `cmd/<service>/main.go` 只负责两件事：接信号、决定退出码。用 `run() int` + `os.Exit(run())`，避免 `os.Exit` 跳过 `signal.NotifyContext` 的 `defer stop()`。
- 启动顺序：配置加载与校验 → 日志初始化 → 连库/检查/依赖装配（composition root）→ 监听 → 优雅关闭；所有错误向上返回由 `main` 决定退出码。
- 装配与生命周期在 `internal/<service>`（或等价 composition root），禁止包级可变单例、隐式 service locator、import 时读环境变量或连 DB。
- 优雅关闭顺序写进注释并由 `defer` LIFO 保证，典型顺序：
  1. 停止 ticker/后台任务信号；
  2. `WaitGroup.Wait()` 等后台 goroutine 真正退出（先停信号再 Wait，顺序不能反）；
  3. 排空内存缓冲/批量落库（用独立超时 ctx，数据库卡住时进程不能退不出去）；
  4. 停止附加 server（metrics 等）；
  5. 排空日志队列；
  6. 关闭连接池/缓存/限流器。
- `http.Server` 必须设置四个超时：`ReadHeaderTimeout`、`ReadTimeout`、`WriteTimeout`、`IdleTimeout`；SSE/长连接路由的路由级 deadline 与服务器超时预算在配置校验里断言。
- `Shutdown` 必须新建 `context.WithTimeout(context.Background(), timeout)`：信号 ctx 已取消，拿它做超时会立即超时。
- 后台任务、worker、SSE 订阅 hub 都要有停止信号 + `WaitGroup` + 生命周期测试（正常退出、取消、进程关闭时无 goroutine 泄漏，`goleak` 检查）。

## 2. 中间件

顺序固定（见 `architecture.md` §7.4）：recover → request-id → logging → rate-limit → timeout → body-limit → auth → handler。

- **框架装配（Gin）**：使用 `gin.New()` 显式装配，禁止 `gin.Default()`、`gin.Logger()`、`gin.Recovery()`；进程级 Gin 设置由 `internal/platform/httpx.Configure()` 经 `sync.Once` 统一完成：release 模式（不依赖 `GIN_MODE` 环境变量）、`EnableDecoderDisallowUnknownFields = true`，并在 `NewEngine()` 设置 `RedirectTrailingSlash = false`、`RedirectFixedPath = false`、`HandleMethodNotAllowed = true`；composition root 通过 `gateway.NewServer` 触发，禁止在别处调用 `gin.SetMode` 或直接改写 Gin 绑定开关。中间件只在 `server.go` 的单一 `router.Use(Recovery(...), RequestID, AccessLog(...), ReadinessGate(...), ...)` 处按固定顺序注册，不在路由组里重复定义全局顺序。统一错误体仍由 `apperror.WriteHTTP(c.Writer, ...)` 写出（`apperror` 不依赖 Gin）；404/405 通过 `NoRoute`/`NoMethod` 返回统一错误体，405 必须带 `Allow` 头。
- **请求绑定**：JSON 解码统一走 `c.ShouldBindJSON`（或 `internal/platform/httpx` 的 `BindJSON[T]` 包装），必须启用未知字段拒绝；绑定/validator 错误统一映射为 `INVALID_REQUEST`，响应只暴露字段名等安全信息，不泄露内部错误类型或字段值。
- **上下文复用**：`*gin.Context` 在请求结束后会被复用，禁止异步 goroutine/回调持有；需要跨层传递的值放 `c.Request.Context()`，异步任务先拷贝所需局部变量。

- **RequestID**：从 `X-Request-Id` 读取并校验（`^[A-Za-z0-9._-]{1,64}$`）；未带或非法时生成 8 字节随机数 hex（16 字符）；写入请求 ctx 与响应头；下游日志、SSE、错误体复用同一个 id。
- **Logging**：把带 `request_id` 的 request-scoped logger 放进请求 ctx，handler 从 ctx 取同一个 logger；记录 method/path/status/latency/req_id/error_code 等固定字段；5xx 与 panic 恢复后的请求同步落日志，其它访问日志可异步队列（队列满丢日志并计数，不阻塞请求）。
- **RateLimit**：优先 `x/time/rate`；限流/冷却返回 429 必须带 `Retry-After`。
- **Timeout/Deadline**：按路由组设置请求 deadline，超时且尚未写响应时返回统一 504；超时后取消下游上下文并传导到 SQL/上游客户端。
- **BodyLimit**：用 `http.MaxBytesReader` 替换 `Request.Body`，不提前读取；超限错误在真正读取时由 handler 转为契约规定的错误码。
- **Auth/principal**：认证失败与鉴权查询失败分开映射（如 DB 不可用返回 503 而不是 401，避免客户端误清有效 token）；内部令牌/principal 头只由网关写入。
- **Recovery**：捕获 panic，记录堆栈只进内部日志；若响应尚未写出返回统一 500 JSON，已写出则不再写第二份；设置标记供 Logging 把状态记为 500；必须 abort 后续 handler。
- 注意上下文复用：异步日志/回调/goroutine 中不要继续引用请求框架的上下文对象，先把需要的值读成局部变量。

## 3. 统一响应与错误

- 统一响应体只有一个包内写入口；写入前检查响应是否已经写出，避免二次写导致 body 拼接。
- handler 不直接构造响应信封或错误体，调用 `response`/`apperror` 包的构造器；错误码、HTTP 状态、retryable、默认 message 以 `docs/contracts.md` 与 `contracts/error-codes.json` 为唯一来源。
- 错误在边界翻译：repository 把驱动错误（无记录、约束冲突）翻译为领域错误；client 翻译上游超时/连接失败/5xx；service 补充上下文不丢类别；handler/中央中间件统一输出。`context.Canceled`/`context.DeadlineExceeded` 保留映射，不误报内部错误。
- 对外 `message` 脱敏；堆栈/SQL/连接串/完整 prompt 只进内部日志；错误响应带 `request_id`。
- 限流/冷却返回 429 时必须带 `Retry-After`（秒，向上取整，最小 1）；响应头与 body 契约一致。

## 4. 配置

- 配置在 composition root 一次性加载为强类型对象并校验，通过显式构造注入；校验失败 fail-fast，进程不启动。使用 Viper 时仅用局部实例 `viper.New()` + 对每个配置键显式 `BindEnv`，`Unmarshal` 到强类型结构后逐项校验；禁止全局 viper 单例。
- 优先级固定：默认值 < 非密钥可选文件 < 本地开发 `.env` < 进程环境；生产密钥只从环境变量读取；不写进提交的 yaml/示例默认值。`.env.example` 与环境变量表列出键名、默认值、是否必填、是否密钥（权威表在 `docs/environment.md`，I5 落地）。
- 一次报告全部非法项：用 `errors.Join`/错误聚合，避免「修一个、重启、报下一个」。
- 超时预算写成不变量并在配置校验中断言（如路由超时 ≤ WriteTimeout，ShutdownTimeout ≥ WriteTimeout），共享常量避免两边数字漂移。
- `APP_ENV=prod` 的拒绝规则（禁 mock、缺配置、弱密钥、debug 关闭）在启动校验测试中覆盖。
- 测试能注入配置与 logger，不依赖进程环境；不设默认配置导致静默跑错环境。

## 5. Repository 与 SQL

- 数据层基线见 [database.md](../database.md) §1/§6：每服务独立 PostgreSQL 17 数据库与迁移目录，禁止跨服务 SQL；常规 CRUD 用 GORM v2，向量/复杂 SQL/锁/批量操作用 pgx v5 原生参数化 SQL；禁用 GORM AutoMigrate 与隐式自动关联写入。
- SQL 只出现在 repository/infrastructure，service 不持有 DB 连接；禁止在 handler 写 SQL、禁止跨 service 直接读对方数据库（单写者原则）。运行时数据库角色无 DDL 权限。
- 所有方法接收 `ctx` 并透传到查询/事务；请求取消或超时能传导到 SQL；连接池设置 `statement_timeout`/`lock_timeout`/`idle_in_transaction_session_timeout`。
- 参数化 SQL，禁止字符串拼接；按需显式列投影，不 `SELECT *`，不把密码哈希/密钥等无关列读进内存。
- 驱动错误显式翻译为领域错误：唯一冲突 `23505` → CONFLICT；序列化失败 `40001`/死锁 `40P01` 回滚后有界重试；外键冲突映射为校验/冲突；「更新影响行数」区分 404/403/409，不把 DB 故障误判为业务错误。
- 行 ↔ domain 显式 mapper；事务边界在用例/service，repository 提供 `WithTx`/事务句柄；多行更新顺序一致，避免死锁。
- 迁移使用 `golang-migrate` 版本化 SQL + embed，由所属服务执行，合并后不可修改；启动校验 schema 版本与必需扩展（`vector`、`pg_textsearch`、中文 `text_config`）；测试使用正式迁移与 testcontainers PostgreSQL 17/`TEST_DATABASE_URL`，不用 AutoMigrate 替代。
- 数据库观测：记录连接池/查询延迟/SQLSTATE 类错误/锁等待/事务重试等低基数指标，span 带 `db.system=postgresql`、操作名、行数、SQLSTATE；不记录 SQL 参数、文档正文或向量，不把 `tenant_id`/文档 ID 放进指标标签。

## 6. 日志

- 使用 `log/slog`（或其他结构化日志）输出 JSON；事件名 `snake_case`，字段 `snake_case`，字段与 Go/Python 两侧一致（`req_id/session_id/error_code/duration_ms` 等）。
- request-scoped logger 从 ctx 取；后台 worker 绑定 `worker_id`/`service` 等固定字段；不把 ID 高基数值、邮箱、token、消息体放进指标标签。
- 日志脱敏：密钥、PII、完整 prompt、密码哈希不落日志；测试扫描日志原文不出现标记值。
- 错误日志包含 `error_code` 与 cause（仅内部日志）；对外响应只保留脱敏 message。

## 7. Lint 与代码风格

- 根目录 `.golangci.yml` 使用 standard 集（`errcheck`、`govet`、`ineffassign`、`staticcheck`、`unused`）；禁止全局关闭 linter。
- 任何豁免必须按路径 + 文本精确限定，并用注释写明原因（例如特定场景故意忽略错误返回值）；新代码不应扩大豁免列表。
- 显式处理错误；确实有意忽略时用注释说明原因并尽量局部豁免。
- 导出包/类型/函数写英文 doc comment（以英文动词开头）；注释解释为什么，不逐行复述代码；代码注释、TODO/FIXME 与 commit message 全部英文。
- 格式化由 `gofmt`/`golangci-lint`/`ruff` 统一，不手工调整风格。
