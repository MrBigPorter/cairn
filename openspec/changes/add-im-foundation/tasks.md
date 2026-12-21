# Tasks

> 环境、运行时与迁移基线（IM 总设计第 1、2 章、[docs/environment.md](../../../docs/environment.md)、本 change 的 D1–D5）与 B1 身份模型/鉴权设计（IM 总设计第 3 章）已写入文档，本文件完成规划与测试矩阵设计；第 5 节身份/鉴权实现任务保持未勾选，按顺序实施并通过验证后再勾选。

## 1. 设计补全（规划）

- [x] 1.1 补全 IM 总设计 B1 对应章节（平台身份模型、鉴权、运行时、迁移、测试基线）并由人确认——第 1 章范围/审计、第 2 章环境与分层、第 3 章平台身份模型与鉴权边界已写入；用户已确认 B1 命名 API Key 换票、app 多后端共享、平台账号层、scope 与 `IdentityAssertionVerifier` 预留方向 [Req: 接入平台、身份来源与主体模型; 平台访问令牌换发; 受保护接口鉴权与凭据安全; IM 运行时、迁移与生产安全基线]
- [x] 1.2 依据确认后的设计补全本 change 的 design.md（D1–D5、风险表与三问）——D1/D2 平台身份与 IM 投影落点、七张表/约束与所有权、D3 错误映射与脱敏审计字段、D4 `AUTH_*` 配置键与 prod 闸门、D5 身份测试计划、风险表与 Open Questions 已补全 [Req: 接入平台、身份来源与主体模型; 平台访问令牌换发; 受保护接口鉴权与凭据安全; 身份来源扩展与生产安全闸门; IM 运行时、迁移与生产安全基线]
- [x] 1.3 依据确认后的设计细化 `specs/im-foundation/spec.md` 的 Requirement 与 Scenario——新增/细化「接入平台、身份来源与主体模型」「平台访问令牌换发」「受保护接口鉴权与凭据安全」「身份来源扩展与生产安全闸门」，覆盖同 app 多 key 共享、跨 app 隔离、身份来源白名单、scope 授权、换票幂等与回滚、API Key 撤销/轮换、禁用身份、令牌过期/伪造、`kid` 轮换、脱敏与未来适配器复用；运行时既有 Requirement 行为范围保持不变 [Req: 接入平台、身份来源与主体模型; 平台访问令牌换发; 受保护接口鉴权与凭据安全; 身份来源扩展与生产安全闸门; IM 运行时、迁移与生产安全基线; IM 纯 Go 契约与测试基线]

## 2. 规格与测试设计（规划）

