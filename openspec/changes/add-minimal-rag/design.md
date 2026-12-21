# Design

## Context

- I5/I6 已提供 Go 分层基线、gateway/toolservice 独立 PostgreSQL 17 数据库与 Python 无状态计算服务；本 change 引入 `ragservice` 与 PostgreSQL 17 + pgvector 作为唯一向量存储，并把知识库文档、embedding 模型与向量索引纳入版本化治理。
- 规范来源：[proposal.md](proposal.md)、`specs/*/spec.md`、[docs/architecture.md](../../../docs/architecture.md)、[docs/contracts.md](../../../docs/contracts.md)、[docs/database.md](../../../docs/database.md)、[ADR 0000](../../../docs/adr/0000-tech-stack.md)。
- 硬约束：Go 拥有 `cairn_ragservice` schema 与全部写入/SQL；Python 不直连数据库；服务间禁止跨库 SQL；检索经契约；核心最小版；合成数据；依赖故障结构化降级；生产禁用 AutoMigrate；默认 embedding 维度 1024（BGE-M3）。

## Goals / Non-Goals

**Goals**

- 文档上传/局部更新/删除/列表/重建索引的完整数据生命周期、不可变版本与事务一致性。
- PostgreSQL 17 + pgvector 余弦 KNN、租户过滤、阈值与拒答、引用与 context 预算、文档注入防护、对话集成。
- `rag_embedding_versions` 注册表、独立代际向量表/归档表、局部更新与整体影子重建、切换门禁、代际回滚、保留活动代际 + 1 个旧代际与 GC。
- 模型 revision/维度/代际一致性校验与结构化降级；backup/restore、版本切换/回滚、reindex 演练。
- 契约、文档、runbook、四类测试与测试报告。

**Non-Goals**

- 不做 PDF/DOCX/图片解析、OCR/VLM、R2 资产存储、Postgres 异步任务队列/租约（由 `add-multiformat-rag` 引入）、BM25/混合检索/RRF/rerank、外部向量库/编排框架、分布式检索、完整多租户 RBAC。
- 不做真实数据/公司知识库；不做后台管理 UI；不做 per-tenant 活动指针或 knowledge release（仅在 schema/仓储 resolver 预留扩展点，不提前实现通用插件框架）。
- 不引入 ColPali/多模态向量；不引入 Redis/Celery；不做真实模型质量调优（评测固定 mock/合成用例，真实模型 smoke 可选不计入门禁）。

## Decisions

### D1 服务拆分与目录/分层映射

新增独立 Go 服务 `ragservice`，避免“gateway→Python→回调 gateway”循环：外部调用链 **gateway → Python（切分/embedding/引用编排）→ ragservice（PostgreSQL/pgvector 唯一拥有者）**；gateway 只做鉴权/tenant 透传/转发。Python 通过 `RagServiceClient` 调用 ragservice，不直接连接数据库。

```text
go/cmd/ragservice/main.go                         # 进程入口：flags/信号/退出码
go/internal/apps/ragservice/{app,config,router}/  # composition root（Viper 配置→logger→GORM 连接池（内部 pgxpool）→golang-migrate/schema 校验→generation resolver→repositories→service→handler）、配置、/health /ready 与路由注册
go/internal/modules/rag/
  handler/rag_handler.go admin_handler.go rag_dto.go
                                                   # /internal/v1/rag/{documents,search,embedding-versions,reindex}；内部令牌、body 限制、严格 JSON（/health、/ready 由 router 提供）
  service/rag_service.go version_service.go       # 用例：局部索引/更新/删除/列表、检索元数据校验、代际构建进度/门禁/切换/回滚/GC 触发
  domain/document.go version.go embedding_version.go chunk.go search.go errors.go ports.go
                                                   # 实体、不可变版本规则、模型元数据/维度/代际规则、状态机、端口（GORM repository、GenerationResolver、Clock）
  repository/
    document_repository.go version_repository.go chunk_repository.go search_repository.go
    embedding_version_repository.go health_repository.go transaction.go mappers.go
                                                   # GORM v2 模型与同事务参数化 Raw/Exec/Clauses（含向量/复杂 SQL/锁/批量）；WithinTransaction/FromContext；SQLSTATE 翻译；row↔domain
    generation_resolver.go                        # 根据活动代际注册表解析真实的 rag_embeddings_g<id>/归档表名（白名单校验，不拼接不可信输入）
  generation/                                      # 代际表构建/影子重建/切换/GC 辅助（DDL 预建，运行时无 DDL）
go/migrations/ragservice/
  0001_create_rag_schema.sql                       # 文档/版本/chunk/embedding 版本注册表/meta/索引
  0002_create_generation_tables.sql                # 预建初始活动代际向量表与归档表、HNSW/btree 索引
go/internal/platform/
  database/postgres.go                             # GORM 连接池（内部 pgxpool）、ping、golang-migrate embed runner、schema/扩展校验
  config/ logging/ apperror/ middleware/ ...       # 复用 I5 平台能力
go/test/integration/rag_index_test.go              # testcontainers-go 自定义 PostgreSQL 17（或 TEST_DATABASE_URL）集成测试
deploy/docker/postgres.Dockerfile                  # 自定义 PostgreSQL 17 镜像（pgvector + pg_textsearch + 中文分词，锁版本/digest）
deploy/docker/                                     # ragservice.Dockerfile、compose（I7 扩展）
```

