# Tasks

> 本 change 尚未实施；任务完成并验证后勾选。前置：`add-tool-core`、`add-core-loop-closure` 已实施并通过验收。

## 1. 契约、配置与基础设施

- [ ] 1.1 更新 `docs/contracts.md` 与 fixtures：`/v1/rag/{documents,search,reindex}`、embedding 版本管理接口、内部 ragservice API、`use_rag`/`search_knowledge`、`stale`/`refusal`/`model_mismatch` reason；编写契约测试
- [ ] 1.2 扩展根 `.env.example`/`python/.env.example`、`docs/environment.md` 与 Python/Go 配置校验（Go Viper `viper.New()`+显式 `BindEnv`，Python pydantic-settings；`EMBEDDING_MODE=openai|mock`、`EMBEDDING_MODEL=bge-m3`、`EMBEDDING_MODEL_REVISION`、`EMBEDDING_DIMENSION=1024`、`EMBEDDING_NORMALIZATION`、查询/文档前缀、`RAG_*`、`RAG_SERVICE_DATABASE_URL`、`INTERNAL_TOKEN`、`RAG_ADMIN_PRINCIPALS`、`RAG_EMBEDDING_VERSION_RETENTION`、prod 禁 mock/必填/管理员白名单）；单测覆盖 dev 默认与 prod 拒绝
- [ ] 1.3 `deploy/docker` 增加自定义 PostgreSQL 17 镜像（`postgres:17` + pgvector + pg_textsearch + 中文分词候选，锁精确 tag/digest，`shared_preload_libraries='pg_textsearch'`；与 compose/testcontainers 同源）、卷 `pgdata`、healthcheck、仅内网、迁移/运行时角色初始化、ragservice Dockerfile/compose；锁定 Go GORM v2、postgres 驱动（内部 pgx）、`pgvector-go`、golang-migrate 依赖并记录；验证 compose 健康启动与非 root

## 2. Go ragservice 与 PostgreSQL 17 + pgvector

- [ ] 2.1 实现 `go/migrations/ragservice/0001_create_rag_schema.sql`（`rag_documents`、`rag_document_versions` 不可变行与活动版本唯一约束、`rag_chunks`、`rag_embedding_versions` 注册表、`rag_index_meta`、审计表与索引）与 `0002_create_generation_tables.sql`（预建初始 `rag_embeddings_g<id>` 含 `vector(1024)` + HNSW `m=16, ef_construction=64`、归档表无 HNSW、初始默认 BGE-M3/1024 代际）；使用 golang-migrate + embed、独立 `cairn_ragservice` 库/角色；集成测试覆盖空库/上一版本升级/重复执行/失败 dirty 阻断/扩展与维度校验/索引存在
- [ ] 2.2 实现 ragservice domain（Document/DocumentVersion/Chunk/EmbeddingVersion/EmbeddingModelMetadata/SearchHit、不可变版本规则、模型 revision/前缀/维度一致性、代际状态 `building/active/retired/archived`、端口含 GenerationResolver/Clock）与单测
- [ ] 2.3 实现 repository：GORM v2 模型 + 同事务参数化 Raw/Exec/Clauses（向量/复杂 SQL/事务/行锁/批量）；`PutDocumentVersion` 事务创建不可变版本/chunk、写活动代际向量、切换活动指针并归档旧版本向量；`Delete` tombstone+归档清理意图；`List/Get`；`Search` 经 generation resolver 解析活动表并参数化 KNN（tenant/active/模型元数据过滤、`hnsw.ef_search`）；`WithTx`、SQLSTATE 翻译（`23505`/`40001`/`40P01`）、row mapper；真实 PostgreSQL 17 集成测试（正/反/边界/并发/查询计划）
- [ ] 2.4 实现版本管理 repository/service（创建 building 代际、影子重建批次写入与续跑/覆盖率、门禁检查、原子 activate/rollback、retain active+1 旧代际与 GC、审计、generation resolver 白名单与表名注入拒绝）；并发切换/局部更新与切换竞争/GC 不误删测试
- [ ] 2.5 实现 `RagService`：上传/局部更新/幂等 hash/模型与版本校验/expected_version 冲突/检索参数与代际一致性校验/stale 统计/按 tenant 查询/重建与版本管理编排；单测覆盖全部业务分支
- [ ] 2.6 实现 ragservice handler（内部令牌、严格 JSON、envelope、deadline/取消、body 限制、`/health`、`/ready` 检查连接/扩展/schema 版本/活动代际表与索引/`rag_index_meta` 与配置一致）与 `cmd/ragservice/main.go` 组合根、SIGTERM；httptest 覆盖 200/400/401/403/404/409/413/503/504
- [ ] 2.7 实现 ragservice 结构化日志/脱敏/低基数指标（活动版本、覆盖率、陈旧 chunk、构建/切换/回滚/GC、`model_mismatch`/`index_stale`、无 DSN/向量/原文/tenant 标签）与 req_id；测试扫描日志响应