- [x] 2.1 将实现任务按分层拆入本文件并逐条引用 Requirement——环境/运行时基线在第 3 节，平台身份/鉴权实现在第 5 节，全部带 `[Req: ...]` [Req: 接入平台、身份来源与主体模型; 平台访问令牌换发; 受保护接口鉴权与凭据安全; 身份来源扩展与生产安全闸门; IM 运行时、迁移与生产安全基线]
- [x] 2.2 固化四类测试场景、测试替身与不测项原因——D5 已补全平台身份/鉴权四类场景、clock/`IdentityAssertionVerifier`/真实 PG17 替身策略与不测项，并在下文补充身份测试矩阵与三问 [Req: IM 纯 Go 契约与测试基线]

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
> 环境与运行时基线验证以 Go 测试和真实 PostgreSQL 17 集成为准；身份/鉴权部分为待实现规划（对应第 5 节），实现完成后将测试名落为真实证据。

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | `TestLoad_Defaults`、`TestLoad_LayerPrecedence`、`TestHealth_ReturnsLivenessWithoutDependencies`、`TestReady_ReturnsReadyWhenProbePasses`、`TestErrorCodes_ContractMatchesRuntimeSpecs`、`TestGatewayMigrations_ApplyProbeRollbackAndReapply`、`TestBindJSON_AcceptsValidPayload`、`TestConfigure_SetsReleaseMode`、`TestMiddleware_RunsInRegisteredOrder`；tasks 3.4–3.9、3.11、3.12 |
| 反例 | 覆盖 | `TestLoad_AggregatesConfigurationErrors`、`TestLoad_EnforcesTimeoutAndPoolInvariants`、`TestHealth_RejectsUnsupportedMethodAndUnknownPath`、`TestBusinessRequest_Returns503WhenNotReadyWithoutSideEffects`、`TestMigrateDownSteps_RejectsNonPositiveSteps`、`TestBindJSON_RejectsUnknownAndMalformedPayloads`、`TestEngine_RejectsTrailingSlashWithoutRedirect`、`TestEngine_MethodNotAllowedSetsAllowAndUnifiedEnvelope`、`TestEngine_NoRouteReturnsUnifiedEnvelope`、`TestNewServer_WiresMiddlewareInFixedOrder`；tasks 3.4、3.6、3.7、3.11、3.12 |
| 并发 | 覆盖 | `TestReady_ConcurrentRequestsShareNoMutableState`（50 goroutine，`-race`）、`TestReadinessGate_RejectsBusinessRequestsWhenNotReady`；同时受 `GATEWAY_DB_MAX_CONNS`/`MIN_CONNS` 与就绪超时不变量约束；tasks 3.4、3.6、3.7、3.12 |
| 异常故障 | 覆盖 | `TestReady_BoundsSlowProbe`、`TestReady_RedactsProbeFailure`、`TestBusinessRequest_Returns503WhenNotReadyWithoutSideEffects`、`TestMigrateUp_FailureLeavesNoPartialSchemaAndBlocksReadiness`、`TestSchemaProbe_NilPoolIsUnavailable`、`TestNewPool_RejectsInvalidURLWithoutLeakingCredentials`、`TestNewServer_WiresMiddlewareInFixedOrder`；tasks 3.5–3.7、3.11、3.12 |
| 生命周期 | 覆盖 | `TestServer_GracefulShutdownDrainsInflightRequest`、`TestServer_ShutdownTimeoutCancelsInflightRequests`、`TestListenAndServe_ClosesResourcesOnListenError`、`TestGatewayMigrations_ApplyProbeRollbackAndReapply`、`TestRun_RejectsInvalidConfigurationWithoutLeakingSecrets`；tasks 3.7、3.9、3.11、3.12 |
| 数据量 | 不适用（身份部分待补） | 运行时基线仅提供固定大小 `/health`/`/ready` 响应与单行 `schema_migrations` 存在性/版本探针，无列表、分页、批量写入或大表查询；身份表在 task 5.11 以索引/唯一约束与并发换票验证增长行为，数据量上限压测待后续阶段 |
| 安全 | 覆盖 | `TestLoad_ProductionRejectsUnsafeConfiguration`、`TestLoad_ProductionAcceptsStrongConfiguration`、`TestLoad_RejectsInvalidDatabaseURLWithoutLeakingValue`、`TestSanitize_RemovesSecretsAndDatabaseURLs`、`TestNew_JSONLoggerRedactsSensitiveFieldsAndSecrets`、`TestReady_RedactsProbeFailure`、`TestRecovery_PanicReturnsSanitizedInternalError`、`TestRecovery_DoesNotWriteSecondResponseAfterHeadersSent`、`TestBindJSON_RejectsUnknownAndMalformedPayloads`、`TestNewServer_WiresMiddlewareInFixedOrder`；tasks 3.4、3.6、3.7、3.11、3.12；手动冒烟确认非 root 与运行时角色无 DDL |

**身份与鉴权测试矩阵（规划，实现任务 5.1–5.12 落地后更新为真实测试名与结果）**

