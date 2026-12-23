# Design: add-platform-architecture

> 本文件记录架构目录分层的决策、概念落位与现有实现到目标结构的映射；完整目标目录树只写在 [docs/architecture.md](../../../../docs/architecture.md) §7.2，规则细则以该文档、[naming-conventions.md](../../../../docs/standards/naming-conventions.md)、[go-engineering.md](../../../../docs/standards/go-engineering.md) 与 [database.md](../../../../docs/database.md) 为准。

## Context

- 当前 Go 代码按早期结构落地：`cmd/{gateway,identityctl,migrate}`、`internal/gateway/{domain,handler,middleware,repository,service,token,transport}`、`internal/platform/{apperror,config,database,httpx,logging,middleware,redaction,version}`。
- IM B1（`ffdba94` 及工作区并行会话改动）已实现平台身份/鉴权；本 change 只冻结未来架构，不迁移这些代码，避免与并行工作冲突。
- 约束：中台不含业务数据；单写者；Go 业务 SQL/事务统一用 GORM v2（常规 CRUD 用模型，向量/复杂 SQL/锁用同事务参数化 Raw/Exec/Clauses；pgx 仅平台驱动/连接池细节）；生产禁用 AutoMigrate；Redis/MQ 后置；代码注释与 commit message 英文，文档简体中文。

## Approaches

| 方案 | 描述 | 取舍 |
|---|---|---|
| A（选定） | `internal/platform` + `internal/modules/<能力>` + `internal/apps/<进程>` | 中台能力按业务域垂直切分，跨服务基础设施独立无业务；未来 toolservice/ragservice 与 gateway 共享 platform；进程装配集中在 apps，边界清晰 |
| B | 保持按服务平铺：`internal/gateway`、`internal/toolservice`、`internal/ragservice`，服务内再按层分 | 改动小，但跨服务共享基础设施与跨模块端口没有统一落点，容易复制 `gateway/domain`、`gateway/token`，服务间共享代码只能复制或造泛名包 |
| C | DDD 重架构：顶层 `pkg/` + `common/` + 全局 `models/` | 小工具集中，但 `pkg/` 无内部边界保护，`common/` 会吞噬业务概念，`models/` 让 DB 行泄漏到 handler/service，与单写者和分层规则冲突 |

选定方案 A，且进程壳命名使用 `internal/apps/<service>`（与未来 toolservice、ragservice 平级）。

## Decisions

### 1. 三层结构与唯一落点

- `internal/platform/<concern>`：跨服务通用基础设施，可被 modules/apps 引用；不含业务，不 import modules/apps/cmd。
- `internal/modules/<capability>`：中台能力域（identity、im、conversation、tool、rag、task、audit 及未来能力），按业务垂直切分；内部 `handler → service → domain ← repository`，可选适配目录 `token/ executor/ storage/ client/ adapter/`。
- `internal/apps/<process>`：进程壳，唯一 composition root 与生命周期所有者；HTTP 进程使用 `{app,config,router}`，CLI/worker 使用 `{app,config}`。
- 不设 `go/pkg/`、顶层 `models/`、`errors/`、`response/`、`middleware/`、`cache/`、`bloom/`、`common/`、`shared/`、`utils/`、`helpers/`、`misc/`。

### 2. 概念落位

