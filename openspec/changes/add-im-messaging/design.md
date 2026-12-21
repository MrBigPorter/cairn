# Design

> 状态：设计已确认并进入 B2 实施；迁移与 domain 类型/校验/端口已落地，`[人写]` 核心待实现。范围/规格/任务见 [proposal.md](proposal.md)、[spec.md](specs/im-messaging/spec.md)、[tasks.md](tasks.md)，共享约束见 [总设计第 4 章](../add-im-core/design.md) 与 [B1 前置](../archive/2026-12-21-add-im-foundation/design.md)。JoyMini 只作行为对照/反例。

## 要做什么

- 会话：`GROUP`/`SUPPORT`/`BUSINESS` 通用创建（`BUSINESS` 仅带成对通用外部引用），`DIRECT` 用专用 get-or-create；成员才能查看 keyset 列表与详情，非成员/未知/归档统一 404。
- 单聊唯一：规范参与者对 + 数据库部分唯一索引，并发创建只返回一个 `ACTIVE` 会话。
- 消息发送：7 种字符串类型，严格类型化 content/meta 校验；公共接口拒绝 `SYSTEM`，消息写入后不可变。
- seq 与幂等：独立分配器与消息插入同事务，提交后连续无缺口；必填 `Idempotency-Key`，同键同哈希重放原消息，异内容 409。
- 历史分页：`after_seq`/`before_seq` 互斥排他 + 有限 `limit`，按 `seq` 升序；列表 keyset，不存快照/未读数。
- 阶段衔接：保留 B3 策略端口与 B4 事务内事件端口，不实现其能力。

## 不做什么

- 不做群成员管理/邀请（B5）、动作/已读（B6）、实时推送/outbox 投递（B4）、附件/语音（B7）。
- 不做 AI/评测/转人工、Python、前端或 JoyMini 兼容层；不存订单/物流/工单等业务字段。
- 不新增环境变量、外部依赖、新进程或后台 worker；不改 B1 身份表结构。

## 核心分工（待确认）

