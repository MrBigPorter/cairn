# 测试报告：add-im-messaging（IM B2 会话与消息主链）

## 1. 基本信息

| 项目 | 内容 |
|---|---|
| 变更 | `add-im-messaging`（capability `im-messaging`） |
| 阶段 | IM B2：会话基础与单聊唯一性、消息发送/分页与不可变存储、消息请求幂等 |
| 仓库/分支 | `cairn` / `docs/im-identity-normalization` |
| 实现/测试提交 | `20bcccc`（send/direct flows）、`567b509`（conversation services and HTTP handlers）、`9939112`（B2 contract/concurrency/failure/lifecycle/volume/security tests、UUIDv7 adapter、gateway wiring 与文档/约束澄清）；报告与台账随本次文档提交 |
| 测试日期 | 2026-12-23 |
| 执行人 | AI（Claude Code） |
| 独立评审 | fresh reviewer（AI），审查最终工作区 diff、验收标准与风险表，0 Critical / 0 Important / 2 Minor，无阻塞项 |
| 依据 | [proposal](../../openspec/changes/add-im-messaging/proposal.md)、[spec](../../openspec/changes/add-im-messaging/specs/im-messaging/spec.md)、[design](../../openspec/changes/add-im-messaging/design.md)、[tasks](../../openspec/changes/add-im-messaging/tasks.md) |

## 2. 测试范围与依据

- **测试范围**：IM B2 六条 HTTP 路由（创建通用会话、单聊 get-or-create、会话列表、会话详情、消息发送、历史查询）、GORM 仓储与 PostgreSQL 17 `0003_im_messaging_baseline` 迁移、领域校验与类型化 payload/meta、请求幂等与事务边界、网关 `app.BuildServerOptions` 装配与路由保护、默认适配器（`SystemClock`、`UUIDv7Generator`、`AllowAllSendPolicy`、`NoopMessageEventRecorder`）及契约同步。
- **不在范围**：B3 策略配置、B4 durable outbox/实时推送、B5 群组生命周期、B6 已读/消息动作、B7 附件/语音信令、真实外部模型/AI 服务、生产部署与长时间容量压测、人工渗透测试。
- **依据文档**：[testing-standards.md](../standards/testing-standards.md)、[development-loop.md](../standards/development-loop.md)、[go-engineering.md](../standards/go-engineering.md)、[architecture.md](../architecture.md) §8.1、[contracts.md](../contracts.md)、[database.md](../database.md)。
- **脱敏声明**：本报告与附件不包含真实 API Key、令牌、签名密钥、数据库密码、消息正文或请求体原文；测试只使用合成 fixture 与 `SECRET_*`/`OWNER_SECRET_*` 等测试标记，不连接开发库数据表，不打印 `.env`/`.env.prod` 内容。

## 3. 测试计划摘要

按 [tasks.md](../../openspec/changes/add-im-messaging/tasks.md) 第 7 节与 design 测试计划执行：

1. **正例**：四类会话创建、单聊 get-or-create、成员可见详情/keyset 列表、七类消息存储与规范化、同请求重放、历史无游标/after/before 分页、契约 JSON 枚举/限制/路由/响应形态对齐、网关六路由受保护装配。
2. **反例**：畸形/未知字段/非法枚举/超长文本/超 1 MiB/非法引用/自聊/跨 app 或禁用参与者/缺失或非法幂等键/游标或 limit 错误/403/404/409，并断言无消息、seq、幂等、事件、分配器残留。
3. **对抗**：真实 PostgreSQL 17 多实例并发发送/同键并发/异内容冲突/并发单聊；10 万消息/会话 `EXPLAIN (ANALYZE, BUFFERS)` 索引验证与并发追加翻页；IDOR/跨 app/非成员已知幂等键、禁言边界与角色豁免、策略拒绝、SQL 注入参数化、日志/响应/错误脱敏 marker 扫描；`goleak`。
4. **补充**：事件端口失败/取消/DB 故障/关闭在途发送回滚与无跳号；迁移 up/down/再 up、dirty 恢复、最小权限；缺 `TEST_DATABASE_URL` 单跑 skip 与 `make test` 显式失败；`-race -count=1` 全量回归与 fresh 独立评审。

核心验收命令：`gofmt -l go`、`go vet ./...`、`make docs-check`、`make validate-spec`、`openspec validate add-im-messaging --strict`、`make arch-check`、`git diff --check`、`cd go && set -a && source ../.env && set +a && go test -race -count=1 ./...`。

