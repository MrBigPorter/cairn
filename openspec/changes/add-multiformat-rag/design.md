# Design: add-multiformat-rag

## Context and Links

- 前置 change：`add-tool-core`（Go/Python 基线、PostgreSQL 17 自定义镜像、GORM（pgx 仅平台驱动/连接池细节）、golang-migrate、Viper/pydantic-settings）、`add-core-loop-closure`（会话/审批/审计）、`add-minimal-rag`（最小 RAG：不可变文档版本、embedding/vector index 代际注册表、独立代际表与归档表、活动指针切换与回退、`cairn_ragservice` 独立数据库与单写者）。
- 权威依据：[docs/architecture.md](../../../docs/architecture.md)、[docs/database.md](../../../docs/database.md)、[docs/contracts.md](../../../docs/contracts.md)、[ADR 0000](../../../docs/adr/0000-tech-stack.md)。
- 本 change 排在 I7 之后、I8 之前（I7.5），不破坏 I7 已交付接口与表；在 I7 版本治理基础上扩展多格式解析、R2 资产、PostgreSQL 任务表租约、混合检索/RRF/rerank 与模型服务。
- 固定口径：`pg_textsearch` 是真 BM25；原生 `tsvector + ts_rank/ts_rank_cd` 只作为显式降级词法召回，代码与文档不得称其为 BM25；文件解析模型/代码许可必须可商用并随镜像保留 NOTICE；禁止默认引入 AGPL 的 PyMuPDF；不引入 ColPali/多模态向量、Redis/Celery、云解析默认依赖、Langfuse 服务或 SDK。

## Goals / Non-Goals

**目标**

- 支持 PDF（原生文本与扫描）、DOCX（含表格与内嵌图片）、PNG/JPG/WEBP 单图上传、解析、切分、嵌入与检索，引用返回模态、页码、bbox、图片引用。
- 使用 Cloudflare R2 单一存储实现保存原件与图片资源，元数据/引用计数/GC 由 Go `ragservice` 在 PostgreSQL 中管理，凭证只存在于 ragservice。
- 以 PostgreSQL 任务表 + 租约驱动异步解析/切分/embedding，无状态 Python worker 幂等执行，支持进度、重试、恢复与人工干预。
- 以 `pg_textsearch` BM25 + pgvector HNSW 两路召回 + RRF + rerank 提升中文/型号精确检索与语义召回，reranker/模型依赖失败时结构化降级。
- 模型、解析器、切分与索引版本全链路可追溯：模型 revision/池化/归一化/前缀、解析器版本、chunking/pipeline 版本变化都必须创建新版本并走影子重建、评测、切换、回退、保留与 GC。
- 评测与观测可复现：合成 fixtures、确定性 mock、JSON 评测 SSOT、低基数指标与可解释失败。

**非目标**

- 不支持旧版 `.doc`、PPTX、XLSX（后续扩展）；不做 ColPali/多模态向量；不做云解析默认接入（仅保留 parser adapter 端口）；不做本地文件存储分支或 `ASSET_STORE` 多后端开关；不做预签名直传（后置）；不做外部向量库、分布式队列/K8s、OTel/Prometheus/Langfuse 部署、按租户活动指针/发布清单（结构预留）；不引入 Redis/Celery。

## Decisions

### D1. 服务边界与目录

