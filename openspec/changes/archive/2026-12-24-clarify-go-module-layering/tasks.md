# Tasks

> 状态：8/8 完成；fresh 独立评审无阻塞（4 项 Minor 已修复），2026-12-24 经人工确认冻结并归档。本 change 为纯规范/文档收敛：全部任务 `[AI写]`；只更新 OpenSpec 与权威文档，不改任何 `.go`/`.py` 文件、迁移或运行行为。

## 1. 规范与文档收敛

- [x] 1.1 `[AI写]` 新建本 change 元数据、proposal 与 design，记录分层决策、Nest 概念映射与现有→目标归属
- [x] 1.2 `[AI写]` 更新 [docs/architecture.md](../../../../docs/architecture.md) §7.1：补模块竖切、handler 协议边界、DTO/domain/model 分离、显式 mapper、路由注册与 composition root、请求上下文与过渡说明
- [x] 1.3 `[AI写]` 更新 [docs/architecture.md](../../../../docs/architecture.md) §7.2：修订目标目录树（补 `platform/requestid`、展开 handler 协议文件与进程探针归属、标注不设 `transport/`），并增加 `internal/gateway/*` → 目标目录归属表
- [x] 1.4 `[AI写]` 更新 [docs/architecture.md](../../../../docs/architecture.md) §7.4：明确 `platform/requestcontext` 与 `platform/requestid` 边界及当前过渡实现
- [x] 1.5 `[AI写]` 更新 [docs/standards/go-engineering.md](../../../../docs/standards/go-engineering.md) §3：补充 Handler/DTO/mapper、校验、响应/错误出口、模块错误映射、鉴权/凭据、审计与过渡路径规则
- [x] 1.6 `[AI写]` 更新 [docs/standards/naming-conventions.md](../../../../docs/standards/naming-conventions.md) §2/§3：禁止目标结构 `transport/`，补协议文件与进程探针命名，明确白名单只减不增
- [x] 1.7 `[AI写]` 更新 [docs/standards/testing-standards.md](../../../../docs/standards/testing-standards.md)：补 DTO/mapper 测试要求与架构门禁覆盖说明
- [x] 1.8 `[AI写]` 更新 [docs/changes/README.md](../../../../docs/changes/README.md)、[docs/current-task.md](../../../../docs/current-task.md)；`CLAUDE.md` 仅在需要时补权威文档链接

## 2. 集成验收与对抗性反查

### 测试矩阵

> 本 change 为纯文档/规范收敛，不改运行时代码；逐项说明不适用原因，文档校验证据见下。

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 不适用 | 无运行时代码改动；以 `make docs-check`、`make validate-spec`、`openspec validate clarify-go-module-layering --strict` 验证文档链接、OpenSpec 元数据与任务规范 |
| 反例 | 不适用 | 无运行时输入路径；人工核对目标结构不再把 `transport/` 写成可新增目录，过渡路径映射与 `platform/requestcontext` 规则一致 |
| 并发 | 不适用 | 无状态变更或并发代码；不涉及请求/事务/锁行为 |
| 异常故障 | 不适用 | 无运行时异常路径；文档校验脚本检查相对链接有效、OpenSpec 元数据合法 |
| 生命周期 | 不适用 | 无进程/资源生命周期代码；仅更新进程探针归属说明，不修改探针实现 |
| 数据量 | 不适用 | 无数据库表结构、查询或迁移变更；仅文档记录目录与职责归属 |
| 安全 | 不适用 | 无代码改动；规范继续要求响应/日志不泄露密钥、密码哈希、内部 token 版本与堆栈，人工核对未改代码、未引入密钥 |

### 动手前三问

1. **并发 100 个会怎样？** 本 change 只改文档，没有运行时行为；规范要求 handler 保持无状态、请求上下文经 `context.Context` 传递、不把请求状态放入包级可变全局，因此不引入并发问题。
2. **数据 10 万条会怎样？** 无表结构、查询或分页改动；规范要求 DTO 不序列化 DB 行/全量内部字段，列表响应仍由后续功能 change 按分页与大表测试矩阵验证。
3. **进程被 kill 会怎样？** 无进程、数据库或持久化行为改变；文档仅澄清 `/health` `/ready` 进程探针归 `apps/<process>/router`，不修改启动/关闭顺序。