## 4. 环境与配置

| 项 | 值 |
|---|---|
| 操作系统 | macOS（Darwin 25.6.0），Go 1.27.4 |
| HTTP/存储 | Gin v1.12、GORM v2、pgx v5、golang-migrate、Viper |
| 数据库 | 与 compose 同源的 PostgreSQL 17 实例；由 `.env` 静默提供 `TEST_DATABASE_URL`/`GATEWAY_DATABASE_URL` |
| 测试数据库 | 每个集成用例创建随机命名临时数据库，并在 `t.Cleanup` 中 `DROP DATABASE ... WITH (FORCE)`；不读写开发库业务表 |
| 身份配置 | 测试内构造合成 `requestcontext.Identity`/JWT/API Key；网关与迁移测试使用合成强配置，不读取密钥值到报告 |
| 外部依赖 | 不启用 AI/Python；DB 不可用、事件端口失败、超时/取消与关闭在途请求通过注入端口/取消上下文/关闭流程验证 |
| 测试基础设施 | 缺失 `TEST_DATABASE_URL` 时单测/集成单跑显式 `t.Skipf`，`make test`/`make test-integration` 直接失败；`make check`/`scripts/test-report-stats.sh` 随 I5 task 6.3 尚未落地 |

## 5. 执行结果

### 5.1 最终门禁命令

| 检查 | 命令 | 结果 |
|---|---|---|
| 格式 | `test -z "$(gofmt -l go)"` | 无输出（exit 0） |
| 静态检查 | `cd go && go vet ./...` | 无输出（exit 0） |
| 全量测试（真实 PG17 + race） | `cd go && set -o pipefail && (set -a && source ../.env && set +a && go test -race -count=1 ./...) 2>&1 \| tee /tmp/cairn-b2-go-test-20261223-233544.log` | 35 包：30 个 `ok`，5 个 `[no test files]`，0 失败；`test/integration` 17.674s；exit 0；日志留存于 [go-test.log](evidence/2026-12-23-add-im-messaging-go-test.txt) |
| 文档检查 | `make docs-check` | `docs-check: OK`（exit 0） |
| OpenSpec 校验 | `make validate-spec` | 所有活跃 change 均 `is valid`（含 `add-im-messaging`）；exit 0 |
| 单变更严格校验 | `openspec validate add-im-messaging --strict` | `Change 'add-im-messaging' is valid`；exit 0 |
| 架构门禁 | `make arch-check` | `go test -race -count=1 ./test/architecture` `ok`；exit 0 |
| 空白/冲突检查 | `git diff --check` | 无输出（exit 0） |
| 缺环境失败行为 | `env -u TEST_DATABASE_URL -u GATEWAY_DATABASE_URL make test` | exit 2；输出 `TEST_DATABASE_URL is required for make test` 与 `make: *** [test] Error 1`（见 [gates.log](evidence/2026-12-23-add-im-messaging-gates.txt)） |
| 缺环境单跑 skip | `go test -race -count=1 ./test/integration -run TestIMMessagingLeavesNoGoroutines`（不设置 `TEST_DATABASE_URL`） | 显式 skip：`skipping PostgreSQL integration test: TEST_DATABASE_URL is not set; PostgreSQL integration tests require it`；未误报通过 |

### 5.2 关键测试执行摘要（2026-12-23，`-race -count=1`）

- **契约**：`./test/contract` `ok`；`TestIMMessaging_ContractEnumsLimitsAndPaginationMatchDomain`、`TestIMMessaging_ContractRoutesAndResponseShapesMatchHandler`、`TestIMMessaging_ContractMissingIdentityAndErrorCodesMatchHandler` 读取 `contracts/im-messaging.json`，校验字符串枚举、默认/上限分页、六路由、状态码、字段形态与错误码映射。
- **真实 PostgreSQL 17 集成**：`./test/integration` `ok`（17.674s），覆盖：
  - 并发（7.3）：`TestConcurrentSendSeqContiguous`、`TestConcurrentIdempotencySameKey`、`TestConcurrentIdempotencyConflict`、`TestConcurrentDirectGetOrCreate`。
  - 异常故障（7.4）：`TestSendTransactionRollbackOnEventFailure`、`TestSendRollbackOnCancel`、`TestPersistenceUnavailable`、`TestShutdownInFlightSend`。
  - 生命周期（7.5）：`TestIMMessagingLeavesNoGoroutines`（`goleak`）、`TestIMB2MigrationUpDownUp`、`TestIMB2MigrationConstraints`、`TestIMB2MigrationFailureLeavesNoPartialSchemaAndRecoversDirty`、`TestRuntimeRolePrivileges`。
  - 数据量（7.6）：`TestHistoryExplain100k`、`TestConversationListKeyset100k`、`TestHistoryConcurrentAppendStable`。
  - 安全（7.7）：`TestMembershipAndIdempotencyNoLeak`、`TestMutedAndPolicyDenied`、`TestSQLInjectionParameters`、`TestLogsRedactMessageAndKey`。
  - HTTP 全链路拒绝无残留：`TestIMMessaging_HTTPRejectsInvalidRequestsWithoutResidue`。