| 维度 | 状态 | 规划验证方式 |
|---|---|---|
| 正例 | 规划 | 换票成功并幂等（同外部身份重复换票 ID 不变、各表单行）；同 app 两把命名 API Key 共享 principal/participant；同账号双 app 生成独立 principal/participant；合法平台访问令牌访问所需 scope 成功且忽略伪造身份字段；替代 `IdentityAssertionVerifier` 与受控 scope 复用同一签发链路（无 `im` 不投影 participant）；tasks 5.3–5.11 |
| 反例 | 规划 | 缺失/非法/撤销 API Key→401；缺失/过期/篡改/错误算法/未知 `kid` 令牌→401；禁用 app/principal/participant→401；未登记身份来源命名空间→403；请求 scopes 非 API Key 允许子集→403；合法令牌缺少所需 scope、跨 app、冒用→403；非法 `principal_type`/未知 scope/畸形 subject 与字段→400；`X-API-Key` 与 Bearer 不混用、query 凭据不被接受；事务中途失败回滚无半套身份；tasks 5.4–5.9 |
| 并发 | 规划 | 多个独立 service/repository 实例用同一外部身份并发换票，真实 PostgreSQL 17 下唯一约束保证单行，`go test -race -count=1`；同 app 两把命名 API Key 并发换票共享同一 principal/participant；多实例共享同一 `AUTH_*` 验证/轮换 `kid`；API Key 轮换/撤销并发安全；tasks 5.4、5.5、5.9、5.11 |
| 异常故障 | 规划 | 注入 account 写入后/participant 写入前失败验证整事务回滚；数据库不可用返回 503 且无部分身份；DB 就绪闸门拒绝业务请求；身份来源校验失败不产生写入；tasks 5.4、5.8、5.11 |
| 生命周期 | 规划 | 令牌通过可注入 `Clock` 验证 `exp` 边界过期；`kid` 轮换窗口内旧 token 仍可验签、未知 `kid` 被拒；禁用身份后已签发 token 在下一次请求即被拒；换票/鉴权无进程内状态，重启不丢签发能力；tasks 5.5、5.8、5.11 |
| 数据量 | 规划 | `external_identities(provider,issuer,subject)`、`app_identity_sources(app_id,provider,issuer)`、`principals` 部分唯一键、`participants(principal_id)`、`api_keys(key_prefix)` 与 `(app_id,status)` 索引验证点查；不在 B1 做大规模压力上限，容量压测随会话/消息阶段补齐；tasks 5.2、5.4、5.11 |
| 安全 | 规划 | API Key 明文只显示一次、库内仅唯一前缀+SHA-256 哈希、恒定时间比较；未登记命名空间越界断言 403；API Key scopes 非请求 scope 超集 403；弱/默认/缺失签名密钥、mock 开关、冲突 `kid`、畸形/弱 previous keys 与越界 TTL 在 prod 启动失败；错误响应不泄露存在性；标记 API Key/token/签名/外部 subject/展示资料/PII 不出现在日志、审计与错误；tasks 5.1、5.5、5.6、5.9、5.11 |

### 动手前三问

1. **并发 100 个会怎样？** `/health` 与 `/ready` 是只读探针，不共享可变状态；`TestReady_ConcurrentRequestsShareNoMutableState` 以 50 并发在 `-race -count=1` 下验证状态码稳定，连接池上限与探针超时防止把数据库打满。身份实现后：100 个同外部身份换票请求不会产生重复 account/external identity/principal/participant，依赖事务 + 数据库唯一约束 + 冲突重读，不依赖进程内 map/锁；同 app 多把命名 API Key 并发换票共享同一 principal/participant；每次请求鉴权只读数据库并受连接池/语句超时约束；测试用独立 service/repository 实例并发 + `-race` 验证（tasks 5.4、5.11）。
2. **数据 10 万条会怎样？** 运行时基线没有列表、分页、批量或聚合查询，只探测 `information_schema` 与 `schema_migrations` 单行；`/ready` 的结论与耗时由 `GATEWAY_READINESS_TIMEOUT_SECONDS` 约束，不受业务表行数影响。身份实现后：`external_identities(provider,issuer,subject)`、`app_identity_sources(app_id,provider,issuer)`、`principals` 部分唯一键、`participants(principal_id)`、`api_keys(key_prefix)` 与 `(app_id,status)` 索引保证换票/鉴权为点查；B1 不做列表分页与批量导出，大规模容量压测随会话/消息阶段补齐。
3. **进程被 kill 会怎样？** 收到 `SIGINT`/`SIGTERM` 时 gateway 停止接受新连接，在 `GATEWAY_SHUTDOWN_TIMEOUT_SECONDS` 内等待在途请求并关闭连接池，超时则强制关闭；`SIGKILL` 时 PostgreSQL 回滚未完成事务，gateway 不做隐式迁移，重启后重新校验 schema 版本/dirty。迁移进程中断可能留下 `schema_migrations` dirty，`/ready` 持续 503 且无业务副作用，按测试覆盖的修复流程处理后重新迁移。身份实现后：换票在途被 kill 由 PostgreSQL 回滚未提交的身份事务，不留下半个账号或孤立 participant 投影；平台访问令牌为无状态签名且每次请求回查启用状态，重启不丢失验证能力；禁用身份与 `kid` 轮换在重启与多实例下结果一致。