- Go `ragservice` 是 `cairn_ragservice` 数据库与 Cloudflare R2 的唯一写者：拥有文档/版本/chunk、embedding/vector index 代际、任务表与租约、资产元数据/引用计数/GC、检索执行与 SQL、模型元数据校验、指标与审计。
- Python 继续不直连数据库/R2：API 进程负责外部请求编排、解析结果校验、rerank/vision 调用、阈值拒答/引用组装；新增无状态 `ingestion-worker` 进程从 Go 内部 API 拉取任务（内部短时令牌认证、短时 URL/流访问对象），执行解析/切分/embedding 调用并把结果提交回 Go。worker 不持有 DB/R2 凭证，不持有跨请求状态，重启后可幂等继续。
- Go 目录：`go/cmd/ragservice`、`go/internal/apps/ragservice/{app,config,router}`、`go/internal/modules/rag/{handler,service,domain,repository}`、`go/internal/modules/rag/storage`（R2 资产适配，模块侧端口调用 `platform/objectstore` 的 S3/R2 实现，后者使用 `aws-sdk-go-v2`）、`go/migrations/ragservice/`。
- Python 目录：`python/api/`（RAG 路由扩展）、`python/domain/rag/{parsers,chunking,embedding,retrieval,citations,limits}`、`python/infrastructure/rag/{docling_parser,ocr,vision,embedding,reranker,rag_service_client,worker_client}`、`python/services/rag_service.py`、`python/worker/main.py`。
- 端口预留：`DocumentParser`（默认 `DoclingParser`，含 `pypdfium2` 快路径与 `RapidOCR`）、`VisionClient`（`off`/`mock`/`openai`）、`EmbeddingClient`、`Reranker`、`TaskStore`（Go 侧）、`AssetStore`（Go 侧 R2 单一实现）；未来可接云解析/TEI/托管 API，不预先构建插件框架。

### D2. 多格式上传与解析管线

- 支持格式（MIME 嗅探 + 魔数 + 扩展名综合判定，拒绝伪造扩展名）：`application/pdf`、`application/vnd.openxmlformats-officedocument.wordprocessingml.document`、`image/png`、`image/jpeg`、`image/webp`；其余返回 `415 UNSUPPORTED_MEDIA_TYPE`。.doc/PPTX/XLSX 明确拒绝并在错误信息/文档说明。
- 限额（配置化默认，均有合成测试）：单文件大小（默认 25 MiB）、文档页数（默认 300）、图片像素（默认 40 MP/边 12000）、ZIP 解压总大小与压缩比（DOCX，默认解压 200 MiB、压缩比 50）、内嵌图片数量与单图大小、解析超时（默认 120s）、chunk 数上限、embedding 批大小；超限返回结构化 `413`/`422` 或任务失败 error_code，不留半成品。
- 解析管线：
  - PDF：优先 `pypdfium2` 提取原生数字文本/页面渲染快路径；复杂版面、表格、扫描页交由 Docling 版面分析 + RapidOCR；记录每页 bbox（归一化坐标或 PDF 点坐标，统一 schema 写入 chunk/引用）。
  - DOCX：Docling 解析段落/标题/表格为文本与结构；提取内嵌图片写为资产（单独 `asset_id`），可选 VLM 描述。
  - 图片：PNG/JPG/WEBP 单图经 RapidOCR 提取文字，可选 VLM 生成描述；无文字且 VISION off 时保留最小可检索元数据或明确拒绝，按配置策略回归测试。
  - 可选 VLM：`VISION_MODE=off|mock|openai`；仅对图片/图表描述，提示词不包含未授权跨租户内容，输出长度受限并记录 `vision_model`/版本；生产禁用 mock；失败可降级为 OCR 文本并记录 `vision_degraded`。
- 解析在受限子进程中执行（独立进程/资源限制与超时，或容器级隔离；超时/崩溃被父进程回收并标记任务失败），解析输出作为不可信数据处理：不执行其中指令、非 UTF-8 安全替换/拒绝、控制字符清理、长度上限。
- chunk 输出统一结构：`chunk_index`、`content`、`modality`（text/table/image）、`page_no`、`bbox`、`asset_id`、`heading_path`、字符偏移、`parser_version`、`chunking_version`、`pipeline_version`、`content_hash`；解析失败/空内容返回明确错误码（如 `parse_empty`、`parse_corrupt`、`limit_exceeded`）。
- 解析器/管线版本变化（模型、OCR、切分配置）视为新 `pipeline_version`，进入新代际重建流程，不原地覆盖旧版本 chunk 的元数据。