```text
python/src/cairn/
  api/routers/rag_router.py           # 外部经 gateway 的 /v1/rag/* 路由，只解析 DTO/调用 RagService
  api/schemas/rag_schema.py
  services/rag_service.py             # 编排：校验→切分→embedding（批量/重试/预算）→RagServiceClient 写入；检索→阈值→budget→引用；重建/版本切换编排
  services/chat_service.py            # 集成 use_rag / search_knowledge 工具与引用输出校验
  domain/rag/
    chunking.py                       # markdown 标题/段落切分、overlap、偏移、hash；纯函数
    retrieval.py                      # 阈值过滤/去重/排序、context 裁剪、引用构建、拒答判定、引用合法性校验；纯函数
    embedding.py                      # EmbeddingClient 端口、向量维度/NaN 校验、EmbeddingModelMetadata（model/revision/normalization/query_prefix/dimension）
    ports.py                          # EmbeddingClient / RagServiceClient / Clock
  infrastructure/rag/
    mock_embedder.py                  # dev/test 确定性词袋哈希 embedding（L2 归一化、固定 1024 维）
    openai_embedder.py                # OpenAI-compatible embeddings adapter（httpx、超时/重试/脱敏日志、查询/文档前缀规则）
    rag_service_client.py             # 调 ragservice 内部 API：超时/deadline、错误翻译、内部令牌、模型元数据透传
  infrastructure/config/settings.py   # pydantic-settings：EMBEDDING_MODE/MODEL/REVISION/DIMENSION、RAG_* 配置与 prod 校验
python/src/cairn/eval/cases/rag_cases.json  # RAG 评测用例（合成文档/问题/断言）
python/tests/{unit,integration,contract,e2e}/  # 单测 fake、真实 ragservice+PostgreSQL 集成由 make test-rag 标记、契约、端到端
```

**分层规则**：Python domain/rag 纯函数不 import fastapi/httpx；embedding/http 只在 infrastructure；gateway 新增 `rag_handler.go` 代理只做透明转发与 header/tenant 覆盖；Go ragservice handler 不写 SQL，事务边界在 service，repository 提供 `WithTx`。模型、解析器、reranker、VLM 端口与代际 resolver/storage locator 为 I7.5 预留。

### D2 PostgreSQL 17 + pgvector schema 与迁移

- 镜像：自定义 `deploy/docker/postgres.Dockerfile`，基于 `postgres:17`（精确补丁 tag/digest 在实现首日锁定并记录于 `environment.md`），包含 pgvector、`pg_textsearch`、中文分词扩展（zhparser/pg_jieba 候选在 I7.5 基准后锁定；本 change 迁移先校验 `vector`，I7.5 增补 `pg_textsearch`/`text_config`）；`shared_preload_libraries='pg_textsearch'`；compose 与 testcontainers-go 测试同源镜像，支持 `TEST_DATABASE_URL`。
- 数据库/角色：独立 `cairn_ragservice` 数据库与 `go/migrations/ragservice/`；迁移角色拥有 DDL，运行时角色仅 DML；启动前 `golang-migrate`（embed SQL，`schema_migrations`）校验版本与必需扩展，不兼容或 dirty fail-fast；生产禁止 AutoMigrate。
- ORM 边界：GORM v2 是唯一业务 SQL/事务 API：文档/版本/注册表常规 CRUD 用模型，向量读写、KNN、锁、批量插入与复杂事务用同一 GORM 事务内参数化 Raw/Exec/Clauses（`github.com/pgvector/pgvector-go` 仅提供向量值/驱动支持）；pgx 仅作为 `internal/platform/database` 的连接池/驱动实现细节。所有 SQL 参数化并携带 `ctx`/deadline；`statement_timeout`/`lock_timeout` 在连接池固定。
- 标识/时间/JSON：应用生成带前缀 ID 或 UUIDv7（沿用约定）；时间 `TIMESTAMPTZ` 存 UTC；JSONB 只存明确 schema 的元数据（bbox/结构元数据在 I7.5 扩展）。

**核心表（逻辑，具体类型在 migration 固定）**