- **领域/仓储/服务/Handler/网关**：`./internal/modules/im/...`、`./internal/apps/gateway/app`、`./internal/apps/gateway/router` 均 `ok`；含 domain 表驱动校验、GORM 仓储查询/通用创建、fake 端口服务用例、handler `httptest` 完整链路、UUIDv7 适配器与网关装配/安全 503/路由保护测试。
- **评审修复回归**：两条 Minor 仅涉及注释/文档措辞，无行为变更；修改后重新运行 `TestIMB2Migration*` 与 `TestRuntimeRolePrivileges` 通过（`ok ... 2.614s`），并完成上述全量 `-race -count=1` 回归。

## 6. 需求-用例-结果追踪矩阵

> 每个 Requirement/Scenario 至少映射 1 个真实测试；结果均为 2026-12-23 `-race -count=1` 或对应专项命令通过。

| Requirement | Scenario | 用例（测试名） | 结果 |
|---|---|---|---|
| 会话基础与单聊唯一性 | 四种会话类型按规则创建 | `TestCreateConversation_CreateAllTypes`、`TestConversationCreationRepository_CreateConversation`、`TestIMMessaging_ContractRoutesAndResponseShapesMatchHandler`、`TestConcurrentDirectGetOrCreate` | 通过 |
| 会话基础与单聊唯一性 | 非法创建参数被拒且无写入 | `TestCreateConversation_RejectsInvalidInput`、`TestGetOrCreateDirectConversation_RejectsInvalidTarget`、`TestCreateConversation_NormalizesAndDedupesMembers`、`TestNormalizeInitialMembers_FiltersDuplicatesAndEnforcesLimit`、`TestIMMessaging_HTTPRejectsInvalidRequestsWithoutResidue`、`TestMembershipAndIdempotencyNoLeak` | 通过 |
| 会话基础与单聊唯一性 | 单聊并发创建只产生一个会话 | `TestConcurrentDirectGetOrCreate`、`TestGetOrCreateDirectConversation_NormalizesPairInTransaction`、`TestGetOrCreateDirectConversation_CanonicalizesUUIDInputs` | 通过 |
| 会话基础与单聊唯一性 | 会话列表与详情仅对成员可见 | `TestGetConversation_ReturnsVisibleDetail`、`TestGetConversation_FoldsHiddenConversationsToNotFound`、`TestListConversations_DefaultsLimitAndBatchesLastMessages`、`TestListConversations_PassesCursorAndLimit`、`TestListConversations_RejectsInvalidCursorAndLimit`、`TestConversationQueryRepository_ListConversationsKeysetAndLastMessages`、`TestConversationListKeyset100k`、`TestMembershipAndIdempotencyNoLeak`、`TestHandler_ListConversationsReturnsKeysetPage`、`TestHandler_GetConversationReturnsDetail`、`TestIMMessaging_ContractRoutesAndResponseShapesMatchHandler` | 通过 |
| 消息发送、分页与不可变存储 | 消息类型、内容与 meta 校验 | `TestMessageValidation`、`TestMessageValidation_CanonicalMetaLimitBoundary`、`TestMessageType_ValidAndSystem`、`TestIdempotencyKeyValidation`、`TestSendMessage_RejectsInvalidInputBeforeTransaction`、`TestHandler_SendMessageRejectsInvalidJSONAndSystemBeforeService`、`TestHandler_SendMessageValidatesIdempotencyKey`、`TestHandler_SendMessageAcceptsIdempotencyKeyBoundaries`、`TestHandler_BodyLimitReturnsPayloadTooLarge`、`TestHandler_SendMessageBodyLimitReturnsPayloadTooLarge`、`TestSendMessage_CreatesMessageInTransactionOrder`、`TestIMMessaging_HTTPRejectsInvalidRequestsWithoutResidue`、`TestIMMessaging_ContractEnumsLimitsAndPaginationMatchDomain` | 通过 |
| 消息发送、分页与不可变存储 | 并发发送产生无缺口单调 seq | `TestConcurrentSendSeqContiguous`、`TestSendMessage_CreatesMessageInTransactionOrder`、`TestHistoryConcurrentAppendStable` | 通过 |
| 消息发送、分页与不可变存储 | 拒绝与失败回滚无副作用 | `TestSendMessage_NotFoundFoldsConversationAndMemberFailures`、`TestSendMessage_ForbiddenPathsRollbackPlaceholder`、`TestSendMessage_MuteBoundariesAllowSend`、`TestSendMessage_EventFailureReturnsErrorWithoutResult`、`TestSendTransactionRollbackOnEventFailure`、`TestSendRollbackOnCancel`、`TestPersistenceUnavailable`、`TestSendMessage_ReplayMissingMessageIsUnavailable`、`TestMembershipAndIdempotencyNoLeak`、`TestMutedAndPolicyDenied` | 通过 |
| 消息发送、分页与不可变存储 | 消息事实不可原地改写 | `TestMessagingEntitiesStoreCoreFactsOnly`、`TestRuntimeRolePrivileges`、`TestIMB2MigrationConstraints`、`TestSendMessage_CreatesMessageInTransactionOrder`、`TestIMMessaging_ContractRoutesAndResponseShapesMatchHandler` | 通过 |
| 消息发送、分页与不可变存储 | 历史分页按 seq 稳定返回 | `TestListHistory_DefaultsLimitAndMarksSelf`、`TestListHistory_PassesCursorsAndLimit`、`TestListHistory_RejectsInvalidCursorsAndLimit`、`TestListHistory_FoldsHiddenConversationsToNotFound`、`TestMessageHistoryRepository_ListHistoryPagination`、`TestHistoryExplain100k`、`TestHistoryConcurrentAppendStable`、`TestHandler_ListHistoryReturnsMessagesAndIsSelf`、`TestHandler_ListHistoryPassesCursorsAndLimit`、`TestHandler_ListHistoryRejectsInvalidQueryBeforeService` | 通过 |
| 消息请求幂等 | 幂等重放与异内容冲突 | `TestSendMessage_ReplaysExistingMessage`、`TestSendMessage_RejectsDifferentRequestHash`、`TestHashSendRequest_FixedVector`、`TestHashSendRequest_LengthPrefixesPreventFieldBoundaryCollision`、`TestHashSendRequest_ChangesWithNormalizedFields`、`TestConcurrentIdempotencySameKey`、`TestConcurrentIdempotencyConflict`、`TestIMMessaging_HTTPRejectsInvalidRequestsWithoutResidue` | 通过 |
| 消息请求幂等 | 并发重复及异内容提交 | `TestConcurrentIdempotencySameKey`、`TestConcurrentIdempotencyConflict`、`TestSendTransactionRollbackOnEventFailure`、`TestShutdownInFlightSend` | 通过 |
| 消息请求幂等 | 幂等作用域隔离与拒绝不落记录 | `TestMembershipAndIdempotencyNoLeak`、`TestMutedAndPolicyDenied`、`TestIdempotencyKeyValidation`、`TestHashIdempotencyKey_IsRawSHA256`、`TestLogsRedactMessageAndKey`、`TestSendMessage_ForbiddenPathsRollbackPlaceholder` | 通过 |