### D3. 资产存储（Cloudflare R2）

- Go `ragservice` 使用 `aws-sdk-go-v2`（S3 兼容客户端，region `auto`，配置 `R2_ENDPOINT_URL`/`R2_BUCKET`/`R2_ACCESS_KEY_ID`/`R2_SECRET_ACCESS_KEY`）作为唯一生产实现；无本地文件系统实现、无多后端切换开关。测试通过同一客户端指向内存 fake/S3 兼容 endpoint（如本地 fake 服务/`httptest` 实现或内存 S3 handler），不依赖真实 Cloudflare 账号；`APP_ENV=prod` 禁止 fake/mock。
- 对象键：`tenants/<tenant_id>/sha256/<aa>/<bb>/<sha256>`（按租户隔离 + 内容寻址，同租户同内容复用 blob）；对象元数据（sha256、字节数、MIME、租户、原始文件名安全化、状态、引用计数/引用关系、创建时间、tombstone）存 `rag_assets` 与 `rag_document_asset_refs`（PostgreSQL，tenant 前缀唯一 `(tenant_id, sha256)`）。桶私有，无公共读。
- 上传默认路径：客户端请求经 gateway 认证/租户/请求体上限转发至 Go ragservice `/v1/rag/documents`（`multipart/form-data`）；Go 流式读取限长，边读边计算 sha256（或分片写临时流），校验 MIME 魔数/大小/租户，写入 R2 后创建资产元数据、文档版本（parsing/pending）与 `rag_tasks` 任务（dedupe_key），返回 `202 Accepted` + `document_id`/`version_id`/`job_id`；禁止整文件无界缓存。预签名直传后置，不做。
- 读取路径：默认经 Go 鉴权代理 `GET /v1/rag/assets/{asset_id}`（校验 principal/tenant，不暴露桶/内部键），或生成短时签名 URL（有效期默认 60s，响应/日志不落签名串）；引用返回 asset_id + 可选短时 URL；`DELETE`/新版本替换通过引用计数与 tombstone 逻辑删除，后台 GC 任务清理 R2 孤儿与失效元数据，失败可重试并写审计。
- 一致性：上传先写 R2 再在事务内写元数据（R2 成功 DB 失败留下孤儿，由 GC/核对任务按对象键与 DB 引用清理；禁止 DB 先写导致悬空引用）；删除先 tombstone 使检索不可见，再延迟 GC；提供一致性核对任务/脚本统计孤儿对象、缺失对象与引用计数偏差，修复动作写审计。测试覆盖两个失败方向与恢复。

### D4. 异步任务表与租约（PostgreSQL）

