# Design

> 骨架草案：本文件仅建立待设计章节占位的结构；具体决策随 IM 总设计对应章节确认后补全，不提前定案。

## Context

- 变更范围见 [proposal.md](proposal.md)；行为骨架见 [specs/im-message-actions/spec.md](specs/im-message-actions/spec.md)。
- 共享约束见 IM 总设计第 1 章：[../add-im-core/design.md](../add-im-core/design.md)，尤其 I4/I7/I8。
- 依赖 B2 消息主链、B5 成员与角色。

## Goals / Non-Goals

**Goals**

- 待设计章节确认：动作记录模型、已读游标与边界计算、个人设置设计。

**Non-Goals**

- 待设计章节确认：不原地改消息、不做硬删、不做语音/附件/群管理基础设施。

## Decisions

### D1 目录与分层映射（待设计章节确认）

待填写：文件 → handler/service/domain/repository/infra/platform 的映射。

### D2 数据所有权与迁移（待设计章节确认）

待填写：消息动作表、已读游标/边界字段、个人设置表与唯一约束/迁移。

### D3 错误翻译与日志脱敏（待设计章节确认）

待填写：动作冲突/权限/时限错误映射、审计与脱敏点。

### D4 环境行为与生产安全闸门（待设计章节确认）

待填写：撤回时限、转发上限等配置与生产闸门。

### D5 测试计划（待设计章节确认）

- 四类测试场景（正面/反面/对抗/补充）：待填写。
- 测试替身：待填写（真实 PostgreSQL 17 验证游标单调、边界与并发动作）。
- 不测项与原因：待填写。

## Risks

- 待设计章节确认：游标回退、并发已读/撤回、加入/清空边界错算、转发部分成功、权限越权。

## Open Questions

- 待设计章节确认（沿用总设计 Open Questions）。
