# 当前任务

> 更新时间：2026-12-21（IM B1 环境/运行时基线落地并迁移至 Gin）
> 本文件只记录“现在做到哪、下一步做什么”；详细规格以 OpenSpec change 为准，不在此复述。

## 当前阶段

- **迭代**：IM B1（总设计第 1 章已完成；第 2 章环境/运行时基线已落地）
- **OpenSpec change**：`add-im-foundation`（总设计 change：`add-im-core`）
- **规格入口**：[openspec/changes/add-im-foundation/tasks.md](../openspec/changes/add-im-foundation/tasks.md)
- **设计入口**：[openspec/changes/add-im-foundation/design.md](../openspec/changes/add-im-foundation/design.md)
- **状态**：🟨 环境/运行时基线已实现并有测试；身份模型、鉴权细节与对应任务待设计章节确认

## 当前任务

1. 环境与运行时基线（`add-im-foundation` tasks 3.1–3.12）已完成：Go gateway + `cmd/migrate`、Viper 配置、脱敏 slog 日志、统一错误体、PostgreSQL 17 迁移与探针、compose/Dockerfile、Gin HTTP 层与严格路由/绑定 helper（`internal/platform/httpx`）。
2. 补齐 IM 总设计后续章节（先确认身份模型与鉴权边界），再细化 `add-im-foundation` 的 1.1–1.3、2.1–2.2 与身份/鉴权实现任务。
3. 身份/鉴权任务完成后：产出测试报告、完成 fresh 独立评审、证据表与归档前检查。

## 下一步

- [ ] 补全 IM 总设计 B1 第 2 章身份模型与鉴权细节，并经人确认
- [ ] 依据确认结果细化 `add-im-foundation` 的 design/spec/tasks（D3、风险表、身份与鉴权实现任务）
- [ ] 独立评审当前 B1 运行时基线（`add-im-foundation` tasks 4.1–4.2）并产出测试报告

## 最近完成

- 2026-12-21：完成 IM B1 环境/运行时基线（tasks 3.1–3.11）：compose + 固定 PostgreSQL 17 镜像、非 root Dockerfile、Viper 配置聚合校验、脱敏日志、统一错误体、`/health`/`/ready`、嵌入迁移与 schema/dirty 探针、真实 PostgreSQL 17 集成测试与优雅退出。
- 2026-12-21：按 ADR 修订单将 Go HTTP 层迁移到 Gin（task 3.12）：`gin.New()` 固定顺序 `router.Use`、严格路由（无尾斜杠重定向）、未知字段拒绝、统一 404/405（保留 `Allow` 头）、`httpx.BindJSON[T]` 校验映射；全量 `make test`、`make docs-check`、`make validate-spec` 通过。
- 2026-12-19：完成仓库规范归一化、技术栈收口与规格同步（PostgreSQL 17/GORM/pgx/golang-migrate/Viper；新增 `add-multiformat-rag`）。

## 已知状态与约束

- `go/` 已包含可运行实现代码与测试；`python/` 仍只有包骨架。
- 旧 I1–I4 实现仅可通过 git tag `i4-gateway` 查阅，不作为新代码基线。
- 技术栈以 [docs/adr/0000-tech-stack.md](adr/0000-tech-stack.md) 为唯一基线（2026-12-21 修订 Go HTTP 框架为 Gin）；数据库设计以 [docs/database.md](database.md) 为基线。
- 服务名与文件命名遵守 [docs/standards/naming-conventions.md](standards/naming-conventions.md)。
- `docs/test-reports/` 与其余 ADR/runbooks 待身份/鉴权阶段及后续迭代落地。
