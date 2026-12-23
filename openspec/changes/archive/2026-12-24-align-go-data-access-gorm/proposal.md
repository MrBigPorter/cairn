# Proposal: align-go-data-access-gorm

## Why

[ADR 0000](../../../../docs/adr/0000-tech-stack.md) 与 [database.md](../../../../docs/database.md) 声明 Go 常规 CRUD 用 GORM v2、复杂 SQL 用 pgx v5；但 `go/go.mod` 没有 GORM，B1 `repository/identity` 与 B2 `repository/im` 的业务 SQL、事务、SchemaProbe、CLI 装配与集成测试全部直接依赖 `pgx`。这是实现与声明技术栈的漂移，不是有意选型。

用户已确认要**全面改用 GORM**：GORM 足够覆盖当前与规划的复杂查询（参数化 `Raw`/`Exec`/`Clauses`、CTE、`unnest`、窗口函数、JSONB、`FOR UPDATE`/`SKIP LOCKED`），不保留“部分仓储/部分事务继续走 pgx”的双路径。pgx 只作为平台连接池与 GORM 驱动实现细节存在，不能暴露给仓储、service、CLI 或测试作为业务 SQL API。

## What Changes

- 修订 ADR 0000 与现行文档的数据访问口径：GORM 是唯一业务 SQL/事务 API；复杂 SQL 用同一 GORM 事务句柄内的参数化 Raw SQL；pgx 仅位于 `internal/platform/database` 的连接池/驱动实现内部；生产禁用 AutoMigrate。
- 在 `internal/platform/database` 提供统一 GORM 入口与事务管理；删除 `Executor`/`ExecutorFromContext`/pgx 版 `TxManager`/`NewPool` 等直接暴露路径；`SchemaProbe` 查询改走 GORM。
- 为 `repository/identity` 与 `repository/im` 补齐 DB model 包（显式表名、列标签、零关联/hook）与显式 domain mapper；所有仓储注入 `*gorm.DB`，简单 CRUD 用模型，复杂 SQL 用参数化 Raw/Exec；错误翻译改 `gorm.ErrRecordNotFound` 与 SQLSTATE。
- `cmd/gateway`、`cmd/identityctl` 与所有集成测试 helper/夹具/断言统一走 GORM；迁移仍由 golang-migrate 执行。
- 扩展 `go/test/architecture` 遗留白名单，允许 `gateway/repository/{identity,im}/model` 并加反例自测；`repository/model` 只放 DB 行/GORM record，仅 repository 导入。
- B2 尚未实现的 `[人写]` 任务 4.1/4.3 只更新设计口径为 GORM 事务内参数化 Raw SQL/锁/序列，保持 `[人写]` 与未勾选，不代写实现。

## Capabilities

### New Capabilities

（无。本 change 是数据访问实现与文档口径归一，不改变对外 HTTP/领域行为；`skip_specs: true`。）

### Modified Capabilities

（无。）

## Non-Goals

- 不改数据库表结构、迁移文件、运行时授权或错误契约。
- 不改 domain/service/handler 的业务语义与既有 HTTP 行为。
- 不新增功能（如租约、向量检索、outbox），不实现 B2 `[人写]` 4.1/4.3、5.1/5.3。
- 不为未来 pgx 独占特性（`CopyFrom`、原生 `pgx.Batch`、`LISTEN/NOTIFY`）预留后门；未来确需时另立变更与 ADR 修订。
- 不改写已归档 change 的历史文档；由本次 ADR 修订说明覆盖旧口径。

## Impact

- `docs/`：`adr/0000-tech-stack.md`、`database.md`、`architecture.md`、`roadmap.md`、`standards/go-engineering.md`、`standards/testing-standards.md`、`changes/README.md`、`current-task.md`。
- `openspec/changes/archive/2026-12-24-add-im-messaging/{design,tasks}.md` 数据访问口径同步。
- `go/go.mod`/`go.sum`：新增 `gorm.io/gorm`、`gorm.io/driver/postgres`。
- `go/internal/platform/database/`、`go/internal/gateway/repository/{identity,im}/`（含新增 `model/`）、`go/cmd/{gateway,identityctl}/main.go`、`go/test/architecture/`、`go/test/integration/`。
