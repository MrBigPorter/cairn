# Proposal: add-minimal-rag

## Why

I6 之后对话、工具、审批与观测闭环已具备，但 Agent 还不能基于自有知识回答并给出可验证引用，回答质量与可追溯性缺失。全局核心链路要求最小 RAG：文档可上传、更新、删除、重建索引；PostgreSQL 17 + pgvector 存储与向量检索由 Go 唯一拥有，Python 负责切分、embedding 编排与引用组装，不直连数据库；检索具备来源元数据、相似度阈值与拒答、context 预算、租户过滤、文档注入防护，以及维度/模型/索引不匹配或依赖不可用时的结构化降级。

同时，知识库数据必须可维护、可观测、可回退：文档版本不可变，embedding 模型/维度与向量索引代际独立建模，支持局部文档更新与整体影子重建共存、原子切换、保留活动代际 + 1 个旧代际及回滚/GC，禁止混用不同模型/维度的向量。混合 BM25/rerank、多格式解析与 R2 资产/异步任务队列在 `add-multiformat-rag`（I7.5）扩展，本 change 只交付最小可演进基线。

## What Changes

- 新增 Go `cmd/ragservice` + `internal/apps/ragservice/{app,config,router}` + `internal/modules/rag/{handler,service,domain,repository}`：拥有独立 PostgreSQL 17 数据库 `cairn_ragservice`（自定义镜像，含 pgvector + pg_textsearch + 中文分词扩展；golang-migrate 版本化 SQL + embed；GORM v2 统一业务 SQL/事务（常规 CRUD 用模型；向量读写/事务/锁/批量 SQL 用同事务参数化 Raw/Exec/Clauses，pgvector-go 提供向量值支持；pgx 仅平台驱动/连接池细节））、不可变文档版本、chunk、embedding/vector index 代际注册表、独立代际向量表与归档表、活动指针、参数化向量检索、租户/状态过滤、`/health`/`/ready`、统一错误与指标/日志；`go/migrations/ragservice/`。
- Python 新增 `domain/rag`（切分、阈值/拒答、context 预算、引用组装、注入隔离规则、版本/模型元数据规则）与 `infrastructure/rag/`（embedding adapter：mock/openai，默认维度 1024 对应 BGE-M3；`RagServiceClient` 调 ragservice）；`RagService` 编排上传/局部更新/删除/检索/重建；可选接入对话工具 `search_knowledge` 与 `use_rag`。
- 网关新增 `/v1/rag/*` 代理路由、principal/tenant 透传、大小限制与内部鉴权；配置管理统一 Go Viper 局部实例与 Python pydantic-settings。
- 版本与重建：`rag_document_versions` 不可变；`rag_embedding_versions` 记录模型/revision/tokenizer/归一化/查询前缀/维度/度量/精度、pgvector 版本、HNSW 参数、构建代次与存储定位；每个代际独立向量表 `rag_embeddings_g<id>` 与归档表；局部更新只重嵌入该文档当前活动代际并切换活动版本指针；整体重建通过任务/同步批量创建新代际影子重建，门禁（覆盖率 100%、无待处理任务、离线评测通过）后在短事务内原子切换活动指针；支持代际回滚与保留 1 个旧代际后 GC；查询 fail-closed 校验模型 revision/维度一致。
- `deploy/docker`：自定义 PostgreSQL 17 镜像（`postgres:17` + pgvector + pg_textsearch + 中文分词，锁定 tag/digest，`shared_preload_libraries='pg_textsearch'`）；ragservice Dockerfile/compose（healthcheck、卷、仅内部网络）、`make test-rag`（testcontainers-go 同源镜像或 `TEST_DATABASE_URL`）。
- 文档/契约：`docs/contracts.md`、fixtures、`database.md`（版本表/代际/归档/索引矩阵/备份恢复/回退/GC）、`environment.md`、`architecture.md`（RAG 时序）、`operations.md`/`security.md`（文档注入、租户过滤）、ADR、runbook（PostgreSQL 备份恢复、embedding 版本切换与回滚、索引重建）、测试报告。
- 明确结构化降级：无证据拒答；embedding/DB 不可用、模型 revision/维度不匹配、代际不一致/索引缺失时返回统一可重试或服务错误，不静默错误检索；检索数据仅合成。
- 超出范围（由新 change `add-multiformat-rag` 承接）：PDF/DOCX/图片解析与内嵌图片/OCR/VLM、Cloudflare R2 资产存储、Postgres 任务表异步队列与租约、`pg_textsearch` BM25 + 向量混合检索 + RRF + reranker 降级、Infinity 模型服务；本 change 仍只处理 markdown/纯文本与向量召回。

## Capabilities

### New Capabilities

- `document-indexing`：文档上传/局部更新/删除/列表、切分、embedding、不可变版本与活动指针、事务化代际写入、幂等。
- `rag-retrieval`：向量检索、阈值与拒答、来源元数据、引用组装与 context 预算、租户过滤、文档注入防护、对话集成。
- `rag-versioning`：embedding/vector index 版本注册表、独立代际表与归档、局部更新与整体影子重建、切换门禁、代际回滚、保留 1 个旧代际与 GC、查询一致性、扩展定位。
- `rag-resilience`：依赖不可用/超时、模型/维度不匹配、代际/schema/索引缺失、备份恢复与重建/回退后的结构化行为与降级。

### Modified Capabilities

- 无（I4–I6 契约保持；RAG 为增量接口与可选对话开关）。

## Impact

- 代码：`go/cmd/ragservice`、`go/internal/apps/ragservice/*`、`go/internal/modules/rag/*`、`go/migrations/ragservice/*`、gateway 路由；Python `domain/rag/*`、`infrastructure/rag/*`、`services/rag_service.py`、chat 集成、eval 用例；compose/Makefile；自定义 PostgreSQL 17 镜像。
- 依赖：Go `pgx/v5`、`pgvector-go`、GORM v2、golang-migrate、Viper、testcontainers-go；Python 复用 httpx/pydantic-settings，默认 embedding 维度 1024（BGE-M3；mock 固定 1024 确定性向量），无重型向量库依赖。
- 契约：新增 `/v1/rag/documents*`、`/v1/rag/search`、`/v1/rag/reindex`、代际重建/切换/回滚管理接口与内部 ragservice 接口；错误使用现有错误码表，新增 `index_stale`/`model_mismatch` 等结构化 reason。
- 数据：仅合成文档；prod 禁止 mock embedding；DB 凭据仅环境注入，不入日志/镜像；独立 PostgreSQL 17 数据库，非破坏性，旧接口与库不变。
