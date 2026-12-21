# Tasks

> 环境、运行时与迁移基线（IM 总设计第 2 章、[docs/environment.md](../../../docs/environment.md)、本 change 的 D1/D2/D4/D5）已按用户确认落地最小环境并完成本地验证；下方实现任务仅在验证通过后勾选。身份模型、鉴权细节与对应实现任务仍待 B1 其他设计章节确认后追加。

## 1. 设计补全（规划）

- [ ] 1.1 补全 IM 总设计 B1 对应章节（身份模型、鉴权、运行时、迁移、测试基线）并由人确认——第 2 章与 `docs/environment.md` 已写入环境/运行时草案；身份与鉴权待补，待人确认 [Req: 应用、主体与参与者身份模型; IM 运行时、迁移与生产安全基线]
- [ ] 1.2 依据确认后的设计补全本 change 的 design.md（D1–D5、风险表与三问）——D1/D2/D4/D5 环境基线已有草案，D3 与风险表待补 [Req: 应用、主体与参与者身份模型; IM 运行时、迁移与生产安全基线]
- [ ] 1.3 依据确认后的设计细化 `specs/im-foundation/spec.md` 的 Requirement 与 Scenario——运行时基线已有可执行场景草案，其余待补 [Req: 应用、主体与参与者身份模型; IM 运行时、迁移与生产安全基线; IM 纯 Go 契约与测试基线]

## 2. 规格与测试设计（规划）

- [ ] 2.1 将实现任务按分层拆入本文件并逐条引用 Requirement——环境/运行时基线任务已拆入第 3 节；身份/鉴权实现任务待设计确认后补入 [Req: 应用、主体与参与者身份模型; IM 运行时、迁移与生产安全基线]
- [ ] 2.2 固化四类测试场景、测试替身与不测项原因——环境基线部分已写入 D5，身份/鉴权部分待补 [Req: IM 纯 Go 契约与测试基线]

## 3. 环境与运行时基线实现