### 跨层时序三问

1. **谁必须先于谁？** 迁移（`migrate`，使用迁移角色）必须先于 gateway 启动完成；gateway 内部的顺序为配置聚合校验 → 日志/连接池装配 → 监听 → 就绪校验 → 业务门禁，关闭时为停止监听 → 排空在途 → 关闭连接池。反过来最坏结果是运行中的 gateway 读到未迁移/半迁移 schema 并处理业务请求；当前通过 compose `depends_on: service_completed_successfully` 与 `/ready` 503 闸门阻断，不会自动补迁移。身份链路的顺序为：迁移建立平台身份表、`app_identity_sources` 与 IM participant 表权限 → 受控登记 app/身份来源并发放命名 API Key 哈希 → 业务后端认证用户 → `POST /v1/auth/token`（API Key 前缀+哈希校验 → app 身份来源白名单 → 服务端 `IdentityAssertionVerifier` → 单事务 account/external identity/principal upsert 与按 `im` scope 的 participant 投影 → 签发平台访问令牌）→ 客户端携 `Authorization: Bearer` 访问受保护路由（全局中间件 → 鉴权中间件验签/`kid`/claim → 回查 app/principal 与 IM 路由的 scope/participant → 写入内部传播头 → service 授权 → 业务写入）。
2. **一个成功、一个失败会怎样？** 迁移成功而 gateway 启动失败：schema 已前进且可重复执行，修复配置或依赖后重启即可；gateway 探测成功而迁移失败：compose 不启动 gateway，即使 gateway 已运行也会因 schema 缺失/dirty/版本不匹配在 `/ready` 返回 503 并拒绝业务请求，不产生部分写入；迁移失败注入测试确认不留下半套表。身份链路中换票事务任一步失败（含 participant 投影失败）整体回滚；身份来源不在白名单或 scope 越权在写入前返回 403；鉴权中间件失败发生在业务 handler 之前，不产生写副作用；token 签发成功但响应丢失时，客户端重试同一外部身份换票幂等复用身份，仅获得新 token。
3. **两者之间进程被 kill 会留下什么状态？** 迁移执行中被 kill 可能留下 dirty 状态或由事务回滚为未迁移状态，`schema_migrations` 与探针测试保证 `/ready` 失败且无业务副作用，需人工确认后重新迁移；gateway 被 kill 只丢失内存连接与在途请求，无隐式 DDL/写入，重启重新校验 schema。基线尚无 outbox/任务表，重启恢复与事件补偿由后续阶段规格落地；换票事务在途被 kill 由数据库回滚，身份表无半套行；旧令牌在到期前仍可按启用状态与 `kid` 验签，过期后由业务后端重新换票；API Key 撤销与签名密钥轮换在重启/多实例下以数据库与配置为准。

- [x] 4.1 固化 `### 测试矩阵`（七行）、动手前三问与跨层时序三问——环境/运行时基线已写入；身份/鉴权规划矩阵、并发/数据量/kill 与跨层时序已补入，待第 5 节实现后替换为真实测试证据 [Req: IM 纯 Go 契约与测试基线]
- [ ] 4.2 加入证据表、独立评审与测试报告产出任务——Gin 基线证据表已有；身份/鉴权实现完成后补齐评审证据与报告 [Req: IM 纯 Go 契约与测试基线]

### 证据表（Gin HTTP 基线迁移）

