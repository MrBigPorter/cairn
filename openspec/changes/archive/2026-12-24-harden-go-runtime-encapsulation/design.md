# Design: harden-go-runtime-encapsulation

## 要做什么

- 请求级安全 GORM 日志与 DB options。
- 按固定顺序补齐 Timeout、BodyLimit、RateLimit、CORS 中间件，并接入配置与生命周期。
- 成功响应单一写入、错误封套单一写入、5xx 内部日志与重复写保护。
- 仓储句柄/错误判断样板收敛，不引入通用 DAO。
- gateway/identityctl/migrate 进程壳与 composition root 分离。

## 不做什么

- 不改表结构、迁移、错误码/封套字段、业务状态机或 B2 `[人写]` 核心实现。
- 不实现 Metrics、异步日志队列、分布式限流、Tracing。
- 不复制 homework4 的堆栈日志、Auth、16 字节 request ID。
- 不搬迁遗留模块目录，不拆分 `platform/config`。

## 核心分工

本 change 全部是基础设施与细节任务，均标 `[AI写]`，由人确认后实施；不改既有 `[人写]` 任务。涉及安全日志脱敏、超时/限流/请求体限制与关停顺序的关键 hunk 在独立评审中重点审查。

## D1 安全 GORM 日志

`database.Open(cfg, serviceName, opts ...Option)` 保持原参数兼容，新增 `WithLogger`、`WithSlowThreshold`。未传 logger 保持 `gormlogger.Discard`。

`ctxLogger` 实现 `gormlogger.Interface` 与 `gorm.ParamsFilter`：

- `ParamsFilter` 返回 `(sql, nil)`，避免 GORM 拼接参数值。
- `Trace` 从 `ctx` 经 `logging.FromContextOrDefault(ctx, base)` 取日志器并附加 `component=db`；`gorm.ErrRecordNotFound` 直接忽略。
- info 及以上只记录慢查询（默认 200ms）与执行错误；字段仅含 `duration_ms`、安全错误分类（`sqlstate`/`context_canceled`/`context_deadline`/`other`），不写原始 driver 文本。
- debug 才调用 `fc()` 获取 SQL，并脱敏：单引号字符串、美元引号块、邮箱、bcrypt 哈希；Raw/Row 绕过 `ParamsFilter` 时同样走该脱敏。
- 不在 `Trace` 内记录参数切片本身。

## D2 中间件链与配置

固定顺序：`Recovery → RequestID → AccessLog → CORS → RateLimit → Timeout → BodyLimit → ReadinessGate → auth → handler`。

- RateLimit：`golang.org/x/time/rate` 按客户端 IP 令牌桶；条目有上限并周期回收；`Close()` 幂等并等待清理 goroutine；超限 `429 RATE_LIMITED` + `Retry-After`（秒，向上取整，最小 1）；OPTIONS 不消耗令牌。
- Timeout：派生带 deadline 的 ctx；仅 `DeadlineExceeded` 且未写响应时写 `504 UPSTREAM_TIMEOUT`；`Canceled` 不写响应；`defer cancel()`；超时传导到 GORM 查询。
- BodyLimit：`http.MaxBytesReader` 只替换 `Request.Body`，不提前读取；`BindJSON` 继续映射 `MaxBytesError` 到 `PAYLOAD_TOO_LARGE`。
- CORS：精确 origin 白名单；允许来源写 `Access-Control-Allow-Origin`，暴露 `X-Request-Id`/`Retry-After`，预检允许 `Authorization`/`Content-Type`/`Idempotency-Key`/`X-API-Key`/`X-Request-Id`，不写 credentials；预检直接 204 并 Abort；空列表不启用。
- Recovery：保留 panic 类型-only 日志与未写响应时统一 500；增加 gin 标记供后续状态统计，不输出堆栈。
- 配置新增：`GATEWAY_HTTP_REQUEST_TIMEOUT_SECONDS`（默认 5，>0 且 ≤ WriteTimeout）、`GATEWAY_HTTP_MAX_BODY_BYTES`（默认 1048576）、`GATEWAY_HTTP_RATE_LIMIT_RPS`（默认 10）、`GATEWAY_HTTP_RATE_LIMIT_BURST`（默认 20）、`GATEWAY_CORS_ALLOWED_ORIGINS`（默认空，逗号分隔，合法 origin 校验）。

