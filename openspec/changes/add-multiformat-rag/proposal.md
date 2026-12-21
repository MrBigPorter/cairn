# Proposal: add-multiformat-rag

## Why

I7（`add-minimal-rag`）只支持 markdown/纯文本与向量召回，无法满足电商知识库中 PDF（文本版与扫描版）、Word（DOCX）和图片（单图及文档内嵌图片）的真实内容需求；单一向量检索在型号、SKU、条款编号等精确关键词上召回不足；大模型解析与 embedding/rerank 推理需要可自托管的模型服务与固定版本；原始文件与图片不能只存数据库或本地盘，需要可扩展的对象存储与异步解析任务；embedding 模型/revision、解析器或索引参数变化时必须能影子重建、验证、切换与回退，禁止混用不同模型/维度的向量。这些能力按 I7.5 在 `add-multiformat-rag` 落地，排在 I7 之后、I8 之前，复用 I7 已建立的版本代际模型与单写者边界。

## What Changes

- 新增多格式解析管线（Python `ingestion-worker`，独立镜像，无状态、幂等）：支持 PDF（原生文本快路径与扫描 OCR）、DOCX（段落/表格/内嵌图片）、PNG/JPG/WEBP 单图；明确不支持旧版 `.doc`、PPTX、XLSX（后续扩展）。采用 Docling（版面/表格/OCR/bbox）+ RapidOCR + pypdfium2（原生 PDF 快路径/页面渲染）+ Pillow；可选 VLM 图片/图表描述（`VISION_MODE=off|mock|openai`，复用 OpenAI-compatible 接口）；定义 `DocumentParser` 端口，云解析仅保留可插拔 adapter 扩展点，不作为默认。
- 新增 Cloudflare R2 资产存储（Go `ragservice` 唯一实现与唯一凭证持有者）：`aws-sdk-go-v2` S3 客户端；内容寻址且按租户隔离的对象键、私有桶；默认上传走 Go 鉴权流式代理，校验大小/MIME/租户/sha256 后写 R2 并返回 `202 + job_id` 异步解析；预签名直传后置；读取经 Go 鉴权代理或短时签名 URL；元数据与引用计数存 `cairn_ragservice` PostgreSQL；删除/替换按引用计数 GC 与一致性核对；测试使用同一客户端指向内存 fake/S3 兼容 endpoint，不依赖真实 Cloudflare 账号；不提供本地文件系统分支或多后端开关。
- 新增异步任务队列：在 `cairn_ragservice` PostgreSQL 中新增 `rag_tasks` 与 `rag_task_events`（字段至少含 `state`、`lease_until`、`attempt`、`heartbeat_at`、`next_run_at`、`dedupe_key`、`error_code`、`payload`、`progress`、`result`、`last_event_seq` 等）；Go `ragservice` 唯一写者，通过 `FOR UPDATE SKIP LOCKED` 租约领取、心跳续租 CAS、过期回收、有界指数退避重试、死信与授权人工重试、清理、进度查询；Python worker 无 DB/R2 凭证，仅通过内部短时令牌/URL 访问；不引入 Redis 或 Celery。
- 新增混合检索：Go `ragservice` 在独立代际向量表上执行 `pg_textsearch` BM25 与 pgvector HNSW 两路 CTE 召回（租户/状态过滤前置、候选约 `top_k×5`），RRF（k=60）融合；中文分词 `text_config`（`zhparser`/`pg_jieba` 候选）用合成评测选定并写入自定义 PostgreSQL 17 镜像与迁移；Python 调用 reranker（Infinity `bge-reranker-v2-m3`）并执行阈值/拒答/引用组装，reranker 超时或失败降级为 RRF；若 `pg_textsearch` 在自定义镜像中无法稳定构建或中文配置验证失败，按 ADR 显式回退为原生 `tsvector` 词法召回且文档/代码不得称为 BM25，并回写 ADR。
- 新增模型服务：compose 可选 `models` profile 用 Infinity 单容器提供 BGE-M3 embedding 与 `bge-reranker-v2-m3` rerank，固定模型 revision/镜像 tag/digest、权重缓存卷、`/ready` 校验、附带 LICENSE/NOTICE；测试默认确定性 mock；定义 `EmbeddingClient`、`Reranker`、`VisionClient` 端口，保留切换 TEI/托管 API 的适配空间；模型 revision、池化/归一化、查询/文档前缀变化必须创建新的 `embedding_version`，走影子重建、评测、切换与回退。
- 多格式与代际集成：chunk 记录 `modality`/`page_no`/`bbox`/`asset_id`/`parser_version`/`pipeline_version`/`chunking_version`；检索引用可返回图片对象引用（短时签名/代理 URL）、页码与 bbox；局部文档更新与整体影子重建并存，重建期间局部更新写活动代际并登记新代际增量，切换门禁（100% 覆盖、无待处理任务、评测通过）、原子指针切换、保留活动代际 + 1 个旧代际、回滚与 GC；旧文档版本向量归档、不污染活动 HNSW；查询 fail-closed 校验模型元数据一致。
- 安全与资源限制：文件类型 MIME 嗅探与魔数校验、ZIP bomb/压缩比限制、页数/像素/大小上限、解析在受限子进程执行并设置超时/内存/CPU 上限、文档内容按不可信数据处理（防注入）、日志/评测/trace 统一脱敏，不记录原始内容、密钥或完整 prompt。
- 评测与可观测：仓库 JSON 评测集为 SSOT，扩展多格式合成 fixtures（文本/扫描 PDF、DOCX 表格、嵌入图片、单图、损坏/超限文件）与确定性 `make eval`/报告；span/req_id 字段对齐 OpenTelemetry GenAI 语义，记录 Langfuse 核心概念映射（trace/span、dataset、experiment run、score、annotation queue）与脱敏/外发边界，本期不引入 Langfuse 依赖或 compose 服务；新增低基数指标、告警阈值、索引计划验收（`EXPLAIN (ANALYZE, BUFFERS)`）与演练。
- 文档/契约：`docs/contracts.md`、fixtures、`docs/database.md`（R2 资产元数据/任务表/索引/GC）、`docs/operations.md`（runbook、告警、恢复/回退演练）、`docs/security.md`、`docs/architecture.md`、`docs/environment.md`、`docs/testing.md`、ADR 更新（`pg_textsearch` 结果/分词选择/回退决策）、测试报告。

