# 数据库设计与数据治理基线

> 状态：初版基线（2026-12-19）——权威定义数据所有权、schema/migration 版本、不可变文档版本、索引、事务/任务租约、可观测性、备份恢复与回退。技术选型见 [ADR 0000](adr/0000-tech-stack.md)；接口与错误契约见 [contracts.md](contracts.md)；测试规则见 [standards/testing-standards.md](standards/testing-standards.md)。
> 实现阶段随各 change 扩展表结构与迁移，但不得绕过本文件的基线约束；变更需同步更新本文件与对应 change。

## 1. 数据所有权与 PostgreSQL 边界

- **单写者**：每个数据库/存储只有一个服务写。Python 不持有数据库连接，只通过 Go API/契约读写。
- **服务独立数据库与迁移目录**：

| 服务 | 数据库 | 迁移目录 | 数据 |
|---|---|---|---|
| `gateway` | `cairn_gateway` | `go/migrations/gateway/` | 会话、消息、事件、审批、转人工、任务、幂等、审计事件（I6/I8；`audit_events` 归 `audit` 模块） |
| `toolservice` | `cairn_toolservice` | `go/migrations/toolservice/` | 工具索引/文件索引、幂等（I5；`audit_events` 归 `audit` 模块） |
| `ragservice` | `cairn_ragservice` | `go/migrations/ragservice/` | 文档、版本、chunk、向量代际、embedding 版本、任务、资产元数据（I7/I7.5；`audit_events` 归 `audit` 模块） |

- **模块→表所有权登记**（迁移目录按数据拥有服务划分，表按能力模块归属；新增表/迁移前先在此登记归属模块与拥有服务，禁止跨模块 JOIN/直读他模块表）：

| 模块 | 拥有服务 / 数据库 | 迁移目录 | 表范围（当前或规划） |
|---|---|---|---|
| `identity` | gateway / `cairn_gateway` | `go/migrations/gateway/` | `apps`、`api_keys`（`scopes` 约束允许 `im`/`im_admin`，`0006_identity_admin_scope`）、`app_identity_sources`、`accounts`、`external_identities`、`principals`（平台身份与访问控制） |
| `im` | gateway / `cairn_gateway` | `go/migrations/gateway/` | B1：`participants`（IM 参与者投影）；B2 五表：`conversations`、`conversation_members`、`conversation_sequences`、`messages`、`message_idempotency`；B3 两表：`im_capability_policy_versions`、`im_capability_policy_heads`（均按 `app_id` 隔离）；以上均由 `im` 模块独占读写，禁止跨模块 JOIN/直读；B4–B7 outbox/群生命周期/动作已读/附件表待后续登记 |

