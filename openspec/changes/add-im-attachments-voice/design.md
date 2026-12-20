# Design

> 骨架草案：本文件仅建立待设计章节占位的结构；具体决策随 IM 总设计对应章节确认后补全，不提前定案。

## Context

- 变更范围见 [proposal.md](proposal.md)；行为骨架见 [specs/im-attachments/spec.md](specs/im-attachments/spec.md) 与 [specs/im-voice-signaling/spec.md](specs/im-voice-signaling/spec.md)。
- 共享约束见 IM 总设计第 1 章：[../add-im-core/design.md](../add-im-core/design.md)。
- 依赖 B1 身份、B2 消息、B3 能力策略、B4 realtime outbox。

## Goals / Non-Goals

**Goals**

- 待设计章节确认：上传 token 范围/时效、附件状态机、存储适配器端口、语音信令状态机与事件一致性设计。

**Non-Goals**

- 待设计章节确认：不做媒体存储/转码/CDN、不做 RTC 媒体面、不做 AI 语音。

## Decisions

### D1 目录与分层映射（待设计章节确认）

待填写：文件 → handler/service/domain/repository/infra/platform 的映射。

### D2 数据所有权与迁移（待设计章节确认）

待填写：附件元数据表、上传 token 记录、通话与信令表、约束/索引/迁移。

### D3 错误翻译与日志脱敏（待设计章节确认）

待填写：token/附件/信令错误映射、存储适配器错误翻译、日志脱敏（不记录 token 明文/密钥）。

### D4 环境行为与生产安全闸门（待设计章节确认）

待填写：存储适配器选择、token 时效、ICE 配置与生产闸门。

### D5 测试计划（待设计章节确认）

- 四类测试场景（正面/反面/对抗/补充）：待填写。
- 测试替身：待填写（内存存储 fake、时钟注入、真实 PostgreSQL 17 验证状态机约束）。
- 不测项与原因：待填写。

## Risks

- 待设计章节确认：越权引用/上传、token 重放、状态机乱序、信令与事件不一致、密钥泄露。

## Open Questions

- 待设计章节确认（沿用总设计 Open Questions）。
