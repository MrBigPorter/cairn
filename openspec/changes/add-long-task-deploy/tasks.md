# Tasks

> 本 change 尚未实施；任务完成并验证后勾选。前置：`add-tool-core`、`add-core-loop-closure`、`add-minimal-rag`、`add-multiformat-rag` 已实施并通过验收。

## 1. 契约、配置与版本基线

- [ ] 1.1 更新 `docs/contracts.md` 与 `contracts/sse-events.json`（`/v1/tasks*`、progress/done/error 任务事件、取消语义、`/health` version 字段），编写契约测试
- [ ] 1.2 扩展根 `.env.example`/`python/.env.example` 与配置校验（Go Viper `viper.New()`+显式 `BindEnv`，Python pydantic-settings）：任务相关变量（worker 并发、租约 `TASK_LEASE_DURATION`、心跳、轮询、恢复间隔、超时、重试上限/退避、队列上限、输入/结果限制、保留）、`TASK_ALLOWED_TOOLS`、版本变量、全栈 compose/模型变量（`MODELS_*`/`INFINITY_*`/`R2_*`/`VISION_MODE` 等）；单测覆盖默认/非法值/prod 校验
- [ ] 1.3 实现 Go `platform/version`（ldflags 注入）与 Python 版本读取、各服务 `/health` version/commit/environment 字段与启动日志版本字段；测试断言字段完整且不泄露密钥/DSN

## 2. 任务持久化与核心状态机

- [ ] 2.1 新增 `go/migrations/gateway/0002_create_task_tables.sql`（tasks 含 `state`/`lease_until`/`attempt`/`heartbeat_at`/`next_run_at`/`dedupe_key`/`error_code`/`payload`/`last_event_seq`、task_events、队列/租约/dedupe/list 索引；UUIDv7/TIMESTAMPTZ/JSONB）与 golang-migrate + embed、migration 测试（空库/上一版本升级/重复/dirty 阻断/约束与索引验证）；更新 `docs/database.md`
- [ ] 2.2 实现 gateway task domain（Task/TaskStatus/TaskEvent、合法迁移、重试分类/退避计算、取消规则、归属/幂等规则、端口）与纯单测
- [ ] 2.3 实现 repository（GORM v2 模型 + 同事务参数化 Raw/Exec/Clauses（`FOR UPDATE SKIP LOCKED` claim/租约续期 CAS/终态 CAS/恢复扫描/事件 seq 分配/人工重试）、列表分页、row mapper、SQLSTATE 翻译：`23505`→CONFLICT、`40001`/`40P01` 有界重试、WithinTransaction/FromContext）与 testcontainers-go 自定义 PostgreSQL 17（或 `TEST_DATABASE_URL`）集成测试（正/反/并发 claim 不双跑/约束冲突/查询计划）
- [ ] 2.4 实现 task handler/API：`POST /v1/tasks`（幂等 202/200/409/400/413/403）、`GET /v1/tasks`、`GET /v1/tasks/{id}`、`POST /v1/tasks/{id}/cancel`；httptest 覆盖 200/202/400/401/403/404/409/413

## 3. Worker、执行器、取消与恢复

- [ ] 3.1 实现 `task_executor.go`：`agent_chat`（调用 Python `/v1/chat`，映射工具/进度事件，结果截断与安全错误）、`rag_reindex`（管理员/内部校验，调 Python `/v1/rag/reindex`）、`rag_rebuild`（调用 I7 新代际影子重建/续跑/状态接口）；fake 上游/httptest 单测覆盖成功/超时/5xx/取消/畸形流
- [ ] 3.2 Python 支持任务上下文（`X-Task-Id`/`X-Task-Mode: background` 校验仅内部、工具白名单 `TASK_ALLOWED_TOOLS`、拒绝审批/副作用工具、幂等键前缀）或确认零改动方案并测试；测试后台任务触发审批工具被结构性拒绝
- [ ] 3.3 实现 `task_worker.go`：worker pool 经 `FOR UPDATE SKIP LOCKED` 领取、`lease_until`/`heartbeat_at` 续租 CAS、执行、瞬时错误有界指数退避重试（`state=retry`+`next_run_at`）、最大执行次数后死信 `failed`、非瞬时失败、终态 CAS；单测用 fake clock/repository 覆盖全部路径
- [ ] 3.4 实现取消传播（pending 立即、running 取消下游 context、终态幂等、成功后取消优先）与 worker 关闭排空/释放策略；取消/关闭测试通过
- [ ] 3.5 实现启动恢复与周期性恢复扫描（过期租约 `lease_until <= now()` 经 SKIP LOCKED 回 queued/retry 或达上限 failed、失去租约的迟到结果被 CAS 拒绝、恢复记录事件/日志、授权人工重试写审计）；真实 PostgreSQL 并发/崩溃重启集成测试验证不双跑与最多执行次数
- [ ] 3.6 配置队列上限/worker 并发/超时/保留策略，实现过载 `503` 与低基数指标；测试边界与计数

