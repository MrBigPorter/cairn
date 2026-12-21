# Proposal: add-long-task-deploy

## Why

I7.5 之后 Agent 核心能力已完整，但长耗时工作（多轮 Agent 对话、RAG 重建等）仍绑定单个 HTTP 连接，连接断开或进程重启就会丢失进度与结果；同时系统尚未具备可重复的全栈部署、版本与迁移治理、生产安全闸门和完整备份恢复/故障演练，无法证明“部署后可运行、重启可恢复、回滚可控”。本 change 补齐长任务持久化/恢复与部署运维闭环，完成核心链路的最后一块。

## What Changes

- 长任务：Go 网关在独立 PostgreSQL 17 数据库 `cairn_gateway` 中持久化任务与事件（`go/migrations/gateway/0002_create_task_tables.sql`，golang-migrate 版本化迁移；GORM v2 统一业务 SQL/事务（常规 CRUD 用模型，`FOR UPDATE SKIP LOCKED`/租约 CAS/事件序号分配用同事务参数化 Raw/Exec/Clauses）），提供提交/查询/列表/取消/事件流接口；进程内 worker 池通过任务表租约领取任务（`state`、`lease_until`、`attempt`、`heartbeat_at`、`next_run_at`、`dedupe_key`、`error_code`、`payload`；租约、心跳、重试退避、最大重试）、结构化结果与错误、进度事件 `progress`（单调 `seq`）、SSE 事件可重放（`after_seq`/`Last-Event-ID`）、重启/崩溃恢复、幂等提交（`Idempotency-Key`）；后台任务限制与审批策略（禁止需人工审批的工具），下游请求携带稳定幂等键避免重复副作用；任务类型最小支持 `agent_chat`（异步 Agent 回合）与 `rag_reindex`/`rag_rebuild`（调用 I7 版本化重建接口）。
- 部署运维：生产级多阶段 Dockerfile（非 root、固定基础镜像/版本注入；API 镜像与 Docling ingestion worker 镜像分离；Go 多阶段静态二进制）、全栈 compose（mock/agent/gateway/toolservice/ragservice/ingestion-worker/postgres 自定义 PostgreSQL 17 镜像（pgvector + pg_textsearch + 中文分词、`shared_preload_libraries`、单实例多服务库/迁移角色与运行时角色分离）、可选 `models` profile 的 Infinity（BGE-M3 + bge-reranker-v2-m3），healthcheck、依赖顺序、数据卷、内部网络、dev/prod-like profile）、`/health` 返回版本/环境（无敏感）、镜像标签与版本注入、`/v1` 兼容规则、migration 前置与 expand-contract 回滚策略、`make up/down/backup/restore/e2e/prod-gate`、全栈 e2e 冒烟脚本。
- 演练：杀容器后 PostgreSQL 数据卷保留与恢复、任务中断恢复/重试不重复副作用、幂等重放、完整 `pg_dump`/`pg_restore` 备份恢复（gateway/toolservice/ragservice 三库与 R2 元数据核对说明）、PostgreSQL 迁移失败/dirty 恢复与回退、生产安全闸门检查、开发数据清理仅非 prod；记录证据与“上次演练日期”。
- 文档与契约：更新 `contracts.md`/fixtures、`architecture.md`、`operations.md`（部署/发布/回滚/容量/事故/演练矩阵）、`environment.md` 最终核对、`development.md`、`database.md`（tasks 表/租约/索引/保留/迁移/备份恢复/回退）、`testing.md`、runbook 全量索引；产出阶段测试报告与全链路回归/数据演练汇总报告。
- 超出范围：Redis/Celery/外部消息队列、多实例 worker 调度优化（表结构/`SKIP LOCKED` 支持多实例但不作为本阶段验收）、K8s/Helm、自动定时备份/PITR（文档说明可选 PITR）、镜像仓库/云 CI、监控平台/Langfuse 部署、OTel/Prometheus/Loki、灰度发布、跨地域灾备；任务类型插件系统；真实 Cloudflare 账号依赖（测试用同一 `aws-sdk-go-v2` 客户端指向内存 fake/S3 兼容 endpoint）。

## Capabilities

### New Capabilities

- `long-running-tasks`：任务持久化、状态机、幂等提交、worker 租约/重试、取消、进度与事件流重放、崩溃恢复与副作用防重。
- `deployment-operations`：全栈部署与依赖健康、版本与兼容治理、migration/回滚纪律、prod 安全闸门、备份恢复与故障/数据演练。

### Modified Capabilities

- 无（I4–I7 契约保持兼容；任务与运维为增量能力与流程约束）。

## Impact

- 代码：Go `cmd/gateway`、`internal/apps/gateway/app`、`internal/modules/task/{handler,service,domain,repository}` 任务模块与 worker；`go/migrations/gateway/0002_create_task_tables.sql`；Dockerfile/compose/脚本/Makefile；Python 侧无破坏性变更（复用 `/v1/chat`、`/v1/rag/reindex`，增加任务上下文头/幂等键处理若需要）。
- 契约：新增 `/v1/tasks*` 与 `progress`/任务 SSE 语义；错误使用既有错误码；`/health` 增加 version/environment 字段。
- 运维：新增 `deploy/docker/*` 生产配置（自定义 PostgreSQL 17 镜像、Infinity models profile、ingestion worker）与 `scripts/ops/*` 备份/恢复/清理/演练脚本；不引入新重型依赖。
- 数据：仅合成数据；任务输入/结果限制与脱敏；生产闸门与备份恢复作为发布门禁。非破坏性，旧接口与表保持兼容。
