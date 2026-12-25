# 架构总纲（核心优先）

> 状态：I1–I4 旧实现与历史文档已删除（保存在 git tag `i4-gateway`）；当前仓库只有文档、契约、OpenSpec 规格（I5–I8 与 I7.5 `add-multiformat-rag`）与脚手架，代码待按规格手写。本文件是架构决策、服务边界、数据所有权与目标结构的权威来源；技术选型以 [ADR 0000](adr/0000-tech-stack.md) 为准，数据库设计以 [database.md](database.md) 为准，规范性工程细则在 `docs/standards/`（权威表见 [docs/README.md](README.md)）。服务拓扑、数据流与时序在对应阶段补充到下文。
> 关联：[文档门户](README.md)、[路线图](roadmap.md)、[跨服务契约](contracts.md)、[技术栈 ADR](adr/0000-tech-stack.md)、[数据库设计](database.md)、[命名规范](standards/naming-conventions.md)、[README](../README.md)、`openspec/changes/`。

## 1. 背景与目标

- 主线：**Python 管大脑，Go 管外壳**。Python 负责模型调用、prompt、Agent 循环、工具编排、RAG 计算；Go 负责对外网关、工具服务、状态持久化、长任务与部署。
- 硬要求：**完整链路核心不可裁剪**。每个环节先做“核心最小版”，跑通、可测、可讲；细节扩展另开 OpenSpec change，不提前实现。
- 验收标准：能画出全链路图；讲清每个环节的边界、失败模式、取舍和验证方式；能现场跑通 mock 端到端、演示故障/恢复演练并展示测试报告。

### 1.1 项目定位与中台边界（核心先行）

- **定位**：Cairn 是电商 Agent 中台，提供统一的 Gateway、Agent 运行时、工具执行、RAG、会话/审批/转人工/任务、可观测/评测与部署运维能力。业务 Agent（参考应用）做薄接入，不把中台做成低代码配置台、完整客服工作台或完整业务后台。
- **三层划分**：

  | 层 | 内容 | 归属 |
  |---|---|---|
  | 平台层（Cairn 中台） | Gateway、Agent 运行时、ToolService 通用执行、RAGService、会话/审批/转人工/任务、观测/评测、部署运维 | 本仓库核心，I5–I8 交付（多格式/混合 RAG 为 I7.5 `add-multiformat-rag`） |
  | 参考应用（业务 Agent） | 商品发布审核闭环、经营分析、客服售后；评价洞察/批量日报作为长任务与评测验证 | 薄配置 + 工具适配 + 知识内容 + 业务规则，见 [reference-apps.md](reference-apps.md) |
  | 业务数据与外部系统 | 订单、物流、退款、工单、商品、指标数据、业务系统 API | 业务系统拥有；项目演示用 dev/test 独立 mock 业务服务，不放中台核心库 |

- **中台提供**：通用运行与编排（模型接入、工具循环、会话、审批、转人工、长任务）、统一契约与错误、身份透传与最小作用域过滤、知识检索、审计/日志/评测、部署与恢复能力。
- **中台不拥有/不做**：不拥有订单、物流、退款、工单、商品等业务数据，不在核心库建这些业务表；不替业务制定退款规则、工单 SLA、商品合规标准；不直接对接真实电商平台 API；不做完整业务前台。业务规则由业务系统/工具或参考应用配置提供，中台只提供通用执行、审批暂停恢复、幂等与审计机制。
- **核心先行**：先按 I5–I8 规格跑通通用平台核心（单租户/最小 principal 隔离），不因某个参考应用扩大核心范围；业务 Agent 只依赖平台公开契约，不绕过契约访问平台数据库，不把业务表塞进中台核心。
- **预留扩展点（I8 后实现）**：多 Agent 中台能力放入 I8 后的独立 OpenSpec change，不在当前 I5–I8 核心规格中提前实现：
  - Agent Profile（提示词、允许工具、知识集合、审批策略、预算上限；第一版可用配置，不急着做管理后台）；
  - `agent_id` 作用域（sessions/approvals/handoffs/audit/tasks 按 Agent 归属与强制校验）、按 Agent 的工具权限与配额、跨 Agent 越权测试；
  - RAG 知识集合 `collection_id`/namespace（在现有 `tenant_id` 之上按集合隔离，Agent Profile 绑定允许集合）；
  - dev/test 专用的独立 mock 业务服务（提供合成订单/物流/退款/工单/商品等数据，ToolService 通过适配器调用；真实环境替换为业务系统 API）；
  - 参考应用接入：商品发布审核闭环、经营分析（核心语义层 + `query_metrics`；受控只读 NL2SQL 另行单独 change）、客服售后（BFF 鉴权透传 + 工具/RAG/审批/转人工）。

## 2. 硬约束与不变量

1. 核心链路完整：下文总表中的每个核心环节都必须有可运行的最小实现与验收，不允许以“以后扩展”为由跳过。
2. 核心先行：每阶段只做核心最小版，细节扩展登记在“后置扩展”，单独走 OpenSpec change。
3. 单一入口：外部请求只进 Go 网关；Python 服务与工具服务不直接暴露给客户端。
4. 单写者：每个数据库/存储只有一个写入者；Python 不直连 Go 拥有的数据库，跨服务读写走契约。
5. 密钥按用途隔离：模型 API key 只在 Python 侧；数据库凭据/内部 token 只在 Go 侧；密钥不提交、不入镜像、不进日志/错误响应。
6. 分层强制：`handler/API → service → domain ← repository/infrastructure`；platform 不放业务；composition root 显式装配。
7. 统一错误治理：错误码表单一来源（`docs/contracts.md` + `contracts/error-codes.json`），对外错误不泄露堆栈、驱动原文和密钥。
8. 可观测与可恢复：请求带 `X-Request-Id` 贯穿服务；关键状态可持久化/恢复；具备备份恢复与故障演练。
9. 文档与测试随代码交付：每个阶段必须有测试报告、同步更新的文档与 runbook。
10. 真实数据隔离：只使用合成数据；不包含公司真实业务数据、PII、标识或内部 URL；不把个人项目描述为公司生产系统。

## 3. 完整链路核心能力总表

> “当前状态”：✅ 已完成；🟡 已有基础；⬜ 待手写/规划中。I1–I4 旧实现已删除（git tag `i4-gateway`），下表状态按当前工作区计数。每行对应阶段与 OpenSpec change，细节扩展一律后置。