- **IM B2 五表权限与不变式**（`0003_im_messaging_baseline`）：`conversations`、`conversation_members`、`conversation_sequences` 运行时角色 `cairn_runtime` 仅 `SELECT/INSERT/UPDATE`（无 `DELETE`/DDL）；`messages`、`message_idempotency` 为 append-only，运行角色仅 `SELECT/INSERT`（无 `UPDATE/DELETE`/DDL）；迁移角色负责建表、约束与授权，生产只执行 `golang-migrate`。消息按 `(conversation_id, seq)` 唯一、同会话单调递增，`message_idempotency` 以 `(app_id, principal_id, operation, idempotency_key_hash)` 为作用域并仅存哈希；会话、成员与消息所属会话由含 `app_id` 的复合外键保证同 app；消息发送者经 `(conversation_id, sender_participant_id)` 引用成员，同 app 一致性由会话与成员的复合外键传递保证。
- **IM B3 能力策略权限与不变式**（`0005_im_capability_policy_baseline`）：`im_capability_policy_versions` 以 `(app_id, version)` 为主键，为 append-only 不可变快照，运行时角色 `cairn_runtime` 仅 `SELECT/INSERT`（无 `UPDATE/DELETE`/DDL）；`im_capability_policy_heads` 以 `app_id` 为主键并通过 `(app_id, current_version)` 复合外键引用同 app 版本行，运行时角色仅 `SELECT/INSERT/UPDATE`（无 `DELETE`/DDL）。版本快照 `snapshot` 为 JSON object 且 `pg_column_size <= 65536`，`snapshot_hash` 固定 32 字节；操作者三元组（`created_by_principal_id`/`created_by_principal_type`/`request_id`）全空表示系统基线、全非空表示操作者更新，`request_id` 1–128 字符且去首尾空白/无控制字符。
- **identity 管理 scope**（`0006_identity_admin_scope`）：`api_keys_scopes_chk` 放宽为 `scopes <@ ARRAY['im','im_admin']`；down 迁移先删除仅含 `im_admin`（不含 `im`）的不可用 key，并将混合 key 的 `im_admin` 移除后再恢复原约束。
- **audit `audit_events` 权限与不变式**（`0004_audit_events_baseline`，归 `audit` 模块，gateway 库）：append-only，运行时角色仅 `SELECT/INSERT`（无 `UPDATE/DELETE`/DDL）；`metadata` 必须为 JSON object；操作者 `actor_principal_id`/`actor_principal_type` 成对为空或成对非空，主体类型限定五类；`request_id` 1–128 字符且去首尾空白/无控制字符；索引 `(app_id, created_at DESC)` 与 `(app_id, event_type, created_at DESC)`。
| `conversation` | gateway / `cairn_gateway` | `go/migrations/gateway/` | 规划 I6：会话状态、审批、转人工、流式状态 |
| `task` | 对应拥有服务（gateway/toolservice/ragservice） | 对应 `go/migrations/<service>/` | 规划 I8：长任务、进度、租约 |
| `audit` | 各服务自有 | 对应 `go/migrations/<service>/` | 各服务 `audit_events` 审计表（append-only；gateway 库已由 `0004_audit_events_baseline` 落地） |
| `tool` | toolservice / `cairn_toolservice` | `go/migrations/toolservice/` | 规划 I5：工具索引/文件索引、幂等（不含 `audit_events`） |
| `rag` | ragservice / `cairn_ragservice` | `go/migrations/ragservice/` | 规划 I7/I7.5：文档/版本/chunk/向量代际/任务/资产元数据（不含 `audit_events`） |

- 单 PostgreSQL 17 实例，每服务独立数据库；**禁止跨服务 SQL、跨库 JOIN 与外键**。服务间只通过契约交互。
- SQL 只存在于模块 `repository/`；跨模块 `adapter/` 只做端口适配，不直接持有 pgx/GORM 或写 SQL，需要持久化时调用本模块 repository（事务通过消费方定义的 neutral 事务端口传递）。`repository/model` 仅放本模块 DB 行/GORM record/表名且仅由 repository 导入；跨模块协作走消费方 `domain` 端口与提供方 `adapter/`，不共享表或 JOIN。审计事件由业务模块在自身 domain 定义审计端口、`modules/audit/adapter` 实现，写入本服务 `audit_events`；禁止业务模块直接 import audit service/handler 或自写 `audit_events` SQL。
- 数据库角色分离：迁移角色拥有 DDL 权限，运行时角色只有 DML/必要序列权限，无 DDL、非超级用户；运行时角色不跨服务授权。
- 所有业务表带 `tenant_id`（或通过不可变父表可推导且有复合外键约束）；唯一约束与查询索引以 `tenant_id` 为前缀；应用层强制租户条件。
- 标识、时间、JSON：ID 由应用生成 UUIDv7 或带前缀 ID；时间列用 `TIMESTAMPTZ` 且全存 UTC；API JSON 时间统一 UTC ISO-8601；JSONB 只存有明确 schema 的元数据，不承载无约束大对象。
- ORM 边界：GORM v2 是 Go repository 的唯一业务 SQL/事务 API。常规 CRUD 用 `repository/model` 模型与显式列投影；复杂 SQL（CTE、`unnest`、窗口函数、JSONB、`FOR UPDATE`/`SKIP LOCKED`、向量查询）在同一 GORM 事务句柄内用参数化 `Raw`/`Exec`/`Clauses`；pgx v5 仅作为 `internal/platform/database` 的连接池/驱动实现细节，不向仓储、service、CLI 或测试暴露业务 SQL API；禁用 GORM AutoMigrate、隐式自动关联写入与默认事务（`SkipDefaultTransaction`），关闭 SQL 参数日志；生产只执行 `golang-migrate` 迁移。
- Model 列类型与 mapper：`repository/model` 字段直接对应 PostgreSQL 列类型——非空 `uuid` → `uuid.UUID`，可空 `uuid` → `*uuid.UUID`，可空 `text` → `*string`，`jsonb` → `database.JSONB`，`text[]` → `database.TextArray`；`database*` 标量类型由 `internal/platform/database` 提供，不暴露 `pgx`/`pgtype`。model 只用于数据库行读写，domain/HTTP 边界继续使用 `string` 等基础类型，UUID、指针、JSONB 字节与数组的转换只在 repository mapper 发生一次。SQL 投影与参数不得为类型不匹配写 `::text`、`::uuid`、`COALESCE(..., '')`、`meta::text`、`array_to_json(scopes)::text` 等翻译；仅当驱动/复杂 SQL 确实要求时保留必要 cast，并在紧邻位置注释原因。UUID 入口统一经 `database.ParseUUID` 保持现有校验语义。
- 连接池与超时在 composition root 配置：每服务独立 `MaxOpenConns`/`MaxIdleConns`/连接寿命，设置 `statement_timeout`、`lock_timeout`、`idle_in_transaction_session_timeout`，均受请求 deadline 约束；连接预算与容量表写入 `environment.md`/`operations.md`。

