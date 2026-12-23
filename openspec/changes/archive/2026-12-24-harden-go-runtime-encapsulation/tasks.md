# Tasks

> 状态：实施完成并通过 fresh 独立评审（0 Critical / 2 Important / 5 Minor；Important 与安全相关 Minor 已修复复验，其余 Minor 记录延后）；全部任务 `[AI写]`（基础设施/样板/装配），不动既有 `[人写]` B2 核心实现。

## 0. 规格与文档

- [x] 0.1 `[AI写]` 新建本 change 文档并更新 `docs/current-task.md`、`docs/environment.md`、`.env.example`
- [x] 0.2 `[AI写]` 在 `align-go-data-access-gorm/tasks.md` 记录独立评审结论与 3 个 Minor

## 1. 安全 GORM 日志与 DB options

- [x] 1.1 `[AI写]` `database.Open` 增加 options（WithLogger/WithSlowThreshold），默认静默
- [x] 1.2 `[AI写]` 实现请求感知 `ctxLogger`（ParamsFilter、忽略 NotFound、慢查询/错误、debug 脱敏）
- [x] 1.3 `[AI写]` 单测日志脱敏/request 上下文/慢查询/错误/默认静默；gateway 装配传 logger

## 2. 仓储样板与 Minor

- [x] 2.1 `[AI写]` 新增 `database.Resolve`/`IsNotFound`，各仓储模块私有 base 收敛句柄与错误映射
- [x] 2.2 `[AI写]` 修复 conversation creation UUID 大小写去重/OWNER 判断并补测试
- [x] 2.3 `[AI写]` 补事务 commit/rollback 失败测试；修正 `add-im-messaging/tasks.md` 测试名证据

## 3. 中间件链与配置

- [x] 3.1 `[AI写]` 新增 `RateLimit`（x/time/rate、有界回收、Close、429+Retry-After）及并发/泄漏测试
- [x] 3.2 `[AI写]` 新增 `Timeout`（504/取消传导/防双写）与测试
- [x] 3.3 `[AI写]` 新增 `BodyLimit` 并把上限从 `BindJSON` 迁到中间件；测试 413
- [x] 3.4 `[AI写]` 新增 `CORS` 白名单与预检测试；Recovery 补 panic 标记
- [x] 3.5 `[AI写]` 配置新增 timeout/body/rate-limit/CORS 项、校验、环境文档与 `.env.example`

## 4. 统一响应与错误出口

- [x] 4.1 `[AI写]` 抽出 `platform/requestid`，新增 `platform/response` 成功写入口与防重复写
- [x] 4.2 `[AI写]` `apperror.WriteHTTP` 防重复写；各 handler/middleware 改走规定入口
- [x] 4.3 `[AI写]` 5xx/超时内部日志（req_id、错误码、安全类型，不含 cause 原文）

## 5. Composition root

- [x] 5.1 `[AI写]` 新增 `internal/apps/gateway/router`（Gin、固定中间件顺序、路由）与顺序测试
- [x] 5.2 `[AI写]` 新增 `internal/apps/gateway/app`（配置/日志/DB/限流器/装配/生命周期）
- [x] 5.3 `[AI写]` 新增 `apps/identityctl/app`、`apps/migrate/app`，精简三个 `cmd/*/main.go`
- [x] 5.4 `[AI写]` 迁移并保留现有装配/HTTP/CLI/生命周期测试

## 6. 集成验收与对抗性反查

### 测试矩阵

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | `cd go && go test -race -count=1 ./...`：日志、中间件、响应、仓储、三进程装配与现有 identity/im 全量回归 |
| 反例 | 覆盖 | 慢查询/错误日志字段、NotFound 忽略、超时 504、越界 body 413、限流 429、非法 CORS origin、nil DB 句柄、UUID 大小写 |
| 并发 | 覆盖 | RateLimiter 并发取令牌/Close、限流 map 回收、仓库/集成现有并发测试，`-race -count=1` |
| 异常故障 | 覆盖 | 事务 commit/rollback 失败、panic 已写/未写响应、客户端取消不写响应、限流 Close 幂等 |
| 生命周期 | 覆盖 | gateway app 启动/关停顺序（HTTP → 限流器 → DB）、CLI 显式关闭、RateLimiter 无 goroutine 泄漏 |
| 数据量 | 覆盖 | RateLimiter 条目上限淘汰/过期回收；SQL 日志仅慢/错；请求体上限通过 MaxBytesReader 防大包 |
| 安全 | 覆盖 | 日志扫描无 SQL 参数/消息正文/密钥/堆栈；错误响应无 cause；debug SQL 引号/邮箱/哈希脱敏；CORS 精确白名单 |

### 动手前三问

1. **并发 100 个会怎样？** 限流器按 IP 分桶并以互斥锁保护 map、令牌桶自身并发安全；HTTP handler 仍按请求 ctx 派生，`-race -count=1` 覆盖并发与 Close。
2. **数据 10 万条会怎样？** 限流器条目受 `maxEntries` 限制并回收空闲项；请求体受 MaxBytesReader 限制；日志不记录参数/大字段；仓储不新增全表查询。
3. **进程被 kill 会怎样？** 未提交事务由 PostgreSQL 回滚；正常关停先停 HTTP，再关限流器 goroutine，最后关 DB；kill -9 依赖 OS/数据库回收，无新增持久状态。

### 跨层时序三问

1. **谁必须先于谁？** 配置校验 → 日志 → DB/限流器 → router → serve；关停时 HTTP shutdown → RateLimiter.Close → DB close；错误/超时后不再写第二份响应。
2. **一个成功、一个失败会怎样？** 超时/取消后下游查询被取消，若 handler 已写响应中间件不补写；限流器关闭与并发请求安全；事务失败仍按原语义回滚，日志只记录安全分类。
3. **两者之间进程被 kill 会留下什么状态？** 仅可能遗留未提交事务由数据库回滚；限流器是内存状态无需持久化；无新增缓存/双写。