- 表 `rag_tasks`（`cairn_ragservice` 库，golang-migrate 版本化 SQL）字段：`id`（UUIDv7）、`tenant_id`、`kind`（`ingest`/`reparse`/`reembed`/`rebuild_generation`/`gc` 等）、`state`（`queued`/`running`/`retry`/`succeeded`/`failed`/`cancelled`）、`payload` JSONB（含 `document_id`/`version_id`/`asset_id`/pipeline 配置哈希）、`dedupe_key`、`attempt`、`max_retries`、`next_run_at`、`lease_until`、`heartbeat_at`、`worker_id`、`progress` JSONB（步数/百分比/安全消息）、`result` JSONB、`error_code`、`error_message`（安全化）、`cancel_requested`、`last_event_seq`、`created_at`/`updated_at`/`finished_at`；事件表 `rag_task_events`（PK `(task_id, seq)`，事件类型与安全数据）。
- 索引：队列 partial index `idx_rag_tasks_queue (next_run_at, id) WHERE state IN ('queued','retry')`；租约 `idx_rag_tasks_lease (lease_until) WHERE state='running'`；活动去重唯一 partial index（`dedupe_key` where active states）；列表 `(tenant_id, created_at DESC)`；文档单写锁可在文档版本/行锁或同文档活动任务唯一约束实现。
- 领取：Go 写者以 `WITH ... SELECT ... FOR UPDATE SKIP LOCKED LIMIT N` 原子改 `state='running'`、写 `worker_id`/`attempt=attempt+1`/`lease_until=now()+lease`/`heartbeat_at=now()` 并提交；并发 worker 不双领。续租/完成/失败用 `worker_id` + `state='running'` + 租约 CAS，失租迟到结果被拒绝。恢复扫描把 `lease_until <= now()` 的 `running` 置回 `queued`/`retry`（达 `max_retries` 则 `failed`）并写事件。
- 重试与死信：可重试错误（上游超时/5xx/限流/解析子进程资源不足/临时 S3/DB 瞬态）按有界指数退避写 `state='retry'` + `next_run_at`；不可重试（魔数不符、超限、解析损坏、权限）直接 `failed`；达最大次数进入死信 `failed` 保留 `error_code`，授权管理员可手动重试（新 attempt、审计），终态无外部副作用重复。取消：`cancel_requested`/`queued→cancelled` 或 running 时通知 worker 并在安全点取消，幂等返回当前状态。清理任务按保留策略归档/删除终态任务与事件，GC 不删除审计所需的必要记录（保留摘要）。
- 任务提交幂等：`dedupe_key = sha256(tenant_id + document_id + content_hash + pipeline_version + embedding_version)`，同 key 活动任务唯一；重复上传返回已有 job_id。Python worker 轮询/长轮询 Go 内部接口获取任务租约与输入（内部短时令牌、HTTPS/内部网络、deadline），提交心跳、阶段结果与最终解析/chunk/embedding 输出；每次提交幂等（同 version 重试覆盖临时 staging 或按内容哈希幂等写入，最终由 Go 单事务写不可变版本/chunk/向量）。
- 进度/查询：外部 `GET /v1/rag/tasks/{job_id}` 返回状态、进度、error_code、结果摘要；`GET /v1/rag/tasks/{job_id}/events` SSE 重放（`after_seq`）后实时推送并可重连；任务终态后保留事件至保留窗口。内部 worker API 不可经 gateway 暴露给外部；所有查询按 tenant/principal 鉴权与越权拒绝。
- 不引入 Redis/Celery/外部消息队列；Go 写者是状态机唯一权威，Python worker 无状态可横向扩展；租约/重试/恢复/人工重试均有真实 PostgreSQL 并发测试。

### D5. 混合检索、RRF 与 rerank

- 迁移在 `rag_chunks` 文本上创建真 BM25 索引（自定义镜像 `pg_textsearch`，`shared_preload_libraries='pg_textsearch'`）：
  `CREATE INDEX idx_chunks_content_bm25 ON rag_chunks USING bm25 (content) WITH (text_config='cairn_zh', k1=1.2, b=0.75);`
  查询使用 `content <@> to_bm25query('idx_chunks_content_bm25', :query)` 并显式引用索引，配合租户/状态过滤与候选池（`top_k×5`）。`cairn_zh` 中文分词候选为 `zhparser` 与 `pg_jieba`：实现首日用仓库合成中文/型号/条款评测集对比召回与延迟，选定后写入迁移/自定义镜像说明与 ADR；不得把全局语料 IDF 或 `ts_rank` 当作 BM25。
