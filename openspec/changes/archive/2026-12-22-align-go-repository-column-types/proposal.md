# Proposal: align-go-repository-column-types

## Why

迁移文件把实体 ID 定义为 PostgreSQL `uuid`，消息 `meta` 为 `jsonb`，API Key `scopes` 为 `text[]`，多个关联/展示列为可空；但 `repository/model` 把这些列全部声明为 `string`，导致仓储 SQL 充斥“翻译层”：

- `id::text AS id`、`WHERE app_id = ?::uuid`；
- `COALESCE(name, '')`、`COALESCE(sender_participant_id::text, '')`；
- `meta::text`、`array_to_json(scopes)::text`。

这些转换让模型与数据库真实列型脱节、可空值被迫伪装为空串，并增加每次读写的心智负担。用户已确认三类全改：UUID、可空列、jsonb/text[]；domain 与 HTTP 边界继续使用 `string`，只在 repository mapper 转换一次。

## What Changes

- 规范先行：明确 `repository/model` 的列类型映射与 mapper 唯一转换点，补充“何时允许 SQL cast”的约束。
- `repository/model` 使用原生数据库类型：非空 `uuid` → `uuid.UUID`，可空 `uuid` → `*uuid.UUID`，可空 `text` → `*string`，`jsonb` → `platform/database.JSONB`，`text[]` → `platform/database.TextArray`。
- `internal/platform/database` 新增 `ParseUUID`（保持 canonical 校验）、`JSONB`、`TextArray` 及其单测；不向 repository/model 暴露 `pgx`/`pgtype`。
- identity/im mapper 与仓储清理 `::text`、`::uuid`、`COALESCE(...,'')`、`meta::text`、`array_to_json(scopes)::text` 等投影/参数转换；入口解析 UUID 一次，传给 SQL 的参数使用 `uuid.UUID`/`[]uuid.UUID`。
- 行为保持：非法 UUID 输入、未找到、列表/创建、`TouchLastUsedAt` 等各方法现有错误语义不变；不改 domain/ports/service/handler/HTTP、数据库迁移或 schema。
- 测试补充：平台标量单测、mapper 单测、真实 PostgreSQL 17 round-trip（NULL、jsonb、text[]、UUID 大小写）与回归锁定；架构门禁评估是否需要补 fixture。

## Capabilities

### New Capabilities

（无。本 change 是内部类型对齐重构，不改变对外 HTTP/领域行为；`skip_specs: true`。）

### Modified Capabilities

（无。）

## Non-Goals

- 不改 domain 合同、ports、service、handler、HTTP 响应与错误契约。
- 不改数据库迁移/schema，不引入 AutoMigrate。
- 不实现或修改 B2 `[人写]` 任务 4.1/4.3/5.1/5.3；未完成的 4.1 `message_repository.go` 仅暂时移出工作区、原样放回，不改内容。
- 不做其他字符串/自定义类型重构。

## Impact

- 文档：`openspec/changes/align-go-repository-column-types/*`、`docs/database.md`、`docs/standards/go-engineering.md`、`docs/architecture.md`、`docs/standards/naming-conventions.md`、`docs/changes/README.md`、`docs/current-task.md`。
- 代码：`go/go.mod`/`go.sum`（新增 `github.com/google/uuid v1.6.0`）、`go/internal/platform/database/`、`go/internal/modules/{identity,im}/repository/model/*`、`go/internal/modules/{identity,im}/repository/{mappers.go,*_repository.go}`（排除 4.1 `message_repository.go`）。
- 测试：`go/internal/platform/database/*_test.go`、identity/im repository 单测、`go/test/integration/`（真实 PostgreSQL 17 round-trip 与回归）、`go/test/architecture/`（如补门禁 fixture）。
