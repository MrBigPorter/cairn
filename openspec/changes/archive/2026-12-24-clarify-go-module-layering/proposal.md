# Proposal: clarify-go-module-layering

## Why

`add-platform-architecture` 已冻结 `internal/platform` + `internal/modules/<capability>` + `internal/apps/<process>` 目标结构，但现有权威文档对“实际落位”的说明仍有歧义：

- 当前代码仍保留 `internal/gateway/*` 过渡路径；`internal/gateway/transport`、`internal/gateway/middleware` 与 `internal/gateway/handler/health_handler.go` 的最终归属不清楚。
- handler 已要求只做协议层，但 DTO、显式 mapper、模块错误映射、凭据解析、鉴权适配与响应写出各自放在哪一层没有集中说明，新代码容易继续把多职责塞进 `*_handler.go`。
- 跨模块请求身份的目标是 `platform/requestcontext`，但当前 identity 鉴权中间件仍自建 context；已存在的 `platform/requestid` 也未列入目标目录树。
- `internal/gateway/*` 到目标目录的归属只在历史 change design 中零散记录，缺少权威映射表。

本 change 只收敛规范与文档，不迁移、不重构任何 `.go` 代码，也不触碰 B2 `[人写]` 核心任务或 `harden-go-runtime-encapsulation` 的既有评审状态。

## What Changes

- 在 [docs/architecture.md](../../../../docs/architecture.md) §7.1/§7.2/§7.4 明确模块竖切、handler 协议边界、DTO/domain/repository model 分离、显式 mapper、模块路由注册与 composition root；同步修订目标目录树并补 `platform/requestid`、进程级 `/health` `/ready` 探针归属与现有 `internal/gateway/*` → 目标目录映射表。
- 在 [go-engineering.md](../../../../docs/standards/go-engineering.md) §3 明确 Handler/DTO 与协议适配规则：薄 handler、`<resource>_dto.go` 的 DTO+mapper、校验分工、响应/错误唯一出口、模块 `handler/errors.go`、鉴权与凭据解析归模块 handler、审计经 service/domain 端口；明确 `internal/gateway/transport` 与 `internal/gateway/middleware` 仅为过渡路径。
- 在 [naming-conventions.md](../../../../docs/standards/naming-conventions.md) §2/§3 禁止目标结构新增泛名 `transport/` 目录，补充 DTO/mapper、模块错误映射、鉴权/凭据协议文件与进程探针文件名规则，并明确过渡白名单只减不增、迁移后清零。
- 在 [testing-standards.md](../../../../docs/standards/testing-standards.md) 补充 DTO/mapper 测试要求与架构门禁覆盖说明。
- 更新 [docs/changes/README.md](../../../../docs/changes/README.md)、[docs/current-task.md](../../../../docs/current-task.md)；CLAUDE.md 只保留对权威文档的链接。

## Capabilities

### New Capabilities

（无。本 change 只收敛规范与文档，不改变运行时行为；`skip_specs: true`。）

### Modified Capabilities

（无。）

## Non-Goals

- 不修改任何 `.go`/`.py` 文件、迁移、配置、依赖或测试；不迁移目录。
- 不处理 `harden-go-runtime-encapsulation` 独立评审发现的代码问题，不更新该 change 的任务状态。
- 不代写或改动 B2 `[人写]` 核心任务（4.1/4.3/5.1/5.3）。
- 不引入 DI 容器、装饰器、反射式模块扫描或数字错误封套；Nest 概念映射只作为职责解释。
- 不提交、推送或合并任何变更。

## Impact

- `openspec/changes/clarify-go-module-layering/`：新增 proposal、design、tasks 与元数据。
- 权威文档：`docs/architecture.md`、`docs/standards/go-engineering.md`、`docs/standards/naming-conventions.md`、`docs/standards/testing-standards.md`。
- 入口/台账：`docs/changes/README.md`、`docs/current-task.md`；`CLAUDE.md` 仅按需补链接。
- 代码与契约：无 `.go`/`.py` 变更，无 API/错误契约变更。

## References

- 架构总纲：[docs/architecture.md](../../../../docs/architecture.md) §7
- 既有架构冻结：[add-platform-architecture/design.md](../2026-12-24-add-platform-architecture/design.md)
- 命名规范：[docs/standards/naming-conventions.md](../../../../docs/standards/naming-conventions.md)
- Go 工程规范：[docs/standards/go-engineering.md](../../../../docs/standards/go-engineering.md)
- 测试规范：[docs/standards/testing-standards.md](../../../../docs/standards/testing-standards.md)
- 开发闭环：[docs/standards/development-loop.md](../../../../docs/standards/development-loop.md)
