# ADR 0000：技术栈基线

> 状态：已接受（2026-12-19，2026-12-24 修订）
> 范围：cairn 的运行时、框架、库、数据、检索、模型、存储、异步、测试、构建部署与版本锁定。数据模型见 [database.md](../database.md)，接口见 [contracts.md](../contracts.md)，规范见 [standards/](../standards/)。

## 1. 当前已落地基线（总览）

以下仅列仓库当前真实依赖与运行方式；Go 明细见 §2，I5–I8 规划项见 §3。

| 领域 | 当前选型 | 状态与边界 |
|---|---|---|
| 语言与工具链 | Go 1.27（[go/go.mod](../../go/go.mod)，module `github.com/MrBigPorter/cairn/go`）；Python 3.12（`>=3.12,<3.13`，uv + `python/uv.lock`，hatchling）；Bash/Make | Python 目前仅包骨架；当前实现语言为 Go |
| 进程与服务 | Go：`gateway`（唯一对外 HTTP 入口）、`migrate`（一次性迁移）、`identityctl`（运维 CLI） | Python agent、toolservice、ragservice、taskworker 属 I5–I8，未落地 |
| 构建与容器 | 多阶段 [gateway.Dockerfile](../../deploy/docker/gateway.Dockerfile)：`golang:1.27-alpine` 构建 → `alpine:3.22` 运行；非 root UID 10001；本地 `compose.yaml`、生产 `compose.prod.yaml` | 生产：只读根文件系统、`cap_drop: ALL`、`no-new-privileges`、`gateway` 仅绑定 `127.0.0.1:8080`、PostgreSQL 不发布宿主端口；`.env.prod` 权限 600、目录 700 |
| 部署与 CI/CD | [deploy-gateway.yml](../../.github/workflows/deploy-gateway.yml)：`main` 变更自动构建并推送 GHCR `ghcr.io/mrbigporter/cairn-gateway:<git-sha>` / `latest`；SSH 部署到 `/opt/cairn`（GitHub `production` environment），按 postgres → migrate → gateway 执行并等待 `/ready` | 只回滚 gateway 镜像，不回滚数据库迁移；无 PR CI 门禁、镜像扫描、SBOM、Actions SHA pin；仓库内无反向代理/TLS 配置；操作入口见 [deploy/README.md](../../deploy/README.md) |
| 可观测与运维 | `log/slog` JSON 日志、`X-Request-Id`、脱敏；`/health` 存活与 `/ready` 就绪；容器 healthcheck；生产 Docker `json-file` 日志轮转（10m × 3） | 当前无 metrics、trace、日志聚合、告警；缺口见 [observability.md](../observability.md) |
| 契约与文档门禁 | `contracts/*.json`（错误码、IM 消息、SSE 事件）；OpenSpec CLI `openspec validate --strict`；`scripts/docs/check-docs.sh` 校验相对链接、必需 standards 文件与 contract JSON 语法；Makefile 提供开发/部署入口 | 当前可执行门禁：`make docs-check`、`make validate-spec`、`make arch-check` |

## 2. Go 技术栈（当前已落地）

单一 Go module（Go 1.27），纯 Go 构建（`CGO_ENABLED=0`）；直接依赖版本见 [go/go.mod](../../go/go.mod)。