| 环节 | 核心最小版 | 细节扩展（后置） | 讲解要点 | 对应阶段 | 当前状态 |
|---|---|---|---|---|---|
| 模型适配与流式 | OpenAI 兼容 chat/embedding 客户端、mock 适配器、流式解析、超时/错误翻译 | 多模型路由、fallback、熔断、协议适配 Anthropic 等 | 为什么把协议差异关在 adapter；流式与非流式统一接口 | I1–I4 / I7 | ⬜ |
| Agent 控制循环 | 手写 `while` 循环、工具调用回填、最大轮数、流式输出 | 多 Agent/团队、计划器、复杂状态机 | 不用框架也能讲清 function calling 闭环 | I3–I4 | ⬜ |
| Prompt / 输出契约 | system prompt 可配置；结构化输出/参数 schema 校验；畸形输出处理；工具/文档注入防护 | Prompt 版本管理/评测对比、动态 few-shot | 模型输出不可信，必须在边界校验 | I5–I7 | ⬜ |
| 工具系统 | 工具注册 schema、本地工具、并发调用、超时、部分失败、重试；Go toolservice 执行与数据访问 | 插件市场、MCP、动态工具发现、多工具服务路由 | 并发/超时/幂等/错误隔离；为什么工具执行放 Go | I5（I3/I4 契约基础） | ⬜ |
| 工具循环保护 | 每轮工具数上限、重复调用检测、结果截断、工具结果视为不可信数据 | 基于语义的重复检测、成本自适应截断 | 防无限循环/注入/上下文爆炸 | I5 | ⬜ |
| 上下文管理 | 历史加载、token 预算、裁剪/摘要规则、system 与近期消息保留 | LLM 摘要压缩、向量记忆、分层记忆 | 上下文预算如何算、裁剪为何可解释 | I2 基础 / I6 | ⬜ |
| 会话与消息生命周期 | session/messages 持久化（Go PostgreSQL 17 + GORM）、状态机 `streaming/done/cancelled/error`、`seq` 顺序、请求幂等、session 回合锁、取消落库 | Redis session、跨实例锁、消息编辑/重生成 | 为什么顺序与幂等必须服务端保证；单写者 | I6 | ⬜ |
| 人在回路（HITL） | 敏感工具审批：暂停、持久化审批状态、批准恢复/拒绝返回、token 单次有效与过期；转人工暂停/恢复 | 多级审批、策略引擎、外部工单/IM 集成 | 长事务暂停恢复、审批 token 安全、取消语义 | I6 | ⬜ |
| 护栏与预算 | Prompt/输出校验、循环上限、token/费用/超时预算、预算超限安全终止与记账 | 策略引擎、内容审核、自适应预算 | 预算如何做“先扣后调”、超限如何优雅失败 | I6 | ⬜ |
| 身份、权限与隐私 | 可信网关鉴权并透传 app/principal（app 即平台/租户隔离边界）、工具级授权、PII/密钥脱敏、最小输出检查、内部服务不暴露 | RBAC/多租户、OIDC、字段级权限、WAF、审计合规 | 信任边界、principal 不能由客户端伪造 | I5–I7 | ⬜ |
| 流式可靠性 | SSE heartbeat、空闲超时、事件顺序、逐事件 flush、结束/断开处理、开始后不重试 | 断线重连、事件回放、多路复用 | SSE 在代理/超时/断开场景的坑 | I4 契约基础 / I6 / I8 | ⬜ |
| 可观测与审计 | 结构化日志字段与事件名、`req_id` 跨服务串联、每步 trace、最小指标、工具/审批/会话审计 | OTel/Langfuse、Prometheus/Grafana、Loki/ELK | 如何用一个 req_id 排查跨语言链路 | I5–I6 | ⬜ |
| 评测 | 固定数据集 + 断言 + `make eval` 报告；工具循环/预算/拒答等场景；mock 可重复，真实 LLM 可选 | LLM-as-judge、线上回放、评测平台 | 评测先保证可重复和可追踪，而非追求“大而全” | I6 | ⬜ |
| 最小 RAG | PostgreSQL 17 + pgvector（Docker）、版本化文档/向量代际与回退、文档上传/更新/删除/重建索引、元数据、切分/embedding、Go 执行向量 KNN、阈值拒答、context 预算、引用、用户过滤、文档注入防护 | 多格式解析、混合检索、rerank、图片/PDF/Word、R2 资产与异步任务（转入 I7.5 `add-multiformat-rag`） | 数据所有权、向量版本/索引、为什么 Python 不直连 DB | I7 | ⬜ |
| 多格式混合 RAG | PDF（文本/扫描）/DOCX/图片 + 嵌入图片；Docling + RapidOCR + pypdfium2 + 可选 VLM；`pg_textsearch` BM25 + pgvector HNSW → RRF → rerank（Infinity）；Cloudflare R2 内容寻址资产；PostgreSQL 任务表租约 + 无状态 Python worker；embedding/索引代际影子重建与回退 | ColPali/多模态向量、云解析默认化、外部向量库、PPTX/XLSX | 混合检索如何不误称 BM25、版本代际/回滚、异步租约、R2 与单写者 | I7.5（`add-multiformat-rag`） | ⬜ |
| 长任务 | 任务提交（幂等）、状态持久化、异步执行、进度 SSE 重连、重试/取消、崩溃恢复、幂等重放（Go PostgreSQL 17） | 分布式队列、多 worker、断线续传高级策略 | 任务状态机、幂等键、重连不重复副作用 | I8 | ⬜ |
| 成本、容量与背压 | token/费用统计、请求体/并发/超时限制、限流与过载返回 | 自适应限流、熔断、配额计费、Dashboard | 过载时如何保护系统而不是雪崩 | I6–I8 | ⬜ |
| 发布与版本治理 | `/v1` 兼容、版本号进日志与 health、镜像 tag、migration expand-contract 与回滚顺序 | 灰度、蓝绿、特性开关平台、自动回滚 | 发布与数据库迁移如何可回滚 | I8 | ⬜ |
| 部署与运维 | Dockerfile 多阶段非 root、compose、healthcheck、数据卷、启动顺序、优雅退出、备份恢复、运行手册与演练 | K8s/Helm、Secret Manager、TLS/Ingress、自动备份/PITR/跨地域灾备 | 能现场演示故障与恢复；readiness 与 liveness 区别 | I5–I8 | ⬜ |
| 可选扩展 | 核心完成后按后续需求选 2 个方向深挖（如 MCP/插件/多模型/可观测） | MCP、插件系统、多 Agent、多模型路由等 | 讲清“为什么先不做”、接口如何预留 | 核心完成后 | ⬜ |

## 4. 架构分工、数据边界与契约

### 4.1 运行时分工

- **Go 网关**：唯一对外入口；鉴权、限流、超时/取消、request id、SSE 透传；I6 起持有会话/消息/审批/任务状态；I8 起负责任务调度。
- **Python Agent 服务**：模型适配、prompt、控制循环、工具编排、上下文管理、embedding/切分/引用组装、评测；不直连业务数据库。
- **Go toolservice**：通用工具执行入口；工具级权限/参数校验、幂等/并发控制、审计；I5 起最小版。只拥有通用工具数据/文件索引/幂等与审计，不拥有订单等业务数据；业务演示数据由 dev/test 独立 mock 业务服务提供，ToolService 通过适配器调用，真实环境替换为业务系统 API。
- **Go ragservice**：I7 起作为 RAG 存储/检索的数据拥有者（Postgres+pgvector）。
- **mocks**：`mock/` 为 OpenAI 兼容 mock 替身（I5 起按规格实现），仅 `dev/test` 使用；`prod` 禁止启用。业务演示所需的合成订单/物流/退款/工单/商品等数据放 dev/test 专用的独立 mock 业务服务（接入方式见 [reference-apps.md](reference-apps.md)），不放中台核心库。

### 4.2 数据所有权

| 数据 | 拥有/写入方 | 存储 | 访问方式 |
|---|---|---|---|
| 通用工具数据/文件索引/幂等/审计 | Go toolservice | PostgreSQL 17（独立数据库 `cairn_toolservice`） | 仅 toolservice repository 访问；统一 GORM（模型 CRUD + 同事务参数化 Raw SQL） |
| 合成业务数据（dev/test 演示：订单/物流/退款/工单/商品等） | 独立 mock 业务服务（dev/test，非中台核心） | 独立测试数据/内存数据 | ToolService 适配器通过内部 HTTP 调用；真实环境替换为业务系统 API |
| 会话/消息/审批/审计/任务 | Go gateway（I6/I8） | PostgreSQL 17（独立数据库 `cairn_gateway`） | 仅 Go repository 访问；Python 经 Go API 或由 gateway 传入状态 |
| 文档/版本/Chunk/向量代际/任务/资产元数据 | Go ragservice（I7/I7.5） | PostgreSQL 17 + pgvector + `pg_textsearch`（独立数据库 `cairn_ragservice`）；对象存储为 Cloudflare R2 | Go 统一 GORM（含参数化 Raw SQL 向量查询）；Python 只负责切分、embedding/解析编排、引用组装，不直连 DB/R2 |
| 模型侧临时计算数据 | Python | 内存/临时文件（非权威存储） | 不直连数据库 |
| 真实业务库（项目参考背景） | NestJS（仓库外） | 业务 DB | 仅通过内部 API/只读方式；本仓库不包含 |

### 4.3 跨服务可控交互

完整契约见 [contracts.md](contracts.md)，摘要：

- 请求头：`X-Request-Id`、`X-Session-Id`、`X-Deadline`、`X-Idempotency-Key`；内部 `X-App-Id`/`X-Principal-Id`/`X-Principal-Type`/`X-Scopes` 头仅由可信网关鉴权后写入/覆盖（app 即租户隔离边界），外部同名头剥离或拒绝。
- 错误体：`{code, message, request_id, retryable, details?}`；错误码表与 `contracts/error-codes.json` 一致；流前用 HTTP JSON，流后用 SSE `error`。
- 超时/取消：Go 用 `context.WithTimeout(r.Context(), timeout)`；Python 取消工具任务、关闭上游并重抛 `CancelledError`；流开始后不重试。
- 重试/降级：仅瞬时错误（超时/连接失败/429/5xx）且未超过 deadline 时指数退避；4xx 不重试；工具失败结构化回填，不中断循环。
- 日志：统一字段与事件名，禁止记录密钥、完整 prompt/PII；工具参数仅记摘要/脱敏。

