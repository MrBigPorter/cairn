# Tasks: add-multiformat-rag

> 本 change 尚未实施；任务完成并验证后勾选。前置：`add-tool-core`、`add-core-loop-closure`、`add-minimal-rag` 已实施并通过验收。实现前必读 `docs/architecture.md`、`docs/database.md`、`docs/contracts.md`、本 change `design.md` 与 `docs/standards/{testing-standards,go-engineering,python-engineering}.md`。

## 1. 契约、配置与数据库基础

- [ ] 1.1 更新 `docs/contracts.md` 与 `contracts/`/fixtures：多格式上传 `POST /v1/rag/documents`（multipart，返回 `202 + document_id/version_id/job_id`）、任务查询 `GET /v1/rag/tasks/{job_id}` 与事件 SSE、取消/人工重试、资产读取/短时 URL、索引重建/代际管理扩展、混合检索响应（模态/页码/bbox/图片引用/RRF 元数据/`rerank_degraded`/`lexical_fallback`）与错误码（`415`/`413`/`422`/`409`/`index_stale`/`model_mismatch`/`parse_corrupt`/`parse_empty`/`limit_exceeded`）；仅合成 fixtures，契约测试读取 `contracts/*.json`
- [ ] 1.2 更新根 `.env.example` 与 `python/.env.example`、配置校验（Go Viper `viper.New()` + 显式 `BindEnv`，Python pydantic-settings）：`R2_ENDPOINT_URL`/`R2_BUCKET`/`R2_ACCESS_KEY_ID`/`R2_SECRET_ACCESS_KEY`、`INFINITY_*`/`MODELS_*`、`VISION_MODE=off|mock|openai`、`TASK_*`（租约/心跳/恢复/并发/重试/退避/轮询/保留）、`INGEST_*` 解析限额（超时/chunk 上限/内嵌图片）、`RAG_*` 上传与解析限额、`RAG_BM25_*`/`RAG_RRF_K`/`RAG_HNSW_*`/`RAG_HYBRID_CANDIDATE_MULTIPLIER`/`RAG_LEXICAL_FALLBACK`/`RERANK_*`、内部令牌与短时 URL TTL；单测覆盖默认/非法/prod 校验（prod 禁止 mock/fake、缺 R2/模型配置启动失败）
- [ ] 1.3 自定义 PostgreSQL 17 镜像（`deploy/docker/postgres/Dockerfile` 等）：固定基础镜像 tag/digest，安装/编译 pgvector、`pg_textsearch`（Tiger Data，锁定版本，`shared_preload_libraries='pg_textsearch'`）与中文分词候选（`zhparser`/`pg_jieba`，按合成评测锁定），创建 `cairn_zh` text_config 与三库/迁移角色/运行时角色（运行时无 DDL）；验证镜像可构建、扩展与配置加载、`/ready` 检查项；模型/扩展 LICENSE 与版本锁定写入 `docs/environment.md`
- [ ] 1.4 新增 `go/migrations/ragservice/` 迁移（golang-migrate 不可变 SQL + embed，expand-contract、事务边界说明）：`rag_assets`、`rag_document_asset_refs`、`rag_tasks`/`rag_task_events`（全部租约/去重/进度/结果字段）、chunk 模态/页码/bbox/资产元数据、队列/租约/dedupe/列表索引、BM25 索引 `idx_chunks_content_bm25`（`content`，`text_config='cairn_zh'`, `k1=1.2`, `b=0.75`）与回退 `tsvector` GIN 索引（仅回退分支）、代际表/归档表迁移与新维度模板；验证空库/上一版本升级/重复/dirty 阻断/约束与索引存在性；更新 `docs/database.md`
- [ ] 1.5 实现/验证中文分词选择合成评测脚本：固定中文/型号/SKU/条款语料，对比 `zhparser` 与 `pg_jieba` 召回/延迟/过滤饥饿与 `EXPLAIN (ANALYZE, BUFFERS)`；记录选择、参数与理由到 `docs/adr/`、迁移与镜像说明；验证 `pg_textsearch` 失败时显式 `tsvector` 词法回退路径可切换/可还原且不称 BM25

## 2. Go ragservice：资产、任务、上传与混合检索