按 [development-loop.md §3.1](../../../docs/standards/development-loop.md#31-核心手写细节代写)，未经明确改标 AI 不生成或改写 `[人写]` 核心。

| 标注 | 核心范围 | 不可退让的不变量 |
|---|---|---|
| `[人写]` | `service/im/message_service.go` 发送用例核心 | 成员校验 → 幂等占位/重放 → 禁言/策略 → seq/消息/事件 → 提交；规范化请求哈希与首次 201/重放 200；失败整事务回滚 |
| `[人写]` | `repository/im/message_repository.go` 核心 SQL | 原子 `UPDATE ... RETURNING` 分配 seq；幂等 `INSERT ... ON CONFLICT` 等待/重读；不可变消息插入；仅 IM 表、参数化 |
| `[人写]` | `service/im/conversation_service.go` + `repository/im/conversation_repository.go` 单聊核心 | 参与者对 `a < b`；`ON CONFLICT DO NOTHING` 后重读；仅新建时写成员与分配器行 |

`[AI写]`：domain 枚举/类型化校验（关键不变量交人审查）、DTO/handler/路由/错误映射、迁移脚手架（核心约束/授权 hunk 交人审查）、其余查询仓储、装配与默认端口适配器、日志脱敏、测试替身/fixtures/测试与文档补齐。

## D1 目录与分层

- 当前沿用 B1 现状：`go/internal/gateway/domain/im`（按聚合/概念命名的实体/校验/错误/端口）、`service/im`（用例/事务边界）、`repository/im`（pgx 参数化 SQL，仅 IM 表）、`handler/im`（DTO/路由/错误翻译）、`cmd/gateway/main.go` 装配到受保护 `/v1` 组。依赖 `handler → service → domain ← repository`；domain 不感知 HTTP/DB/配置。过渡期按统一规则全部留在 `internal/gateway` 白名单，不并行创建 `internal/modules` 副本；后续迁移 change 一次整体搬到 `internal/modules/im/*`，跨模块身份只取 B1 上下文，不跨表 JOIN。

## D2 数据与事务

| 表 | 关键字段与约束 | 运行时权限 |
|---|---|---|
| `conversations` | `id`、`app_id`、`type/status` CHECK、`name`（无控制字符）、仅 BUSINESS 成对 `external_ref_type/id`、规范排序 `direct_a/b_participant_id`、`is_mute_all`、`created_by_participant_id`、时间戳；`UNIQUE(app_id,id)`；三个参与者外键均以 `(participant_id, app_id)` 复合引用 `participants(id, app_id)`；部分唯一索引 `(app_id, direct_a, direct_b) WHERE type='DIRECT' AND status='ACTIVE'` | SELECT/INSERT/UPDATE |
| `conversation_members` | `(conversation_id, participant_id)` 主键、`app_id`、`role` CHECK、`muted_until`、`joined_at`；复合外键到会话，参与者外键 `(participant_id, app_id)` 复合引用 `participants(id, app_id)`；索引 `(app_id, participant_id, conversation_id)` | SELECT/INSERT/UPDATE |
| `conversation_sequences` | `conversation_id` 主键、`app_id`、`last_seq >= 0`、`last_activity_at`；复合外键到会话 | SELECT/INSERT/UPDATE |
| `messages` | `id`、`app_id`、`conversation_id`、`seq > 0`、`sender_participant_id`（SYSTEM 为空，其余以 `(conversation_id, sender_participant_id)` 外键引用成员）、`type` CHECK、`content`（非 TEXT/SYSTEM 无控制字符）、`meta` 按类型严格校验的 JSON object CHECK（非空仅 `{}`、仅允许字段、正整数/坐标范围/文件名规则、规范化上限 8 KiB）、`created_at`；唯一 `(conversation_id, seq)` 与 `(app_id, id)`；无快照/撤回/已读/AI/业务字段 | SELECT/INSERT |
| `message_idempotency` | 主键 `(app_id, principal_id, operation, idempotency_key_hash)`、32 字节 `request_hash`、唯一 `message_id`、延迟复合外键 `(app_id, message_id)` 引用 `messages(app_id, id)`；不存正文/原始键 | SELECT/INSERT |

- **迁移与单聊**：`go/migrations/gateway/0003_im_messaging_baseline.up/down.sql` 建表/约束/索引/最小授权，down 逆序清理；生产禁用 AutoMigrate。单聊校验目标同 app/active/非自己，事务内 `INSERT ... ON CONFLICT DO NOTHING RETURNING id`，新建时写两名 `MEMBER` 与分配器行，冲突后读回已提交会话。
- **发送事务**：事务前完成 DTO/类型化校验；事务内：① 会话 `ACTIVE` + active 成员，否则 404 → ② 预生成 UUIDv7 消息 ID 并插幂等占位（冲突等待：异哈希 409；同哈希读原消息重放，不写 seq/消息）→ ③ 新建路径查个人禁言（`muted_until > now`，注入时钟）、全员禁言（拒 `MEMBER`，`OWNER/ADMIN` 只受个人禁言）与 `SendPolicy`，拒绝回滚占位 → ④ 原子分配 seq、插消息、同事务调 `MessageEventRecorder`（B2 no-op，B4 换 outbox）→ 提交，首次 201/重放 200。
- **哈希、时间与索引**：长度前缀编码 `hash_version` + `conversation_id` + `type` + `content` UTF-8 + 类型化规范化 `meta` 后 SHA-256；幂等键只存 SHA-256；时间由注入 `Clock` 捕获。历史/最后消息用 `(conversation_id, seq)`；列表按 `last_activity_at DESC, conversation_id DESC` keyset，页内批量按 `(conversation_id, last_seq)` 取最后消息。
- **类型化 meta 契约**：`IMAGE` 必填正数 `width`/`height`；`AUDIO` 必填正数 `duration_ms`；`VIDEO` 必填正数 `width`/`height`/`duration_ms`；`FILE` 必填非空且无首尾空白/控制字符的 `file_name` 与正数 `size_bytes`；`LOCATION` 必填有限 `latitude`（-90..90）/`longitude`（-180..180）；`TEXT`/`SYSTEM` 仅 `{}`；多余或未知字段拒绝，规范化 JSON 上限 8 KiB。

## D3 错误与日志

| 条件 | HTTP / `code` | 副作用 |
|---|---|---|
| 格式/未知字段/枚举/长度/meta/游标/limit/幂等键非法、自聊、无效或跨 app/禁用初始参与者、公共 `SYSTEM` | 400 `INVALID_REQUEST` | 无 |
| 请求体超 1 MiB | 413 `PAYLOAD_TOO_LARGE` | 无 |
| token/scope 非法、app/principal/participant 禁用 | 401 `UNAUTHORIZED`（B1） | 无 |
| 会话未知/归档/非成员（含带幂等键重放，不区分原因） | 404 `NOT_FOUND` | 无，不泄露存在性 |
| 个人/全员禁言、策略拒绝 | 403 `FORBIDDEN` | 回滚，无消息/seq/幂等/事件 |
| 同作用域幂等键请求哈希不同 | 409 `CONFLICT` | 回滚，原消息不变 |
| DB 不可用/连接/事务失败 | 503 `SERVICE_UNAVAILABLE`（可重试） | 回滚 |
| 请求取消/超时；未分类错误 | 499/504 `CANCELLED`/`UPSTREAM_TIMEOUT`；500 `INTERNAL_ERROR` | 不泄露内部细节 |

- domain 返回类型化错误，`handler/im` 是唯一 HTTP 翻译点，统一信封含 `request_id`；禁止响应含 SQL/堆栈/存在性细节。日志只含 `req_id/app_id/principal_id/participant_id/conversation_id/message_id/seq/type/result/error_code/duration_ms`；禁止正文、meta 原文、原始幂等键、token、DSN、堆栈；日志失败不影响已提交结果。B2 不引入持久化审计表。
## D4 环境与安全

- 不新增 `IM_*` 或业务开关；常量固化：文本/系统内容 64 KiB UTF-8、媒体引用 2048 字节、规范化 meta 8 KiB、初始成员 50、列表 default 20/max 100、历史 default 50/max 100、幂等键 1–128 可见 ASCII、名称 128、外部引用 type 64/id 255。`staging/prod` 必须真实 PostgreSQL 17 与迁移、无消息 mock，沿用 B1 `APP_ENV=prod` 闸门；`dev/test` 可用合成 fixture/fake 端口。

## D5 测试策略

- **正反例**：类型/角色/外部引用、单聊重复同 ID、成员列表/详情、7 类消息与 meta、历史双向分页、幂等重放；全部 400/413/401/403/404/409、禁言边界与角色豁免、策略拒绝、冲突不改原消息、DB 失败 503，断言无消息/seq/幂等残留。
- **对抗**：独立实例真实 PG17 并发发送 seq `1..N` 无缺口；50–100 并发同键同请求仅一条/一次 seq；并发同键异哈希至多一个成功；并发单聊仅一个会话；非成员持已知键不可重放；事件端口失败/取消/断连整事务回滚；运行时 UPDATE/DELETE `messages` 被拒；SQL 注入参数化、日志脱敏扫描；`-race -count=1`。
- **补充与替身**：迁移 up/down/再 up、dirty 恢复、权限；10 万行 `EXPLAIN (ANALYZE, BUFFERS)`、并发追加分页稳定、响应上限；fake clock 边界、`goleak`、handler `httptest` 全链路。service/domain 单测用 fake `SendPolicy`/`MessageEventRecorder`/`Clock`/ID 生成器；仓储、约束、seq、幂等、迁移/权限必须真实 PG17（同源容器或 `TEST_DATABASE_URL`）；helper 负责 `t.Helper()`/`t.Cleanup`/隔离，缺环境 `make test`/`make check` 失败。
- **不测项**：JoyMini 兼容层（后续评估）；B4–B7 能力、AI/Python/前端、系统消息业务生成流程、超大规模分区/多实例部署均不在 B2。

## 风险

| 风险 | 必须验证的行为 |
|---|---|
| seq 热点/缺口、幂等竞态、单聊并发 | 分配器行锁仅覆盖 seq+消息插入；并发/故障注入证明 `1..N` 连续、回滚不耗 seq；幂等唯一约束等待重读与固定哈希向量；单聊唯一索引后重读 |
| 越权/禁言绕过/存在性泄露 | 成员校验先于幂等重放；禁言/策略在 seq 前 fail closed；非成员统一 404；真实链路越权测试 |
| 分页/数据量、原地改写、事件/中断 | 仅追加 + 排他 seq 游标 + limit 上限；10 万行 EXPLAIN；`messages` 只 SELECT/INSERT；事件失败/进程中断无半状态 |
| 迁移/契约漂移 | up/down/权限/失败注入测试；核心约束人工审查；无 JoyMini 兼容字段，日志/响应不含正文与密钥 |

## Open Questions

- B2 无阻塞待决项，待人工确认后开工；B3 策略模型、B4 outbox/租约、B5 群生命周期、B6 动作/已读、B7 附件/语音与 JoyMini 兼容层由后续 change 决策。