- [x] 3.1 同步 `.env.example` 的 `im` profile 与 [docs/environment.md](../../../docs/environment.md)，提供本地 gitignored `.env` source 注入方式；`.env.example` 仅保留合成值，未来 `ai` profile 变量全部以注释隔离 [Req: IM 运行时、迁移与生产安全基线]
- [x] 3.2 新建 `deploy/docker/compose.yaml`：官方 PostgreSQL 17 固定 tag/digest、命名数据卷、`pg_isready` healthcheck、运行角色初始化脚本、一次性 `migrate` 服务先于 `gateway` 成功退出，gateway 仅注入运行时凭据 [Req: IM 运行时、迁移与生产安全基线]
- [x] 3.3 新建 `deploy/docker/gateway.Dockerfile` 与 `.dockerignore`：Go 1.27 多阶段构建 gateway/migrate 二进制，运行镜像固定 digest、非 root `10001:10001`、不自动执行迁移 [Req: IM 运行时、迁移与生产安全基线]
- [x] 3.4 实现 `internal/platform/{config,logging,redaction,apperror,version}`：composition root 强类型配置与聚合 fail-fast 校验、层优先级（默认值 < 可选文件 < 本地 `.env` < 进程环境）、prod 安全闸门、结构化脱敏日志与统一错误体；未启用的 AI 变量不读取、不校验 [Req: IM 运行时、迁移与生产安全基线]
- [x] 3.5 实现 `internal/platform/database`：pgx 连接池与会话级 `statement_timeout`/`lock_timeout`/`idle_in_transaction_session_timeout`/`application_name`；只读 schema 版本与 dirty 探针；golang-migrate embedded 迁移入口，运行时不执行 DDL/AutoMigrate [Req: IM 运行时、迁移与生产安全基线; IM 纯 Go 契约与测试基线]
- [x] 3.6 实现 `internal/platform/middleware`：Recovery → RequestID → AccessLog → ReadinessGate → Gin engine 的顺序（单一 `router.Use` 注册点）、统一请求 ID 与错误体、panic 脱敏、访问日志、就绪闸门拒绝业务请求且无副作用 [Req: IM 运行时、迁移与生产安全基线]
- [x] 3.7 实现 `internal/gateway/handler` 与 `internal/gateway/server.go`：`/health` 存活不查依赖、`/ready` 检查数据库连接与 schema 版本/dirty、统一 404/405、四类 HTTP 超时、监听失败释放资源、SIGTERM/SIGINT 预算内优雅退出并关闭连接池 [Req: IM 运行时、迁移与生产安全基线]
- [x] 3.8 新建 `go/migrations/gateway/` 基线迁移 `0001_create_gateway_baseline.up/down.sql`、embed 入口与配对/版本测试；用 `cairn_migrator` 执行迁移，验证 `cairn_runtime` 无 DDL 权限 [Req: IM 运行时、迁移与生产安全基线; IM 纯 Go 契约与测试基线]
- [x] 3.9 实现 `cmd/gateway` 与 `cmd/migrate` 入口：配置不合法聚合报错且非零退出、不泄露密钥；gateway 启动日志与 `/health`/`/ready` 只报服务名与版本；迁移命令独立持有迁移凭据 [Req: IM 运行时、迁移与生产安全基线]
- [x] 3.10 更新 `Makefile`、新增 [docs/development.md](../../../docs/development.md) 并在 [docs/README.md](../../../docs/README.md) 建立入口：`up-db`/`stop-db`/`build-gateway`/`migrate`/`migrate-local`/`serve-gateway`/`up-gateway`/`stop-gateway`/`test-go`/`test-integration`/`test`；`make test`/`make test-integration` 缺少 `TEST_DATABASE_URL` 时失败，裸 `go test` 显式跳过集成用例 [Req: IM 运行时、迁移与生产安全基线; IM 纯 Go 契约与测试基线]
- [x] 3.11 在真实 PostgreSQL 17 验证迁移与探针基线：每个集成用例创建/清理临时数据库，覆盖未初始化、版本匹配/不匹配、dirty、连接池会话参数、down/up、失败注入无半套 schema、关闭连接池返回不可用；并完成 compose 与本地 `serve-gateway` 冒烟（`/health` 200、`/ready` 200/503 降级恢复、非 root、优雅退出）[Req: IM 运行时、迁移与生产安全基线; IM 纯 Go 契约与测试基线]
- [x] 3.12 采用 Gin 迁移 HTTP 基线：ADR 0000 与 `go-engineering.md` 先行更新；新增 `internal/platform/httpx`（release 模式/严格路由/未知字段拒绝/统一 404-405/`BindJSON[T]` 校验映射），中间件与 `/health`、`/ready` 改为 `gin.HandlerFunc`，保持统一错误体、`X-Request-Id`、脱敏日志、就绪闸门与四类超时/优雅退出语义不变；补充严格路由、405 `Allow`、中间件顺序与绑定校验回归测试 [Req: IM 运行时、迁移与生产安全基线; IM 纯 Go 契约与测试基线]

## 4. 集成验收与对抗性反查

### 测试矩阵