- [ ] 2.1 实现 `internal/modules/rag/storage` R2 资产适配（模块侧端口 + `internal/platform/objectstore` 的 `aws-sdk-go-v2` 单一实现；内容寻址对象键 `tenants/<tenant>/sha256/...`；桶私有；无本地/多后端开关；测试用同一客户端指向内存 fake/S3 兼容 endpoint）与单测/集成测试（上传/读取/删除/签名 URL/凭证缺失/错误端点/对象键注入）
- [ ] 2.2 实现资产与引用仓储（GORM v2 模型 + 同事务参数化 Raw/Exec/Clauses（事务/锁/引用计数）；唯一 `(tenant_id, sha256)`；tombstone；`tenant_id` 前缀索引；SQLSTATE 翻译：`23505`→CONFLICT、`40001`/`40P01` 有界重试）与 PG17 集成测试（并发上传同内容、引用计数、删除/GC 竞态、跨租户隔离、计划检查）
- [ ] 2.3 实现任务仓储与状态机（CREATE/幂等 `dedupe_key`/`FOR UPDATE SKIP LOCKED` 领取/心跳续租 CAS/终态 CAS/过期租约恢复扫描/重试退避/死信/授权人工重试审计/取消/进度事件 seq 分配/清理；所有 SQL 带 ctx 与超时）与 PG17 集成测试（并发 claim 不双跑、失租迟到拒绝、恢复、人工重试、约束冲突、`EXPLAIN` 队列/租约索引）
- [ ] 2.4 实现多格式上传 `POST /v1/rag/documents`（multipart 流式限长、边读边 sha256、MIME 嗅探+魔数校验、租户/认证、限额、拒绝 `.doc`/PPTX/XLSX/伪造类型、先 R2 后事务写资产/文档版本/任务、返回 `202 + job_id`、重复幂等）、任务查询/SSE/取消/人工重试、资产读取鉴权代理/短时签名 URL（TTL、不落日志）、worker 内部拉取/心跳/提交接口（内部短时令牌、仅内部网络、租约校验）；httptest 完整链路与错误映射、脱敏测试
- [ ] 2.5 实现混合检索：BM25 分支（`content <@> to_bm25query('idx_chunks_content_bm25', :query)` 显式引用索引，`EXPLAIN (ANALYZE, BUFFERS)` 验证）、pgvector HNSW 分支（活动代际独立表、`hnsw.ef_search`/`hnsw.iterative_scan`、过滤前置）、显式 `tsvector` 回退分支（标 `lexical_fallback`、不称 BM25）、RRF k=60 融合、`top_k×5` 候选、去重、模型元数据校验（`model_mismatch`/`index_stale` fail-closed）、generation resolver 白名单；PG17 集成测试覆盖中文关键词、语义、租户/状态过滤饥饿、候选不足、跨租户、索引计划、回退分支切换
- [ ] 2.6 实现代际/解析版本治理扩展：注册表新增 parser/chunking/pipeline/vision 元数据、独立代际表与无 HNSW 归档表、影子重建任务（可暂停/续跑/幂等/限流/覆盖率进度）、局部更新与重建并存登记、切换门禁（覆盖率 100%、无待处理任务、评测通过、模型元数据一致）、原子指针切换/审计、保留活动 + 1 旧代际与延迟 GC（失败可重试）、同代际文档归档回退与跨代际回退规则；并发与故障注入集成测试
- [ ] 2.7 实现 ragservice 结构化日志/脱敏/低基数指标（任务状态/最老等待/租约过期/重试/死信/人工重试/解析失败码、资产上传/孤儿/GC、BM25/向量命中、融合候选、零结果、过滤后候选、rerank 降级、活动代际/覆盖率/陈旧 chunk/版本不匹配拒绝、DB 指标/锁等待/事务重试/备份状态）、`/ready` 检查（连接/schema/扩展/`cairn_zh`/活动代际/R2/模型配置，不泄露 DSN/密钥）与告警阈值文档；测试扫描日志/指标无敏感/高基数信息

## 3. Python 解析管线、worker、模型适配与检索编排