## 4. 任务事件流与重放

- [ ] 4.1 实现 `task_event_hub.go`（订阅/退订/广播，DB 重放与实时按 seq 去重衔接，慢消费者不阻塞任务，断开仅取消订阅）；并发/race 单测
- [ ] 4.2 实现 `GET /v1/tasks/{id}/events` SSE：`after_seq`/`Last-Event-ID` 校验与续订、progress 事件、heartbeat（不占业务 seq）、终态 done/error（含 cancelled）、逐事件 flush、终态后关闭、越权 404；httptest 覆盖实时/重放/断连/非法参数/并发订阅
- [ ] 4.3 验证订阅客户端断开不影响任务继续执行并持久化结果

## 5. 部署、迁移与生产闸门

- [ ] 5.1 编写生产多阶段 Dockerfile（Go gateway/toolservice/ragservice 静态多阶段非 root、Python agent API 与 Docling ingestion worker 分离镜像、自定义 PostgreSQL 17 镜像（pgvector + pg_textsearch + 中文分词，锁 tag/digest，`shared_preload_libraries`）、版本注入、模型/权重缓存与 NOTICE/LICENSE）与根 `.dockerignore`；锁定基础镜像与模型 revision/版本于 `environment.md`
- [ ] 5.2 完成 `deploy/docker/compose.yaml`（dev/test 全栈 mock/agent/gateway/toolservice/ragservice/ingestion-worker/自定义 PostgreSQL 17（三库+迁移与运行时角色初始化）/可选 `models` profile Infinity、healthcheck、depends_on 健康与迁移先于启动、`pgdata`/`models-cache` 卷、内部网络、R2 测试 fake endpoint）与 `compose.prod.yaml`（prod-like：无 mock、仅 gateway 端口、必填密钥、非 root/只读根文件系统/cap_drop/资源限制、R2 凭证仅 ragservice）；验证启动顺序、隔离与重启数据保留
- [ ] 5.3 实现 `make up/down/logs/e2e/prod-gate/backup/restore` 目标与 `scripts/ops/prod-gate.sh`（prod 配置校验、mock/弱密钥拒绝、镜像非 root/无 `.env` 扫描、日志/错误脱敏冒烟、清单输出）；正/负测试与演练
- [ ] 5.4 实现备份/恢复/清理脚本：`backup.sh`（匹配 PostgreSQL 17 版本的 `pg_dump` 备份 `cairn_gateway`/`cairn_toolservice`/`cairn_ragservice` 三库 + checksum/manifest + R2 一致性核对说明）、`restore.sh`（确认/停服/`pg_restore` 与角色权限/启动/`/ready`/计数与检索校验）、`seed-dev-data.sh`、`cleanup-dev-data.sh`（`APP_ENV=prod` 拒绝）；脚本测试与失败/版本不匹配路径验证
- [ ] 5.5 编写并执行演练脚本 `drill-task-crash.sh`（杀 gateway 容器→重启→`lease_until` 过期恢复/完成/上限失败/人工重试/无重复副作用/`pgdata` 保留）、`drill-full-backup-restore.sh`（三库 `pg_dump`/`pg_restore` 全栈备份→恢复→会话/任务/文档版本与代际向量检索一致、迁移版本一致）；首次执行通过并记录证据

## 6. 测试与验证

- [ ] 6.1 编写任务四类测试（domain/service/repository/handler/SSE/worker/executor/租约恢复/人工重试/取消/幂等/越权/队列满/慢订阅者/race），以合成数据、fake 与 testcontainers-go 自定义 PostgreSQL 17（或 `TEST_DATABASE_URL`）/httptest 为主
- [ ] 6.2 扩展 `make e2e` 全栈 mock 冒烟：会话/工具/审批/RAG/长任务提交-进度-恢复/取消/错误脱敏/`/health` 版本检查；验证确定性
- [ ] 6.3 扩展 `make check`（含 race、e2e、test-rag、eval、docs-check、prod-gate 或发布清单分离说明）；验证破坏性契约改动会被契约测试拦截
- [ ] 6.4 执行 `make prod-gate` 正向与全部负向场景（mock/缺失密钥/默认弱令牌/日志泄露/root 容器/镜像含 .env），记录结果
- [ ] 6.5 执行 `go test -race ./...`、并发任务 claim/取消/订阅/恢复压力测试与 flaky 检查

## 7. 文档、报告与归档

