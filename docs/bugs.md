# 缺陷与踩坑记录

> 本文件是 cairn 的缺陷台账/踩坑本：记录已发生、值得复盘的缺陷，以及“怎么提前发现、补了什么永久检查”。
> 规则：逃逸 bug 必须回灌为永久检查并在本文件记录；评审阶段发现并已修复的问题同样记录，但明确标注“未逃逸”。普通编译错误、拼写错误、纯文档措辞不要求收录；无行为影响的评审建议可轻量记录或注明未达收录标准。
> 与 [development-loop.md](standards/development-loop.md) §7 配套；测试报告中的评审 finding 仍按其固定格式记录。

## 收录标准

- 排查耗时较长、根因反直觉，或与并发/数据量/环境相关；
- 已影响或可能影响安全、数据正确性、租户隔离、合同一致性；
- 容易复发，值得补测试、门禁或写进清单。

## 条目模板

```markdown
## YYYY-MM-DD 标题

- **状态**：已修 / 已缓解 / 延后（未逃逸 / 已逃逸）
- **现象**：可观察到的错误结果或风险
- **影响**：谁在什么条件下会受影响
- **原因**：根因（不是表面症状）
- **解法**：怎么修的，关联提交
- **怎么提前发现**：当时本可通过什么测试/检查发现
- **新增检查**：新增/加固的测试或门禁；没有就写“无，原因：…”
- **关联**：提交、设计、测试报告或任务编号
```

## 2026-12-23 B2 handler 严格 JSON、空数组与查询参数边界缺口（未逃逸）

- **状态**：已修（评审阶段发现，未逃逸）
- **现象**：B2 HTTP handler 独立评审发现 4 处边界缺口：`meta` 显式 `null` 在解码时被折叠为缺省值；`SYSTEM` 响应渲染缺少测试覆盖；空列表返回 `[]` 非 `null` 缺少回归断言；查询参数出现重复键、空值或未知键时未全部拦截。
- **影响**：客户端可用 `meta: null` 绕过严格 meta 校验；公开接口错误返回 `null` 列表会破坏调用方；重复/空查询参数可能被静默接受，与严格入参约定不一致。
- **原因**：DTO 使用普通 struct 解码，未区分“缺省”和显式 `null`；测试未覆盖响应零值与查询原文解析边界。
- **解法**：`messageMetaRequest` 自定义 `UnmarshalJSON` 拒绝 `null` 与非对象；补 SYSTEM 渲染、空数组非 null 与重复/空/未知查询参数测试。修复落在提交 `567b509` 前的同一实现工作区（详见 `openspec/changes/archive/2026-12-24-add-im-messaging/tasks.md` 6.1 评审记录）。
- **怎么提前发现**：在 handler 契约测试中用表驱动覆盖显式 `null`、空集合响应与 `RawQuery` 原始重复参数。
- **新增检查**：`TestHandler_SendMessageRejectsInvalidJSONAndSystemBeforeService`、`TestHandler_ListConversationsReturnsEmptyArrayNotNull`、`TestHandler_ListHistoryRejectsInvalidQueryBeforeService`、`TestHandler_ListConversationsRejectsMalformedRawQuery`。
- **关联**：`openspec/changes/archive/2026-12-24-add-im-messaging/tasks.md` 6.1；[B2 测试报告](test-reports/2026-12-23-add-im-messaging.md)

## 2026-12-22 B2 迁移缺少同 app 复合外键、meta 强约束与最小授权（未逃逸）

