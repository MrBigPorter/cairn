# Design: add-go-architecture-gates

## Context

[add-platform-architecture](../2026-12-24-add-platform-architecture/design.md) 已冻结目标目录树 `internal/platform` + `internal/modules/<capability>` + `internal/apps/<process>`，并约定现有 `internal/gateway` 实现由后续独立迁移 change 承接。但 [go-engineering.md](../../../../docs/standards/go-engineering.md) 同时写着「新代码按目标结构落位」，与 B2 继续在 `internal/gateway` 落地 domain/service/repository/handler 的现状冲突。命名规范对 domain 文件的聚合/概念规则也只靠人工评审，本次 `domain/im` 已出现按语法种类归堆和孤儿测试文件。

## Decisions

### D1 过渡期路径规则

- 迁移 change 完成前，现有 gateway 模块（identity、im 及 B2 后续 service/repository/handler）统一留在 `internal/gateway` 白名单；迁移时由独立 change 一次整体搬到 `internal/modules`。
- 不允许为同一模块并行创建 `internal/modules` 副本，避免双目录长期并存。
- 白名单之外的新模块/新进程才按目标结构落位；`internal/platform` 现有包保持不变。
- 架构检查以明确白名单固定当前允许的遗留路径，并允许未来按目标结构的 `modules/`、`apps/`、`platform/` 根目录。

### D2 domain 文件按聚合/概念命名

`domain/im` 保留包路径与全部导出符号，按概念拆分为：

| 文件 | 主职责 |
|---|---|
| `conversation.go` | 会话类型/状态、`ExternalReference`、`Conversation`、外部引用与名称校验、会话上限 |
| `conversation_member.go` | `MemberRole`、`ConversationMember`、禁言边界 |
| `conversation_sequence.go` | `ConversationSequence` |
| `message.go` | 消息类型、`Message`、`MessageMeta`、content/meta 校验、消息与历史上限 |
| `idempotency.go` | 幂等键长度上限与 `ValidIdempotencyKey` |
| `errors.go` | `ErrorCode`、`DomainError`、哨兵错误、`CodeOf` |
| `ports.go` | 现有中性端口及端口输入/事件类型，保持不变 |
| `participant.go` | B1 参与者模型，保持不变 |

测试按同名规则拆分：`conversation_test.go`、`conversation_member_test.go`、`message_test.go`、`idempotency_test.go`、`errors_test.go`、`ports_test.go`、`participant_test.go`；删除 `types_test.go` 与旧的泛名源文件。测试函数名与断言不变，避免改变既有证据覆盖。

### D3 全仓架构门禁

新增 `go/test/architecture`（外部测试包，纯标准库），每次 `go test ./...` 扫描整个 `go/internal`：

1. **domain 文件名黑名单**：禁止 `types.go`、`entities.go`、`enums.go`、`constants.go`、`validation.go`、`models.go`、`common.go`、`helpers.go` 等按语法种类/泛名归堆文件；`X_test.go` 同样按去掉 `_test` 后的名字检查，避免在基线源文件旁新增 `types_test.go` 绕过。B1 遗留的 `gateway/domain/identity/{types,entities}.go` 作为精确路径基线例外登记，不允许在该路径新增同类文件，迁移 change 时清零。
2. **测试配对**：domain 下 `X_test.go` 必须存在同名 `X.go`；`architecture_test.go` 作为专门架构测试文件显式例外；B1 遗留的 `gateway/domain/identity/identity_test.go` 登记为精确路径基线例外，迁移 change 时清零。
3. **domain import 边界**：只允许标准库，禁止跨 domain、Gin、pgx、config 等非标准库依赖。
4. **目录白名单**：校验 `go/internal` 下所有目录（包括不含 Go 文件的目录），只允许现有遗留 gateway 目录与目标顶层结构；`internal/gateway/{domain,service,repository,handler}` 下模块仅允许 `identity`、`im`，并保留现有共享目录；禁止新增任意顶层或泛名目录。目标 `modules/<capability>` 与遗留 gateway 同模块不得并存：迁移前扫描同时发现两者时失败，要求由独立迁移 change 一次整体搬迁。只作为父容器的结构目录（如 `gateway/domain`、`modules/<capability>`、`apps/<process>`）不得直接放 Go 文件。
5. **检查自测**：扫描函数接收根目录参数，反例测试用 `t.TempDir()` 构造违规目录，证明每条规则会失败；缺失根目录与 Go 解析错误返回 error。

`make arch-check` 作为便捷入口；`make test` / `make test-go` 通过 `go test ./...` 自动包含，不提供绕过式默认门禁。当前无 CI，本地 `make test` 与开发闭环评审仍是执行入口；后续引入 CI 时直接复用 `make test`。

### D4 规则与门禁同源

- 路径与命名规则的权威仍是 `architecture.md` §7.2 与 `naming-conventions.md` §3.2；其他文档只写过渡期说明或链接，不复制完整规则。
- 后续修改规则必须在同一 change 更新 `go/test/architecture` 与反例测试；逃逸问题按 `development-loop.md §7` 回灌为永久检查。

## Risks

| 风险 | 约束 |
|---|---|
| 白名单过宽导致新增任意目录不被发现 | 顶层与 gateway 层按明确前缀/模块枚举检查，反例覆盖 |
| 扫描排除测试导致规则误报 | `architecture_test.go` 显式例外；其他专门测试如出现须在规范中登记后同步检查 |
| 文件重排意外改行为 | 只移动声明；导出符号不变；既有测试函数与全量 `go test -race -count=1 ./...` 通过 |
| 新规则与 legacy B1 冲突 | 不改 B1 源文件；现有 `identity/architecture_test.go` 保留，`identity` 的泛名文件与孤儿测试按精确路径基线例外登记，迁移 change 时清零 |

## Open Questions

- 无阻塞项；迁移 change 的具体批次仍按 `add-platform-architecture` 后续任务推进。