**需求覆盖**：3/3 Requirement、12/12 Scenario 均映射至真实测试；无不适用的 Requirement/Scenario。

## 7. 四类场景与演练结果

| 类别 | 覆盖内容 | 结果 |
|---|---|---|
| 正面 | 四类会话创建、单聊 get-or-create、七类消息存储与规范化、成员详情/keyset 列表、历史 after/before/无游标分页、同键同请求重放、契约与网关装配 | 全部通过 |
| 反面 | 严格 JSON/未知字段/公共 `SYSTEM`/超 1 MiB 413、非法类型/引用/成员/禁言键/游标/limit、非成员/未知/归档 404、禁言/策略 403、异内容冲突 409、DB 不可用/超时 503 与统一错误信封 | 全部通过 |
| 对抗 | 多实例并发发送与幂等竞争、并发单聊唯一、10 万行 EXPLAIN 与并发追页、IDOR/跨 app/非成员已知键探测、禁用/跨 app 参与者、禁言边界与角色豁免、SQL 注入参数化、日志/响应/错误脱敏 marker 扫描、`goleak` | 全部通过 |
| 补充 | 迁移 up/down/再 up 与 dirty 恢复、运行时权限最小化、事件失败/取消/关闭回滚、缺 `TEST_DATABASE_URL` 单跑 skip 与 `make test` 失败、契约读取 JSON、全量 `-race -count=1` | 全部通过 |

