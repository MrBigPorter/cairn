# Design

> 本文件按步骤增量编写。当前包含第 1 章（范围、JoyMini 旧设计审计与 Cairn 硬不变量）、第 2 章（环境、部署拓扑、配置分层与 AI 扩展边界）、第 3 章（身份模型与鉴权边界，B1）、第 4 章（会话与消息主链边界，B2）与第 5 章（能力策略边界，B3）；后续章节在确认后逐章补充。

## Context

- Cairn 定位为电商 Agent 中台，采用「Python 管大脑，Go 管外壳」：Go Gateway 是唯一外部入口与状态写者，Python 运行时负责模型、prompt、工具循环与 RAG 计算。
- 当前决定先补齐 IM 中台能力，再接入 AI 对话、知识库与评测；IM 首版对齐 JoyMini 现有 IM 能力，但按 Cairn 的领域边界、单写者与可配置能力模型重新设计，不复制 JoyMini 的表结构和服务实现。
- JoyMini 早期 IM 设计存在若干会放大到中台的核心问题（权限、幂等、事件丢失、已读语义、身份模型等）。这些问题必须在设计阶段固化为 Cairn 契约与不变量，避免进入实现后再返工。
- 设计范围：IM 首版为**纯 Go**（Go Gateway + PostgreSQL + 迁移/事件/能力策略/适配器），不修改、不启动 Python 服务；Python 只在后续 AI 阶段作为可选 Agent 运行时，通过 Go 发布的契约消费消息事件，不直连 IM 数据库。
- 参考输入：`openspec/config.yaml`、`docs/README.md`、`docs/architecture.md`、`docs/contracts.md`、`docs/database.md`、`openspec/changes/add-core-loop-closure/design.md`、`openspec/changes/add-core-loop-closure/specs/*`。

## Goals / Non-Goals

### Goals

- 以 Cairn 的通用中台模型承载 JoyMini IM 首版全量能力：会话、成员与角色、群管理、消息、已读、实时事件、附件引用、语音信令与能力策略。
- IM 首版由 Go 单独完成并独立可运行、可测试；Python 不参与 IM 首版的启动、构建、接口与数据链路。
- 把 JoyMini 旧设计中的 10 类问题转化为可执行的服务端不变量与数据库兜底约束，而不是留到实现阶段再补。
- 为后续 AI 阶段保留清晰边界：AI 只能作为可配置参与者/事件消费者接入，不侵入 IM 核心数据模型。

### Non-Goals

- 不实现 AI 对话、RAG/知识库、prompt、LLM 调用、LangGraph、评测、AI memory 与转人工触发逻辑。
- 不实现完整多租户 RBAC、低代码配置后台、管理控制台 UI 与平台前端；前端在 IM 后端核心契约冻结后另起迭代。
- 不拥有订单、物流、退款、工单、商品、拼团、支付等业务数据；业务会话只保留通用外部引用，不把业务字段写进 IM 核心表。
- 不实现媒体存储、转码或 RTC 媒体面；平台只负责上传 token/附件引用、ICE 配置与通话信令，真实媒体走 WebRTC 或外部 RTC。
- 首版不引入 Redis、Celery 或外部消息队列；状态、幂等与事件 outbox 以 PostgreSQL 为主，避免新增基础设施依赖。
- 不直接复用或迁移 JoyMini 的数据库表与服务代码；兼容策略与适配层在后续章节单独设计。
- 默认不包含转人工队列、坐席工作台与 SLA（JoyMini `admin/chat` 的 claim/queue/SLA 等能力），除非后续确认追加；默认不包含好友关系（见待确认项）。

## IM First Release Scope

### Capability Map

| 模块 | 首版范围（JoyMini 对齐，经 Cairn 重新建模） | 后端迭代 |
|---|---|---|
| 平台地基与身份 | 平台级 app/account/external identity/principal 与访问令牌；IM 仅拥有 participant 投影；API Key 换票、鉴权与范围校验；统一错误体/request id/结构化日志与脱敏；health/ready；PostgreSQL 迁移基线 | B1 |
| 会话核心 | 单聊、群聊、人工客服/业务会话类型（通用外部业务引用，不拥有业务数据）；会话创建/列表/详情；消息历史分页与 seq | B2、B5 |
| 群组与成员 | 成员与角色（OWNER/ADMIN/MEMBER）；邀请、入群审批、退群、踢人、群主转让、解散、群公告、个人禁言/全员禁言、群搜索、用户搜索 | B5 |
| 消息主链 | 文本/图片/音频/视频/文件/位置/系统消息；发送、历史查询、会话内 seq、请求幂等；服务端成员与禁言/权限校验 | B2 |
| 消息动作与已读 | 撤回、隐藏删除、清空历史、转发、已读/未读、群已读回执、置顶/免打扰、个人会话设置 | B6 |
| 实时事件 | WebSocket/SSE 连接鉴权与会话房间；消息/会话/成员/已读/撤回/typing 等事件；断线重连、按 seq 重放、基础多实例投递 | B4 |
| 附件能力 | 上传 token 发放、附件元数据与消息引用；对象存储通过适配器外接 | B7 |
| 语音信令 | ICE 配置；通话 invite/accept/reject/cancel/ICE/end/wake-up 信令；是否允许语音由能力策略控制；媒体面不走平台 | B7 |
| 能力策略与配置 | app + role + conversation type + feature 的开关与限制；版本/审计；服务端强制执行；人工专用、语音开关等示例 | B3 |
| 工程基线 | 统一 error/log/trace 点、审计、迁移不可变与启动校验、生产安全闸门、单测/集成/契约/e2e 基线 | B1 起持续 |

> B1–B7 为纯 Go 后端迭代切分；前端在核心契约冻结后另行排期。

### Scope Boundaries and Assumptions

- JoyMini 现有的会话类型（`GROUP`/`DIRECT`/`SUPPORT`/`BUSINESS`/`AI`）在 Cairn 中不按硬编码业务语义拆分；`AI` 类型与 AI 字段不进入 IM 首版，`BUSINESS` 需要时只作为通用会话类型 + 外部 `business_ref`/扩展元数据处理。
- JoyMini 的 `ChatMessage` 消息类型中，撤回不是消息类型而是消息动作；`RECALLED` 不进 Cairn 的消息内容类型枚举。
- 人工专用能力通过能力策略表达（例如只允许人工参与者/人工会话），不依赖 `handlerId` 魔法字符串或 Bot 复用真实用户。
- 首版的消息发送、撤回、转发、已读与实时事件均需具备可测的服务端不变量；具体接口字段与存储细节在后续章节展开。

## Go-Only Scope and Python Boundary

### IM First Release (Go only)

- 全部 IM 后端能力在 Go Gateway 内完成：HTTP 接口、WebSocket/SSE 推送、鉴权、能力策略判定、事务与 outbox、数据库迁移、附件 token 与语音信令适配。
- IM 首版的构建、启动、测试与验收不依赖 Python 进程；不修改 Python 服务代码、接口、配置或容器依赖。
- Go 是 IM 数据的唯一写者；任何外部服务（包括未来的 AI）都不得直连 IM 数据库或跨库查询。

### Future AI Phase Boundary

