# 变更台账

本文件只做活跃与已归档 OpenSpec change 的导航与关联，不复述规则或规格正文。系统当前行为以 `openspec/specs/` 及 [docs/README.md](../README.md) 权威来源表列出的权威文档为准；归档 change 的 design/tasks 仅作当时设计记录。

## 变更索引

| 变更 | 阶段/范围 | 状态 | 当前/归档路径 | 合并后的主 spec | 测试报告 | 关键决策/备注 |
|---|---|---|---|---|---|---|
| `add-tool-core` | I5 工具核心与运行时基线 | 活跃（待实现） | [proposal](../../openspec/changes/add-tool-core/proposal.md)、[design](../../openspec/changes/add-tool-core/design.md)、[tasks](../../openspec/changes/add-tool-core/tasks.md) | 未归档 | 未归档 | 当前 `docs/current-task.md` 指向的 change；同时承载 `make check` 等门禁脚本（task 6.3） |
| `add-core-loop-closure` | I6 会话状态与核心闭环 | 活跃（待实现） | [proposal](../../openspec/changes/add-core-loop-closure/proposal.md)、[design](../../openspec/changes/add-core-loop-closure/design.md)、[tasks](../../openspec/changes/add-core-loop-closure/tasks.md) | 未归档 | 未归档 | 会话状态、审批、流式可靠性与评测基线 |
| `add-minimal-rag` | I7 最小 RAG | 活跃（待实现） | [proposal](../../openspec/changes/add-minimal-rag/proposal.md)、[design](../../openspec/changes/add-minimal-rag/design.md)、[tasks](../../openspec/changes/add-minimal-rag/tasks.md) | 未归档 | 未归档 | 向量检索最小版本 |
| `add-multiformat-rag` | I7.5 多格式与混合检索 | 活跃（待实现） | [proposal](../../openspec/changes/add-multiformat-rag/proposal.md)、[design](../../openspec/changes/add-multiformat-rag/design.md)、[tasks](../../openspec/changes/add-multiformat-rag/tasks.md) | 未归档 | 未归档 | 多格式解析、R2、混合检索与模型代际 |
| `add-long-task-deploy` | I8 长任务与部署运维 | 活跃（待实现） | [proposal](../../openspec/changes/add-long-task-deploy/proposal.md)、[design](../../openspec/changes/add-long-task-deploy/design.md)、[tasks](../../openspec/changes/add-long-task-deploy/tasks.md) | 未归档 | 未归档 | 长任务持久化、部署与演练 |
| `add-im-core` | IM 中台首版（B1–B7） | 活跃（设计中，第 1 章已完成） | [design](../../openspec/changes/add-im-core/design.md) | 未归档 | 未归档 | 纯 Go 首版；设计按章节逐步补齐，尚未生成 proposal/specs/tasks |

## 历史说明

I1–I4 的旧实现与历史文档未建立 OpenSpec 能力规格，已从工作区删除，仅保存在 git tag `i4-gateway`；不属于 OpenSpec archive。查阅方式：`git show i4-gateway:<path>`。

## 维护规则

- 新增 change 时在本表加一行，路径必须指向真实存在的文件或目录。
- 归档时更新状态、归档路径（`openspec/changes/archive/YYYY-MM-DD-<change-id>/`）、合并后的主 spec、测试报告与关键决策/备注。
- 归档 change 的 design 仅作当时设计记录；后续行为以 `openspec/specs/` 主 spec 与当前权威文档为准。
- 本表是导航，不复制 proposal/spec/design/tasks 内容，也不替代 [docs/README.md](../README.md) 的权威来源表。
