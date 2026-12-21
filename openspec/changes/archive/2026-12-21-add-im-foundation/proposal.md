# Proposal: add-im-foundation

## Why

IM 首版从零实现，B1 必须先建立所有后续阶段共用的平台地基：应用/主体/参与者身份模型、API 鉴权与 principal 解析、统一错误体与 request id、结构化日志与脱敏、health/ready、PostgreSQL 迁移基线以及纯 Go 测试基线。缺少这些基线，后续会话、消息、策略与实时阶段会各自造身份与运行时约定，并与 JoyMini 旧设计的身份混乱问题重复。

## What Changes

- 定义 app/principal/participant 抽象及 API 鉴权、principal 解析与服务端拒绝规则。
- 建立 Go Gateway 的统一错误体、request id、结构化日志与脱敏、health/ready 与优雅退出基线。
- 建立 IM PostgreSQL 迁移基线、迁移不可变与启动校验、生产安全闸门。
- 建立 IM 首版的纯 Go 单测/集成/契约/e2e 测试基线与测试替身约定。

## Capabilities

### New Capabilities

- `im-foundation`：IM 平台地基与身份模型、访问基线、运行时与迁移基线。

### Modified Capabilities

（无。B1 新建 IM 专用能力；I5 `runtime-foundations` 的通用服务基线保持独立，本阶段只复用其约束，不改变其行为。）

## Non-Goals

- 不实现会话、消息、成员、群组、策略规则、实时事件、附件或语音业务（由 B2–B7 承接）。
- 不实现完整多租户 RBAC、低代码后台、管理控制台或前端。
- 不引入 Redis、Celery、外部消息队列，不直接访问 JoyMini 数据库。
- 不修改、不启动 Python 服务；IM 首版为纯 Go。

## Impact

- `go/`：新增或扩展 IM Gateway 的身份、鉴权、运行时与迁移基础；不改变既有契约行为。
- `docs/`、`contracts/`：按对应设计章节同步错误、环境、数据库、测试与运维文档。
- 契约与兼容：遵循 [architecture.md](../../../../docs/architecture.md)、[contracts.md](../../../../docs/contracts.md)、[database.md](../../../../docs/database.md)，不破坏 I4/I5 既有契约。

## References

- IM 总设计第 1 章：[../add-im-core/design.md](../../add-im-core/design.md)（范围、JoyMini 审计与硬不变量 I1–I12）
- 规范：[testing-standards.md](../../../../docs/standards/testing-standards.md)、[development-loop.md](../../../../docs/standards/development-loop.md)