- `rag_documents(id PK, tenant_id, principal_id, title, source, status CHECK('active','deleted'), active_version_id UUID/ID REFERENCES rag_document_versions, created_at, updated_at)`；局部唯一索引保证 `(tenant_id, source)` 活动文档不重复（同源同 hash 幂等由 service 处理）；索引 `(tenant_id, status, updated_at DESC)`。
- `rag_document_versions(id PK, document_id REFERENCES rag_documents, tenant_id, version_no, content_hash, content TEXT, title, source, parser_version, chunking_version, pipeline_version, status CHECK('active','archived','deleted'), created_at, archived_at)`；**不可变行**：内容/解析/切分字段写入后不得 UPDATE；唯一 `uq_rag_document_versions_doc_no (document_id, version_no)`；每文档仅一个活动版本通过 `active_version_id` 指针 + `uq_rag_document_versions_active ON rag_document_versions(document_id) WHERE status='active'`（或等价约束）保证；不绑定 embedding 模型。
- `rag_chunks(id PK, document_version_id REFERENCES rag_document_versions, tenant_id, chunk_index, heading, content, start_offset, end_offset, token_estimate, structure_meta JSONB, created_at)`；唯一 `uq_rag_chunks_version_index (document_version_id, chunk_index)`；索引 `(tenant_id, document_version_id, chunk_index)`、FK 索引。chunk 属于不可变文档版本，不随 embedding 代际变化而改写；I7.5 扩展 `modality/page_no/bbox/asset_id`。
- `rag_embedding_versions(id PK, model_key, model_revision, weights_checksum, tokenizer, normalization, query_prefix, document_prefix, dimension INTEGER CHECK(dimension > 0), distance_metric CHECK('cosine'), precision, pgvector_version, hnsw_m, hnsw_ef_construction, build_generation, source_embedding_version_id, storage_table, archive_table, status CHECK('building','active','retired','archived'), eval_report_ref, created_by, created_at, activated_at, retired_at, archived_at)`；`storage_table`/`archive_table` 指向 migration 预建的白名单表；活动代际唯一 partial unique `uq_rag_embedding_versions_active ON rag_embedding_versions((true)) WHERE status='active'`（MVP 单一全局活动代际）；`(model_key, model_revision, dimension, normalization, query_prefix, document_prefix, hnsw_m, hnsw_ef_construction)` 用于创建新代际去重/校验。
- `rag_embeddings_g<N>(chunk_id PK REFERENCES rag_chunks, document_version_id, tenant_id, embedding vector(1024) NOT NULL, model_key, model_revision, created_at)`：每代际独立表，维度在建表时固定（默认 1024，BGE-M3）；仅存放当前活动文档版本的 chunk 向量；独立 HNSW `USING hnsw (embedding vector_cosine_ops) WITH (m=16, ef_construction=64)`；索引 `(tenant_id, document_version_id)`、FK 索引；建立/切换后 `ANALYZE`。归档表 `rag_embeddings_archive_g<N>` 同结构但无 HNSW，存放旧文档版本/回退窗口内向量以支持同一代际内局部回退，避免污染活动 HNSW。
- `rag_index_meta(key PK, value, updated_at)`：记录 `schema_version`、活动 embedding_version id、默认维度、最近评测/切换/GC 摘要等只读快照；由 service 在事务内与代际指针同步维护。
- 代际表名由迁移预建且只能由 `EmbeddingVersion` 注册表白名单解析；运行时角色无 DDL，**创建新代际表通过版本化 migration/受控运维流程**（最小版预建若干代际槽位/由 migration 扩展，详细步骤见 runbook）；不在业务请求中动态 `CREATE TABLE`。
- 维度变更/模型变更：默认维度 1024（BGE-M3），不保留旧默认维度与维度占位替换；任何维度或模型 revision 变化必须创建新 `rag_embedding_versions` + 独立新表（新维度 migration 预建），走影子重建/切换/回滚，不原地改列。

### D3 接口契约（最终写入 `docs/contracts.md` 与 fixtures）

**外部（经 gateway → Python）**，均要求外部认证，gateway 生成/覆盖 `X-Principal-Id`、`X-Tenant-Id`（默认租户 `default` 或 principal 映射），`X-Request-Id`/`X-Deadline` 透传：