- Python 只作为后续 AI 阶段的可选 Agent 运行时：消费 Go 发布的消息/会话事件或通过 Go 契约拉取上下文，经 Go 回写结果；不直接访问 IM 数据库。
- AI 参与者在后续阶段才引入：可有独立的 participant 类型与能力策略控制，但不向 IM 核心表添加 AI/评测/转人工字段。
- 能力策略预留 feature 开关与角色语义，使「仅人工」「启用语音」「某 app 关闭 AI」等配置在服务端可执行；AI 首版不实现任何 LLM 依赖或模型调用。
- 若未来 AI 需要扩展字段，通过扩展表/扩展元数据或独立服务存储解决，不修改 IM 核心消息与会话不变量。

## JoyMini IM Legacy Design Audit

### Evidence Table

| # | 问题 | JoyMini 证据 | 影响 | 对应 Cairn 不变量 |
|---|---|---|---|---|
| 1 | 发消息/转发缺少成员校验 | `apps/api/src/common/chat/chat.service.ts:88-218` 的 `sendMessage` 只在已有消息时检查发送者，事务内直接更新会话/创建消息，没有检查当前用户是否为目标会话成员；`chat.service.ts:278-310` 的 `forwardMessage` 只查原消息，循环调用 `sendMessage` 且吞掉单目标异常，未校验原会话读取权与目标会话发送权 | 知道 conversationId 的任意用户可能向非成员会话发言或转发；部分成功不可观察 | I3、I6 |
| 2 | 禁言/全员禁言只存不拦 | `apps/api/prisma/schema.prisma:1211` 定义 `Conversation.isMuteAll`，`:1451-1452` 定义 `ChatMember.mutedUntil` 并注明需在逻辑判断；`chat.service.ts:88-218` 发送链路没有检查这两个字段 | 被禁言/全员禁言期间仍可发消息，管理动作实际不生效 | I3 |
| 3 | 会话/消息表耦合 IM、AI、业务与评测 | `schema.prisma:1200` `businessId`、`:1229-1247` `threadId/aiTitle/aiMetadata/handlerId/transferReason/transferredAt/firstResponseAt/evalRunId/evalCaseId`；`ChatMessage` 在 `:1311` `triggerMessageId`、`:1327-1331` `role/tokenCount/source` | 通用 IM 核心被单一业务的 AI/评测/客服语义污染，能力无法按 app 开关 | I2、I10 |
| 4 | 会话行同时承担 seq 发号器、列表快照与未读来源 | `schema.prisma:1218-1224` 在 `Conversation` 保存 `lastMsgContent/Type/Time/SeqId/SenderId`；`chat.service.ts:155-171` 发送事务同时自增 `lastMsgSeqId` 与更新快照；`:191-194` 更新发送者已读；`:535` 用 `lastMsgSeqId - lastReadSeqId` 算未读；`recallMessage` `:348-355` 再改快照 | 活跃会话行锁热点；快照与消息/撤回/清空历史容易漂移；未读口径依赖快照 | I5、I8 |
| 5 | 幂等语义不完整 | `chat.service.ts:95-106` 以客户端传入消息 `id` 查重，命中且发送者相同就直接返回旧消息，不比较请求内容/请求哈希；`:173-189` 创建与先查不原子；`forwardMessage` `:293-294` 每次生成新 `uuidv4()`，没有转发幂等 | 重试同 id 不同内容被静默吞掉；并发/转发重试产生重复或部分失败 | I6 |
| 6 | 聊天事件没有持久化 outbox | `chat.service.ts:239-257` 在事务提交后直接 `eventEmitter.emit`，`:368`、`:483` 同样提交后发射；只有 AI 场景在 `:196-207` 同事务写 `AiTaskOutbox`（模型见 `schema.prisma:1359`） | 提交后进程崩溃或多实例环境下事件可丢失；实时事件不可重放/审计 | I7、I11 |
| 7 | 单聊会话缺少数据库唯一约束 | `schema.prisma:1193-1257` 的 `Conversation` 没有用户对唯一键；`chat.service.ts:867-890` 的 `ensureDirectConversation` 先 `findFirst` 再 `create`，双方都设为 `OWNER`（`:884-885`）；并发请求可绕过先查 | 同一用户对产生重复单聊会话，读写分散到多条会话 | I9 |
| 8 | 已读/未读语义不可靠 | `chat.service.ts:454-479` `markAsRead` 直接把 `lastReadSeqId` 设为 `targetSeqId`，无单调保护；`:670-673` 群聊用 `findFirst` 取任意其他成员的 `lastReadSeqId` 作为 `partnerLastReadSeqId`；`:917-924` 新成员创建未初始化读起点（schema `:1463` 默认 0）；`:418-421` 清空历史只写 `clearedSeqId`，未读计算 `:535` 未考虑该边界 | 已读可回退；新成员历史全算未读；群已读回执无意义；清空历史后未读数错误 | I8 |
| 9 | 撤回/转发破坏消息不可变与原子性 | `chat.service.ts:328-341` 撤回原地修改 `content/type/meta` 并写入 `recalledContent`（schema `:1317-1322`）；`:278-310` 转发循环调用发送且只记录错误，没有源/目标权限校验与幂等 | 消息事实被改写，审计与事件重放语义不清；转发结果不完整、失败不可补偿 | I4、I3、I6 |
| 10 | 角色/身份模型混乱，缺少 app 与能力策略 | `schema.prisma:1232-1233` 用 `handlerId='awaiting_human'` 魔法字符串；`chat.service.ts:884-885` 单聊双方同为 `OWNER`；`:828-832` 客服 Bot 复用真实用户并作为 `ChatMember` 加入；`ChatMember` 仅 `userId` 未区分 human/bot/agent，也没有 app 作用域与能力策略 | 无法表达 app 级身份、人工专用、Bot/Agent 参与者与可配置功能；权限规则散落且易误判 | I10、I2、I3 |

### Reusable Directions

- `ChatMessage` 的 `@@unique([conversationId, seqId])`（`schema.prisma:1336`）证明会话内 seq 唯一约束是正确方向，Cairn 保留并强化为不变量 I5。
- `AiTaskOutbox`（`schema.prisma:1355-1359`、`chat.service.ts:196-207`）的「状态变更与投递任务同事务落库」方向可推广为 IM 全量事件 outbox（I7），不只服务 AI。
- `ChatMessageHide`（`schema.prisma:1342-1353`）按用户隐藏消息的思路可保留为独立动作，但必须补成员校验、与消息不可变约束配合（I4）。
- 撤回仅发送者、可配置时间窗等业务规则可以保留为默认策略，但实现必须从「原地改消息」改为独立动作/事件；转发应按目标返回明确结果并支持幂等。

## Cairn Hard Invariants

