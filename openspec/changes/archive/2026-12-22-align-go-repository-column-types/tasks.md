# Tasks

> 状态：实施、测试与 fresh 独立评审完成（0 Critical / 0 Important / 2 Minor：sha256 记录已补齐；model 直接写入编码覆盖 Minor 延后）；全部任务 `[AI写]`（内部类型对齐与样板重构，关键 SQL/事务 hunk 交人审查）；不触碰 B2 `[人写]` 4.1/4.3/5.1/5.3。未完成的 4.1 `message_repository.go` 已原样恢复并校验 sha256（`8d716ecaed7c3a7114f61c3fa93f52b0ba535aee91c27dce433fddcabc4a66a6`），仍为未完成 `[人写]` 文件，im repository 包在人工完成 4.1 前仍不可编译。

## 1. 文档与规格（先于代码）

- [x] 1.1 `[AI写]` 新建本 change 的 `proposal.md`、`design.md`、`tasks.md` 与 `.openspec.yaml`（`skip_specs: true`）
- [x] 1.2 `[AI写]` 更新 `docs/database.md`、`docs/standards/go-engineering.md`、`docs/architecture.md`、`docs/standards/naming-conventions.md` 的 model 列类型/mapper/SQL cast 规则
- [x] 1.3 `[AI写]` 更新 `docs/changes/README.md` 台账与 `docs/current-task.md`
- [x] 1.4 `[AI写]` 运行文档门禁：`make docs-check`、`make validate-spec`、`openspec validate align-go-repository-column-types --strict`

## 2. 基线隔离与平台标量类型

- [x] 2.1 `[AI写]` 将未跟踪的 `go/internal/modules/im/repository/message_repository.go` 原样移出工作区、记录 sha256；运行基线 `make arch-check`
- [x] 2.2 `[AI写]` `go.mod` 增加 `github.com/google/uuid v1.6.0` 并 `go mod tidy`
- [x] 2.3 `[AI写]` 新增 `database.ParseUUID`（复用 canonical 校验）与单测
- [x] 2.4 `[AI写]` 新增 `database.JSONB`/`database.TextArray`（`sql.Scanner`，不实现 `sql.Valuer`）与单测（NULL、空数组、引号/逗号/转义、NULL 元素、畸形输入不泄漏敏感内容）

## 3. model 与 mapper

- [x] 3.1 `[AI写]` 全部 12 个 `repository/model` 文件改为 UUID/指针/JSONB/TextArray 类型，清理旧注释
- [x] 3.2 `[AI写]` identity/im `mappers.go` 改为裸列投影与显式类型转换；`messageFromModel` 复制 Meta 字节；`apiKeyFromModel` 直接使用 `[]string` 并删除 `decodeScopes`
- [x] 3.3 `[AI写]` 补 mapper 单测（UUID 大小写、可空字段 nil/非 nil、Meta 字节复制、scopes 空数组非 nil）

## 4. 仓储 SQL 清理

- [x] 4.1 `[AI写]` identity 仓储：入口 `ParseUUID`、参数改 UUID、清理 `?::uuid`/`$n::uuid`/投影 cast，保持 `TouchLastUsedAt` 等原有非法输入语义
- [x] 4.2 `[AI写]` im 仓储（不含暂存 4.1 文件）：入口 `ParseUUID`、`unnest` 改 `uuid[]`、清理投影/参数 cast，保持查询/创建/列表原有语义
- [x] 4.3 `[AI写]` 真实 PostgreSQL 17 集成 round-trip 与回归锁定测试（text[]、jsonb、可空列、UUID 大小写、批量 `FindLastMessages`）
- [x] 4.4 `[AI写]` 评估架构门禁是否需补 fixture（记录结论；如已覆盖则只记录）——结论：现有门禁允许 `google/uuid`/`platform/database` 且拒绝跨模块 model，但未拒绝 `repository/model` 导入本模块自身包（如 domain）；已补拒绝规则与正反 fixture