| 领域 | 选型与版本 | 用法与边界 |
|---|---|---|
| 语言与构建 | Go 1.27；`CGO_ENABLED=0`；`go build -trimpath -ldflags="-s -w"`，版本经 `-X .../internal/platform/version.Version` 注入 | 产物为 `/usr/local/bin/gateway` 与 `/usr/local/bin/migrate`；运行镜像 Alpine 3.22、非 root 10001 |
| 进程与装配 | 标准库 `flag`、`os/signal`、`context`；三个命令 `gateway`、`migrate`、`identityctl`；手工 composition root 在 `internal/apps/<service>/app` | 不使用 DI 框架；`cmd/*/main.go` 只映射退出码；优雅关闭顺序：`http.Server.Shutdown`（超时后 `Close`）→ 停止限流器 → 关闭数据库；装配处显式构造 repository/service/handler |
| HTTP 与路由 | Gin v1.12.0（`gin.New()`）；标准库 `net/http.Server`（四类超时）；自研中间件在 `internal/platform/middleware` | 禁用 `gin.Default()`/默认 Logger/Recovery；release 模式、未知字段拒绝等由 `httpx.Configure()` 经 `sync.Once` 统一设置；`RedirectTrailingSlash=false`、`RedirectFixedPath=false`、`HandleMethodNotAllowed=true`；中间件顺序固定：Recovery → RequestID → AccessLog → CORS → RateLimit → Timeout → BodyLimit → ReadinessGate → auth → handler；`http.Server.ErrorLog` 接入 slog warn |
| 请求/校验/响应/错误 | `go-playground/validator/v10` v10.30.1（Gin 绑定校验）；`google/uuid` v1.6.0（UUIDv7 实体 ID）；`internal/platform/{httpx,response,apperror}` | 统一 JSON 成功/错误信封；错误码与 `contracts/error-codes.json` 一致；不暴露堆栈、驱动原文或密钥；DTO 在 handler 边界绑定校验；`httpx` 为进程级 Gin 配置与严格路由唯一入口 |
| 配置与密钥 | Viper v1.21.0（局部实例 + `BindEnv` + mapstructure/v2 强类型）；gotenv v1.6.0；非密钥 `gateway.yaml` + 环境变量 | 优先级：默认值 < 非密钥 YAML < dev/test `.env` < 进程环境；staging/prod 忽略 `--dotenv`；`APP_ENV=prod` 拒绝默认/弱密钥与 mock identity，聚合全部非法项后 fail-fast；密钥只经环境变量注入，不写 YAML/日志；`_FILE` secret 未实现 |
| 认证与安全 | 自研 HS256 JWT（标准库 `crypto/hmac`、`crypto/sha256`、`crypto/rand`、`encoding/base64`、`encoding/json`）；API Key 仅存前缀与 SHA-256 摘要；`platform/redaction` | 支持 `kid` 轮换与旧密钥只验签，TTL 默认 900s；mock identity 仅 dev/test，生产禁 mock；鉴权中间件写入/覆盖可信身份头并剥离外部伪造头；未引入第三方 JWT 库；CORS、限流、BodyLimit 由 `gateway.yaml` 配置 |
| 日志与探针 | 标准库 `log/slog`；`internal/platform/logging`；`/health`、`/ready`；`database.SchemaProbe` | dev 输出 text、其他环境输出 JSON；`ReplaceAttr` 对敏感键、注册密钥与 error 字符串脱敏；请求级 logger 存入 context；`/ready` 校验数据库可达、`schema_migrations` 存在、非 dirty 且版本等于内嵌迁移最新版本；当前无 metrics/tracing SDK |
| 数据库访问 | PostgreSQL 17.7；GORM v1.31.2 + `gorm.io/driver/postgres` v1.6.3；pgx/v5 v5.13.0；`internal/platform/database` | GORM 是 repository 唯一业务 SQL/事务 API；pgxpool/stdlib 仅存在于平台层连接实现，不暴露给仓储/service/CLI；GORM 配置 `SkipDefaultTransaction=true`、`DisableAutomaticPing=true`、`DisableForeignKeyConstraintWhenMigrating=true`、默认丢弃 SQL 日志；连接池参数与 `statement_timeout`、`lock_timeout`、`idle_in_transaction_session_timeout`、`application_name` 经 pgx 设置；`WithinTransaction` 提供 context 传递、嵌套加入、panic 回滚；复杂 SQL/锁/向量使用同事务参数化 `Raw`/`Exec`/`Clauses`；生产禁用 AutoMigrate 与隐式关联写 |
| 迁移与就绪 | `golang-migrate/migrate/v4` v4.20.1 + `iofs` + Go `embed`；每服务独立 `go/migrations/<service>/` | 迁移为版本化 SQL 并 `//go:embed *.sql`；`migrate` 命令只执行 Up，Down steps 仅测试使用；迁移角色与运行角色分离；`migrate` 成功退出后 gateway 才启动，运行期 gateway 不执行 DDL |
| 限流与并发 | `golang.org/x/time/rate` v0.15.0 进程内限流；标准库 goroutine/context；`go.uber.org/goleak` v1.3.0 | 当前为单进程限流（`gateway.yaml` 默认 10 RPS/burst 20），无 Redis/分布式限流；并发测试通过 `-race` 且用同步原语；goleak 在测试中校验 goroutine 泄漏 |
| 测试 | 标准库 `testing` 表驱动 + 子测试、`httptest`、`go test -race -count=1`；`go/test/integration` 真实 PostgreSQL 17；`go/test/contract` 读取 `contracts/*.json`；`go/test/architecture` 使用 `go/parser`/`go/token` | 集成测试通过 `TEST_DATABASE_URL` 注入临时 PG17，缺失时 `make test`/`make test-integration` 显式失败；不使用 testify/gomock；`testcontainers-go` 尚未接入 |
| 静态检查与架构 | `golangci-lint` 配置（[.golangci.yml](../../.golangci.yml)：standard + errcheck/govet/ineffassign/staticcheck/unused，gofmt/goimports）；`make arch-check` | 架构测试强制目录归属与 import 方向：domain 仅标准库、跨模块仅 adapter→domain、禁 `transport/`、model 仅 repository 导入；`golangci-lint` 未进入 Makefile/CI；`make check-*`、`make verify`、统一测试报告脚本随 I5 6.3 落地 |