## 2. Schema 版本与 migration

- 迁移文件按顺序编号并记录于 `schema_migrations`（golang-migrate 维护）；**合并后不可修改**，修复只能追加新迁移。
- DDL 只存在于迁移文件；seed 不进入迁移，放 `scripts/` 且校验 `APP_ENV != prod`。
- 服务启动前校验 schema 版本与必需扩展（`vector`、`pg_textsearch`、中文分词扩展与 `text_config`），不兼容 fail-fast；`/ready` 返回安全状态，不暴露 DSN、连接串或内部细节。
- 默认向前追加（forward-only），使用 expand-contract 保证 N-1 应用可运行；破坏性 drop/rename 拆到后续版本，且前有已验证备份/恢复点。down migration 保留但主要用于本地/测试及经评审的应急；生产回退优先回退应用或前滚修复，不盲目 down。
- 大表索引使用 `CREATE INDEX CONCURRENTLY` 或独立维护流程，不能放在普通事务 migration 内；批量回填分批幂等并可续跑。
- 每个迁移需说明事务边界、失败行为（dirty 状态处理、服务不 ready 或 fail-fast）及回退/前滚方案。
- **迁移测试矩阵**：空库全量升级；从上一版本升级；重复执行/幂等；失败注入不留下半套 schema；扩展与中文 `text_config` 存在性；并发索引构建步骤；dirty 状态恢复路径。

## 3. 数据模型与不可变版本

### 3.1 文档、版本与 chunk

- `rag_documents`：稳定文档身份、租户、当前活动文档版本指针、状态、来源元数据。
- `rag_document_versions`：不可变版本行，至少含 `document_id`、`version_no`、`content_hash`、R2 对象键、`parser_version`、`chunking_version`、`pipeline_version`、状态与时间；**不绑定 embedding 模型**。
- `rag_chunks`：引用不可变 `document_version_id` 与 `chunk_index`，保存文本、结构元数据（`modality/page_no/bbox/asset_id` 等多格式扩展字段）与检索所需派生信息。
- **局部文档更新**：仅重嵌入该文档当前活动版本并写入当前活动向量代际对应表，事务内切换文档活动版本指针；旧文档版本与旧向量移入归档表。
- **整体更新**：创建新 embedding/vector index 代际，异步影子重建后切换活动指针；重建期间局部更新继续写当前活动代际，并在同事务内将待嵌入任务加入构建中的新代际。
- 回退是活动指针切换或重新激活旧版本，不在原行上改内容/向量。embedding 模型、维度或 HNSW 参数变化通过新版本/新表重建后切换，禁止混用不同模型/维度的向量。
- 任务 payload 绑定 `document_version_id` 与 pipeline 配置哈希；幂等键包含内容哈希、模型/revision、parser/chunk 版本；重试不覆盖其他版本半成品。
- 删除先写 tombstone 使检索不可见，再按引用计数异步清理 chunk 与 R2 对象；清理失败可重试，R2/PostgreSQL 一致性由核对任务修复并写审计事件。