## 5. 集成验收与对抗性反查

### 测试矩阵

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 通过 | 平台/mapper 单测与真实 PostgreSQL 17 `TestRepositoryColumnTypes_IdentityRoundTripAndInvalidUUID`、`TestRepositoryColumnTypes_IMRoundTripAndInvalidUUID`（`go test -race -count=1 ./...` 全通过与 `make test`）；tasks 2.3/2.4/3.3/4.3 |
| 反例 | 通过 | 非法 UUID 各仓储原语义、畸形 JSON/数组扫描报错、架构门禁 model 边界（`TestParseUUID_RejectsNonCanonicalForms`、`TestJSONB_ScanRejectsUnsupportedTypeWithoutLeakingValue`、`TestTextArray_ScanRejectsNullElementsAndMalformedInput`、`TestScanInternalRejectsLayoutViolations` 新增正反 fixture）；tasks 2.3/2.4/3.3/4.1/4.2/4.4 |
| 并发 | 通过 | 现有并发测试与全量 `go test -race -count=1 ./...` 通过；仅列类型/mapper/参数类型调整，无新增共享可变状态 |
| 异常故障 | 通过 | 扫描错误/非法输入语义与真实 PostgreSQL 17 集成回归锁定；缺测试环境仍由既有 helper 显式失败/跳过 |
| 生命周期 | 不适用 | 不改变连接池、事务或进程生命周期；仅列类型与 mapper/SQL 参数 |
| 数据量 | 通过 | 现有 keyset/历史分页/批量最后消息测试回归通过；过滤与索引结构未变 |
| 安全 | 通过 | 扫描错误为通用文案不泄漏敏感值；日志/错误未新增 SQL 参数或正文；反查无生产代码 `pgx`/`pgtype` 泄漏 |

### 动手前三问

1. **并发 100 个会怎样？** 仅改变列类型/mapper/参数类型，不引入共享可变状态；并发相关现有测试以 `-race -count=1` 回归。
2. **数据 10 万条会怎样？** 不改变过滤、分页、keyset、批量查询结构与索引使用；仅去掉投影/参数 cast。
3. **进程被 kill 会怎样？** 不改变事务边界、提交/回滚或持久化状态；未提交事务仍由 PostgreSQL 连接断开回滚。

### 跨层时序三问

1. **谁必须先于谁？** 先文档与规格，再平台标量类型与 model，再 mapper，再仓储 SQL，最后集成测试与门禁；结束时恢复 4.1 文件并校验 sha256。
2. **一个成功、一个失败会怎样？** 仓储事务边界与错误翻译不变；invalid UUID 在进入 SQL 前按各方法原语义返回，写入失败仍整体回滚。
3. **两者之间进程被 kill 会留下什么状态？** 无新增双写/缓存/后台任务；仅可能有未提交事务由数据库连接断开回滚。

### 证据表