## 3. Python RAG 领域与基础设施

- [ ] 3.1 实现 `domain/rag/chunking.py`（标题路径/段落切分/overlap/偏移/hash/上限/chunking_version）与单测（正常 markdown、空、超长行、控制字符、chunk 上限、确定性）
- [ ] 3.2 实现 `domain/rag/embedding.py`/`ports.py`（`EmbeddingClient`、模型元数据含 model_key/revision/normalization/query_prefix/document_prefix/dimension，默认 1024）、`infrastructure/rag/mock_embedder.py`（确定性词袋哈希、L2、固定 1024 维）、`openai_embedder.py`（批量/查询与文档前缀/超时/重试/deadline/4xx 不重试/脱敏日志）与单测（维度/NaN/数量不符、元数据漂移、超时、5xx、4xx、取消）
- [ ] 3.3 实现 `infrastructure/rag/rag_service_client.py`（ragservice 内部 API、模型元数据与代际 ID 透传、错误翻译、内部令牌、deadline、连接池）与 fake/httptest 单测
- [ ] 3.4 实现 `domain/rag/retrieval.py`（阈值过滤、去重/同文档上限、排序、context 预算、不可信标记、引用构建与版本化合法性校验、拒答/stale/no_documents/model_mismatch 原因）与单测（正/反/边界/注入文本/伪造引用）
- [ ] 3.5 实现 `services/rag_service.py`：上传/局部更新/删除/列表/检索/重建/代际切换回滚管理编排、尺寸限制、tenant 归属、模型元数据校验、事务结果处理；单测用 fake 端口覆盖成功/失败回滚/幂等/冲突/越权

## 4. 网关路由与对话集成

- [ ] 4.1 gateway 增加 `/v1/rag/*` 代理（认证、tenant/principal 头覆盖、`X-Request-Id`/`X-Deadline`、请求体限制、错误透传与脱敏、管理接口 `RAG_ADMIN_PRINCIPALS` 校验）；httptest 覆盖 401/403/413/超时/上游不可用
- [ ] 4.2 `api/routers/rag_router.py` 接出外部接口并校验 DTO；请求/响应契约测试通过
- [ ] 4.3 对话集成 `use_rag=true` 与 `search_knowledge` 工具（系统提示 RAG 规则、不可信片段、引用输出校验、无命中固定拒答、模型/代际失败 fail-closed、计入 I5/I6 工具上限与预算、消息 metadata 保存 citations）；单测/集成/e2e 覆盖正/反/注入/失败
- [ ] 4.4 更新 mock LLM 脚本支持 RAG 工具调用/引用/无证据拒答/伪造引用场景（仅 dev/test）；prod 拒绝 mock 校验测试通过

## 5. 版本治理、测试、演练与文档

- [ ] 5.1 编写 RAG 单元/集成/契约/e2e 测试：`make test-rag` 使用 testcontainers-go 自定义 PostgreSQL 17 镜像（或 `TEST_DATABASE_URL`）跑 Go repository/service 与 Python 集成/e2e；`go test -race ./...` 覆盖并发检索/局部更新/代际切换/GC；验证测试数据合成
- [ ] 5.2 增加 RAG 评测用例与断言（命中带引用、阈值拒答、空索引、局部更新/删除后检索变化、跨租户、恶意文档、伪造引用、混合模型/维度拒绝、版本元数据绑定）并接入 `make eval`/`make check`；验证确定性
- [ ] 5.3 实现配置/测试文档与 `make test-rag` 目标（缺 Docker/`TEST_DATABASE_URL` 显式失败）；根与 Python `.env.example` 同步
- [ ] 5.4 更新 `docs/architecture.md`（ragservice 拓扑、RAG 上传/检索/局部更新/影子重建/切换/回滚时序）、`database.md`（文档/版本/chunk/embedding 版本注册表/代际/归档/索引矩阵/回退/GC/备份恢复/演练）、`operations.md`（ready/容量/告警/故障目录）、`security.md`（tenant/文档注入）、`testing.md`、`development.md`、`environment.md`、`contracts.md`/fixtures、`roadmap.md`、`README.md`；新增 ADR 0002；`make docs-check` 通过
- [ ] 5.5 编写并执行 runbook：`postgres-backup-restore.md` 扩展 ragservice 库（匹配版本 `pg_dump`/`pg_restore` 备份→恢复→文档/版本/chunk/注册表/向量/检索一致）、`rag-index-rebuild.md`（同代际局部重建、新代际影子重建、并发局部更新补齐、维度变更新表 migration 流程、失败保留旧索引）、`embedding-version-switch-rollback.md`（门禁检查→原子切换→保留 active+1 旧代际→窗口内回滚→超窗 GC→GC 后回滚拒绝）；记录前后状态、命令与“上次演练日期”
- [ ] 5.6 演练维度/模型 revision/前缀不匹配、混合版本拒绝、客户端恶意输入/向量非法、数据库停机恢复、迁移 dirty 恢复、旧代际延迟 GC，记录证据并修复发现
- [ ] 5.7 产出 `docs/test-reports/YYYY-MM-DD-add-minimal-rag.md`（11 章、Requirement 追踪矩阵、四类场景与演练、缺陷/结论，无 blocker/critical）并链接到 README/testing/报告索引/本 change
- [ ] 5.8 运行 `make check`（含 `make test-rag`、`go test -race`、e2e、eval、docs-check）与 `openspec validate add-minimal-rag --strict` 全部通过；评审后归档

