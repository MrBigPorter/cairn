# Tasks

> 状态：已归档（2026-12-22）；实施完成，独立评审 findings 已全部修复并复验；本 change 只涉及规则文档、不变行为文件重排与架构测试。所有实现任务为 `[AI写]`，完成后按独立评审协议复核。

## 1. 规则收敛

- [x] 1.1 `[AI写]` 更新 `docs/standards/go-engineering.md`、`docs/architecture.md` 与 `openspec/changes/archive/2026-12-24-add-im-messaging/design.md`，明确过渡期遗留路径白名单与迁移时一次整体搬迁
- [x] 1.2 `[AI写]` 更新 `docs/standards/naming-conventions.md`、`docs/standards/development-loop.md`、根 `CLAUDE.md`，明确 domain 泛名文件禁令、测试配对规则、架构门禁红线与 B1 精确路径基线例外

## 2. domain/im 重排

- [x] 2.1 `[AI写]` 将 `go/internal/gateway/domain/im` 源文件按聚合/概念重排为 `conversation.go`、`conversation_member.go`、`conversation_sequence.go`、`message.go`、`idempotency.go`、`errors.go`、`ports.go`、`participant.go`，保持导出符号与行为不变
- [x] 2.2 `[AI写]` 拆分测试为对应 `<source>_test.go`，删除 `types_test.go` 与旧泛名文件

## 3. 全仓架构门禁

- [x] 3.1 `[AI写]` 新增 `go/test/architecture` 检查 domain import 边界、泛名文件、测试配对、路径白名单
- [x] 3.2 `[AI写]` 为扫描函数补充 `t.TempDir()` 违规 fixture 反例测试，并验证每条规则会失败
- [x] 3.3 `[AI写]` 在 `Makefile` 增加 `arch-check` 目标与 help，确认 `make test` / `make test-go` 通过 `go test ./...` 覆盖

## 4. 集成验收与对抗性反查

### 测试矩阵

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | 现有 `domain/im` 全部测试在文件重排后通过；`go test -race -count=1 ./test/architecture` 对当前仓库、目标目录结构与 B1 基线例外 fixture 通过（`TestInternalLayoutPasses`、`TestScanInternalAllowsTargetLayout`、`TestScanInternalAllowsGrandfatheredIdentityBaselineOnly`） |
| 反例 | 覆盖 | `t.TempDir()` fixture 覆盖泛名文件、孤儿测试、跨 domain/非标准库 import、白名单外目录、泛名目录段、identity 新增泛名文件及基线旁泛名测试、legacy 与 target 同模块并存、无 Go 文件的禁止目录、容器目录直放 Go 文件，断言违规包含具体路径（`TestScanInternalRejectsDomainViolations`） |
| 并发 | 不适用 | 本 change 无并发运行时逻辑；测试扫描只读文件系统，使用 `-race -count=1` 运行 |
| 异常故障 | 覆盖 | 缺失根目录返回错误（`TestScanInternalMissingRootReturnsError`）；Go 解析错误向上传播（`TestScanInternalPropagatesParseError`）；反例断言违规消息含具体文件或目录路径 |
| 生命周期 | 不适用 | 无进程、连接或后台 worker 变更 |
| 数据量 | 不适用 | 仅扫描有限 Go 文件树，不涉及表、分页或大数据集 |
| 安全 | 覆盖 | domain 非标准库 import 检查拒绝 Gin 与跨 domain 包，规则覆盖 pgx/config 等所有非标准库依赖；不放宽任何现有认证或脱敏约束 |

### 动手前三问

1. **并发 100 个会怎样？** 无并发运行时路径；门禁测试只以 `-race -count=1` 验证单测代码无竞态。
2. **数据 10 万条会怎样？** 不涉及数据库与数据量；扫描对象是仓库内 Go 文件。
3. **进程被 kill 会怎样？** 无持久化与进程生命周期变更；文件重排后工作区状态由 git 审核。

### 跨层时序三问

1. **谁必须先于谁？** 先写 OpenSpec 规则文档并收敛路径规范，再重排 domain/im，再写架构门禁与反例测试。
2. **一个成功、一个失败会怎样？** 若文件重排后测试失败，不提交或勾选任务；若架构门禁对现有仓库误报，先修正规则/白名单再继续。
3. **两者之间进程被 kill 会留下什么状态？** 仅可能留下未完成文件移动；通过 `git status`、`go test` 和 `git diff --check` 核对，无数据库状态。

### 证据表

| 需求/风险 | 证据（测试名或命令） | 最近结果 | 谁验的 |
|---|---|---|---|
| domain/im 重排不改变行为 | `cd go && go test -race -count=1 ./...`（带真实 PostgreSQL 17） | 2026-12-22：独立评审修复后复验，25 包 ok + 1 包无测试文件，全量通过（含 `domain/im`、`test/architecture`、`test/integration`）；未发现行为/导出 API 回归 | AI 实现 + fresh 独立评审（findings 已修复，已归档） |
| 架构门禁检查与反例 | `cd go && go test -race -count=1 ./test/architecture`、`make arch-check` | 2026-12-22：独立评审修复（泛名测试绕过、同模块双目录、无 Go 目录、容器直放 Go 文件、解析错误）后复验，正例、反例、目标目录与基线例外测试全部通过 | AI 实现 + fresh 独立评审（findings 已修复，已归档） |
| 规则文档与 OpenSpec 合法 | `make docs-check`、`make validate-spec` | 2026-12-22：过渡期表述已统一，`docs-check: OK`，全部 change 校验通过 | AI 实现 + fresh 独立评审（findings 已修复，已归档） |
| 本 change 结构合法 | `openspec validate add-go-architecture-gates --strict` | 2026-12-22：valid（`skip_specs: true`） | AI 实现 + fresh 独立评审 |
| 无空白/冲突标记 | `git diff --check` | 2026-12-22：无输出，通过 | AI 实现 + fresh 独立评审 |
