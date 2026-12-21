# Design: align-go-data-access-gorm

## 要做什么

- 所有 gateway 业务 SQL、事务、仓储装配与测试夹具统一走 GORM v2，停用直接 pgx 业务路径。
- 平台层隐藏 `pgxpool`，经 `pgx/v5/stdlib.OpenDBFromPool` + `gorm.io/driver/postgres` 取得 `*gorm.DB`；连接配置、运行时参数与关闭顺序保持显式。
- 补齐 `repository/{identity,im}/model`，简单读取/写入用 GORM 模型与显式列投影，复杂查询用 GORM 参数化 Raw/Exec/Clauses。
- 停用 AutoMigrate、隐式关联写入与 GORM 默认事务；关闭 GORM SQL 参数日志避免消息正文/PII 泄漏。
- 文档、OpenSpec、架构门禁与测试同步更新；B2 `[人写]` 4.1/4.3 仅改设计口径，不实现。

## 不做什么

- 不改表结构、迁移 SQL、授权、HTTP 契约、错误码与业务状态机。
- 不放宽测试或保留 pgx 兼容层；不新增对外可用的 `NewPool`/`Executor`。
- 不实现 B2 核心发送/单聊 SQL，不改 `[人写]` 标注。

## 核心分工

本 change 为数据访问基础设施与样板迁移（L1/L2 混合），全部实现任务为 `[AI写]`，关键事务/错误映射 hunk 交人审查；B2 `[人写]` 任务不触碰。

## D1 平台层只有一套 GORM 入口

`internal/platform/database.Open(cfg, serviceName)` 在内部解析配置、构造 `pgxpool`、以 `stdlib.OpenDBFromPool` 包装为 `*sql.DB`，再交给 `gorm.postgres.New(postgres.Config{Conn: sqlDB, DisableAutomaticPing: true})` 与 `gorm.Open`。返回 `(*gorm.DB, closeFn, error)`；`closeFn` 先关闭 GORM 持有的 `sql.DB`（释放借用连接），再关闭 `pgxpool`，且幂等。

- `gorm.Config{SkipDefaultTransaction: true, DisableForeignKeyConstraintWhenMigrating: true, Logger: silentLogger}`；不注册 AutoMigrate。
- GORM 仅负责 SQL 构造与事务，驱动仍是 pgx stdlib；pgx 类型不离开平台包。
- 失败错误仅返回脱敏 sentinel/包装（`ErrDatabaseUnavailable`、`database: invalid connection configuration` 等），不回显 URL/密钥/驱动细节。

## D2 GORM 事务语义

`WithinTransaction(ctx, db, fn)`：

- 若 ctx 已携带事务句柄则直接加入，不开启嵌套事务；否则 `db.WithContext(ctx).Begin()`。
- 回调成功才 `Commit`；回调返回错误、panic 或提交失败均回滚（回滚错误不覆盖原错误）；panic 原样重抛。
- Begin/Commit 失败包装为 `ErrDatabaseUnavailable`（不泄露底层 cause）；回调领域错误原样返回，由各模块 Transactor 映射。
- `FromContext(ctx, db)` 返回 ctx 中事务句柄或绑定 ctx 的 fallback `db`；仓储不得自行 Begin/Commit。
- 事务内 GORM 模型 CRUD 与 Raw SQL 使用同一连接/事务，互相可见；失败整体回滚。

## D3 模型与仓储

- `model` 包只含 DB 行结构：显式 `TableName()`、`gorm` 列标签/主键、零关联、零 hook、零业务方法；只由本模块 repository 导入。
- UUID 列以 `id::text` 投影到模型字符串字段或经显式 SQL 读取，避免数据库/sql 驱动扫描 UUID 到 string 的差异；写入使用参数化值，必要时 `RETURNING id::text`。
- 简单查询/创建/更新使用 GORM 模型与明确列；`GREATEST` 等表达式更新用参数化 `Exec`/`UpdateColumn`；复杂 SQL 保留原语义，改为 GORM `Raw`/`Exec` 参数化查询。
- 错误翻译：`errors.Is(err, gorm.ErrRecordNotFound)` 映射不存在；`database.SQLState(err)` 通过 `interface{ SQLState() string }` 识别唯一键/外键/CHECK/无效输入，不直接 import pgx；未知 DB 错误统一映射现有领域 sentinel 且隐藏 cause。
- 不拼接 SQL 字符串，不使用 `SELECT *`。

## D4 架构门禁与文档

- `go/test/architecture` 遗留白名单加入 `gateway/repository/identity/model`、`gateway/repository/im/model`，规则仍限制 model 仅被同模块 repository 导入；反例测试覆盖未登记目录与跨层导入。
- ADR 0000 加 2026-12-22 修订记录；`database.md`、`go-engineering.md`、`testing-standards.md`、`architecture.md`、`roadmap.md` 统一为“GORM 唯一业务 SQL/事务 API，pgx 仅平台驱动/连接池细节”；归档 change 不改写。

## 风险与约束

| 风险 | 约束 |
|---|---|
| GORM 默认事务/关联写入带来隐式行为 | `SkipDefaultTransaction: true`；模型零关联；显式 Begin/Commit |
| SQL 参数（消息正文/PII）进日志 | 静默 logger；测试断言日志无敏感值 |
| 关闭顺序错误导致连接泄漏或 panic | closeFn 先 `sql.DB.Close` 再 `pool.Close`，生命周期测试验证；main 统一管理 |
| GORM Raw 占位符/数组/扫描差异改变 SQL 语义 | 现有 identity/im 集成测试全量回归；逐条核查 `unnest`、keyset、分页与 RETURNING |
| 错误包装变化导致领域映射失效 | 显式 `errors.Is`/SQLSTATE 测试与现有 service 错误测试；不回显 cause |
| 旧 pgx 路径残留 | 全仓 grep 反查 + 架构门禁 + 删除旧 API；测试中仅允许迁移维护/无业务 SQL 的明确例外（如有则记录） |

## 测试策略

- 平台单测：无效配置脱敏、nil 句柄不可用、关闭幂等与顺序；真实 PostgreSQL 17 集成测试覆盖事务提交/回滚/嵌套加入/panic/ctx 取消/模型与 Raw 同事务可见/错误翻译/日志脱敏/TEST_DATABASE_URL 缺失显式失败。
- 现有 identity/im 集成测试全部改走 GORM 后保持通过；并发用 `-race -count=1`。
- 架构门禁补 model 白名单正反例；文档门禁、OpenSpec strict、`git diff --check`。
