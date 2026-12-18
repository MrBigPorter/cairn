## Purpose

把已完成的 Agent 核心链路变成可重复部署、可升级回滚、可演练恢复的运行系统：以全栈 compose、健康检查、数据卷与内部网络提供一致环境，以版本注入、`/v1` 兼容与 expand-contract 迁移约束发布，以生产安全闸门和备份恢复/故障演练证明系统在重启、崩溃与数据恢复后仍满足契约。

## ADDED Requirements

### Requirement: 全栈容器部署与健康编排
系统 SHALL 提供生产可用的多阶段非 root Dockerfile（固定基础镜像、`.dockerignore` 排除密钥/缓存/产物、API 与 ingestion worker 镜像分离）与全栈 compose（gateway、agent、toolservice、ragservice、ingestion-worker、自定义 PostgreSQL 17 镜像含 pgvector + pg_textsearch + 中文分词、dev/test mock、可选 `models` profile Infinity 固定 revision/digest，prod-like 不启动 mock）。PostgreSQL 单实例、每服务独立库/迁移目录/角色，禁止跨服务 SQL；服务 SHALL 定义 healthcheck（`/ready` 检查连接/schema/扩展/text_config/模型）与迁移先于启动的依赖顺序，数据库用持久卷，仅 gateway 暴露端口，内部服务仅内部网络，R2 凭证只给 ragservice；容器 MUST 支持 SIGTERM 优雅退出。

#### Scenario: 一键启动达到就绪（正面）
- **WHEN** 在干净环境执行 `make up` 启动 dev/test profile 全栈
- **THEN** 各服务 healthcheck 通过、依赖顺序正确（自定义 PostgreSQL 17/迁移/扩展与上游就绪后依赖服务就绪）、gateway `/ready` 返回 200，可通过 gateway 完成一次对话与 RAG 查询

#### Scenario: 依赖失败不假就绪（反面）
- **WHEN** 数据库或 Python 上游不可用/启动失败
- **THEN** 依赖它的服务 `/ready` 返回 503（healthcheck 失败），不会对外表现为可用或静默返回空结果

#### Scenario: 内部服务隔离与生产 profile（对抗）
- **WHEN** 检查 prod-like profile 的端口暴露、容器用户与启动服务
- **THEN** mock 不启动、内部服务不映射宿主端口、容器以非 root 运行，镜像与配置中不含 `.env`/密钥/真实数据

#### Scenario: 容器重启数据保留（补充）
- **WHEN** 重启 gateway/ragservice/Postgres 容器（非删除数据卷）
- **THEN** `pgdata` 卷中三库的会话、任务、文档版本与向量、审计数据仍存在，服务恢复 ready 后功能可用

### Requirement: 版本注入、兼容与发布治理
系统 SHALL 将版本号（含构建标识/commit）注入各服务二进制/镜像并在 `/health`、启动日志与镜像标签中可追溯（不泄露敏感环境与密钥）；镜像标签 SHALL 使用不可变版本/sha 而非仅 `latest`；外部 API 遵循 `/v1` 兼容规则：在 `v1` 下不得破坏既有请求/响应/SSE 事件/错误码语义，破坏性变更 MUST 走新版本或经契约变更流程与测试；发布 SHALL 包含迁移前置步骤与明确的回滚顺序/镜像回退方案。

#### Scenario: 版本可追溯（正面）
- **WHEN** 查询各服务 `/health` 与启动日志、检查镜像标签
- **THEN** 返回服务名、版本/commit、环境与状态，版本与构建/镜像标签一致，日志含版本字段

#### Scenario: 健康检查不泄露敏感信息（对抗）
- **WHEN** 访问 `/health` 或 `/ready`
- **THEN** 响应不含 API key、数据库 DSN、环境变量明文、堆栈或内部路径

#### Scenario: 兼容性回归（反面/补充）
- **WHEN** 新版本发布运行现有契约测试与旧客户端样例（I4–I7）
- **THEN** `/v1` 请求、SSE 事件、错误码与状态码保持兼容；任何破坏性变更被契约测试拦截

#### Scenario: 发布与回滚演练（补充）
- **WHEN** 以新版本镜像执行发布（迁移前置、健康检查通过后切流），随后回滚到上一版本
- **THEN** 迁移遵循 expand-contract 兼容前一版本，回滚镜像后服务可启动并正常处理请求，数据不丢失

### Requirement: 数据库迁移与备份恢复纪律
系统 SHALL 在每次升级前提供可重复执行的 golang-migrate 版本化 migration 流程（独立库/迁移目录、合并后不可修改、expand-contract 兼容 N-1）与迁移前 `pg_dump` 备份步骤；迁移失败或 dirty 状态 MUST 阻止服务进入就绪（不带着半迁移 schema 服务）；备份/恢复 SHALL 覆盖 `cairn_gateway`、`cairn_toolservice`、`cairn_ragservice` 三个 PostgreSQL 17 数据库（匹配主版本的 `pg_dump`/`pg_restore`，含 schema/扩展/数据；R2 元数据一致性核对与保留策略写入 runbook），并提供脚本化/可执行步骤与恢复验证；恢复演练后会话、消息、任务、文档版本/代际/向量与审计数据完整且服务 ready。seed/reset/清理脚本 MUST 校验 `APP_ENV != prod` 并拒绝在生产运行。

