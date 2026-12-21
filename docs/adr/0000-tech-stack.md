# ADR 0000：技术栈基线

> 状态：已接受（2026-12-19；2026-12-21 修订 Go HTTP 框架为 Gin；2026-12-22 修订 Go 数据访问为 GORM 单一业务 API，见下）
> 权威范围：本文件锁定 cairn 的运行时、框架、数据、检索、模型服务、存储、异步、测试与部署选型。数据表结构、迁移与索引细则见 [database.md](../database.md)；接口与错误契约见 [contracts.md](../contracts.md)；工程规范见 [standards/](../standards/)。
> 变更规则：任何选型变化先更新本 ADR（新增编号或修订本节并记录日期与原因），再在同一 change 同步 OpenSpec 与依赖文件；不允许代码与规格各自漂移。

## 1. 决策摘要

| 领域 | 选型 | 说明 |
|---|---|---|
| 运行时 | Python 3.12（uv，提交 `uv.lock`）、Go 1.27（`go/go.mod`，模块 `github.com/MrBigPorter/cairn/go`） | 版本随镜像与 CI 锁定 |
| Python API/基础 | FastAPI、uvicorn、pydantic v2、pydantic-settings、httpx、stdlib logging JSON | `python-dotenv` 不再直接使用，`.env` 由 pydantic-settings 统一读取 |
| Python RAG/解析 | `langchain-openai`/`langchain-core` 仅作薄模型适配；Docling + RapidOCR + pypdfium2 + Pillow；可选 VLM 走 OpenAI-compatible 接口（`VISION_MODE=off\|mock\|openai`） | 不引入 LangChain 编排/LangGraph/RAGFlow/Dify；业务规则、引用、阈值、预算、护栏自研 |
| 检索与模型服务 | PostgreSQL 17 + `pg_textsearch`（真 BM25）+ pgvector HNSW 两路召回 → RRF（k=60）→ 候选重排与降级；中文分词在实现首日用合成评测锁定（`zhparser`/`pg_jieba` 候选） | `pg_textsearch` 需 `shared_preload_libraries`，索引与查询共用中文 `text_config`；模型服务默认 Infinity 单容器（BGE-M3 + bge-reranker-v2-m3） |
| Python 测试/质量 | pytest、pytest-asyncio、pytest-cov、ruff、import-linter、jsonschema、mypy、httpx `MockTransport` | mock LLM/embedding/rerank/vision 服务用 FastAPI 实现 |
| Go 基础 | Gin（`gin.New()`，禁用默认 Logger/Recovery，固定 `router.Use` 顺序，release 模式）+ 标准库 `net/http`（底层 `http.Server` 与四类超时）、`log/slog`、Viper（显式 `viper.New()` + `BindEnv` + mapstructure 强类型 + 启动校验）、stdlib crypto/secrets；`x/time/rate`、`x/sync` | 不使用全局 viper 单例；导入时不读环境变量或连 DB；Gin 仅用显式装配，不使用 `gin.Default()` |
| Go 数据 | PostgreSQL 17；GORM v2 是 repository 唯一业务 SQL/事务 API（常规 CRUD 用模型，复杂查询/锁/向量用参数化 `Raw`/`Exec`/`Clauses`）；底层驱动为 pgx v5（仅 `internal/platform/database` 连接池/驱动实现细节）；`golang-migrate` 版本化 SQL + embed | 生产禁用 GORM AutoMigrate 与隐式关联写入；迁移与运行时数据库角色分离；pgx 不作为业务编程接口 |
| Go 测试/质量 | `go test -race`、goleak、golangci-lint（standard 集，见 `.golangci.yml`）；testcontainers-go 启动与 compose 同源的自定义 PostgreSQL 17 镜像；`TEST_DATABASE_URL` 可覆盖 | 缺 Docker/测试库时显式失败，不静默跳过 |
| 解析与图片 | 第一阶段 OCR + 可选 VLM 描述文本嵌入（复用 pgvector） | 暂不引入 ColPali/多模态向量；云解析只保留 parser 端口 adapter |
| 存储/异步 | Cloudflare R2（S3 API，`aws-sdk-go-v2` 单一实现）；PostgreSQL 任务表 + `FOR UPDATE SKIP LOCKED` 租约；Python 无状态 worker | 不做本地存储后端切换；不引入 Redis/Celery；R2 凭证只在 Go `ragservice` |
| 观测与部署 | slog/JSON 日志、低基数 `/metrics`；多阶段非 root Dockerfile；API 与 Docling ingestion worker 镜像分离；compose 内自定义 PostgreSQL 17 镜像 | 镜像与模型 revision 锁定 tag/digest；预置/缓存模型附 LICENSE/NOTICE |
| 评测与可观测 | 仓库 JSON 评测集为 SSOT + 确定性 `make eval` + 测试报告；span/req_id 字段对齐 OpenTelemetry GenAI 语义 | 当前不引入 OTel/Prometheus/Loki/Langfuse 依赖；记录 Langfuse 核心概念映射，后续单独立项 |
| 明确后置/不做 | Redis/消息队列、SaaS 云解析默认化、ColPali/多模态向量、OTel/Prometheus/Loki、K8s/Helm、云 CI/镜像仓库、配置中心、契约代码生成、pre-commit/CI 流水线 | 见 §5 |

