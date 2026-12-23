# Proposal: add-platform-architecture

## Why

仓库在系统级架构与目录分层冻结前就已落地 IM B1 身份/鉴权实现（`ffdba94` 及工作区并行会话改动）。继续按现有 `internal/gateway/<layer>/<capability>` 结构扩展，会让后续会话、消息、工具、RAG、长任务各自临时决定 model、middleware、cache、bloom、errors、response、outbox、对象存储与 worker 的位置，产生重复包、跨模块直连与依赖环。

本 change 先从中台视角一次性冻结未来所有已知落点的架构与目录规则，后续新能力按目录直接添加；本次只改文档，不迁移、不重构任何 `.go` 代码，也不触碰已有未提交修改。

## What Changes

- 确立整体结构：`internal/platform`（跨服务基础设施，不放业务）+ `internal/modules/<能力>`（中台能力域）+ `internal/apps/<进程>`（进程壳与 composition root）。
- 明确未来概念落位：model、pkg、middleware、cache、bloom、errors、response、config、client、outbox、worker、storage、token/auth、可观测性与测试。
- 固化依赖与边界规则：分层方向、跨模块端口特例、跨服务边界、`platform` 无环依赖矩阵、预留目录与模块拆分演化规则。
- 将目标目录树写入 [docs/architecture.md](../../../../docs/architecture.md) §7.2，并同步命名规范、Go 工程规范与数据库所有权登记；本 change 的 [design.md](design.md) 记录决策与现有实现到目标的映射。
- 预留目录只冻结归位规则，不提交空目录、不提前实现；代码迁移由后续独立 change 承接。

## Capabilities

### New Capabilities

（无。本 change 为架构与目录规范冻结，不改变任何运行时行为；`skip_specs: true`。）

### Modified Capabilities

（无。）

## Non-Goals

- 不迁移、重命名或重构现有 Go 代码；`cmd/gateway`、`internal/gateway`、`internal/platform` 当前结构与行为保持不变。
- 不实现 cache、bloom、objectstore、websocket、metrics、tracing、outbox 等预留能力，不引入新依赖（Redis、MQ、OTel 等仍后置）。
- 不新增独立架构文档，不复制权威文档规则；不修改并行会话的未提交代码与文档。
- 不提交、推送或合并任何代码变更。

## Impact

- `openspec/changes/add-platform-architecture/`：新增本 change 的 proposal、design、tasks 与元数据。
- `docs/`：[architecture.md](../../../../docs/architecture.md) §7.1/§7.2/§7.4、[naming-conventions.md](../../../../docs/standards/naming-conventions.md) §2/§3、[go-engineering.md](../../../../docs/standards/go-engineering.md) §1–§5、[database.md](../../../../docs/database.md) §1、[changes/README.md](../../../../docs/changes/README.md)、[current-task.md](../../../../docs/current-task.md) 同步更新。
- 代码与契约：无 `.go` 文件变更，无 API/错误契约变更；文档明确区分“目标结构”与“当前实现”。

## References

- 权威来源表：[docs/README.md](../../../../docs/README.md)
- 架构总纲：[docs/architecture.md](../../../../docs/architecture.md) §7
- 命名规范：[docs/standards/naming-conventions.md](../../../../docs/standards/naming-conventions.md)
- Go 规范：[docs/standards/go-engineering.md](../../../../docs/standards/go-engineering.md)
- 数据库基线：[docs/database.md](../../../../docs/database.md)
- 开发闭环：[docs/standards/development-loop.md](../../../../docs/standards/development-loop.md)