## 5. 阶段路线 I5–I8（含 I7.5）

阶段依赖：I5 → I6 → I7 → I7.5 → I8（I7 依赖 I6 的 session/审批/审计与统一工程基线；I7.5 在最小 RAG 上增加多格式/混合检索/版本代际；I8 汇总前序能力）。每阶段完成后归档对应 OpenSpec change，合并进 `openspec/specs/`。

### I5：工具核心 + Go toolservice + 企业级基础（change：`add-tool-core`）

- 核心交付：Python 工具并发/超时/部分失败/重试、循环保护（每轮上限、重复检测、结果截断、结果不可信）；Go toolservice 最小服务（白名单工具、参数校验、PostgreSQL 17 通用工具数据/文件索引、幂等键、并发/限流、审计）。
- 工程化：OpenSpec 初始化；分层重构（Go `cmd/`+`internal/`、Python `api/services/domain/infrastructure`）；平台包 config/logging/apperror/middleware/identifier/clock/database；统一错误码与错误体；`APP_ENV` 分层；`/health`+`/ready`；优雅退出；Dockerfile/compose/healthcheck；PostgreSQL 17（自定义镜像含 pgvector + `pg_textsearch` + 中文分词）与 golang-migrate；Viper 配置、GORM 统一数据访问边界；`make dev/up/down/check/docs-check/e2e`；文档体系 I5 落点（README/architecture/development/environment/database/operations/security/testing/ADR、runbooks）；测试标准与报告。
- 扩展（后置）：工具熔断、动态插件、MCP、限流策略平台化。
- 讲解要点：并发耗时≈最慢工具；部分失败隔离；幂等键与审计；为什么要分层和统一错误模型。
- DoD：见 5.1；产出 `docs/test-reports/YYYY-MM-DD-add-tool-core.md`。

### I6：核心闭环（change：`add-core-loop-closure`）

- 核心交付：上下文裁剪/摘要；Go PostgreSQL 17 session/messages/approval/audit（gateway 独立数据库与迁移目录）；消息状态机/`seq`/请求幂等/session 回合锁/取消落库；审批暂停恢复与转人工基础（token 单次/过期/归属校验）；护栏（prompt/输出校验、循环/预算）、token/费用记账；PII 脱敏与 principal 透传；每步 trace/审计/最小指标；固定数据集评测 `make eval`；流式 heartbeat/空闲超时/顺序与 flush。
- 工程化：session/审批/审计 migration；事务边界与幂等；pg_dump/pg_restore 与迁移/恢复演练；合成数据 seed/reset（非 prod guard）；文档 I6 扩展（database/operations/environment/security/testing/runbooks）。
- 扩展（后置）：LLM 摘要压缩、Redis session、多级审批、策略引擎、LLM-as-judge、OTel/Langfuse。
- 讲解要点：消息有序/幂等/锁；审批恢复的事务与安全；预算如何防失控；评测为什么先固定用例。
- DoD：见 5.1；产出 `docs/test-reports/YYYY-MM-DD-add-core-loop-closure.md`。

### I7：最小 RAG（change：`add-minimal-rag`）

- 核心交付：Docker PostgreSQL 17 + pgvector（自定义镜像）；Go 拥有 schema/写入与 GORM 参数化向量 KNN 查询；Python markdown 切分、embedding 编排（默认确定性 mock，真实默认 BGE-M3 1024 维）、引用组装；文档版本与活动版本指针、独立向量代际表/归档、局部+整体更新与回退基线；文档上传/更新/删除/重建索引/元数据；相似度阈值与拒答、context 预算、用户/租户过滤、文档注入防护；RAG 不可用/维度不匹配/索引缺失结构化降级。
- 工程化：容器 healthcheck、golang-migrate migration、GORM 连接池（pgx 仅平台驱动实现）、`/ready` 检查 DB/schema/扩展、`make test-rag`；pg_dump 备份/恢复与从原始文档重建索引演练；环境变量与维度一致性校验；ADR；文档/runbook I7 落点。
- 扩展（后置）：多格式解析/混合检索/rerank/图片/异步任务/R2 → 见 I7.5 `add-multiformat-rag`；外部向量库 Qdrant/Milvus、多租户 RBAC 后续另立 change。
- 讲解要点：为什么 Python 不直连 DB 的边界；阈值拒答与引用可追溯；文档/向量版本与回退；维度/索引迁移与降级。
- DoD：见 5.1；产出 `docs/test-reports/YYYY-MM-DD-add-minimal-rag.md`。

### I7.5：多格式与混合检索 RAG（change：`add-multiformat-rag`）

- 核心交付：PDF（文本/扫描）、DOCX、图片及文档内嵌图片解析（Docling + RapidOCR + pypdfium2 + 可选 VLM）；Cloudflare R2 内容寻址资产与 Go 流式上传代理；PostgreSQL 任务表租约 + 无状态 Python worker；`pg_textsearch` BM25 + pgvector HNSW 两路召回 → RRF（k=60）→ Infinity/BGE reranker 与降级；embedding/vector index 版本注册表、独立代际表/归档表、整体影子重建与局部文档更新并存、切换门禁、保留 1 个旧代际与回退、GC；引用返回图片/页码/bbox。
- 工程化：自定义 PostgreSQL 17 镜像（pgvector + `pg_textsearch` + 中文分词配置）、Infinity 模型 profile、ingestion worker 镜像与模型 NOTICE、迁移/索引计划（`EXPLAIN (ANALYZE, BUFFERS)`）、观测/告警、回退与恢复演练；评测集与 Langfuse 概念映射记录；文档/runbook I7.5 落点。
- 扩展（后置）：PPTX/XLSX、旧版 `.doc`、ColPali/多模态向量、云解析默认化、外部向量库、多租户/按租户活动代际、Langfuse/OTel 平台化。
- 讲解要点：真 BM25 与 `ts_rank` 的区别；混合召回/RRF/重排降级；向量代际与影子重建回滚；R2 单写者与任务租约；内容寻址与 GC。
- DoD：见 5.1；产出 `docs/test-reports/YYYY-MM-DD-add-multiformat-rag.md`。

### I8：长任务与部署（change：`add-long-task-deploy`）

- 核心交付：Go PostgreSQL 17 任务状态机与 worker、进度 SSE（重连/seq/Last-Event-ID）、任务幂等提交、重试/取消、崩溃恢复、幂等重放不重复副作用；全栈 compose（mock profile/Python/Go gateway/toolservice/ragservice/PostgreSQL 17 自定义镜像/Infinity models profile/ingestion worker）、healthcheck、数据卷、依赖启动顺序、migration 前置步骤；发布/版本治理（`/v1` 兼容、版本号、镜像 tag、expand-contract 回滚顺序）；容量/背压；生产安全闸门；完整备份恢复与故障演练。
- 工程化：`make up/down/check/test-rag/e2e/docs-check` 全集；运行手册/事故流程/演练矩阵收尾；文档 I8 落点；ADR。
- 扩展（后置）：分布式队列、多 worker、K8s/Helm、Secret Manager、WAF、云 CI、自适应限流/熔断。
- 讲解要点：任务幂等与恢复；重连不重复；发布/回滚与数据库迁移；生产闸门与演练证据。
- DoD：见 5.1；产出 `docs/test-reports/YYYY-MM-DD-add-long-task-deploy.md` 与全链路回归/数据演练汇总报告。

### 5.1 每阶段完成定义（DoD）

- 核心功能可运行，OpenSpec 对应 Requirement/Scenario 全部有测试覆盖（核心需求-场景追踪 100%，不适用写明原因）。
- `make check`（lint + test + race + e2e + docs-check）、对应集成/演练命令通过；mock 端到端可演示；存在 blocker/critical 缺陷不得宣布完成。
- 测试报告（`docs/test-reports/YYYY-MM-DD-<change-id>.md`）按标准完成并链接进文档与 OpenSpec。
- 文档同步：`contracts.md`、`contracts/*.json`、environment/database/operations/testing/security、ADR、runbooks 按阶段更新；runbook 更新“上次演练日期”。
- 失败场景/故障演练可演示（超时、断开、工具失败、依赖不可用、备份恢复等）。
- 通过 `openspec validate --strict` 并在完成后归档。

