# 项目约定（Claude Code 必须遵守）

本文件只列强制红线；权威规则在 `docs/standards/`，文档职责与权威表见 `docs/README.md`。冲突时以权威文档为准并立即修正本文件。

## 语言

- 代码注释、docstring、TODO/FIXME、测试名、commit message（标题与正文）**全部英文**。
- 项目文档（`README.md`、`docs/`、OpenSpec 产物）使用简体中文；OpenSpec 结构标题与 SHALL/MUST 保留英文。
- 详见 [language-conventions.md](docs/standards/language-conventions.md)。

## 规格先行

- 任何功能/变更先在 `openspec/changes/<change>/` 更新 `proposal.md`、`specs/`、`design.md`、`tasks.md`，再写实现。
- 实现前读 `docs/architecture.md`、`docs/contracts.md`、当前 change 的 `design.md` 与 `tasks.md`。
- `tasks.md` 必须在「集成验收与对抗性反查」下内联 `### 测试矩阵`（固定七行），并回答动手前三问与跨层时序三问；模板与状态规则见 [testing-standards.md §6](docs/standards/testing-standards.md#6-测试矩阵与验收索引)。
- 每次需求/迭代必须按 [development-loop.md](docs/standards/development-loop.md) 的固定流程卡执行，归档前同步更新 [docs/changes/README.md](docs/changes/README.md) 变更台账。
- **实现分工**：核心链路（控制循环、状态机、关键事务边界、安全关键路径、RAG 核心检索等）由人亲手实现，细节（配置、装配、DTO/路由、样板映射、脚手架、测试替身、文档与测试补齐）由 AI 写；每个 change 的 `design.md`/`tasks.md` 必须标注 `[人写]` 与 `[AI写]` 并经人确认，AI 未经人明确改标不得直接生成或改写 `[人写]` 核心实现。详见 [development-loop.md §3.1](docs/standards/development-loop.md#31-核心手写细节代写)。

## 完成定义（Definition of Done）

- 功能完成 = 代码 + 测试 + 测试矩阵 + 测试报告/证据，缺一不算完成；禁止只写「已测试」。
- 实现者与评审者不能是同一上下文；独立评审使用 fresh 子代理，只给验收标准、diff 与风险表。
- finding 格式：`文件:行号 | 级别 | 触发条件 | 错误结果`；逃逸 bug 必须回灌为永久检查。
- 详见 [development-loop.md](docs/standards/development-loop.md)。

## 测试

- 表驱动 + 子测试；helper `newXxx(t)` 负责 `t.Helper()`、缺环境显式失败/跳过、准备/迁移、`t.Cleanup`。
- domain 纯单测；service 用 fake 端口；真实约束用临时 PostgreSQL 17 测试库（testcontainers 与 compose 同源镜像或 `TEST_DATABASE_URL`）验证；handler 走 `httptest` 完整链路；契约测试读取 `contracts/*.json`。
- 断言结构与 `errors.Is`，不比字符串；同时断言「不该出现的东西」（无密钥/堆栈/完整 prompt/内部细节）。
- 并发测试必须通过 `go test -race -count=1` 并用同步原语而非 sleep；goroutine 泄漏用 `goleak`；缺失必需测试环境时 `make check`/`make test` 必须失败。
- 详见 [testing-standards.md](docs/standards/testing-standards.md)（含对抗性反查清单、测试矩阵、测试数据与门禁）。

## Python / Go 硬约束

- **Python**：`api → services → domain ← infrastructure`；domain 不依赖框架/IO/环境变量；`create_app()` 显式注入；异步调用带超时且受剩余 deadline 约束；`asyncio.CancelledError` 原样重抛；错误经 `AppError` 在 adapter 翻译、`api/exception_handlers.py` 统一映射，禁止裸 `except` 吞错；`ruff` 统一格式与 lint。详见 [python-engineering.md](docs/standards/python-engineering.md)。
- **Go**：`cmd/<service>/main.go` 只管信号与退出码；`http.Server` 必须设置四类超时并写清优雅关闭顺序；中间件顺序固定（Recovery → RequestID → AccessLog → CORS → RateLimit → Timeout → BodyLimit → ReadinessGate → auth → handler）；统一响应单一写入口；配置用 Viper 局部实例 fail-fast 校验；PostgreSQL 17 + GORM（常规 CRUD）/pgx（向量/复杂 SQL/锁）+ golang-migrate，生产禁用 AutoMigrate；每服务独立数据库，SQL 只在 repository 参数化且接收 `ctx`；`.golangci.yml` 使用 standard 集；测试库用与 compose 同源的 PostgreSQL 17 容器或 `TEST_DATABASE_URL`；新增或移动 Go 文件必须按 [architecture.md §7.2](docs/architecture.md#7-企业级工程结构分层与错误治理) 与 [naming-conventions.md](docs/standards/naming-conventions.md) 落位，并通过 `make arch-check`（目录与跨模块 import 门禁见 [go-engineering.md §1](docs/standards/go-engineering.md)）；Handler/DTO 协议边界与目标结构禁止 `transport/` 见 [go-engineering.md §3](docs/standards/go-engineering.md)。详见 [go-engineering.md](docs/standards/go-engineering.md)、[database.md](docs/database.md) 与 [ADR 0000](docs/adr/0000-tech-stack.md)。

## 门禁与提交

- 当前可执行：`make docs-check`、`make validate-spec`、`make arch-check`、`openspec validate <change-id> --strict`。
- 随 I5 task 6.3 落地：`make verify`、`make check`、`make check-matrix`（全量 `ALL=1`）、`make check-tests`、`make check-report TEST_LOG=<log>`；测试报告统计块必须由 `scripts/test-report-stats.sh <log>` 生成。
- 文档随代码同一 change 更新（见 [architecture.md §8](docs/architecture.md#8-文档体系与测试文档标准规划)）；提交前确认无密钥、真实 PII、未脱敏 prompt，示例与测试数据只用合成 fixtures。
- 归档前按 [development-loop.md](docs/standards/development-loop.md) 确认证据与评审记录；commit message 使用英文。