- **I1 单写者与数据所有权**：Go Gateway 独占 IM 数据库与迁移，只有 Go 进程写入 IM 状态；其他服务（含未来 Python AI）只通过契约交互，禁止直连或跨库 SQL。
- **I2 通用核心不耦合业务/AI/评测**：IM 核心表只包含通用会话、参与者、消息、动作、事件与能力策略；业务数据用外部引用/扩展元数据表达；AI、评测、转人工字段不进入 IM 核心模型。
- **I3 服务端强制鉴权与能力策略**：每次读写都在服务端检查 app/principal、有效成员关系、会话角色与能力策略（含禁言/全员禁言、人工专用、语音开关等），在状态写入前 fail closed；客户端参数不能绕过。
- **I4 消息不可变，动作独立**：已落库消息的 `content/type/meta` 不再原地改写；撤回、隐藏删除、转发、已读、清空历史等作为独立动作/事件记录，原始事实保留用于审计与重放，用户侧可见性由动作规则计算。
- **I5 会话内单调 seq 与事务内分配**：每个会话内 seq 唯一且单调递增；seq 分配与消息写入在同一事务内完成；事件携带 seq；跨会话不承诺全局顺序。
- **I6 请求幂等原子化**：写请求使用 `Idempotency-Key`（或等价键）+ 作用域（app/principal/operation）+ 请求哈希；同键同哈希重放同一结果，同键不同哈希返回明确冲突；幂等记录与实际状态变更原子提交；转发等批量写按目标返回明确结果并支持幂等。
- **I7 持久化事件 outbox**：状态变更与事件 outbox 在同一数据库事务落库；投递至少一次，消费者按事件 id/seq 去重；实时推送、重连与审计都从持久化事件恢复，不依赖提交后的纯内存 emit。
- **I8 可预测的已读/未读**：已读游标单调不回退；加入位置（`joined_seq`）、清空边界与已读游标是独立概念；未读数由明确公式计算；群聊已读回执按成员读取，不能取任意其他成员代替。
- **I9 单聊唯一性由数据库兜底**：单聊会话对规范化用户对建立数据库唯一约束；get-or-create 必须处理并发冲突；单聊/群聊角色显式定义，不再出现双方默认 `OWNER` 的语义混乱。
- **I10 身份与角色显式化**：app、principal、participant 分离；人类、Bot、Agent、操作员等参与者类型与角色显式枚举；禁止用魔法字符串表示状态；能力策略输入来自显式字段。
- **I11 并发与多实例安全**：正确性依赖数据库约束、行锁/事务与 outbox，不依赖单进程内存；首版不引入 Redis/MQ 等新依赖；多实例投递与重放路径纳入测试。
- **I12 可观测、审计与脱敏**：统一 request id/trace 与统一错误体；状态变更与特权操作写审计；结构化日志不输出 token、密钥或完整消息全文；迁移/启动校验与生产安全闸门 fail fast。

## Open Questions

以下问题不阻塞第 1 章，但进入对应章节前需要确认：