## 6. 工程化核心基线与环境安全闸门

每个阶段随功能一起交付最小工程化能力，不把工程化堆到 I8：

- 配置强类型加载与启动校验（fail-fast）、`APP_ENV` 分层、`.env.example` 与变量表同步、密钥不入镜像/日志/仓库。
- 结构化日志（dev 可读 / prod JSON），统一字段 `ts/level/service/req_id/session_id/event/upstream/status/duration_ms/error_code/attempt`，事件名 `request_start/upstream_start/upstream_end/tool_start/tool_end/stream_end/error`。
- `/health`（存活）与 `/ready`（依赖就绪，检查 Python/PostgreSQL/schema 版本/必需扩展（`vector`、`pg_textsearch`、中文 `text_config`）/toolservice/ragservice/模型配置等），返回版本信息，不泄露内部细节、连接串或密钥。
- SIGTERM 优雅退出：停止接收新请求 → 等待/取消在途 → 关闭 DB/客户端连接池。
- 对外错误安全、统一错误体；请求体大小/超时/并发/客户端超时上限。
- 技术栈基线以 [ADR 0000](adr/0000-tech-stack.md) 为准：Go 使用 PostgreSQL 17 + GORM v2（唯一业务 SQL/事务 API；复杂查询/锁/向量用同事务参数化 Raw SQL，pgx 仅平台驱动/连接池细节）+ golang-migrate；Viper 显式实例配置；Python 使用 pydantic-settings；生产禁用 AutoMigrate；每服务独立数据库与迁移目录，禁止跨服务 SQL。
- 数据库版本、不可变文档/向量版本、索引矩阵、任务租约、观测、回退与备份恢复基线以 [database.md](database.md) 为准：migration 向前追加、expand-contract、迁移前备份与迁移后校验；只参数化 SQL；seed/reset 仅非 prod。
- Dockerfile 多阶段、非 root、`.dockerignore` 排除 `.env/.git/.venv`；compose healthcheck/数据卷/启动顺序；PostgreSQL 17 自定义镜像与 Infinity/models profile 固定 tag/digest；非 prod 才允许 mock。
- 最小指标/trace、审计（工具调用/审批/会话变更）、`make check`、运行手册与故障演练。

### 6.1 环境矩阵（权威变量表在 I5 建立的 `docs/environment.md`）

| 维度 | dev | test | staging | prod |
|---|---|---|---|---|
| 用途 | 本地开发/调试 | 自动化测试/CI | 类生产验证（本地可省略，规范适用） | 生产/演示发布 |
| `APP_ENV` | `dev` | `test` | `staging` | `prod` |
| LLM/Embedding | 默认 mock，可显式切真实 | 必须 mock/确定性 | 按真实/沙箱 | 禁止 mock；必须真实配置 |
| 数据 | 本地 PostgreSQL 17 容器/合成数据 | 临时 PostgreSQL 17 测试库/fixtures（testcontainers 或 `TEST_DATABASE_URL`） | 独立合成数据 | 合成数据/受控数据卷；迁移前备份与恢复点 |
| 日志 | 可读文本/彩色 | 可读或 JSON | JSON | JSON，禁 debug，不泄密钥/堆栈 |
| 鉴权 | 可选/本地 token | 测试 token | 开启 | 必须开启 + 内部服务不暴露 |
| CORS | 本地允许列表 | 测试允许列表 | 显式允许列表 | 显式白名单 |
| 错误详情 | 可含内部提示（不含密钥） | 断言安全错误体 | 安全脱敏 | 仅安全错误体 |
| seed/reset | 允许合成数据 seed/reset | 测试前 fixture | 受控执行 | 禁止 seed/reset/清理脚本 |
| 容器 | 本地 compose profile | 测试容器 | prod-like compose | 同镜像 tag 多阶段构建、非 root |

生产安全闸门（任一失败禁止上线）：`APP_ENV=prod` 时禁止 mock LLM/embedding 与 debug；缺失/非法配置启动失败；日志与错误响应无密钥/堆栈/完整 prompt；非 root、`.dockerignore` 生效；migration 先备份后执行并有回滚/expand-contract 方案；SSE 经代理关闭缓冲；CORS 白名单；`/ready` 依赖检查通过；演练与测试报告齐全。

## 7. 企业级工程结构、分层与错误治理

### 7.1 分层与依赖规则

> 以下 Go 分层与目录自 `add-platform-architecture` 冻结并经过 `clarify-go-module-layering` 细化；`migrate-go-module-layout` 已完成整体迁移，现行代码落位 `internal/platform`、`internal/modules/{identity,im,audit}` 与 `internal/apps/{gateway,identityctl,migrate}`，`internal/gateway` 与旧 `transport/`/`gateway/middleware` 已删除。目录白名单与 legacy 例外均已清零，`go/test/architecture` 拒绝重建 `gateway/**` 或泛名目录；新增代码直接按目标结构落位。

- **三层结构**：
  - `internal/platform/<concern>`：跨服务通用基础设施（config/logging/apperror/response/httpx/requestcontext/requestid/middleware/database/cache/bloom/objectstore/httpclient/worker/resilience/metrics/tracing/websocket/redaction/identifier/clock/crypto/version/pagination/testsupport 等）；**不放业务**，不 import `modules/ apps/ cmd/`。
  - `internal/modules/<capability>`：中台能力域（identity、im、conversation、tool、rag、task、audit 及未来能力），内部按层组织 `handler/ service/ domain/ repository/`，可选适配目录 `token/ executor/ storage/ client/ adapter/`。
  - `internal/apps/<process>`：进程壳（gateway、migrate、identityctl、未来 toolservice/ragservice/taskworker），是唯一 composition root 与生命周期所有者；HTTP 进程使用 `{app,config,router}`，CLI/worker 使用 `{app,config}`（如需）。