**演练结果**：

- **迁移空库/增量/重复/失败恢复**：`TestIMB2MigrationUpDownUp`、`TestIMB2MigrationConstraints`、`TestIMB2MigrationFailureLeavesNoPartialSchemaAndRecoversDirty`、`TestRuntimeRolePrivileges` 通过；空库 up/down/再 up、失败注入不留下半套 schema、dirty 恢复、`cairn_runtime` 仅必要权限、`messages`/`message_idempotency` UPDATE/DELETE 被拒。
- **事务失败注入与取消/关闭**：`TestSendTransactionRollbackOnEventFailure`、`TestSendRollbackOnCancel`、`TestPersistenceUnavailable`、`TestShutdownInFlightSend` 通过；无消息/seq/幂等占位/事件残留，后续成功发送不跳号；关闭时在途发送完成或回滚并释放连接。
- **幂等重放/并发**：`TestConcurrentIdempotencySameKey`、`TestConcurrentIdempotencyConflict`、`TestSendMessage_ReplaysExistingMessage`、`TestSendMessage_RejectsDifferentRequestHash` 通过；同键同请求 50–100 并发仅一条消息/一次 seq，同键异内容至多一个成功。
- **数据量与查询计划**：`TestHistoryExplain100k`、`TestConversationListKeyset100k`、`TestHistoryConcurrentAppendStable` 通过；10 万消息/会话 `EXPLAIN (ANALYZE, BUFFERS)` 命中 `messages_conversation_seq_uq` / `idx_conversation_sequences_app_activity` 且无 Seq Scan，HTTP 响应受 limit/1 MiB 约束。
- **未执行的演练**：未做容器级 `SIGKILL`/整机断电、备份恢复、长时间稳定性/超过 10 万行的容量压测与人工安全渗透；本报告不声称这些演练已通过。

## 8. 缺陷与已知问题

- **阻塞/严重/主要缺陷**：0 个。**Minor**：2 个独立评审建议，均已完成澄清/补注释并回归：
  1. `go/migrations/gateway/0003_im_messaging_baseline.up.sql:142-145`（对应 `docs/database.md:24`）| Minor | 文档称“同 app 参与者/成员/消息引用由含 `app_id` 的复合外键保证” | `messages_sender_member_fk` 实际为 `(conversation_id, sender_participant_id)` 引用成员，不含 `app_id`；同 app 由会话与成员的含 `app_id` 复合外键传递保证，无正确性影响，仅措辞不精确。**处置**：已精确化 `docs/database.md` 表述，未改约束语义。
  2. `go/migrations/gateway/0003_im_messaging_baseline.up.sql:163` | Minor | 阅读 `octet_length(meta::text) <= 8256` 与 domain `MaxCanonicalMetaBytes = 8192` | 8256 为未解释魔法数；实际为 canonical 8192 字节加 `jsonb::text` 重序列化空格余量，domain 仍为写入门禁。**处置**：已在 SQL 约束处补英文注释说明，未改约束语义。
- **独立评审结论**：fresh 独立评审 0 Critical / 0 Important / 2 Minor，无逃逸 bug、无阻塞项；评审未修改文件、未读取 `.env`/`.env.prod`。
- **已知限制/后续项**：
  - `make check`、`make verify`、`make check-matrix`、`make check-tests`、`make check-report` 与 `scripts/test-report-stats.sh` 按 `docs/standards/testing-standards.md` §8 随 I5 `add-tool-core` task 6.3 落地；本报告统计来自真实日志手工核对，未声称这些脚本已运行。
  - `make test`/`make test-integration` 缺 `TEST_DATABASE_URL` 已显式失败，单条集成测试缺环境显式 skip；`make check` 尚未落地，无法在本轮执行。
  - `[人写]` 核心任务 4.1/4.3/5.1/5.3 的完成状态保持未勾选，待人工确认；本报告验证其集成行为与 AI 测试覆盖，未改写核心实现。
  - 8.4 验收项保持未勾选；文档（`docs/current-task.md`、`docs/changes/README.md`）已同步，归档由人决定，不提前归档。
  - 覆盖率百分比未采集；`make check-tests` 未落地前不以近似值作结论。