- `POST /v1/rag/documents` body `{"title","source?","content","id?","tenant_id?"}`（tenant 仅受信内部/管理员覆盖，普通用户忽略或拒绝）→ `201 {"document_id","version","version_no","chunk_count","content_hash","status":"active","embedding_version_id","embedding_model","embedding_dimension"}`（同 `(tenant,source,hash)` 活动文档存在时返回 `200` 相同信息幂等）。
- `PUT /v1/rag/documents/{id}` body `{"title?","source?","content","expected_version?"}` → `200` 同上（局部更新：不可变新版本 + 旧版本归档 + 仅重嵌入该文档到当前活动代际）；不存在/越权 404/403；`expected_version` 冲突 409；活动代际未就绪/不匹配 503/`model_mismatch`。
- `DELETE /v1/rag/documents/{id}` → `200 {"document_id","status":"deleted"}`；tombstone 使检索立即不可见，重复删除幂等；不存在 404。
- `GET /v1/rag/documents?limit=&cursor=` → 当前 tenant 活动文档元数据（不含原文/chunk），含 `version_no`/`embedding_version_id`。
- `POST /v1/rag/search` body `{"query","top_k?","threshold?","document_ids?"}` → `200 {"hits":[{document_id,document_version_id,version_no,chunk_index,heading,content,similarity,embedding_version_id}], "refused":bool, "reason":"ok"|"no_documents"|"below_threshold"|"index_stale"|"model_mismatch"}`；`query` 空/超长、`top_k`/`threshold` 越界 `400 INVALID_REQUEST`。
- `POST /v1/rag/reindex`（仅 `RAG_ADMIN_PRINCIPALS` 或内部运维，prod 必须显式配置）body `{"tenant_id?","mode":"local_rebuild"|"new_generation","target_embedding":{model/revision/dimension/...}?}` → 局部重建返回 `{"document_ids?:[...], "total":n,"updated":n,"failed":[{document_id,error_code}]}`；新代际影子重建返回 `202` 或同步完成摘要（最小版本地/测试可同步批量，生产语义为可续跑/可查询进度）含 `generation_id/status/coverage`。普通 principal `403 FORBIDDEN`。
- 代际管理（仅管理员/内部）：`GET /v1/rag/embedding-versions`、`POST /v1/rag/embedding-versions`（创建 building 代际/预检迁移，body 模型元数据）、`POST /v1/rag/embedding-versions/{id}/build`（触发影子重建/续跑）、`POST /v1/rag/embedding-versions/{id}/activate`（检查门禁后原子切换）、`POST /v1/rag/embedding-versions/{id}/rollback`（切回保留的旧代际）、`DELETE /v1/rag/embedding-versions/{id}`（仅 retired/archived 且过保留窗口的 GC）；所有操作写审计事件。
- 对话：`POST /v1/sessions/{id}/messages` 与 `/v1/chat` 增加可选 `"use_rag": true`（Python 内部请求接收 `rag_enabled` 与 `tenant_id`）以及受控工具 `search_knowledge({"query"})`；`use_rag=true` 时系统提示追加 RAG 规则并注入工具；命中作为不可信工具结果回填并附引用标记，最终消息 metadata 附带 `citations:[{document_id,document_version_id,title,source,chunk_index}]`。检索失败（依赖/代际/维度不匹配）时 `rag_enabled` fail-closed 返回对应错误，不静默忽略；无命中要求固定拒答文案。
- **内部 ragservice API**（仅内网 + `X-Internal-Token`；统一 envelope）：
  - `PUT /internal/v1/rag/documents/{id}` body `{tenant_id, principal_id, title, source, content, content_hash, embedding_version_id, expected_version?, document_version:{version_no, parser_version, chunking_version, pipeline_version}, chunks:[{chunk_index, heading, content, start_offset, end_offset, token_estimate, structure_meta?, embedding:[...]}]}` → `200 {document_id, document_version_id, version_no, chunk_count, status, embedding_version_id}`；同内容哈希同模型幂等；维度/向量非法 400；模型元数据与活动代际不匹配 fail-closed。
  - `GET /internal/v1/rag/documents?tenant_id=&include_content=true|false` → 文档列表（重建取原文/当前不可变版本）。
  - `DELETE /internal/v1/rag/documents/{id}?tenant_id=` → 幂等 tombstone/归档清理意图。
  - `POST /internal/v1/rag/search` body `{tenant_id, query_embedding:[...], embedding_version_id, model_key, model_revision, dimension, top_k, document_ids?}` → `{hits:[...], stale_documents:n, embedding_version_id}`；服务端校验活动代际的 model_key/revision/dimension/前缀元数据，不匹配 fail-closed 返回 `model_mismatch`/`index_stale`。
  - 版本管理内部接口：`POST /internal/v1/rag/embedding-versions` 创建/登记，`POST .../{id}/chunks` 批量写入代际向量（影子重建续跑、幂等按 chunk/代际去重），`GET .../{id}` 覆盖率/进度，`POST .../{id}/activate`、`POST .../{id}/rollback`、`POST .../{id}/gc`；写入/切换/回滚/GC 写审计事件。
  - `GET /health`、`GET /ready`（PostgreSQL ping + schema 版本/扩展 + 活动代际表/索引存在 + 配置模型与活动代际一致性，失败 503 安全原因）。

### D4 Python 切分、embedding、检索规则

