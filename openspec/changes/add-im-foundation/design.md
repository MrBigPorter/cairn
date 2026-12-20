# Design

> 骨架草案：本文件仅建立待设计章节占位的结构；具体决策随 IM 总设计对应章节确认后补全，不提前定案。

## Context

- 变更范围与导航见 [proposal.md](proposal.md)；行为骨架见 [specs/im-foundation/spec.md](specs/im-foundation/spec.md)。
- 共享约束见 IM 总设计第 1 章：[../add-im-core/design.md](../add-im-core/design.md)。
- IM 首版为纯 Go；Go 是唯一外部入口与数据写者；不修改、不启动 Python 服务。

## Goals / Non-Goals

**Goals**

- 待设计章节确认：身份模型、鉴权边界、运行时与迁移基线的可测试设计。

**Non-Goals**

- 待设计章节确认：本阶段不做 B2–B7 的业务能力；不做 Python 集成、前端与运营后台。

## Decisions

### D1 目录与分层映射（待设计章节确认）

待填写：文件 → handler/service/domain/repository/infra/platform 的映射。

### D2 数据所有权与迁移（待设计章节确认）

待填写：IM 数据库、表/索引、迁移版本与启动校验、回滚策略。

### D3 错误翻译与日志脱敏（待设计章节确认）

待填写：外部错误到统一错误码的翻译点、审计、日志字段与脱敏点。

### D4 环境行为与生产安全闸门（待设计章节确认）

待填写：环境变量、默认值、生产 fail-fast 与闸门检查。

### D5 测试计划（待设计章节确认）

- 四类测试场景（正面/反面/对抗/补充）：待填写。
- 测试替身：待填写。
- 不测项与原因：待填写。

## Risks

- 待设计章节确认：并发/数据量/生命周期/安全/跨层时序风险表。

## Open Questions

- 待设计章节确认（沿用总设计 Open Questions，当前不新增结论）。
