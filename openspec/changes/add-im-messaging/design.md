# Design

> 骨架草案：本文件仅建立待设计章节占位的结构；具体决策随 IM 总设计对应章节确认后补全，不提前定案。

## Context

- 变更范围见 [proposal.md](proposal.md)；行为骨架见 [specs/im-messaging/spec.md](specs/im-messaging/spec.md)。
- 共享约束见 IM 总设计第 1 章：[../add-im-core/design.md](../add-im-core/design.md)，尤其 I1–I12。
- 前置阶段：[../archive/2026-12-21-add-im-foundation/design.md](../archive/2026-12-21-add-im-foundation/design.md) 的身份、运行时与迁移基线。

## Goals / Non-Goals

**Goals**

- 待设计章节确认：会话与消息主链的事务边界、seq 分配、幂等与分页设计。

**Non-Goals**

- 待设计章节确认：本阶段不做群管理、消息动作、实时投递、附件与语音；不实现 Python 与前端。

## Decisions

### D1 目录与分层映射（待设计章节确认）

待填写：文件 → handler/service/domain/repository/infra/platform 的映射。

### D2 数据所有权与迁移（待设计章节确认）

待填写：会话/成员/消息/seq 分配器/幂等表结构与约束、单聊唯一约束、迁移与回滚。

### D3 错误翻译与日志脱敏（待设计章节确认）

待填写：冲突/权限/幂等错误映射、审计点与脱敏字段。

### D4 环境行为与生产安全闸门（待设计章节确认）

待填写：本阶段新增配置键、默认值、生产限制。

### D5 测试计划（待设计章节确认）

- 四类测试场景（正面/反面/对抗/补充）：待填写。
- 测试替身：待填写（真实 PostgreSQL 17 验证唯一约束、seq 原子性与并发幂等）。
- 不测项与原因：待填写。

## Risks

- 待设计章节确认：并发发送 seq 冲突、幂等竞态、单聊并发建会话、分页一致性、权限绕过等风险表。

## Open Questions

- 待设计章节确认（沿用总设计 Open Questions）。