- **Handler/API（协议层）**：仅做协议适配——解析/绑定请求与 DTO 基础校验、把请求 DTO 经显式 mapper 转换为一次 service 调用的输入、调用一个 service、提取/透传 `req_id/session_id/deadline/principal`、经 `platform/response` / `platform/apperror` 编码结果/错误（HTTP/SSE）；禁止业务分支、SQL/事务、直调模型 SDK、跨 service 编排。HTTP DTO 与显式 mapper 放 `handler/<resource>_dto.go`；模块错误映射固定放 `handler/errors.go`；鉴权协议适配与凭据解析放模块 `handler/` 的语义文件（如 `authentication.go`、`credentials.go`）；审计事件由 service 经本模块 domain 定义的审计端口记录，不放进 handler。成功响应只用 `platform/response`（`OK`/`Created`/`WriteJSON`/`WriteNoContent`），错误只用 `platform/apperror.WriteHTTP`，不建 handler 本地 `response.go` 或通用 `transport/` 目录。进程级 `/health`、`/ready` 探针 handler 归 `apps/<process>/router`，不放进业务模块 handler。
- **DTO / Domain / Repository model 分离**：HTTP DTO（`handler/*_dto.go`）、domain 模型（`domain/`）、DB row/GORM record（`repository/model/`）三者分离并各有显式 mapper；HTTP DTO 与 handler 不引用 `repository/model`/GORM record。可选字段用指针区分“缺省”与“零值”，空切片输出 `[]`，响应 DTO 不暴露密码哈希、内部 token 版本等非契约字段。校验分工：JSON 解码、未知字段拒绝、基础必填/绑定校验由 `platform/httpx.BindJSON` 负责，长度/格式/业务规则由 service/domain 负责，DTO 不承载领域规则。
- **Service/Application**：用例编排、事务边界、权限/护栏/预算、超时/取消/重试/降级、审计；依赖 domain 端口，不依赖协议对象、不写 SQL。
- **Domain**：实体/值对象/状态机/纯规则/领域错误/端口接口；仅标准库，不依赖框架、DB、IO。
- **Repository/Infrastructure**：本模块 SQL/事务辅助/驱动错误翻译、外部客户端与适配器；实现本模块 domain 端口；SQL 只在 repository，跨模块 `adapter/` 只做端口适配并调用本模块 repository，不直接持有 DB 客户端。`repository/model` 仅放 DB 行/GORM record/表名且仅由 repository 导入；domain 模型在 `domain/`，HTTP DTO 在 `handler/*_dto.go`，三者用显式 mapper 分隔。model 字段直接对应数据库列类型（`uuid.UUID`/`*uuid.UUID`、可空 `*string`、`platform/database.JSONB`、`platform/database.TextArray`），model/mapper 可使用 `google/uuid` 与 `platform/database` 标量类型，但不得向 domain/service/HTTP 泄漏；转换只在 repository mapper 进行，SQL 不写无意义的 `::text`/`::uuid`/`COALESCE`/`array_to_json` 翻译。
- **Platform**：只放跨服务基础设施与无业务小工具（见 §7.2 与 [go-engineering.md](standards/go-engineering.md) §2–§5）；不设 `go/pkg/`、顶层 `models/`/`model/`、`errors/`、`response/`、`middleware/`、`cache/`、`bloom/`、`common/`、`shared/`、`utils/`、`helpers/`、`misc/`。
- **Composition root**：Go `apps/<process>/app`（`cmd/<process>/main.go` 只处理 flags、信号与退出码）；Python `api/app.py` 的 `create_app()`。显式构造函数注入，禁止包级可变单例/隐式 service locator/import 时读环境变量或连 DB；不引入 DI 容器、装饰器或反射式模块扫描。模块通过只接收路由接口的注册方法暴露路由（如 `Register(gin.IRoutes)`），由 `apps/<process>/router` 显式调用。
- **依赖方向**：`handler → service → domain ← repository/infra`；domain 不 import service/api/infra；repository/infra 不 import handler。`apps/<service>/router` 只依赖模块暴露的路由注册接口、已构造中间件与进程级探针依赖，不 import repository、不碰 DB/业务 service。
- **跨模块规则**：禁止 import 其他模块的 repository/service/handler，禁止直接用其他模块 domain 实体做业务，禁止跨模块 JOIN。消费方在自己 `domain` 定义中性端口（只用 ID/基础类型/中性 DTO），提供方在 `adapter/` 实现；**唯一允许的跨模块 import 是提供方 adapter 引用消费方 `domain` 端口接口**（如 im 实现 identity 的 `ParticipantProvisioner`、audit adapter 实现业务模块的审计端口），并在 `apps/<service>/app` 注入，不得形成包循环。跨模块请求身份/作用域只走 `platform/requestcontext`（identity 写入中性字段 `app_id/principal_id/principal_type/scopes/participant_id`，其他模块只读），不 import 其他模块 handler/middleware；identity 鉴权协议适配归 `modules/identity/handler` 并写入 `platform/requestcontext`，验签/回查/scope/participant 与资源授权判定在 identity service/domain。审计事件由业务模块在自身 domain 定义审计端口由 `modules/audit/adapter` 实现，禁止业务模块直接 import audit service/handler 或自写 `audit_events` SQL。
- **Platform 依赖无环**：`apperror` 为叶子；`requestcontext/requestid/config/logging/redaction/identifier/clock/crypto/version/pagination` 不依赖 `httpx`/`middleware`；`middleware` 可依赖 `apperror/requestid/requestcontext/logging/redaction/response`；`httpx` 可依赖 `apperror/requestid/logging`；`response` 只依赖标准库，不 import Gin、`middleware`、`requestcontext` 与 `apperror`（错误体统一由 `apperror` 写）；`database` 不依赖 HTTP 层；`testsupport` 仅供测试导入，可依赖测试库与其他 `platform/*`（含 `httpx`/`cache`/`bloom`）。完整矩阵见 [go-engineering.md](standards/go-engineering.md) §2 与 change design。
- **数据边界**：DTO / domain model / DB row 分离并有显式 mapper；Python 不持有 Go 数据库连接；Go 优先由 gateway service 持有状态，避免 Python 与 gateway 循环同步调用；SQL 只在 repository。

### 7.2 目标目录结构（当前布局与预留归位）

本树是全仓库唯一完整目标目录说明；`README.md` 目录章节只列当前内容并链接本节。**当前已存在：`cmd/{gateway,identityctl,migrate}`、`internal/apps/{gateway/{app,router},identityctl/app,migrate/app}`、`internal/modules/{identity/{domain,service,repository,token,handler},im/{domain,repository,adapter},audit/adapter}`、`internal/platform/{apperror,config,database,httpx,logging,middleware,redaction,requestcontext,requestid,response,version}`、`migrations/gateway/`、`test/{architecture,integration,contract}/`；`internal/gateway` 已删除。** 其余目录为冻结的预留归位点，不提交空目录、不提前实现，首次落地由对应 OpenSpec change 创建。迁移落点见本节归属表、[migrate-go-module-layout/design.md](../openspec/changes/archive/2026-12-24-migrate-go-module-layout/design.md) 与 [naming-conventions.md](standards/naming-conventions.md) §2–§3。