## 9. 质量指标（参考）

| 指标 | 结果 | 说明 |
|---|---|---|
| Requirement 覆盖 | 3/3（100%） | 全部映射至真实测试 |
| Scenario 覆盖 | 12/12（100%） | 每个 spec Scenario 至少 1 个测试，无“不适用” |
| 七维测试矩阵 | 7/7 覆盖 | 正例/反例/并发/异常故障/生命周期/数据量/安全均为 `覆盖`，见 [tasks.md](../../openspec/changes/add-im-messaging/tasks.md) |
| 全量 Go 测试 | 35 包：30 ok + 5 无测试文件 | `-race -count=1`，0 失败；`test/integration` 17.674s |
| 测试代码规模 | 全仓 106 个 `*_test.go`、401 个顶层 `Test` 函数 | B2 新增/修改测试逐项带 `Req`/`Type` 标注（独立评审确认）；全仓 `Req` 标注 363 处、`Type` 标注 370 处 |
| 独立评审 | 0 阻塞；0 Critical / 0 Important / 2 Minor | 2 Minor 已澄清/补注释并回归 |
| 生产安全与脱敏 | 覆盖 | SQL 注入参数化、日志/响应/错误 marker 扫描无正文/meta 原文/原始幂等键/token/DSN/SQL/堆栈 |
| 覆盖率百分比 | 未采集 | `make check-tests` 未落地；不以无门禁近似值作结论 |

## 10. 风险/结论/签署

- **结论**：`add-im-messaging` 7.1–7.8 测试补齐完成，8.1 fresh 独立评审无阻塞项，8.2 两条 Minor 已处理并回归，8.3 真实日志与测试报告已留存；全量 `go test -race -count=1 ./...`（真实 PostgreSQL 17）、契约、架构与文档门禁通过。8.4 文档已同步，验收项保持未勾选，待人工确认后决定归档；4.1/4.3/5.1/5.3 `[人写]` 核心完成状态以人工确认为准。
- **残余风险**：
  - 未做容器级 SIGKILL/断电、备份恢复、长时间稳定性与超过 10 万行的容量压测；B2 仅验证注入失败、取消、关闭在途与 10 万行查询计划/翻页。
  - B2 默认 `AllowAllSendPolicy`/`NoopMessageEventRecorder`；B3 策略与 B4 durable outbox 接入后需补相应同事务与集成测试。
  - 真实生产部署、网络分区、多实例连接池耗尽与人工安全渗透不在本轮范围。
  - 测试报告统计与矩阵自动校验脚本尚未落地（I5 task 6.3），当前证据为真实日志与人工核对。
- **签署**：

| 角色 | 姓名/标识 | 结论 | 日期 |
|---|---|---|---|
| 开发与测试执行 | AI（Claude Code） | 实现、测试与本地验证完成，提交人工复核 | 2026-12-23 |
| 独立评审 | fresh reviewer（AI） | 0 阻塞 / 2 Minor，已处置 | 2026-12-23 |
| 用户/负责人验收 | 用户 | 待确认（8.4 未勾选，未归档） | — |

## 11. 附件与证据

- 本报告：[docs/test-reports/2026-12-23-add-im-messaging.md](2026-12-23-add-im-messaging.md)
- 真实全量测试日志：[evidence/2026-12-23-add-im-messaging-go-test.txt](evidence/2026-12-23-add-im-messaging-go-test.txt)（35 行包级结果，exit 0）
- 门禁与缺环境失败日志：[evidence/2026-12-23-add-im-messaging-gates.txt](evidence/2026-12-23-add-im-messaging-gates.txt)
- 任务清单、七维矩阵与证据表：[openspec/changes/add-im-messaging/tasks.md](../../openspec/changes/add-im-messaging/tasks.md)
- 规格与场景：[spec.md](../../openspec/changes/add-im-messaging/specs/im-messaging/spec.md)
- 设计与测试计划：[design.md](../../openspec/changes/add-im-messaging/design.md)
- 契约核对：[contracts.md](../contracts.md) 与 [`contracts/im-messaging.json`](../../contracts/im-messaging.json)
- 数据库所有权/约束说明：[database.md](../database.md)
- 实现/测试提交：`20bcccc`、`567b509`、`9939112`；配置标准化提交：`7c88fa2`；报告/台账随本次文档提交。
- 独立评审：2026-12-23 fresh reviewer，0 Critical / 0 Important / 2 Minor（无逃逸 bug，两条 Minor 已处理）。