- 词法兜底分支：若 `pg_textsearch` 在自定义 PostgreSQL 17 镜像中无法稳定构建或中文 `text_config` 验证失败，按 ADR 显式降级为原生 `tsvector` 词法召回（`to_tsvector`/`plainto_tsquery` 等 + GIN），代码/指标/文档标注 `lexical_fallback` 且绝不称 BM25；ADR 记录偏差、原因与恢复条件。迁移/启动校验检测扩展与配置，`/ready` 暴露能力状态；两分支有独立测试与指标。
- 向量分支：在活动 embedding 代际独立表 `rag_embeddings_g<id>` 上执行 pgvector HNSW 查询（`embedding <=> :query_vector`，过滤租户/文档状态/活动文档版本前置；`hnsw.ef_search` 与 pgvector >=0.8 `hnsw.iterative_scan` 控制过滤饥饿）；旧版本向量在无 HNSW 归档表，不污染活动索引。查询向量必须由与活动代际完全一致的模型 revision/池化/归一化/前缀/维度生成，Go 校验模型元数据不匹配即 `model_mismatch` fail-closed。
- 召回融合：Go 在同一请求/同一活动代际/同一过滤条件下分别执行 BM25 与向量 CTE 各取约 `top_k×5` 候选，按 RRF（`score = Σ 1/(k + rank)`, `k=60`）融合并截断；同一 chunk 去重；响应返回两路命中标记/排名与融合分；过滤后候选不足、租户饥饿、索引缺失有结构化错误或降级标记。SQL 参数化，tenant/状态条件前置，索引计划用 `EXPLAIN (ANALYZE, BUFFERS)` 验证并纳入测试。
- Python 编排：调用 Go 混合检索取候选，调用 `Reranker`（Infinity `/rerank`，模型 `bge-reranker-v2-m3`，固定 revision/超时/批大小）对候选重排；reranker 超时/不可用/返回异常时回退 RRF 顺序并标记 `rerank_degraded`（不重试到请求超时）；随后按阈值过滤、去重/同文档上限、context 预算、不可信内容标记、引用组装与无证据拒答。引用包含文档/版本/chunk、模态、页码/bbox、asset_id/短时图片 URL（如适用）与 `pipeline_version`/`embedding_version` 元数据，客户端伪造引用校验拒绝。
- 阈值/拒答/预算规则在 I7 基础上扩展多模态证据；无证据固定拒答，不编造引用；DB/模型/reranker 失败返回统一结构化错误或显式降级标记，不静默空结果。

### D6. 模型服务（Infinity）与版本治理

- compose 可选 `models` profile：单容器 Infinity 同时加载 BGE-M3（embedding，维度 1024）与 `bge-reranker-v2-m3`（rerank），暴露内部 `/embeddings`、`/rerank`；固定模型 revision、镜像精确 tag/digest、权重缓存卷（`models-cache`）、启动/健康 `/ready` 校验模型元数据；镜像/模型 LICENSE/NOTICE 随镜像与仓库保留。测试默认确定性 mock（固定维度/确定性分数），不依赖真实模型/账号；`APP_ENV=prod` 禁止 mock。
- 端口：`EmbeddingClient`（Infinity/TEI/OpenAI-compatible/mock adapter）、`Reranker`（Infinity/TEI/hosted/mock adapter）、`VisionClient`（off/mock/openai）；接口含模型元数据（model_key、revision、tokenizer/归一化、query_prefix/document_prefix、dimension、metric）与 deadline/重试/脱敏日志；适配器可切换，不提前引入未用实现。
- 版本规则：模型 key/revision、池化/归一化或查询/文档前缀任一变化，必须创建新的 `rag_embedding_versions` 记录与独立代际表，走影子重建/门禁/切换/回退；禁止混用不同模型/维度/预处理向量。解析器（Docling/OCR/pypdfium2/可选 VLM 描述）或 chunking/pipeline 配置变化产生新 `pipeline_version`，同样通过新代际影子重建（复用 I7 版本治理与公开契约），旧代际保留活动 + 1 个旧代际后延迟 GC；回退窗口内旧模型 endpoint/权重仍需可用（Infinity 加载多 revision 或临时第二容器）。
- 查询一致性：活动代际指针切换原子事务；检索服务端校验查询模型元数据与活动代际一致，不匹配 `model_mismatch`/`index_stale` fail-closed；重建期间局部文档更新写当前活动代际并把该文档增量任务加入构建中的新代际，切换前要求覆盖率 100%、无待处理任务、离线评测通过且门禁校验，失败可回滚到旧代际。评测报告绑定 `(corpus/document_version, pipeline_version, embedding_version, vector_index_version)`。

