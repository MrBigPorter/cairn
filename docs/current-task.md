# 当前任务

> 更新时间：2026-12-22（IM B2 设计已确认；0003 迁移与真实 PostgreSQL 17 迁移/权限测试已落地，核心约束/授权 hunk 待人工审查）
> 本文件只记录“现在做到哪、下一步做什么”；详细规格以 OpenSpec change 为准，不在此复述。

## 当前阶段

- **已完成**：IM B1 `add-im-foundation` 已归档为 [2026-12-21-add-im-foundation](../openspec/changes/archive/2026-12-21-add-im-foundation/tasks.md)，主 spec 为 [openspec/specs/im-foundation/spec.md](../openspec/specs/im-foundation/spec.md)。
- **下一步迭代**：IM B2（总设计 change：`add-im-core`）
- **OpenSpec change**：`add-im-messaging`
- **规格入口**：[openspec/changes/add-im-messaging/tasks.md](../openspec/changes/add-im-messaging/tasks.md)
- **设计入口**：[openspec/changes/add-im-messaging/design.md](../openspec/changes/add-im-messaging/design.md)
- **状态**：🟨 B2 实施中：`0003_im_messaging_baseline` 迁移与真实 PostgreSQL 17 迁移/权限测试（含约束、失败注入与 dirty 恢复）已落地并通过全量 `go test -race -count=1 ./...`；核心约束/授权 hunk 待人工审查；其余 `[AI写]` 细节与 `[人写]` 核心按 tasks.md 推进。

## 下一步

- [ ] 人工审查 `0003_im_messaging_baseline.up.sql` 核心约束/授权 hunk；审查通过后勾选 tasks.md 2.1
- [ ] 继续 tasks 3.1 领域模型与端口（`[AI写]`）；`[人写]` 核心任务由人实现
- [ ] 人工确认 `add-platform-architecture` 架构冻结文档；确认后另立迁移 change 按 `internal/platform` + `internal/modules` + `internal/apps` 渐进迁移现有 Go 代码
- [ ] 后续按路线图推进 B3–B7 与 I5–I8 核心链路

## 最近完成

- 2026-12-21：`add-im-foundation` 评审修复提交 `25ab152`；全量 `go test -race -count=1 ./...` 25 包通过（24 ok + 1 无测试文件）；`openspec archive add-im-foundation --yes` 归档为 `2026-12-21-add-im-foundation`，创建主 spec `openspec/specs/im-foundation/spec.md`；[测试报告](test-reports/2026-12-21-add-im-foundation.md) 同步归档路径。
- 2026-12-21：完成平台身份与鉴权实现（`ffdba94`）及评审修复：真实 PostgreSQL 17 并发换票/同 app 双 Key 共享/跨 app 隔离/事务回滚/过期与 `kid` 轮换/生产闸门/脱敏全部覆盖；fresh 独立评审（0 阻塞 / 12 建议，11 修复 + 1 按设计保留）完成。
- 2026-12-21：完成 IM B1 环境/运行时基线（`add-im-foundation` tasks 3.1–3.12）：compose + 固定 PostgreSQL 17 镜像、非 root Dockerfile、Viper 配置聚合校验、脱敏日志、统一错误体、`/health`/`/ready`、嵌入迁移与 schema/dirty 探针、真实 PostgreSQL 17 集成测试与优雅退出、Gin HTTP 层严格路由与绑定 helper。
- 2026-12-21：完成中台架构目录分层文档冻结（`add-platform-architecture`，提交 `885b72c`/`9a733e6`）：`internal/platform` + `internal/modules/<能力>` + `internal/apps/<进程>`、依赖边界、概念落位与迁移映射；不改 `.go` 代码。
- 2026-12-21：固化「核心手写、细节代写」实现分工规则（`add-core-handwriting-rule`，提交 `6d2de54`）。
- 2026-12-19：完成仓库规范归一化、技术栈收口与规格同步（PostgreSQL 17/GORM/pgx/golang-migrate/Viper；新增 `add-multiformat-rag`）。

## 已知状态与约束

- `go/` 已包含可运行的 IM B1 实现代码与测试；`python/` 仍只有包骨架。
- 旧 I1–I4 实现仅可通过 git tag `i4-gateway` 查阅，不作为新代码基线。
- 技术栈以 [docs/adr/0000-tech-stack.md](adr/0000-tech-stack.md) 为唯一基线（2026-12-21 修订 Go HTTP 框架为 Gin）；数据库设计以 [docs/database.md](database.md) 为基线。
- 服务名与文件命名遵守 [docs/standards/naming-conventions.md](standards/naming-conventions.md)。
- `docs/test-reports/` 已产出首份 [2026-12-21-add-im-foundation.md](test-reports/2026-12-21-add-im-foundation.md)；测试报告模板、其余 ADR/runbooks 与自动化门禁脚本（`make check-*`）随后续迭代落地。
