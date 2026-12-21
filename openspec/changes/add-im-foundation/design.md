# Design

> 部分细化：环境、运行时、数据库与测试基线已按 IM 总设计第 2 章与 [docs/environment.md](../../../docs/environment.md) 补充；身份模型、鉴权细节与风险表仍待 B1 对应设计章节确认后补全，确认前不进入实现。

## Context

- 变更范围与导航见 [proposal.md](proposal.md)；行为骨架见 [specs/im-foundation/spec.md](specs/im-foundation/spec.md)。
- 共享约束见 IM 总设计第 1 章：[../add-im-core/design.md](../add-im-core/design.md)。
- IM 首版为纯 Go；Go 是唯一外部入口与数据写者；不修改、不启动 Python 服务。

## Goals / Non-Goals

**Goals**

- 待设计章节确认：身份模型、鉴权边界、运行时与迁移基线的可测试设计。

**Non-Goals**

- 待设计章节确认：本阶段不做 B2–B7 的业务能力；不做 Python 集成、前端与运营后台。

## Decisions

### D1 目录与分层映射（环境与运行时部分已细化；身份与鉴权待补）

- `go/cmd/gateway/main.go`：composition root，只负责信号处理、配置/日志/连接池/HTTP server 装配与退出码；启动顺序为配置加载校验 → 日志 → 数据库与依赖装配 → 监听 → 优雅退出。
- `go/internal/platform/{config,logging,database,version}/`：强类型配置与 Viper 显式 `BindEnv`、结构化日志与脱敏、PostgreSQL 连接池与迁移版本检查、版本信息；不承载 IM 业务。
- `go/internal/gateway/handler/health_handler.go`：`/health`、`/ready` 协议入口，只调用就绪探针并编码响应；不写业务分支或 SQL。HTTP 层使用 Gin：`gin.New()` 在 `server.go` 单一位置按固定顺序 `router.Use(...)` 注册中间件，`internal/platform/httpx` 负责 release 模式、严格路由、未知字段拒绝、统一 404/405 与 `BindJSON[T]` 校验映射；底层 `http.Server` 四类超时与优雅关闭不变，`apperror` 不依赖 Gin。
- `go/internal/gateway/{service,domain,repository,client}/`：B1 后续身份/鉴权用例与 IM 仓储的固定落点；本阶段不提前塞入未确认的身份表、冒险的业务规则或 SQL。
- `go/migrations/gateway/`：gateway 数据库迁移唯一目录；迁移由独立迁移入口使用迁移角色执行，运行时 gateway 只校验 schema 版本。
- 依赖方向固定为 `handler → service → domain ← repository/infrastructure`；domain 不依赖框架、DB 与 IO；IM 代码不得 import 未来 AI/Python 模块。

### D2 数据所有权与迁移（环境基线已细化；身份表结构待补）

- IM 归属 `gateway`：PostgreSQL 17 数据库 `cairn_gateway`，迁移目录 `go/migrations/gateway/`；IM 表集由 IM 模块独占，其他模块不得直接读写或跨表 JOIN；未来 AI 不持有该库凭据。
- 角色分离：`cairn_migrator` 负责迁移/DDL（owner），`cairn_runtime` 仅拥有必要 DML/序列权限、无 DDL、非超级用户；运行时禁止 GORM AutoMigrate 与其他隐式 DDL。
- 迁移前置于服务启动，使用 `GATEWAY_MIGRATION_DATABASE_URL`，仅迁移步骤读取；运行时只使用 `GATEWAY_DATABASE_URL`。迁移文件合并后不可修改，采用 forward-only + expand-contract；破坏性变更需备份/恢复点和独立评审，细节沿用 [database.md](../../../docs/database.md) §2。
- 启动校验：配置合法后建立带超时/池上限的连接池，检查数据库连接、schema 版本与 dirty 状态；IM profile 不要求 pgvector/`pg_textsearch` 等扩展，仅在启用对应能力的 profile 中检查扩展。版本不匹配、dirty 或连接失败时不进入就绪，`/ready` 返回 503 且不执行写副作用。
- `/health` 仅报告进程存活；`/ready` 检查当前 profile 的数据库连接、迁移版本/dirty 与必要配置，不检查未启用的 AI/工具/RAG 依赖；响应不暴露 DSN、凭据或堆栈。

### D3 错误翻译与日志脱敏（待身份/鉴权设计章节确认）