- **状态**：已修（评审阶段发现，未逃逸）
- **现象**：初始 B2 迁移中，参与者引用只按 `participants(id)`、`message_idempotency.message_id` 只按 `messages(id)` 引用，未约束与 `app_id` 同租户；`messages` 的 `meta` 只校验 `jsonb_typeof = object`，未按消息类型校验字段；`message_idempotency` 授予 runtime `UPDATE` 权限。
- **影响**：理论上可写入跨 app 的参与者/幂等引用；非法 meta 只能靠应用层拦截而不受数据库兜底；幂等记录可被运行时改写，削弱去重与审计语义。
- **原因**：迁移只考虑了字段存在性与单列引用，没有把“同 app 租户边界”和“消息/幂等追加写”落实到数据库约束与授权。
- **解法**：为 `participants` 增加 `(id, app_id)` 唯一约束，会话、成员、消息发送者与幂等外键改用含 `app_id` 的复合外键；`messages_meta_chk` 按类型校验允许字段与取值范围，`content` 增加控制字符检查；runtime 对 `messages`/`message_idempotency` 仅保留 `SELECT/INSERT` 并显式收回 `UPDATE/DELETE`。提交 `1ac747b`。
- **怎么提前发现**：迁移评审逐条对照 spec「同 app」「不可变」「幂等」检查外键列与 `GRANT`，并用真实 PostgreSQL 17 负向写入验证。
- **新增检查**：`TestIMB2MigrationConstraints`、`TestIMB2MigrationUpDownUp`、`TestRuntimeRolePrivileges`、`TestIMB2MigrationFailureLeavesNoPartialSchemaAndRecoversDirty`。
- **关联**：`1ac747b`；`docs/database.md`；[B2 测试报告](test-reports/2026-12-23-add-im-messaging.md)

## 2026-12-21 换票事务内未复核 app 状态（未逃逸）

- **状态**：已修（评审阶段发现，未逃逸）
- **现象**：换票流程在进入事务前查到 app 为启用，但若 app 在断言校验期间被禁用，事务仍可能继续提交并签发令牌。
- **影响**：已禁用 app 在并发窗口内仍能换取平台访问令牌。
- **原因**：状态校验放在事务外，检查与写入之间存在 TOCTOU 窗口。
- **解法**：在换票事务内重新查询并复核 app 存在且处于启用状态，失败即回滚。提交 `25ab152`。
- **怎么提前发现**：对“事务外预查询 + 事务内写入”的流程做并发禁用时间窗测试，或在事务内强制复核所有授权依据。
- **新增检查**：`TestExchangeService_RejectsInvalidAndInactiveCredentials` 补充事务内复核用例。
- **关联**：`25ab152`；[B1 测试报告](test-reports/2026-12-21-add-im-foundation.md) §8 第 2 条

## 2026-12-21 JSON 请求体缺少 1 MiB 上限（未逃逸）

- **状态**：已修（评审阶段发现，未逃逸）
- **现象**：`httpx.BindJSON` 未限制请求体大小，超过契约上限的 JSON 不会被映射为 `413 PAYLOAD_TOO_LARGE`，可导致单请求占用过多内存。
- **影响**：任何 JSON 入口（含换票接口）可被超大请求体拖慢或耗尽内存，行为与 `docs/contracts.md` 不一致。
- **原因**：契约写了 1 MiB 上限，但解码入口没有落地 `http.MaxBytesReader` 与错误映射。
- **解法**：在 `BindJSON` 包装 `http.MaxBytesReader(..., 1<<20)`，识别 `*http.MaxBytesError` 映射 `PAYLOAD_TOO_LARGE`。提交 `25ab152`。
- **怎么提前发现**：把契约中的每个上限逐条映射到入口测试（边界值 + 超限值）。
- **新增检查**：`TestBindJSON_RejectsOversizedPayloadWithPayloadTooLarge`、`TestHandler_BodyLimitReturnsPayloadTooLarge`、`TestHandler_SendMessageBodyLimitReturnsPayloadTooLarge`。
- **关联**：`25ab152`；[B1 测试报告](test-reports/2026-12-21-add-im-foundation.md) §8 第 5 条

## 2026-12-21 生产安全闸门与凭据检测边界缺口（未逃逸）

