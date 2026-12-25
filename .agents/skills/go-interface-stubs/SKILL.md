---
name: go-interface-stubs
description: Use when a Go concrete type must implement an interface, the compiler reports "does not implement ... (missing method ...)", or the user asks to generate interface method stubs in VS Code/gopls or via CLI.
---

# Go 接口实现与 stub 生成

## 目标

用接口声明得到准确方法签名，再填写实现；不靠记忆抄签名，不改接口迁就实现。

## 步骤

### 1. 找接口，选最小接口

- 在本仓库先看 `go/internal/modules/<module>/domain/ports.go`，用 `rg -n "type .* interface"` 定位接口。
- 组合接口会展开嵌入接口。例如 `MessageRepository` = `MessageCommandRepository`（4 个写入方法）+ `MessageHistoryReader`（`ListHistory`），共 5 个方法。只实现发送写入时，断言应选 `im.MessageCommandRepository`，不要选组合接口。
- 接口合同留在 domain，具体实现放 `repository/`、`service/` 或测试 fake；不要为了让实现通过而改接口。
- 新增或重命名方法时，名称必须一眼看出 CRUD 动作和操作对象：`Create*`、`Get*`/`List*`、`Update*`、`Delete*`；不存在才创建用 `Create*IfAbsent`，加锁读取用 `Get*ForUpdate`。读/改能力策略写全名 `GetCurrentPolicy`/`UpdatePolicy`，不要省略 `Policy`；一次写多张表或关键字段时在名称里写出目标表或字段，例如 `CreateVersionAndUpdateHead`（插入版本并更新 head）；追加写事件用 `Create<Event>`（`CreatePolicyAuditEvent`）对齐底层 `CreateAuditEvent`。领域动作 `Authorize*`/`Validate*` 保留自然动词，不硬套 CRUD。避免 `Ensure*`、`Advance*`、`Insert*` 等需要额外翻译的名字；改接口名要同步 `ports.go`、design 端口表、tasks 与 [naming-conventions.md](../../../docs/standards/naming-conventions.md)。

### 2. 先查 `[人写]` 归属

- 若当前 OpenSpec change 的 `tasks.md` 把该核心标为 `[人写]`，未经用户明确改标，不要生成或改写核心 SQL/事务实现。只提供生成命令、方法清单或检查结果，让用户自己实现。
- `[AI写]` 或非核心任务可以生成骨架并补实现，但仍需遵守测试与架构门禁。

### 3. 用工具生成 stub

- **VS Code**：光标放在具体类型名上（如 `type MessageRepository struct` 的 `MessageRepository`），按 `Cmd+Shift+P`，执行 `Go: Generate Interface Stubs`，选择最小接口。底层是 `gopls.implement_interface`，需要 gopls ≥ v0.23。
- **不要使用 `Cmd+.` / Code Action 的 "Implement interface"**：VS Code Go + gopls 当前没有这个动作，常见回答会误报。命令面板没有该项时，检查 `gopls version`、执行 `Go: Locate Configured Go Tools`、`Go: Restart Language Server`；更新命令：`go install golang.org/x/tools/gopls@latest`。
- **CLI fallback**：`go install github.com/josharian/impl@latest`，然后在 `go/` 目录执行：
  `impl 'r *Type' 'github.com/MrBigPorter/cairn/go/internal/modules/<module>/domain.Interface'`
- 生成器只负责签名和占位函数体。不要留下空返回假装实现；填真实逻辑，或临时 `panic("not implemented")` 让测试明确失败。

### 4. 处理 import 与编译期断言

- 本仓库 domain 的真实包名是 `im` 与 `identity`，不是 `imdomain` / `identitydomain`；后者只是显式 import alias。VS Code 自动导入按真实包名工作：先写 `im.` 用 Quick Fix；需要 alias 时手动补 import 行或复制现有文件。import 路径必须是完整的 `github.com/MrBigPorter/cairn/go/internal/...`。
- 断言只做编译期检查、不执行：
  `var _ im.MessageCommandRepository = (*MessageRepository)(nil)`。
  `(*MessageRepository)(nil)` 是把 `nil` 转成 `*MessageRepository` 类型的空指针；`var _` 丢弃值，让编译器检查指针方法集合。
- 方法可以写在同一个 package 的任意文件；receiver 与断言一致，通常用指针接收者。组合接口断言要求所有嵌入方法都存在，不能只满足一半。
- 断言可选；不加时，装配处把具体类型赋给接口时编译器仍会检查。

### 5. 验证

- 格式化：`gofmt -w <file>` 或 VS Code Format Document。
- 运行相关测试：在仓库根目录执行 `cd go && go test ./internal/modules/<module>/...`；新增/移动 Go 文件时在仓库根目录运行 `make arch-check`。
- 确认没有遗留未使用 import；接口变更时重新生成而不是手改签名制造“能编译”的假象。
- 最后检查 `git diff --check`，并确认没有误改 `[人写]` 文件。

## 常见错误

| 现象 | 原因与修正 |
|---|---|
| 写 `imdomain.` 后 VS Code 不能自动导入 | 真实包名是 `im`；写 `im.` 自动导入，或手动加 alias |
| 断言报 missing `ListHistory` | 断言了组合接口 `MessageRepository`；4.1 应断言 `MessageCommandRepository`，或补齐历史实现 |
| 以为 `Cmd+.` 有 Implement interface | 没有；使用命令面板 `Go: Generate Interface Stubs` |
| 生成的方法全是空 return 就结束 | 编译通过但业务错误；填写实现并跑测试 |
| 自动修改了 `[人写]` 核心 | 违反项目分工；未经明确改标只能提供命令与签名清单 |