## Capabilities

### New Capabilities

- `multiformat-ingestion`：PDF（文本/扫描）、DOCX、PNG/JPG/WEBP 单图与内嵌图片解析、MIME/大小/页数/像素/ZIP 限制、Docling+RapidOCR+pypdfium2+Pillow、可选 VLM、parser 端口、chunk 元数据与引用（页码/bbox/图片）。
- `asset-storage`：Cloudflare R2 唯一实现、内容寻址与租户隔离对象键、私有桶、Go 流式代理上传与 `202 + job_id`、鉴权读取/短时签名、引用计数与 GC/核对、无本地后端分支。
- `ingestion-tasks`：PostgreSQL 任务表与事件、`FOR UPDATE SKIP LOCKED` 租约、心跳/CAS、重试/退避/死信/人工重试/清理/进度、单文档锁、无状态幂等 Python worker。
- `hybrid-retrieval`：`pg_textsearch` BM25 + pgvector HNSW 两路召回、过滤前置、RRF k=60、候选池、reranker 与降级、中文 `text_config` 选择、显式 `tsvector` 回退、引用与拒答、跨代/模型校验。
- `model-serving`：Infinity 单容器 BGE-M3 + `bge-reranker-v2-m3`、固定 revision/digest、mock 默认、模型端口与切换、NOTICE/LICENSE、版本变更触发新 embedding version。
- `multiformat-versioning`：多格式解析/chunk/pipeline 版本元数据、embedding/vector index 代际注册与独立代际/归档表、局部更新与影子重建并存、切换门禁、回滚/保留/GC、generation resolver。
- `evaluation-observability`：评测 JSON SSOT/合成 fixtures、确定性 `make eval`、Langfuse 概念映射与 OTel GenAI 字段、脱敏边界、低基数指标/告警与索引计划验收。

### Modified Capabilities

- 无（I7 的 `document-indexing`/`rag-retrieval`/`rag-versioning`/`rag-resilience` 契约保持兼容；本 change 以增量接口与可选开关扩展多格式/混合检索/资产/任务能力）。

## Impact

- 代码：Go `cmd/ragservice`、`internal/apps/ragservice/{app,config,router}`、`internal/modules/rag/{handler,service,domain,repository,storage}` 新增加资产/上传/任务/reindex/混合检索/代际管理；`go/migrations/ragservice/` 新增任务/资产/解析元数据/BM25 索引与代际相关迁移；Python 新增 `ingestion-worker` 入口、`infrastructure/rag/{parsers,ocr,vision,rerank,...}`、内部 worker client；`deploy/docker` 新增 ingestion worker 镜像、自定义 PostgreSQL 17 镜像（pgvector + `pg_textsearch` + 中文分词）、可选 `models` profile（Infinity）。
- 依赖：Go `aws-sdk-go-v2`（S3）、`pgx/v5`、`pgvector-go`、GORM v2、golang-migrate、Viper、testcontainers-go；Python `ingestion` extra（`docling`、`rapidocr-onnxruntime`、`pypdfium2`、`pillow`）、`python-multipart`、`pydantic-settings`、`httpx`；不引入 Redis/Celery、Langfuse SDK、ColPali、PyMuPDF（AGPL 禁用）或云解析默认依赖。
- 契约：新增 `/v1/rag/documents` 多格式上传（`202 + job_id`）、任务查询/事件/取消/人工重试、资产读取/短时 URL、索引重建/代际管理扩展、混合检索响应中的模态/页码/bbox/图片引用/降级标记。
- 数据：仅合成 fixtures；R2 凭证仅 ragservice；PostgreSQL 独立库 `cairn_ragservice`；非破坏性，兼容 I7 表结构与旧接口；R2 测试使用 fake endpoint，生产桶私有。
- 运维：新增任务/租约/资产 GC/模型加载/BM25/HNSW/rerank 降级指标与告警；runbook 覆盖 R2 凭证轮换与一致性核对、模型 revision 升级、索引重建/切换/回滚、备份恢复与延迟 GC。