## 3. 规划选型（I5–I8，未落地）

| 领域 | 选定方案 | 约束与边界 |
|---|---|---|
| Python 服务基础与工具链 | `pyproject.toml` 已声明：FastAPI、uvicorn、pydantic v2、pydantic-settings、httpx、python-multipart；dev：pytest、pytest-asyncio、pytest-cov、ruff、import-linter、jsonschema、mypy、`httpx.MockTransport`；uv + `uv.lock` + hatchling；stdlib logging JSON | 服务代码尚未落地；composition root 显式注入，domain 不依赖框架/IO/环境变量；`.env` 由 pydantic-settings 统一读取，不再直接依赖 `python-dotenv`；prod 拒绝 mock/弱密钥/调试开关 |
| Python LLM 与解析 | 可选 `llm`：langchain-core / langchain-openai 仅做薄模型适配；可选 `ingestion`：Docling + pypdfium2 + RapidOCR + Pillow；可选 VLM 走 OpenAI-compatible 接口（`VISION_MODE=off\|mock\|openai`） | 控制循环、工具循环、状态机、RAG 规则、引用、阈值、预算、护栏自研；不引入 LangChain 编排/LangGraph/RAGFlow/Dify；mock 模型服务用 FastAPI 实现，prod 禁 mock；不默认 ColPali/多模态向量；云解析只保留 Parser adapter |
| 检索与模型服务 | PostgreSQL 17 + pgvector HNSW + `pg_textsearch` 真 BM25 两路召回 → RRF（k=60）→ 重排/降级；中文分词用合成语料在 `zhparser` / `pg_jieba` 中选定；Infinity 单容器提供 `BAAI/bge-m3`（1024 维）与 `BAAI/bge-reranker-v2-m3`（`/embeddings`、`/rerank`） | 自定义 PG17 镜像固定 digest，`shared_preload_libraries` 含 `pg_textsearch`，`/ready` 校验扩展与 `text_config`；模型 revision/前缀/池化/维度/索引参数变化创建新版本并走影子重建、评测、切换；若扩展不可验证则降级原生 `tsvector`，明确标注“词法召回（非 BM25）”并回写本 ADR |
| Go 扩展 | I5 `toolservice`、I7 `ragservice`、I8 如需 `taskworker`；R2 使用 `aws-sdk-go-v2`（仅 Go `ragservice` 持凭证）；pgvector/`pg_textsearch` 经 GORM 参数化 SQL；`internal/platform/{objectstore,worker,metrics,httpclient}` 预留 | 延续 Go 1.27 + Gin/GORM/Viper/slog 基线；当前无对象存储/向量检索依赖；`testcontainers-go` 待接入 |
| 对象存储与异步 | Cloudflare R2（S3 API，`aws-sdk-go-v2`）；PostgreSQL 任务表 + `FOR UPDATE SKIP LOCKED` 租约；Python 无状态 worker | 私有桶、租户隔离、内容寻址、鉴权代理或短时签名 URL；Python 不直连业务 DB/R2；不引入 Redis/Celery；不做本地存储切换 |
| 评测与可观测 | 仓库 JSON 评测集为唯一事实来源 + 确定性 `make eval` + 测试报告；日志/指标/span 字段对齐 OpenTelemetry GenAI 语义；真实模型 smoke 用 `RUN_REAL_LLM=1` 显式启用 | 当前不引入 OTel/Prometheus/Loki/Langfuse SDK；Langfuse 仅保留概念映射，后续单独立项；不做 LLM-as-judge 确定性门禁；不发送原始密钥、完整 prompt、未授权文档内容或 PII |

## 4. 许可注意

