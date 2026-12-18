# Cairn（Python × Go）

一个从零手搓到可上线的 AI Agent 工程实践项目，定位为**电商 Agent 中台（Cairn）：核心先行，业务 Agent 薄接入**。主线只有一句话：

> **Python 管大脑，Go 管外壳。**

中台提供统一的 Gateway、Agent 运行时、工具服务、RAG、会话/审批/任务、可观测/评测与部署运维；商品发布审核闭环、经营分析、客服售后等参考应用只做薄接入，不是独立业务后端，也不把订单/物流/退款/工单/商品等业务数据放进中台核心库。核心先按 I5–I8 现有 OpenSpec 跑通通用平台；多 Agent 作用域（`agent_id`）、Agent Profile、RAG 知识集合隔离等扩展放到 I8 之后另开 change。详见 [docs/architecture.md](docs/architecture.md) 与 [docs/reference-apps.md](docs/reference-apps.md)。

| Python 负责 | Go 负责 |
|---|---|
| LLM 调用、流式解析、prompt、上下文裁剪/护栏 | HTTP / SSE 网关、鉴权、principal 透传 |
| 工具编排/并发、切分/embedding 编排、引用组装 | 工具服务、状态存储（SQLite）、ragservice（Postgres + pgvector）、任务 worker |
| 评测用例与运行器 | 超时/取消传播、幂等、限流、审计、部署与生产闸门 |

前 3 轮纯 Python，把 Agent 心智建起来；第 4 轮起 Go 接管服务外壳，I5 起按企业级核心链路交付（分层架构、统一错误、环境/安全闸门、测试报告、数据演练）。**完整能力地图、约束与扩展边界见 [docs/architecture.md](docs/architecture.md)。**

> **当前状态**：仓库只保留全局文档、契约 fixtures、OpenSpec 规格与项目脚手架；I1–I4 的旧实现、旧测试与历史文档已删除，代码按规格从零手写。旧实现仅保存在 git 历史与 tag `i4-gateway` 中供查阅，不再作为工作区基线。

## 快速开始

环境：Go 1.27+、Python 3.12（uv 会自动装）、uv、Docker、make。

```bash
make sync                                    # 安装 Python 依赖
openspec validate add-tool-core --strict     # 校验当前阶段规格
make verify                                  # 提交前自检：测试矩阵 + 包级测试门禁（脚本随 I5 落地）
```

代码实现入口：

1. 阅读 [docs/architecture.md](docs/architecture.md)（全局约束、分层与工程规范）和 [docs/contracts.md](docs/contracts.md)（接口与错误契约）。
2. 从 [openspec/changes/add-tool-core/](openspec/changes/add-tool-core/) 开始，按 `design.md` 的目录/分层映射与 `tasks.md` 逐项实现。
3. 后续阶段依次为 `add-core-loop-closure`（I6）、`add-minimal-rag`（I7）、`add-long-task-deploy`（I8）。
4. 每个阶段按 OpenSpec 规格写代码、测试、测试报告与同步文档；命令以各阶段 `tasks.md` 和落地后的 `docs/development.md` 为准。

服务/文件命名以 [docs/standards/naming-conventions.md](docs/standards/naming-conventions.md) 为唯一标准（规范服务名：`agent`、`gateway`、`toolservice`、`ragservice`、`mock`、`postgres`）。代码注释、标注与 commit message 全部使用英文，见 [docs/standards/language-conventions.md](docs/standards/language-conventions.md)。

## 核心文档与工作流

| 文档 | 作用 |
|---|---|
| [docs/architecture.md](docs/architecture.md) | **架构总纲**：核心能力表、中台定位与边界、硬约束、服务边界/拓扑、分层/错误治理、环境矩阵、文档与测试报告标准、数据演练、扩展清单 |
| [docs/reference-apps.md](docs/reference-apps.md) | **参考应用与接入指南**：商品发布审核闭环、经营分析、客服售后薄接入方式；仅用合成数据，验证中台能力，不改变 I5–I8 核心规格 |
| [docs/contracts.md](docs/contracts.md) | 接口/请求头/错误码/跨服务交互事实来源（配 `contracts/*.json` fixtures） |
| [docs/roadmap.md](docs/roadmap.md) | 8 个迭代路线，每轮核心能力、验收、面试可讲点、扩展边界 |
| [docs/current-task.md](docs/current-task.md) | **当前任务**：现在做到哪、下一步做什么、最近完成（详细清单在 OpenSpec `tasks.md`） |
| [docs/standards/naming-conventions.md](docs/standards/naming-conventions.md) | **命名规范**：服务/目录/文件/层后缀/迁移/环境变量/契约/文档的强制标准 |
| [docs/standards/language-conventions.md](docs/standards/language-conventions.md) | **语言规范**：代码注释、标注与 commit message 全部英文；文档与规格保持 zh-CN |
| [docs/standards/test-matrix.md](docs/standards/test-matrix.md) | **测试矩阵规范**：每个 change 的 tasks.md 内联七维测试矩阵、动手前三问、跨层时序三问、门禁 |
| [docs/standards/testing-standards.md](docs/standards/testing-standards.md) | **测试规范**：测试分层、表驱动、helper、故障注入、并发/race/goleak、覆盖率与报告核对 |
| [docs/standards/development-loop.md](docs/standards/development-loop.md) | **AI 编码闭环**：六环节、四条不可委托规则、风险分档、独立评审协议、证据表、逃逸 bug 回灌 |
| [docs/standards/go-engineering.md](docs/standards/go-engineering.md) | **Go 工程规范**：启动/生命周期、中间件、统一响应、配置校验、SQL 收口、日志、lint |
| [docs/standards/python-engineering.md](docs/standards/python-engineering.md) | **Python 工程规范**：分层与依赖、异步/取消/并发、错误映射、配置校验、类型与 ruff |
| [docs/standards/adversarial-checklist.md](docs/standards/adversarial-checklist.md) | **对抗性反查清单**：并发、数据量、生命周期、权限、坏输入、故障、敏感信息、跨层时序 |
| [CLAUDE.md](CLAUDE.md) | **项目操作规则**：语言、规格先行、完成定义、测试规则、Python/Go 约定、门禁与提交（Claude Code 每次会话必须遵守） |
| `docs/README.md` 等 | 目标文档体系：architecture/development/environment/database/operations/security/testing、ADR、runbooks、test-reports（I5 起随 change 落地） |
| [openspec/config.yaml](openspec/config.yaml) | OpenSpec 项目约束（上下文与 writing rules） |