| 需求/风险 | 证据（测试名或命令） | 最近结果 | 谁验的 |
|---|---|---|---|
| Gin 中间件顺序、404/405 统一错误体、严格路由、绑定校验 | `go test -race -count=1 ./internal/platform/middleware ./internal/platform/httpx ./internal/gateway/handler` | 2026-12-21 运行全部 ok（含 `TestMiddleware_RunsInRegisteredOrder`、`TestEngine_MethodNotAllowedSetsAllowAndUnifiedEnvelope`、`TestEngine_RejectsTrailingSlashWithoutRedirect`、`TestBindJSON_RejectsUnknownAndMalformedPayloads`） | AI（待独立评审） |
| 全量 Go 测试（含真实 PostgreSQL 17 集成与契约） | `make test`（加载 `.env` 的 `TEST_DATABASE_URL`） | 2026-12-21 15 个包全部 ok，`-race -count=1` | AI（待独立评审） |
| 文档与 OpenSpec 门禁 | `make docs-check`、`make validate-spec`、`openspec validate add-im-foundation --strict` | 2026-12-21 `docs-check: OK`；`add-im-foundation is valid` | AI（待独立评审） |
| 独立评审（fresh reviewer） | 审查 Gin 迁移 diff，含 Go overlay 变异测试（交换中间件顺序/删除 ReadinessGate/删除 Recovery）与边界验证（405 Allow、严格路由、并发 50 goroutine） | 2026-12-21 无阻塞 finding；4 条建议已处理：新增 `TestNewServer_WiresMiddlewareInFixedOrder` 覆盖生产装配、`BindJSON` 内调用 `Configure()`、修正 RequestID 文档为 8 字节 hex（16 字符）、统一 Gin 配置位置描述 | fresh reviewer + AI |

## 5. 身份与鉴权实现（待确认后实施，全部未勾选）