### 3.2 schema 版本与元数据

- `rag_index_meta`/等价注册表记录 `schema_version`、活动 embedding 模型/revision/维度等只读快照；维度默认 1024（BGE-M3），不保留旧默认维度与维度占位替换。维度变更必须走新表/新代际流程并写入 runbook。
- 版本相关数据分四类建模：`schema_version`（DDL）、`document_version`（原文/解析/切分）、`embedding_version`、`vector_index_version`；不能只靠文档 `version` 或 `embedding_model` 字符串。

## 4. 向量与索引版本管理

### 4.1 版本注册表

`rag_embedding_versions` 记录：

- embedding 模型 key、revision/权重校验、tokenizer/归一化/查询前缀、维度、距离度量、精度；
- vector index：pgvector 扩展版本、HNSW 参数（默认 `m=16, ef_construction=64`）、构建代次、源向量版本、构建时间/状态；
- 状态（`building`/`active`/`retired`/`archived`）、评测报告引用、存储定位字段（独立表/分区名由 migration 预建，运行时无 DDL）。

活动指针唯一。**MVP 为每个 ragservice 部署单一全局活动代际，所有租户对齐**；表结构与仓储解析允许未来扩展按租户活动指针或 release 清单。

### 4.2 独立代际存储与归档

- 每个 embedding 代际使用独立向量表/分区（如 `rag_embeddings_g<id>`），维度在建表时固定；表内只放当前活动文档版本的 chunk 向量，并建独立 HNSW 索引。
- 旧文档版本向量归档到无 HNSW 的归档表以支持同一代际内局部回退；归档向量不得污染活动 HNSW。
- 保留策略：活动代际 + **1 个旧代际**（以及回退窗口内旧模型 endpoint/权重仍可用）；窗口后 GC 旧代际与旧索引。切换与回退写审计事件与 runbook。

### 4.3 整体重建、局部更新与切换

1. 新模型、新切分或新 HNSW 参数创建新 `embedding_version` 和/或 `vector_index_version`，生成新表/分区；
2. 任务表异步影子重建（可暂停、续跑、幂等、限流、覆盖率进度），在独立表/分区上 `CREATE INDEX CONCURRENTLY` 构建 HNSW；
3. 重建期间局部文档更新继续写活动代际，并向构建中的新代际排队；
4. 切换门禁：新代际对全部活动文档版本覆盖率 100%、无待处理任务、离线评测通过；短事务内锁活动指针行并原子切换；
5. 失败或指标退化切回旧版本；HNSW 参数变化不能仅 `REINDEX` 后静默替换，必须创建新 index generation 并记录调优依据。

### 4.4 查询一致性

- 一次检索只能使用一个活动 `embedding_version`；查询向量必须由完全相同模型 revision、预处理、归一化和维度生成；服务端校验模型元数据，不匹配 fail-closed（`index_stale`/结构化降级）。
- 重建期间旧模型继续服务查询，新模型只做批量重嵌入（Infinity 多 revision 或临时第二容器）。
- 跨 embedding 代际的文档回退必须重新嵌入或回退代际指针，禁止跨代复用向量。

### 4.5 扩展预留

