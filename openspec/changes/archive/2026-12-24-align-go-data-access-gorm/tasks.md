# Tasks

> 状态：实施完成；fresh 独立评审无 Critical / Important，3 项 Minor 已收尾；待归档。全部任务 `[AI写]`（数据访问基础设施与样板迁移，关键事务/错误映射 hunk 交人审查）；不触碰 B2 `[人写]` 4.1/4.3、5.1/5.3。

## 1. 规格与基线文档

- [x] 1.1 `[AI写]` 新建本 change 文档与 `docs/changes/README.md` 台账行
- [x] 1.2 `[AI写]` 修订 `docs/adr/0000-tech-stack.md`、`docs/database.md`、`docs/standards/go-engineering.md`、`docs/standards/testing-standards.md`、`docs/architecture.md`、`docs/roadmap.md` 的数据访问口径
- [x] 1.3 `[AI写]` 更新 `openspec/changes/archive/2026-12-24-add-im-messaging/{design,tasks}.md` 为 GORM 口径并保留 `[人写]` 未完成状态

## 2. 平台层 GORM 入口与事务

- [x] 2.1 `[AI写]` `go.mod` 增加 GORM v2 与 postgres 驱动并 tidy
- [x] 2.2 `[AI写]` 实现 `database.Open`（内部 pgxpool + stdlib + GORM、连接参数、SkipDefaultTransaction、静默 logger、幂等关闭顺序），删除旧 `NewPool`
- [x] 2.3 `[AI写]` 实现 GORM `WithinTransaction`/`FromContext`/`SQLState`，删除 `Executor`、`ExecutorFromContext`、旧 `TxManager`/`NewTxManager`
- [x] 2.4 `[AI写]` `SchemaProbe` 改为 GORM 查询并保持原错误语义
- [x] 2.5 `[AI写]` 更新 `cmd/gateway`、`cmd/identityctl` 装配与关闭顺序
- [x] 2.6 `[AI写]` 平台单测与真实 PostgreSQL 17 事务/生命周期/日志脱敏测试

## 3. 仓储与 model

- [x] 3.1 `[AI写]` 新增 `repository/identity/model/*` 与 `repository/im/model/*`，显式表名/列标签/零关联
- [x] 3.2 `[AI写]` 迁移 identity 全部仓储与 Transactor 到 GORM + 模型/Raw，错误翻译不依赖 pgx
- [x] 3.3 `[AI写]` 迁移 im 全部仓储、mappers 与 Transactor 到 GORM + 模型/Raw，保持 4.2/4.4 行为
- [x] 3.4 `[AI写]` 清理业务仓储/事务中的直接 pgx 引用与旧 Executor 分支

## 4. 架构门禁与测试

- [x] 4.1 `[AI写]` 扩展 `go/test/architecture` 允许 `repository/{identity,im}/model` 并补正反例测试
- [x] 4.2 `[AI写]` 更新 `test/integration` 全部 helper/测试到 GORM（迁移仍用 golang-migrate），补事务/回滚/嵌套/取消/错误翻译/脱敏/关闭顺序/缺环境显式失败测试
- [x] 4.3 `[AI写]` 全仓反查无 pgx 业务路径、无 AutoMigrate、无 SQL 参数日志泄露、文档无旧口径

## 5. 集成验收与对抗性反查

### 测试矩阵

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | `cd go && go test -race -count=1 ./...`（带 `TEST_DATABASE_URL`）覆盖 identity/im 仓储与平台事务；tasks 3.2/3.3/4.2 |
| 反例 | 覆盖 | 现有身份/会话/消息非法输入与 `gorm.ErrRecordNotFound`/SQLSTATE 映射测试；架构门禁 model 目录反例；tasks 4.1/4.2 |
| 并发 | 覆盖 | 现有并发换票/批量创建测试与 `-race -count=1`；tasks 4.2 |
| 异常故障 | 覆盖 | 事务提交/回滚/panic、ctx 取消、关闭后查询、`TEST_DATABASE_URL` 缺失显式失败测试；tasks 2.6/4.2 |
| 生命周期 | 覆盖 | `database.Open` 幂等关闭与先 GORM/sql.DB 后 pool 顺序测试、gateway/identityctl 关闭装配；tasks 2.2/2.6/2.5 |
| 数据量 | 覆盖 | 现有 keyset 列表、历史分页、批量最后消息与 `unnest` 测试在 GORM 下回归；tasks 3.3/4.2 |
| 安全 | 覆盖 | 静默 GORM logger 断言无 SQL 参数/正文泄露；连接错误 URL/密钥脱敏；架构门禁 model import 边界；tasks 2.6/4.1 |

### 动手前三问

1. **并发 100 个会怎样？** 事务继续由 pgxpool 控制最大连接；GORM 无全局状态，`*gorm.DB` 只读复用并按请求 ctx 派生；并以 `-race -count=1` 跑现有并发测试。
2. **数据 10 万条会怎样？** 不改变 SQL 过滤、keyset、分页与批量查询结构；模型不做全表加载，复杂查询保留分页与显式列投影。
3. **进程被 kill 会怎样？** 未提交事务由 PostgreSQL 连接关闭回滚；`closeFn` 顺序先释放 GORM/sql.DB 借用连接再关闭 pool，由生命周期测试验证；kill -9 依赖数据库端连接回收，无新增持久化状态。

### 跨层时序三问

