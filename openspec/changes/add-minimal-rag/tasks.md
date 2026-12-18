# Tasks

> 本 change 尚未实施；任务完成并验证后勾选。前置：`add-tool-core`、`add-core-loop-closure` 已实施并通过验收。

## 1. 契约、配置与基础设施

- [ ] 1.1 更新 `docs/contracts.md` 与 fixtures：`/v1/rag/{documents,search,reindex}`、内部 ragservice API、`use_rag`/`search_knowledge`、stale/refusal reason；编写契约测试
- [ ] 1.2 扩展 `docs/environment.md`/`.env.example` 与 Python/Go 配置校验（EMBEDDING_*、RAG_*、RAG_SERVICE_DATABASE_URL、INTERNAL_TOKEN、RAG_ADMIN_PRINCIPALS、prod 禁 mock/必填/管理员白名单）；单测覆盖 dev 默认与 prod 拒绝
- [ ] 1.3 `deploy/docker` 增加 `pgvector/pgvector:pg16`（锁 tag）、卷 `pgdata`、healthcheck、仅内网、ragservice Dockerfile/compose；锁定 Go `pgx`/`pgvector-go` 依赖并记录；验证 compose 健康启动与非 root

## 2. Go ragservice 与 pgvector

- [ ] 2.1 实现 `go/migrations/ragservice/0001_create_rag_schema.sql`（`{{DIMENSION}}` 校验替换、rag_documents/rag_chunks/rag_index_meta/HNSW/唯一/查询索引）与 postgres migration runner、`platform/database/postgres.go`（pgxpool/ping/关闭）；集成测试覆盖空库/重复执行/失败回滚/维度校验
- [ ] 2.2 实现 ragservice domain（Document/Chunk/SearchHit、向量维度/有限性、版本/哈希、状态与端口）与单测
- [ ] 2.3 实现 repository（PutDocument 事务 upsert+替换 chunk、Delete 软删+清 chunk、List/Get 含原文、Search 参数化 KNN 带 tenant/active/model 过滤、WithTx、pg 错误翻译、row mapper、向量绑定）与真实 pgvector 集成测试（正/反/边界/并发）
- [ ] 2.4 实现 `RagService`：校验、幂等 hash/模型、expected_version 冲突、检索参数校验、stale 统计、按 tenant；单测覆盖全部业务分支
- [ ] 2.5 实现 ragservice handler（内部令牌、envelope、deadline/取消、body 限制、`/health`、`/ready` 检查连接/扩展/schema/meta 维度）与 `cmd/ragservice/main.go` 组合根、SIGTERM；httptest 覆盖 200/400/401/403/404/409/413/503/504
- [ ] 2.6 实现 ragservice 结构化日志/脱敏/低基数指标（无 DSN/向量/原文）与 req_id；测试扫描日志响应

## 3. Python RAG 领域与基础设施

- [ ] 3.1 实现 `domain/rag/chunking.py`（标题路径/段落切分/overlap/偏移/hash/上限）与单测（正常 markdown、空、超长行、控制字符、chunk 上限、确定性）
- [ ] 3.2 实现 `domain/rag/embedding.py`/`ports.py`、`infrastructure/rag/mock_embedder.py`（确定性词袋哈希、L2）、`openai_embedder.py`（批量/超时/重试/deadline/4xx 不重试/脱敏日志）与单测（维度/NaN/数量不符、超时、5xx、4xx、取消）
- [ ] 3.3 实现 `infrastructure/rag/rag_service_client.py`（ragservice 内部 API、错误翻译、内部令牌、deadline、连接池）与 fake/httptest 单测
- [ ] 3.4 实现 `domain/rag/retrieval.py`（阈值过滤、去重/同文档上限、排序、context 预算、不可信标记、引用构建与合法性校验、拒答/stale/no_documents 原因）与单测（正/反/边界/注入文本/伪造引用）
- [ ] 3.5 实现 `services/rag_service.py`：上传/更新/删除/列表/检索/reindex 编排、尺寸限制、tenant 归属、事务结果处理；单测用 fake 端口覆盖成功/失败回滚/幂等/冲突/越权

## 4. 网关路由与对话集成

- [ ] 4.1 gateway 增加 `/v1/rag/*` 代理（认证、tenant/principal 头覆盖、`X-Request-Id`/`X-Deadline`、请求体限制、错误透传与脱敏、管理接口 `RAG_ADMIN_PRINCIPALS` 校验）；httptest 覆盖 401/403/413/超时/上游不可用
- [ ] 4.2 `api/routers/rag_router.py` 接出外部接口并校验 DTO；请求/响应契约测试通过
- [ ] 4.3 对话集成 `use_rag=true` 与 `search_knowledge` 工具（系统提示 RAG 规则、不可信片段、引用输出校验、无命中固定拒答、基础设施失败 fail-closed、计入 I5/I6 工具上限与预算、消息 metadata 保存 citations）；单测/集成/e2e 覆盖正/反/注入/失败
- [ ] 4.4 更新 mock LLM 脚本支持 RAG 工具调用/引用/无证据拒答/伪造引用场景（仅 dev/test）；prod 拒绝 mock 校验测试通过

