# Cairn（Python × Go）

一个从零手搓到可上线的 AI Agent 工程实践项目，定位为**电商 Agent 中台（Cairn）：核心先行，业务 Agent 薄接入**。主线只有一句话：

> **Python 管大脑，Go 管外壳。**

中台提供统一的 Gateway、Agent 运行时、工具服务、RAG、会话/审批/任务、可观测/评测与部署运维；商品发布审核闭环、经营分析、客服售后等参考应用只做薄接入，不是独立业务后端，也不把订单/物流/退款/工单/商品等业务数据放进中台核心库。核心先按 I5–I8 现有 OpenSpec 跑通通用平台；多 Agent 作用域（`agent_id`）、Agent Profile、RAG 知识集合隔离等扩展放到 I8 之后另开 change。详见 [docs/architecture.md](docs/architecture.md) 与 [docs/reference-apps.md](docs/reference-apps.md)。

| Python 负责 | Go 负责 |
|---|---|
| LLM 调用、流式解析、prompt、上下文裁剪/护栏 | HTTP / SSE 网关、鉴权、principal 透传 |
| 工具编排/并发、切分/embedding/解析编排、引用组装 | 工具服务、状态存储（PostgreSQL 17）、ragservice（PostgreSQL 17 + pgvector + `pg_textsearch` + R2）、任务 worker |
| 评测用例与运行器 | 超时/取消传播、幂等、限流、审计、部署与生产闸门 |

前 3 轮纯 Python，把 Agent 心智建起来；第 4 轮起 Go 接管服务外壳，I5 起按企业级核心链路交付（分层架构、统一错误、环境/安全闸门、测试报告、数据演练）。**完整能力地图、约束与扩展边界见 [docs/architecture.md](docs/architecture.md)。**

> **当前状态**：仓库只保留全局文档、契约 fixtures、OpenSpec 规格与项目脚手架；I1–I4 的旧实现、旧测试与历史文档已删除，代码按规格从零手写。旧实现仅保存在 git 历史与 tag `i4-gateway` 中供查阅，不再作为工作区基线。

## 快速开始

环境：Go 1.27+、Python 3.12（uv 会自动装）、uv、Docker、make。

```bash
make sync                 # 安装 Python 依赖
make docs-check           # 文档链接/标准文件/契约 JSON 基线检查
make validate-spec        # 校验全部 OpenSpec change（--strict）
make help                 # 查看当前可用目标
# 提交前自检 make verify / make check 随 I5 task 6.3 落地（见各 change tasks.md）
```

代码实现入口：

1. 阅读 [docs/architecture.md](docs/architecture.md)（全局约束、分层与工程规范）和 [docs/contracts.md](docs/contracts.md)（接口与错误契约）。
2. 从 [openspec/changes/add-tool-core/](openspec/changes/add-tool-core/) 开始，按 `design.md` 的目录/分层映射与 `tasks.md` 逐项实现。
3. 后续阶段依次为 `add-core-loop-closure`（I6）、`add-minimal-rag`（I7）、`add-multiformat-rag`（I7.5）、`add-long-task-deploy`（I8）。
4. 每个阶段按 OpenSpec 规格写代码、测试、测试报告与同步文档；命令以各阶段 `tasks.md` 和落地后的 `docs/development.md` 为准。

服务/文件命名以 [docs/standards/naming-conventions.md](docs/standards/naming-conventions.md) 为唯一标准（规范服务名：`agent`、`gateway`、`toolservice`、`ragservice`、`mock`、`postgres`）。代码注释、标注与 commit message 全部使用英文，见 [docs/standards/language-conventions.md](docs/standards/language-conventions.md)。

## 核心文档与工作流

