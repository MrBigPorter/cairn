# 当前任务

> 更新时间：2026-12-22（IM B2 设计已确认；0003 迁移与真实 PostgreSQL 17 迁移/权限测试、domain 3.1/3.2 类型/校验/端口已落地；Go 目录规则收敛、IM domain 文件重排与全仓架构门禁已落地并归档；迁移核心约束/授权 hunk 已按审查意见收紧并通过全量验证，待人工复审）
> 本文件只记录“现在做到哪、下一步做什么”；详细规格以 OpenSpec change 为准，不在此复述。

## 当前阶段

- **已完成**：IM B1 `add-im-foundation` 已归档为 [2026-12-21-add-im-foundation](../openspec/changes/archive/2026-12-21-add-im-foundation/tasks.md)，主 spec 为 [openspec/specs/im-foundation/spec.md](../openspec/specs/im-foundation/spec.md)。
- **下一步迭代**：IM B2（总设计 change：`add-im-core`）
- **OpenSpec change**：`add-im-messaging`（`add-go-architecture-gates` 已归档）
- **规格入口**：[openspec/changes/add-im-messaging/tasks.md](../openspec/changes/add-im-messaging/tasks.md)
- **设计入口**：[openspec/changes/add-im-messaging/design.md](../openspec/changes/add-im-messaging/design.md)
- **架构门禁入口**：[openspec/changes/archive/2026-12-22-add-go-architecture-gates/tasks.md](../openspec/changes/archive/2026-12-22-add-go-architecture-gates/tasks.md)
- **状态**：🟨 B2 实施中：`0003_im_messaging_baseline` 迁移与真实 PostgreSQL 17 迁移/权限测试（含约束、失败注入与 dirty 恢复）、`domain/im` tasks 3.1/3.2（枚举/外部引用/严格 payload/meta 校验/中性端口/类型化错误）已落地并通过全量 `go test -race -count=1 ./...`；`add-go-architecture-gates` 已实施完成并归档（过渡期目录规则、IM domain 按聚合/概念重排、`go/test/architecture` 门禁与 `make arch-check`）；迁移核心约束/授权 hunk 已按审查意见收紧（同 app 复合外键、类型化 meta/内容 CHECK、幂等表仅 SELECT/INSERT）并复验，待人工复审；其余 `[AI写]` 细节与 `[人写]` 核心按 tasks.md 推进。

## 下一步

- [ ] 人工复审已收紧的 `0003_im_messaging_baseline.up.sql` 核心约束/授权 hunk 与 `domain/im` 类型化 meta 契约；审查通过后勾选 tasks.md 2.1
- [ ] 按 tasks.md 进入第 4/5 节：`[人写]` 仓储/服务核心与 `[AI写]` 查询/通用创建/适配器细节分工推进
- [ ] 人工确认 `add-platform-architecture` 架构冻结文档；确认后另立迁移 change 按 `internal/platform` + `internal/modules` + `internal/apps` 一次整体搬迁现有 gateway 模块
- [ ] 后续按路线图推进 B3–B7 与 I5–I8 核心链路

## 最近完成

- 2026-12-22：`0003_im_messaging_baseline` 按审查意见收紧：参与者引用改为含 `app_id` 复合外键（`participants(id, app_id)`）；`messages` 增加 `(app_id, id)` 唯一键，`message_idempotency` 延迟外键改为 `(app_id, message_id)`；名称/非文本媒体内容禁止控制字符；`meta` 按消息类型校验键集合、数值/坐标/文件名与 8 KiB 上限；`message_idempotency` 运行时仅 SELECT/INSERT；补真实 PostgreSQL 17 约束/权限集成测试，全量 `go test -race -count=1 ./...`、`make docs-check`、`make validate-spec`、`make arch-check`、OpenSpec strict 与 `git diff --check` 通过；待人工复审。
- 2026-12-22：`add-go-architecture-gates` 落地并通过独立评审修复复验：过渡期 gateway 遗留路径白名单与迁移时一次整体搬迁规则统一（含命名规范 §2/§3.1 对齐）；`domain/im` 源文件/测试按聚合/概念重排且行为不变；`go/test/architecture` 全仓门禁覆盖泛名源/测试文件、测试配对、domain 仅标准库、全目录白名单、同模块双目录并存、缺失根目录/解析错误传播与 B1 精确路径基线例外；`make arch-check` 已加入并通过；全量 `go test -race -count=1 ./...`（25 包 ok + 1 包无测试文件）、`make docs-check`、`make validate-spec`、OpenSpec strict 校验与 `git diff --check` 通过；已归档为 [2026-12-22-add-go-architecture-gates](../openspec/changes/archive/2026-12-22-add-go-architecture-gates/tasks.md)。
- 2026-12-22：B2 `domain/im` tasks 3.1/3.2（`[AI写]`）落地：会话/消息/角色/错误枚举，外部引用组合规则，7 类严格类型化 content/meta 校验与 64 KiB/2048 B/8 KiB/SYSTEM 内部路径，UUIDv7/Clock/`SendPolicy`/`MessageEventRecorder` 中性端口与类型化错误；`go test -race -count=1 ./...` 全量通过（待独立评审）。
- 2026-12-22：`0003_im_messaging_baseline` 迁移与真实 PostgreSQL 17 迁移/权限测试落地并通过全量 `go test -race -count=1 ./...`（核心约束/授权 hunk 待人工审查）。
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