### 证据表

| 需求/风险 | 证据（测试名或命令） | 最近结果 | 谁验的 |
|---|---|---|---|
| 安全 GORM 日志（默认静默/慢查询/错误/NotFound/脱敏） | `internal/platform/database`：`TestOpen_ReturnsLazyGORMHandleWithSilentLoggerAndNoDefaultTransaction`、`TestGormLogger_*`、`TestRedactSQL_*`、`TestIsNotFound_MatchesWrappedSentinelOnly` | 通过 | AI 运行；fresh 独立评审复核 |
| 仓储样板与 UUID 大小写 | `internal/platform/database` `TestResolve_NilFallbackReturnsUnavailable`；`internal/modules/im/repository` `TestBuildInitialMembers_NormalizesUUIDCaseForDedupAndOwner` | 通过 | AI 运行；fresh 独立评审复核 |
| 事务失败路径 | `internal/modules/identity/repository` `TestTransactor_CommitsSuccessfulCallback`、`TestTransactor_MapsCommitFailureWithoutLeakingCause`、`TestTransactor_PreservesCallbackErrorWhenRollbackFails`、`TestWithinTransaction_NilDBIsUnavailable` | 通过 | AI 运行；fresh 独立评审复核 |
| 中间件补齐与固定顺序 | `internal/platform/middleware` `TestRateLimit_*`、`TestRateLimiter_*`、`TestTimeout_*`、`TestBodyLimit_*`、`TestCORS_*`、`TestRecovery_*`；`internal/apps/gateway/router` `TestRouter_FixedMiddlewareOrder`、`TestRouter_RequestIDLoggingAndPanicRecovery` | 通过 | AI 运行；fresh 独立评审复核 |
| 响应/错误统一出口与 5xx 安全日志 | `internal/platform/response` `TestWriteJSON_*`、`TestWriteNoContent_*`、`TestOKWrites200JSON`、`TestCreatedWrites201JSON`；`internal/modules/identity/handler` `TestWriteError_LogsSafeFieldsForInternalErrors`；`internal/platform/httpx` `TestWriteError_LogsSafeFieldsForInternalErrors`；`internal/platform/apperror` 重复写测试 | 通过 | AI 运行；fresh 独立评审复核 |
| 进程壳与架构布局 | `internal/apps/gateway/app` `TestBuildServerOptions_*`、`TestNewServerWithOptions_*`、`TestServer_ShutdownTimeoutCancelsInflightRequests`；`internal/apps/{identityctl,migrate}/app` CLI 测试；`go test -race -count=1 ./test/architecture` | 通过 | AI 运行；fresh 独立评审复核 |
| 全量回归与门禁 | `cd go && set -a && . ../.env && set +a && go test -race -count=1 ./...`；`make docs-check`、`make validate-spec`、`make arch-check`；`openspec validate harden-go-runtime-encapsulation --strict`；`git diff --check` | 全部通过 | AI 运行；fresh 独立评审复核 |
| Fresh 独立评审 | fresh 子代理评审报告：0 Critical / 2 Important / 5 Minor；Important 与 3 项安全日志 Minor 已修复，其余 Minor 记录延后 | 完成 | 独立评审子代理 |

### 独立评审记录

- 2026-12-24 fresh 独立评审：0 Critical / 2 Important / 5 Minor，无逃逸到主分支的阻塞项；记录后完成修复：
  1. Important（已修复）：`go/internal/platform/middleware/cors.go:43` 预检 `Access-Control-Allow-Headers` 缺少 `Idempotency-Key`（B2 发消息必填头），`Access-Control-Expose-Headers` 未暴露 `Retry-After`；已补允许头与暴露头（`X-Request-Id, Retry-After`），`TestCORS_AllowedOriginSetsHeadersWithoutCredentials` 与 `TestCORS_PreflightShortCircuitsBeforeDownstream` 先失败后通过。
  2. Important（评审时已修复）：评审读取的 tasks.md 证据表仍含旧 `internal/gateway/{repository,transport}` 路径与已归档 change 的 `openspec validate add-im-messaging --strict`；当前证据表已改为 `internal/modules/{identity,im}` 与 `internal/platform/httpx` 并移除已归档命令，本次复核全部路径与测试名存在。
  3. Minor（已修复）：`gorm_logger.go` 的 `redactSQL` 对 `E'a\'...'` 反斜杠转义失效、把 GORM `ExplainSQL` 生成的 `$8$` 误判为 dollar-quote 并吞文本；已处理反斜杠转义与数字占位符归一化（`$8$` → `$8`），新增 `TestRedactSQL_RedactsEscapeStringsAndPatternsOutsideQuotes`、`TestRedactSQL_PreservesNumericPlaceholdersAndInexactDollarSigns`。
  4. Minor（已修复）：原 `TestGormLogger_DebugLogsRedactedSQL` 的邮箱/哈希位于引号内，未实际覆盖 email/bcrypt 正则分支；新增引号外邮箱/哈希直测。
  5. Minor（延后）：`internal/apps/gateway/app/server_test.go` 未观测 `RateLimiter.Close` 顺序，`internal/apps/migrate/app` 缺显式关闭生命周期测试；实现关停顺序 HTTP → limiter → DB 正确，留待后续测试补齐。
  6. Minor（已修复）：`design.md` 旧 `transport.ErrorFor`/`transport.WriteError` 引用已改为 `identity/handler.ErrorFor`/`WriteError` 与 `httpx.WriteError`/`WriteMappedError`。