## 1.1 修订记录

- **2026-12-21 — Go HTTP 框架由标准库 `ServeMux` 修订为 Gin**：原因是在保持统一错误体、`req_id`、脱敏日志与固定中间件顺序约束的前提下，复用 Gin 的路由分组、`router.Use` 声明式中间件与 `ShouldBindJSON`（validator）能力，避免手写绑定/链路胶水；底层仍由 `http.Server` 提供监听、四类超时与优雅关闭。约束：必须 `gin.New()`（禁止 `gin.Default()`/`gin.Logger()`/`gin.Recovery()`）、release 模式与 `EnableDecoderDisallowUnknownFields` 由 `internal/platform/httpx.Configure()` 经 `sync.Once` 统一设置（composition root 通过 `gateway.NewServer` 触发，不依赖 `GIN_MODE`）、`RedirectTrailingSlash=false`、`RedirectFixedPath=false`、`HandleMethodNotAllowed=true`、405/404 返回统一错误体并保留 `Allow` 头。详见 [go-engineering.md](../standards/go-engineering.md) §2。
- **2026-12-22 — Go 业务数据访问统一为 GORM v2**：原因是一期实现直接用 pgx 编写全部仓储与事务，与 ADR 声明的 GORM 技术栈漂移，且双数据访问路径增加模型/事务/错误翻译分叉。约束：Go repository 的唯一业务 SQL/事务 API 是 GORM v2——简单 CRUD 用 `repository/model` 模型与显式列投影，复杂 SQL（CTE、`unnest`、窗口函数、JSONB、`FOR UPDATE`/`SKIP LOCKED`、向量查询）在同一 GORM 事务句柄内用参数化 `Raw`/`Exec`/`Clauses`；pgx 只存在于 `internal/platform/database` 的 `pgxpool`/`stdlib` 驱动实现内部，不暴露给仓储、service、CLI 装配或测试作为业务 SQL API；禁用 AutoMigrate、隐式关联写入与 GORM 默认事务（`SkipDefaultTransaction`），关闭 SQL 参数日志。GORM 不直接覆盖的 pgx 独占特性（`CopyFrom`、原生 `Batch`、`LISTEN/NOTIFY`）当前不使用，未来若确需必须另立变更并修订本 ADR。详见 [database.md](../database.md) §1 与 [go-engineering.md](../standards/go-engineering.md) §5。

## 2. 关键决策与理由

### 2.1 数据层统一为 PostgreSQL 17

- **决策**：I5 起所有服务数据统一使用 PostgreSQL 17，每服务独立数据库、独立迁移目录与独立角色；不再使用嵌入式单机数据库或裸 `database/sql` 驱动。
- **理由**：单套数据库模型覆盖事务、唯一约束、`FOR UPDATE`/`SKIP LOCKED`、并发写入与向量检索；避免从嵌入式单机库二次迁移到 PostgreSQL 的语义分叉；pgvector + `pg_textsearch` 可在同库完成向量与 BM25 混合召回。
- **边界**：GORM v2 是 repository 唯一业务 SQL/事务 API，常规 CRUD 用模型，复杂 SQL/锁/向量检索在同事务内用参数化 `Raw`/`Exec`/`Clauses`（驱动为 pgx v5，仅平台层内部使用）；migration 使用 `golang-migrate` 独立 SQL 文件并 `embed`，生产禁用 AutoMigrate。具体职责、版本策略与索引矩阵见 [database.md](../database.md)。
- **替代方案**：嵌入式单机数据库仅适合单机小数据，无法满足并发锁、任务租约与混合检索；单独引入向量库/搜索服务（Qdrant/Elasticsearch）增加一致性与运维成本，后置。

### 2.2 BM25 使用 `pg_textsearch`

