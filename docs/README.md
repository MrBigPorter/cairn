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
| 发布规范、发布前检查、禁止发布条件、回滚判定与发布记录 | [release.md](release.md) | deploy/README.md（命令）、production.md（上线验收）、environment.md |
| 生产基线、备份恢复要求、RPO/RTO 口径与上线前检查 | [production.md](production.md) | environment.md（变量与密钥权威）、database.md（备份恢复纪律）、deploy/README.md |
| 运维入口（启停/探针/日志/指标/容量/故障目录） | [operations.md](operations.md) | deploy/README.md、environment.md、contracts.md（探针与日志字段权威）、database.md §7 |
| 故障症状处置手册索引 | [runbooks/README.md](runbooks/README.md) | operations.md、release.md、deploy/README.md、environment.md |
| 可观测性入口与当前缺口 | [observability.md](observability.md) | contracts.md、architecture.md §6、database.md §7（字段与指标规范权威） |
| 安全基线与上线安全检查 | [security.md](security.md) | environment.md（变量与密钥权威）、contracts.md（鉴权权威）、deploy/README.md、production.md |
| 测试指南与命令索引（含真实进程冒烟基线与 CI 运行契约） | [testing.md](testing.md) | standards/testing-standards.md（规范权威）、test-reports/、templates/test-report.md、[openspec/specs/gateway-smoke/spec.md](../openspec/specs/gateway-smoke/spec.md)（冒烟主 spec；归档 change 细节见 `openspec/changes/archive/2026-12-26-add-gateway-smoke/`） |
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

## 生命周期文档地图

按「开发 → 部署 → 生产 → 运营 → 维护」组织；2026-12-24 建立初版，缺失能力在各文档中明确标「待办/未验证」。新建文档前必须先遵守上表权威关系，不复制规范全文。

### 开发

| 文档 | 用途 |
|---|---|
| [development.md](development.md) | 本地开发、make 目标、容器与本地进程启动、调试 |
| [environment.md](environment.md) | 环境矩阵、变量表、密钥规则、端口/卷、prod 安全闸门 |
| [testing.md](testing.md) | 测试命令索引、真实进程冒烟基线（`make smoke`）与 CI 运行契约、当前落点、报告入口与门禁落地现状 |
| [onboarding.md](onboarding.md) | 30 分钟跑通、必读顺序、交接清单 |
| [features/im-capability-policy.md](features/im-capability-policy.md) | IM B3 功能规则讲解、流程图与学习脑图（非权威，冲突以 spec/design 为准） |
| [api.md](api.md) / [contracts.md](contracts.md) | 接口使用说明（非权威）/ 接口与错误契约（权威） |
| [bugs.md](bugs.md) | 缺陷与踩坑台账 |
| [templates/requirement-explanation.md](templates/requirement-explanation.md) | 需求讲解/学习文档模板（先说人话和例子，最后讲实现） |

### 部署

| 文档 | 用途 |
|---|---|
| [deploy/README.md](../deploy/README.md) | 首次准备、部署、自动部署、升级回滚、Secrets 操作 |
| [release.md](release.md) | 发布检查清单、禁止发布条件、发布后验证、回滚判定、发布记录 |

### 生产

| 文档 | 用途 |
|---|---|
| [production.md](production.md) | 拓扑边界、资源基线、配置密钥、备份恢复要求、RPO/RTO 口径、上线检查 |
| [architecture.md](architecture.md) / [database.md](database.md) | 架构总纲 / 数据模型与备份恢复纪律 |

### 运营

| 文档 | 用途 |
|---|---|
| [operations.md](operations.md) | 启停、健康检查、日志、指标缺口、容量基线、故障目录 |
| [runbooks/README.md](runbooks/README.md) | 按故障症状的可复制操作手册索引 |
| [observability.md](observability.md) | 当前可用观测入口与指标/告警缺口 |
| [incident-response.md](incident-response.md) | 事故分级、响应流程、复盘模板 |
| [ops-cheatsheet.md](ops-cheatsheet.md) | 一页排障与常用处置命令卡 |

### 维护

| 文档 | 用途 |
|---|---|
| [maintenance.md](maintenance.md) | 例行维护表、依赖/镜像升级、数据保留期、文档保鲜 |
| [drills/README.md](drills/README.md) | 演练与复盘记录（当前无已执行记录） |
| [templates/test-report.md](templates/test-report.md) / [test-reports/README.md](test-reports/README.md) | 测试报告模板 / 报告索引 |

## 演练日期索引

当前**无已执行演练记录**（上次演练日期：无）。首次演练按 [drills/README.md](drills/README.md) 执行并写入 `docs/drills/YYYY-MM-DD-<主题>.md`，随后在此登记：

| 日期 | 主题 | 记录 |
|---|---|---|
| 待执行 | PostgreSQL 备份/独立库恢复 | [drills/README.md](drills/README.md)（待办） |
| 待执行 | 容器崩溃/重启与迁移失败恢复 | [drills/README.md](drills/README.md)（待办） |

## 更新规则

- 规范/契约变化：先改权威文档（`docs/standards/`、`docs/contracts.md`、`architecture.md`），再在同一变更同步引用它们的入口文档（CLAUDE.md、README.md、openspec/config.yaml、change 文档）。
- 新增文档前先查权威来源表；能补充既有权威文档的，不新建重复文档。
- 需求讲解/学习文档统一放 `docs/features/`，并按 [templates/requirement-explanation.md](templates/requirement-explanation.md) 写：先说人话和例子，再讲规则，最后才讲实现；标题和开头不出现未解释的专业名词，专业词第一次出现时先给大白话再括号注代码名。权威 spec/design 保留精确术语，并提供“人话 ↔ 代码名词”对照。
- 代码与文档同一 change 提交；命令必须可执行；不写密钥、真实 PII、公司数据或未脱敏 prompt，示例只用合成数据。
- 每个 change 的 `design.md`/`tasks.md` 必须列出同步更新的文档；归档前按 [development-loop.md](standards/development-loop.md) 核对证据与评审记录，并同步更新 [changes/README.md](changes/README.md) 变更台账。
- 文档基线检查：`make docs-check` 校验相对链接、`docs/standards/` 必需文件与契约 JSON；`make validate-spec` 校验全部 OpenSpec change。