## 6. 集成验收与对抗性反查

### 测试矩阵

> 每行对应 `specs/*/spec.md` 的 `#### Scenario:` 或具体测试；第三列写测试名、命令或 tasks 编号。
> 不适用必须写具体原因，不能写「无 / N/A / 待补」。

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | 上传/局部更新/删除/检索命中带引用、`use_rag` 与 `search_knowledge` 对话集成、新代际影子重建切换与回滚；tasks 2.5、3.4、3.5、4.3、5.1 |
| 反例 | 覆盖 | 400/401/403/404/409/413、模型 revision/前缀/维度不匹配、门禁不足拒绝切换、空索引拒答、伪造引用、超阈值拒答、GC 后回滚拒绝；tasks 2.4、2.5、2.6、3.2、3.4、4.1 |
| 并发 | 覆盖 | 并发检索/局部更新/删除、同文档并发 upsert、局部更新与影子重建/切换竞争、并发双切换、GC 与查询/回滚并发、`go test -race ./...`；tasks 2.3、2.4、5.1 |
| 异常故障 | 覆盖 | PostgreSQL/pgvector/embedding 停机、超时/5xx/取消、基础设施失败 fail-closed、事务回滚、重建失败/中断保留旧索引、迁移 dirty；tasks 2.1、2.3、3.2、3.3、4.3、5.6 |
| 生命周期 | 覆盖 | migration 空库/升级/重复/失败阻断、pg_dump/pg_restore 备份恢复、局部更新归档、影子重建续跑、切换门禁、保留 1 个旧代际与延迟 GC、维度变更新表流程；tasks 2.1、2.4、5.5、5.6 |
| 数据量 | 覆盖 | 大文档切分/chunk 上限、context 预算、独立代际表 HNSW 与过滤查询 `EXPLAIN (ANALYZE, BUFFERS)`、归档不污染活动 HNSW、覆盖率与分页；tasks 2.1、2.3、2.4、3.1、3.4 |
| 安全 | 覆盖 | 跨 tenant/越权、内部令牌、文档注入与伪造引用、generation resolver 表名注入拒绝、运行时角色无 DDL、日志/响应无 DSN/向量/原文/tenant 高基数标签；tasks 2.2、2.3、2.6、2.7、3.4、4.1、4.3 |

### 动手前三问

- 并发 100 个会怎样：同文档并发更新经行锁/expected_version 产生完整版本、局部更新与影子重建补齐、并发切换仅一个成功、GC 不误删，race 覆盖；tasks 2.3、2.4、3.5、5.1。
- 数据 10 万条会怎样：chunk 上限、context 预算裁剪、活动代际表 HNSW 过滤查询计划与覆盖率/分批续跑，`EXPLAIN (ANALYZE, BUFFERS)` 验证走索引；tasks 2.1、2.3、2.4、3.1、3.4。
- 进程被 kill 会怎样：局部更新事务回滚保留旧版本、影子重建从检查点续跑、旧 active 代际仍可检索、migration dirty 阻断、备份恢复演练；tasks 2.1、2.4、5.5、5.6。

### 跨层时序三问

- 谁必须先于谁：embedding 完成后同事务写不可变版本/chunk/活动代际向量并切换活动指针；新代际覆盖率 100%+门禁通过后才原子切换活动指针；回滚只切指针；见 tasks 2.3、2.4、5.5。
- 一个成功一个失败怎样：embedding/ragservice 失败不写入半份文档；局部更新与影子重建并存时活动代际先可查、新代际补齐后才允许切换；对话侧 RAG/版本失败 fail-closed 不编造引用；见 tasks 2.3、2.4、3.5、4.3。
- 中间被 kill 留下什么状态：版本/chunk/向量事务回滚、旧 active 代际与旧索引仍可检索、新代际保持 building 可续跑、陈旧/覆盖率指标可见；见 tasks 2.3、2.4、5.5。

## Workflow follow-up

- 验证通过后 `openspec archive add-minimal-rag`；按 README 每阶段固定流程 commit/tag（需用户明确同意后执行）。
