# Tasks

> 状态：7/7 完成（2026-12-24 人工确认架构冻结并归档）；2.1–2.3 为后续迁移占位，已由 `migrate-go-module-layout` 等后续 change 实际完成并补录证据。本 change 为纯架构/文档冻结：只更新 OpenSpec 与权威文档，不迁移、不修改任何 `.go` 文件。

## 1. 架构设计与文档冻结

- [x] 1.1 创建 change 元数据与 proposal：明确只改文档、保留现有 IM B1 实现、不引入预留实现与新依赖（见 [proposal.md](proposal.md)、[design.md](design.md)）
- [x] 1.2 在 design 中冻结方案 A 分层、完整概念落位（model/pkg/middleware/cache/bloom/errors/response/outbox/worker/storage/token/observability/tests/migrations）、小工具包清单、依赖矩阵、跨模块/跨服务规则、预留与演化规则、现有→目标映射
- [x] 1.3 更新 [docs/architecture.md](../../../../docs/architecture.md) §7.1/§7.2/§7.4：写入唯一完整目标目录树、分层与跨模块/跨服务边界、请求上下文规则，并标注“迁移目标，当前实现未迁”
- [x] 1.4 更新 [docs/standards/naming-conventions.md](../../../../docs/standards/naming-conventions.md) §2/§3：服务目录改为 `internal/modules/<能力>` 与 `internal/apps/<进程>`，补 `repository/model`、平台小工具包与禁止默认 `go/pkg/`/泛名目录
- [x] 1.5 更新 [docs/standards/go-engineering.md](../../../../docs/standards/go-engineering.md) §1–§5：composition root/router 职责、模块 import 边界、platform 依赖矩阵、response/errors/cache/bloom/model 落位
- [x] 1.6 更新 [docs/database.md](../../../../docs/database.md) §1：模块→表所有权登记与迁移目录映射（仅结构说明，不改表结构与迁移）
- [x] 1.7 更新 [docs/changes/README.md](../../../../docs/changes/README.md) 登记本 change，并在 [docs/current-task.md](../../../../docs/current-task.md) 保留并行会话最新内容的前提下追加本次架构冻结说明

## 2. 后续代码迁移（占位，本 change 不执行）

- [x] 2.1 人工确认本架构冻结后，新立迁移 change：按 `platform` 叶子包 → `apps/gateway` 装配/router → `modules/identity` → `modules/im` → CLI/migrate 顺序渐进迁移，保持行为与测试通过（2026-12-24 补录：`migrate-go-module-layout` 已一次性完成目录迁移并保持全量测试通过，已归档为 `2026-12-24-migrate-go-module-layout`）
- [x] 2.2 迁移 change 中新增 `go/test/architecture`，自动守护 `platform` 无环依赖、禁止 `platform → modules/apps`、禁止跨模块实现 import、`repository/model` 仅 repository 导入与禁止顶层泛名目录（2026-12-24 补录：`add-go-architecture-gates` 建立门禁，`migrate-go-module-layout` 收紧为零白名单并新增跨模块 adapter 门禁，`make arch-check` 通过）
- [x] 2.3 迁移后同步更新各权威文档中的“当前实现”描述与 [docs/current-task.md](../../../../docs/current-task.md)（2026-12-24 补录：`migrate-go-module-layout` 4.2 已同步 `docs/architecture.md`、`docs/standards/{go-engineering,naming-conventions,testing-standards}.md`、`docs/changes/README.md`、`docs/current-task.md`、`CLAUDE.md`）

## 3. 集成验收与对抗性反查

### 测试矩阵

> 本 change 为纯文档/架构冻结，不改运行时代码；环境/运行时与身份测试矩阵见 `add-im-foundation`。本表逐项说明不适用原因，文档校验证据见下。

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 不适用 | 无运行时代码改动；以 `make docs-check`、`make validate-spec`、`openspec validate add-platform-architecture --strict` 验证文档链接、结构、OpenSpec 元数据与任务规范 |
| 反例 | 不适用 | 无运行时输入路径；人工核对禁止项：无 `go/pkg/` 默认目录、无 `utils/common/shared/helpers/misc`、无跨模块实现 import 规则漏洞、无 `platform → modules/apps` 规则 |
| 并发 | 不适用 | 无状态变更或并发代码；规则说明并发/租约/缓存由对应功能 change 实现与测试 |
| 异常故障 | 不适用 | 无运行时异常路径；文档校验脚本检查相对链接有效、JSON 契约有效（未改契约） |
| 生命周期 | 不适用 | 无进程/资源生命周期代码；后台 worker 生命周期仅在 `platform/worker` 归位规则中预留 |
| 数据量 | 不适用 | 无数据库表结构或查询变更；模块→表所有权登记仅补说明，不改迁移 |
| 安全 | 不适用 | 无代码改动；文档已固化密钥/日志脱敏与生产闸门规则，人工核对未提交空目录、未引入新依赖或密钥 |

### 动手前三问

