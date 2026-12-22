# Design: align-go-repository-column-types

## 要做什么

- 规范先行：在 OpenSpec 与现行数据库/GORM/架构/命名文档写清 `repository/model` 与 PostgreSQL 列类型对应规则、mapper 唯一转换点与允许 SQL cast 的条件。
- `repository/model` 使用数据库原生 Go 类型：`uuid.UUID` / `*uuid.UUID` / `*string` / `database.JSONB` / `database.TextArray`。
- 平台层 `internal/platform/database` 提供 `ParseUUID`、`JSONB`、`TextArray`，不暴露 `pgx`/`pgtype`。
- identity/im mapper 负责与 domain `string` 边界转换；仓储入口解析 UUID 一次，清理 SQL 投影与参数转换。
- 保持各方法现有非法输入与查询语义；用真实 PostgreSQL 17 验证 round-trip、NULL、jsonb、text[] 与 UUID 大小写。
- 未完成的 B2 `[人写]` 4.1 `message_repository.go` 暂时移出工作区、记录 sha256，完成后原样放回。

## 不做什么

- 不改 domain/ports/service/handler/HTTP、数据库迁移或 schema。
- 不引入 AutoMigrate，不向 repository/model 暴露 `pgx`/`pgtype`。
- 不实现或改写 B2 `[人写]` 4.1/4.3/5.1/5.3；4.1 文件内容保持逐字节不变。
- 不把所有字符串列改成自定义类型，只处理本次确认的三类列型。

## 核心分工

本 change 为内部类型对齐与样板重构（L1/L2），全部任务 `[AI写]`，关键 SQL/事务 hunk 交人审查；B2 `[人写]` 任务不触碰。阶段性证据与独立评审记录写入 `tasks.md`。

## D1 model 列类型映射

| 数据库列 | model 字段类型 | domain 边界 |
|---|---|---|
| `uuid` 非空 | `uuid.UUID` | mapper 解析/格式化为 `string` |
| `uuid` 可空 | `*uuid.UUID` | mapper 转为 `*string` |
| 可空 `text` | `*string` | mapper 直接转 `*string` |
| `jsonb`（`messages.meta`） | `database.JSONB`（底层 `[]byte`） | mapper 复制字节为 `[]byte`，避免切片别名 |
| `text[]`（`api_keys.scopes`） | `database.TextArray`（底层 `[]string`） | mapper 转为 `[]string`，空数组保持非 nil |

- `github.com/google/uuid v1.6.0` 仅由 model/mapper/repository 使用；domain 与 HTTP 仍只用 `string`，domain 仅标准库门禁不变。
- 可空 UUID 用 `*uuid.UUID` 而非 `uuid.NullUUID`，与现有 `*time.Time`/`*string` 指针风格一致，兼容 GORM 指针扫描。
- `database.JSONB`/`database.TextArray` 放 `internal/platform/database`，属于数据库标量编解码，model 可导入 `platform/database` 与 `google/uuid`，仍只允许同模块 repository 引用 model。
- `JSONB`/`TextArray` 实现 `sql.Scanner`，有意不实现 `sql.Valuer`，避免 pgx 把底层 `[]byte`/`[]string` 误当字符串编码到 `jsonb`/`text[]`；如真实 PG17 集成测试发现编码差异，先补失败测试再调整，不暴露 pgx 类型。
- 新增 `database.ParseUUID(string) (uuid.UUID, bool)`：先用现有 canonical 正则校验，再 `uuid.Parse`，避免 `uuid.Parse` 放宽输入格式。

## D2 mapper 与 SQL 边界

- mapper 是 UUID/指针/JSONB/text[] 与 domain `string`/`[]byte`/`[]string` 的唯一转换点；SQL 投影使用裸列，不再写 `id::text`、`COALESCE(..., '')`、`meta::text`、`array_to_json(scopes)::text`。
- 仓储公共入口先用 `database.ParseUUID` 解析输入，保持每个方法现有非法输入语义：查询类返回 `(zero, false, nil)`；列表/创建类返回 `ErrInvalidRequest`；`TouchLastUsedAt` 返回 `ErrCredentialDisabled`。
- 写入与过滤参数使用解析后的 `uuid.UUID`/`[]uuid.UUID`；`unnest` 参数改为 `$2::uuid[]` 并直接比较 UUID 列。
- 仅驱动/复杂 SQL 确实要求时保留 cast，并在紧邻注释说明原因；`GREATEST(COALESCE(last_used_at, ?), ?)` 等业务表达式保留。
- 不拼接 SQL；事务边界、错误翻译、排序/分页/keyset 语义不变；不读写 `message_repository.go`（暂存文件）。

## D3 临时移出 4.1 与恢复

- 将未跟踪的 `go/internal/modules/im/repository/message_repository.go` 原样移到仓库外暂存目录并记录 sha256；确认工作区无其他 4.1 改动。
- 完成代码、测试与验证后按原路径放回，校验 sha256 与移出前一致；该文件仍是未完成声明，im repository 在人工完成 4.1 前仍不可编译，此为既有状态。
- `add-im-messaging` 的 `[人写]` 4.1/4.3/5.1/5.3 标注与未勾选状态保持不变。

## 风险与约束

| 风险 | 约束 |
|---|---|
| pgx/GORM 对自定义标量写入编码与预期不符 | 真实 PostgreSQL 17 集成 round-trip 先失败后通过；必要时最小调整平台类型，不放宽断言、不暴露 pgx |
| 非法 UUID 输入语义被改变 | 入口统一 `database.ParseUUID`，逐方法回归测试锁定原有错误返回 |
| NULL 与空串语义变化影响调用方 | mapper 保留指针语义并补 nil/非 nil 单测；domain 现有 `string` 行为按原 mapper 映射核对 |
| JSONB 字节切片别名被后续复用覆盖 | `messageFromModel` 复制字节；mapper 单测验证 |
| 取消失误改 B2 `[人写]` 文件 | 暂存移出 + sha256 校验恢复；`git diff --name-only` 与临时文件清单复查 |
| 旧 cast/JSON 投影残留 | `rg` 反查 repository；model 投影不得再出现 |
| 标准与实现漂移 | 文档先行，完成定义要求代码+测试+矩阵+证据齐全 |

## 测试策略

- 平台单测：`ParseUUID` canonical 校验与大小写；`JSONB.Scan` NULL/`[]byte`/`string`；`TextArray.Scan` `{}`、`{im}`、引号/逗号/转义、NULL 元素、畸形输入报错且错误不泄漏敏感内容。
- mapper 单测：UUID 大小写规范化、可空 UUID/text 的 nil/非 nil、JSONB 字节复制、scopes 空数组非 nil。
- 真实 PostgreSQL 17 集成：identity round-trip（API key `text[]`、principal 可空 `account_id`/昵称/头像、UUID 查询大小写）；IM round-trip（conversation 可空列、message `jsonb meta` 与可空 `sender_participant_id`、member/sequence、批量 `FindLastMessages` 的 `uuid[]`）；所有 fixture 为合成数据。
- 回归锁定：非法 UUID 按各 repository 原语义返回；查询结果不再把 NULL 伪装成空串；全量 `go test -race -count=1 ./...`（带真实 PG17）。
- 架构门禁评估：确认 `repository/model` 允许 `google/uuid`/`platform/database` 且仍拒绝跨模块 model；必要时补 fixture，否则记录现有规则已覆盖。