| 需求/风险 | 证据（测试名或命令） | 最近结果 | 谁验的 |
|---|---|---|---|
| 文档与规格先行（1.x） | `make docs-check`、`make validate-spec`、`openspec validate align-go-repository-column-types --strict` | 全部通过：`docs-check: OK`；所有 change valid；本 change `valid` | AI + fresh 独立评审复验 |
| 平台标量与 canonical UUID（2.x） | `TestParseUUID_AcceptsCanonicalUppercaseAndLowercase`、`TestParseUUID_RejectsNonCanonicalForms`、`TestJSONB_ScanHandlesSupportedSourcesAndCopiesBytes`、`TestJSONB_ScanRejectsUnsupportedTypeWithoutLeakingValue`、`TestTextArray_ScanParsesPostgreSQLTextFormat`、`TestTextArray_ScanRejectsNullElementsAndMalformedInput` | `go test -race -count=1 ./...` 全部 ok（`platform/database 3.860s`） | AI + fresh 独立评审复验 |
| model 与 mapper 转换（3.x） | identity/im mapper 单测（UUID/可空/Meta 复制/scopes 非 nil/裸列投影） | `go test -race -count=1 ./...` 全部 ok（`identity/repository 5.346s`、`im/repository 3.995s`） | AI + fresh 独立评审复验 |
| 仓储 SQL 清理与行为保持（4.1/4.2） | `go test -race -count=1 ./...`；反查 `rg -n '::text|::uuid|array_to_json|meta::text|COALESCE\(' go/internal/modules/identity/repository go/internal/modules/im/repository` | 全部 ok；剩余仅为注释说明的必要业务表达式（`GREATEST(COALESCE(...))`、`COALESCE(k.revoked_at, $3)`）与 `unnest($2::uuid[])` 参数声明，投影与参数 cast 已清理 | AI + fresh 独立评审复验 |
| 真实 PostgreSQL 17 round-trip 与回归（4.3） | `TestRepositoryColumnTypes_IdentityRoundTripAndInvalidUUID`、`TestRepositoryColumnTypes_IMRoundTripAndInvalidUUID` | `go test -race -count=1 ./...` 全部 ok（`go/test/integration 8.310s`）；评审复跑两个测试无 skip 通过；覆盖 text[]、jsonb、可空列、UUID 大小写、批量 `FindLastMessages` 与非法 UUID 原语义 | AI + fresh 独立评审复验 |
| 反查与门禁（4.4） | `rg -n 'pgtype|jackc/pgx' go/internal/modules`、`make arch-check`、`TestScanInternalRejectsLayoutViolations`、`TestScanInternalAllowsTargetLayoutAndAdapters`、`git diff --check` | `rg` 仅命中 identity domain 既有架构禁用测试，无生产泄漏；`make arch-check` ok（`go/test/architecture 1.345s`）；新增 model 导入本模块包拒绝规则与正反 fixture；`git diff --check` 无输出 | AI + fresh 独立评审复验 |
| 4.1 暂存文件原样恢复（D3） | 移出前与恢复后 `sha256sum`、`git status --short` | 两次均为 `8d716ecaed7c3a7114f61c3fa93f52b0ba535aee91c27dce433fddcabc4a66a6`；仍为原未跟踪文件、无 diff；恢复内容未改 | AI 自查（独立评审确认评审期间未改动/未恢复该文件） |

## 6. 独立评审记录

- 2026-12-22：fresh 独立评审子代理（只读；输入验收标准、diff 与风险表）结论：**0 Critical / 0 Important / 2 Minor**。
- Minor 1：`openspec/changes/align-go-repository-column-types/tasks.md:14` | Minor | 恢复 4.1 文件时无法从 change 文档核对移出前 sha256 | 无法独立证明逐字节一致 —— 已补录移出前/恢复后 sha256 到证据表并验证一致。
- Minor 2：`go/test/integration/repository_column_types_test.go:208` | Minor | 未来仓储通过 GORM `Create(model)` 写 `database.JSONB`/`database.TextArray` 字段 | 当前集成测试以 Raw/Exec 写入与 scanner 读取为主，未回归自定义类型直接 model 写入编码 —— 延后；当前生产 `api_keys.scopes` 与 `messages.meta` 均走 Raw/Exec 参数写入，无现有缺陷。
- 评审复验（评审子代理执行）：`make docs-check`、`make validate-spec`、`openspec validate align-go-repository-column-types --strict`、`make arch-check`、`git diff --check` 通过；source `.env` 后 `make test`（`go test -race -count=1 ./...`，含真实 PostgreSQL 17 集成）全部 ok；`TestRepositoryColumnTypes_*` 单独 verbose 运行 PASS；`gofmt -l` 干净；反查无投影 cast 与生产 `pgx`/`pgtype` 泄漏；12 个 model 与迁移列类型一致；未触碰 B2 `[人写]` 文件与 migrations，4.1 文件不在评审 diff 内。