- [ ] 3.1 实现 `DocumentParser` 端口与 `DoclingParser`/`pypdfium2` 快路径/RapidOCR/Pillow：文本 PDF、扫描 PDF、DOCX 段落/表格/内嵌图片、PNG/JPG/WEBP 单图；输出统一 chunk 元数据（modality/page_no/bbox/asset_id/heading_path/偏移/parser_version/chunking_version/pipeline_version/hash）；解析子进程隔离与超时/内存/CPU/页数/像素/ZIP bomb/内嵌图片数量/大小限制；合成 fixtures（含损坏/加密/空/恶意）与单测
- [ ] 3.2 实现可选 `VisionClient`（`VISION_MODE=off|mock|openai`）：图片/图表描述、输出长度/脱敏/超时、失败降级 OCR 并标 `vision_degraded`、prod 禁止 mock；MockTransport/httptest 覆盖正/反/超时/取消/畸形输出/伪造响应
- [ ] 3.3 实现 `ingestion-worker` 入口与 `worker_client`（内部短时令牌、拉取任务/心跳/续租/阶段进度/提交结果/取消/优雅关闭；无 DB/R2 凭证；幂等提交与重试；子进程生命周期与 `goleak`/进程泄漏检查）；fake Go 接口与本地契约测试覆盖正/反/并发/取消/失租/重启恢复
- [ ] 3.4 实现模型适配：`EmbeddingClient`（Infinity `/embeddings` + mock，固定元数据 model/revision/归一化/前缀/维度 1024，超时/deadline/重试/`CancelledError` 重抛/脱敏）、`Reranker`（Infinity `/rerank` `bge-reranker-v2-m3` + mock，超时/失败回退 RRF 并标 `rerank_degraded`）、预留 TEI/托管 adapter 说明；单测覆盖维度不符/NaN/超时/5xx/取消/降级/不泄露
- [ ] 3.5 扩展 `domain/rag/retrieval.py` 与 `services/rag_service.py`：混合检索候选消费、rerank 编排、阈值/拒答、去重/同文档上限、context 预算、模态/页码/bbox/图片引用组装与伪造引用校验、任务异步上传/查询/取消/人工重试、代际管理 API，多格式 chunk 校验与限制；单测用 fake 端口覆盖成功/失败/降级/越权/幂等/超限
- [ ] 3.6 更新 mock 服务（dev/test）支持 embeddings/rerank/vision 确定性场景（维度、超时、畸形、降级）；`APP_ENV=prod` 拒绝 mock 测试通过；更新网关 `/v1/rag/*` 路由（上传大小上限、任务/资产/管理接口鉴权、principal/tenant/X-Request-Id/X-Deadline、错误透传与脱敏）；httptest 覆盖 401/403/413/415/超时/上游不可用

## 4. 模型服务与部署编排

- [ ] 4.1 compose `models` profile 接入 Infinity 单容器（BGE-M3 维度 1024 + `bge-reranker-v2-m3`；内部 `/embeddings`/`/rerank`；固定镜像 tag/digest 与模型 revision；`models-cache` 卷；`/ready` 校验；LICENSE/NOTICE 随镜像；资源限制与只读配置）；验证启动/缓存/健康/故障行为
- [ ] 4.2 新增 ingestion worker 独立镜像（Docling/RapidOCR/pypdfium2/Pillow 依赖与模型预置/缓存、非 root、无非必要工具、资源限制、NOTICE/LICENSE、无 DB/R2 凭据）与 `deploy/docker/compose.yaml` 更新（自定义 PostgreSQL 17 镜像初始化扩展/分词/三库/角色、ingestion-worker 服务、R2 fake endpoint、内部网络、健康检查与依赖顺序、迁移先于启动、卷 `pgdata`/`models-cache`）；`compose.prod.yaml` 禁止 mock/fake、固定 tag/digest、凭证仅 ragservice、非 root/cap_drop/资源限制
- [ ] 4.3 扩展备份/恢复/清理脚本与 runbook：`pg_dump`/`pg_restore` 匹配 PostgreSQL 17 主版本覆盖三库、R2 元数据一致性核对/孤儿清单与凭证轮换、GC 清理开发数据（`APP_ENV=prod` 拒绝）；演练 `drill-task-crash.sh`（worker/gateway kill → 租约过期恢复/重试/死信/人工重试）、`drill-r2-consistency.sh`（孤儿/缺失/引用计数）、`drill-model-switch-rollback.sh`（影子重建→门禁→切换→回退→保留 active+1→GC 后拒绝回退）、全栈备份恢复；记录命令、结果与“上次演练日期”

## 5. 测试、评测与文档验收