### 跨层时序三问

1. **谁必须先于谁？** 文档顺序：先统一架构/Go/命名/测试规范，人工确认后再决定是否进行 DTO 小收口与 identity 模块迁移试点；顺序颠倒会让代码先按模糊规则落地，增加返工。运行时顺序规则不变：固定中间件链先于 handler，鉴权适配先写 `platform/requestcontext` 再由业务读取。
2. **一个成功、一个失败会怎样？** 若文档更新部分失败（链接失效、OpenSpec 校验不通过），不进入任何代码改动；若未来 DTO 收口或模块迁移部分失败，必须保持测试与行为通过后才继续，禁止同时维护两套目录。
3. **两者之间进程被 kill 会留下什么状态？** 本 change 不运行服务、不写数据库、不改代码；编辑中断后检查文档文件与 `git diff` 是否完整后再重新校验，无运行时残留状态。

### 证据表

| 需求/风险 | 证据（测试名或命令） | 最近结果 | 谁验的 |
|---|---|---|---|
| 文档链接、结构与 OpenSpec 强制规则 | `make docs-check` | 2026-12-22 `docs-check: OK` | AI 运行 |
| 所有活跃 change 严格校验 | `make validate-spec` | 2026-12-22 全部活跃 change `is valid`（含本 change，`skip_specs` info 正常） | AI 运行 |
| 本 change 元数据与结构 | `openspec validate clarify-go-module-layering --strict` | 2026-12-22 `Change 'clarify-go-module-layering' is valid`（`skip_specs` info 正常） | AI 运行 |
| 仅文档/OpenSpec 变更，无空白错误 | `git diff --check`；`git diff --name-only -- docs/architecture.md docs/standards/go-engineering.md docs/standards/naming-conventions.md docs/standards/testing-standards.md docs/changes/README.md docs/current-task.md CLAUDE.md openspec/changes/add-platform-architecture/design.md`；`git status --short -- openspec/changes/clarify-go-module-layering` | 2026-12-22 `git diff --check` 无输出；限定路径 diff 仅为 8 个文档；工作区其余 `.go`/`.py` 等改动为并行会话既有、本 change 未触达；本 change 另新增 4 个 OpenSpec 文档 | AI 核对 |
| `transport/` 禁新增与过渡映射、`requestcontext` 规则一致 | `grep -rn -e transport -e requestcontext -e requestid docs/architecture.md docs/standards/go-engineering.md docs/standards/naming-conventions.md docs/standards/testing-standards.md` 与人工核对 | 2026-12-22 命中 26 行；已核对 §7.2 目标树均标注不设 `transport/`，过渡映射表覆盖 `transport`/`gateway/middleware`/`health_handler` 去向，`requestcontext` 写入/只读与 `requestid` 叶子包边界一致 | AI 核对 |

### 独立评审记录

- 2026-12-22 fresh 子代理评审：无阻塞项；4 项 Minor 均已修复并复验：
  1. 证据表 grep 命令在 `-E` 下误转义竖线导致 0 匹配 → 改为 `grep -rn -e transport -e requestcontext -e requestid ...` 并记录实际命中 26 行。
  2. 证据表 `git diff --stat`/`git status` 未限定路径，受工作区既有改动干扰 → 改为限定本次文档路径与 change 目录，并注明并行会话既有改动。
  3. `add-platform-architecture/design.md` 旧 platform 依赖矩阵与现行 `architecture.md`/`go-engineering.md` 冲突 → 同步为现行规则（含 `requestid`、`middleware` 可依赖 `response`、`httpx` 不依赖 `middleware/requestcontext`、`response` 仅标准库）。
  4. `CLAUDE.md` Go 中间件顺序仍是旧版 → 同步为包含 `CORS`、`ReadinessGate` 的固定顺序，并补 Handler/DTO 与禁止 `transport/` 的规范链接。

- 人工确认（2026-12-24）：确认规范冻结并归档；本 change 无运行时代码改动。
