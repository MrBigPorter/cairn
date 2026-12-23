# im-messaging Specification

## Purpose
定义 IM B2 会话与消息主链的可观察行为：会话基础与单聊唯一性、消息发送/分页与不可变存储、请求幂等。身份只取服务端鉴权上下文，错误统一信封且不泄露存在性；设计见 [design.md](../../changes/archive/2026-12-24-add-im-messaging/design.md)。

## Requirements

### Requirement: 会话基础与单聊唯一性

系统 SHALL 支持 `DIRECT`、`GROUP`、`SUPPORT`、`BUSINESS` 四类会话的创建、列表与详情；创建 MUST 校验调用者及初始参与者为同 app active participant，并在同一事务写入会话、初始成员与分配器行；`BUSINESS` MUST 只用成对通用外部引用，MUST NOT 存储订单/物流/工单等业务字段；同一 app 同一参与者对 MUST 由数据库唯一约束保证只有一个 `ACTIVE` 单聊，并发 get-or-create MUST 返回同一会话；列表与详情 MUST 仅对当前 active 成员可见。

#### Scenario: 四种会话类型按规则创建

- **WHEN** 成员创建 `GROUP`、`SUPPORT`、`BUSINESS` 会话并发起 `DIRECT` 单聊，其中 `GROUP` 含调用者与其他初始成员、`BUSINESS` 带成对外部引用
- **THEN** 会话均为 `ACTIVE`；`GROUP` 创建者 `OWNER`、其余成员 `MEMBER`；`SUPPORT`/`BUSINESS` 初始成员及单聊双方为 `MEMBER`；只有 `BUSINESS` 保存外部引用

#### Scenario: 非法创建参数被拒且无写入

- **WHEN** 创建请求含未知字段/类型、自聊、非 `BUSINESS` 带外部引用、`BUSINESS` 缺任一引用、初始成员超 50、参与者禁用/跨 app，或用非 `GROUP/SUPPORT/BUSINESS` 类型调用通用创建
- **THEN** 返回 400 `INVALID_REQUEST`，不写入会话、成员或分配器行

#### Scenario: 单聊并发创建只产生一个会话

- **WHEN** 同一对参与者以任意顺序并发多次发起单聊 get-or-create，或已有有效单聊后再次发起
- **THEN** 只存在一个该对参与者的有效单聊，所有成功响应返回同一会话 ID 与双方 `MEMBER` 角色，不产生重复会话/成员/分配器行

#### Scenario: 会话列表与详情仅对成员可见

- **WHEN** 当前 active 成员查询会话列表/详情，非成员查询同一会话详情或列表，或成员访问 `ARCHIVED` 会话
- **THEN** 成员获得按最近活动时间与会话 ID keyset 分页的列表（最后消息按 `(conversation_id, last_seq)` 派生，无快照/未读数）与含角色/禁言截止时间的详情；非成员、未知与归档会话统一返回 404 `NOT_FOUND`，不泄露存在性或内容

### Requirement: 消息发送、分页与不可变存储

系统 SHALL 支持 `TEXT`、`IMAGE`、`AUDIO`、`VIDEO`、`FILE`、`LOCATION`、`SYSTEM` 消息的存储与按会话内单调 `seq` 分页查询；公共发送接口 MUST 拒绝 `SYSTEM`，`SYSTEM` 只能由受信内部路径产生；成功消息 MUST 与 `conversation_sequences` 原子递增在同一事务插入并获得唯一、递增、无缺口的 `seq`，失败/取消 MUST 回滚且不消耗 `seq`；消息写入后 MUST 不可变（运行时仅 SELECT/INSERT）；发送 MUST 校验 active 成员、个人/全员禁言与能力策略，拒绝 MUST 无消息/seq/事件/幂等残留；历史查询 MUST 仅成员可见并按排他 `after_seq`/`before_seq` 与有限 `limit` 稳定返回。

#### Scenario: 消息类型、内容与 meta 校验

