# Tasks

> 状态：设计已确认并进入 B2 实施；0003 迁移与真实 PostgreSQL 17 迁移/权限测试、domain 3.1/3.2 类型/校验/端口、仓储 4.2/4.4 查询与通用创建已落地并统一迁移到 GORM v2（见 `align-go-data-access-gorm`）；迁移核心约束/授权 hunk 与 domain 类型化 meta 契约已按审查意见收紧并经人工复审通过，2.1 已勾选，D6 已确认；5.2 通用会话创建/详情/列表服务用例已落地并通过 fresh 独立评审（0 Critical / 0 Important，2 Minor 已补边界用例）；5.4 历史查询与默认适配器已落地并通过 fresh 独立评审（0 Critical / 0 Important / 0 Minor）；6.1 HTTP handler 已落地并通过 fresh 独立评审（0 Critical / 0 Important / 4 Minor 已修复并补测试）；`[人写]` 核心（4.1/4.3、5.1/5.3）的完成状态以人工确认为准，AI 未经明确改标不生成或改写。每项引用 Requirement。

## 1. 设计确认

- [x] 1.1 人工确认 IM 总设计第 4 章与 `design.md`（D1–D5、风险、Open Questions）[Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
- [x] 1.2 人工确认 `specs/im-messaging/spec.md` 的 Requirement 与 Scenario [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
- [x] 1.3 人工确认本文件分工、七行测试矩阵、三问与证据表；如需修改先回写设计/规格 [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]

## 2. 迁移与数据库约束

- [x] 2.1 `[AI写]` 新增 `go/migrations/gateway/0003_im_messaging_baseline.up/down.sql`：5 表、CHECK/复合外键/唯一与部分唯一索引/查询索引、`cairn_runtime` 最小授权（`messages` 与 `message_idempotency` 仅 SELECT/INSERT，其余三表 SELECT/INSERT/UPDATE）；参与者/消息引用以含 `app_id` 复合外键同 app，类型化 meta/内容 CHECK；down 逆序清理撤销；核心约束/授权 hunk 已交人复审通过 [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
- [x] 2.3 `[AI写]` 真实 PostgreSQL 17 迁移/权限测试：空库 up/down/再 up、失败注入与 dirty 恢复、约束冲突（含跨 app 参与者/幂等延迟外键、类型化 meta/控制字符）、运行时 UPDATE/DELETE `messages` 与 UPDATE `message_idempotency` 被拒 [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]

## 3. 领域模型与端口

- [x] 3.1 `[AI写]` `domain/im`：会话类型/状态/角色、消息类型与错误枚举、外部引用与类型组合规则、严格类型化 content/meta 校验与上限、SYSTEM 内部路径规则、UUIDv7/Clock 端口；纯标准库 [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
- [x] 3.2 `[AI写]` `domain/im` 中性 `SendPolicy` 与 `MessageEventRecorder` 端口及类型化领域错误；不实现 B3 策略或 B4 outbox [Req: 消息发送、分页与不可变存储; 消息请求幂等]

## 4. 仓储层（SQL 仅 repository）

- [ ] 4.1 `[人写]` `repository/im/message_repository.go` 核心：GORM 事务内参数化 Raw SQL/`Clauses`：`conversation_sequences` 原子 `UPDATE ... RETURNING` 分配 seq；幂等占位 `INSERT ... ON CONFLICT` 等待后读取并区分同/异请求哈希；按 `message_id` 取原消息；插入不可变消息；仅 IM 表、接收 `ctx`、错误经 `gorm.ErrRecordNotFound`/SQLSTATE 翻译 [Req: 消息发送、分页与不可变存储; 消息请求幂等]
- [x] 4.2 `[AI写]` `repository/im`（GORM + `repository/im/model`）查询：会话/成员/分配器读取；历史无游标/`after_seq`/`before_seq`（`limit+1`、`has_more`）；列表 `last_activity_at DESC, conversation_id DESC` keyset 与页内按 `(conversation_id, last_seq)` 批量取最后消息；详情成员；无快照/未读、不跨模块 JOIN [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储]
- [ ] 4.3 `[人写]` `repository/im/conversation_repository.go` 单聊核心：规范化 `a < b`；GORM 事务内参数化 `INSERT conversations ... ON CONFLICT DO NOTHING RETURNING id`，仅新建时写两名 `MEMBER` 与分配器行，冲突后读回已提交有效会话 [Req: 会话基础与单聊唯一性]
- [x] 4.4 `[AI写]` `repository/im`（GORM + `repository/im/model`）通用创建事务（`GROUP`/`SUPPORT`/`BUSINESS`）：同事务写会话、去重初始成员（`GROUP` 创建者 `OWNER`，其余及 `SUPPORT`/`BUSINESS` 全部 `MEMBER`）与分配器行；写入前校验参与者同 app/active/非禁用及数量上限；失败全回滚 [Req: 会话基础与单聊唯一性]

## 5. 服务层

- [ ] 5.1 `[人写]` `service/im/message_service.go` 发送核心：成员/会话校验（404）→ 幂等占位/重放/冲突（409）→ 个人禁言（注入时钟）、全员禁言（拒 `MEMBER`）与 `SendPolicy`（403）→ seq/消息/同事务事件端口 → 提交；长度前缀规范化请求哈希；首次 201/重放 200；任何失败整事务回滚 [Req: 消息发送、分页与不可变存储; 消息请求幂等]
- [x] 5.2 `[AI写]` `service/im/conversation_service.go` 通用创建/详情/列表用例：类型/外部引用/成员上限校验、keyset 列表与最后消息派生（无未读/快照），单聊 wrapper 调用 5.3 核心 [Req: 会话基础与单聊唯一性]
- [ ] 5.3 `[人写]` `service/im/conversation_service.go` 单聊核心：校验目标同 app/active/非自己，规范化参与者对并调用 4.3，冲突后返回同一会话 [Req: 会话基础与单聊唯一性]
- [x] 5.4 `[AI写]` `service/im` 历史查询与适配器：成员/状态校验、游标互斥/排他与 `limit` 校验（1–100）、升序结果与 `is_self`/`has_more`；默认放行 `SendPolicy` 与 no-op `MessageEventRecorder`（无 goroutine/内存 emit）[Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储]

## 6. Handler、装配与文档

- [x] 6.1 `[AI写]` `handler/im`：严格 JSON DTO（拒未知字段/公共 `SYSTEM`）、`Idempotency-Key`（1–128 可见 ASCII）与参数/游标校验、六个路由、领域错误到 400/413/401/403/404/409/503 统一信封翻译、仅元数据日志 [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
- [ ] 6.2 `[AI写]` `cmd/gateway/main.go` 装配 repository/service/handler 与默认适配器到 B1 受保护 `/v1` 组；复用鉴权/超时/脱敏日志；不新增配置、依赖、进程或 worker [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
- [ ] 6.3 `[AI写]` 同步 `docs/database.md` 五表所有权；按流程更新 `docs/current-task.md` 与 `docs/changes/README.md`，不提前归档 [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]

## 7. 测试补齐（`[AI写]`，覆盖所有实现）

- [ ] 7.1 `[AI写]` 正例：domain 表驱动（类型/角色/引用/payload/meta 边界）、service fake 端口、handler `httptest`、读 `contracts/*.json` 契约测试（字符串枚举/分页/错误码）[Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
- [ ] 7.2 `[AI写]` 反例：畸形/未知字段/非法枚举/超长/超 1 MiB/非法引用/自聊/无效或跨 app 或禁用参与者/缺失非法幂等键/游标 limit 错误/404/403/409，断言无消息、seq、幂等残留、事件 [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
- [ ] 7.3 `[AI写]` 并发（真实 PG17、独立实例、同步原语、`-race -count=1`）：不同键并发 seq 连续无缺口；50–100 并发同键同请求仅一条/一次 seq；同键异内容仅一个成功；并发单聊仅一个会话；跨 principal/operation 隔离 [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
- [ ] 7.4 `[AI写]` 异常故障：事件端口失败、DB 断开/事务错误、取消/超时、发送中 `SIGTERM`，断言整事务回滚无残留、后续不跳号；503/超时无内部细节 [Req: 消息发送、分页与不可变存储; 消息请求幂等]
- [ ] 7.5 `[AI写]` 生命周期：迁移 up/down/再 up、dirty 恢复、最小权限、`goleak`、关闭顺序下在途发送完成或回滚并释放连接 [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
- [ ] 7.6 `[AI写]` 数据量与分页：10 万消息/会话 `EXPLAIN (ANALYZE, BUFFERS)` 走索引；并发追加期间 after/before 翻页稳定；响应受 limit/1 MiB 约束 [Req: 消息发送、分页与不可变存储]
- [ ] 7.7 `[AI写]` 安全：IDOR/跨 app/禁用 participant/非成员带已知幂等键、禁言边界与角色豁免、策略拒绝、SQL 注入参数化、日志/错误扫描无正文/meta 原文/原始幂等键/token/堆栈 [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
- [ ] 7.8 `[AI写]` 测试基础设施：`newXxx(t)` 用 `t.Helper()`/`t.Cleanup`/临时库隔离；缺 PG17/`TEST_DATABASE_URL` 时单跑跳过、`make test`/`make check` 失败；仅合成 fixtures，测试标注 `Req`/`Type` [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]

## 8. 集成验收与对抗性反查

### 动手前三问

1. **并发 100 个会怎样？** 同会话不同键由分配器行 `UPDATE ... RETURNING` 串行化，seq 连续唯一；同键 50–100 并发由幂等主键等待重读，同哈希返回同一消息，异哈希至多一个成功；单聊由部分唯一索引 + `ON CONFLICT DO NOTHING` 后重读收敛；非成员/禁言在 seq 前阻断。无进程内锁/缓存/提交后内存事件；由 7.3 真实验证。
2. **数据 10 万条会怎样？** 历史受 `limit`（默认 50/最大 100）约束并命中 `(conversation_id, seq)`；列表走成员索引 + `last_activity_at, conversation_id` keyset（默认 20/最大 100），最后消息按页内 ID 批量按 `(conversation_id, last_seq)` 读取；不返回总数/未读、不存快照；由 7.6 的 EXPLAIN 与并发追页验证。
3. **进程被 kill 会怎样？** seq 分配、消息、幂等占位/读取与事件端口在同一 PostgreSQL 事务：提交前被 kill/断连由数据库回滚，无消息/seq 消耗/幂等残留；提交后重启数据完整，下次从 `last_seq+1` 继续。B2 无后台 worker/内存事件，无需补偿；7.4/7.5 验证。

### 跨层时序三问

1. **谁必须先于谁？** 鉴权上下文 → 会话/成员校验 → 幂等占位/重放/冲突 → 禁言/策略（仅新建）→ seq 分配 → 消息插入 → 同事务事件端口 → 提交 → 响应。反序会导致越权/禁言消息、跳号、响应幽灵消息或事件与消息不一致。
2. **一个成功、一个失败会怎样？** 事务内任一写入失败回滚其余写入（消息败则无事件/seq/幂等；事件败则回滚消息/seq/幂等并返回可重试错误）。若提交成功但响应失败，客户端用同键重试得到 200 重放同一 ID/seq；提交失败则 503/超时无副作用。日志失败不影响已提交结果。
3. **两者之间进程被 kill 会留下什么？** 提交前 kill 无任何持久副作用；提交后 kill 消息/seq/幂等已原子落库，重启重试按幂等重放，无需清理者。B2 不写 durable outbox；B4 需在该端口同事务写 outbox，由 B4 测试覆盖。

### 测试矩阵

> 本 change 实施中：以下为测试矩阵计划/已落地测试名合集，当前已落地范围包括 `domain/im` 3.1/3.2、`0003` 迁移测试、4.2/4.4 仓储查询/通用创建集成测试、5.2 通用会话服务 fake 端口单测、5.4 历史查询/默认适配器 fake 端口单测与 6.1 `handler/im` httptest 完整链路测试（以证据表为准）；剩余核心与集成测试按后续任务推进；状态仅 `覆盖` 或 `不适用`。

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | `TestConversationCreateAllTypes`、`TestDirectGetOrCreate`、`TestSendAllMessageTypes`、`TestHistoryPagination`、`TestIdempotencyReplay`、`TestCreateConversation_CreateAllTypes`、`TestCreateConversation_NormalizesAndDedupesMembers`、`TestGetConversation_ReturnsVisibleDetail`、`TestListConversations_DefaultsLimitAndBatchesLastMessages`、`TestListConversations_PassesCursorAndLimit`、`TestListConversations_SkipsLastMessagesWhenNoPositiveSeq`、`TestListHistory_DefaultsLimitAndMarksSelf`、`TestListHistory_PassesCursorsAndLimit`、`TestAllowAllSendPolicy_AllowsAllRequests`、`TestNoopMessageEventRecorder_ReturnsNilWithoutMutatingEvent`、`TestHandler_CreateGeneralConversation`、`TestHandler_GetOrCreateDirectConversation`、`TestHandler_ListConversationsReturnsKeysetPage`、`TestHandler_ListConversationsParsesCursorAndLimit`、`TestHandler_ListConversationsReturnsEmptyArrayNotNull`、`TestHandler_GetConversationReturnsDetail`、`TestHandler_GetConversationReturnsEmptyMembersArrayNotNull`、`TestHandler_SendMessageMapsPayloadAndReturnsCreated`、`TestHandler_SendMessageReplayReturnsOK`、`TestHandler_SendMessageAcceptsIdempotencyKeyBoundaries`、`TestHandler_ListHistoryReturnsMessagesAndIsSelf`、`TestHandler_ListHistoryReturnsEmptyArrayNotNull`；tasks 3.1、4.2、4.4、5.2、5.4、6.1、7.1 |
| 反例 | 覆盖 | `TestConversationValidation_ExternalReference`、`TestConversationValidation_Name`、`TestIdempotencyKeyValidation`、`TestMessageValidation`、`TestMessageValidation_CanonicalMetaLimitBoundary`、`TestDomainError_SentinelsWrappingAndRedaction`、`TestSendAuthorizationErrors`、`TestHistoryPaginationErrors`、`TestIdempotencyConflict`、`TestCreateConversation_RejectsInvalidInput`、`TestGetConversation_FoldsHiddenConversationsToNotFound`、`TestListConversations_RejectsInvalidCursorAndLimit`、`TestListHistory_RejectsInvalidCursorsAndLimit`、`TestListHistory_FoldsHiddenConversationsToNotFound`、`TestHandler_CreateConversationRejectsInvalidRequestsBeforeService`、`TestHandler_DirectConversationRejectsInvalidRequestsBeforeService`、`TestHandler_ListConversationsRejectsInvalidQueryBeforeService`、`TestHandler_ListConversationsRejectsMalformedRawQuery`、`TestHandler_ConversationDetailRejectsInvalidIDBeforeService`、`TestHandler_AllRoutesFailClosedWithoutIdentity`、`TestHandler_RequireIdentityRejectsIncompleteIdentity`、`TestHandler_BodyLimitReturnsPayloadTooLarge`、`TestHandler_ConversationErrorsUseUnifiedEnvelope`、`TestHandler_ErrorForMapsDomainAndPlatformErrors`、`TestHandler_SendMessageRejectsInvalidJSONAndSystemBeforeService`、`TestHandler_SendMessageValidatesIdempotencyKey`、`TestHandler_SendMessageRejectsInvalidConversationIDBeforeService`、`TestHandler_SendMessageMapsErrorsToUnifiedEnvelope`、`TestHandler_SendMessageBodyLimitReturnsPayloadTooLarge`、`TestHandler_ListHistoryRejectsInvalidQueryBeforeService`、`TestHandler_ListHistoryRejectsMalformedRawQuery`、`TestHandler_ListHistoryRejectsInvalidConversationIDBeforeService`；tasks 3.1、3.2、5.1、5.2、5.4、6.1、7.2 |
| 并发 | 覆盖 | `TestConcurrentSendSeqContiguous`、`TestConcurrentIdempotencySameKey`、`TestConcurrentIdempotencyConflict`、`TestConcurrentDirectGetOrCreate`（`go test -race -count=1`）；tasks 4.1、4.3、5.1、5.3、7.3 |
| 异常故障 | 覆盖 | `TestSendTransactionRollbackOnEventFailure`、`TestSendRollbackOnCancel`、`TestPersistenceUnavailable`、`TestCreateConversation_PropagatesPortErrors`、`TestGetConversation_PropagatesQueryErrors`、`TestListConversations_PropagatesQueryErrors`、`TestListConversations_LeavesLastMessageNilWhenBatchOmitsEntry`、`TestListHistory_PropagatesPortErrors`、`TestHandler_ConversationErrorsUseUnifiedEnvelope`、`TestHandler_SendMessageMapsErrorsToUnifiedEnvelope`、`TestHandler_ErrorForMapsDomainAndPlatformErrors`；tasks 4.1、5.1、5.2、5.4、6.1、7.4 |
| 生命周期 | 覆盖 | `TestIMB2MigrationUpDownUp`、`TestIMB2MigrationConstraints`、`TestIMB2MigrationFailureLeavesNoPartialSchemaAndRecoversDirty`、`TestRuntimeRolePrivileges`、`TestShutdownInFlightSend`、`goleak`；tasks 2.1、2.2、6.2、7.5 |
| 数据量 | 覆盖 | `TestHistoryExplain100k`（`EXPLAIN (ANALYZE, BUFFERS)`）、`TestConversationListKeyset100k`、`TestHistoryConcurrentAppendStable`；tasks 4.2、7.6 |
| 安全 | 覆盖 | `TestMembershipAndIdempotencyNoLeak`、`TestMutedAndPolicyDenied`、`TestSQLInjectionParameters`、`TestLogsRedactMessageAndKey`、`TestHandler_AllRoutesFailClosedWithoutIdentity`、`TestHandler_RequireIdentityRejectsIncompleteIdentity`、`TestHandler_SendMessageValidatesIdempotencyKey`、`TestHandler_LogsMetadataOnlyWithoutPayloadOrIdempotencyKey`；tasks 3.1、5.1、6.1、7.7 |

### 证据表

| 需求/风险 | 证据（测试名或命令） | 最近结果 | 谁验的 |
|---|---|---|---|
| 会话/单聊/成员隔离 | `TestConversationCreateAllTypes`、`TestDirectGetOrCreate`、`TestConcurrentDirectGetOrCreate`、`TestConversationType_ValidAndRules`、`TestConversationValidation_ExternalReference`、`TestConversationValidation_Name`、`TestConversationMember_MutedAtBoundary`、`TestGetOrCreateDirectConversation_NormalizesPairInTransaction`、`TestGetOrCreateDirectConversation_CanonicalizesUUIDInputs`、`TestCreateConversation_CreateAllTypes`、`TestCreateConversation_NormalizesAndDedupesMembers`、`TestCreateConversation_RejectsInvalidInput`、`TestNormalizeInitialMembers_FiltersDuplicatesAndEnforcesLimit`、`TestGetConversation_ReturnsVisibleDetail`、`TestGetConversation_FoldsHiddenConversationsToNotFound`、`TestListConversations_DefaultsLimitAndBatchesLastMessages`、`TestListConversations_PassesCursorAndLimit`、`TestListConversations_SkipsLastMessagesWhenNoPositiveSeq`、`TestListConversations_RejectsInvalidCursorAndLimit`、`TestCreateConversation_PropagatesPortErrors`、`TestGetConversation_PropagatesQueryErrors`、`TestListConversations_PropagatesQueryErrors`、`TestListConversations_LeavesLastMessageNilWhenBatchOmitsEntry` | 2026-12-23：5.2 通用创建/详情/列表 service 用例与 fake 端口单测通过，覆盖类型/名称/外部引用/成员去重与 50 上限、事务内创建与提交失败、未知/归档/非成员折叠 404、keyset 游标与 limit 校验、顺序与 `HasMore` 保留、最后消息批量派生与缺失/错误边界；`go test -race -count=1 ./internal/modules/im/service`、`go test -race -count=1 ./internal/modules/im/...`、`go vet ./internal/modules/im/service`、`make arch-check`、`git diff --check` 通过；fresh 独立评审 0 Critical / 0 Important / 2 Minor（提交失败返回半成品、批量结果缺项时 `LastMessage` 为 nil 两处测试缺口）已补用例并复验；4.1/4.3 核心、并发单聊与 handler 待 5.x/6.x/7.x | AI（5.2 独立评审完成，8.1 整体验收未完成） |
| 历史查询/默认适配器（5.4） | `TestListHistory_DefaultsLimitAndMarksSelf`、`TestListHistory_PassesCursorsAndLimit`、`TestListHistory_RejectsInvalidCursorsAndLimit`、`TestListHistory_FoldsHiddenConversationsToNotFound`、`TestListHistory_PropagatesPortErrors`、`TestAllowAllSendPolicy_AllowsAllRequests`、`TestNoopMessageEventRecorder_ReturnsNilWithoutMutatingEvent` | 2026-12-23：5.4 历史查询与默认适配器 fake 端口单测通过，覆盖默认 limit 50 与 1–100 边界、after/before 游标透传、游标互斥/非正游标/limit 越界 400、未知/归档/非成员折叠 404、升序与 `HasMore`/non-nil items 保留、`is_self`（含 UUID 大小写与 SYSTEM 空发送者）、端口错误零结果传播；`AllowAllSendPolicy` 默认放行；`NoopMessageEventRecorder` 无 goroutine/内存 emit 且不修改事件；`go test -race -count=1 ./internal/modules/im/service`、`go test -race -count=1 ./internal/modules/im/...`、`go vet ./internal/modules/im/...`、`make arch-check`、`git diff --check` 通过；fresh 独立评审 No findings（0 Critical / 0 Important / 0 Minor）；未改动 5.1 `[人写]` `message_service.go` | AI（5.4 独立评审完成，8.1 整体验收未完成） |
| HTTP handler（6.1） | `TestHandler_CreateGeneralConversation`、`TestHandler_CreateConversationRejectsInvalidRequestsBeforeService`、`TestHandler_GetOrCreateDirectConversation`、`TestHandler_DirectConversationRejectsInvalidRequestsBeforeService`、`TestHandler_ListConversationsReturnsKeysetPage`、`TestHandler_ListConversationsParsesCursorAndLimit`、`TestHandler_ListConversationsRejectsInvalidQueryBeforeService`、`TestHandler_ListConversationsRejectsMalformedRawQuery`、`TestHandler_ListConversationsReturnsEmptyArrayNotNull`、`TestHandler_GetConversationReturnsDetail`、`TestHandler_GetConversationReturnsEmptyMembersArrayNotNull`、`TestHandler_ConversationDetailRejectsInvalidIDBeforeService`、`TestHandler_AllRoutesFailClosedWithoutIdentity`、`TestHandler_RequireIdentityRejectsIncompleteIdentity`、`TestHandler_BodyLimitReturnsPayloadTooLarge`、`TestHandler_ConversationErrorsUseUnifiedEnvelope`、`TestHandler_ErrorForMapsDomainAndPlatformErrors`、`TestHandler_SendMessageMapsPayloadAndReturnsCreated`、`TestHandler_SendMessageReplayReturnsOK`、`TestHandler_SendMessageRejectsInvalidJSONAndSystemBeforeService`、`TestHandler_SendMessageValidatesIdempotencyKey`、`TestHandler_SendMessageAcceptsIdempotencyKeyBoundaries`、`TestHandler_SendMessageRejectsInvalidConversationIDBeforeService`、`TestHandler_SendMessageMapsErrorsToUnifiedEnvelope`、`TestHandler_SendMessageBodyLimitReturnsPayloadTooLarge`、`TestHandler_ListHistoryReturnsMessagesAndIsSelf`、`TestHandler_ListHistoryReturnsEmptyArrayNotNull`、`TestHandler_ListHistoryPassesCursorsAndLimit`、`TestHandler_ListHistoryRejectsInvalidQueryBeforeService`、`TestHandler_ListHistoryRejectsMalformedRawQuery`、`TestHandler_ListHistoryRejectsInvalidConversationIDBeforeService`、`TestHandler_LogsMetadataOnlyWithoutPayloadOrIdempotencyKey` | 2026-12-23：6.1 `handler/im` httptest 完整链路（Recovery/RequestID/AccessLog/BodyLimit + fake service 端口）通过，覆盖六路由与 201/200 状态、严格 JSON（未知字段/尾随/类型/`meta` null 与非对象/公共 `SYSTEM`）、UUID/`Idempotency-Key`/keyset 与历史游标/limit/畸形与重复空查询、身份缺失或不完整 401、400/413/403/404/409/499/503/504/500 统一信封与既有 `*apperror.Error` 保留、SYSTEM 空发送者与空数组非 null 响应、仅元数据 `im_operation` 日志且响应先于日志；`go test -race -count=1 ./internal/...`、`go vet ./internal/modules/im/...`、`gofmt -l` 无输出、`make arch-check`、`make docs-check`、`make validate-spec`、`openspec validate add-im-messaging --strict`、`git diff --check` 通过；fresh 独立评审 0 Critical / 0 Important / 4 Minor，分别为 `message_dto.go:13` meta 显式 null 折叠、`message_history_handler_test.go:16` SYSTEM 响应渲染缺口、`conversation_handler_test.go:216` 空数组回归缺口、`request_validation.go:47` 重复/空未知参数漏检，均已修复并补测试复验；6.1 未改动 `[人写]` 核心 | AI（6.1 独立评审完成，8.1 整体验收未完成） |
| 仓储查询/通用创建/事务边界（4.2/4.4） | `TestConversationQueryRepository_FindConversationMemberAndMembers`、`TestConversationQueryRepository_ListConversationsKeysetAndLastMessages`、`TestMessageHistoryRepository_ListHistoryPagination`、`TestConversationCreationRepository_CreateConversation`、`TestTransactor_MapsDatabaseUnavailableWithoutLeakingCause`、`TestTransactor_PassesThroughCallbackDomainErrorWithoutMapping`、`TestTransactor_RejectsNilDB` | 2026-12-22：真实 PostgreSQL 17 验证会话/成员读取、归档过滤、游标分页与 tie-break、批量最后消息跨 app 隔离、历史无游标/after/before 分页与非法游标、三类通用创建角色/去重/校验/失败回滚（含成员插入失败触发触发器回滚）及 Transactor 错误映射不泄露内部原因；4.2/4.4 已按 `align-go-data-access-gorm` 统一为 GORM + model/Raw SQL 并通过全量 `go test -race -count=1 ./...` 与门禁 | AI（待独立评审 8.1） |
| 消息校验/不可变/分页 | `TestSendAllMessageTypes`、`TestMessageValidation`、`TestMessageValidation_CanonicalMetaLimitBoundary`、`TestDomainError_SentinelsWrappingAndRedaction`、`TestDomainPorts_NeutralContractsAndFakes`、`TestHistoryPagination`、`TestRuntimeRolePrivileges` | 2026-12-22：domain 7 类 payload/meta 边界、SYSTEM 内部路径、类型化错误与中性端口测试通过；文件按聚合/概念重排（`conversation.go`/`message.go`/`idempotency.go`/`errors.go` 等）且测试同名配对；4.2 历史仓储分页测试通过；全量 `go test -race -count=1 ./...` 通过；service/handler/分页待 5.x/6.x/7.1/7.2 | AI（待独立评审 8.1） |
| 并发 seq 与幂等去重 | `TestConcurrentSendSeqContiguous`、`TestIdempotencyReplay`、`TestIdempotencyConflict`、`TestConcurrentIdempotencySameKey` | 未验证：设计阶段尚未实现（7.3 关闭） | 待定 |
| 回滚/故障/进程中断 | `TestSendTransactionRollbackOnEventFailure`、`TestSendRollbackOnCancel`、`TestPersistenceUnavailable`、`TestShutdownInFlightSend` | 未验证：设计阶段尚未实现（7.4/7.5 关闭） | 待定 |
| 迁移/权限/生命周期 | `TestIMB2MigrationUpDownUp`、`TestIMB2MigrationConstraints`、`TestIMB2MigrationFailureLeavesNoPartialSchemaAndRecoversDirty`、`TestRuntimeRolePrivileges`、`go test -race -count=1 ./...`、`goleak` | 2026-12-22：迁移/约束/失败注入/dirty 恢复/权限测试与全量 `go test -race -count=1 ./...` 通过；已按审查补齐同 app 复合外键（含延迟幂等外键）、名称/媒体控制字符与类型化 meta CHECK、运行时角色最小授权；核心约束/授权 hunk 与 domain 类型化 meta 契约已人工复审通过，2.1 已勾选；`make docs-check`/`validate-spec`/`arch-check` 与 OpenSpec strict 通过；`goleak` 与关闭顺序待 7.5 | AI（待独立评审） |
| 数据量/分页稳定 | `TestHistoryExplain100k`、`TestConversationListKeyset100k`、`TestHistoryConcurrentAppendStable` | 未验证：设计阶段尚未实现（7.6 关闭） | 待定 |
| 安全/越权/注入/脱敏 | `TestMembershipAndIdempotencyNoLeak`、`TestMutedAndPolicyDenied`、`TestSQLInjectionParameters`、`TestLogsRedactMessageAndKey` | 未验证：设计阶段尚未实现（7.7 关闭） | 待定 |

### 验收任务

- [ ] 8.1 由 fresh 独立评审子代理按验收标准、最终 diff 与风险表评审，finding 用 `文件:行号 | 级别 | 触发条件 | 错误结果`，无阻塞项方可验收 [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
- [ ] 8.2 修复 findings/逃逸 bug 并回灌永久检查，回归 7.1–7.7，更新风险与证据表 [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
- [ ] 8.3 留存真实日志：`go test -race -count=1 ./...`、`make docs-check`、`make validate-spec`、`openspec validate add-im-messaging --strict`；测试报告统计块由 `scripts/test-report-stats.sh <log>` 在脚本落地后生成并写入 `docs/test-reports/` [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
- [ ] 8.4 同步 `docs/current-task.md` 与 `docs/changes/README.md`，确认文档随代码更新；归档条件满足后由人决定归档，未确认不勾选验收项 [Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等]