> 每行对应 `specs/im-foundation/spec.md` 的 `#### Scenario:` 或具体测试；第三列写测试名、命令或 tasks 编号。
> 环境与运行时基线验证以 Go 测试和真实 PostgreSQL 17 集成为准；身份/鉴权相关条目待后续设计补入。

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | `TestLoad_Defaults`、`TestLoad_LayerPrecedence`、`TestHealth_ReturnsLivenessWithoutDependencies`、`TestReady_ReturnsReadyWhenProbePasses`、`TestErrorCodes_ContractMatchesRuntimeSpecs`、`TestGatewayMigrations_ApplyProbeRollbackAndReapply`、`TestBindJSON_AcceptsValidPayload`、`TestConfigure_SetsReleaseMode`、`TestMiddleware_RunsInRegisteredOrder`；tasks 3.4–3.9、3.11、3.12 |
| 反例 | 覆盖 | `TestLoad_AggregatesConfigurationErrors`、`TestLoad_EnforcesTimeoutAndPoolInvariants`、`TestHealth_RejectsUnsupportedMethodAndUnknownPath`、`TestBusinessRequest_Returns503WhenNotReadyWithoutSideEffects`、`TestMigrateDownSteps_RejectsNonPositiveSteps`、`TestBindJSON_RejectsUnknownAndMalformedPayloads`、`TestEngine_RejectsTrailingSlashWithoutRedirect`、`TestEngine_MethodNotAllowedSetsAllowAndUnifiedEnvelope`、`TestEngine_NoRouteReturnsUnifiedEnvelope`、`TestNewServer_WiresMiddlewareInFixedOrder`；tasks 3.4、3.6、3.7、3.11、3.12 |
| 并发 | 覆盖 | `TestReady_ConcurrentRequestsShareNoMutableState`（50 goroutine，`-race`）、`TestReadinessGate_RejectsBusinessRequestsWhenNotReady`；同时受 `GATEWAY_DB_MAX_CONNS`/`MIN_CONNS` 与就绪超时不变量约束；tasks 3.4、3.6、3.7、3.12 |
| 异常故障 | 覆盖 | `TestReady_BoundsSlowProbe`、`TestReady_RedactsProbeFailure`、`TestBusinessRequest_Returns503WhenNotReadyWithoutSideEffects`、`TestMigrateUp_FailureLeavesNoPartialSchemaAndBlocksReadiness`、`TestSchemaProbe_NilPoolIsUnavailable`、`TestNewPool_RejectsInvalidURLWithoutLeakingCredentials`、`TestNewServer_WiresMiddlewareInFixedOrder`；tasks 3.5–3.7、3.11、3.12 |
| 生命周期 | 覆盖 | `TestServer_GracefulShutdownDrainsInflightRequest`、`TestServer_ShutdownTimeoutCancelsInflightRequests`、`TestListenAndServe_ClosesResourcesOnListenError`、`TestGatewayMigrations_ApplyProbeRollbackAndReapply`、`TestRun_RejectsInvalidConfigurationWithoutLeakingSecrets`；tasks 3.7、3.9、3.11、3.12 |
| 数据量 | 不适用 | 本基线仅提供固定大小 `/health`/`/ready` 响应与单行 `schema_migrations` 存在性/版本探针，无列表、分页、批量写入或大表查询；数据量、索引与响应上限场景待后续 IM 业务阶段覆盖 |
| 安全 | 覆盖 | `TestLoad_ProductionRejectsUnsafeConfiguration`、`TestLoad_ProductionAcceptsStrongConfiguration`、`TestLoad_RejectsInvalidDatabaseURLWithoutLeakingValue`、`TestSanitize_RemovesSecretsAndDatabaseURLs`、`TestNew_JSONLoggerRedactsSensitiveFieldsAndSecrets`、`TestReady_RedactsProbeFailure`、`TestRecovery_PanicReturnsSanitizedInternalError`、`TestRecovery_DoesNotWriteSecondResponseAfterHeadersSent`、`TestBindJSON_RejectsUnknownAndMalformedPayloads`、`TestNewServer_WiresMiddlewareInFixedOrder`；tasks 3.4、3.6、3.7、3.11、3.12；手动冒烟确认非 root 与运行时角色无 DDL |

### 动手前三问

1. **并发 100 个会怎样？** `/health` 与 `/ready` 是只读探针，不共享可变状态；`TestReady_ConcurrentRequestsShareNoMutableState` 以 50 并发在 `-race -count=1` 下验证状态码稳定，连接池上限与探针超时防止把数据库打满。基线尚无业务写状态、幂等键或序列分配，相关并发验收待 B1 身份/鉴权实现补测。
2. **数据 10 万条会怎样？** 不适用：基线没有列表、分页、批量或聚合查询，只探测 `information_schema` 与 `schema_migrations` 单行；`/ready` 的结论与耗时由 `GATEWAY_READINESS_TIMEOUT_SECONDS` 约束，不受业务表行数影响。
3. **进程被 kill 会怎样？** 收到 `SIGINT`/`SIGTERM` 时 gateway 停止接受新连接，在 `GATEWAY_SHUTDOWN_TIMEOUT_SECONDS` 内等待在途请求并关闭连接池，超时则强制关闭；`SIGKILL` 时 PostgreSQL 回滚未完成事务，gateway 不做隐式迁移，重启后重新校验 schema 版本/dirty。迁移进程中断可能留下 `schema_migrations` dirty，`/ready` 持续 503 且无业务副作用，按测试覆盖的修复流程处理后重新迁移。