- [x] 5.1 登记并实现平台级 `AUTH_*` 配置键：`AUTH_TOKEN_SIGNING_KEY`（staging/prod 显式注入、长度 ≥32 字节、拒绝弱/默认/示例密钥）、`AUTH_TOKEN_SIGNING_KEY_ID`（当前签名 `kid`，非空规范化且不得与 previous keys 冲突）、可选 `AUTH_TOKEN_PREVIOUS_VERIFY_KEYS`（`kid:key` 列表，仅验签且逐项校验长度/格式）、`AUTH_TOKEN_TTL_SECONDS`（默认 900、范围 60–3600）、`AUTH_MOCK_IDENTITY_ENABLED`（dev/test 可显式开启、默认 false，staging/prod 拒绝 true）；同步 [docs/environment.md](../../../docs/environment.md) 与 `.env.example`（仅合成值），prod 闸门聚合校验且错误不含密钥值；测试覆盖 prod 拒绝不安全配置 [Req: 平台访问令牌换发; 身份来源扩展与生产安全闸门; IM 运行时、迁移与生产安全基线]
- [x] 5.2 新增迁移 `0002_identity_baseline.up/down.sql` 及内嵌/配对测试：建立 `apps`、`api_keys`（`(app_id,name)` 唯一、`key_prefix` 唯一、scopes/status/revoked_at 约束）、`app_identity_sources`（唯一 `(app_id,provider,issuer)`）、`accounts`、`external_identities`（唯一 `(provider,issuer,subject)`）、`principals`（部分唯一 `(app_id,account_id)`、类型/状态约束）、`participants`（IM 投影，`principal_id` 唯一、app 一致约束）与所有 FK/CHECK/UNIQUE/索引；按平台身份与 IM 模块所有权拆分迁移/grant 边界，runtime 仅获必要 DML；down 按外键逆序清理；不写 seed；真实 PostgreSQL 17 验证空库 up/down/再 up、约束冲突、迁移失败无半套 schema 与 runtime 无 DDL [Req: 接入平台、身份来源与主体模型; 平台访问令牌换发; IM 纯 Go 契约与测试基线]
- [x] 5.3 实现 `internal/gateway/domain/identity/` 与 IM 参与者投影领域：App、APIKey、AppIdentitySource、Account、ExternalIdentity、Principal 实体及显式类型/状态枚举、领域错误、Clock、IdentityRepository、APIKeyRepository、AppIdentitySourceRepository、IdentityAssertionVerifier、TokenIssuer、ParticipantProvisioner 端口；`domain/im` 定义 Participant（无展示/业务字段），不依赖 Gin/pgx/配置/IO；平台身份模块不引入 Participant 实体；用表驱动测试验证类型/状态/错误语义 [Req: 接入平台、身份来源与主体模型; 平台访问令牌换发; 身份来源扩展与生产安全闸门]
- [x] 5.4 实现 `repository/identity/` 与 `repository/im/` 参与者投影仓储：pgx 仓储与事务内 account/external identity/principal 幂等 upsert；IM 模块通过 `ParticipantProvisioner` 在同一事务内 upsert participant，平台身份模块不直接读写 IM 表、IM 仓储不读写平台身份表；按 `key_prefix` 查询 API Key 后恒定时间比较 SHA-256 哈希并校验启用 app/状态/scopes；`app_identity_sources` 白名单查询；冲突时重读而非进程内锁；更新 `last_used_at` 不破坏原子性；集成测试覆盖同外部身份并发单行、同 app 双 key 共享 principal/participant、双 app 独立、未登记命名空间无写入、事务中途失败回滚、撤销/轮换 key 与数据库错误 [Req: 接入平台、身份来源与主体模型; 平台访问令牌换发; 受保护接口鉴权与凭据安全; 身份来源扩展与生产安全闸门; IM 纯 Go 契约与测试基线]
- [x] 5.5 实现平台访问令牌签发与校验：JWT 固定 HMAC-SHA256（拒绝 `none`/算法混淆/非对称算法）、claims `iss=cairn`/`aud=cairn-api`/`sub=<principal_id>`/`app_id`/`scopes`/`jti`/`iat`/`exp` 与 header `kid`，不含 participant、外部 subject 或展示资料；当前 `kid` 签发、`AUTH_TOKEN_PREVIOUS_VERIFY_KEYS` 仅验签、未知 `kid` 拒绝；可注入 Clock 验证 `exp` 边界与 TTL、无 refresh token；测试覆盖正常签发/过期/篡改/伪造密钥/错误算法/claim 篡改拒绝/`kid` 轮换/多实例同配置验证 [Req: 平台访问令牌换发; 受保护接口鉴权与凭据安全; 身份来源扩展与生产安全闸门]
- [x] 5.6 实现 `IdentityAssertionVerifier` 端口与 B1 适配器：B1 后断言适配器信任已认证 app API Key 的业务后端并以 `AUTH_MOCK_IDENTITY_ENABLED` 仅 dev/test 控制 mock；统一产出已验证断言 `{provider, issuer, subject, principal_type, profile}`，服务端校验 `(provider,issuer)` 属于 app 的 `app_identity_sources`、`subject` 长度与格式、`principal_type` 枚举；测试证明替代 verifier 与受控 scope 复用同一账号解析/principal 映射/token 签发且不修改鉴权中间件，无 `im` scope 不投影 participant，staging/prod 拒绝 mock [Req: 身份来源扩展与生产安全闸门; 接入平台、身份来源与主体模型; 平台访问令牌换发]
- [x] 5.7 实现 `service/identity` 换票用例与 `POST /v1/auth/token` handler：严格 JSON 校验 `provider`/`issuer`/`subject`/`principal_type`/`scopes`（B1 仅 `im`）与可选最小 `profile`、拒绝未知字段与畸形值；仅接受 `X-API-Key`；校验 app/key/状态/scopes 子集与身份来源白名单；在单一事务内完成 account/external identity/principal upsert 并仅当 scopes 含 `im` 时调用 `ParticipantProvisioner`；返回平台访问令牌、`token_type`、`expires_in`、`scopes` 并设 `Cache-Control: no-store`；B1 不新增登录/OTP/OAuth 路由；测试覆盖成功/幂等/同 app 双 key/跨 app 隔离/非法字段/越权 scope 403/未登记来源 403/非法或撤销 key 401/凭据类型混用/数据库失败 503 回滚 [Req: 平台访问令牌换发; 接入平台、身份来源与主体模型; 受保护接口鉴权与凭据安全]
- [x] 5.8 实现鉴权中间件与请求上下文：受保护路由组在全局中间件与就绪闸门后挂载，仅接受 `Authorization: Bearer <平台访问令牌>`；验证签名/算法/`kid`/时间窗/claim 后回查启用状态的 app 与 principal，IM 路由再校验 token 含 `im` scope 并解析启用 participant；以服务端结果写入 `X-App-Id`/`X-Principal-Id`/`X-Principal-Type`/`X-Scopes` 并覆盖或拒绝外部同名头；客户端伪造字段被忽略；缺失/非法/过期/未知 `kid` 令牌与禁用身份返回 401，缺少所需 scope/跨 app/冒用返回 403；测试覆盖合法访问、伪造内部头/body、禁用状态、跨 app、scope 不足、`X-API-Key` 不可替代 Bearer、健康/就绪与换票路由边界 [Req: 接入平台、身份来源与主体模型; 平台访问令牌换发; 受保护接口鉴权与凭据安全]
- [x] 5.9 实现错误翻译与审计/日志脱敏：domain 错误经 handler/中间件单点映射到 `INVALID_REQUEST`/`UNAUTHORIZED`/`FORBIDDEN`/`SERVICE_UNAVAILABLE` 统一错误体，覆盖未登记来源 403、scope 越权 403、未知 `kid` 401、禁用身份 401；输出 `identity_token_exchange`/`identity_auth_failed` 结构化审计字段（`req_id/event/result/app_id/api_key_id/principal_id/participant_id/principal_type/provider/issuer/scopes/error_code/duration_ms`）；AccessLog/Recovery/错误响应不记录 header/body/query 凭据；测试插入标记 API Key/token/签名/外部 subject/昵称/头像/展示资料断言日志、审计与响应均不包含 [Req: 受保护接口鉴权与凭据安全; 身份来源扩展与生产安全闸门; IM 运行时、迁移与生产安全基线]
- [x] 5.10 提供受控 app/身份来源/API Key 发放方式（受控 CLI/脚本或管理入口，B1 最小实现）：创建/禁用 app、登记 `app_identity_sources`、生成高熵 API Key（格式 `cairn_ak_<prefix>_<secret>`）并设置允许 scopes；同一 app 支持多把命名 key 轮换/撤销且 `(app_id,name)` 唯一、`status=REVOKED` 与 `revoked_at` 成对；仅保存唯一前缀+SHA-256 哈希、明文只在发放时输出一次；不写进迁移、不在启动时自动 seed、不提交示例真实值；文档记录本地 dev/test 受控发放与调用方式 [Req: 接入平台、身份来源与主体模型; 平台访问令牌换发; IM 运行时、迁移与生产安全基线]
- [ ] 5.11 补齐身份/鉴权测试与证据：按 D5 与测试矩阵实现正例/反例/对抗/补充测试（含真实 PostgreSQL 17 并发换票、同 app 双 key 共享、跨 app 隔离、未登记来源与 scope 越权 403、事务失败注入、token 过期/伪造/`kid` 轮换、生产闸门与脱敏），`go test -race -count=1` 通过；更新第 4 节矩阵为真实测试名、证据表与独立评审报告；核对 [docs/contracts.md](../../../docs/contracts.md) 中平台访问令牌、内部传播头与 401/403 引用 [Req: 接入平台、身份来源与主体模型; 平台访问令牌换发; 受保护接口鉴权与凭据安全; 身份来源扩展与生产安全闸门; IM 纯 Go 契约与测试基线]
- [x] 5.12 更新接入文档与冒烟：在 [docs/development.md](../../../docs/development.md) 记录 app/身份来源/命名 API Key 发放、换票、带平台访问令牌调用、过期重换票与 `AUTH_*` 密钥轮换流程，明确 Cairn 不负责登录、同一平台多后端共享 app 以及 JoyMini 映射（`User.id`→`(joymini,user,id)` HUMAN、`AdminUser.id`→`(joymini,admin,id)` OPERATOR、Bot→`bot` issuer BOT；客户端与管理端后端同属 app `joymini` 使用各自命名 API Key）；在本地 compose/真实 PostgreSQL 17 做 `/health`、`/ready`、换票、受保护路由、禁用/越权/未登记来源拒绝冒烟并记录证据 [Req: 平台访问令牌换发; 受保护接口鉴权与凭据安全; 接入平台、身份来源与主体模型; IM 运行时、迁移与生产安全基线]