**OpenSpec 工作流**（I5 起）：

- 每个核心阶段一个 change：`openspec/changes/<change-id>/`（`proposal.md`、`specs/<capability>/spec.md`、`design.md`、`tasks.md`）。
- 当前已规划：`add-tool-core`（I5）、`add-core-loop-closure`（I6）、`add-minimal-rag`（I7）、`add-long-task-deploy`（I8）。
- 校验：`openspec validate <change-id> --strict`；列表：`openspec list`；查看：`openspec show <change-id>`。
- 实施完成并评审后：`openspec archive <change-id>` 合并进 `openspec/specs/`；后续细节扩展另建 change（使用 delta spec），不裁剪既有核心。
- 常规校验命令：`openspec list` / `openspec validate --strict`（本机 `openspec` 位于 `~/.volta/bin`）。

## 目录

```
docs/architecture.md     # 架构总纲（核心能力/中台边界/服务拓扑/工程规范/测试/文档/演练/扩展）
docs/reference-apps.md   # 参考应用与薄接入指南（商品审核/经营分析/客服售后）
docs/contracts.md        # 跨服务与对外契约
docs/roadmap.md          # 8 个迭代路线
docs/current-task.md     # 当前阶段/下一步/最近完成（任务快照）
docs/standards/          # 命名规范等企业级标准
contracts/               # 机器可读契约 fixtures（error-codes.json、sse-events.json）
openspec/                # 规格驱动：config、changes、archive 后的 specs
python/src/cairn/        # 目标分层：api/ services/ domain/ infrastructure/（实施时从零创建）
python/tests/            # 目标分层：unit/ integration/ contract/ e2e/ fakes/（实施时创建）
mock/                    # OpenAI 兼容 mock 替身（I5 起实现，仅 dev/test）
go/cmd/                  # 目标组合根：gateway、toolservice、ragservice（实施时创建）
go/internal/             # 目标分层：platform/ gateway/ toolservice/ ragservice/（实施时创建）
go/migrations/           # 按数据拥有服务划分：gateway/、toolservice/、ragservice/（单写者）
deploy/docker/           # {agent,gateway,toolservice,ragservice}.Dockerfile、compose（I5 起）
scripts/ops/             # 运维、备份恢复与演练脚本（I8）
```

## 迭代地图

每个迭代都以“能跑起来的完整东西”收尾；I5 起来自 `openspec/changes/` 的规格。

| 迭代 | OpenSpec change | 交付物 | 状态 |
|---|---|---|---|
| I1 | — | 单轮对话 CLI | ⏳ 待手写（旧实现见 tag `i4-gateway`） |
| I2 | — | 多轮 + 流式 REPL | ⏳ 待手写（旧实现见 tag `i4-gateway`） |
| I3 | — | 手写工具循环（3 个工具） | ⏳ 待手写（旧实现见 tag `i4-gateway`） |
| I4 | — | Agent 服务 + Go SSE 网关 | ⏳ 待手写（旧实现见 tag `i4-gateway`） |
| I5 | `add-tool-core` | 工具并发 + Go 工具服务 + 企业分层/错误/环境基线 + 文档/测试报告基线 | ⬜ |
| I6 | `add-core-loop-closure` | 会话状态/消息生命周期 + 护栏预算 + 审批 + 流式可靠性 + 观测/评测 | ⬜ |
| I7 | `add-minimal-rag` | 最小 RAG（Postgres + pgvector 唯一写者）+ 引用/拒答/文档注入防护 | ⬜ |
| I8 | `add-long-task-deploy` | 长任务恢复 + 全栈 compose + 发布/闸门/备份恢复演练 | ⬜ |

## 每阶段固定流程

1. 回顾上一阶段验收
2. 用一句话写下本阶段目标
3. 在 `tasks.md` 的「集成验收与对抗性反查」下补齐七维测试矩阵，回答动手前三问与跨层时序三问
4. 编码（按 OpenSpec change 的 `design.md` 分层与 `tasks.md` 执行；测试与实现同步写）
5. 跑验收命令（`make verify`、`make check`、对应演练；I5 起产出测试报告）
6. 独立评审（fresh context）并记录证据表；逃逸 bug 回灌为永久检查
7. 一次 commit + tag（`i5-tool-core`、`i6-core-loop`、`i7-rag`、`i8-deploy`）