#### Scenario: 完整备份与恢复（补充）
- **WHEN** 按 runbook 用匹配版本 `pg_dump` 备份三库（含合成会话、任务、文档版本/向量代数与注册表），清空/替换数据库后 `pg_restore` 恢复并启动
- **THEN** 恢复后 schema/扩展/活动代际校验通过且服务 ready，会话消息可查、RAG 检索命中一致、任务记录可查，前后数量/检索结果与迁移版本核对一致

#### Scenario: 迁移失败阻断启动（反面）
- **WHEN** migration 脚本包含错误、进入 dirty 状态或数据库不可达
- **THEN** 服务启动失败或 `/ready` 503，不接收业务请求；按 runbook 前滚/恢复备份点并重复执行 migration 后成功，已应用版本不重复执行

#### Scenario: 生产环境运行 seed/reset（对抗）
- **WHEN** 在 `APP_ENV=prod` 下执行开发数据 seed/reset/cleanup 脚本
- **THEN** 脚本检测环境并拒绝执行、退出非 0，不修改数据

#### Scenario: 回滚后 schema 兼容（补充）
- **WHEN** 新迁移仅做 expand（新增表/列/索引）后回滚到旧版本镜像
- **THEN** 旧版本可正常启动并读写既有表，新增结构被忽略且不影响数据；若发生 schema 不兼容/迁移失败，按 runbook 前滚修复或恢复已验证备份点，不盲目执行 down migration

### Requirement: 生产安全闸门
系统 SHALL 提供可执行的生产安全闸门检查（脚本/测试/文档清单），至少验证：`APP_ENV=prod` 时禁止 mock LLM/embedding/vision、缺失必填密钥（含 `R2_*`/`EMBEDDING_*`/`INFINITY_*`/各服务 `*_DATABASE_URL`）或使用默认弱令牌时启动失败、日志为结构化 JSON、错误响应不含堆栈/密钥、容器非 root 且镜像无 `.env`、自定义 PostgreSQL 17/Infinity/模型镜像 tag/digest 固定、CORS 白名单/SSE 代理关闭缓冲配置说明齐备、`/metrics` 与内部接口访问受控；闸门 MUST 作为发布前必过检查并通过自动化测试验证。

#### Scenario: 生产配置通过闸门（正面）
- **WHEN** 使用符合生产要求的配置执行闸门检查
- **THEN** 所有检查项通过并输出清单，服务可启动且 `/ready` 正常

#### Scenario: mock 或缺失密钥（对抗/反面）
- **WHEN** `APP_ENV=prod` 配置了 mock LLM/embedding 或缺少 `GATEWAY_API_KEYS`/`INTERNAL_TOKEN`/`LLM_API_KEY`/`RAG_SERVICE_DATABASE_URL` 等必填项
- **THEN** 服务启动失败（fail-fast）且闸门脚本退出非 0，错误信息不含密钥值

#### Scenario: 日志/镜像泄露扫描（对抗）
- **WHEN** 运行请求产生日志并做题述/错误注入，检查镜像层与日志
- **THEN** 扫描未发现测试密钥、PII 标记、堆栈或 `.env` 文件

### Requirement: 故障演练与运维手册闭环
系统 SHALL 提供可执行的全栈 e2e 冒烟与故障演练脚本/步骤，覆盖：杀容器后数据卷保留与服务恢复、任务执行中断恢复/重试、幂等提交与恢复重放、依赖不可用降级与恢复、完整备份恢复；每项 SHALL 在 runbook 与 `operations.md` 演练矩阵记录命令、预期、实际结果、证据与“上次演练日期”；`make e2e`、`make prod-gate` 等进入验收命令并产出汇总报告。

#### Scenario: 杀掉运行中任务容器后恢复（对抗/补充）
- **WHEN** 在长任务执行中强制杀掉 gateway 容器并重启
- **THEN** `pgdata` 数据卷保留，`lease_until` 过期后任务被恢复执行（或按重试上限失败），最终状态与事件可查询，未重复产生副作用

#### Scenario: 任务幂等重放（补充）
- **WHEN** 客户端对已完成任务用相同 `Idempotency-Key` 重放提交，或对失败任务重试按恢复流程进行
- **THEN** 已完成任务返回原结果不重新执行；恢复任务最多执行允许次数且结果一致

#### Scenario: 依赖故障与恢复（反面）
- **WHEN** 停止自定义 PostgreSQL 17、toolservice 或 Infinity 后观察服务行为，再恢复依赖
- **THEN** 受影响接口返回统一可重试错误/`/ready` 503，不崩溃不丢数据；依赖恢复后 `/ready` 200、功能恢复，演练步骤记录完整

#### Scenario: 演练记录与文档可核对（补充）
- **WHEN** 核对 `operations.md` 演练矩阵与各 runbook 的“上次演练日期”和报告证据
- **THEN** 每个场景有对应脚本/步骤、实际执行证据与日期，链接有效，docs-check 通过

#### Scenario: 全链路 e2e 冒烟（正面）
- **WHEN** 执行 `make e2e`（mock 模式全栈）
- **THEN** 覆盖会话对话、工具调用、审批、多格式 RAG 与引用/拒答、长任务提交/事件/恢复、错误与脱敏检查的脚本全部通过并输出摘要
