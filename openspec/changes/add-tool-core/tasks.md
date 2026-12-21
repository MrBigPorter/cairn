# Tasks

> 本 change 尚未实施；任务完成并验证后勾选。

## 1. 基线与分层骨架

- [x] 1.0 仓库规范与结构归一化（实施前基线）：合并测试标准为唯一权威 `docs/standards/testing-standards.md`（删除已合并的旧测试标准文档并更新全部引用）；建立 `docs/README.md` 权威来源表并收敛 CLAUDE.md/README/architecture/openspec config 的重复规则；`go.mod` 迁至 `go/go.mod`（`module github.com/MrBigPorter/cairn/go`）并更新 design/architecture/naming 引用；补齐 `.editorconfig`、`.gitattributes`、`.gitignore`、标准 `Makefile`（`help/sync/fmt/docs-check/validate-spec`）与 `scripts/docs/check-docs.sh`；验证 `make docs-check`、`make validate-spec`、`cd go && go list ./...`、英文 commit。
- [x] 1.0a 技术栈收口与规格同步（实施前基线）：建立 `docs/adr/0000-tech-stack.md` 与 `docs/database.md` 初版；现有 change 全量切换到 PostgreSQL 17/GORM/pgx/golang-migrate/Viper/pydantic-settings 与 BGE-M3 1024 维；新增 `add-multiformat-rag`；补 `.golangci.yml`、根 `.env.example`、`python/pyproject.toml` 依赖与 `uv.lock`；验证 `make docs-check`、`make validate-spec`、`uv lock --check`
- [ ] 1.1 建立 I4 契约回归基线：按 `docs/contracts.md` 为 `/v1/chat`、SSE 事件与 `X-Request-Id` 写契约测试并记录基线清单（旧实现已删除，不依赖旧代码）
- [ ] 1.2 创建 Go 目标目录（`go/cmd/{gateway,toolservice}`、`go/internal/platform/*`、`go/internal/modules/{conversation,tool}/*`、`go/internal/apps/{gateway,toolservice}/{app,config,router}`、`go/migrations/toolservice`）与 Python 目标目录（`api/`、`services/`、`domain/`、`infrastructure/`、`tests/{unit,integration,contract,e2e,fakes}`），验证包可编译/可导入
- [ ] 1.3 实现 Go `internal/platform`：config（Viper `viper.New()` + 显式 `BindEnv`、强类型/APP_ENV/一次报告全部非法项）、logging（slog/字段/redaction 脱敏）、apperror（Error/构造器/Wrap/HTTP+SSE 映射与 SQLSTATE 翻译辅助）、middleware（固定顺序 recover → request-id → logging → rate-limit → timeout → body-limit → auth → handler、JSON 严格解码）、database（内部 pgxpool + GORM 连接池、statement/lock/idle 超时、golang-migrate embed runner、schema 版本与必需扩展校验）、identifier（UUIDv7/前缀 ID）/clock（UTC）/testsupport；单测覆盖成功/失败/panic/取消与中间件顺序
- [ ] 1.4 实现 Python `domain/{message,tool,errors,ports,agent/loop}` 与 `infrastructure/{config,observability,llm,tools}` 基础（从零实现；配置用 pydantic-settings，httpx `MockTransport` 测试）；`AppError` 层级与 adapter/HTTP/SSE 映射接入 `api/exception_handlers.py`；单测覆盖各错误映射与 `CancelledError` 重抛
- [ ] 1.5 按分层从零实现 Go `cmd/gateway` + `internal/apps/gateway/{app,config,router}` + `internal/modules/conversation/{handler,service,domain,client}` 与 Python `api/services/domain/infrastructure` 基础链路；每步运行 I4 契约回归测试确保兼容
- [ ] 1.6 配置 Python `import-linter`（层契约）与 Go 架构/import 检查，接入 `make check`；验证故意越层导入时检查失败

## 2. 契约、错误码与配置基线

- [ ] 2.1 落库 `contracts/error-codes.json`、`contracts/sse-events.json` 与 `docs/contracts.md` 一致；实现 Python/Go 契约测试校验 code、HTTP 状态、retryable、错误体字段、SSE 事件名
- [ ] 2.2 维护根 `.env.example`（键名/默认值/必填/密钥标记）与 `python/.env.example`；实现 Go Viper / Python pydantic-settings 配置加载优先级、`APP_ENV` 分层与 prod 安全闸门（prod 禁 mock/弱密钥/缺配置 fail-fast、JSON 日志、debug 关闭）；单测覆盖 dev 成功/prod 拒绝/非法值/未知字段拒绝
- [ ] 2.3 统一结构化日志字段/事件名与脱敏 helper；实现 `req_id` 生成/沿用/透传/响应回写；测试断言同一 req_id 贯穿并扫描日志无测试密钥/PII
- [ ] 2.4 实现 Go/Python `/health`、`/ready`（检查 PostgreSQL 连接/schema 版本/可用时扩展与模型配置+超时+版本，未就绪 503 且不泄露 DSN/密钥）与请求边界（body limit、deadline、超时、取消、流开始后不重试）；单测/httptest 覆盖 200/503/413/504/取消