- **切分** `chunking.py`：按 markdown 标题（#）分层得到 `heading` 路径，再按段落/行聚合到 `RAG_CHUNK_MAX_CHARS`（默认 800）与 overlap `RAG_CHUNK_OVERLAP_CHARS`（默认 100）；空/仅空白跳过；保留 `start_offset/end_offset`；`token_estimate = ceil(len(chars)/4)`；文档最多 `RAG_MAX_CHUNKS_PER_DOC`（默认 200）否则 `413 PAYLOAD_TOO_LARGE`；`content_hash = sha256(utf8(content))`。切分版本记录在 `rag_document_versions.chunking_version`，切分算法/参数变化必须产生新 `chunking_version` 并走整体新代际重建。
- **Embedding 端口**：`EmbeddingClient.embed(texts: list[str], *, purpose: "query"|"document") -> (vectors, metadata)`；元数据含 model_key、model_revision、dimension、normalization、query_prefix/document_prefix；默认 `EMBEDDING_MODEL=bge-m3`、`EMBEDDING_DIMENSION=1024`、`EMBEDDING_NORMALIZATION=l2`、查询/文档前缀按配置（默认空，改前缀即新 embedding_version）。批量 `RAG_EMBED_BATCH_SIZE`（默认 32）；每批超时 `EMBEDDING_TIMEOUT`，超时/连接失败/429/5xx 最多 `EMBEDDING_MAX_RETRIES`（默认 2）指数退避且受剩余 deadline 约束；4xx 不重试；校验返回数量/维度/有限值；mock 用确定性词袋哈希（sha256 取桶/符号、累计、L2 归一化、固定 `EMBEDDING_DIMENSION` 维，默认 1024），仅 dev/test，prod 禁止 `EMBEDDING_MODE=mock`。检索查询向量必须使用活动代际记录的相同 revision/前缀/归一化/维度生成。
- **检索阈值与拒答** `retrieval.py`：`threshold` 请求值优先，否则 `RAG_SIMILARITY_THRESHOLD`（默认 0.35，mock 可配置）；过滤 `similarity >= threshold`；按相似度排序，同文档最多 `RAG_MAX_CHUNKS_PER_DOC_RESULT` = 3 个 chunk；若 ragservice 返回 `index_stale`/`model_mismatch` → `reason=index_stale` 或结构化错误；无文档 → `no_documents`；有候选全低于阈值 → `below_threshold`；否则 `ok`。
- **Context 预算与引用**：按相似度顺序累加 chunk `token_estimate + 引用开销` 直到 `RAG_CONTEXT_TOKEN_BUDGET`（默认 1500，不超总上下文预算剩余）；片段用 `<document untrusted="true" source="...">...</document>` 包裹；引用 id `[doc:{document_id}#v:{version_no}#chunk:{chunk_index}]`；输出校验真实存在于本次命中白名单，移除伪造引用并记安全事件；校验失败可重试 1 次，仍失败返回安全错误或去除非法引用并在 metadata 记录。
- **对话集成**：`use_rag=true` 注入 RAG 规则与 `search_knowledge` 工具（复用现有循环/工具上限/预算）；基础设施/版本错误 fail-closed 终止回合返回结构化错误；无命中工具返回结构化 `refused`，模型输出固定拒答“根据现有文档无法回答该问题”。

### D5 版本生命周期、切换、回滚与 GC

1. **注册与创建**：新模型 key/revision、tokenizer/归一化/查询前缀、维度、HNSW 参数或切分版本变化 → 管理员创建新 `rag_embedding_versions` 行（`status=building`），记录全部元数据、评测报告引用与预建目标表名 `rag_embeddings_g<id>`/归档表；旧活动代际继续服务查询。
2. **影子重建**：对新代际按当前活动文档版本批量嵌入并写入独立代际表（幂等按 `(chunk_id)`，支持分批/续跑/暂停/进度/覆盖率；本 change 无队列，采用可续跑同步批处理 + 管理接口，I7.5 迁移到 Postgres 租约任务表），先 `CREATE INDEX CONCURRENTLY` 建 HNSW 并 `ANALYZE`；重建期间局部文档更新继续写当前活动代际，同时把该文档版本标记为待写入新代际，保证切前补齐。
3. **切换门禁**：新代际对全部活动文档版本 chunk 覆盖率 100%、无待处理/失败任务、`EXPLAIN` 索引可用、离线评测通过（评测报告引用非空且通过）；在短事务内锁注册表/`rag_index_meta` 行，原子更新旧 `active`→`retired`、新 `building`→`active`、`rag_index_meta` 指针并写审计事件。门禁失败保持旧代际 active 并返回结构化错误。
4. **查询一致性**：检索只解析唯一 active 代际；请求携带的模型元数据（model_key/revision/dimension/前缀/归一化）与注册表不一致 → `model_mismatch` fail-closed；禁止用旧查询向量查新索引或反之；混合版本/维度向量永不混表。
5. **回滚**：代际回滚通过管理接口在新的短事务内把 active 指针切回仍在保留窗口内的旧代际（状态 `retired`→`active`，当前 `active`→`retired`），要求旧代际查询模型端点/revision 仍可用；若旧代际已 GC 则拒绝并提示需重新嵌入/重建。文档级回退（同一代际内）通过重新激活旧 `rag_document_versions` 并从归档表恢复/重嵌入其向量到活动代际完成，不跨代复用向量。
6. **保留与 GC**：始终只允许 1 个 active；默认保留 active + **1 个旧代际**（`retired`）。超出保留窗口（由配置/runbook 定义，至少覆盖最后一次已知良好切换与回滚窗口）的 `retired`/`archived` 代际可 GC：删除其 HNSW 索引/向量表/归档表中的对应数据并标记 `archived`→清理完成，操作前核对无活动/回退引用并写审计；GC 只删除数据，不动态 DROP 表（表结构保留到后续 migration 清理）；删除文档/版本的不可变行保留审计与引用窗口，向量归档数据按引用窗口清理。
7. **可观测与审计**：指标记录活动 embedding_version/model/revision/dimension、各代际覆盖率、陈旧 chunk 数、构建耗时/失败/续跑次数、版本不匹配拒绝次数、切换/回滚/GC 次数、每版本检索延迟/命中（低基数，不标 tenant/doc）；审计事件记录创建/构建/切换/回滚/GC/删除；`/ready` 暴露活动代际表/索引与配置一致性安全状态。