```text
go/
  go.mod                              # module github.com/MrBigPorter/cairn/go（Go 模块根）
  cmd/                                # 仅 flags、信号、退出码；逻辑进 internal/apps
  ├── gateway/main.go                 # → apps/gateway/app
  ├── migrate/main.go                 # → apps/migrate/app
  ├── identityctl/main.go             # → apps/identityctl/app
  ├── toolservice/main.go             # 规划 I5
  ├── ragservice/main.go              # 规划 I7
  └── taskworker/main.go              # 预留 I8（需要独立 worker 时）
  internal/
  ├── platform/                       # 跨服务基础设施；不含业务，不 import modules/apps/cmd
  │   ├── apperror/                   # 错误类型、契约错误码、分类/包装、FromError、统一错误信封写出
  │   ├── response/                   # 成功响应：JSON、无内容、SSE/流式、响应头
  │   ├── httpx/                      # Gin 进程级配置、NewEngine、严格路由、BindJSON/校验、404/405
  │   ├── requestcontext/             # 跨模块唯一请求身份通道：req_id/session_id/deadline/中性 principal(app_id/principal_id/principal_type/scopes/participant_id)/trace
  │   ├── requestid/                  # 中性叶子包：仅存取请求关联 ID，不承载 principal/作用域
  │   ├── middleware/                 # 通用中间件：recover/request-id/logging/CORS/rate-limit/timeout/body-limit/readiness/幂等头解析
  │   ├── websocket/                  # 预留：WS upgrade/读写 deadline/ping-pong/连接生命周期（业务 hub 在 modules/im）
  │   ├── config/                     # Viper 局部实例加载、优先级、校验聚合、SecretValues
  │   ├── logging/                    # slog 初始化、request-scoped logger、字段约定
  │   ├── redaction/                  # 密钥/PII 脱敏
  │   ├── crypto/                     # 预留：安全随机、常量时间比较、HMAC/hash helper（JWT 在 identity/token）
  │   ├── identifier/                 # 预留：ID 生成
  │   ├── clock/                      # 预留：可注入时钟
  │   ├── version/                    # 版本信息
  │   ├── database/                   # 内部 pgxpool + GORM opener、事务/tx helper、SQLSTATE 分类、SchemaProbe、golang-migrate runner
  │   ├── cache/                      # 缓存端口：Get/Set/Delete/TTL/命名空间/singleflight/codec
  │   │   ├── memory/                 # 进程内实现（dev/test/可接受单实例场景）
  │   │   └── redis/                  # 预留（ADR 后置，当前不加依赖）
  │   ├── bloom/                      # 纯布隆过滤器：位图、双哈希、容量/误判率计算、Marshal/Unmarshal
  │   │   └── redis/                  # 预留：多实例共享适配
  │   ├── objectstore/                # 预留：对象存储端口 + S3/R2 适配
  │   ├── httpclient/                 # 预留：出站 HTTP 工厂、超时/deadline、request-id、内部头、响应上限、错误翻译
  │   ├── worker/                     # 预留：后台循环生命周期、WaitGroup、ticker、租约/心跳/退避原语
  │   ├── resilience/                 # 预留：重试/指数退避抖动/熔断/限流算法
  │   ├── metrics/                    # 预留：低基数指标注册与 /metrics 输出
  │   ├── tracing/                    # 预留：OTel 适配（后置）
  │   ├── pagination/                 # 预留：cursor/page 编解码与校验
  │   └── testsupport/                # 测试库、迁移、fixtures、HTTP/日志断言、fake cache/bloom
  ├── modules/                        # 中台能力域：按业务能力垂直切分
  │   ├── identity/                   # 平台身份与访问控制（B1）
  │   │   ├── domain/                 # 实体/枚举/领域错误/端口（含 ParticipantProvisioner），仅标准库
  │   │   ├── service/                # 换票、鉴权、provisioning、API Key 生命周期；事务边界
  │   │   ├── repository/             # GORM 模型/Raw SQL、事务内 upsert、mapper（pgx 仅平台层内部）
  │   │   │   └── model/              # 本模块 DB 行/GORM record（仅 repository 导入）
  │   │   ├── token/                  # JWT 签发/验签、kid 轮换，实现 domain.TokenIssuer
  │   │   ├── handler/                # 协议层：<resource>_handler.go（绑定/调用一个 service/写响应）、<resource>_dto.go（DTO+显式 mapper）、authentication.go/credentials.go（鉴权与凭据协议适配）、errors.go（模块错误映射）、路由注册入口；不设 transport/
  │   │   └── adapter/                # 预留：实现其他模块端口的进程内适配器
  │   ├── im/                         # IM 能力域（B2–B7）
  │   │   ├── domain/ service/ repository/{,model/} handler/  # handler 同 identity：<resource>_handler.go + <resource>_dto.go + errors.go，不设 transport/
  │   │   ├── adapter/                # 实现 identity 的 ParticipantProvisioner 端口
  │   │   └── client/                 # 预留：ICE/RTC 或外部系统适配器
  │   ├── conversation/               # 规划 I6：会话/消息/审批/转人工/流式对话
  │   │   ├── domain/ service/ repository/{,model/} handler/
  │   │   └── client/                 # agent（Python）/toolservice 出站客户端适配
  │   ├── tool/                       # 规划 I5：toolservice 能力域
  │   │   ├── domain/ service/ repository/{,model/} handler/
  │   │   ├── executor/               # 工具执行适配器
  │   │   └── client/                 # 业务系统适配器
  │   ├── rag/                        # 规划 I7/I7.5：ragservice 能力域
  │   │   ├── domain/ service/ repository/{,model/} handler/
  │   │   ├── storage/                # R2/资产适配（调用 platform/objectstore）
  │   │   └── client/
  │   ├── task/                       # 规划 I8：长任务状态机、worker、进度事件
  │   │   └── domain/ service/ repository/{,model/} handler/
  │   ├── audit/                      # 已落地 adapter（实现业务模块 domain 审计端口）；domain/service/repository/handler 按后续查询需求预留（各服务自有 audit_events 表）
  │   │   ├── domain/ service/ repository/{,model/} handler/（查询需要时）
  │   │   └── adapter/                # 实现业务模块 domain 定义的审计端口，经本模块 repository 写表
  │   └── <新能力>/                    # 先走 OpenSpec，再按同一模板新增
  └── apps/                           # 进程壳：唯一 composition root 与 HTTP 管线
      ├── gateway/
      │   ├── app/                    # Run、依赖装配、生命周期/优雅关闭、后台 worker 启停
      │   ├── config/                 # gateway 配置聚合与校验（不读全局环境）
      │   └── router/                 # gin.New、全局中间件顺序、路由组、模块路由注册接口装配、进程级 /health 与 /ready 探针 handler；不碰 DB/业务 service
      ├── migrate/                    # 迁移命令装配
      ├── identityctl/                # 运维 CLI 逻辑（create-app/issue-key 等）
      ├── toolservice/                # 规划 I5：{app,config,router}
      ├── ragservice/                 # 规划 I7：{app,config,router}
      └── taskworker/                 # 预留 I8：{app,config}
  migrations/                         # 每服务独立 DB 的 SQL 迁移（按数据拥有服务划分）
  ├── gateway/
  ├── toolservice/                    # 规划 I5
  └── ragservice/                     # 规划 I7
  test/
  ├── architecture/                   # 架构边界测试：目录归属（拒绝 gateway/**）、import 方向（跨模块仅 adapter→domain）、禁泛名目录（不设 transport/）、model 仅 repository 导入，无白名单/例外
  ├── integration/                    # 真实 PostgreSQL 17 / 完整链路
  └── contract/                       # contracts/*.json 契约
python/
  pyproject.toml
  src/cairn/
    api/{app.py,routers/,schemas/,dependencies.py,middleware.py,exception_handlers.py}
    services/{chat_service.py,tool_execution_service.py,rag_service.py,eval_service.py}
    domain/{message.py,tool.py,errors.py,ports.py,agent/,rag/}
    infrastructure/{config/,llm/,tools/,rag/,observability/}
    eval/{runner.py,cases/}
  tests/{unit,integration,contract,e2e,fakes}/
deploy/docker/    # {agent,gateway,toolservice,ragservice}.Dockerfile、compose*.yaml；不放业务代码
scripts/docs/     # 文档检查脚本（check-docs.sh）
scripts/ops/      # 运维/演练脚本（kebab-case）
scripts/smoke/    # 网关真实进程冒烟基线（run-gateway-smoke.sh；make smoke）
mock/             # OpenAI 兼容 mock 替身（I5 起实现，仅 dev/test，禁止 prod）
```

#### `internal/gateway/*` → 目标目录归属（`migrate-go-module-layout` 已完成）

> 下表记录已完成的迁移落点；原 `internal/gateway/` 整树已删除，`transport/` 与 `gateway/middleware` 不再存在，目录白名单清零。目标结构不设通用 `transport/` 目录，也不得重建 `internal/gateway`。

| 原位置（已删除的 `internal/gateway/` 下） | 现行位置 | 归属与拆分说明 |
|---|---|---|
| `domain/identity/` | `modules/identity/domain/` | 实体/值对象/领域错误/端口；迁移时清理 B1 路径基线例外 |
| `service/identity/` | `modules/identity/service/` | 换票、鉴权、provisioning 用例与事务边界 |
| `repository/identity/`（含 `model/`） | `modules/identity/repository/`（含 `model/`） | GORM 模型、SQL、事务与行映射；`model/` 仍仅 repository 导入 |
| `handler/identity/`（当前 `token_handler.go` 混含 DTO/映射） | `modules/identity/handler/` | 拆出 `token_handler.go`（绑定/调用 service/写响应）与 `token_dto.go`（DTO+显式 mapper） |
| `token/` | `modules/identity/token/` | JWT 签发/验签、`kid` 轮换，实现 domain 端口 |
| `middleware/authentication.go` 与自建请求身份 context | `modules/identity/handler/authentication.go` + `platform/requestcontext` | 协议适配归 identity handler，验签/回查/授权在 service/domain；身份只写入 `platform/requestcontext` 中性字段 |
| `transport/errors.go` | `modules/identity/handler/errors.go` + `platform/apperror`/`platform/httpx` 公共出口 | identity domain 错误 → `apperror` 的映射归模块 handler；5xx 安全日志与错误信封写出收口到公共出口 |
| `transport/credentials.go` | `modules/identity/handler/credentials.go` | 凭据来源（header/query/Authorization）协议校验；不把凭据解析留在通用 transport |
| `transport/audit.go` | `modules/identity/{domain,service}` + `modules/audit/adapter` | 审计事件由 service 经 domain 审计端口记录，由 audit adapter 实现；不放进 handler/transport |
| `handler/health_handler.go`（含测试） | `apps/gateway/router/health_handler.go`（含测试） | 进程级 `/health`、`/ready` 探针属进程壳，不放进业务模块 handler |
| `domain/im/`、`repository/im/`（含 `model/`） | `modules/im/{domain,repository}/` | 当前已有 domain/repository 的归属迁移 |
| `service/im/`、`handler/im/`（B2 后续） | `modules/im/{service,handler}/` | 后续新增按模块竖切落位，handler 遵守 `<resource>_handler.go` + `<resource>_dto.go` + `errors.go` 布局 |

上述迁移已完成，过渡路径全部删除；通用中间件保留在 `platform/middleware`，不保留 `gateway/middleware` 或 `transport/`。

### 7.3 统一错误治理

- 错误码与错误体单一来源：`docs/contracts.md` + `contracts/error-codes.json`（`{code,message,request_id,retryable,details?}`，`details` 不含内部实现细节）。
- 统一错误分类：请求校验、未鉴权/无权限、不存在、冲突/幂等冲突、负载过大、限流、预算超限、工具失败、上游超时/不可用、服务不可用、取消、内部错误。
- 分层翻译、panic/取消映射、对外脱敏与日志/响应分离的实现规则分别见 [go-engineering.md](standards/go-engineering.md) §3 与 [python-engineering.md](standards/python-engineering.md) §3；错误映射测试见 [testing-standards.md](standards/testing-standards.md) §3。