| 概念 | 落位 | 规则 |
|---|---|---|
| model | `modules/<cap>/repository/model` | 仅 DB 行/GORM record/表名，仅 repository 导入；domain 模型在 `domain/`，HTTP DTO 在 `handler/*_dto.go`；禁止全局 `models/` |
| pkg | 不建 `go/pkg/`（无例外） | 通用基础设施进 `platform/<concern>`；如未来确需独立可复用库，不在本仓库 `go/` 内新建 `pkg/`，须另立仓库/模块并经 OpenSpec 评审 |
| middleware | 通用 `platform/middleware`；鉴权 `modules/identity/handler` | 固定顺序只在 `apps/<service>/router` 注册一次；业务资源授权在模块 service；幂等键仅头解析 |
| cache | `platform/cache`（端口 + `memory/`；`redis/` 预留） | DB 是真相源；命名空间 `<service>:<module>:<entity>`；TTL/失效/防击穿；不可用降级查 DB；模块通过端口注入 |
| bloom | `platform/bloom`（纯算法；`redis/` 预留） | 仅作“肯定不存在”的负向加速；误判回源 DB；可从 DB 重建/轮换；不承担正确性 |
| errors | `platform/apperror` + 模块 `domain/errors.go` | 契约错误码单源；repository/client 翻译驱动/上游错误；handler 映射；禁止顶层 `errors/`，禁止比较错误字符串 |
| response | `platform/response`（成功/流式）+ `platform/apperror`（错误） | handler 不直接 `c.JSON` 或手写 body；`platform/httpx` 管引擎与绑定；SSE 逐事件 flush/heartbeat 由 response 提供 |
| config | `platform/config` + `apps/<service>/config` | platform 只管加载/校验机制；服务级配置在 apps；模块用 Options 注入，不读环境变量 |
| client/httpclient | `platform/httpclient` + 模块 `client/` | 通用出站策略在 platform；上游 DTO/路径在模块 client；不跨模块直连 DB |
| outbox/events | 模块 `service/` + `repository/` | 状态与事件同事务写库；提交后 worker 投递；多实例租约/重试/重放；不依赖内存 emit；不引入 MQ |
| worker/leases | `platform/worker` + 模块 service/repository | 后台生命周期在 app 启停；租约 SQL 在拥有该表的 repository |
| storage | `platform/objectstore` + 模块 `storage/` | 凭证只属对应服务（如 ragservice 的 R2）；流式上传限长/哈希；不整文件入内存 |
| auth/token | `modules/identity/{domain,service,token,handler}` + `platform/requestcontext` | 签发/验签/回源查库/scope 在 identity；中间件仅协议适配；principal/scopes 写入中性请求上下文，其他模块不 import identity/handler |
| observability | `platform/{logging,redaction,metrics,tracing}` + `modules/audit` | 低基数指标；request-id 全链路；业务模块在自身 domain 定义审计端口，`modules/audit/adapter` 实现并写本服务 `audit_events`，禁止直接 import audit service/handler 或自写 `audit_events` SQL |
| tests | `platform/testsupport` + `go/test/{architecture,integration,contract}` | 真实 PostgreSQL 17；fake 放测试包；helper `newXxx(t)`；契约测试读 `contracts/` |
| migrations | `migrations/<service>/` | 按服务 DB；表所有权按模块登记到 database.md；跨模块禁止 JOIN/直读表 |

### 3. 小工具包统一落位

用户确认：`errors`、`response`、`cache`、`bloom` 等小工具包统一放 `internal/platform/<名称>`，不建 `go/pkg/`、`common/`、`shared/`、`utils/`；只被单一模块使用的小 helper 留在该模块内，不硬抽公共包。

| 名称 | 目录 | 说明 |
|---|---|---|
| errors | `platform/apperror` | 契约错误码/类型/分类/错误信封写出；不命名为 `errors`，避免与标准库冲突 |
| response | `platform/response` | 成功 JSON、空响应、SSE/流式、响应头统一写出 |
| middleware | `platform/middleware` | 通用中间件；鉴权适配独立在 `modules/identity/handler` |
| cache | `platform/cache`（`memory/`、`redis/` 预留） | 缓存端口与实现；`redis/` 后置不加依赖 |
| bloom | `platform/bloom`（`redis/` 预留） | 纯布隆过滤器算法与序列化 |
| crypto | `platform/crypto` | 安全随机、常量时间比较、HMAC/hash helper |
| identifier / clock / pagination | `platform/{identifier,clock,pagination}` | ID 生成、可注入时钟、分页游标编解码 |
| redaction / logging / config / version | `platform/{redaction,logging,config,version}` | 脱敏、结构化日志、配置加载、版本信息 |
| httpx / requestcontext / database | `platform/{httpx,requestcontext,database}` | Gin 引擎与绑定、请求上下文中性类型、PostgreSQL/事务/迁移 |
| websocket | `platform/websocket`（预留） | IM B4 WS upgrade/心跳/连接生命周期原语；业务 hub 在 `modules/im` |
| httpclient / resilience / worker / objectstore | `platform/{httpclient,resilience,worker,objectstore}` | 预留：出站 HTTP、重试/熔断、后台循环与租约原语、S3/R2 适配 |
| metrics / tracing / testsupport | `platform/{metrics,tracing,testsupport}` | 低基数指标、OTel 预留、测试支撑 |