### D6 错误映射、日志脱敏、环境与安全闸门

| 场景 | 层/错误 | HTTP/SSE | 日志 |
|---|---|---|---|
| 非法文档/查询/top_k/维度请求 | Validation → `INVALID_REQUEST` | 400 | warn，无正文 |
| 超大小/chunk 数超限 | `PAYLOAD_TOO_LARGE` | 413 | warn，含大小 |
| 未认证/内部令牌错/无权 reindex/越权文档 | `UNAUTHORIZED`/`FORBIDDEN`/`NOT_FOUND` | 401/403/404 | warn，不含凭据 |
| 版本/幂等/并发更新冲突 | `CONFLICT` | 409 | warn |
| 模型/维度与活动代际不匹配、索引陈旧 | `SERVICE_UNAVAILABLE` 或结构化 `reason=model_mismatch/index_stale` | 503 | error 含安全原因/代际 ID |
| embedding 4xx | `UPSTREAM_UNAVAILABLE` | 502 | error 含 status/attempt |
| embedding 超时/连接失败/429/5xx（重试后） | `UPSTREAM_TIMEOUT`/`UPSTREAM_UNAVAILABLE` | 504/502 | error |
| PostgreSQL 不可用/schema 缺失/代际表或索引缺失 | `SERVICE_UNAVAILABLE` | 503 | error 含安全原因；`/ready` 503 |
| PostgreSQL 约束冲突/无记录 | `CONFLICT`/`NOT_FOUND` | 409/404 | warn |
| 未知/panic | `INTERNAL_ERROR` | 500 | 内部堆栈仅日志 |