## 3. Go toolservice 核心

- [ ] 3.1 定义 toolservice domain（工具注册/白名单/schema/错误/端口）与 `go/migrations/toolservice/0001_create_tool_tables.sql`（documents、idempotency_keys、audit_events、唯一/查询/清理索引，使用 PostgreSQL 类型 TIMESTAMPTZ/JSONB/UUID）+ golang-migrate runner（迁移/运行时角色分离）；testcontainers PostgreSQL 17/`TEST_DATABASE_URL` 验证空库/从上一版本升级/重复迁移/失败不半套/down-up/dirty 状态；`/ready` 校验 schema 版本
- [ ] 3.2 实现 repository（GORM v2 模型 + 同事务参数化 Raw/Exec/Clauses（复杂/锁/清理 SQL）、事务/WithinTransaction/用例层事务边界、显式 mapper、`23505`/`40001`/`40P01`/连接错误翻译）与合成文档 seed/reset（仅非 prod 校验）；PostgreSQL 17 集成测试覆盖成功/无记录/唯一冲突/死锁重试/context 取消/连接池关闭/prod 拒绝，并验证索引命中（`EXPLAIN (ANALYZE, BUFFERS)`）
- [ ] 3.3 实现工具：`calculator`、受限 `read_file`、SSRF 防护 `http_get`、`search_docs`；安全测试覆盖路径穿越、符号链接、内网/回环/元数据 IP、非白名单协议/主机、超大输入
- [ ] 3.4 实现工具执行 service：参数校验、幂等键（重放/冲突/并发单次执行）、并发上限与限流（过载 429/503）、超时/deadline/取消中止、权限校验、审计写入；单测/集成测试覆盖正面/反面/对抗/补充
- [ ] 3.5 实现 toolservice handler 与 `POST /v1/tools/{name}`、`/health`、`/ready`、鉴权/principal 中间件；httptest 覆盖 200/400/401/403/404/409/413/422/429/502/503/504 与统一错误体
- [ ] 3.6 实现 `cmd/toolservice/main.go` 组合根、SIGTERM 优雅退出与日志（连接池、statement/lock/idle 超时配置）；验证启动前迁移与 schema/扩展校验、依赖探测、退出时在途请求与连接池关闭

## 4. Python 工具编排与循环保护

- [ ] 4.1 实现 `ToolExecutor`/`ToolClient` 端口、`LocalToolExecutor`（保持 I4 兼容契约）与 `ToolServiceClient`（httpx 连接池、deadline/idempotency/request/session 头、错误翻译）；fake/httptest 单测覆盖超时/5xx/4xx/取消
- [ ] 4.2 实现 `ToolExecutionService`：`asyncio.gather` 并发 + semaphore、每轮/总调用上限、单工具超时+剩余 deadline、结果按 id 保序回填、部分失败隔离、结果截断与不可信标记；单测覆盖正面/部分失败/超限/截断/注入
- [ ] 4.3 实现有限重试（瞬时错误指数退避、复用幂等键、4xx 不重试、剩余 deadline 限制、取消不重试）；注入 fake sleep/clock 单测验证 attempt 与耗时边界
- [ ] 4.4 实现循环保护（MAX_ROUNDS、重复调用检测、总调用数）与 `BUDGET_EXCEEDED`/结构化终止；单测覆盖无限循环/重复调用/阈值边界
- [ ] 4.5 实现 `ChatService`/Agent 循环并接入新编排与统一日志/错误/取消；`/v1/chat` I4 契约回归测试、SSE 事件顺序与错误事件契约测试通过

## 5. 网关整合与运行时基线

- [ ] 5.1 Go 网关接入上游错误翻译、deadline、取消、统一错误体与 SSE 错误事件演进字段、请求日志、body limit；httptest 覆盖上游超时/断开/5xx/panic 脱敏/I4 兼容
- [ ] 5.2 实现 Go/Python 配置注入、启动校验、优雅退出、`make dev` 本地并发启动与 `make up/down` 最小 compose（mock/agent/toolservice/gateway）；验证 healthcheck、非 root、依赖启动顺序

## 6. 测试、演练与文档（随各组同步补齐）

