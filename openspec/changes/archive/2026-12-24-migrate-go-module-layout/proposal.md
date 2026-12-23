# Proposal: migrate-go-module-layout

## Why

`add-platform-architecture` 已冻结 `internal/platform` + `internal/modules/<capability>` + `internal/apps/<process>` 三层结构，`clarify-go-module-layering` 已明确 handler/DTO/协议适配、请求上下文与过渡目录归属。但当前工作区仍处于新旧结构并存状态：

- 业务代码仍全部位于过渡目录 `internal/gateway/*`（identity/im 的 domain、identity 的 service、identity/im 的 repository、token、handler、鉴权中间件、transport）。
- 目标目录 `internal/modules/{identity,im}`、`internal/platform/requestcontext`、`modules/audit/adapter` 尚未建立；`im/repository/participant_repository.go` 直接依赖 identity domain，违反跨模块规则。
- identity domain 的 `types.go`、`entities.go`、`identity_test.go` 仍依赖架构门禁的精确路径例外；`internal/gateway/transport` 与自建请求身份 context 仍是新代码的错误模板。

本 change 一次性完成整体迁移并删除 `internal/gateway/*`，让代码与既定目标分层一致，架构门禁回到零白名单、零 legacy 例外。

## What Changes

- 新建 `internal/platform/requestcontext` 作为跨模块唯一中性请求身份通道；新增 `modules/identity/{domain,service,repository,token,handler}`、`modules/im/{domain,repository,adapter}` 与 `modules/audit/adapter`。
- 搬迁 identity/im 现有 domain、service、repository（含 `model/`）、token；按概念拆分 identity domain 泛名文件并拆分测试，移除架构例外；im participant 仓储改为 IM 自有类型，通过 `modules/im/adapter` 实现 identity 端口。
- 拆分 identity token handler 为 handler + `token_dto.go` + `errors.go` + `credentials.go`；把验签/回查/scope/participant 与资源授权判定下沉到 identity service/domain，中间件仅保留协议适配；捕获的协议层早期失败仍通过 service 记录审计。
- 审计从 `transport` 迁出：identity domain 定义审计端口，`modules/audit/adapter` 实现，保持事件名、字段与脱敏行为不变。
- 进程探针 `health_handler` 迁入 `apps/gateway/router`；更新所有 app/CLI/测试装配，删除 `internal/gateway/*`。
- 更新 `go/test/architecture`：删除 legacy 白名单/例外与双目录并存规则，增加跨模块 import 限制；同步权威文档与变更台账。

## Capabilities

### New Capabilities

（无。本 change 为行为保持的结构迁移与架构门禁收紧，不改变对外行为；`skip_specs: true`。）

### Modified Capabilities

（无。）

## Non-Goals

- 不改变路由、请求/响应 DTO 字段、状态码与错误码、内部 header 名称/值、鉴权验签/回查/scope/participant 判定条件、审计事件名/字段、中间件顺序、数据库 schema/migration、配置项或运行行为。
- 不拆分 `platform/config`；服务配置拆分另行立项。
- 不改写 B2 `[人写]` 核心任务（4.1/4.3/5.1/5.3），不处理 `harden-go-runtime-encapsulation` 独立评审发现的代码修复（含 GORM debug `Raw Scan` 参数脱敏）。
- 不引入 DI 容器、反射式模块扫描或新依赖；不提交、推送或合并工作区既有未提交改动。

## Impact

- 新增 OpenSpec change：`openspec/changes/migrate-go-module-layout/`。
- 删除过渡目录 `go/internal/gateway/**`；新增/搬迁 `go/internal/platform/requestcontext`、`go/internal/modules/{identity,im,audit}`；更新 `go/internal/apps/**` 与 `go/test/**` import。
- 收紧 `go/test/architecture` 门禁；同步 `docs/architecture.md`、`docs/standards/{go-engineering,naming-conventions,testing-standards}.md`、`docs/changes/README.md`、`docs/current-task.md` 与 `CLAUDE.md` 现行表述。

## References

- 架构总纲：[docs/architecture.md](../../../../docs/architecture.md) §7
- 分层规范冻结：[clarify-go-module-layering/design.md](../2026-12-24-clarify-go-module-layering/design.md)
- Go 工程规范：[docs/standards/go-engineering.md](../../../../docs/standards/go-engineering.md)
- 命名规范：[docs/standards/naming-conventions.md](../../../../docs/standards/naming-conventions.md)
- 测试规范：[docs/standards/testing-standards.md](../../../../docs/standards/testing-standards.md)