## 5. 测试、演练与文档

- [ ] 5.1 编写 RAG 单元/集成/契约/e2e 测试：`make test-rag` 启动 pgvector 容器跑 Go repository/service 与 Python 集成/e2e；`go test -race ./...` 覆盖并发检索/更新；验证测试数据合成
- [ ] 5.2 增加 RAG 评测用例与断言（命中带引用、阈值拒答、空索引、更新/删除后检索变化、跨租户、恶意文档、伪造引用）并接入 `make eval`/`make check`；验证确定性
- [ ] 5.3 实现 `RAG_SERVICE_DATABASE_URL` 等配置文档与 `make test-rag` 目标、CI 说明；`.env.example` 同步
- [ ] 5.4 更新 `docs/architecture.md`（ragservice 与 RAG 上传/检索/对话时序）、`database.md`（schema/ER/索引/维度策略/事务/备份恢复/重建/演练）、`operations.md`（ready/容量/故障目录）、`security.md`（tenant/文档注入）、`testing.md`、`development.md`、`environment.md`、`contracts.md`/fixtures、`roadmap.md`、`README.md`；新增 ADR 0002；`make docs-check` 通过
- [ ] 5.5 编写并执行 runbook：`pgvector-backup-restore.md`（pg_dump 备份→恢复→文档/chunk/向量/检索一致）、`rag-index-rebuild.md`（同维度换模型重建、失败保留旧索引、维度变更 expand-contract 流程、schema 缺失/空索引行为）；记录前后状态、命令与“上次演练日期”
- [ ] 5.6 演练维度不匹配/模型漂移/客户端恶意输入/向量非法/DB 停机恢复，记录证据并修复发现
- [ ] 5.7 产出 `docs/test-reports/YYYY-MM-DD-add-minimal-rag.md`（11 章、Requirement 追踪矩阵、四类场景与演练、缺陷/结论，无 blocker/critical）并链接到 README/testing/报告索引/本 change
- [ ] 5.8 运行 `make check`（含 `make test-rag`、`go test -race`、e2e、eval、docs-check）与 `openspec validate add-minimal-rag --strict` 全部通过；评审后归档

## 6. 集成验收与对抗性反查

### 测试矩阵

> 每行对应 `specs/*/spec.md` 的 `#### Scenario:` 或具体测试；第三列写测试名、命令或 tasks 编号。
> 不适用必须写具体原因，不能写「无 / N/A / 待补」。

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | 文档上传/更新/删除/检索命中带引用、`use_rag` 与 `search_knowledge` 对话集成；tasks 2.4、3.4、3.5、4.3、5.1 |
| 反例 | 覆盖 | 400/401/403/404/409/413、维度不匹配、空索引拒答、伪造引用、超阈值拒答；tasks 2.4、2.5、3.2、3.4、4.1 |
| 并发 | 覆盖 | 并发检索/更新/删除、同文档并发 upsert、`go test -race ./...`；tasks 2.3、5.1 |
| 异常故障 | 覆盖 | pgvector/embedding 停机、超时/5xx/取消、基础设施失败 fail-closed、事务回滚；tasks 2.3、3.2、3.3、4.3、5.6 |
| 生命周期 | 覆盖 | migration up/down/重复执行、pgvector 备份恢复、索引重建与维度变更流程；tasks 2.1、5.5、5.6 |
| 数据量 | 覆盖 | 大文档切分/chunk 上限、context 预算、KNN 索引与过滤、`EXPLAIN` 验证；tasks 2.1、2.3、3.1、3.4 |
| 安全 | 覆盖 | 跨 tenant/越权、内部令牌、文档注入与伪造引用、日志/响应无 DSN/向量/原文；tasks 2.5、2.6、3.4、4.1、4.3 |

### 动手前三问

- 并发 100 个会怎样：同文档并发 upsert 与版本冲突、并发检索、race；tasks 2.3、3.5、5.1。
- 数据 10 万条会怎样：chunk 上限、context 预算裁剪、KNN 过滤走索引；tasks 2.3、3.1、3.4。
- 进程被 kill 会怎样：migration 事务回滚、重建保留旧索引、备份恢复演练；tasks 2.1、5.5、5.6。

### 跨层时序三问

- 谁必须先于谁：embedding 完成后同事务写文档与 chunk；reindex 成功后再切换 meta 版本；见 tasks 2.3、2.4、5.5。
- 一个成功一个失败怎样：embedding/ragservice 失败不写入半份文档；对话侧 RAG 失败 fail-closed 不编造引用；见 tasks 2.3、3.5、4.3。
- 中间被 kill 留下什么状态：upsert 事务回滚、旧索引仍可检索、stale 统计可见；见 tasks 2.3、2.4、5.5。

## Workflow follow-up

- 验证通过后 `openspec archive add-minimal-rag`；按 README 每阶段固定流程 commit/tag（需用户明确同意后执行）。