- **决策**：默认 BM25 由 Tiger Data 的 `pg_textsearch` 提供（PostgreSQL License），版本/镜像锁定；索引与查询共用中文 `text_config`（`zhparser`/`pg_jieba` 在实现首日用合成语料对比选定并固化为迁移配置）。
- **理由**：原生 `tsvector + ts_rank/ts_rank_cd` 缺少 IDF、词频饱和与字段长度归一化，不是 BM25，不能以 BM25 名义宣称；`pg_textsearch` 提供标准 BM25 打分与独立索引。`pg_search`（AGPL-3.0）与 VectorChord-BM25（许可表述不一致，存在 AGPL/Elastic License v2 与 Apache 声明冲突）不默认引入。
- **回退条件**：若 `pg_textsearch` 在自定义 PostgreSQL 17 镜像中无法稳定构建，或中文 `text_config` 无法验证，则降级为原生 `tsvector` 词法召回，并在文档/代码中明确标注为“词法召回（非 BM25）”，同时回写本 ADR 记录偏差与后续计划。
- **要求**：自定义 PostgreSQL 17 镜像固定 base image、pgvector、`pg_textsearch`、分词扩展版本/digest，`shared_preload_libraries` 包含 `pg_textsearch`；`/ready` 校验扩展与 `text_config` 存在性。

### 2.3 Python 薄库路线与解析

- **决策**：模型调用用 `langchain-openai`/`langchain-core` 做协议适配；编排、工具循环、状态机、RAG 业务规则、引用、阈值、预算与护栏全部自研。解析使用 Docling 为主，pypdfium2 做原生数字 PDF 快路径与页面渲染，RapidOCR 处理扫描件，Pillow 处理图片；可选 VLM 通过 OpenAI-compatible 接口生成图片/图表描述并作为文本嵌入。
- **理由**：解析质量与版面/表格覆盖优先；薄库便于测试与替换，不把核心业务锁进重型编排框架；第一阶段复用文本向量，避免多模态向量带来额外索引与评测复杂度。
- **许可与替代**：Docling 代码 MIT；所用模型需 Apache-2.0/CDLA 等可商用许可并随镜像保留 NOTICE（实现时逐模型确认，尤其 TableFormer）；RapidOCR Apache-2.0；pypdfium2 BSD/Apache 系；禁止默认引入 AGPL 的 PyMuPDF。暂不默认 ColPali/多模态向量；云解析只保留 parser 端口 adapter，不作为默认路径。
- **端口预留**：`EmbeddingClient`、`Reranker`、`VisionClient`、Parser adapter；接口可切换 Infinity/TEI/托管 API，但默认实现与 mock 行为固定。

### 2.4 模型服务与版本一致性

- **决策**：默认自托管 Infinity 单容器提供 `BAAI/bge-m3` embedding 与 `BAAI/bge-reranker-v2-m3` rerank，端点 `/embeddings`、`/rerank`；模型 revision、池化/归一化与查询/文档前缀规则固定并登记到 `rag_embedding_versions`。默认 embedding 维度为 1024。
- **理由**：统一 OpenAI-compatible/标准端点、单容器降低运维成本；版本化注册表与独立代际表支持模型/维度变更的回滚（见 [database.md](../database.md) §4）。
- **mock**：测试默认确定性 mock；生产 `APP_ENV=prod` 禁止 mock。任何模型 revision、预处理、维度或 HNSW 参数变化都创建新版本并走影子重建、评测、活动指针切换与回退流程，不做静默替换。

### 2.5 配置管理

- **Go**：Viper 仅使用 `viper.New()` 局部实例，对每个配置键显式 `BindEnv`，`Unmarshal` 到强类型结构并逐项校验；优先级固定为默认值 < 非密钥可选文件 < 本地开发 `.env` < 进程环境；生产密钥只从环境变量读取；失败即退出并一次报告全部非法项。
- **Python**：pydantic-settings 统一读取环境与本地 `.env`（不再单独引入 `python-dotenv`），配置对象经 composition root 注入；`APP_ENV=prod` 拒绝 mock/弱密钥/调试开关。
- **理由**：避免全局单例和隐式环境读取，保证配置可测试、可审计、可复现；完整变量表见 `docs/environment.md`（I5 落地）与 `.env.example`。

### 2.6 存储与异步

- **决策**：原文件与图片直接写 Cloudflare R2（S3 API，`aws-sdk-go-v2`），不做本地/S3 双实现或 `ASSET_STORE` 开关；对象键按租户隔离且内容寻址；私有桶，读取经 Go 鉴权代理或短时签名 URL；元数据/引用计数存 PostgreSQL，删除/替换按引用 GC；Go `ragservice` 持有唯一 R2 凭证，Python worker 只使用内部短时 URL/流。上传默认走 Go 鉴权流式代理，返回 `202 + job_id`；预签直传后置。
- **异步**：PostgreSQL 任务表保存状态、租约、重试与去重字段，使用 `FOR UPDATE SKIP LOCKED` 租约；Go `ragservice` 唯一写者，Python 无状态 worker 幂等执行。不引入 Redis/Celery。
- **理由**：R2 无出口费用、与 S3 API 兼容；DB 任务表复用事务与观测能力；Python 不直连 DB 的边界保持单一写者。