### D7. 安全、限额与数据边界

- 上传入口（gateway 与 ragservice）统一认证/租户/大小上限/MIME 嗅探；文件不信任扩展名；ZIP bomb/压缩比、页数、像素、超时、内存/CPU（解析子进程限制）均有默认上限与测试；解析输出/OCR/VLM 文本一律视为不可信内容，不执行其中指令；VLM 仅接收当前租户允许对象的最小必要数据，output 长度受限并脱敏。
- 内部接口（worker 拉取/心跳/提交、资产短时 URL）使用短时、最小权限、可轮换内部令牌与 deadline，仅内部网络可达；worker 不持有 DB/R2 凭证；R2 凭证只注入 Go ragservice，支持轮换且不在日志/响应/错误中出现；对象键不含原始文件名或个人数据；签名 URL 短时有效且不写日志。
- 所有日志/指标/评测/trace 字段统一脱敏：不记录原始文件内容、完整 prompt、向量、密钥、签名 URL、内部 DSN；tenant_id/文档 ID 不作为指标标签（高基数），仅在受控日志/审计中按权限记录；审计记录上传、删除、切换/回滚、人工重试、GC。
- 配置：Go Viper `viper.New()` + 显式 `BindEnv` 强类型 fail-fast；Python pydantic-settings 校验；新增 `R2_*`、`INFINITY_*`/`MODELS_*`、`VISION_MODE`、`TASK_LEASE_*`/`TASK_WORKER_*`、解析限额、`BM25_*`/`RERANK_*` 等变量写入根与 Python `.env.example` 及环境文档（键名/默认/必填/密钥标记）；`APP_ENV=prod` 禁止 mock/fake、缺密钥即启动失败；`/ready` 检查 PostgreSQL 连接/schema/扩展/`cairn_zh` text_config/活动代际/R2 可达性/模型配置，不泄露内部细节。

### D8. 可观测性、评测与 Langfuse 概念映射

- 低基数指标：任务各状态数量/最老等待/租约过期/重试/死信/人工重试/解析时长与失败码；资产上传字节/失败/孤儿数与 GC 失败；BM25 与向量分支命中数、融合候选数、零结果率、过滤后候选数、rerank 调用/降级/耗时、模型与活动代际/覆盖率/陈旧 chunk、版本不匹配拒绝；数据库连接池/查询延迟/SQLSTATE 类错误/锁等待/事务重试/索引扫描命中/备份状态；带 `req_id` JSON 日志与 span 字段（`db.system` 等），不含 SQL 参数/内容/向量/高基数标签。
- 评测：仓库 JSON 评测集为 SSOT，扩展到多格式合成 fixtures（文本 PDF、扫描 PDF、DOCX 表格、嵌入图片、单图 PNG/JPG/WEBP、损坏/超限文件、VLM mock 场景）与断言（命中带页码/bbox/图片引用、关键词型号召回、RRF/rerank 顺序、rerank 降级回退、阈值拒答、跨租户隔离、混合代际拒绝、任务重试恢复）；`make eval` 确定性可重复并产出报告引用；离线评测作为代际切换门禁。
- Langfuse 核心概念映射（本期不引入依赖/服务）：trace ↔ 一次请求/任务全链路（`req_id`/`trace_id`），span ↔ 解析/embedding/检索/rerank/LLM 子步骤（字段对齐 OpenTelemetry GenAI 语义，如 `gen_ai.system`/`gen_ai.request.model`/`gen_ai.usage.*` 等仅作字段设计，不引入 OTel SDK）；dataset ↔ 仓库 JSON 评测集条目；experiment run ↔ 一次 `make eval`/评测报告批次与版本元数据绑定；score ↔ 确定性断言分数与阈值/拒答/引用正确性；annotation queue ↔ 后续人工复核队列占位（不实现 UI）。脱敏/外发边界：仅允许脱敏结构化字段，禁止原始内容/向量/密钥/完整 prompt 外发；后续如需同步或自研轻量账本单独立项，保持字段兼容。
- 告警/演练：任务积压/租约过期/死信、assets 孤儿/缺失、索引缺失或计划退化、rerank/BM25/模型降级率、迁移 dirty、备份过期、恢复/切换/回退演练超期写入 `docs/operations.md`；runbook 覆盖 R2 凭证轮换/一致性核对、PG 备份恢复（三库 + R2 元数据核对）、模型 revision 升级与索引重建、embedding/代际切换/回退与延迟 GC、解析子进程故障。