### 4. 依赖与边界规则

- **进程入口**：`cmd/<process>/main.go` 只处理 flags、信号与退出码，调用 `apps/<process>/app`。
- **apps**：`router` 只依赖模块暴露的路由注册接口与已构造中间件，不 import repository、不碰 DB；`app` 是唯一装配点与生命周期所有者。
- **modules**：`handler → service → domain ← repository`；domain 仅标准库；repository 只实现本模块 domain 端口并持有本模块 SQL；`repository/model` 私有；可选适配目录 `token/ executor/ storage/ client/ adapter/`。跨模块 `adapter/` 只做端口适配并调用本模块 repository（事务经消费方 neutral 事务端口传递），不直接持有数据库句柄或写 SQL；审计事件由业务模块在自身 domain 定义审计端口、`modules/audit/adapter` 实现，禁止业务模块直接 import audit service/handler 或自写 `audit_events` SQL。
- **跨模块**：消费方在自己 `domain` 定义中性端口（仅 ID/基础类型/中性 DTO）；提供方在 `adapter/` 写实现（如 im 实现 identity 的 `ParticipantProvisioner`）。**唯一允许的跨模块 import 是提供方 adapter 引用消费方 `domain` 端口接口**；禁止 import 对方 repository/service/handler，禁止直接使用对方 domain 实体做业务，禁止跨模块 JOIN；端口统一在 `apps/<service>/app` 注入，不得形成包循环。跨模块传递身份/请求上下文只走 `platform/requestcontext`，不 import 对方 handler。
- **跨服务**：外部只进 gateway；内部服务不暴露；Go 之间走 HTTP 契约 + 模块 `client/`；单写者，Python/其他服务不直连数据库。
- **platform 无环依赖矩阵**：

| 包 | 允许依赖 | 禁止依赖 |
|---|---|---|
| `apperror` | 标准库、`contracts` 生成物（如有） | 其他 `platform/*`、Gin、modules/apps |
| 中性叶子：`requestcontext`、`requestid`、`config`、`logging`、`redaction`、`identifier`、`clock`、`crypto`、`version`、`pagination` | 标准库/三方库（按需）；`requestcontext`/`requestid` 不依赖 HTTP 层 | `httpx`、`middleware`、modules/apps |
| `middleware` | `apperror`、`requestid`、`requestcontext`、`logging`、`redaction`、`response` | modules/apps、具体业务鉴权 |
| `httpx` | `apperror`、`requestid`、`logging` | `response`、`database`、modules/apps |
| `response` | 标准库 | Gin、`middleware`、`requestcontext`、`apperror`（错误体统一由 `apperror` 写） |
| `database` | 标准库、GORM（内部 pgxpool）/golang-migrate、`config`/`logging` | HTTP 层（`httpx`/`middleware`/`response`） |
| `cache`、`bloom`、`objectstore`、`httpclient`、`worker`、`resilience`、`metrics`、`tracing` | 标准库/三方库、中性叶子（按需） | modules/apps、具体业务配置、`platform` HTTP 层（`httpx`/`middleware`/`response`） |
| `websocket` | 标准库、WS 库、`logging`/`redaction` | modules/apps、具体业务 hub |
| `testsupport` | 测试库、其他 `platform/*`（含 `httpx`/`cache`/`bloom` 用于 HTTP/日志断言与 fake） | modules/apps/cmd 生产装配；仅 `_test.go` 与测试二进制可导入 |

具体依赖由 `go/test/architecture` 在后续迁移 change 中守护；本 change 只冻结规则。

### 5. 预留与演化规则

- 预留目录只冻结归位规则，**不提交空目录、不提前实现**；只有对应 OpenSpec change 需要时才创建。
- 单模块文件过多或出现独立数据所有权/生命周期时，先在设计确认，再按子域拆为 `modules/<capability>/<subdomain>/{domain,service,repository,handler}`。
- 不得未经设计新增顶层目录或泛名包（`utils/`、`common/`、`shared/`、`helpers/`、`misc/`）。
- `apps/<process>` 覆盖所有进程入口（HTTP 服务与 CLI）；HTTP 服务使用 `{app,config,router}`，CLI/worker 使用 `{app,config}`（如需）。
- 配置、日志、时钟、ID、缓存、布隆等通过构造参数注入；禁止包级可变单例、import 时读 env/连 DB；`platform` 不放业务实体（principal 上下文只放中性的 `app_id/principal_id/type/scopes` 字符串）。