- [ ] 6.1 编写 Python 分层测试：domain 纯单测、service fake 端口、contract fixtures、handler/SSE、httpx `MockTransport`、FastAPI mock 服务；Go 单元/httptest、PostgreSQL 17（testcontainers/`TEST_DATABASE_URL`，缺环境显式失败）集成/迁移/索引/契约测试、goleak；`go test -race ./...` 覆盖并发路径；`.golangci.yml` lint 通过
- [ ] 6.2 编写 mock e2e 脚本：起 mock/agent/toolservice/gateway/自定义 PostgreSQL 17，验证并发工具调用、部分失败、限流、取消、`/ready` 503/200、prod mock 拒绝、日志 req_id 贯通；接入 `make e2e`
- [ ] 6.3 扩展已建立的 `make docs-check`（在 task 1.0 的链接/标准文件/契约 JSON 基线上，增加必需章节、报告章节/Requirement 覆盖、脱敏模式）与质量门禁脚本（`check-test-matrix.sh`、`check-package-tests.sh`、`check-test-report.sh`、`test-report-stats.sh`）并接入 `make check`/`make verify`
- [ ] 6.4 完成 I5 文档落点：完善已建立的 `docs/README.md`（补充演练日期索引与报告链接）并扩展已建立的 `docs/database.md` 初版基线（I5 表/索引/迁移/观测/回退/恢复演练）、更新 `architecture.md`（拓扑/时序/状态）、`development.md`、`environment.md`（完整环境变量表含键名/默认/必填/密钥）、`operations.md`、`security.md`、`testing.md`、`adr/README.md`+0001+0003、runbook（含 migration-failed、postgres-backup-restore）、`docs/templates/test-report.md`、`docs/test-reports/README.md`；更新 `contracts.md`/`architecture.md`/`roadmap.md`/`README.md`，验证文档命令可执行、无敏感信息
- [ ] 6.5 执行数据演练：golang-migrate 空库/上一版本升级/重复/失败不半套/dirty 恢复、`pg_dump`/`pg_restore`（版本匹配）备份恢复、seed/reset prod 拒绝、优雅退出/重启；按 runbook 记录前后状态与证据
- [ ] 6.6 产出 `docs/test-reports/YYYY-MM-DD-add-tool-core.md`（11 章、追踪矩阵覆盖全部 Requirement、逐命令结果、缺陷/结论/签署），链接进 README/testing/报告索引；确认无 blocker/critical
- [ ] 6.7 运行 `make check`（lint、架构检查、test、`go test -race ./...`、e2e、docs-check）与 `openspec validate add-tool-core --strict` 全部通过

## 7. 集成验收与对抗性反查

### 测试矩阵

> 每行对应 `specs/*/spec.md` 的 `#### Scenario:` 或具体测试；第三列写测试名、命令或 tasks 编号。
> 不适用必须写具体原因，不能写「无 / N/A / 待补」。

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | I4 契约回归基线 + 正常工具调用/health/ready；tasks 1.1、4.5、5.1、6.1 |
| 反例 | 覆盖 | 非法参数/401/403/404/409/413/422/429/502/503/504 表驱动 httptest；tasks 3.2、3.5、4.1、5.1 |
| 并发 | 覆盖 | 并发工具调用耗时≈最慢、同一幂等键并发只执行一次、`go test -race ./...`；tasks 3.4、4.2、6.1 |
| 异常故障 | 覆盖 | 上游超时/5xx/断流、部分失败隔离、有限重试、连接池关闭；tasks 4.1、4.3、5.1、6.2 |
| 生命周期 | 覆盖 | SIGTERM 在途请求完成、启动迁移/schema 校验、优雅退出/重启、goroutine 无泄漏；tasks 3.1、3.6、5.2、6.5 |
| 数据量 | 覆盖 | 合成文档 seed、超大输入/结果截断、响应体与 PostgreSQL 索引检查（`EXPLAIN (ANALYZE, BUFFERS)`）；tasks 3.1、3.2、3.3、4.2、6.5 |
| 安全 | 覆盖 | 路径穿越/符号链接/SSRF、越权、注入、prod 禁 mock、日志脱敏扫描；tasks 3.3、3.5、4.4、6.2、6.3 |

### 动手前三问

- 并发 100 个会怎样：并发工具调用/重复幂等键/限流过载，由 tasks 3.4、4.2 覆盖。
- 数据 10 万条会怎样：文档与工具结果大小限制、截断与索引，由 tasks 3.2、3.3、4.2 覆盖。
- 进程被 kill 会怎样：在途请求与连接池关闭、PostgreSQL 事务/幂等占位过期接管与重启恢复，由 tasks 3.6、5.2、6.5 覆盖。

### 跨层时序三问

- 谁必须先于谁：工具执行前完成参数校验与幂等写入；流开始后不重试；见 tasks 3.4、4.3、5.1。
- 一个成功一个失败怎样：幂等键/审计写入失败不得执行工具；上游失败按错误契约降级；见 tasks 3.4、4.1、5.1。
- 中间被 kill 留下什么状态：PostgreSQL 事务回滚/幂等占位与 `pg_dump` 恢复点、重启后 DB 可恢复；见 tasks 3.1、3.4、6.5。

## Workflow follow-up

- 评审通过后归档：`openspec archive add-tool-core`；验证合并后的 `openspec/specs/` 可用 `openspec list --specs` 查看。
- 按 README 每阶段固定流程 commit/tag（需用户明确同意后执行）。