待填写：身份与鉴权错误到统一错误码的翻译点、审计字段、日志字段与脱敏点；通用错误体与日志格式仍以 [contracts.md](../../../docs/contracts.md) 和 [standards/go-engineering.md](../../../docs/standards/go-engineering.md) 为准。

### D4 环境行为与生产安全闸门（已按 IM 总设计第 2 章细化）

- `APP_ENV` 只控制 `dev`/`test`/`staging`/`prod` 的安全严格度；部署 `im` profile 只启动 Go `gateway` + PostgreSQL 17，不启动、不构建、不依赖 Python、LLM/embedding、models、R2、toolservice、ragservice、Redis/MQ。
- 配置在 composition root 一次性强类型加载；优先级为默认值 < 非密钥可选文件 < 本地开发 `.env` < 进程环境；生产密钥只从环境/受控注入读取；错误聚合 fail-fast。测试直接注入配置，不依赖进程环境。
- 命名空间：通用 `APP_ENV`/`SERVICE_NAME`/`VERSION`/`LOG_LEVEL`；进程 `GATEWAY_*`（`GATEWAY_HTTP_ADDR`、`GATEWAY_DATABASE_URL`、`GATEWAY_MIGRATION_DATABASE_URL`、`GATEWAY_SHUTDOWN_TIMEOUT_SECONDS` 等）；IM 能力仅预留 `IM_*` 资源参数。完整变量表与默认值以 [docs/environment.md](../../../docs/environment.md) 为准，不在此复制。
- IM-only 模式下未启用的 `AGENT_BASE_URL`、`TOOL_SERVICE_BASE_URL`、`RAG_SERVICE_BASE_URL` 等 AI 上游不是必填项，不参与 `/ready`；模型 API key 不注入 gateway，数据库凭据不注入 Python；能力开关存数据库能力策略（B3），不得用环境变量覆盖。
- `APP_ENV=prod` 安全闸门：禁止 mock、debug 与弱密钥；缺失或非法必填配置启动失败并输出不含密钥的错误摘要；镜像固定 tag/digest、非 root；日志与错误响应不泄露 DSN、密码、token、完整消息正文或堆栈；迁移前备份、禁止 seed/reset；仅受控入口暴露 gateway，数据库不直接对外。

### D5 测试计划（环境基线部分已细化；身份/鉴权测试待补）

- **四类测试场景**：
  - 正面：合法 dev/prod 配置加载通过；`/health` 返回 200；数据库可用且迁移版本匹配时 `/ready` 返回 200；SIGTERM 在超时预算内优雅退出；配置注入不依赖进程环境。
  - 反面：缺失/非法配置一次聚合报错并非零退出；数据库不可用、迁移未完成/版本不匹配或 dirty 时 `/ready` 返回 503 且不执行副作用；`APP_ENV=prod` 遇 mock/debug/弱密钥/缺必填项启动失败；日志与错误响应不含标记密钥、DSN 或堆栈。
  - 对抗：非法 URL/负数或冲突超时预算、未知配置键、边界短密钥、并发读取 `/ready`、退出超时/在途请求关闭路径；验证只影响错误报告与安全状态，不泄漏内部细节。
  - 补充：测试强制纯 Go 运行，不启动 Python；handler 测试注入就绪探针替身；仓储/迁移集成测试使用同源 PostgreSQL 17 容器或 `TEST_DATABASE_URL` 和正式迁移，数据库不可用时显式失败；禁止包级共享可变 fixture，测试自备数据与清理。
- **测试替身**：HTTP handler 用可编程 readiness 探针；时钟/超时用可注入时钟或短超时配置；数据库集成测试使用真实 PostgreSQL 17（`dev/test` 合成账号），不以内存库替代约束/迁移测试；身份提供方 mock 仅待 B1 鉴权设计确定后补充。
- **不测项与原因**：完整身份/鉴权、会话/消息与能力策略行为待 B2–B7 规格与测试计划覆盖；前端、对象存储、RTC/语音（B7）不在环境基线范围；Python/AI 集成测试不属于 IM 首版纯 Go 测试，跨服务契约测试另立范围。

## Risks

- 待设计章节确认：并发/数据量/生命周期/安全/跨层时序风险表。

## Open Questions

- 待设计章节确认（沿用总设计 Open Questions，当前不新增结论）。