- [ ] 7.1 完成 `docs/operations.md`（拓扑/启停/发布/回滚/容量/告警阈值/事故/演练矩阵/上次演练日期/生产闸门）、`docs/environment.md` 最终核对（基础镜像/模型 tag/digest/环境变量表）、`docs/development.md` 全量命令与排障、`docs/database.md`（tasks 租约/索引/保留/三库备份恢复/expand-contract/回退）、`docs/testing.md`、`docs/architecture.md`、`docs/security.md`、`docs/contracts.md`/fixtures、`docs/roadmap.md`、`README.md`；新增 ADR 0004；runbooks 索引与章节/日期补齐（`postgres-backup-restore.md` 三库、`embedding-version-switch-rollback.md`）；`make docs-check` 通过
- [ ] 7.2 产出 `docs/test-reports/YYYY-MM-DD-add-long-task-deploy.md`（11 章、Requirement 追踪、四类场景与演练、缺陷/结论，无 blocker/critical）
- [ ] 7.3 产出 `docs/test-reports/YYYY-MM-DD-full-chain-regression-and-drills.md`（I5–I8 全链路回归、全部数据演练汇总、证据与日期），并链接到 README/testing/报告索引/本 change
- [ ] 7.4 运行 `make check`、`make prod-gate`、capability 演练全套与 `openspec validate add-long-task-deploy --strict` 全部通过
- [ ] 7.5 评审通过后归档本 change 及此前三个 change（按顺序 `openspec archive`），验证 `openspec/specs/` 能力清单完整；按 README 每阶段固定流程 commit/tag（需用户明确同意后执行）

## 8. 集成验收与对抗性反查

### 测试矩阵

> 每行对应 `specs/*/spec.md` 的 `#### Scenario:` 或具体测试；第三列写测试名、命令或 tasks 编号。
> 不适用必须写具体原因，不能写「无 / N/A / 待补」。

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | 任务提交/进度/完成/取消/事件重放、全栈 mock e2e、`/health` 版本字段；tasks 2.4、3.3、4.2、6.1、6.2 |
| 反例 | 覆盖 | 200/202/400/401/403/404/409/413 非法参数与越权、非法状态迁移、后台任务拒绝审批/副作用工具；tasks 1.2、2.4、3.2、4.2 |
| 并发 | 覆盖 | `FOR UPDATE SKIP LOCKED` 并发 claim 不双跑、租约续期/取消竞争、失去租约结果 CAS 拒绝、多订阅者/慢消费者、race；tasks 2.3、3.4、4.1、6.5 |
| 异常故障 | 覆盖 | 上游超时/5xx/畸形流、瞬时错误退避与上限、PostgreSQL 连接/死锁/SQLSTATE 映射、失去租约迟到结果 CAS 拒绝、过载 503；tasks 2.3、3.1、3.3、3.5、3.6 |
| 生命周期 | 覆盖 | migration 空库/升级/重复/dirty 阻断、过期租约恢复、启动恢复、worker 关闭排空、杀容器/重启演练、`pg_dump`/`pg_restore` 三库备份恢复、版本回滚；tasks 2.1、3.4、3.5、5.4、5.5、6.2 |
| 数据量 | 覆盖 | 任务列表分页、事件大流重放与 `after_seq`、队列上限与输入/结果限制；tasks 2.3、2.4、3.6、4.2 |
| 安全 | 覆盖 | 越权任务/事件流、内部任务头伪造、prod 闸门（禁 mock/缺密钥/弱令牌/root 容器/镜像含 .env）、日志脱敏；tasks 5.3、6.4、7.1 |

### 动手前三问

- 并发 100 个会怎样：并发 claim 同任务不双跑、取消与完成竞争、多订阅者不阻塞任务；tasks 3.3、3.4、4.1、6.5。
- 数据 10 万条会怎样：任务分页、事件重放按 seq 分页与心跳不占 seq、队列上限拒绝；tasks 2.3、2.4、3.6、4.2。
- 进程被 kill 会怎样：`lease_until` 过期租约经 `FOR UPDATE SKIP LOCKED` 恢复、失去租约结果被 CAS 拒绝、重启后 `pgdata` 保留、三库备份恢复与迁移版本一致；tasks 2.3、3.5、5.5、6.2。

### 跨层时序三问

- 谁必须先于谁：任务持久化与幂等检查先于返回 202；worker claim/续租先于执行；终态 CAS 先于事件 done；见 tasks 2.3、3.3、3.4。
- 一个成功一个失败怎样：执行成功但终态写入失败时不重跑副作用（幂等/最多执行次数）；事件发布失败可从 DB 重放；见 tasks 2.3、3.5、4.1、4.3。
- 中间被 kill 留下什么状态：running 任务 `lease_until` 过期后回收为 queued/retry 或达上限 failed，PostgreSQL 事务保证状态/事件一致，订阅可重连补事件；见 tasks 2.3、3.5、4.2、5.5。

## Workflow follow-up

- 归档后核对 `openspec list --specs` 包含全部核心能力；后续扩展按全局文档第 9 节单独创建 change，原有核心验收测试保持通过。