### 2.7 测试与质量

- Go 使用 `go test -race`、goleak、golangci-lint standard 集；PostgreSQL 仓储与迁移测试使用 testcontainers-go 启动与 compose 同源的自定义 PostgreSQL 17 镜像（`TEST_DATABASE_URL` 可覆盖外部测试库），Docker/数据库不可用时显式失败。
- Python 使用 pytest + pytest-asyncio + pytest-cov + ruff + import-linter + mypy + jsonschema；HTTP 测试用 httpx `MockTransport`；mock 模型服务以 FastAPI 实现覆盖 chat（流式/工具调用/畸形输出/慢响应）、embedding、rerank、vision，场景由确定性脚本驱动。
- 契约测试读取 `contracts/*.json`；真实模型 smoke `RUN_REAL_LLM=1` 默认跳过。测试规则以 [testing-standards.md](../standards/testing-standards.md) 为准。

### 2.8 评测与可观测

- 评测用例以仓库 JSON 为唯一事实来源，确定性 `make eval` 与测试报告独立于真实模型；不做 LLM-as-judge 确定性门禁。
- 日志、指标、span 字段按 OpenTelemetry GenAI 语义设计，便于后续导出；当前不引入 OTel/Prometheus/Loki SDK。
- Langfuse 核心概念（trace/span、dataset、experiment run/eval run、score、annotation queue）记录为后续可选接入映射；当前不加入 Langfuse 依赖、自托管服务或云依赖，后续单独立项决定“可选同步或自研轻量账本”。外发与脱敏边界沿用 [contracts.md](../contracts.md) 与 `docs/security.md`：不发送原始密钥、完整 prompt、未授权文档内容或 PII。

## 3. 许可与合规注意

| 组件 | 许可/状态 | 处理 |
|---|---|---|
| Docling | MIT | 可用，随镜像保留 NOTICE/许可文本 |
| BGE-M3 / bge-reranker-v2-m3 | 以模型卡为准（Apache-2.0/CDLA 等可商用）；实现时确认具体 revision | 锁定 revision 并附许可文件 |
| RapidOCR | Apache-2.0 | 可用 |
| pypdfium2 | BSD/Apache 系 | 可用 |
| pg_textsearch | PostgreSQL License | 默认 BM25 实现 |
| pgvector | PostgreSQL License | 默认向量索引 |
| pg_search | AGPL-3.0 | 不默认引入 |
| VectorChord-BM25 | 许可表述存在冲突（AGPL/Elastic License v2 与 Apache 声明） | 不默认引入 |
| PyMuPDF | AGPL | 禁止默认引入 |
| zhparser / pg_jieba | 需在选型验证时确认许可与镜像分发方式 | 验证后固化并记录 |

## 4. 版本锁定规则

1. 依赖版本以 `python/uv.lock`、`go/go.mod`（及 `go.sum`）与容器镜像 digest 为准；不在文档中把浮动版本号当锁。
2. 自定义 PostgreSQL 17 镜像、Infinity 镜像、Python 基础镜像与 Go 运行时镜像固定精确 tag/digest；升级须单独变更并跑迁移/检索回归。
3. 模型 revision、维度、归一化/前缀、分词配置改变必须创建新的 `embedding_version`/`vector_index_version`（见 [database.md](../database.md) §4），不得原地覆盖。
4. 新增依赖须有明确使用点、许可确认与测试；不残留未使用的 `go.mod` 依赖。

## 5. 后置与不做清单

- 供应链与安全工具：`pip-audit`、`govulncheck`、密钥扫描、SBOM/镜像扫描；pre-commit/CI 流水线暂不做。
- 容量与压测：k6/Locust/hey 及目标阈值待真实模型与数据后确定。
- 观测平台化：OTel SDK/Prometheus/Loki 与 Langfuse 接入或自研轻量账本，后续单独立项。
- 可选评测工具：Ragas/DeepEval/Promptfoo 仅作离线补充，不取代仓库固定评测集与确定性门禁。
- 备份保留/跨区容灾与 R2 生命周期细化；上传恶意文件扫描按部署环境需要再加。
- 其他：Redis/消息队列、SaaS 云解析默认化、ColPali/多模态向量、K8s/Helm、云 CI/镜像仓库、配置中心、契约代码生成、多租户/RBAC 平台化。

## 6. 关联文档

- [database.md](../database.md)：数据所有权、表/迁移/版本、索引矩阵、观测、回退与恢复。
- [architecture.md](../architecture.md)：架构边界与路线。
- [contracts.md](../contracts.md)：接口、错误与日志契约。
- [standards/go-engineering.md](../standards/go-engineering.md)、[standards/python-engineering.md](../standards/python-engineering.md)、[standards/testing-standards.md](../standards/testing-standards.md)。