1. **好友关系**：JoyMini schema 还有 `Friend`/`FriendRequest`（`apps/api/prisma/schema.prisma:1473`、`:1492`），之前确认的 IM 首版对齐清单未包含好友体系。默认不纳入首版；若需要，请确认是否追加到 B5 或单独立项。
2. **人工客服工作台/SLA**：默认排除转人工队列、`claim/queue/reply/close/reopen/handler` 与 SLA 接口；如果 IM 首版需要供人工坐席使用的客服工作台后端，需追加约 1 个后端迭代。
3. **身份接入协议与平台级角色**：已确认首版由业务后端负责用户登录，使用 App API Key 通过 Cairn 换票接口换取带 `im` scope 的短期平台访问令牌；平台账号、外部身份、principal、token 与身份来源端口属于跨 IM/AI 的平台身份层，未来可接 Cairn 统一登录；`app` 是接入平台/租户边界，同一平台多个后端共享 app 并通过多把 API Key 接入；不同业务平台使用不同 app；IM 仅拥有 participant 投影。B1 只做最小权限与受控 API Key，不做平台级角色表/完整 RBAC 与管理后台；平台级 app admin/operator 角色与配置写权限留待后续能力策略/管理迭代（见 [Identity Model and Auth Boundary](#identity-model-and-auth-boundary)）。
4. **附件与语音的外部依赖**：对象存储选型与上传凭证格式、STUN/TURN/ICE 配置来源及外部 RTC 提供方；首版是否只提供适配器接口与 dev/test mock，生产接入留到部署阶段。
5. **JoyMini 兼容口径**：后续是让 JoyMini 客户端/Flutter 直接改调 Cairn 新契约，还是额外提供 JoyMini 现有接口/字段兼容层；这会影响 Step 6 的迁移设计与前端迭代。
6. **前端承载形态**：平台自带 Web IM 客户端 + 管理控制台，还是 JoyMini Flutter 客户端适配，或两者都要；只影响后端契约冻结后的前端迭代排期。

## Environment, Layering and AI Extension Boundary

### Platform Conformity Constraints

- **能力中台，不是业务后台**：IM 是 Cairn 的通用平台能力；参考应用和业务系统不进入部署拓扑、不拥有 IM 表，只以 app、principal、会话类型、能力策略和外部业务引用接入。
- **app/principal 为一等边界**：受保护请求先解析 app 与 principal；成员、角色和功能开关按 app + 会话类型 + feature 在服务端判定；不得把 JoyMini 的特定业务语义、魔法字符串或业务字段写进 IM 核心表、环境名或配置键。
- **业务策略不放进环境变量**：`APP_ENV` 和部署 profile 只描述运行环境与启动角色；按 app 的功能开关（语音、仅人工、未来是否允许 AI 参与）存数据库能力策略并写审计（B3），环境变量只承载进程注册、资源上限和基础设施绑定。
- **契约优先、供应商可替换**：对外 HTTP/事件/错误遵循版本化契约；对象存储、语音 ICE/RTC、身份来源等外部依赖通过端口/适配器接入，dev/test 使用确定性替身，domain 不依赖具体供应商。
- **模块化单体，保留拆分缝**：IM 首版是 Go `gateway` 内的独立能力模块，拥有自己的分层和表集，只通过显式端口与其他模块交互；未来可以沿同一边界拆分，而不改变外部契约或数据所有权。
- **交付物不绑定单一应用**：IM 首版必须能独立构建、启动和测试；任何参考应用或未来 AI 接入都是可选扩展，不能成为 IM 主链的强制依赖。

### Environment Dimensions and Deployment Profiles

环境由两个正交维度组成，不得混用：

| 维度 | 取值 | 作用 |
|---|---|---|
| `APP_ENV` | `dev` / `test` / `staging` / `prod` | 控制安全严格度、mock 许可、日志形态、seed/reset 与生产闸门；沿用 [architecture.md](../../../docs/architecture.md) §6.1 的环境矩阵 |
| 部署 profile | `im`（首版）；后续可选 `ai` | 控制实际启动哪些运行角色；profile 不改变 `APP_ENV` 的安全语义，`APP_ENV` 也不能用来开关模块 |

- **IM profile（首版）**：仅启动 Go `gateway` 与 PostgreSQL 17。不启动、不构建、不依赖 Python、LLM/embedding 服务、models profile、R2、toolservice、ragservice，也不引入 Redis、Celery 或消息队列。
- **AI profile（后续可选）**：按需叠加独立的 Python `agent` 及所需服务；其配置、密钥和就绪检查与 IM 隔离。未启用 AI profile 时，IM 不读取、不校验 `AGENT_BASE_URL`、`TOOL_SERVICE_BASE_URL`、`RAG_SERVICE_BASE_URL` 等 AI 上游配置，这些配置缺失不能使 IM `/ready` 失败。
- **参考应用不是部署单元**：业务接入不新增平台进程，不持有数据库表；只通过 app/principal、能力策略和外部业务引用使用 IM 能力。

### Runtime Topology and Data Ownership

- **部署形态**：IM 是 `gateway` 内的独立能力模块（模块化单体），沿用单一外部入口与单一写者；首版不新增独立 `imservice` 进程或第二个外部入口。模块边界必须清晰，为后续拆分保留缝。
- **数据归属**：IM 数据归 `gateway`，使用 PostgreSQL 17 数据库 `cairn_gateway`，迁移目录为 `go/migrations/gateway/`。IM 表集由 IM 模块独占；其他模块不得直接读写或跨表 JOIN。迁移角色负责 DDL，运行时角色只有必要 DML 权限，生产禁用 AutoMigrate。
- **通用核心约束**：IM 核心表不出现 AI、评测、转人工或业务字段；未来 AI 不持有 `cairn_gateway` 凭据，也不允许跨库或直连查询。
- **IM 数据库镜像**：IM 不依赖 pgvector、`pg_textsearch` 或中文分词扩展，IM profile 使用官方 PostgreSQL 17 镜像并锁定具体 tag/digest；RAG/AI profile 再按 ADR 0000 使用带扩展的自定义 PostgreSQL 17 镜像，不把扩展依赖提前塞进 IM。
- **环境拓扑**：
  - `dev`：本地最小 compose 启动 PostgreSQL 17 与 `gateway`，使用合成数据；不启动 Python/AI 服务。
  - `test`：每个测试套件使用独立 PostgreSQL 17 容器或测试库，不共享 schema；配置由测试直接注入，不依赖进程环境变量。
  - `staging`：类生产部署、禁止 mock、独立合成数据，用于迁移、就绪与安全闸门验证。
  - `prod`：使用同一不可变镜像、非 root 运行；迁移作为前置步骤并具备已验证备份/恢复点；仅 `gateway` 经受控入口对外，数据库不直接暴露；禁止 seed/reset/清理脚本。未来 AI 服务只作为内部可选单元，缺失时 IM 仍正常运行。
- **依赖与就绪**：`/health` 只表示进程存活，不检查外部依赖；`/ready` 只检查当前 profile 已启用依赖（数据库连接、迁移版本与 dirty 状态、必要配置），返回 200/503 且不泄露连接串、密钥或内部细节。

### Configuration Layers and Ownership

- **加载与优先级**：沿用 [ADR 0000](../../../docs/adr/0000-tech-stack.md) §2.5——Go 使用显式 `viper.New()` + 逐键 `BindEnv`，优先级为默认值 < 非密钥可选文件 < 本地开发 `.env` < 进程环境；密钥在生产只从环境/密钥注入。配置在 composition root 一次性加载为强类型对象并校验，使用错误聚合一次报告全部非法项并 fail-fast；测试直接注入配置，禁止包级可变单例或 import 时读环境变量。
- **命名空间与归属**：
  - 通用：`APP_ENV`、`SERVICE_NAME`、`VERSION`、`LOG_LEVEL` 等；
  - Gateway 进程：`GATEWAY_*`（监听地址、数据库连接、连接池、超时、优雅退出等）；
  - IM 能力：`IM_*`（仅资源上限与连接/超时等进程级参数；具体键由对应阶段规格冻结后登记）；
  - 未来 AI：`AGENT_*`、`LLM_*`、`EMBEDDING_*` 等只由 Python composition root 读取。模型 API key 不注入 IM 进程，数据库凭据不注入 Python 进程。
- **权威变量表**：IM profile 的完整变量、默认值/合成值、必填性与密钥标记以 [docs/environment.md](../../../docs/environment.md) 为准；本章不重复列出键清单，避免双份维护。
- **安全闸门**：`APP_ENV=prod` 时禁止 mock、debug 和弱密钥；缺少必填配置或配置非法时启动失败并输出脱敏摘要；日志与错误响应不包含 DSN、token、密码、完整消息正文或堆栈。业务能力开关不得通过环境变量覆盖数据库能力策略。

### Code Layering and Composition

- **依赖方向**：严格遵循 `handler → service → domain ← repository/infrastructure`，另有只放通用能力的 `platform` 和显式装配的 composition root（`go/cmd/gateway/main.go`）。
- **IM 映射**：落在 `go/internal/modules/im/{handler,service,domain,repository,adapter,client}`（目录目标见 [architecture.md](../../../docs/architecture.md) §7.2；进程装配与路由在 `go/internal/apps/gateway/{app,config,router}`）——handler 只做协议解析、校验 DTO、提取请求上下文和响应编码；service 负责用例、事务边界、幂等、能力策略调用与事件编排；domain 保持实体、规则、端口和领域错误，不依赖框架/DB/IO；repository 负责 SQL、迁移辅助与 outbox；`adapter/` 实现 identity 的 `ParticipantProvisioner` 等跨模块端口并提供外部适配，不 import identity 的 repository/service/handler，不涉及 SQL 时只做端口转发。
- **环境差异只在装配层**：dev/test 替身与真实适配器均由 composition root 按配置选择；domain/service 不判断 `APP_ENV`，不 import AI 模块或模型 SDK。
- **模块边界**：IM 模块只通过明确的端口与平台包、外部适配器交互；SQL 仅存在于 repository/infrastructure；跨模块不共享可变状态、不建立共享表写入路径。

### AI Phase Extension Path

- **阶段隔离**：IM 首版纯 Go，构建、启动、测试与验收不依赖 Python；未来 AI 作为独立可选运行单元（`ai` profile）加入。
- **交互契约**：AI 消费 Go 发布的持久化事件 outbox，或经 Go API/契约拉取上下文；所有状态回写必须经 Go API/契约完成。AI 不得直连 IM 数据库，事件消费者必须按事件 id/seq 幂等去重。
- **故障隔离**：AI 不可用、超时或未部署不得阻塞 IM 的发送、历史、已读与实时主链；写路径不得同步依赖 AI，必要的同步调用必须有超时与降级，不能把 AI 变成 IM 的强依赖。
- **扩展位置**：AI、评测等专用数据通过扩展表、扩展元数据或独立服务保存；AI 参与者类型、角色语义与能力策略开关在 B3 能力策略中预留并由服务端强制；不向 IM 核心表添加 AI/评测/转人工字段。
- **测试边界**：IM 测试不启动 Python；跨服务契约测试另立范围并读取共享契约 fixture，不与 IM 纯 Go 测试混在一起。

### Non-Goals and Deferred Items

- 首版不引入 Redis、外部消息队列、Celery、K8s/Helm、配置中心或自动发布平台。
- 不在本章定义具体表结构、接口字段、迁移 SQL 或实现任务；这些在各阶段 change 的行为规格与实施任务中展开。
- 不创建或修改实现文件；环境搭建与代码实现须在本章及 B1 对应设计确认后进行。

## Identity Model and Auth Boundary

### Design Decisions

- **平台身份而非 IM 登录**：登录/账号是跨 IM 与未来 AI 共用的平台能力，不能命名为 IM 专属登录或 IM 专属鉴权配置。B1 不实现 Cairn 登录、OTP 或 OAuth；业务后端（如 JoyMini）继续负责用户登录后，使用 App API Key 调用 Cairn 换票接口，换取带 `im` scope 的短期**平台访问令牌**。
- **app 是接入平台/租户边界**：一个业务平台对应一个 `app`（例如 JoyMini）；同一平台的多个后端/渠道（客户端后端、管理端后端）共享该 app，使用各自命名的多把 API Key 接入并在同一 app 内共享 principal 与 IM participant。不同业务平台使用不同 app，数据与主体隔离。B1 不新建 platform/tenant 父表，未来如需组织层可在 app 之上增量扩展。
- **身份来源与能力域分离**：`(provider, issuer, subject)` 标识外部身份来源，`scope` 标识平台能力域（B1 为 `im`，未来 AI 为 `ai`）。平台身份层保留 `accounts`、`external_identities`、`principals` 与可替换的身份来源验证端口；IM 只拥有 `participants` 投影。
- **B1 最小闭环**：落地 app/多 API Key、app 身份来源白名单、account、external identity、principal、`im` scope 的 participant 投影与短期平台访问令牌；不做平台级角色表、完整 RBAC、管理后台与前端。会话角色 `OWNER/ADMIN/MEMBER` 由 B2/B5 定义，能力策略由 B3 定义。
- **服务端解析身份**：受保护请求由服务端从平台访问令牌解析 `app + principal`，IM 请求再由 IM 模块解析启用状态 participant；业务层 MUST 只使用服务端解析结果，不信任请求体、查询参数或客户端自定义身份头。

### Terms and Boundaries

| 概念 | 定义 | 关键边界 |
|---|---|---|
| `app` | 接入 Cairn 的业务平台/租户隔离边界 | `code` 唯一；数据、principal、participant 与能力策略按 app 隔离 |
| API Key | app 下某个后端/渠道的服务端凭据 | 同一 app 可有多把命名 key；只存前缀 + 哈希；支持轮换/撤销；不把后端拆成多个 app |
| 身份来源 | `(provider, issuer, subject)` 外部身份命名空间 | `provider`/`issuer` 区分平台与内部 ID 空间；`subject` 为该命名空间内稳定标识 |
| `scope` | 平台能力域，如 `im`，未来 `ai` | 不是接入平台；API Key 的允许 scopes 限制可换取的 token scopes |
| `account` | 跨 app 共用的全局账号容器 | 不存登录凭据或业务字段；同一外部身份唯一映射一个 account |
| `principal` | app 作用域可鉴权身份 | 关联 account（非人类/纯服务身份可空）；类型与状态显式枚举 |
| `participant` | IM 能力域对 principal 的参与者投影 | B1 一对一；仅在请求 `im` scope 时创建/复用；不存业务字段 |

### Identity Layers and Data Model

| 概念/表 | 作用域 | B1 职责 | 关键约束 |
|---|---|---|---|
| `apps` | 平台接入层 | 接入平台边界与状态 | `code` 唯一 slug；`status` 仅 `ACTIVE/DISABLED` |
| `api_keys` | app | 后端/渠道换票凭据 | 仅存 `key_prefix + key_hash`；同 app 多把命名 key 可轮换/撤销；`scopes` 为允许的能力域子集，B1 仅 `im`；不存明文 |
| `app_identity_sources` | app | 允许该 app 断言的外部身份命名空间 | `(app_id, provider, issuer)` 唯一；未登记命名空间的断言返回 403 |
| `accounts` | 平台 | 跨应用共用的全局账号容器 | B1 不存登录凭据或 JoyMini 业务字段；状态显式枚举 |
| `external_identities` | 平台 | 外部身份到 account 的唯一映射 | `(provider, issuer, subject)` 唯一；`provider`/`issuer` 规范化小写 slug；`subject` 保真保存并校验长度/控制字符/首尾空白 |
| `principals` | app | app 作用域可鉴权身份 | `principal_type`（`HUMAN/BOT/AGENT/OPERATOR/SERVICE`）与状态显式枚举；可选最小展示资料 `display_name`/`avatar_url`；account-backed 按 `(app_id, account_id) WHERE account_id IS NOT NULL` 唯一；`HUMAN/OPERATOR` 必须关联 account |
| `participants` | app/IM | 进入 IM 会话的参与者投影 | 与 principal 在 B1 一对一；显式 `participant_type` 与状态；不存展示字段或业务属性 |

- 同一外部身份重复换票 MUST 幂等复用同一 account、app principal 与（`im` scope 时的）participant，并由数据库唯一约束兜底并发；同一 account 在不同 app 下映射为不同 principals，互不越权。
- API Key 格式约定 `cairn_ak_<prefix>_<secret>`，服务端只存唯一前缀与 SHA-256 哈希，按前缀定位后恒定时间比较；明文只在受控发放时展示一次。
- 所有类型、状态与错误语义使用显式枚举/常量与数据库约束，禁止魔法字符串与 `handlerId` 哨兵。
- B1 不建登录凭据表、验证码表、OAuth 绑定表与会话表；这些属于未来统一登录扩展，不影响当前平台身份表结构。

### Platform Identity and IM Ownership

- **平台身份模块**拥有 `apps`、`api_keys`、`app_identity_sources`、`accounts`、`external_identities`、`principals`、身份来源端口、令牌签发/校验与鉴权中间件。
- **IM 模块**拥有 `participants` 与后续 IM 表；换票请求含 `im` scope 时，平台身份服务通过 IM 提供的参与者投影端口在同一事务内创建/复用 participant；平台身份模块不直接读写 IM 表，IM 模块不直接读写平台身份表，禁止跨模块 JOIN。
- B1 两者都在 Go gateway 进程与 `cairn_gateway` 数据库中，保持逻辑模块、迁移与写入所有权清晰。未来 Python AI 不持有数据库凭据或签名密钥，只通过 Go gateway 的公开契约/事件使用同一平台身份与 token（未来 `ai` scope），不直接访问 IM 或平台身份表。

### Credential Exchange and Token Semantics

- **换票入口**：`POST /v1/auth/token` 仅接受业务后端携带的 `X-API-Key`，请求体包含 `provider`、`issuer`、`subject`、`principal_type`、`scopes`（B1 为 `["im"]`）与可选最小 `profile`；不携带 `participant_type` 等 IM 专属字段。
- **换票校验**：API Key 必须存在、启用、哈希匹配且所属 app 启用；请求的 `(provider, issuer)` 必须在 `app_identity_sources` 中已登记，否则 403；请求 scopes 必须非空、合法且为 key 允许 scopes 的子集。成功时单事务幂等 upsert account、external identity、principal，并在含 `im` scope 时创建 participant；任一失败整事务回滚。
- **平台访问令牌**：短时效签名 JWT，B1 固定 HMAC-SHA256（仅允许该算法），claims 为 `iss=cairn`、`aud=cairn-api`、`sub=<principal_id>`、`app_id`、`scopes`、`jti`、`iat`、`exp`，header 带 `kid`；不含 `participant_id`、外部 subject、展示资料或业务字段。默认 TTL 900 秒（允许 60–3600），不签发 refresh token；过期后客户端经业务后端重新换票。
- **凭据边界**：业务接口只接受 `Authorization: Bearer <平台访问令牌>`；换票接口只接受 `X-API-Key`；任何凭据不得从 URL/query 参数读取或写入日志。token 使用平台级配置密钥签名，生产禁止弱密钥/默认密钥与 mock 身份。
- **配置命名空间**：身份配置统一使用平台级 `AUTH_*`（`AUTH_TOKEN_SIGNING_KEY`、`AUTH_TOKEN_SIGNING_KEY_ID`、可选 `AUTH_TOKEN_PREVIOUS_VERIFY_KEYS`、`AUTH_TOKEN_TTL_SECONDS`、`AUTH_MOCK_IDENTITY_ENABLED`），不使用 `IM_*` 鉴权前缀，也不使用单一 provider 环境变量枚举多平台/多身份来源；具体登记见 `add-im-foundation` D4 与 `docs/environment.md`。
- **身份来源端口**：定义 `IdentityAssertionVerifier` 端口，统一产出已验证断言 `{provider, issuer, subject, principal_type, profile}`，再交给同一账号解析、principal 投影与令牌签发服务。B1 实现「已认证 app API Key 信任的业务后端断言」适配器与仅 dev/test 的 mock；未来手机号验证码/OAuth/密码等严格只新增登录入口与验证适配器，复用同一 token/principal 与按 scope 的 participant 投影链路。

### Authentication Flow and Authorization Boundary

- 中间件顺序只沿用 `docs/architecture.md` 的固定顺序：`recover → request-id → logging → rate-limit → timeout → body-limit → auth → handler`，不另立一套；既有 ReadinessGate 作为认证前的就绪门禁保留。`/health`、`/ready` 不要求身份；换票路由使用 API Key 验证，受保护业务路由在 auth 阶段使用平台访问令牌。
- 平台访问令牌鉴权 MUST 先验证签名、算法白名单、`iss`/`aud`、`kid`（含轮换期 previous verify key）与时间窗口，再按 `app_id + sub` 查库确认 app 与 principal 启用状态；IM 路由还必须检查 token 含 `im` scope，并按 `(app_id, principal_id)` 解析启用状态 participant。token 声明不是权限真相源，数据库状态与后续能力策略/角色校验为准。
- 认证与授权分离：缺失/非法/过期/篡改/错误算法/未知 `kid`/撤销凭据或禁用 app/principal/participant 返回 `401 UNAUTHORIZED`；合法身份跨 app、scope 不足、API Key 未允许该 scope、断言未登记身份来源、冒用其他主体或后续权限不足返回 `403 FORBIDDEN`；请求格式/类型/未知字段非法返回 `400 INVALID_REQUEST`；数据库不可用按就绪闸门返回 `503 SERVICE_UNAVAILABLE`；401/403 均不执行写副作用且不泄露资源或账号是否存在。
- Gateway 鉴权后以 `X-App-Id`、`X-Principal-Id`、`X-Principal-Type`、`X-Scopes` 向内部服务传播身份上下文，必须覆盖或拒绝外部传入的同名头；不再设置与 app 边界重复的旧租户头。业务层可用这些服务端解析字段，但不得据此绕过 service 层资源级授权。
- 鉴权只落地身份上下文注入与拒绝；成员、会话角色、能力策略等资源级授权在后续阶段 service 层执行，B1 不散落业务权限规则。

### JoyMini Identity Mapping

- JoyMini `User.id` → `(provider=joymini, issuer=user, subject=<User.id>)`，`principal_type=HUMAN`；JoyMini `AdminUser.id` → `(provider=joymini, issuer=admin, subject=<AdminUser.id>)`，`principal_type=OPERATOR`。两个 ID 空间使用不同 issuer，绝不混用。
- JoyMini `User.isRobot=true` 账号与 `SupportChannel` 绑定的虚拟 Bot → `provider=joymini`、独立 `bot` issuer 下的稳定 subject，`principal_type=BOT`；Bot/操作员不复用真实用户记录，也不使用 `awaiting_human` 等魔法值。IM participant 的显式 `participant_type` 与 principal 类型一致（B1）。
- JoyMini 客户端后端与管理端后端各持独立命名 API Key（如 `joymini-client`、`joymini-admin`），但同属 `app=joymini`，因此用户与客服/管理员共享同一 app 的 principal 空间，可进入同一会话；其他业务平台注册为独立 app。
- 业务后端负责声明外部身份与主体类型；Cairn 只按已认证 App API Key 与 app 身份来源白名单信任该声明并做最小字段校验，不直连 JoyMini 数据库校验，不复制 JoyMini 业务用户表。

### Future Unified Login and AI Extension

- 登录/账号中心是跨平台能力，但 B1 不实现 Cairn 登录接口。未来新增平台登录能力时，新增凭据/验证码/OAuth 绑定与登录会话表，新增 `IdentityAssertionVerifier` 适配器（如 `(cairn, phone, ...)`、OAuth issuer），复用现有 account/principal/participant 与平台访问令牌签发，不重构 IM 鉴权中间件或 IM 身份表。
- 未来 AI 能力使用相同平台身份、principal 与 token，增加 `ai` scope 与相应 API Key 允许 scopes；AI 不依赖 participant，也不持有 Go 数据库或签名密钥；`app_identity_sources` 可扩展到 `(cairn, phone)` 等共享身份来源。
- `accounts` 已为跨应用账号预留；同一账号关联多个 app principal 的能力保留扩展位。跨 provider 身份合并/找回密码等账号治理在对应平台身份迭代定义。

### Non-Goals and Deferred Items

- 不做 Cairn 登录、OTP、OAuth、密码、风控、登录会话、找回密码；不做平台级 RBAC/管理后台/前端。
- 不做跨 provider 自动账号合并、跨应用权限中心、平台/租户父表与 API Key 配额/限流；不迁移 JoyMini 用户业务数据。
- 本章不定义具体表 DDL、接口字段与测试任务；由 `add-im-foundation` 的 design/spec/tasks 承接。

## Conversation and Message Mainline Boundary (B2)

> 只定 B2 边界与不变量；表/接口/错误/任务见 [add-im-messaging/design.md](../archive/2026-12-24-add-im-messaging/design.md)、[spec.md](../archive/2026-12-24-add-im-messaging/specs/im-messaging/spec.md)、[tasks.md](../archive/2026-12-24-add-im-messaging/tasks.md)。JoyMini 只作行为对照，取舍沿用旧设计审计；本章不授权实现。

### B2 要做什么

- **会话**：`DIRECT | GROUP | SUPPORT | BUSINESS` 最小创建、成员列表/详情；`BUSINESS` 只带成对通用外部引用。
- **单聊**：数据库唯一约束保证同 app 同一参与者对只有一个 `ACTIVE` 会话，并发 get-or-create 返回同一会话。
- **消息**：`TEXT | IMAGE | AUDIO | VIDEO | FILE | LOCATION | SYSTEM` 字符串类型，严格校验 content/meta，写入不可变；公共接口拒绝 `SYSTEM`。
- **seq 与幂等**：独立分配器在发送事务内原子递增 `seq`，提交后连续无缺口；发送必填 `Idempotency-Key`，同键同哈希重放原消息，异内容 409。
- **校验与分页**：成员/禁言/策略在分配 seq 前 fail closed；历史按 `after_seq`/`before_seq` + 有限 `limit` 稳定读取，列表 keyset，不存快照/未读数。
- **边界**：不做实时推送/outbox 投递、群成员管理、动作/已读、附件/AI/业务字段。

### 不变量与细节

- 5 张表归属 `im` 模块并按 `app_id` 隔离：`conversations`（类型/状态 CHECK、仅 BUSINESS 外部引用、规范排序 `direct_a/b`）、`conversation_members`（角色 `OWNER|ADMIN|MEMBER`、`muted_until`；单聊双方 `MEMBER`，群创建者 `OWNER`，其余 `MEMBER`）、`conversation_sequences`（每会话 `last_seq`/`last_activity_at`）、`messages`（唯一 `(conversation_id, seq)` 与 `(app_id, id)`；SYSTEM 发送者空；类型化 meta/内容 CHECK）、`message_idempotency`（作用域主键含键哈希，存 32 字节请求哈希与 `message_id`）。新表以 `(app_id, conversation_id)` 复合外键同 app；会话/成员/消息的参与者引用与幂等到消息的引用均以含 `app_id` 的复合外键保证同 app，参与者 active 由写入前事务查询校验。
- 单聊部分唯一索引 `(app_id, direct_a, direct_b) WHERE type='DIRECT' AND status='ACTIVE'`；get-or-create 用 `INSERT ... ON CONFLICT DO NOTHING` 后重读已提交会话。
- 运行时 `messages` 与 `message_idempotency` 仅 SELECT/INSERT（无 UPDATE/DELETE），其余表 SELECT/INSERT/UPDATE（无 DELETE/TRUNCATE）；历史/最后消息走 `(conversation_id, seq)`，列表按 `last_activity_at DESC, conversation_id DESC` keyset。
- 发送事务固定顺序：① 从 B1 鉴权上下文取身份，确认会话 `ACTIVE` 且成员，否则 404 → ② 预生成 UUIDv7 ID 并插幂等占位（冲突等待：异哈希 409，同哈希读原消息重放）→ ③ 新建路径查个人禁言（注入时钟 `muted_until > now`）、全员禁言（拒 `MEMBER`，`OWNER/ADMIN` 仍受个人禁言）与 B3 中性策略端口，拒绝回滚占位 → ④ 原子分配 seq、插消息、同事务调 `MessageEventRecorder`（B2 no-op，B4 换 durable outbox）→ 提交；首次 201、重放 200。
- 请求哈希覆盖 `conversation_id`/`type`/`content`/类型化规范化 `meta`，长度前缀编码后 SHA-256，幂等键只存哈希。错误语义：认证 401、格式/参数 400、超限 413、禁言/策略 403、未知/非成员/归档 404、幂等冲突 409、DB 不可用/超时 503/取消；日志只记元数据。
- **衔接**：B3 替换策略端口；B4 在事件端口写同事务 outbox，不做内存 emit/WS/SSE；B5/B6/B7 分别扩展群生命周期、动作/已读、附件/语音，不得改写消息事实。无 JoyMini 兼容层。
- **落位**：当前 `go/internal/gateway/{domain,service,repository,handler}/im`，`cmd/gateway/main.go` 装配到受保护 `/v1`；后续迁至 `internal/modules/im/*`。SQL 只在 repository，不跨模块 JOIN。新增迁移 `go/migrations/gateway/0003_im_messaging_baseline.up/down.sql`（5 表/约束/索引/最小授权，down 逆序）；不新增 `IM_*` 环境变量、依赖、进程或 worker。

## Capability Policy Boundary (B3)

> 本章已由人工审阅确认（2026-12-24），管理员授权原语已确认为方案 A（API Key `im_admin` scope）。这里只定 B3 边界、判定语义、执行顺序与不变量；具体表结构、管理接口、错误码与任务拆分在 [add-im-capability-policy/design.md](../archive/2026-12-26-add-im-capability-policy/design.md)、[spec.md](../archive/2026-12-26-add-im-capability-policy/specs/im-capability-policy/spec.md)、[tasks.md](../archive/2026-12-26-add-im-capability-policy/tasks.md) 中细化（当前为待人工确认的 B3 设计/规格/任务草稿）；本章不授权实现。

### B3 要做什么

- **可配置能力策略**：按 `app + 会话角色 + 会话类型 + feature` 声明开关与限制，替代 B2 写死的 `AllowAllSendPolicy`；策略保存为不可变版本，并记录变更审计。
- **服务端强制判定**：在状态写入与副作用前做策略判定；判定只使用服务端解析的身份与上下文，客户端参数不能绕过。
- **B2 消息发送接入**：消息发送事务调用真实策略实现；保持 B2 的幂等、重放、禁言与 seq 顺序不变量，不因接入策略而改变既有语义。
- **统一判定端口**：为 B4–B7 的会话创建、群管理、消息动作、附件与语音等入口提供同一能力策略端口；后续能力不得在 handler 中零散硬编码开关。
- **边界**：不做管理后台/UI、完整多租户 RBAC、按用户粒度的策略覆盖、灰度发布/审批流、语音媒体面、附件存储、实时投递与 AI 调度；这些另行迭代。

### 策略模型与判定语义

- **作用域和维度**：规则按 `app`、**会话角色**（`OWNER | ADMIN | MEMBER`）、**会话类型**、`feature` 匹配，效果为 `ALLOW | DENY`。`app` 只从服务端已鉴权上下文取得，绝不从请求体、查询参数或客户端头读取。
- **区分角色与主体类型**：会话角色表示成员在会话内的权限层级（`OWNER/ADMIN/MEMBER`）；主体类型表示身份类别（`HUMAN/OPERATOR/BOT/AGENT/SERVICE`）。规则不得把两者混写；未进入既有会话、尚无会话角色的动作（如会话创建）以显式空角色上下文判定，不得伪造角色，其 feature 与角色语义在 B3 change 中冻结。
- **Feature 注册表**：feature 使用稳定字符串标识并显式注册，首版包含 `im.message.send`、`im.voice.call` 等（完整清单在 B3 change 冻结）；消息类型属于判定上下文，不拆成独立 feature。未注册或未知 feature 一律拒绝，不得静默放行。
- **主体约束是强制收窄条件**：`allowed_actor_types`（若某 feature 声明）是独立于 `ALLOW` 规则的前置约束；主体类型不在允许集合内直接拒绝，更宽泛的 `ALLOW` 规则不能绕过。“人工专用”用该约束表达，“语音关闭”用对应的 `DENY` 规则表达。
- **优先级与冲突**：草稿建议按匹配精确度排序（同时限定会话角色与会话类型的规则优先于仅限其一或通配的规则），同优先级 `DENY` 优先，未匹配任何规则时取该 feature 的显式默认值。最终全序规则在 B3 change 冻结；写入时必须拒绝同一优先级下作用域重叠且效果冲突的规则，或以稳定可复现的消解规则处理，不得依赖存储顺序。
- **默认值随基线版本持久化**：每个 app 存在持久化的不可变基线版本（version 0），feature 默认值与主体约束包含在基线快照内；不得在代码中保留绕过版本与审计的可变默认回退。`im.message.send` 基线默认 `ALLOW` 以保持 B2 行为，人工专用与语音等新能力基线默认 `DENY`。
- **判定输出与错误**：判定结果包含 allow/deny 与本次使用的明确策略版本；拒绝返回 403 且不产生任何副作用；策略读取或存储技术故障必须 fail closed 并返回 503，不得伪装成 403；公共拒绝响应不得泄露策略内容、规则细节或资源存在性。

### 判定点与执行顺序

- **统一能力判定端口**：输入至少包含 `app`、`principal`、`participant`、主体类型、`conversation`（适用时）、会话角色、会话类型、`feature` 与动作上下文（如消息类型）；输出 allow/deny 与策略版本。策略实现只消费调用方传入的上下文，不得自行回查成员关系。
- **B2 调用方改动**：现有 `SendPolicyInput` 不含会话角色与主体类型，B3 必须由消息服务在调用前传入；消息发送事务顺序保持：鉴权 → 会话/成员校验 → 幂等占位及同键重放 → 禁言 → 能力策略 → 分配 seq / 写消息 / 写事件。策略拒绝回滚幂等占位；同键重放仍先于禁言与策略校验，符合 B2 已归档约定。
- **后续能力复用**：B4–B7 在各自产生副作用前调用同一判定端口；会话入口与 proposal 列出的其他入口同样经过统一端口，不得在 handler 层散落硬编码。语音信令的业务入口归 B7，B3 只保证判定端口与语义能拒绝语音 feature 且在信令副作用前调用。
- **读一致性与线性化点**：一次判定原子读取当前版本指针与对应的不可变快照，使用同一个版本号。线性化点在读取时；策略更新提交后“新请求生效”指提交后开始的判定，提交前已开始的判定允许按旧版本完成，但不得混用两个版本的规则。

### 版本化、审计与并发更新

- **版本存储**：按 app 维护单调递增版本号、不可变版本快照与当前版本指针；基线 version 0 持久化，快照一经写入不可修改。
- **单事务更新**：策略修改在单个数据库事务内完成：app 作用域管理员授权校验（服务端验证的身份 API Key `im_admin` scope，默认拒绝）→ 校验 payload 与 `expected_version` → 以 CAS 或行锁推进当前指针 → 写入新版本快照与审计记录；并发版本冲突返回 409，非法 payload 返回 400，未授权返回 401/403。所有校验不通过时不得产生版本或审计写入。
- **写入前校验**：未知 feature、未知会话角色、未知主体类型、空主体集合、非法 effect、同优先级冲突重叠规则、超限 payload 与未知字段均在写入前拒绝；更新接口的幂等语义（是否要求 `Idempotency-Key`）列为待确认。
- **审计归属**：策略变更审计通过 IM 领域审计端口发起，由 audit 模块在同一事务写入 `audit_events`（append-only）；IM 模块不得自建审计表或直接写 `audit_events`。审计记录操作者、app、版本、变更前后摘要与 request id，不写密钥、token、PII 或完整消息正文。
- **读取与缓存**：B3 不引入跨实例缓存；判定读取已提交的当前版本。未来若引入缓存，必须按策略版本失效且不得改变本次判定与版本号的一致性。

### 管理入口、授权与安全边界

- **主体类型不等于管理授权**：`OPERATOR` principal type 只是业务后端断言的身份类别（见第 3 章），不构成修改策略的授权；业务后端可用 App API Key 断言 `OPERATOR`，因此不得仅按类型放行策略写操作。管理授权原语已于 2026-12-24 确认采用方案 A：为身份 API Key 增加 `im_admin` scope（`scopes` 允许 `im`/`im_admin`，默认拒绝）；管理路由与服务要求服务端验证的 `im_admin` scope，管理 API Key 使用 `["im","im_admin"]` 并复用现有发放/撤销/哈希机制；仅 `OPERATOR` 类型或仅普通 `im` scope 一律拒绝。具体迁移、scope 常量与管理接口契约在 B3 change 中冻结。
- **管理接口契约**：管理读/写接口的方法、路径、请求/响应 JSON、状态码与错误码留给 B3 change 契约冻结；`app_id` 只来自服务端身份上下文，禁止跨 app 访问其他 app 的策略。
- **安全边界**：策略表对运行时角色只授最小权限；管理接口与审计日志做脱敏；公共错误响应不外泄策略细节、版本或规则列表；策略配置不通过环境变量下发或覆盖。

### 落位与衔接

- **模块落位**：策略 domain/service/repository 归 `im` 模块所有，新增独立迁移版本（表名、列类型、约束与 DDL 留给 B3 change 设计）；策略实现不新增服务、进程、worker 或 Redis；SQL 只在 repository 中且不跨模块 JOIN；装配时在 composition root 用真实策略替换 B2 `AllowAllSendPolicy`，不改变其他模块边界。
- **B4–B7 衔接**：后续迭代复用同一能力判定端口与策略版本语义；各能力的具体 feature、动作上下文与调用点在其自身 change 中定义，但均须在副作用前调用。语音信令入口归 B7，B3 spec 中语音拒绝场景的归属需在后续对齐。

### Non-Goals and Deferred Items

- 不做管理控制台/UI、完整多租户 RBAC、按用户粒度的策略覆盖、策略灰度发布与审批流。
- 不做语音媒体面、附件存储、实时投递（WS/SSE/outbox）与 AI 调度；这些由 B4/B7 及后续迭代承接。
- 本章不定义具体表 DDL、管理接口字段、错误码与测试任务；由 `add-im-capability-policy` 的 design/spec/tasks 承接。

### 已确认决定（2026-12-24）

1. **管理员授权原语**：采用方案 A，为身份 API Key 增加 `im_admin` scope（`scopes` 允许 `im`/`im_admin`，默认拒绝）；管理路由与服务要求服务端验证的 `im_admin` scope，管理 API Key 使用 `["im","im_admin"]`；仅 `OPERATOR` 类型或普通 `im` scope 不放行。具体迁移与管理契约在 B3 change 中冻结。
2. **规则全序优先级**：同时精确限定角色与会话类型（3）> 仅角色（2）> 仅会话类型（1）> 全局（0）；重复 `(role, conversation_type)` 模式写入拒绝；同精确度防御性 `DENY` 优先；无匹配取 feature 默认。
3. **更新接口幂等语义**：不要求 `Idempotency-Key`，以 `expected_version` 防丢更新；成功响应丢失后重试返回 409，由客户端 GET 重新协调；不新增持久化请求幂等表。
4. **首版 feature 清单与限制类型**：固定三个 feature：`im.message.send`（默认允许）、`im.conversation.create`（默认允许）、`im.voice.call`（默认拒绝、主体约束仅 `HUMAN`）；消息类型仅作上下文，不作为规则维度。
5. **语音场景归属**：B3 spec 只承诺判定端口/语义对 `im.voice.call` 拒绝且任何接入入口在信令副作用前返回 403；HTTP 信令端点与端到端场景由 B7 实现并验收。