- **WHEN** 成员发送合法 `TEXT`、带类型化 meta 的 `IMAGE`/`AUDIO`/`VIDEO`、带文件名/大小的 `FILE`、带经纬度的 `LOCATION`，或提交未知类型/字段、公共 `SYSTEM`、空/超长内容、超 64 KiB 文本、未知/类型错误/超 8 KiB 规范化 meta、非法或缺失 `Idempotency-Key`；受信内部路径写入 `SYSTEM`
- **THEN** 合法消息以服务端 UUIDv7 ID、字符串类型与分配 `seq` 写入，响应含 `is_self` 与规范化 content/meta，`SYSTEM` 发送者为空；非法请求返回 400（请求体超 1 MiB 返回 413），不写消息/推进 `seq`

#### Scenario: 并发发送产生无缺口单调 seq

- **WHEN** 多个会话成员通过多个独立 service/repository 实例并发向同一会话发送不同幂等键的消息
- **THEN** 成功消息获得连续唯一会话内 `seq`（`1..N`），数量与 seq 集合一致，无重复/缺口，`-race -count=1` 通过

#### Scenario: 拒绝与失败回滚无副作用

- **WHEN** 非成员（含带已知幂等键者）、个人禁言（`muted_until > now`）成员、全员禁言中的 `MEMBER` 或策略拒绝者发送；或事务因事件端口失败、DB 错误、请求取消而中止
- **THEN** 鉴权/禁用身份返回 401；未知/归档/非成员返回 404 且不区分原因；禁言/策略返回 403；整事务回滚且无消息、seq、幂等占位或事件，后续成功发送不跳号；`OWNER`/`ADMIN` 全员禁言时仍受个人禁言约束，个人禁言到达 `muted_until` 边界即解除

#### Scenario: 消息事实不可原地改写

- **WHEN** 以运行时角色对 `messages` 执行 UPDATE/DELETE，或检查消息响应/表结构
- **THEN** 数据库拒绝 UPDATE/DELETE；消息表/响应不含撤回、已读、未读、AI 来源、业务属性或会话快照字段

#### Scenario: 历史分页按 seq 稳定返回

- **WHEN** 成员用无游标、`after_seq` 或 `before_seq` 与 `limit`（默认 50，1–100）查询历史，并在分页期间有新消息追加
- **THEN** 无游标返回最新 `limit` 条，`after_seq` 返回更大 seq，`before_seq` 返回更小 seq 中最近的 `limit` 条，均按 `seq` 升序并带 `has_more`；并发追加不造成页内重复或丢失，响应不含总数/未读；互斥游标同时出现、非法游标或 `limit` 越界返回 400；非成员/未知会话返回 404

### Requirement: 消息请求幂等

系统 SHALL 按 `app_id + principal_id + operation + Idempotency-Key` 哈希作用域与规范化请求哈希原子去重：同作用域同哈希 MUST 返回首次消息（首次 201、重放 200），同作用域异哈希 MUST 返回 409 `CONFLICT` 且不写新消息或 `seq`；幂等判定 MUST 与消息/seq 写入同事务，并发重复请求 MUST 至多产生一条消息与一次 seq；失败请求 MUST NOT 留下可重放记录。

#### Scenario: 幂等重放与异内容冲突

- **WHEN** 成员用同一 `Idempotency-Key` 与语义相同（含不同 JSON 空白/字段顺序）的请求体重试，或复用该键但修改会话、类型、内容或 meta
- **THEN** 首次 201，同哈希重放返回 200 与同一消息 ID、`seq`、content/meta，不新增消息/seq/幂等行；异哈希返回 409 `CONFLICT`，不写新消息/seq，原消息不变

#### Scenario: 并发重复及异内容提交

- **WHEN** 同一作用域同一键以 50–100 并发发送相同请求，或并发发送不同请求哈希的请求
- **THEN** 同请求精确产生一条消息与一次 seq（一个 201、其余 200 同 ID/seq）；异请求至多一个成功，其余 409，最终仅一条消息和一个 seq

#### Scenario: 幂等作用域隔离与拒绝不落记录

- **WHEN** 不同 `principal_id` 复用同一 `Idempotency-Key`，或请求因禁言/策略/校验失败被拒后用同键同请求重试
- **THEN** 不同 principal 互不影响；失败请求不留下幂等占位，修复条件后可正常创建；原始幂等键不以明文落库或进入日志