- [ ] 5.1 编写多格式/混合检索/资产/任务四类测试与 `make test-rag`：Go 单测/fake + testcontainers-go 自定义 PostgreSQL 17 镜像（或 `TEST_DATABASE_URL`，缺环境显式失败、`go test -race ./...`）；Python pytest（pytest-asyncio/cov/import-linter）；E2E 走网关→ragservice→worker→R2 fake→Infinity mock/Infinity→rerank→对话引用；验证无 goroutine/子进程泄漏
- [ ] 5.2 扩展仓库 JSON 评测集与合成 fixtures（文本/扫描 PDF、DOCX 表格/嵌入图片、PNG/JPG/WEBP、损坏/超限、VLM mock、关键词型号、RRF/rerank 降级、页码/bbox/图片引用、跨租户、混合代际拒绝、任务恢复、`tsvector` 回退分支）并接入 `make eval`/`make check`；验证确定性、报告绑定 `(corpus/document_version, pipeline_version, embedding_version, vector_index_version)`、可作为切换门禁
- [ ] 5.3 编写索引/性能计划测试：生成合成大数据（10 万 chunks/任务事件/资产引用）并用 `EXPLAIN (ANALYZE, BUFFERS)` 验证 BM25 与 HNSW 索引命中、过滤前置、租户饥饿、候选池、队列/租约/去重 partial index、`pg_stat_user_indexes` 无冗余索引/意外 seq scan；验证 `hnsw.ef_search`/`hnsw.iterative_scan` 配置效果
- [ ] 5.4 更新文档：`docs/architecture.md`（多格式解析/上传/任务/混合检索/rerank/R2/代际与时序）、`docs/database.md`（资产/任务/索引矩阵/代际/GC/备份恢复）、`docs/contracts.md`/fixtures、`docs/operations.md`（告警阈值/故障目录/runbook/演练矩阵/日期）、`docs/security.md`（MIME/ZIP/子进程/脱敏/凭证边界/内部令牌/Langfuse 映射与数据外发边界）、`docs/environment.md`（镜像/模型 revision/digest/环境变量表）、`docs/testing.md`、`docs/development.md`、`docs/roadmap.md`、`README.md`、ADR（分词选择、`pg_textsearch` 验证与显式回退、模型服务、R2 与任务租约、L7.5 决策）、runbook（`r2-consistency-rotation.md`、`model-revision-upgrade.md`、`rag-index-rebuild.md` 扩展、`embedding-version-switch-rollback.md` 扩展、`postgres-backup-restore.md` 扩展）
- [ ] 5.5 执行故障/安全/恢复演练：解析子进程 OOM/超时、ZIP bomb/像素超限、R2 失败与孤儿/缺失、PostgreSQL 断连/死锁/迁移 dirty、租约过期/死信/人工重试、`pg_textsearch` 验证失败显式回退、reranker/VLM 超时降级、模型元数据漂移 fail-closed、并发局部更新与影子重建、并发切换/回滚/GC、备份恢复与凭证轮换；记录证据并修复发现
- [ ] 5.6 产出 `docs/test-reports/YYYY-MM-DD-add-multiformat-rag.md`（11 章、Requirement 追踪矩阵、七维测试矩阵证据、四类场景与演练、缺陷/结论，无 blocker/critical）并链接到 README/testing/报告索引/本 change
- [ ] 5.7 运行 `make docs-check`、`make check`（含 `make test-rag`、race、e2e、eval、测试报告）与 `openspec validate add-multiformat-rag --strict` 全部通过；提交前独立 fresh 子代理评审并记录 finding 修复；评审后归档

## 6. 集成验收与对抗性反查

### 测试矩阵

> 每行对应 `specs/*/spec.md` 的 `#### Scenario:` 或具体测试；第三列写测试名、命令或 tasks 编号。
> 不适用必须写具体原因，不能写「无 / N/A / 待补」。

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | 四种格式上传/解析/引用、R2 流式代理 `202+job_id`、混合检索 BM25+向量 RRF、Infinity rerank、影子重建切换/回退、任务进度 SSE、确定性 `make eval`；tasks 2.1、2.4、2.5、2.6、3.1、3.4、3.5、4.1、5.1、5.2 |
| 反例 | 覆盖 | 415 不支持/伪造类型、413/422 超限与损坏、400/401/403/404/409、模型元数据不匹配、门禁不足拒绝切换、reranker/VLM 失败降级标记、GC 后回滚拒绝；tasks 1.1、1.2、1.5、2.3、2.4、2.5、2.6、3.2、3.5、5.5 |
| 并发 | 覆盖 | `FOR UPDATE SKIP LOCKED` 任务并发领取不双跑、同 dedupe_key 竞争、租约续期/取消竞争、失租迟到 CAS 拒绝、局部更新与影子重建/切换竞争、并发切换/查询/GC、多 worker 并行、`go test -race ./...`；tasks 2.2、2.3、2.5、2.6、3.3、5.1、5.5 |
| 异常故障 | 覆盖 | 解析子进程超时/OOM、R2 失败与前写后写失败方向、PostgreSQL 断连/死锁/SQLSTATE 映射、迁移 dirty、pg_textsearch 失败显式词法回退、reranker 超时回退 RRF、VLM 降级、模型 OOM/不可用、上游 5xx/超时；tasks 1.5、2.2、2.3、2.5、2.7、3.2、3.4、3.6、5.5 |
| 生命周期 | 覆盖 | 任务租约过期恢复/重试/死信/人工重试、worker kill 续跑、代际影子重建续跑、保留 active+1 与延迟 GC、R2 tombstone/孤儿修复、三库 `pg_dump`/`pg_restore` 恢复、模型升级切换/回退演练；tasks 1.4、2.3、2.6、3.3、4.3、5.5 |
| 数据量 | 覆盖 | 10 万 chunks/任务/资产计划测试、BM25/HNSW `EXPLAIN (ANALYZE, BUFFERS)` 索引命中、过滤前置与租户饥饿、候选池 `top_k×5`、队列/租约/去重 partial index、列表分页/响应上限；tasks 1.4、2.2、2.3、2.5、3.5、5.3 |
| 安全 | 覆盖 | 跨租户资产/任务/引用越权、MIME 嗅探/伪造类型、ZIP bomb/页数/像素/大小限制、解析子进程隔离与文档注入、SQL/查询/generation resolver 注入拒绝、内部令牌/短时 URL 失效、prod 禁 mock/fake、日志/指标/评测脱敏且无高基数标签、R2 凭证仅 ragservice；tasks 1.2、2.1、2.4、2.5、2.6、2.7、3.1、3.2、3.3、3.6、5.5 |