### 跨层时序三问

1. **谁必须先于谁？** 迁移（`migrate`，使用迁移角色）必须先于 gateway 启动完成；gateway 内部的顺序为配置聚合校验 → 日志/连接池装配 → 监听 → 就绪校验 → 业务门禁，关闭时为停止监听 → 排空在途 → 关闭连接池。反过来最坏结果是运行中的 gateway 读到未迁移/半迁移 schema 并处理业务请求；当前通过 compose `depends_on: service_completed_successfully` 与 `/ready` 503 闸门阻断，不会自动补迁移。
2. **一个成功、一个失败会怎样？** 迁移成功而 gateway 启动失败：schema 已前进且可重复执行，修复配置或依赖后重启即可；gateway 探测成功而迁移失败：compose 不启动 gateway，即使 gateway 已运行也会因 schema 缺失/dirty/版本不匹配在 `/ready` 返回 503 并拒绝业务请求，不产生部分写入；迁移失败注入测试确认不留下半套表。
3. **两者之间进程被 kill 会留下什么状态？** 迁移执行中被 kill 可能留下 dirty 状态或由事务回滚为未迁移状态，`schema_migrations` 与探针测试保证 `/ready` 失败且无业务副作用，需人工确认后重新迁移；gateway 被 kill 只丢失内存连接与在途请求，无隐式 DDL/写入，重启重新校验 schema。基线尚无 outbox/任务表，重启恢复与事件补偿由后续阶段规格落地。

- [ ] 4.1 固化 `### 测试矩阵`（七行）、动手前三问与跨层时序三问——环境/运行时基线已写入；身份/鉴权部分待补 [Req: IM 纯 Go 契约与测试基线]
- [ ] 4.2 加入证据表、独立评审与测试报告产出任务 [Req: IM 纯 Go 契约与测试基线]

### 证据表（Gin HTTP 基线迁移）

| 需求/风险 | 证据（测试名或命令） | 最近结果 | 谁验的 |
|---|---|---|---|
| Gin 中间件顺序、404/405 统一错误体、严格路由、绑定校验 | `go test -race -count=1 ./internal/platform/middleware ./internal/platform/httpx ./internal/gateway/handler` | 2026-12-21 运行全部 ok（含 `TestMiddleware_RunsInRegisteredOrder`、`TestEngine_MethodNotAllowedSetsAllowAndUnifiedEnvelope`、`TestEngine_RejectsTrailingSlashWithoutRedirect`、`TestBindJSON_RejectsUnknownAndMalformedPayloads`） | AI（待独立评审） |
| 全量 Go 测试（含真实 PostgreSQL 17 集成与契约） | `make test`（加载 `.env` 的 `TEST_DATABASE_URL`） | 2026-12-21 15 个包全部 ok，`-race -count=1` | AI（待独立评审） |
| 文档与 OpenSpec 门禁 | `make docs-check`、`make validate-spec`、`openspec validate add-im-foundation --strict` | 2026-12-21 `docs-check: OK`；`add-im-foundation is valid` | AI（待独立评审） |
| 独立评审（fresh reviewer） | 审查 Gin 迁移 diff，含 Go overlay 变异测试（交换中间件顺序/删除 ReadinessGate/删除 Recovery）与边界验证（405 Allow、严格路由、并发 50 goroutine） | 2026-12-21 无阻塞 finding；4 条建议已处理：新增 `TestNewServer_WiresMiddlewareInFixedOrder` 覆盖生产装配、`BindJSON` 内调用 `Configure()`、修正 RequestID 文档为 8 字节 hex（16 字符）、统一 Gin 配置位置描述 | fresh reviewer + AI |
