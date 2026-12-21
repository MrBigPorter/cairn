# 当前任务

> 更新时间：2026-12-21（IM B1 环境/运行时基线与平台身份/鉴权、测试报告落地；另并行完成中台架构目录分层文档冻结）
> 本文件只记录“现在做到哪、下一步做什么”；详细规格以 OpenSpec change 为准，不在此复述。

## 当前阶段

- **迭代**：IM B1（总设计第 1–3 章已完成；环境/运行时基线、平台身份/鉴权与测试报告已落地）
- **OpenSpec change**：`add-im-foundation`（总设计 change：`add-im-core`）
- **规格入口**：[openspec/changes/add-im-foundation/tasks.md](../openspec/changes/add-im-foundation/tasks.md)
- **设计入口**：[openspec/changes/add-im-foundation/design.md](../openspec/changes/add-im-foundation/design.md)
- **状态**：🟩 第 1–5 节任务全部完成并通过本地验证；fresh 独立评审 0 阻塞；待人工合并与归档

## 当前任务

1. 环境与运行时基线（`add-im-foundation` tasks 3.1–3.12）已完成：Go gateway + `cmd/migrate`、Viper 配置、脱敏 slog 日志、统一错误体、PostgreSQL 17 迁移与探针、compose/Dockerfile、Gin HTTP 层与严格路由/绑定 helper（`internal/platform/httpx`）。
2. 平台身份与鉴权（tasks 5.1–5.12）已完成：`AUTH_*` 配置与生产闸门、七表迁移与最小权限、平台身份/IM 投影分层、API Key 哈希与 `identityctl` 受控发放、HS256 平台访问令牌与 `kid` 轮换、`IdentityAssertionVerifier`、`POST /v1/auth/token`、鉴权中间件与内部传播头、错误映射与脱敏审计。
3. 测试矩阵、证据表、fresh 独立评审与 11 章测试报告（tasks 4.1–4.2、5.11）已完成：[docs/test-reports/2026-12-21-add-im-foundation.md](test-reports/2026-12-21-add-im-foundation.md)。

## 下一步

- [ ] 人工复核 `add-im-foundation` 工作区改动、测试报告与评审处置
- [ ] 用户确认后提交/合并并归档 `add-im-foundation`（同步主 specs）
- [ ] 进入 IM 总设计后续章节与 B2 `add-im-messaging` 实施
- [ ] 人工确认 `add-platform-architecture` 架构冻结文档；确认后另立迁移 change 按 `internal/platform` + `internal/modules` + `internal/apps` 渐进迁移现有 Go 代码

## 并行架构冻结（`add-platform-architecture`，纯文档）

- 已冻结中台视角的目标目录分层：`internal/platform`（跨服务基础设施）+ `internal/modules/<能力>`（中台能力域）+ `internal/apps/<进程>`（进程壳），涵盖 model、pkg、middleware、cache、bloom、errors、response、outbox、worker、storage、token、observability、tests、migrations 等未来落点。
- 权威文档已同步：[architecture.md](architecture.md) §7.1/§7.2/§7.4（唯一完整目标目录树）、[naming-conventions.md](standards/naming-conventions.md) §2/§3、[go-engineering.md](standards/go-engineering.md) §1–§5、[database.md](database.md) §1；change 记录见 [add-platform-architecture](../openspec/changes/add-platform-architecture/design.md)。
- 本次不迁移、不修改任何 `.go` 文件，现有 `ffdba94` 与并行会话未提交修改保持原样；预留目录不建空目录、不提前实现。

## 最近完成

- 2026-12-21：完成平台身份与鉴权实现（tasks 5.1–5.12）及评审修复：真实 PostgreSQL 17 并发换票/同 app 双 Key 共享/跨 app 隔离/事务回滚/过期与 `kid` 轮换/生产闸门/脱敏全部覆盖；全量 `go test -race -count=1 ./...` 25 包通过（24 ok + 1 无测试文件）；本地 PG17 进程冒烟与 fresh 独立评审（0 阻塞 / 12 建议，11 修复 + 1 按设计保留）完成。
- 2026-12-21：完成 IM B1 环境/运行时基线（tasks 3.1–3.11）：compose + 固定 PostgreSQL 17 镜像、非 root Dockerfile、Viper 配置聚合校验、脱敏日志、统一错误体、`/health`/`/ready`、嵌入迁移与 schema/dirty 探针、真实 PostgreSQL 17 集成测试与优雅退出。
- 2026-12-21：按 ADR 修订单将 Go HTTP 层迁移到 Gin（task 3.12）：`gin.New()` 固定顺序 `router.Use`、严格路由（无尾斜杠重定向）、未知字段拒绝、统一 404/405（保留 `Allow` 头）、`httpx.BindJSON[T]` 校验映射；全量 `make test`、`make docs-check`、`make validate-spec` 通过。
- 2026-12-19：完成仓库规范归一化、技术栈收口与规格同步（PostgreSQL 17/GORM/pgx/golang-migrate/Viper；新增 `add-multiformat-rag`）。

## 已知状态与约束

- `go/` 已包含可运行实现代码与测试；`python/` 仍只有包骨架。
- 旧 I1–I4 实现仅可通过 git tag `i4-gateway` 查阅，不作为新代码基线。
- 技术栈以 [docs/adr/0000-tech-stack.md](adr/0000-tech-stack.md) 为唯一基线（2026-12-21 修订 Go HTTP 框架为 Gin）；数据库设计以 [docs/database.md](database.md) 为基线。
- 服务名与文件命名遵守 [docs/standards/naming-conventions.md](standards/naming-conventions.md)。
- `docs/test-reports/` 已产出首份 [2026-12-21-add-im-foundation.md](test-reports/2026-12-21-add-im-foundation.md)；测试报告模板、其余 ADR/runbooks 与自动化门禁脚本（`make check-*`）随后续迭代落地。