## D3 统一响应与错误边界

- `platform/requestid`：`WithContext`/`FromContext`，middleware 与 response 共用，解除 `httpx`/`middleware` 环。
- `platform/response`：不 import Gin/apperror；`WriteJSON(w, status, payload)`、`WriteNoContent(w)` 检查 `interface{ Written() bool }` 防二次写；提供 `OK(w, payload)` / `Created(w, payload)` 常用成功状态 helper，handler 统一调用。
- `apperror.WriteHTTP` 仍是唯一错误体写出入口，内部检查 `Written()` 防二次写；封套字段与状态码不变。
- `modules/identity/handler.ErrorFor` 保持 identity 域名错误到契约错误的唯一映射表；`identity/handler.WriteError`、`httpx.WriteError`/`httpx.WriteMappedError`、Timeout、Recovery、ReadinessGate 记录 5xx/超时内部日志：`req_id`、`error_code`、`status`、`method`、`path`、`error_type`，不写未脱敏 cause。
- handler 不直接 `c.JSON`；404/405 与中间件错误统一走 `apperror.WriteHTTP`。

## D4 仓储样板与 Minor

- `database.Resolve(ctx, fallback) (*gorm.DB, error)`：返回 ctx 事务句柄或绑定 ctx 的 fallback；无句柄返回 `ErrDatabaseUnavailable`。`database.IsNotFound(err)` 统一 `gorm.ErrRecordNotFound`。
- 各仓储模块用私有 `base{db}` 提供解析与错误映射，替换重复 nil 检查；保留模型、mapper、列投影与 Raw SQL 语义。
- 修复 conversation creation 的 UUID 大小写去重/OWNER 判断：比较前规范化为小写。
- 补 commit/rollback 失败测试；修正 tasks 不存在的测试名。

## D5 Composition root

- `internal/apps/gateway/app`：配置、日志、迁移版本、DB（带 logger）、限流器、依赖装配、server 生命周期/关闭顺序。
- `internal/apps/gateway/router`：只构建 Gin 引擎、固定中间件顺序与路由接口；不 import repository/DB。
- `internal/apps/identityctl/app`、`internal/apps/migrate/app`：CLI 流程；`cmd/*/main.go` 只留 flags/信号/退出码或 `os.Exit(app.Run(...))`。

## 风险与约束

| 风险 | 约束 |
|---|---|
| GORM SQL 日志泄漏参数/正文 | 默认仅慢/错；debug 脱敏；ParamsFilter；测试用标记值扫描日志 |
| 超时/取消误写响应或双写 | 仅 DeadlineExceeded 且未写时 504；apperror/response Written 守卫；测试 panic/已写/取消路径 |
| 限流 goroutine 泄漏或 map 无界增长 | 条目上限 + 周期性回收 + Close 幂等等待；goleak/并发 close 测试 |
| BodyLimit 与 BindJSON 重复/漏限 | 上限只在中间件替换 Body；BindJSON 只翻译 MaxBytesError；超限返回 413 无内部细节 |
| 中间件顺序错误改变鉴权/限流语义 | router 单一注册；顺序测试；预检不进入鉴权/限流 |
| 响应改动破坏契约 | 保持错误封套/404/405/状态码断言；重复写测试 |
| 装配搬迁改变启动/关停行为 | 保留现有测试断言，新增 app 生命周期与关闭顺序测试 |
| 日志脱敏误伤或漏网 | 不记录 cause 原文；仅安全分类；debug SQL 脱敏单测覆盖引号/邮箱/哈希 |

## 测试策略

平台单测覆盖日志脱敏/请求 logger/慢查询/错误、中间件超时/取消/限流/回收/Close/请求体/CORS/顺序；响应与 apperror 重复写与封套；仓储 helper 与 UUID 大小写；事务 commit/rollback 失败。现有 identity/im 集成测试、架构门禁、配置与文档门禁全量回归。
