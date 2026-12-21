# 变更台账

本文件只做活跃与已归档 OpenSpec change 的导航与关联，不复述规则或规格正文。系统当前行为以 `openspec/specs/` 及 [docs/README.md](../README.md) 权威来源表列出的权威文档为准；归档 change 的 design/tasks 仅作当时设计记录。

## 变更索引

| 变更 | 阶段/范围 | 状态 | 当前/归档路径 | 合并后的主 spec | 测试报告 | 关键决策/备注 |
|---|---|---|---|---|---|---|
| `add-core-handwriting-rule` | 核心手写与细节代写实现分工规范（纯文档） | 活跃（规则已落地，待人工确认） | [proposal](../../openspec/changes/add-core-handwriting-rule/proposal.md)、[design](../../openspec/changes/add-core-handwriting-rule/design.md)、[tasks](../../openspec/changes/add-core-handwriting-rule/tasks.md) | 不适用（流程规范，`skip_specs: true`） | 不适用 | 每个 change 标明 `[人写]` 核心 / `[AI写]` 细节；AI 未经确认不得代写核心链路 |
| `add-platform-architecture` | 中台架构与 Go 目录分层冻结（纯文档） | 活跃（文档已落地，待人工确认） | [proposal](../../openspec/changes/add-platform-architecture/proposal.md)、[design](../../openspec/changes/add-platform-architecture/design.md)、[tasks](../../openspec/changes/add-platform-architecture/tasks.md) | 不适用（架构/目录规范，`skip_specs: true`） | 不适用 | 冻结 `platform + modules + apps` 三层结构与未来概念落位；不改 `.go` 代码；代码迁移由后续独立 change 承接 |
| `add-tool-core` | I5 工具核心与运行时基线 | 活跃（待实现） | [proposal](../../openspec/changes/add-tool-core/proposal.md)、[design](../../openspec/changes/add-tool-core/design.md)、[tasks](../../openspec/changes/add-tool-core/tasks.md) | 未归档 | 未归档 | 当前 `docs/current-task.md` 指向的 change；同时承载 `make check` 等门禁脚本（task 6.3） |
| `add-core-loop-closure` | I6 会话状态与核心闭环 | 活跃（待实现） | [proposal](../../openspec/changes/add-core-loop-closure/proposal.md)、[design](../../openspec/changes/add-core-loop-closure/design.md)、[tasks](../../openspec/changes/add-core-loop-closure/tasks.md) | 未归档 | 未归档 | 会话状态、审批、流式可靠性与评测基线 |
| `add-minimal-rag` | I7 最小 RAG | 活跃（待实现） | [proposal](../../openspec/changes/add-minimal-rag/proposal.md)、[design](../../openspec/changes/add-minimal-rag/design.md)、[tasks](../../openspec/changes/add-minimal-rag/tasks.md) | 未归档 | 未归档 | 向量检索最小版本 |
| `add-multiformat-rag` | I7.5 多格式与混合检索 | 活跃（待实现） | [proposal](../../openspec/changes/add-multiformat-rag/proposal.md)、[design](../../openspec/changes/add-multiformat-rag/design.md)、[tasks](../../openspec/changes/add-multiformat-rag/tasks.md) | 未归档 | 未归档 | 多格式解析、R2、混合检索与模型代际 |
| `add-long-task-deploy` | I8 长任务与部署运维 | 活跃（待实现） | [proposal](../../openspec/changes/add-long-task-deploy/proposal.md)、[design](../../openspec/changes/add-long-task-deploy/design.md)、[tasks](../../openspec/changes/add-long-task-deploy/tasks.md) | 未归档 | 未归档 | 长任务持久化、部署与演练 |
| `add-im-core` | IM 中台首版总设计（B1–B7 共享范围/审计/不变量） | 活跃（总设计，不承载实现；第 1 章已完成） | [proposal](../../openspec/changes/add-im-core/proposal.md)、[design](../../openspec/changes/add-im-core/design.md)、[tasks](../../openspec/changes/add-im-core/tasks.md) | 不适用（总设计） | 不适用 | 纯 Go 首版；设计按章节逐步补齐；实现按 B1–B7 独立 change 管理 |
| `add-im-foundation` | IM B1 平台地基与身份 | 已归档（2026-12-21） | [proposal](../../openspec/changes/archive/2026-12-21-add-im-foundation/proposal.md)、[spec](../../openspec/changes/archive/2026-12-21-add-im-foundation/specs/im-foundation/spec.md)、[design](../../openspec/changes/archive/2026-12-21-add-im-foundation/design.md)、[tasks](../../openspec/changes/archive/2026-12-21-add-im-foundation/tasks.md) | [openspec/specs/im-foundation/spec.md](../../openspec/specs/im-foundation/spec.md) | [2026-12-21](../test-reports/2026-12-21-add-im-foundation.md) | capability `im-foundation`；纯 Go 契约与测试基线；HTTP 层已由 ADR 2026-12-21 修订采用 Gin；fresh 独立评审 0 阻塞 / 12 建议（11 修复 + 1 按设计保留） |
| `add-go-architecture-gates` | Go 过渡期目录规则、IM domain 重排与架构门禁 | 已归档（2026-12-22） | [proposal](../../openspec/changes/archive/2026-12-22-add-go-architecture-gates/proposal.md)、[design](../../openspec/changes/archive/2026-12-22-add-go-architecture-gates/design.md)、[tasks](../../openspec/changes/archive/2026-12-22-add-go-architecture-gates/tasks.md) | 不适用（目录规则/门禁，`skip_specs: true`） | 不适用（门禁/规则变更，证据见 tasks 证据表） | 过渡期现有 gateway 模块留旧目录白名单、迁移时一次搬；`go/test/architecture` 检查命名/配对/import/路径；fresh 独立评审 1 阻塞 / 2 重要 / 5 建议均已修复复验 |
| `add-im-messaging` | IM B2 会话与消息主链 | 骨架草案（待对应设计章节确认） | [proposal](../../openspec/changes/add-im-messaging/proposal.md)、[spec](../../openspec/changes/add-im-messaging/specs/im-messaging/spec.md)、[design](../../openspec/changes/add-im-messaging/design.md)、[tasks](../../openspec/changes/add-im-messaging/tasks.md) | 未归档 | 未归档 | capability `im-messaging`；seq 原子分配与请求幂等 |
| `add-im-capability-policy` | IM B3 能力策略与配置 | 骨架草案（待对应设计章节确认） | [proposal](../../openspec/changes/add-im-capability-policy/proposal.md)、[spec](../../openspec/changes/add-im-capability-policy/specs/im-capability-policy/spec.md)、[design](../../openspec/changes/add-im-capability-policy/design.md)、[tasks](../../openspec/changes/add-im-capability-policy/tasks.md) | 未归档 | 未归档 | capability `im-capability-policy`；版本化与审计 |
| `add-im-realtime` | IM B4 实时事件 | 骨架草案（待对应设计章节确认） | [proposal](../../openspec/changes/add-im-realtime/proposal.md)、[spec](../../openspec/changes/add-im-realtime/specs/im-realtime/spec.md)、[design](../../openspec/changes/add-im-realtime/design.md)、[tasks](../../openspec/changes/add-im-realtime/tasks.md) | 未归档 | 未归档 | capability `im-realtime`；durable outbox 与按 seq 重放 |
| `add-im-groups` | IM B5 群组与成员 | 骨架草案（待对应设计章节确认） | [proposal](../../openspec/changes/add-im-groups/proposal.md)、[spec](../../openspec/changes/add-im-groups/specs/im-groups/spec.md)、[design](../../openspec/changes/add-im-groups/design.md)、[tasks](../../openspec/changes/add-im-groups/tasks.md) | 未归档 | 未归档 | capability `im-groups`；角色与成员生命周期 |
| `add-im-message-actions` | IM B6 消息动作与已读 | 骨架草案（待对应设计章节确认） | [proposal](../../openspec/changes/add-im-message-actions/proposal.md)、[spec](../../openspec/changes/add-im-message-actions/specs/im-message-actions/spec.md)、[design](../../openspec/changes/add-im-message-actions/design.md)、[tasks](../../openspec/changes/add-im-message-actions/tasks.md) | 未归档 | 未归档 | capability `im-message-actions`；游标与加入/清空边界 |
| `add-im-attachments-voice` | IM B7 附件与语音信令 | 骨架草案（待对应设计章节确认） | [proposal](../../openspec/changes/add-im-attachments-voice/proposal.md)、[spec 附件](../../openspec/changes/add-im-attachments-voice/specs/im-attachments/spec.md)、[spec 语音](../../openspec/changes/add-im-attachments-voice/specs/im-voice-signaling/spec.md)、[design](../../openspec/changes/add-im-attachments-voice/design.md)、[tasks](../../openspec/changes/add-im-attachments-voice/tasks.md) | 未归档 | 未归档 | capabilities `im-attachments`、`im-voice-signaling` |

## 历史说明

I1–I4 的旧实现与历史文档未建立 OpenSpec 能力规格，已从工作区删除，仅保存在 git tag `i4-gateway`；不属于 OpenSpec archive。查阅方式：`git show i4-gateway:<path>`。

## 维护规则

- 新增 change 时在本表加一行，路径必须指向真实存在的文件或目录。
- 归档时更新状态、归档路径（`openspec/changes/archive/YYYY-MM-DD-<change-id>/`）、合并后的主 spec、测试报告与关键决策/备注。
- 归档 change 的 design 仅作当时设计记录；后续行为以 `openspec/specs/` 主 spec 与当前权威文档为准。
- 本表是导航，不复制 proposal/spec/design/tasks 内容，也不替代 [docs/README.md](../README.md) 的权威来源表。
