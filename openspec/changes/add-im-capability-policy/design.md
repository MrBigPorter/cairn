# Design

> 骨架草案：本文件仅建立待设计章节占位的结构；具体决策随 IM 总设计对应章节确认后补全，不提前定案。

## Context

- 变更范围见 [proposal.md](proposal.md)；行为骨架见 [specs/im-capability-policy/spec.md](specs/im-capability-policy/spec.md)。
- 共享约束见 IM 总设计第 1 章：[../add-im-core/design.md](../add-im-core/design.md)。
- 依赖 B1 身份与运行时基线、B2 消息入口。

## Goals / Non-Goals

**Goals**

- 待设计章节确认：策略模型、判定接入点、版本审计与并发更新设计。

**Non-Goals**

- 待设计章节确认：不做管理后台/UI、不做语音媒体面与附件存储、不做 AI 调度。

## Decisions

### D1 目录与分层映射（待设计章节确认）

待填写：文件 → handler/service/domain/repository/infra/platform 的映射。

### D2 数据所有权与迁移（待设计章节确认）

待填写：策略表、版本表、审计表、唯一约束与迁移/回滚。

### D3 错误翻译与日志脱敏（待设计章节确认）

待填写：策略拒绝错误映射、审计字段与日志脱敏。

### D4 环境行为与生产安全闸门（待设计章节确认）

待填写：默认策略、生产闸门与配置校验。

### D5 测试计划（待设计章节确认）

- 四类测试场景（正面/反面/对抗/补充）：待填写。
- 测试替身：待填写。
- 不测项与原因：待填写。

## Risks

- 待设计章节确认：策略缓存一致性、并发更新丢版本、默认放行风险、审计缺失。

## Open Questions

- 待设计章节确认（沿用总设计 Open Questions）。