### D9. 数据库与索引变更（汇总）

- `cairn_ragservice` 新增迁移（golang-migrate 不可变、向前追加、expand-contract）：`rag_assets`、`rag_document_asset_refs`、`rag_tasks`、`rag_task_events`、chunk 模态/页码/bbox/asset 元数据扩展（或独立 `rag_chunk_assets`）、BM25 索引（`idx_chunks_content_bm25`）与降级词法索引（GIN，仅回退分支）、任务索引与唯一约束。`CREATE INDEX CONCURRENTLY` 等非事务步骤按独立迁移/维护流程记录；运行时角色无 DDL 权限；迁移失败/dirty 阻止服务 ready；up/down/重复/上一版本升级/约束计划测试齐全。
- 沿用 I7 代际表 `rag_embeddings_g<N>` 与归档表（无 HNSW）；generation resolver 白名单解析表名，禁止表名拼接注入；`rag_index_meta`/注册表记录 parser/chunking/pipeline 与模型/索引参数；引用与资产元数据按 `tenant_id` 前缀索引。
- 备份恢复：`pg_dump`/`pg_restore` 匹配 PostgreSQL 17 主版本覆盖三库；R2 元数据一致性与孤儿核对写入 runbook，恢复演练后文档版本/代际/向量/任务/资产引用一致。

## Risks and Mitigations

- `pg_textsearch` 自定义镜像构建或中文分词不稳定：合成评测验证，明确降级原生 `tsvector` 词法召回且不称 BM25，回写 ADR；两种分支都有测试、指标与 ready 状态。
- Docling/RapidOCR 模型与依赖体积/资源大：独立 ingestion worker 镜像、模型缓存卷、资源/超时限制、子进程隔离；测试默认 mock/小 fixtures；禁止 AGPL 依赖。
- R2 与 PostgreSQL 双写不一致：先 R2 后 DB、tombstone + 引用计数、GC/核对任务与审计；测试故障注入恢复。
- 任务租约竞争/重复副作用：`FOR UPDATE SKIP LOCKED` + CAS + 幂等提交/单文档锁；真实 PostgreSQL 并发与 kill 恢复测试。
- 多代际切换/局部更新并发与旧索引污染：独立代际/归档表、门禁、原子指针、保留 active+1 与延迟 GC；混合版本 fail-closed；演练覆盖。
- 模型/镜像许可与供应链：固定 revision/digest、NOTICE/LICENSE 随镜像；不使用 AGPL 的 PyMuPDF；供应链扫描作为 P1 后置说明。
- 多格式解析安全：MIME 嗅探、ZIP bomb/页数/像素/大小/超时限制、子进程隔离、不可信内容防注入；合成恶意 fixtures 测试。

## Migration Plan