### 7.4 配置、上下文、中间件、migration、测试分层

- 请求上下文显式传递 `req_id/session_id/deadline/principal/trace`：Go 使用 `platform/requestcontext` 中的中性类型承载（`app_id/principal_id/principal_type/scopes/participant_id` 仅为中性值，不引入模块类型），经 `context.Context` 传递；Python 使用 `RequestContext`，日志可用 contextvar 辅助。identity 模块负责写入，其他模块只读 `platform/requestcontext`，不得 import 其他模块 handler/middleware/domain。`platform/requestid` 是只存取请求关联 ID 的中性叶子包，不承载 principal 或作用域，也不替代 `platform/requestcontext`。identity 鉴权协议适配已归 `modules/identity/handler`，不再使用自建请求身份 context。
- 配置在 `apps/<service>/config` 与 composition root 一次性加载为强类型对象并注入模块 Options，模块不读环境变量；Python 在 `create_app()` 注入。
- 中间件顺序固定并写入 design：Recovery → RequestID → AccessLog → CORS → RateLimit → Timeout → BodyLimit → ReadinessGate → auth → handler；仅由 `apps/<service>/router` 注册一次，鉴权中间件是 `modules/identity/handler` 的协议适配，通用中间件在 `platform/middleware`；JSON 解码拒绝未知字段；SSE 路由逐事件 flush 并在断开时取消上游。
- 缓存与布隆仅作加速，DB 是真相源：缓存不可用降级查 DB；布隆只做“肯定不存在”的负向判断，误判回源 DB，可从 DB 重建；均经端口注入，默认不引入 Redis；outbox 事件与状态同事务写库，由后台 worker 租约投递，不依赖内存 emit/MQ。
- migration 位于 `go/migrations/<service>/`，使用 golang-migrate 版本化 SQL + embed，由所属服务执行；迁移与运行时数据库角色分离；service 决定事务边界、repository 提供事务句柄；表所有权按模块登记到 [database.md](database.md) §1，跨模块禁止 JOIN/直读表；命名规则见 [naming-conventions.md](standards/naming-conventions.md) §5。
- 配置/中间件/SQL/日志的实现细则见 [go-engineering.md](standards/go-engineering.md)、[python-engineering.md](standards/python-engineering.md)；测试分层、替身、数据与门禁见 [testing-standards.md](standards/testing-standards.md) §1–§3、§7–§8；架构边界由 `go/test/architecture` 守护。

## 8. 文档体系与测试文档标准（规划）

文档随阶段代码一起交付，单一事实来源，其他文档只链接不复述。目标目录与职责：

```text
docs/
  README.md          # 文档门户、权威来源表、更新规则、演练日期索引（已建立，I5 补充演练索引）
  architecture.md    # 本文件：全局总纲、工程决策、服务边界/拓扑/数据流/失败边界/时序
  contracts.md       # 接口/SSE/请求头/错误码/兼容规则（事实来源）
  api.md             # 接口使用说明（通用约定、已实现接口清单与合成示例；非权威契约）
  bugs.md            # 缺陷与踩坑台账（逃逸 bug、评审阶段发现、反 flaky 记录；回灌落点）
  development.md     # 开发指南、make 目标、调试、分层落点、新增功能 checklist（I5）
  environment.md     # 环境矩阵、变量表、密钥规则、端口/卷、prod 安全闸门（I5）
  database.md        # 数据所有权、表/迁移/版本、索引矩阵、任务租约、可观测性、备份恢复与回退（已建立初版基线）
  operations.md      # 部署/启停/health/日志/指标/发布回滚/容量/故障目录/演练矩阵（I5）
  security.md        # 信任边界、鉴权、工具安全、注入、PII、容器、发布检查（I5）
  testing.md         # 测试指南与命令索引，规范本身引用 standards/testing-standards.md（I5）
  adr/               # 0000 技术栈基线（已建立）；0001 分工与单写者、0002 向量检索与 pgvector、0003 分层与错误、0004 OpenSpec 与核心优先（随阶段补充）
  runbooks/          # service-unavailable、upstream-timeout-sse-disconnect、migration-failed、
                     # postgres-backup-restore、rag-index-rebuild、embedding-version-switch-rollback、
                     # task-recovery-idempotent-replay、graceful-shutdown-and-crash-recovery、prod-safety-gate
  standards/naming-conventions.md  # 命名规范（目录/文件/服务/环境变量/迁移/文档）
  standards/language-conventions.md  # 语言规范（代码注释/标注/commit 英文；文档 zh-CN）
  standards/testing-standards.md   # 测试规范（分层、写法、对抗性反查清单、测试矩阵、数据、报告与门禁）
  standards/development-loop.md    # AI 编码闭环（六环节、风险分档、独立评审、证据表、回灌）
  standards/go-engineering.md      # Go 工程规范（启动/生命周期、中间件、响应、配置、SQL、日志、lint）
  standards/python-engineering.md  # Python 工程规范（分层、异步/取消/并发、错误、配置、类型、ruff）
  templates/test-report.md  # 固定 11 章报告模板（已建立）
  test-reports/README.md + YYYY-MM-DD-<change-id>.md
  changes/README.md  # 变更台账：活跃/归档 change 导航与关联（已建立）
  roadmap.md         # 路线图（I1–I4 旧实现与历史文档见 git tag i4-gateway）
```

- 单一来源（权威表同步维护在 [docs/README.md](README.md)）：技术栈→[adr/0000-tech-stack.md](adr/0000-tech-stack.md)；接口→`contracts.md`；环境变量→`environment.md`；表/migration/索引/版本/备份恢复→`database.md`；操作/故障→`operations.md`/`runbooks/`；测试规范→`standards/testing-standards.md`（`testing.md` 只做 I5 指南与命令索引）；架构/分层/目录→`architecture.md` + `standards/naming-conventions.md`；接口使用说明→`api.md`（权威仍是 `contracts.md` + `contracts/*.json`）；缺陷/踩坑台账→`bugs.md`；语言/Go/Python/AI 编码闭环→`standards/` 下对应文件；AI 操作红线→根目录 `CLAUDE.md`。冲突时以权威文档为准并在同一变更修正。
- 阶段落点：I5 建立门户/architecture/development/environment/operations 基础/security/testing/ADR、runbooks、扩展 `make docs-check`（`database.md` 与 `adr/0000-tech-stack.md` 已先建立基线，I5 起扩展）；I6 扩展 database/operations/environment/security/testing/runbook；I7 扩展 pgvector/版本代际相关 + architecture 时序 + ADR 0002；I7.5 扩展多格式/混合检索/R2/任务租约/索引观测与回退 runbook；I8 全栈部署/发布回滚/闸门/演练矩阵/事故流程/文档收尾。
- 文档即代码：与代码同一 change 更新；命令可跑；不写密钥/真实 PII/公司数据；示例用合成数据；OpenSpec 每个 change 的 `design.md`/`tasks.md` 必须列同步更新的文档。

### 8.1 测试文档与测试报告标准