### 动手前三问

- 并发 100 个会怎样：并发上传按 `(tenant_id, sha256)` 与活动 `dedupe_key` 收敛且只生成一份版本；多 worker `FOR UPDATE SKIP LOCKED` 领取不双跑、续租/终态 CAS 拒绝失租结果；局部更新与影子重建/切换、GC 与查询/回滚竞争有事务/门禁/锁与真实 PostgreSQL 并发测试；tasks 2.2、2.3、2.5、2.6、3.3、5.1、5.5。
- 数据 10 万条会怎样：chunk/文件限额与 context 预算防超大响应；BM25/HNSW 索引命中与租户/状态过滤前置（含饥饿测试）、候选池 `top_k×5`、任务队列/租约/dedupe partial index 与列表分页、`EXPLAIN (ANALYZE, BUFFERS)`/`pg_stat_user_indexes` 验证；tasks 1.4、2.2、2.3、2.5、3.5、5.3。
- 进程被 kill 会怎样：上传先 R2 后 DB 的孤儿由 GC/核对清理；任务租约过期恢复/幂等续跑不重复版本；影子重建从检查点续跑、旧活动代际仍可检索；解析子进程被回收；迁移 dirty 阻断 ready、备份恢复与模型切换/回退演练；tasks 1.4、2.2、2.3、2.6、3.3、4.3、5.5。

### 跨层时序三问

- 谁必须先于谁：上传先写 R2 再事务写资产/版本/任务（避免 DB 悬空引用，R2 孤儿由 GC 清理）；worker 先取租约再解析/嵌入，最终由 Go 单事务写不可变版本/chunk/代际向量；新代际覆盖率 100%+无待处理任务+评测通过+模型一致后才原子切换活动指针；检索过滤前置、两路召回同代际/同过滤再 RRF/rerank；见 tasks 2.1、2.4、2.5、2.6、3.3、5.5。
- 一个成功一个失败怎样：R2 成功 DB 失败留下可由核对/GC 清理的孤儿，DB 成功 R2 失败必须回滚事务且不产生可检索版本；解析/embedding 失败不留下半写版本，retry 幂等；reranker 失败回退 RRF 并标记降级，VLM 失败降级 OCR；切换失败/门禁不足保持旧代际活动；见 tasks 2.1、2.2、2.4、2.5、2.6、3.2、3.4、5.5。
- 中间被 kill 留下什么状态：worker 崩溃后租约过期由 Go 恢复扫描重新领取，失租迟到结果被 CAS 拒绝；上传中断不产生已提交记录或留下可清理孤儿；影子重建中断保持 building 可从持久化进度续跑且旧代际可查；GC 中断可重试不误删有引用对象；迁移 dirty 阻止 ready 并按 runbook 修复；见 tasks 1.4、2.2、2.3、2.6、3.3、4.3、5.5。

## Workflow follow-up

- 验证通过后按 README 每阶段固定流程独立评审、产出报告并 `openspec archive add-multiformat-rag`；commit/tag（`i7-5-multiformat-rag`）需用户明确同意后执行。
