# Tasks

> 状态：4/4 完成；2026-12-24 经人工确认规则并归档。本 change 为纯流程/文档规则变更：只更新规范、CLAUDE.md 与变更台账，不修改任何实现代码。

## 1. 规则落地

- [x] 1.1 更新 [docs/standards/development-loop.md](../../../../docs/standards/development-loop.md) §1.1/§2/§3：新增核心手写、细节代写规则、change 标注要求、AI 对人写核心的边界与不降低完成标准
- [x] 1.2 更新 [CLAUDE.md](../../../../CLAUDE.md) 增加实现分工红线
- [x] 1.3 更新 [docs/changes/README.md](../../../../docs/changes/README.md) 登记本 change

## 2. 后续使用（占位）

- [x] 2.1 后续每个 change（如 `add-im-messaging`、`add-tool-core`）开工前补充人写核心 / AI 细节分工表并标注任务（长期规则：已纳入 `CLAUDE.md` 与 `docs/standards/development-loop.md`，由后续每个 change 持续执行；`add-im-messaging`、`migrate-go-module-layout`、`harden-go-runtime-encapsulation` 等已完成分工标注）

## 3. 集成验收与对抗性反查

### 测试矩阵

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 不适用 | 纯流程文档变更，无运行时代码；以 `make docs-check`、`make validate-spec`、`openspec validate add-core-handwriting-rule --strict` 验证文档链接与 OpenSpec 结构 |
| 反例 | 不适用 | 无运行时输入路径；人工核对规则明确禁止 AI 未经确认代写 `[人写]` 核心、禁止未标注即进入实现 |
| 并发 | 不适用 | 无并发代码或状态变更 |
| 异常故障 | 不适用 | 无运行时异常路径 |
| 生命周期 | 不适用 | 无进程或资源生命周期 |
| 数据量 | 不适用 | 无数据库或查询变更 |
| 安全 | 不适用 | 无代码与安全边界改动；规则不涉及密钥或 PII |

### 动手前三问

1. **并发 100 个会怎样？** 纯文档规则，无并发行为；规则要求人写核心同样接受 `-race` 与并发测试。
2. **数据 10 万条会怎样？** 无数据与查询变更；不适用。
3. **进程被 kill 会怎样？** 无进程行为变更；不适用。

### 跨层时序三问

1. **谁必须先于谁？** 每个 change 必须先完成分工表与 `[人写]`/`[AI写]` 标注并经人确认，再由人写核心、AI 写细节，最后统一测试与独立评审。
2. **一个成功、一个失败会怎样？** 人写核心未完成或被阻塞时，AI 可继续无依赖的细节与测试脚手架，但不得代写核心实现；核心未通过门禁不得归档。
3. **两者之间进程被 kill 会留下什么状态？** 无运行时状态；仅文档编辑，按文档校验与 git diff 确认即可。

### 证据表

| 需求/风险 | 证据（测试名或命令） | 最近结果 | 谁验的 |
|---|---|---|---|
| 文档链接与结构校验 | `make docs-check` | 2026-12-21 `docs-check: OK` | AI 运行 |
| 活跃 change 校验 | `make validate-spec` | 2026-12-21 全部活跃 change `is valid`（含本 change） | AI 运行 |
| 本 change 元数据与结构 | `openspec validate add-core-handwriting-rule --strict` | 2026-12-21 `Change 'add-core-handwriting-rule' is valid` | AI 运行 |
| 无代码改动 | `git status --short -- CLAUDE.md docs/standards/development-loop.md docs/changes/README.md openspec/changes/add-core-handwriting-rule` 与人工核对 | 2026-12-21 仅上述文档与 OpenSpec 文件改动，无 `.go`/`.py` 路径 | AI 核对 |

### 独立评审记录

- 人工确认（2026-12-24）：确认规则并归档；2.1 为持续执行规则，非一次性实现任务。