- 环境变量（权威表在根 `.env.example` 与 `docs/environment.md`，Go 用 Viper `viper.New()` + 显式 `BindEnv`，Python 用 pydantic-settings）：`RAG_SERVICE_DATABASE_URL`（DSN，secret，仅 ragservice）、`RAG_MAX_CONNECTIONS`、`EMBEDDING_MODE=mock|openai`、`EMBEDDING_MODEL=bge-m3`、`EMBEDDING_MODEL_REVISION`、`EMBEDDING_DIMENSION=1024`、`EMBEDDING_NORMALIZATION=l2`、`EMBEDDING_QUERY_PREFIX`、`EMBEDDING_DOCUMENT_PREFIX`、`EMBEDDING_BASE_URL`、`EMBEDDING_API_KEY`(secret)、`EMBEDDING_TIMEOUT`、`EMBEDDING_MAX_RETRIES`、`RAG_CHUNK_MAX_CHARS`、`RAG_CHUNK_OVERLAP_CHARS`、`RAG_MAX_CHUNKS_PER_DOC`、`RAG_MAX_TOP_K`、`RAG_DEFAULT_TOP_K`、`RAG_SIMILARITY_THRESHOLD`、`RAG_CONTEXT_TOKEN_BUDGET`、`RAG_MAX_DOCUMENT_BYTES`、`RAG_SERVICE_BASE_URL`、`RAG_ADMIN_PRINCIPALS`、`RAG_EMBEDDING_VERSION_RETENTION`（默认 1 个旧代际）；不设静默降级开关（fail-closed）。
- `APP_ENV=prod`：`EMBEDDING_MODE != mock`（prod 拒绝 mock 启动）、`RAG_SERVICE_DATABASE_URL`/`EMBEDDING_API_KEY`/`INTERNAL_TOKEN` 必填、`RAG_ADMIN_PRINCIPALS` 必须显式配置且不含 `*`、日志 JSON、错误不泄露 DSN/堆栈/文档原文/向量、PostgreSQL 仅内网不映射宿主端口（dev compose 映射本地端口带非默认密码，`.env` 不入镜像）；Go/Python 对未知 JSON 字段拒绝解码。`/ready` 检查 PostgreSQL 连接、扩展、schema 版本、活动代际表/索引存在、`rag_index_meta` 与配置模型/维度一致；`/metrics` 记录低基数指标（请求数/耗时/检索命中数/embedding 错误数/版本切换/GC，不标 tenant/doc）。
- Compose：自定义 PostgreSQL 17 镜像（`POSTGRES_PASSWORD` 来自 env、卷 `pgdata`、healthcheck `pg_isready`、初始化 `cairn_ragservice` 库与迁移角色/运行时角色）、`ragservice`（migration 启动/校验、internal network、healthcheck）、Python `RAG_SERVICE_BASE_URL` 指向 ragservice；`make test-rag` 使用 testcontainers-go 同源镜像（或 `TEST_DATABASE_URL`）跑 Go/Python 集成与端到端 RAG 用例；缺 Docker/测试库时显式失败。
- 文档落点：扩展 `docs/database.md`（文档/版本/chunk/embedding 版本注册表/代际/归档表结构、索引矩阵、版本切换/回退/GC、备份恢复/演练）、`environment.md`、`architecture.md`（RAG 上传/检索/局部更新/影子重建/切换/回滚时序、单写者）、`operations.md`（test-rag、ready、容量、故障目录、告警阈值）、`security.md`（文档注入、tenant、SSRF/外部 URL 不抓取）、`testing.md`（rag 命令/容器）、`development.md`、ADR 0002（PostgreSQL 17 + pgvector 版本化 RAG）、runbooks `postgres-backup-restore.md`、`rag-index-rebuild.md`、`embedding-version-switch-rollback.md`、更新 contracts/fixtures、roadmap、README；产出测试报告。

## Risks / Trade-offs

- [跨 Python/Go 边界产生半写数据] → 事务化存储 + 完整请求才写 + 幂等 hash + 不可变版本；embedding 失败不发写入；测试故障注入。
- [整体重建期间局部更新丢失/陈旧] → 活动代际继续写入，重建代际记录待补文档/版本并支持续跑；切换门禁覆盖率 100%；并发测试覆盖。
- [代际表动态 DDL 风险] → 运行时角色无 DDL，代际表由 migration 预建、注册表白名单解析；新代际槽位/迁移流程写入 runbook，不在请求路径建表。
- [维度/模型切换导致混合向量] → 独立代际表 + 注册表元数据校验 + 查询 fail-closed；禁止原地改列/混查；测试覆盖混合版本/维度迁移。
- [保留 1 个旧代际的存储成本] → 文档化容量与 GC 窗口；超窗 GC 释放索引/向量/归档数据；演练旧代际回滚与 GC 后回滚拒绝。
- [HNSW 在极小数据集/精确性] → pgvector 默认 HNSW 对核心演示足够；相似度阈值与结果测试留容差；参数变化作为新 index generation 并记录依据，调优后置。
- [Embedding mock 与真实语义差距] → mock 仅用于确定性核心链路/拒绝/阈值/版本路由测试；真实 BGE-M3 smoke 可选 `RUN_REAL_LLM=1` 不计入门禁；维度默认 1024 对齐 BGE-M3。
- [tenant 过滤遗漏] → SQL 强制 `tenant_id` 参数 + 所有测试用双租户对抗用例；缺省仅由 gateway/Python 显式填 `default`。
- [同步重建受请求超时限制] → 核心批量小/可分片续跑/幂等，后台任务表队列在 I7.5 接入；本 change 明确单文档原子与代际级续跑语义。
- [文档注入] → 不可信标记 + 系统提示 + 输出引用/提示泄露校验；测试含恶意文档；不宣称完备防御。

## Migration Plan

1. 先建自定义 PostgreSQL 17 镜像/`ragservice` + golang-migrate/代际表，通过 repository 集成测试后再接 Python 服务。
2. 新服务/新路由增量上线，旧接口不变；`/v1/rag/*` 仅在配置启用（默认启用）。初始 migration 预建 `rag_embeddings_g1` 与其归档表并登记默认 BGE-M3/1024 代际（实现首日锁定模型 revision 与评测基线）。
3. 回滚：停用/回退网关路由与 Python 镜像即可；PostgreSQL schema 为新增独立库，不影响 I4–I6；保留卷与备份。应用回退遵循 expand-contract；不盲目执行 down migration，优先前滚/恢复备份点。
4. 模型/维度/切分变更：创建新代际 → 影子重建 → 门禁校验 → 原子切换；回退切回保留的旧代际；旧代际过窗口后 GC。维度变更需新 migration 预建对应维度表；细节见 runbook `rag-index-rebuild.md` 与 `embedding-version-switch-rollback.md`。

