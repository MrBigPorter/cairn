# Proposal: add-im-messaging

## Why

B1 建立身份与运行时地基后，IM 首先需要可持久化、可排序、可幂等写入的会话与消息主链。JoyMini 旧设计存在发送/转发缺成员校验、幂等不完整、会话行混用 seq 分配器与快照、单聊缺少数据库唯一约束等问题，B2 必须在最小消息主链中直接修复并固化为服务端不变量。

## What Changes

- 会话创建/列表/详情基础：单聊、群聊、人工客服与通用业务会话类型，业务会话只保留通用外部引用。
- 消息类型与发送/历史分页：文本/图片/音频/视频/文件/位置/系统消息，按会话内单调 `seq` 分页。
- 消息写入权威：服务端成员校验、禁言/权限校验（依赖能力策略接口，B3 细化）、请求幂等（request hash，原子去重）与消息不可变性。
- 服务单聊建会话的数据库唯一约束与并发安全 get-or-create 基线。

## Capabilities

### New Capabilities

- `im-messaging`：会话基础与消息主链写入/读取契约。

### Modified Capabilities

（无。）

## Non-Goals

- 不实现群组管理、成员角色完整生命周期与入群审批（B5）。
- 不实现消息动作（撤回/转发/已读等，B6）、实时事件投递（B4）、附件上传与语音信令（B7）。
- 不实现 AI 对话、知识库、评测或业务数据表；业务会话不拥有订单/物流/工单等业务数据。

## Impact

- `go/`：IM Gateway 会话/消息相关 handler/service/domain/repository 与迁移。
- `contracts/`、`docs/`：按设计章节同步接口契约、数据库与测试文档。
- 遵循 [architecture.md](../../../../docs/architecture.md)、[contracts.md](../../../../docs/contracts.md)、[database.md](../../../../docs/database.md)。

## References

- IM 总设计第 1 章：[../add-im-core/design.md](../../add-im-core/design.md)
- 阶段前置：[../archive/2026-12-21-add-im-foundation/proposal.md](../../archive/2026-12-21-add-im-foundation/proposal.md)
