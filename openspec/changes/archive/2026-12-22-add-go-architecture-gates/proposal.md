# Proposal: add-go-architecture-gates

## Why

`domain/im` 的新增文件按 `constants.go`、`enums.go`、`entities.go`、`validation.go` 机械拆分，不符合 [naming-conventions.md](../../../../docs/standards/naming-conventions.md) §3.2 的「domain 按聚合/概念命名」规则；`types_test.go` 对应的 `types.go` 已删除，测试文件名因此失去对应源文件。

同时，[architecture.md](../../../../docs/architecture.md) §7.1 标注当前实现仍在 `internal/gateway`、迁移由后续独立 change 执行，而 [go-engineering.md](../../../../docs/standards/go-engineering.md) 写「新代码按目标结构落位」，导致过渡期路径存在两种解释。路径与命名目前主要依靠人工记忆和评审，没有可执行检查，无法保证每个 change 都保持统一。

本 change 固化用户确认的过渡期规则：现有 gateway 模块（identity、im 及 B2 后续 service/repository/handler）统一留在 `internal/gateway` 白名单，迁移 change 完成时一次整体迁移；不并行创建两套目录。同时把可机器检查的规则落到全仓测试，并把 `domain/im` 文件按聚合/概念重排。

## What Changes

- 更新规范文档，明确过渡期遗留路径白名单、domain 文件禁止按语法种类归堆、测试文件与源文件同名配对规则，并把架构检查纳入归档前门禁。
- 按聚合/概念重排 `go/internal/gateway/domain/im` 源文件与测试文件，保持所有导出符号和校验行为不变。
- 新增 `go/test/architecture` 全仓检查：domain import 边界、泛名文件与测试配对、目录白名单；检查自身带违规 fixture 反例测试。
- 在 [Makefile](../../../../Makefile) 增加 `arch-check` 便捷目标；`make test` / `make test-go` 继续通过 `go test ./...` 强制覆盖该包。

## Capabilities

### New Capabilities

（无。本 change 为目录规则、门禁测试与不变行为重构，不改变运行时契约；`skip_specs: true`。）

### Modified Capabilities

（无。）

## Non-Goals

- 不迁移 `internal/gateway` 到 `internal/modules`，不改目标架构的迁移顺序与映射。
- 不改 `domain/im` 的导出 API、校验逻辑、错误映射或数据库行为。
- 不接入 CI 平台或新增第三方依赖；不修改 `[人写]` 核心实现。
- 不删除 B1 已有的 `domain/identity/architecture_test.go`。

## Impact

- `openspec/changes/add-go-architecture-gates/`：新增本 change 文档。
- `docs/`：`standards/go-engineering.md`、`standards/naming-conventions.md`、`standards/development-loop.md`、`architecture.md`、`current-task.md`；根目录 `CLAUDE.md`。
- 代码：`go/internal/gateway/domain/im/*.go`（仅文件重排与测试拆分）、`go/test/architecture/*_test.go`、`Makefile`。