1. I7 基线落地后新增 `cairn_ragservice` 迁移与自定义 PostgreSQL 17 镜像验证（扩展/分词/text_config）；旧表数据不变，新表/索引 expand 追加。
2. 上线 R2 资产与任务表（特性开关/配置），上传接口支持多格式并返回 `202 + job_id`，保留 I7 纯文本同步路径兼容（可配置或同路径异步）；worker 幂等消费任务并写不可变版本/代际。
3. 部署混合检索（先验证 `pg_textsearch` 计划与过滤饥饿；失败按 ADR 显式降级词法分支）与 Infinity models profile；reranker 默认开启但可配置降级，mock 仅 dev/test。
4. 模型/解析器/切分/索引参数升级走新 embedding/vector index 代际影子重建 → 评测 → 原子切换；保留 active+1 旧代际后延迟 GC；回退按 runbook。
5. 回滚优先回退应用/开关到 I7 兼容路径；破坏性清理延后；高风险迁移前 `pg_dump` 备份并保留恢复点。

## Test Plan

- Go 单测/fake 端口：解析元数据/chunk 映射、资产键/引用计数、任务状态机/租约 CAS/重试/死信/人工重试/清理、RRF 计算与候选池、模型元数据校验、generation resolver 白名单、错误映射与日志脱敏。
- PostgreSQL 17 集成测试（testcontainers-go 自定义镜像或 `TEST_DATABASE_URL`，`go test -race`，缺环境显式失败）：并发 `FOR UPDATE SKIP LOCKED` 任务领取不双跑、租约过期恢复/失租拒绝、资产/任务/唯一约束/SQLSTATE、BM25+HNSW `EXPLAIN (ANALYZE, BUFFERS)` 索引命中与过滤饥饿、代际表/归档隔离与延迟 GC、迁移 up/down/dirty/并发索引步骤。
- Python 测试：解析器（文本 PDF/扫描 PDF/DOCX 表格与内嵌图片/PNG/JPG/WEBP/损坏/加密/空/超限/ZIP bomb）、OCR mock、VLM off/mock/openai 脱敏与降级、worker 幂等/取消/心跳/超时/子进程故障、reranker mock/降级、引用与伪造引用校验、评测确定性与脱敏。
- 契约/e2e：`httptest`/MockTransport 完整链路（网关→ragservice→worker→R2 fake→检索→rerank mock→对话引用），400/401/403/404/409/413/415/422/503、SSE 重连、prod 禁止 mock/fake 校验、备份恢复与演练脚本；评测集/报告与 `docs/test-reports/YYYY-MM-DD-add-multiformat-rag.md`。

## Documentation Updates

`docs/architecture.md`（多格式/混合检索/R2/任务/模型服务时序与边界）、`docs/database.md`（资产/任务表/索引矩阵/代际/GC/备份）、`docs/contracts.md`/fixtures、`docs/operations.md`（告警/runbook/演练日期/回退）、`docs/security.md`（上传安全/解析隔离/脱敏/凭证边界）、`docs/environment.md`（镜像/模型 revision/环境变量表）、`docs/testing.md`、`docs/development.md`、`docs/roadmap.md`、`README.md`、`docs/adr/0000-tech-stack.md`（`pg_textsearch` 验证结果/分词选择/显式回退记录）、新增 ADR 记录 I7.5 决策、测试报告与 runbook（R2 一致性与凭证轮换、模型 revision 升级与重建/切换/回退、PG 备份恢复、延迟 GC）。

## Open Questions

- `zhparser` 与 `pg_jieba` 的最终选择依赖实现首日合成中文评测结果（已锁定候选与判定标准，不在规格中预设结论）。
- `pg_textsearch` 在自定义 PostgreSQL 17 镜像中的构建/中文 text_config 稳定性需在实现首日验证；若失败按 ADR 显式回退原生 `tsvector` 词法召回并记录偏差，不默认切换其它 AGPL/许可不确定方案。
- 预签名直传、按租户活动指针/发布清单、云解析 adapter、TEI/托管模型 adapter、Langfuse 同步或轻量自研账本、供应链/压测工具均明确后置，后续单独立项。