1. **并发 100 个会怎样？** 本 change 只改文档，没有运行时行为；架构规则要求未来并发请求通过数据库唯一约束、事务、租约与 `-race` 测试处理，不在 `platform`/模块中放置进程内可变全局状态。并行开发会话方面：本 change 不触碰 `.go` 文件与并行会话未提交修改，避免同时改同一批文件造成冲突。
2. **数据 10 万条会怎样？** 无表结构与查询改动；`docs/database.md` 只登记模块→表所有权与迁移目录映射。架构规则要求列表/分页、索引、租约与批量操作在未来功能 change 中按大表测试矩阵验证。
3. **进程被 kill 会怎样？** 无进程或持久化行为改变；架构规则要求未来 outbox 与任务状态在数据库事务中落盘、重启按租约恢复，不依赖内存事件或内存队列。

### 跨层时序三问

1. **谁必须先于谁？** 文档顺序：本 change 先冻结架构与目录 → 人工确认 → 后续迁移 change 按 `platform` 叶子包 → `apps/gateway` 装配/router → `modules/identity` → `modules/im` → CLI/migrate 渐进迁移；错误顺序的最坏结果是跨模块 import/循环依赖先出现，后续重构成本放大。运行时顺序规则不变：迁移先于服务启动，鉴权中间件先于业务 handler。
2. **一个成功、一个失败会怎样？** 若本 change 文档部分失败（如链接失效、OpenSpec 校验不通过），不进入代码迁移；若未来迁移中某模块成功、另一模块失败，则迁移 change 必须保持测试与行为通过后才可继续，禁止中途混合两套目录并发布。
3. **两者之间进程被 kill 会留下什么状态？** 本 change 不运行服务、不写数据库、不改代码，kill 不留下运行时状态；仅需注意编辑中途被中断时检查文档文件与 `git diff`，确认无半写入内容再重新校验。

### 证据表

| 需求/风险 | 证据（测试名或命令） | 最近结果 | 谁验的 |
|---|---|---|---|
| 文档链接、结构、OpenSpec 强制规则 | `make docs-check` | 2026-12-21 `docs-check: OK` | AI 运行 |
| 所有活跃 change 严格校验 | `make validate-spec` | 2026-12-21 全部活跃 change `is valid`（含本 change） | AI 运行 |
| 本 change 元数据与结构 | `openspec validate add-platform-architecture --strict` | 2026-12-21 `Change 'add-platform-architecture' is valid`（`skip_specs` info 提示正常） | AI 运行 |
| 无 `.go` 改动、无并行会话文件被修改 | `git status --short -- docs/architecture.md docs/database.md docs/roadmap.md docs/changes/README.md docs/current-task.md docs/standards/naming-conventions.md docs/standards/go-engineering.md openspec/changes/{add-platform-architecture,add-tool-core,add-core-loop-closure,add-minimal-rag,add-multiformat-rag,add-long-task-deploy,add-im-core}` 与人工核对 | 2026-12-21 本次改动仅包含上述权威文档、活跃 change 文档与本 change 新文件，未出现 `.go` 路径；工作区其它已有改动为并行会话既有，本次未触达；`git diff --check` 无输出 | AI 核对 |
| 活跃 change/路线图与冻结目标无路径冲突 | `grep -rnE 'go/internal/(gateway|toolservice|ragservice)|internal/(gateway|toolservice|ragservice)' openspec/changes docs/roadmap.md`（排除当前实现记录 `add-im-foundation` 与本 change 的历史说明） | 2026-12-21 无残留旧目标路径；活跃 change 的 I5–I8/IM 设计与任务已改指 `internal/{platform,modules,apps}` | AI 运行；fresh reviewer 复核（后续回归） |
| 审计表所有权与冻结规则无冲突 | `grep -rn "audit_repository\|AuditRepository\|审计" openspec/changes/add-tool-core/design.md openspec/changes/add-core-loop-closure/design.md docs/database.md docs/architecture.md` 与人工核对 | 2026-12-21 I5/I6 设计改为业务模块 domain 定义 `AuditRecorder` 端口、`modules/audit/{domain,repository,adapter}` 拥有 `audit_events` SQL；database 模块表移除 tool/rag 对审计表的声明；第二轮 fresh reviewer 其余 finding 已修复并复验门禁 | AI 运行；fresh reviewer 两轮复核 |

### 独立评审记录

- 2026-12-21 fresh 子代理第一轮评审：1 blocker + 4 major + 6 minor，均已修复（活跃 change 旧目录路径、证据不可复现、handler `response.go` 冲突、adapter 写 SQL 冲突、测试矩阵安全项、现有目录/mapping 漏项、 中性依赖矩阵、禁用顶层名、pkg 例外、审计端口规则）。
- 2026-12-21 fresh 子代理第二轮复审：确认首轮 blocker/major 修复；新发现 I5/I6 设计仍把 `audit_repository.go`/`audit_events` SQL 放在业务模块（2 blocker）、`docs/database.md` tool/rag 模块行仍声明审计表（1 major）、`docs/architecture.md` audit 子树缺 `adapter/`。上述问题已按「业务模块定义审计端口 → `modules/audit/adapter` 实现 → `modules/audit/repository` 写表」修复，并重新通过 `make docs-check`、`make validate-spec`、`openspec validate add-platform-architecture --strict`、`git diff --check`。
- 人工确认（2026-12-24）：确认架构冻结并归档；本 change 未修改任何 `.go` 文件，后续迁移已由 `migrate-go-module-layout` 完成并归档。