1. 全局标准：测试分层、写法、对抗性反查清单、测试矩阵、数据与门禁以 [testing-standards.md](standards/testing-standards.md) 为唯一权威；`docs/testing.md`（I5）只提供指南、命令索引与报告模板入口，不复述规则。
2. 每阶段测试计划：写在 OpenSpec change 的 `design.md`“测试计划”与 `tasks.md`，不另建重复文档。
3. 每阶段测试报告：`docs/test-reports/YYYY-MM-DD-<change-id>.md`，I5–I8 各一份，I8 另有一份全链路回归与数据演练汇总；模板见 [templates/test-report.md](templates/test-report.md)，固定 11 章：基本信息、测试范围与依据、测试计划摘要、环境与配置、执行结果、需求-用例-结果追踪矩阵、四类场景与演练结果、缺陷与已知问题、质量指标（参考）、风险/结论/签署、附件与证据。报告只记录一次全量自动化运行；stats 块、失败项、用例表与未验证/评审/失败分栏规则见 [testing-standards.md](standards/testing-standards.md) §8.1。
4. 用例编号 `TC-<stage>-<capability>-<序号>`，测试代码标注 `Req` 与 `Type: positive|negative|adversarial|supplementary`；每个 Requirement/Scenario 至少映射 1 个用例，核心需求-场景覆盖 100%（不适用需写明原因）。报告用例表固定列与「每个顶层测试至少出现一次且只归入一个主用例或全仓回归表」的要求见 [testing-standards.md](standards/testing-standards.md) §8.1。
5. 测试数据只用合成 fixtures，固定、可重复、自清理；真实模型 smoke `RUN_REAL_LLM=1` 默认跳过并说明。
6. 缺陷等级 blocker/critical/major/minor；blocker/critical 未关闭不得完成阶段，major 需修复计划或用户确认接受。
7. 报告与代码同一变更提交，归档后不覆盖修改，更正追加勘误/新报告；`make docs-check` 校验报告章节、Requirement 覆盖、链接和脱敏模式。
8. 测试矩阵、动手前三问与跨层时序三问的模板、状态规则与门禁目标见 [testing-standards.md](standards/testing-standards.md) §6、§8；每个 change 的 `tasks.md` 必须按其要求内联 `### 测试矩阵`。
9. 完成定义、独立评审、证据表与逃逸 bug 回灌见 [development-loop.md](standards/development-loop.md)。

## 9. 测试策略与数据演练矩阵

测试策略摘要（完整规则在 [testing-standards.md](standards/testing-standards.md)）：每个 change 的 spec 必须覆盖**正面 / 反面 / 对抗 / 补充**四类场景，并在 `tasks.md` 用七维测试矩阵（正例/反例/并发/异常故障/生命周期/数据量/安全）索引验证；两类维度互补：

- 正面：主流程（工具并发回填、审批恢复、RAG 命中带引用、任务进度/恢复）。
- 反面：错误输入与下游失败安全降级（400/401/502/504、工具报错、部分失败、超时、断开、RAG 拒答、DB 无记录）。
- 对抗：prompt/文档注入、路径穿越、SSRF 内网地址、超大输入、畸形 SSE/tool_calls/参数、未知/重复工具、无限循环、重复幂等键并发、限流洪泛、伪造/过期审批 token、乱序事件、客户端中途断开。
- 补充：单元、服务间集成、契约、e2e、并发竞态（`go test -race`）、取消/超时、持久化与恢复、幂等、安全权限、性能/预算、可观测（req_id 贯通）、评测、协议兼容、回归。

测试层级、写法、数据与环境、反 flaky 规则见 [testing-standards.md](standards/testing-standards.md)；可执行命令目标：`make test`、`go test ./...`、`go test -race ./...`、`make e2e`、I7 `make test-rag`、I6 起 `make eval`、`make docs-check`（随 I5 起逐步落地）。

数据演练矩阵（步骤写入对应 runbook，演练结果写入测试报告）：

| 演练 | 阶段 | 命令/步骤（概要） | 预期结果 | 扩展边界 |
|---|---|---|---|---|
| migration 空库/增量/重复执行/失败恢复 | I5 起 | 空库执行 golang-migrate；从上一版本升级；重复执行；模拟失败后重试 | `schema_migrations` 正确、幂等、无半迁移状态、extensions/中文 text_config 存在、可回滚/前滚 | 在线 DDL/自动回滚后置 |
| PostgreSQL 备份/恢复 | I5/I6/I8 | `pg_dump`（版本匹配）→`pg_restore`→启动校验；对比业务数据 | 恢复后会话/审批/任务/工具索引一致；`/ready` 通过 | 自动定时备份/PITR/跨地域后置 |
| 重启/崩溃恢复 | I6/I8 | 流式/任务中 kill 进程→重启；检查状态机与恢复 | 未完成消息标记 interrupted/cancelled，可恢复重试；无重复副作用 | 多实例高可用后置 |
| 幂等重放 | I5–I8 | 相同 `Idempotency-Key` 重放（并发/串行） | 返回同一结果，无重复写入/工具副作用 | 分布式幂等存储后置 |
| 依赖不可用/损坏降级 | I6/I7 | 停 toolservice/DB、损坏索引/维度不匹配 | 结构化错误/降级，不崩；`/ready` 反映状态 | 熔断/自动切换后置 |
| 事务一致性 | I6 | 事务中途失败注入 | 消息/审计/审批无部分写入 | 分布式事务后置 |
| RAG 索引重建/维度不匹配 | I7/I7.5 | 删除索引/改维度→影子重建；查询 | 从原始文档重建成功；维度不匹配结构化报错/降级 | 多格式增量重建已纳入 I7.5 |
| pg_dump 备份/恢复 | I7/I7.5 | 备份→恢复→查询/引用 | 文档/版本/chunk/向量/资产引用一致可检索，引用正确 | PITR/跨地域后置 |
| embedding 代际切换/回退与旧代 GC | I7.5 | 影子重建→门禁校验→切活动指针；回退；保留 1 个旧代际后 GC | 覆盖率 100% 才可切换；回退后检索一致；旧索引延迟清理且不污染 HNSW | 按租户活动指针/多代际后置 |
| 合成数据 seed/reset/清理 | I6 起 | 非 prod 执行 seed/reset/cleanup；prod 尝试执行 | 非 prod 成功；prod 被拒绝且审计 | 脱敏生产数据管道后置 |
| 全栈容器故障 | I8 | 杀容器/断网/超时/优雅停机→重启 | 数据卷保留、服务按依赖恢复、任务恢复/重试、日志可追踪 | K8s 自愈后置 |

## 10. 细节扩展机制与后置扩展

- 核心实现时在边界留端口/接口：`LLMClient`、`ToolExecutor`/`ToolClient`、`ContextManager`、`SessionRepository`、`ApprovalStore`、`Retriever`、`TaskStore`、`Clock`、`IDGenerator`；I7/I7.5 增加 `EmbeddingClient`、`Reranker`、`VisionClient`、parser adapter、generation resolver 与存储定位字段，扩展时不重写循环。
- 每项扩展单独创建 OpenSpec change（如 `add-otel-tracing`、`add-multitenant-rag`），使用 `## MODIFIED`/`## ADDED Requirements`，完成并验证后用 `openspec archive` 合并进 `openspec/specs/`；核心验收测试必须继续通过。
- 扩展示例：I5 工具熔断/限流/插件；I6 LLM 摘要压缩/Redis session/多级审批/策略引擎/LLM-as-judge/OTel；I7.5 已纳入多格式/混合检索/rerank/版本代际/异步任务/R2；后续 PPTX/XLSX、ColPali/多模态向量、外部向量库 Qdrant、按租户活动指针/多代际、Langfuse 平台化；I8 分布式队列/多 worker/K8s。
- 后置清单（明确不在核心阶段做）：Redis、Celery/消息队列、Qdrant/Milvus 等外部向量库、SaaS 云解析默认化、ColPali/多模态向量、分布式队列、多租户/RBAC 平台、多 Agent、MCP、插件市场、LLM-as-judge 平台、OTel/Langfuse、Prometheus/Grafana、Loki/ELK、K8s/Helm、Secret Manager/KMS、自动定时备份/PITR/跨地域灾备、WAF/漏洞扫描、云 CI、pre-commit/CI、自适应限流/熔断、灰度发布平台。
- 技术栈与后置清单以 [ADR 0000](adr/0000-tech-stack.md) 为准；核心 I5–I8 完成并跑通端到端演示后，按后续需求选 2 个方向深挖。

## 11. 代码量级与验收

- I5 350–500 行源码、I6 400–600 行、I7 350–550 行、I7.5 约 600–900 行、I8 300–450 行；测试随功能增长。I1–I4 旧实现已删除，I5 起按分层结构从零实现（I4 契约作为兼容基线）。
- I5 起引入 Go PostgreSQL 17 + GORM（pgx 仅平台驱动实现）+ golang-migrate；I7 引入 pgvector，I7.5 引入 `pg_textsearch`、R2 SDK（`aws-sdk-go-v2`）、Infinity 模型服务与 Docling/OCR 依赖。
- 本轮（全局文档与 OpenSpec 规格）验证：`openspec validate --strict` 全部通过（5 个 change）；`openspec list`/`show` 可查看；全局总表每个核心环节都有归属阶段与 spec；每阶段 design/tasks 含分层映射、四类测试、文档与报告任务；`make docs-check`、`uv lock --check`、`git diff --check` 无问题。