- `rag_embedding_versions` 用存储定位字段指向独立表/分区，查询通过 Go 仓储的 generation resolver 解析，不把表名写死在业务 SQL。
- 模型、解析器、reranker、VLM 已有端口；未来可增加 per-tenant 活动指针、knowledge release 快照或其他模型/索引实现，但不提前构建通用插件框架。

## 5. 索引矩阵（最低要求）

命名遵循 `idx_<table>_<purpose>` / `uq_<table>_<purpose>`；避免冗余索引与写放大；上线前用 `pg_stat_user_indexes`、`pg_stat_statements`（测试/预发）确认无意外 seq scan 与冗余索引。生产不在临时手工建索引，索引重建/模型切换按 runbook 执行。

| 对象 | 索引/约束 | 查询与验证 |
|---|---|---|
| chunk 文本 BM25 | `CREATE INDEX idx_chunks_content_bm25 ON rag_chunks USING bm25(content) WITH (text_config='cairn_zh', k1=1.2, b=0.75)`；查询用 `content <@> to_bm25query('idx_chunks_content_bm25', :query)` 显式引用索引 | 与租户/状态过滤、候选池（`top_k×5`）一起用 `EXPLAIN (ANALYZE, BUFFERS)` 验证命中；测试过滤后候选不足/租户饥饿，必要时评估 partial index/分区；不得把全局 IDF 或 `ts_rank` 称作 BM25 |
| 独立代际向量表/分区 | `rag_embeddings_g<id>.embedding vector(1024)`（每代独立表/分区，维度固定；不同维度新表）+ `USING hnsw (embedding vector_cosine_ops) WITH (m=16, ef_construction=64)`；参数/代次记入注册表；每查询设置 `hnsw.ef_search`，过滤查询启用 pgvector >=0.8 `hnsw.iterative_scan` | 活动表只含活动文档版本，验证归档不污染 HNSW；过滤前后召回/延迟/索引命中；模型/维度改变走影子重建+指针切换 |
| chunk 关系与约束 | 唯一 `(document_version_id, chunk_index)` → `uq_rag_chunks_version_index`；`(tenant_id, document_version_id)`；按读取模式补 `(tenant_id, document_id, chunk_index)`；所有 FK 建索引 | 版本删除/切换、列出 chunk、回退查询走索引 |
| document/version | 唯一 `(document_id, version_no)`；每文档仅一个活动版本 partial unique；`(tenant_id, status, updated_at)` | 列表、活动版本查询、并发切换活动版本测试 |
| 任务表 | 队列 partial `(next_run_at, id) WHERE state IN ('queued','retry')`；租约 `(lease_until) WHERE state='running'`；活动状态 `dedupe_key` 唯一 partial；`(tenant_id, created_at DESC)` | 并发 worker 用 `FOR UPDATE SKIP LOCKED` 抢锁、过期租约回收、重试/退避/清理真实 Postgres 并发测试 |
| 资产/审计/幂等 | 资产唯一 `(tenant_id, sha256)`/对象键；引用关系索引；审计 `(tenant_id, created_at DESC)`；幂等过期清理索引 | 引用计数/GC、删除后不可见、审计不可被普通更新、清理查询走索引 |

### 5.1 任务表与租约

任务表字段至少包含：`state`、`lease_until`、`attempt`、`heartbeat_at`、`next_run_at`、`dedupe_key`、`error_code`、`payload`、`tenant_id`、时间戳。租约获取使用 `FOR UPDATE SKIP LOCKED`；支持过期租约回收、有界指数退避、死信/人工重试、完成清理与进度查询。Go `ragservice`/`gateway` 为唯一写者；Python worker 幂等执行，不持有 DB 连接。

## 6. 事务、错误与幂等

- 事务边界在用例/service 层；repository 提供 `WithTx`/事务句柄；所有 SQL 接收 `ctx` 并透传超时/取消。
- 参数化 SQL，禁止拼接；显式列投影，不 `SELECT *`。
- 驱动错误在 repository 翻译为 domain 错误：唯一冲突 `23505` → CONFLICT；序列化失败 `40001` 与死锁 `40P01` 回滚后有界重试；外键冲突映射为校验/冲突；DB 不可用/超时映射为上游/服务不可用，避免误判业务错误；「更新影响行数」区分 404/403/409。
- 多行更新固定顺序以避免死锁；所有外部请求幂等键与唯一约束配合，重放无重复副作用。

