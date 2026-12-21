# 当前任务

> 更新时间：2026-12-22（IM B2 设计已确认；0003 迁移与真实 PostgreSQL 17 迁移/权限测试、domain 3.1/3.2 类型/校验/端口、仓储 4.2/4.4 查询/通用创建与事务适配器已落地；Go 数据访问已统一 GORM v2，`align-go-data-access-gorm` 实施完成且独立评审无阻塞项；`harden-go-runtime-encapsulation` 实施完成待独立评审；`migrate-go-module-layout` 已完成一次性目录迁移并删除 `internal/gateway`，fresh 独立评审 0 Critical / 0 Important / 1 Minor 延后，待鉴权关键 hunk 人工复核；下一步由人实现 B2 4.1/4.3 核心 SQL，配置拆分另立 change）
> 本文件只记录“现在做到哪、下一步做什么”；详细规格以 OpenSpec change 为准，不在此复述。

## 当前阶段

- **已完成**：IM B1 `add-im-foundation` 已归档为 [2026-12-21-add-im-foundation](../openspec/changes/archive/2026-12-21-add-im-foundation/tasks.md)，主 spec 为 [openspec/specs/im-foundation/spec.md](../openspec/specs/im-foundation/spec.md)。
- **下一步迭代**：IM B2（总设计 change：`add-im-core`）
- **OpenSpec change**：`add-im-messaging`（`align-go-data-access-gorm` 独立评审完成待归档、`harden-go-runtime-encapsulation` 实施完成待独立评审、`clarify-go-module-layering` 规范文档已落地待人工确认、`migrate-go-module-layout` 实施完成且 fresh 独立评审通过待鉴权 hunk 人工复核；`add-go-architecture-gates` 已归档）
- **规格入口**：[openspec/changes/add-im-messaging/tasks.md](../openspec/changes/add-im-messaging/tasks.md)
- **设计入口**：[openspec/changes/add-im-messaging/design.md](../openspec/changes/add-im-messaging/design.md)
- **架构门禁入口**：[openspec/changes/archive/2026-12-22-add-go-architecture-gates/tasks.md](../openspec/changes/archive/2026-12-22-add-go-architecture-gates/tasks.md)
- **状态**：🟨 B2 实施中：`0003_im_messaging_baseline` 迁移与真实 PostgreSQL 17 迁移/权限测试（含约束、失败注入与 dirty 恢复）、`domain/im` tasks 3.1/3.2（枚举/外部引用/严格 payload/meta 校验/中性端口/类型化错误）、仓储 4.2/4.4（会话/成员/历史分页查询、keyset 列表与批量最后消息、通用创建事务与 Transactor）已落地并通过全量 `go test -race -count=1 ./...`；迁移核心约束/授权 hunk 与 domain 类型化 meta 契约已人工复审通过，tasks 2.1、4.2、4.4 已勾选，D6 已确认；`add-go-architecture-gates` 已实施完成并归档（过渡期目录规则、IM domain 按聚合/概念重排、`go/test/architecture` 门禁与 `make arch-check`）；Go 数据访问已按 `align-go-data-access-gorm` 全面统一为 GORM v2（平台层仅暴露 GORM 入口与事务、补齐 `repository/{identity,im}/model`、全部仓储/Transactor/集成测试迁移、架构门禁 model 边界、文档口径同步），实施任务已勾选，fresh 独立评审无阻塞项（3 项 Minor 已收尾），待归档；Go 目录已按 `migrate-go-module-layout` 一次性迁移到 `internal/platform` + `internal/modules/{identity,im,audit}` + `internal/apps`（删除 `internal/gateway`、拆分 identity handler/DTO/errors/credentials、鉴权判定下沉 service/domain、审计经 domain 端口 + `modules/audit/adapter`、IM participant adapter 解耦、架构门禁零白名单并新增跨模块 import 规则），fresh 独立评审 0 Critical / 0 Important / 1 Minor 延后，待鉴权关键 hunk 人工复核后归档；下一步由人实现 4.1/4.3 核心 SQL，其余 `[AI写]` 细节与 `[人写]` 核心按 tasks.md 推进。