1. **谁必须先于谁？** 先文档/规格，再平台 GORM 入口与 model，再仓储迁移，再测试与门禁；关闭时 sql.DB 必须先于 pgxpool。
2. **一个成功、一个失败会怎样？** 事务回调失败必回滚且错误原样返回；提交失败包装 `ErrDatabaseUnavailable`；回滚失败不覆盖原错误；模型与 Raw 同事务失败整体回滚。
3. **两者之间进程被 kill 会留下什么状态？** 仅可能有未提交事务，由数据库在连接断开时回滚；无额外双写/缓存/后台任务。

### 证据表

| 需求/风险 | 证据（测试名或命令） | 最近结果 | 谁验的 |
|---|---|---|---|
| GORM 平台入口与事务/关闭/脱敏（2.x） | `TestOpen_RejectsInvalidURLWithoutLeakingCredentials`、`TestOpen_ReturnsLazyGORMHandleWithSilentLoggerAndNoDefaultTransaction`、`TestNewCloser_ClosesInOrderAndIsIdempotent`、`TestSQLState_ReadsSQLStateWithoutDriverDependency`、`TestWithinTransaction_NilDBIsUnavailable`、`TestFromContext_NilFallbackReturnsNil`、`TestGormLogger_DoesNotLogSensitiveSQLParameters`、`TestDatabaseOpen_CloseIsIdempotentAndQueriesFailAfterClose` | 2026-12-22：`go test -race -count=1 ./...` 全量通过（26 ok，2 无测试文件包）；平台层 `Open` 懒连接、静默 logger、`SkipDefaultTransaction`、SQLSTATE 接口识别、幂等关闭顺序与真实 PG17 日志脱敏均通过；`database.Open`/`SchemaProbe` 查询未再直接使用 pgxpool | AI 运行；fresh 独立评审已核对 |
| 仓储/model 迁移与事务一致性（3.x） | `TestGormTransaction_ModelAndRawShareTransaction`、`TestGormTransaction_RollsBackModelAndRawTogether`、`TestGormTransaction_NestedJoinsOuterTransaction`、`TestGormTransaction_PanicRollsBackAndRepanics`、`TestGormTransaction_CanceledContextPropagatesAndRollsBack`、`TestGormErrorTranslation_RecordNotFoundAndSQLState`、`TestTransactor_MapsDatabaseUnavailableWithoutLeakingCause`、`TestTransactor_PassesThroughCallbackDomainErrorWithoutMapping`、`TestTransactor_RejectsNilDB`（identity/im） | 2026-12-22：identity/im 全部仓储与 Transactor 改注入 `*gorm.DB` 并补齐 model 包；模型 CRUD 与 Raw SQL 同事务可见、失败整体回滚、嵌套加入、panic 重抛与回滚、ctx 取消传导、`gorm.ErrRecordNotFound`/SQLSTATE 翻译与错误脱敏通过；原 identity/im 仓储集成测试在 GORM 下全量回归通过 | AI 运行；fresh 独立评审已核对 |
| 架构门禁与 model 边界（4.1） | `TestScanInternalAllowsTargetLayoutAndAdapters`（迁移后更名，原 `TestScanInternalAllowsLegacyRepositoryModels`）、`TestInternalLayoutPasses`、`make arch-check` | 2026-12-22：`go/test/architecture` 允许 `gateway/repository/{identity,im}/model`（迁移后对应 `modules/{identity,im}/repository/model`），拒绝 handler/service/跨模块导入 model 与 model 互导；`go test -race -count=1 ./test/architecture` 与 `make arch-check` 通过 | AI 运行；fresh 独立评审已核对 |
| 反查与文档口径（4.3） | `rg` 反查业务 Go 代码无 `pgxpool`/`pgx.Tx`/`pgx.Rows`/`pgx.ErrNoRows`/`ExecutorFromContext`/`NewTxManager`/`NewPool`/`database.Executor`/`AutoMigrate`（仅 `internal/platform/database/postgres.go` 保留内部 `pgxpool`/stdlib 适配）；`make docs-check`、`make validate-spec`、`openspec validate align-go-data-access-gorm --strict`、`openspec validate add-im-messaging --strict`、`git diff --check` | 2026-12-22：全部通过；ADR/现行文档与活跃 change 统一 GORM v2 为唯一业务 SQL/事务 API，pgx 仅平台驱动/连接池细节；B2 `[人写]` 4.1/4.3/5.1/5.3 保持未勾选且未代写 | AI 运行；fresh 独立评审已核对 |
| 缺环境与回归 | `TestRequireTestDatabaseURL_ExplicitlyFailsWhenUnset`、`go test -race -count=1 ./...`（带 `TEST_DATABASE_URL`） | 2026-12-22：缺 `TEST_DATABASE_URL` 时 helper 显式返回错误（`make test` 仍硬失败）；全量 26 包 ok（2 包无测试文件） | AI 运行；fresh 独立评审已核对 |

## 6. 独立评审记录

- 2026-12-22：fresh 独立评审结论：无 Critical / Important；3 项 Minor：
  1. 仓储方法重复句柄解析、nil 检查与 `gorm.ErrRecordNotFound` 判断 → 已在 `harden-go-runtime-encapsulation` 通过 `database.Resolve`/`IsNotFound` 与各仓储私有 `base` 收敛。
  2. `conversation_creation_repository.go` UUID 大小写不一致导致去重/OWNER 判断偏差 → 已统一规范化为小写并补测试。
  3. 事务提交/回滚失败测试缺失，且 `add-im-messaging/tasks.md` 存在不存在的测试名证据 → 已补 commit/rollback 失败测试并修正证据名。