| 组件 | 许可/状态 | 处理 |
|---|---|---|
| Docling | MIT | 允许；随镜像保留 LICENSE/NOTICE |
| RapidOCR | Apache-2.0 | 允许 |
| pypdfium2 | BSD/Apache 系 | 允许 |
| pg_textsearch / pgvector | PostgreSQL License | 默认检索实现 |
| BGE-M3 / bge-reranker-v2-m3 | 以固定 revision 模型卡为准（需可商用，如 Apache-2.0/CDLA） | 锁定 revision，随镜像附许可/NOTICE |
| zhparser / pg_jieba | 选型验证时确认许可与分发方式 | 确认后固化并记录 |
| pg_search | AGPL-3.0 | 不默认引入 |
| VectorChord-BM25 | 许可声明冲突（AGPL/Elastic License v2 与 Apache） | 不默认引入 |
| PyMuPDF | AGPL | 禁止默认引入 |

其余 Go/Python 直接依赖以 MIT/BSD/Apache-2.0 为主；新增依赖须逐项确认许可与分发义务。

## 5. 版本锁定与变更规则

1. 依赖版本以 `go/go.mod` + `go/go.sum`、`python/uv.lock`、容器镜像 digest 为准；文档不把浮动版本号当锁。
2. 基础镜像（`postgres:17.7`、`golang:1.27-alpine`、`alpine:3.22`，digest 固定在 compose/Dockerfile）、自定义 PG17/Infinity 镜像与模型 revision 必须锁定精确版本；升级走单独 change 并跑迁移与检索回归。
3. 模型 revision、维度、归一化/前缀、分词配置变化必须创建新的 `embedding_version`/`vector_index_version`（见 [database.md](../database.md) §4），不得原地覆盖。
4. 新增依赖须有明确使用点、许可确认与测试；不残留未使用的 `go.mod` 依赖。
5. 选型变化先更新本 ADR（新增编号或修订并记录日期与原因），同一 change 同步 OpenSpec、依赖文件与文档。

## 6. 后置与不做

- 质量与供应链：PR CI 门禁（I5 6.3）、pre-commit、`pip-audit`/`govulncheck`、密钥扫描、SBOM/镜像扫描；Actions 版本尚未按 SHA 固定。
- 观测平台化：OTel/Prometheus/Loki SDK 与告警、Langfuse 接入（当前仅概念映射）；metrics/trace/日志聚合/告警均未实现。
- 可靠性：自动定时备份/PITR/异地副本与恢复演练、R2 生命周期/跨区容灾、上传恶意文件扫描；当前仅手工 `pg_dump` runbook，无演练记录。
- 容量与压测：k6/Locust/hey 及目标阈值待真实模型与数据后确定。
- 可选评测工具：Ragas/DeepEval/Promptfoo 仅作离线补充，不取代仓库固定评测集与确定性门禁。
- 存储与部署：Redis/消息队列、独立向量库/搜索服务（Qdrant/Elasticsearch）、嵌入式数据库、SaaS 云解析默认化、ColPali/多模态向量、K8s/Helm、配置中心、契约代码生成、多租户/RBAC 平台化、`_FILE` secret 注入。

## 7. 修订记录

- **2026-12-19**：初版技术栈基线。
- **2026-12-21**：Go HTTP 框架由标准库 `ServeMux` 改为 Gin，保留 `http.Server`、固定中间件顺序、统一错误体与脱敏日志，细节见 [go-engineering.md](../standards/go-engineering.md) §2。
- **2026-12-22**：Go 数据访问统一为 GORM v2，pgx 仅留平台层驱动细节，细节见 [database.md](../database.md) §1 与 [go-engineering.md](../standards/go-engineering.md) §5。
- **2026-12-24**：按仓库实况拆分已落地/规划选型，补齐 Go 技术栈明细、部署 CI/CD、认证、可观测、测试门禁与版本锁定；修正 CI/CD 现状描述。

## 8. 关联文档

- [database.md](../database.md)：数据所有权、迁移、版本、索引、任务租约、观测与恢复。
- [architecture.md](../architecture.md)：架构边界、运行时分工与路线。
- [contracts.md](../contracts.md)：接口、错误码与 SSE 契约。
- [environment.md](../environment.md)：环境矩阵、变量表、密钥规则与生产安全闸门。
- [deploy/README.md](../../deploy/README.md)、[production.md](../production.md)、[observability.md](../observability.md)：部署、生产基线与可观测现状。
- [go-engineering.md](../standards/go-engineering.md)、[python-engineering.md](../standards/python-engineering.md)、[testing-standards.md](../standards/testing-standards.md)。
