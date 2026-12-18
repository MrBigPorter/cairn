# Proposal: add-minimal-rag

## Why

I6 之后对话、工具、审批与观测闭环已具备，但 Agent 还不能基于自有知识回答并给出可验证引用，回答质量与可追溯性缺失。全局核心链路要求最小 RAG：文档可上传、更新、删除、重建索引；Postgres + pgvector 存储与向量检索由 Go 唯一拥有，Python 负责切分、embedding 编排与引用组装，不直连数据库；检索具备来源元数据、相似度阈值与拒答、context 预算、租户过滤、文档注入防护，以及维度不匹配/索引缺失/依赖不可用时的结构化降级，确保 RAG 数据生命周期完整可控。

## What Changes

- 新增 Go `cmd/ragservice` + `internal/ragservice/{handler,service,domain,repository}`：拥有 Postgres + pgvector schema/migration、文档与 chunk 写入、事务化替换、参数化 KNN 检索、租户/状态过滤、`/health`/`/ready`、统一错误与指标/日志；`go/migrations/ragservice/`。
- Python 新增 `domain/rag`（切分、阈值/拒答、context 预算、引用组装、注入隔离规则）与 `infrastructure/rag/`（embedding adapter：mock/openai、`RagServiceClient` 调 ragservice）；`RagService` 编排上传/更新/删除/检索/重建索引；可选接入对话工具 `search_knowledge` 与 `use_rag`。
- 网关新增 `/v1/rag/*` 代理路由、principal/tenant 透传、大小限制与内部鉴权；新增配置与 `deploy/docker` Postgres + pgvector 服务（healthcheck、卷、仅内部网络）、`make test-rag`。
- 文档/契约：`docs/contracts.md`、fixtures、`database.md`（pgvector schema/维度/索引/备份恢复/重建）、`environment.md`、`architecture.md`（RAG 时序）、`operations.md`/`security.md`（文档注入、租户过滤）、ADR 0002、runbook `pgvector-backup-restore.md`、`rag-index-rebuild.md`、测试报告。
- 明确结构化降级：无证据拒答；embedding/DB 不可用、维度不匹配/索引缺失时返回统一可重试或服务错误，不静默错误检索；检索数据仅合成。
- 超出范围：混合检索、rerank、增量索引、HNSW 参数调优、外部向量库、多模态、文档解析器（PDF/DOCX）、完整多租户 RBAC；仅 markdown/纯文本。

## Capabilities

### New Capabilities

- `document-indexing`：文档上传/更新/删除/列表、切分、embedding、事务化写入、版本与幂等、重建索引。
- `rag-retrieval`：向量检索、阈值与拒答、来源元数据、引用组装与 context 预算、租户过滤、文档注入防护、对话集成。
- `rag-resilience`：依赖不可用/超时、维度不匹配、索引缺失/为空、备份恢复与重建后的结构化行为与降级。

### Modified Capabilities

- 无（I4–I6 契约保持；RAG 为增量接口与可选对话开关）。

## Impact

- 代码：`go/cmd/ragservice`、`go/internal/ragservice/*`、`go/migrations/ragservice/*`、gateway 路由；Python `domain/rag/*`、`infrastructure/rag/*`、`services/rag_service.py`、chat 集成、eval 用例；compose/Makefile。
- 依赖：Go `pgx` + `pgvector-go`；Postgres + pgvector Docker 镜像（版本在 design 确认）；Python 复用 httpx，无重型向量库依赖。
- 契约：新增 `/v1/rag/documents*`、`/v1/rag/search`、`/v1/rag/reindex` 与内部 rag store 接口；错误使用现有错误码表。
- 数据：仅合成文档；prod 禁止 mock embedding；DB 凭据仅环境注入，不入日志/镜像。非破坏性，旧接口与表不变。