## 下一步

- [ ] 按 tasks.md 推进第 4/5 节：由人实现 `[人写]` 4.1/4.3 核心 SQL（幂等/seq/消息插入与单聊 get-or-create），AI 在其端口上补齐 5.2/5.4 等用例与测试
- [ ] 完成 `migrate-go-module-layout` 鉴权关键 hunk 人工复核，通过后勾选 1.4 并归档（fresh 独立评审已完成：0 Critical / 0 Important / 1 Minor 延后）
- [ ] 另行立项拆分 `platform/config` 服务专属配置（本轮明确不做）
- [ ] 完成 `harden-go-runtime-encapsulation` fresh 独立评审，并另行安排其代码修复（含 GORM debug `Raw Scan` 参数脱敏等），不混入本轮结构迁移
- [ ] 人工确认 `add-platform-architecture` 与 `clarify-go-module-layering` 冻结规范
- [ ] 后续按路线图推进 B3–B7 与 I5–I8 核心链路

## 最近完成

- 2026-12-22：`migrate-go-module-layout`（`[AI写]`，鉴权关键 hunk 待人审）完成一次性 Go 目录迁移：新建 `platform/requestcontext` 中性身份（含 `participant_id`）；identity/im domain/service/repository/model/token 迁入 `internal/modules` 并按概念拆分 identity domain 泛名文件；token handler 拆为薄 handler + `token_dto.go`/`errors.go`/`credentials.go`；鉴权验签/回查/scope/participant 与资源授权判定下沉 identity service/domain，handler 仅协议适配并写内部 header + requestcontext；审计经 identity domain 端口 + `modules/audit/adapter` 保持事件名/字段/脱敏；IM participant 仓储改自有类型并经 `modules/im/adapter` 实现 identity 端口；health handler 迁入 `apps/gateway/router`；删除整个 `internal/gateway`；`go/test/architecture` 移除 legacy 白名单/例外与并存规则、拒绝 `gateway/**`、新增仅 adapter→consumer domain 跨模块 import 门禁；全量 `go test -race -count=1 ./...`（真实 PostgreSQL 17 集成）、`make arch-check`、`make docs-check`、`make validate-spec`、OpenSpec strict 与 `git diff --check` 通过；fresh 独立评审 0 Critical / 0 Important / 1 Minor（`duration_ms` 计时起点差异）延后；B2 `[人写]` 4.1/4.3/5.1/5.3 与 hardening 延后修复未动；已提交 `5aadb60`。
- 2026-12-22：`clarify-go-module-layering`（`[AI写]`，纯文档）收敛 Go 模块分层规范：`architecture.md` §7.1/§7.2/§7.4 明确薄 handler、DTO/domain/repository model 分离与显式 mapper、`platform/requestcontext`（identity 写入/其他模块只读）与 `platform/requestid` 边界、进程级 `/health` `/ready` 探针归 `apps/<process>/router`、目标结构不设 `transport/`，并在 §7.2 增加 `internal/gateway/*` → 目标目录归属表（含 `transport`、`gateway/middleware`、`health_handler` 的拆分去向）；`go-engineering.md` §3 补 Handler/DTO/mapper、校验、模块 `errors.go`、鉴权/凭据协议文件与审计经 service/domain 端口规则；`naming-conventions.md` 禁止目标结构 `transport/` 并补协议与探针文件命名；`testing-standards.md` 补 DTO/mapper 测试与架构门禁覆盖；不改 `.go`/`.py`、迁移、B2 `[人写]` 核心或 hardening 状态。
- 2026-12-22：`harden-go-runtime-encapsulation`（`[AI写]`）实施完成待独立评审：安全 GORM 日志（默认静默、慢查询/错误、请求 `req_id`、debug 脱敏、不记参数）与 DB options；仓储 `Resolve`/`IsNotFound`、UUID 大小写修复、事务 commit/rollback 失败测试；补齐 `RateLimit`/`Timeout`/`BodyLimit`/`CORS` 中间件与固定链顺序；`platform/requestid`、`platform/response`（`WriteJSON`/`WriteNoContent`/`OK`/`Created`）、`apperror` 防重复写与 5xx 超时安全日志；新增 `internal/apps/{gateway/{app,router},identityctl/app,migrate/app}` 进程壳并精简 `cmd/*/main.go`；B2 `[人写]` 4.1/4.3/5.1/5.3 未动。
- 2026-12-22：`align-go-data-access-gorm`（`[AI写]`）实施完成并通过 fresh 独立评审（无阻塞项，3 项 Minor 已收尾；待归档；已提交 `5aadb60`）：Go 数据访问全面统一为 GORM v2——`internal/platform/database.Open` 内部经 `pgxpool` + `stdlib.OpenDBFromPool` + `gorm.io/driver/postgres` 获取 `*gorm.DB`，停用 AutoMigrate/隐式关联/默认事务并静默 SQL 日志，关闭顺序先 GORM/`sql.DB` 后 pool 且幂等；平台层提供 `WithinTransaction`/`FromContext`/`SQLState`/`SchemaProbe`，删除 `NewPool`/`Executor`/`ExecutorFromContext`/旧 `TxManager`；新增 `repository/{identity,im}/model` 并由显式 mapper 转换；identity/im 全部仓储与 Transactor 改注入 `*gorm.DB`，简单 CRUD 走模型、复杂 SQL 走同事务参数化 Raw/Exec/Clauses，错误经 `gorm.ErrRecordNotFound`/SQLSTATE 翻译且不泄露驱动细节；集成测试与 CLI 装配全部迁移，新增真实 PostgreSQL 17 模型+Raw 同事务/回滚/嵌套/panic/ctx 取消/错误翻译/日志脱敏/关闭幂等测试；架构门禁允许 `repository/.../model` 并拒绝跨层/跨模块导入；ADR/现行文档与活跃 change 同步 GORM 口径；全量 `go test -race -count=1 ./...`（26 包 ok + 2 包无测试文件）、`make docs-check`、`make validate-spec`、`make arch-check`、OpenSpec strict 与 `git diff --check` 通过；B2 `[人写]` 4.1/4.3/5.1/5.3 未代写。
- 2026-12-22：B2 仓储 4.2/4.4（`[AI写]`）落地：在 `domain/im/ports.go` 定义 Transactor、消息/会话命令/查询/创建端口及输入类型；新增 `repository/im` 的 `conversation_query_repository.go`、`message_history_repository.go`、`conversation_creation_repository.go`、`transaction.go`、`mappers.go`、`errors.go`；真实 PostgreSQL 17 集成测试覆盖会话/成员读取、归档过滤、keyset 列表与 tie-break、批量最后消息、历史三类分页与非法游标、三类会话创建、去重/校验/角色、失败回滚与跨 app 隔离；Transactor 单元测试验证错误映射不泄露内部原因；全量 `go test -race -count=1 ./...`、`make docs-check`、`make validate-spec`、`make arch-check`、OpenSpec strict 与 `git diff --check` 通过；顺带修复 `internal/gateway/token/token_test.go` `flipLast` 的既有随机失效（改为翻转解码字节，`-count=100` 通过）；勾选 tasks.md 4.2/4.4，4.1/4.3 `[人写]` 核心未动。
- 2026-12-22：完成 `0003` 核心约束/授权与 `domain/im` 类型化 meta 契约人工复审：确认同 app 复合外键（含延迟幂等外键）、名称/媒体控制字符与类型化 meta CHECK、`messages`/`message_idempotency` 仅 SELECT/INSERT 授权及 domain 校验边界；勾选 tasks.md 2.1，开始整理第 4 节仓储接口与事务边界。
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
