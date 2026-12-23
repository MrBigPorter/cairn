# 文档门户

本文件是 cairn 文档体系的入口与权威来源表。规则只在一处定义，其他文档只链接、不复述；冲突时以本表列出的权威文档为准，并在同一变更中修正。

## 权威来源表

| 主题 | 唯一权威文档 | 只链接/摘要的文档 |
|---|---|---|
| 架构决策、服务边界、数据所有权、阶段路线、目标目录 | [architecture.md](architecture.md) | README.md、各 change 的 `design.md` |
| 技术栈选型、版本锁定、许可注意与后置清单 | [adr/0000-tech-stack.md](adr/0000-tech-stack.md) | architecture.md §6、各 change 的 `design.md` |
| 数据库设计：表/迁移/版本、索引矩阵、任务租约、可观测性、备份恢复与回退 | [database.md](database.md) | architecture.md §4、各 change 的 `design.md` |
| 接口、请求头、错误码、SSE 事件、兼容规则 | [contracts.md](contracts.md) + [contracts/error-codes.json](../contracts/error-codes.json)、[contracts/sse-events.json](../contracts/sse-events.json) | architecture.md §4.3、各 change 的 `specs/`；[api.md](api.md) 为调用方使用说明，非权威契约 |
| 命名、目录、文件、模块、迁移、环境变量、文档路径 | [standards/naming-conventions.md](standards/naming-conventions.md) | architecture.md §7.2、各 change 的目录映射 |
| 环境矩阵、IM profile 环境变量权威表、密钥规则、端口与卷 | [environment.md](environment.md) | architecture.md §6.1、各 change 的 `design.md` |
| 部署入口（首次部署、自动部署、升级回滚、Secrets 操作） | [deploy/README.md](../deploy/README.md) | environment.md（环境变量与部署配置权威）、development.md（本地开发）、database.md（迁移与备份恢复）、`.github/workflows/deploy-gateway.yml` |
| 开发指南、make 目标、本地启动与调试 | [development.md](development.md) | README.md、CLAUDE.md |
| 代码注释、测试名、commit message 语言；文档语言 | [standards/language-conventions.md](standards/language-conventions.md) | CLAUDE.md、openspec/config.yaml |
| 测试分层、写法、对抗性反查清单、测试矩阵、测试数据、覆盖率与门禁 | [standards/testing-standards.md](standards/testing-standards.md) | architecture.md §8.1/§9、各 change 的 `tasks.md` |
| 开发闭环、风险分档、独立评审、证据表、逃逸 bug 回灌 | [standards/development-loop.md](standards/development-loop.md) | CLAUDE.md、README.md；缺陷/踩坑台账见 [bugs.md](bugs.md) |
| 缺陷与踩坑台账（逃逸 bug、评审阶段发现、反 flaky 记录） | [bugs.md](bugs.md) | 测试报告 §8、`tasks.md` 证据表 |
| 活跃/归档 change 导航与关联（变更台账） | [changes/README.md](changes/README.md) | 各 change 的 `design.md`/`tasks.md` |
| Go 启动/生命周期、中间件、响应、配置、SQL、日志、lint | [standards/go-engineering.md](standards/go-engineering.md) | architecture.md §7 |
| Python 分层、异步/取消/并发、错误、配置、类型与 ruff | [standards/python-engineering.md](standards/python-engineering.md) | architecture.md §7 |
| 参考应用接入方式与边界 | [reference-apps.md](reference-apps.md) | architecture.md §1.1 |
| 迭代路线与阶段目标 | [roadmap.md](roadmap.md) | README.md、architecture.md §5 |
| 当前阶段、下一步、最近完成 | [current-task.md](current-task.md) | README.md |
| OpenSpec 工作流与写作约束 | [openspec/config.yaml](../openspec/config.yaml) | CLAUDE.md |
| AI 操作红线（入口） | [CLAUDE.md](../CLAUDE.md) | — |
| 项目概览与快速开始（门户） | [README.md](../README.md) | — |

## 目标文档（I5 起随 change 落地）

以下文档尚不存在，按 [architecture.md §8](architecture.md#8-文档体系与测试文档标准规划) 的职责创建；创建时必须遵循上表权威关系，不复制规范全文：

- `operations.md`：部署/启停/health/日志/指标/发布回滚/容量/故障目录/演练矩阵。
- `security.md`：信任边界、鉴权、工具安全、注入、PII、容器与发布检查。
- `testing.md`：测试指南与命令索引、缺陷等级、报告入口；规范性规则引用 [testing-standards.md](standards/testing-standards.md)。
- `runbooks/`：按故障症状命名的操作手册。

已建立：`api.md`（接口使用说明，权威仍是 `contracts.md` + `contracts/*.json`）、`bugs.md`（缺陷/踩坑台账）、`templates/test-report.md`（测试报告模板）与 `test-reports/`（索引与各阶段报告）。

## 更新规则

- 规范/契约变化：先改权威文档（`docs/standards/`、`docs/contracts.md`、`architecture.md`），再在同一变更同步引用它们的入口文档（CLAUDE.md、README.md、openspec/config.yaml、change 文档）。
- 新增文档前先查权威来源表；能补充既有权威文档的，不新建重复文档。
- 代码与文档同一 change 提交；命令必须可执行；不写密钥、真实 PII、公司数据或未脱敏 prompt，示例只用合成数据。
- 每个 change 的 `design.md`/`tasks.md` 必须列出同步更新的文档；归档前按 [development-loop.md](standards/development-loop.md) 核对证据与评审记录，并同步更新 [changes/README.md](changes/README.md) 变更台账。
- 文档基线检查：`make docs-check` 校验相对链接、`docs/standards/` 必需文件与契约 JSON；`make validate-spec` 校验全部 OpenSpec change。