### 6. 现有代码 → 目标映射（后续迁移参考，本 change 不执行）

| 现有位置 | 目标位置 |
|---|---|
| `cmd/gateway/main.go` 的 `buildServerOptions` | `apps/gateway/app` |
| `gateway/server.go` | `apps/gateway/{app,router}`（迁移时移除 legacy `NewServer`） |
| `gateway/{domain,service,repository,handler}/identity` | `modules/identity/*` |
| `gateway/token` | `modules/identity/token` |
| `gateway/middleware/authentication.go` | `modules/identity/{service,handler}` 用例与适配 |
| `gateway/transport` | 拆入模块 handler、`platform/apperror`、通用 middleware；不保留 `transport` |
| `gateway/{domain,repository}/im` | `modules/im/*`；对 identity 的耦合改为 im `adapter/` 实现 identity 端口 |
| `cmd/identityctl` 逻辑 | `apps/identityctl` |
| `cmd/migrate` 逻辑 | `apps/migrate` + `platform/database` |
| `gateway/handler/health_handler.go`、`health_handler_test.go` | `apps/gateway/router/health_handler.go`（进程级 `/health`、`/ready` 路由） |
| `gateway/handler/response.go` | 并入 `platform/response` 与 `platform/apperror` 写入口后移除；handler 不保留本地编码入口 |
| `platform/config` 中服务专属 auth 配置 | `apps/gateway/config`（或模块 Options） |
| `platform/httpx.WriteError` | 与 `platform/apperror` 写出收口 |
| `platform/middleware` 通用件 | 保留在 `platform/middleware`；认证拆回 identity 模块 |

### 7. 错误翻译点、日志脱敏点与安全闸门

- 错误翻译点：repository 翻译驱动错误为模块 domain 错误；模块 client 翻译上游错误；handler 映射为 `platform/apperror` 契约错误；`apps/<service>/router` 的 Recovery/404/405 使用统一错误体。
- 日志脱敏点：`platform/redaction` 负责字段脱敏；`platform/logging` 构造 request-scoped logger；`platform/middleware` 的 logging/recovery 与 `platform/httpclient` 的出站日志禁止输出凭据、完整 prompt、SQL 参数与堆栈到响应。
- 生产安全闸门：配置校验 fail-fast；`APP_ENV=prod` 拒绝默认密钥/弱密钥/未指定配置；运行时不执行 DDL；`platform/testsupport` 的 mock 能力禁止进入 prod 装配。
- 环境行为：测试/本地可用 `platform/cache/memory` 与 fake；Redis/对象存储/MQ 仅在后置 change 引入，不在当前 go.mod 增加依赖。

## Migration Plan

1. 本 change 只落文档与 OpenSpec 记录，经 `make docs-check`、`make validate-spec`、`openspec validate add-platform-architecture --strict` 校验。
2. 人工确认后，由独立迁移 change 按“平台叶子包 → apps/gateway 装配 → identity 模块 → im 模块 → CLI/migrate”顺序渐进迁移，每步保持行为与测试通过。
3. 预留能力（cache/bloom/outbox/websocket/objectstore 等）在对应功能 OpenSpec change 中首次创建，不在本 change 预建空目录。

## Risks / Trade-offs

- **文档与当前代码不一致**：所有权威文档明确标注“迁移目标，当前实现未迁”，避免误以为现有代码已符合。
- **预留目录过度设计**：通过“只冻结归位、不建空目录、不提前实现”约束；首次真正使用前需 OpenSpec change。
- **与并行会话冲突**：本 change 不触碰任何 `.go` 文件与现有未提交改动，仅更新指定文档；`docs/current-task.md` 追加架构工作说明时保留现有内容。
- **跨模块端口被滥用**：只允许提供方 adapter 引用消费方 `domain` 端口接口；禁止其他跨模块 import，后续用 `test/architecture` 守护。

## Open Questions

- 无阻塞项；具体代码迁移 change 拆分顺序与工作量在人工确认后单独立项。