## 7. 可观测性、健康检查与回退

### 7.1 指标与日志

- 连接池使用/等待、按操作聚合的查询延迟与 SQLSTATE 类错误、慢查询、锁等待/死锁、事务重试、autovacuum/死元组/索引膨胀、索引扫描命中、磁盘/WAL 与备份状态。
- 数据结构与任务：schema/migration 版本、必需扩展状态、活动 embedding 模型/revision/维度、任务各状态数量与最老任务等待、租约过期/重试/死信、R2 孤儿与 GC 失败；检索分支命中数（BM25/向量）、RRF/rerank 降级次数、零结果率、过滤后候选数；可按版本/模型聚合。
- 禁止把 `tenant_id`/文档 ID 作为指标标签；SQL 文本与参数不进日志/标签/span 属性；`pg_stat_statements` 仅用于受控排障。
- repository/事务 span 带 `db.system=postgresql`、数据库名、操作名、行数、SQLSTATE，不带 SQL 参数/内容/向量；JSON 日志带 `req_id` 与租户可追溯信息，不含文档正文。
- 关键写操作（上传、切换版本、删除、人工重试、GC）写 append-only 审计事件。

### 7.2 健康与告警

- `/ready` 检查：连接可用、schema 版本匹配、必需扩展与中文 text_config、活动模型配置一致性（维度/版本）；安全返回 200/503，不泄露 DSN/密钥/堆栈。
- 告警阈值写入 `operations.md`：迁移失败/dirty、连接池耗尽、死锁、备份过期、任务积压/租约过期、索引缺失或退化、恢复演练超期。

### 7.3 回退与恢复

- 发布回退优先回退应用到 N-1（expand schema 兼容）；破坏性清理延后到后续版本；高风险迁移前做已验证备份，启用 WAL/PITR（可用时）。
- 文档/索引/模型回退通过版本指针和影子重建完成；删除走 tombstone + 保留窗口；R2 对象与 DB 元数据按引用核对并修复孤儿。
- 定期执行 `pg_dump`/`pg_restore` 演练（版本与服务器主版本匹配并固定）；迁移失败 runbook、恢复演练与“上次演练日期”进入验收。
- 备份与 R2 一致性核对、保留策略与恢复步骤写入 `operations.md` 与 runbook。

## 8. 测试矩阵（数据库相关）

| 维度 | 要求 |
|---|---|
| 迁移 | 空库升级、上一版本升级、重复执行/幂等、失败注入无半套 schema、dirty 恢复、具备回退/前滚说明 |
| 扩展/镜像 | `vector`、`pg_textsearch`、中文 `text_config` 可见；自定义 PostgreSQL 17 镜像与 compose 同源 |
| 约束/索引 | 唯一/外键/partial unique/租约索引存在；`EXPLAIN (ANALYZE, BUFFERS)` 验证 BM25/HNSW/过滤查询命中；过滤饥饿与租户隔离测试 |
| 并发 | `FOR UPDATE SKIP LOCKED` 并发抢锁、租约过期回收、重试退避、切换活动指针并发安全（`go test -race`） |
| 版本/回退 | 混合 embedding 版本拒绝、维度变更 migration、影子重建续跑、切换门禁、保留 1 个旧代际与延迟 GC、局部回退/跨代重嵌入 |
| 故障 | DB 不可用/超时/SQLSTATE 映射、事务回滚、连接池关闭、R2/DB 不一致修复 |
| 安全 | 运行时角色无 DDL、跨服务无权限、参数化查询、审计不可更新、日志/指标无租户高基数/文档内容 |
| 演练 | pg_dump/pg_restore、PITR 可用性验证、迁移失败与索引切换/回退 runbook 执行并记录日期 |