| 文档 | 作用 |
|---|---|
| [docs/README.md](docs/README.md) | **文档门户**：权威来源表、文档职责、更新规则（规则只写一次，其他文档只链接） |
| [docs/architecture.md](docs/architecture.md) | **架构总纲**：核心能力表、中台边界、硬约束、服务边界/数据所有权、目标目录结构、阶段路线、数据演练矩阵 |
| [docs/reference-apps.md](docs/reference-apps.md) | **参考应用与接入指南**：商品发布审核闭环、经营分析、客服售后薄接入方式；仅用合成数据 |
| [docs/contracts.md](docs/contracts.md) | **接口/请求头/错误码/跨服务交互唯一事实来源**（配 `contracts/*.json` fixtures） |
| [docs/adr/0000-tech-stack.md](docs/adr/0000-tech-stack.md) | **技术栈基线**：选型、版本锁定、许可注意与后置清单 |
| [docs/database.md](docs/database.md) | **数据库设计基线**：数据所有权、表/迁移/版本、索引矩阵、任务租约、可观测性、备份恢复与回退 |
| [docs/roadmap.md](docs/roadmap.md) | 迭代路线（I1–I4、I5–I8 与 I7.5），每轮核心能力、验收、可讲点、扩展边界 |
| [docs/current-task.md](docs/current-task.md) | **当前任务快照**：现在做到哪、下一步做什么、最近完成 |
| [docs/standards/naming-conventions.md](docs/standards/naming-conventions.md) | **命名规范**：服务/目录/文件/层后缀/模块/迁移/环境变量/契约/文档 |
| [docs/standards/language-conventions.md](docs/standards/language-conventions.md) | **语言规范**：代码注释、标注与 commit message 使用英文；文档与规格使用 zh-CN |
| [docs/standards/testing-standards.md](docs/standards/testing-standards.md) | **测试规范**：测试分层/写法、对抗性反查清单、七维测试矩阵与三问、测试数据、覆盖率与门禁 |
| [docs/standards/development-loop.md](docs/standards/development-loop.md) | **AI 编码闭环**：六环节、四条不可委托规则、风险分档、独立评审协议、证据表、逃逸 bug 回灌 |
| [docs/standards/go-engineering.md](docs/standards/go-engineering.md) | **Go 工程规范**：启动/生命周期、中间件、统一响应、配置校验、SQL 收口、日志、lint |
| [docs/standards/python-engineering.md](docs/standards/python-engineering.md) | **Python 工程规范**：分层与依赖、异步/取消/并发、错误映射、配置校验、类型与 ruff |
| [CLAUDE.md](CLAUDE.md) | **AI 操作红线**：语言、规格先行、完成定义、测试与 Python/Go 硬约束、门禁与提交 |
| 目标文档（I5 起） | development/environment/operations/security/testing、后续 ADR、runbooks、test-reports、报告模板，见 [docs/README.md](docs/README.md) |
| [openspec/config.yaml](openspec/config.yaml) | OpenSpec 项目约束（上下文、权威链接与 writing rules） |

**OpenSpec 工作流**（I5 起）：

- 每个核心阶段一个 change：`openspec/changes/<change-id>/`（`proposal.md`、`specs/<capability>/spec.md`、`design.md`、`tasks.md`）。
- 当前已规划：`add-tool-core`（I5）、`add-core-loop-closure`（I6）、`add-minimal-rag`（I7）、`add-multiformat-rag`（I7.5）、`add-long-task-deploy`（I8）。
- 校验：`openspec validate <change-id> --strict`；列表：`openspec list`；查看：`openspec show <change-id>`。
- 实施完成并评审后：`openspec archive <change-id>` 合并进 `openspec/specs/`；后续细节扩展另建 change（使用 delta spec），不裁剪既有核心。
- 常规校验命令：`openspec list` / `openspec validate --strict`（本机 `openspec` 位于 `~/.volta/bin`）。

## 目录

当前仓库（骨架阶段）：

```
.claude/ .agents/         # Claude/代理技能与配置
.editorconfig .gitattributes .gitignore
Makefile                  # 当前可用：help/sync/fmt/docs-check/validate-spec
CLAUDE.md                 # AI 操作红线
README.md                 # 本门户
contracts/                # 机器可读契约 fixtures（error-codes.json、sse-events.json）
docs/                     # 架构、契约说明、路线图、当前任务、standards/ 权威标准
go/                       # Go 模块根（go/go.mod：github.com/MrBigPorter/cairn/go）
openspec/                 # 规格驱动：config、changes、archive 后的 specs
python/                   # pyproject.toml、uv.lock、src/cairn/ 骨架
scripts/docs/             # 文档基线检查脚本
```

I5 目标结构（`go/cmd`、`go/internal`、`go/migrations`、`python/tests`、`mock/`、`deploy/docker/`、`scripts/ops/` 等）以 [docs/architecture.md §7.2](docs/architecture.md#72-目标目录结构i5-渐进重构落地后续增量扩展) 为唯一完整说明，实施时创建，不在此重复维护。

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
| I7 | `add-minimal-rag` | 最小 RAG（PostgreSQL 17 + pgvector 唯一写者、文档/向量代际基线）+ 引用/拒答/文档注入防护 | ⬜ |
| I7.5 | `add-multiformat-rag` | 多格式（PDF/DOCX/图片）解析 + `pg_textsearch` BM25/pgvector 混合检索/RRF/rerank + R2 + 异步任务 + 向量代际回滚 | ⬜ |
| I8 | `add-long-task-deploy` | 长任务恢复 + 全栈 compose + 发布/闸门/备份恢复演练 | ⬜ |

## 每阶段固定流程

流程与完成定义见 [docs/standards/development-loop.md](docs/standards/development-loop.md)；测试矩阵、动手前三问与门禁见 [docs/standards/testing-standards.md](docs/standards/testing-standards.md) §6、§8。简要步骤：回顾上阶段验收 → 写下目标 → 补齐 `tasks.md` 测试矩阵与三问 → 按 `design.md`/`tasks.md` 编码并同步测试 → 跑验收命令与演练 → fresh context 独立评审并记录证据 → 一次英文 commit + tag（`i5-tool-core`、`i6-core-loop`、`i7-rag`、`i7-5-multiformat-rag`、`i8-deploy`）。