## Test Plan（正面 / 反面 / 对抗 / 补充）

**替身**：Python fake `EmbeddingClient`（可控向量/延迟/错误/维度错误/NaN/模型元数据漂移）、fake `RagServiceClient`、真实 ragservice + 自定义 PostgreSQL 17（`make test-rag`）、mock LLM 脚本化工具调用与引用输出；Go 单元 fake repository/searcher/generation resolver、testcontainers-go 自定义 PostgreSQL 17 集成（或 `TEST_DATABASE_URL`）、httptest；compose e2e。所有测试数据合成，无真实嵌入/密钥/真实知识库。

| 类型 | 场景示例 | 层级与落点 |
|---|---|---|
| 正面 | 上传→检索命中→引用回答；局部更新仅重嵌入该文档并切换版本；删除不可检索；通用 reindex/新代际影子重建后切换检索正常；租户隔离；阈值边界；空索引拒答；代际回滚成功 | Python 单测、Go repository/service 集成、契约、e2e、eval |
| 反面 | 非法/超限上传；embedding 失败回滚；PG 不可用 `/ready` 503；embedding 超时/5xx；更新失败保留旧版；无证据拒答；跨租户 404/403；门禁不满足时切换拒绝；GC 后回滚拒绝 | 单测、httptest、PG 集成、compose 故障注入 |
| 对抗 | SQL 注入查询/参数；跨租户检索/列表/删除；恶意文档指令与提示泄露；伪造引用；错误维度/NaN/混合模型向量；未授权 reindex/版本切换；代际表名注入；日志/错误泄露 DSN/原文/密钥；并发更新/并发切换/并发 GC | 安全/对抗测试、race、契约扫描、e2e |
| 补充 | migration 空库/上一版本升级/重复/失败 dirty；`pg_dump`/`pg_restore` 备份恢复后检索一致；索引缺失恢复；模型/维度切换 stale/`model_mismatch` 拒绝；局部更新与影子重建并发；保留 1 个旧代际与延迟 GC；`EXPLAIN (ANALYZE, BUFFERS)` 验证 HNSW 与过滤；`go test -race`；req_id 串联；docs-check | 集成、drill 脚本、报告 |

**命令**：`make test`（单测/契约，无 Docker 依赖用 fake）、`make test-rag`（自定义 PostgreSQL 17 容器 + Go/Python 集成与端到端 RAG 用例）、`make eval` 增加 RAG 用例、`make check` 包含 test-rag（文档注明 Docker/`TEST_DATABASE_URL` 前置，缺失显式失败）、`make docs-check`。**入口/退出**：入口=代码可编译、自定义 PostgreSQL 17 容器健康、golang-migrate 成功、mock/fixture 就绪；退出=命令全绿、Requirement/Scenario 追踪 100%、无 blocker/critical、备份恢复/重建/版本切换回滚演练记录完成、报告完成。

**不测项**：真实 embedding 语义质量/真实大语料检索准确率（可选 smoke 记录）；HNSW 大规模性能/tuning；外部向量库；PDF/DOCX 解析；分布式队列重建/多实例代际切换（I7.5/后置）；真实数据安全审查。

## Documentation Updates（I7）

- 新建：`docs/adr/0002-postgres-pgvector-versioned-rag.md`、`docs/runbooks/rag-index-rebuild.md`、`docs/runbooks/embedding-version-switch-rollback.md`、`docs/test-reports/YYYY-MM-DD-add-minimal-rag.md`；扩展现有 `docs/runbooks/postgres-backup-restore.md`。
- 扩展：`docs/architecture.md`（ragservice 拓扑、RAG 上传/检索/版本重建时序）、`docs/contracts.md` + fixtures（rag 接口/错误/stale/model_mismatch/版本管理）、`docs/database.md`（版本表/代际/归档/索引/回退/GC/备份恢复）、`docs/environment.md`、`docs/operations.md`、`docs/security.md`、`docs/testing.md`、`docs/development.md`（`make test-rag`/容器前置）、`docs/roadmap.md`、`README.md`。
- `make docs-check` 校验新接口/环境变量/fixture/报告追踪/脱敏与 runbook 章节。

## Open Questions

- 自定义 PostgreSQL 17 镜像中中文分词扩展（zhparser/pg_jieba）与 `pg_textsearch` 的精确构建/版本在 I7 首日锁定到 image digest，并作为 I7.5 合成评测输入；若 `pg_textsearch` 验证失败按 ADR 回退原生 `tsvector` 词法召回（不称 BM25）并记录 ADR 偏差。
- RAG 对话形态选择受控工具 `search_knowledge`（`use_rag=true` 时注入）并保留 `/v1/rag/search` 独立接口；若后续需要强制预检索可在新 change 扩展，不改变现有 spec 语义。
