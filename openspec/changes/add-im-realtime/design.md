# Design

> 骨架草案：本文件仅建立待设计章节占位的结构；具体决策随 IM 总设计对应章节确认后补全，不提前定案。

## Context

- 变更范围见 [proposal.md](proposal.md)；行为骨架见 [specs/im-realtime/spec.md](specs/im-realtime/spec.md)。
- 共享约束见 IM 总设计第 1 章：[../add-im-core/design.md](../add-im-core/design.md)。
- 依赖 B1 身份、B2 消息主链；不引入 Redis/MQ。

## Goals / Non-Goals

**Goals**

- 待设计章节确认：outbox 事务写入、领取/租约、投递与重连重放设计。

**Non-Goals**

- 待设计章节确认：不做媒体面、附件、消息动作语义本身；不引入新中间件。

## Decisions

### D1 目录与分层映射（待设计章节确认）

待填写：文件 → handler/service/domain/repository/infra/platform 的映射。

### D2 数据所有权与迁移（待设计章节确认）

待填写：outbox 表、事件 seq、索引、清理与迁移/回滚。

### D3 错误翻译与日志脱敏（待设计章节确认）

待填写：连接鉴权/订阅错误、SSE 终态错误、日志字段与脱敏。

### D4 环境行为与生产安全闸门（待设计章节确认）

待填写：连接数/超时/心跳配置、生产闸门。

### D5 测试计划（待设计章节确认）

- 四类测试场景（正面/反面/对抗/补充）：待填写。
- 测试替身：待填写（真实 PostgreSQL 17 验证 outbox 并发领取与崩溃恢复）。
- 不测项与原因：待填写。

## Risks

- 待设计章节确认：事务外发送丢事件、重复投递、乱序、越权订阅、连接泄漏、多实例竞争。

## Open Questions

- 待设计章节确认（沿用总设计 Open Questions）。