- **状态**：已修（评审阶段发现，未逃逸）
- **现象**：四项相关问题集中在安全边界：① 生产环境签名密钥只查长度/弱片段，重复字符或低熵密钥可通过；② `APP_ENV` 带首尾空白可绕过 prod 闸门；③ `kid` 用子串 `dev` 判定，误拒 `device-2026` 等合法 ID；④ query 凭据检测把 `version=1.2.3` 等普通点号值误判为 JWT；⑤ runtime 对全部身份表授予 `DELETE`，且迁移在 `cairn_runtime` 角色缺失时静默跳过授权。
- **影响**：不安全密钥/环境值可能进入生产；合法配置被误拒；普通查询参数可能被误报为凭据泄露；非 `accounts` 表可被运行时删除，迁移可能在没有最小授权的情况下“成功”。
- **原因**：安全校验按“最小满足”实现，缺少熵、trim、token 化与按表最小权限的统一规则；凭据检测用“含点号”近似 JWT。
- **解法**：增加低熵检测；`APP_ENV` 先 trim 再判定；`kid` 改为分隔 token 检查；query 凭据仅在合法 JWT header（含 `alg`/`typ`）时判定；runtime `DELETE` 收窄为仅 `accounts`；迁移缺角色时 `RAISE EXCEPTION` 显式失败。提交 `25ab152`。
- **怎么提前发现**：为安全闸门建立正反例表（合法边界值和高熵值也必须被接受）；把权限矩阵写成测试断言而非依赖人工阅读。
- **新增检查**：`TestLoad_ProductionRejectsLowEntropySigningKeys`、`TestLoad_TrimsAppEnvBeforeProductionDotEnvGate`、`TestLoad_ProductionAcceptsExplicitKeyIDContainingDevPrefix`、`TestHasQueryCredential_DetectsCredentialsUnderArbitraryNames`、`TestHasQueryCredential_AllowsOrdinaryDottedValues`、`TestIdentityMigration_CreatesSchemaConstraintsAndRuntimeGrants`。
- **关联**：`25ab152`；[B1 测试报告](test-reports/2026-12-21-add-im-foundation.md) §8 第 1、4、6、7、8、9、10 条

## 2026-12-22 `flipLast` 测试助手随机失效（未逃逸）

- **状态**：已修
- **现象**：身份令牌篡改测试偶发失败：翻转 JWT 段最后一个 Base64URL 字符后，解码出的字节有时未变化，导致“篡改签名”用例偶尔仍验签通过或失败不稳定。
- **影响**：CI/本地测试随机红；并非产品逻辑缺陷，但会掩盖真实回归。
- **原因**：Base64URL 末尾字符含有未使用的填充位，直接改字符不保证解码字节改变。
- **解法**：改为先解码段，翻转最后一个字节的最低位，再重新编码。修复后 `-count=100` 通过。
- **怎么提前发现**：对反 flaky 规则中的“篡改/边界样本”用重复运行（`-count`）验证，避免依赖字符编码的未定义位。
- **新增检查**：无新增门禁；`flipLast` 助手已改为字节级翻转并以 `-count=100` 复验。
- **关联**：`docs/current-task.md` 2026-12-22 记录；`go/internal/modules/identity/token/token_test.go`

## 2026-12-23 B2 独立评审 2 Minor（未达缺陷收录标准）

- **状态**：已澄清/补注释（无行为影响，未逃逸）
- **条目**：① `docs/database.md` 复合外键措辞不精确（`messages_sender_member_fk` 不含 `app_id`，同 app 由会话与成员复合外键传递保证）；② `messages_meta_chk` 中 `8256` 为 canonical meta 8192 字节加 `jsonb::text` 重序列化空格余量，缺注释说明。
- **处理**：仅精确化文档表述与补 SQL 注释，未改约束语义；回归 `TestIMB2MigrationConstraints`、`TestRuntimeRolePrivileges` 与全量测试通过。
- **关联**：[B2 测试报告](test-reports/2026-12-23-add-im-messaging.md) §8；`openspec/changes/archive/2026-12-24-add-im-messaging/tasks.md` 8.1/8.2
