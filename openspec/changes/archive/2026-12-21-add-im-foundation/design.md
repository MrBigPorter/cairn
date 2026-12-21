# Design

> 环境、运行时、数据库、身份模型与鉴权测试基线已按 IM 总设计第 2、3 章与 [docs/environment.md](../../../../docs/environment.md) 补充；本轮只固化设计与契约，身份/鉴权实现任务保持未勾选，确认后按 tasks.md 第 5 节实施。

## Context

- 变更范围与导航见 [proposal.md](proposal.md)；行为规格见 [specs/im-foundation/spec.md](specs/im-foundation/spec.md)。
- 共享约束见 IM 总设计第 1 章（硬不变量）、第 2 章（环境与分层）与第 3 章（身份模型与鉴权边界）：[../add-im-core/design.md](../../add-im-core/design.md)。
- IM 首版为纯 Go；Go 是唯一外部入口与数据写者；不修改、不启动 Python 服务。
- B1 身份方向：JoyMini 等业务后端继续负责用户登录；业务后端用带命名 API Key 向 Cairn 换票；Cairn 幂等映射平台账号、外部身份与 app principal，仅在请求 `im` scope 时创建 IM participant 投影，并签发短期平台访问令牌。平台身份层、token 与身份来源端口跨 IM/未来 AI 共用；app 是接入平台/租户边界，同一平台多个后端共享 app、使用多把 API Key。Cairn 暂不实现登录/OTP/OAuth，但保留 `accounts`、`app_identity_sources` 与 `IdentityAssertionVerifier` 端口供未来统一登录扩展。

## Goals / Non-Goals

**Goals**

- 平台身份模型、鉴权边界、运行时与迁移基线的可测试设计：显式 app/多 API Key 与身份来源白名单、account/external identity/principal 与 IM participant 投影分层、`im` scope 的短期平台访问令牌换发与校验、统一错误码与脱敏日志、真实 PostgreSQL 17 并发/迁移验证。
- 以最小核心闭环交付 B1 身份能力，同时为后续会话角色（B2/B5）、能力策略（B3）、AI 能力域与 Cairn 统一登录预留扩展缝隙。

**Non-Goals**

- 本阶段不做 B2–B7 的业务能力；不做 Cairn 登录/OTP/OAuth/密码/登录会话/账号凭据表，不做平台级角色表/完整 RBAC/管理后台；不做 Python 集成、前端与运营后台。
- 不实现跨身份提供方自动账号合并、平台/租户父表、API Key 配额/限流、凭据经 query 传递，也不迁移 JoyMini 用户业务数据。

## Decisions

### D1 目录与分层映射（环境、运行时与身份/鉴权部分已细化）

- `go/cmd/gateway/main.go`：composition root，只负责信号处理、配置/日志/连接池/HTTP server 装配与退出码；启动顺序为配置加载校验 → 日志 → 数据库与依赖装配 → 监听 → 优雅退出。
- `go/internal/platform/{config,logging,database,version}/`：强类型配置与 Viper 显式 `BindEnv`、结构化日志与脱敏、PostgreSQL 连接池与迁移版本检查、版本信息；不承载 IM 业务。
- `go/internal/gateway/handler/health_handler.go`：`/health`、`/ready` 协议入口，只调用就绪探针并编码响应；不写业务分支或 SQL。HTTP 层使用 Gin：`gin.New()` 在 `server.go` 单一位置按固定顺序 `router.Use(...)` 注册全局中间件，`internal/platform/httpx` 负责 release 模式、严格路由、未知字段拒绝、统一 404/405 与 `BindJSON[T]` 校验映射；底层 `http.Server` 四类超时与优雅关闭不变，`apperror` 不依赖 Gin。
- 平台身份与 IM 投影固定落点：
  - `go/internal/gateway/domain/identity/`：平台身份实体与值对象（App、APIKey、AppIdentitySource、Account、ExternalIdentity、Principal）、显式类型/状态枚举、领域错误与端口（IdentityRepository、APIKeyRepository、AppIdentitySourceRepository、IdentityAssertionVerifier、TokenIssuer、ParticipantProvisioner、Clock）。不依赖 Gin、pgx、配置或 IO；不包含 Participant 实体或 IM 表映射。
  - `go/internal/gateway/service/identity/`：换票用例（API Key 验证 → 身份来源白名单与 scope 校验 → 外部身份断言验证 → 事务内幂等 account/external identity/principal upsert → 请求含 `im` 时通过 `ParticipantProvisioner` 投影 → 签发平台访问令牌）与受保护请求身份解析。只依赖 domain 端口。
  - `go/internal/gateway/repository/identity/`：pgx 实现平台身份仓储、API Key 按前缀查询与事务内幂等 upsert；以数据库唯一约束和冲突重读兜底并发，不使用进程内锁或缓存作为正确性保证；只访问平台身份表。
  - `go/internal/gateway/domain/im/`、`service/im/`、`repository/im/`：B1 仅放 IM participant 领域实体、投影用例与仓储（`participant.go`/`participant_service.go`/`participant_repository.go`），由 IM 模块独占写入；通过实现 `ParticipantProvisioner` 端口参与换票事务，不读写平台身份表。
  - `go/internal/gateway/handler/identity/`：`POST /v1/auth/token` 协议入口，校验严格 JSON 请求、调用 service、把领域错误翻译为统一错误体；只接受 `X-API-Key`。
  - `go/internal/gateway/middleware/`：`authentication.go` 验证平台访问令牌，调用身份解析端口加载启用状态 app/principal 并检查 scope；IM 路由再经 participant 解析端口加载启用状态 participant，将 `app/principal/participant/scopes` 写入请求上下文并设置内部传播头。受保护路由组在全局中间件之后挂载，仍保持 `server.go` 单一全局 `router.Use` 注册点；不直接写 SQL。
  - `go/internal/gateway/client/`：本阶段无出站身份来源网络调用；仅供后续登录/OAuth 等适配器扩展。
- `go/migrations/gateway/`：gateway 数据库迁移唯一目录；迁移由独立迁移入口使用迁移角色执行，运行时 gateway 只校验 schema 版本。
- 依赖方向固定为 `handler/middleware → service → domain ← repository/infrastructure`；domain 不依赖框架、DB 与 IO；平台身份模块不 import IM 领域模型（通过端口协作），IM 模块不读写平台身份表，两者均不得 import 未来 AI/Python 模块。

### D2 数据所有权与迁移（环境基线与身份表结构已细化）

- 平台身份与 IM 归属 `gateway`：PostgreSQL 17 数据库 `cairn_gateway`，迁移目录 `go/migrations/gateway/`；平台身份表集（`apps`、`api_keys`、`app_identity_sources`、`accounts`、`external_identities`、`principals`）由平台身份模块独占，IM 表集（`participants` 及后续 IM 表）由 IM 模块独占；各模块只写自己的表、不跨表 JOIN，通过端口协作；未来 AI 不持有该库凭据。
- 角色分离：`cairn_migrator` 负责迁移/DDL（owner），`cairn_runtime` 仅拥有必要 DML/序列权限、无 DDL、非超级用户；运行时禁止 GORM AutoMigrate 与其他隐式 DDL。
- 迁移前置于服务启动，使用 `GATEWAY_MIGRATION_DATABASE_URL`，仅迁移步骤读取；运行时只使用 `GATEWAY_DATABASE_URL`。迁移文件合并后不可修改，采用 forward-only + expand-contract；破坏性变更需备份/恢复点和独立评审，细节沿用 [database.md](../../../../docs/database.md) §2。
- 启动校验：配置合法后建立带超时/池上限的连接池，检查数据库连接、schema 版本与 dirty 状态；IM profile 不要求 pgvector/`pg_textsearch` 等扩展，仅在启用对应能力的 profile 中检查扩展。版本不匹配、dirty 或连接失败时不进入就绪，`/ready` 返回 503 且不执行写副作用。
- `/health` 仅报告进程存活；`/ready` 检查当前 profile 的数据库连接、迁移版本/dirty 与必要配置，不检查未启用的 AI/工具/RAG 依赖；响应不暴露 DSN、凭据或堆栈。

**B1 身份表结构边界（迁移 `0002_identity_baseline.up/down.sql`，本轮不写 SQL）**

| 表 | 归属 | 逻辑字段 | 关键约束 / 行为 |
|---|---|---|---|
| `apps` | 平台身份 | `id`、`code`、`name`、`status`、`created_at`、`updated_at` | `code` 唯一规范化小写 slug，标识接入平台/租户边界；`status` 仅 `ACTIVE/DISABLED` |
| `api_keys` | 平台身份 | `id`、`app_id`、`name`、`key_prefix`、`key_hash`、`scopes`、`status`、`last_used_at`、`created_at`、`revoked_at` | 关联 `apps`；`(app_id, name)` 唯一，`key_prefix` 唯一；仅存 `cairn_ak_<prefix>_<secret>` 的前缀与 SHA-256 哈希，不存明文；`scopes` 非空且为允许能力域子集（B1 仅 `im`）；同一 app 可多把命名 key 轮换/撤销；`status=REVOKED` 与 `revoked_at` 成对约束 |
| `app_identity_sources` | 平台身份 | `app_id`、`provider`、`issuer`、`created_at` | 关联 `apps`；主键/唯一 `(app_id, provider, issuer)`；`provider`/`issuer` 为规范化小写 slug；定义该 app 的 API Key 可断言的来源命名空间，未登记返回 403 |
| `accounts` | 平台身份 | `id`、`status`、`created_at`、`updated_at` | 平台级全局账号容器；`status` 仅 `ACTIVE/DISABLED`；不存登录凭据、密码、手机号或 JoyMini 业务字段 |
| `external_identities` | 平台身份 | `id`、`account_id`、`provider`、`issuer`、`subject`、`created_at`、`updated_at` | 关联 `accounts`；`(provider, issuer, subject)` 唯一；`provider`/`issuer` 规范化小写 slug，`subject` 限长 1–255、拒绝控制字符/首尾空白、不擅自大小写折叠；一个外部身份只映射一个账号；按 `account_id` 建索引 |
| `principals` | 平台身份 | `id`、`app_id`、`account_id`（可空）、`principal_type`、`display_name`、`avatar_url`（可空）、`status`、`created_at`、`updated_at` | 关联 `apps` 与 `accounts`；`principal_type`/`status` 显式 CHECK；account-backed principal 以 `(app_id, account_id) WHERE account_id IS NOT NULL` 部分唯一；`HUMAN/OPERATOR` 必须关联 account，`BOT/AGENT/SERVICE` 可无 account；最小展示资料仅存于 principal，不含业务字段；按 `(app_id, status)` 建索引 |
| `participants` | IM | `id`、`app_id`、`principal_id`、`participant_type`、`status`、`created_at`、`updated_at` | 关联 `principals`；`app_id` 与 principal 所属 app 一致；`principal_id` 唯一（B1 一对一）；`participant_type`/`status` 显式 CHECK；不存展示字段、业务属性或 `handlerId` 哨兵 |

- 单源枚举/状态：`ACTIVE|DISABLED`（app/account/principal/participant）、`ACTIVE|REVOKED`（api_key）、`HUMAN|BOT|AGENT|OPERATOR|SERVICE`（principal/participant type）；B1 不建登录凭据表、验证码表、OAuth 绑定表、会话角色表与审计表。
- 换票幂等语义：同一外部身份在同一事务内复用或创建唯一 `account + external_identity + app principal`，请求 scope 含 `im` 时由 IM 参与者投影创建/复用唯一 participant；并发冲突依赖数据库唯一约束失败后重读，禁止依赖 Go 进程内 map/锁；任一写入失败整事务回滚，不产生半个账号、孤立 principal 或缺失 participant。
- 迁移文件名配对 up/down；down 按外键逆序删除；迁移测试覆盖空库 up/down/再 up、约束冲突、权限（runtime 无 DDL）与失败注入无半套 schema；不把 app、身份来源或 API Key seed 写进迁移。
- 受控发放：app、`app_identity_sources` 与 API Key（明文仅发放时一次）由受控运维入口/CLI 创建，明确同平台多后端使用多把命名 key；不提供 B1 管理 API，不在启动时自动 seed。

### D3 错误翻译与日志脱敏（身份/鉴权与运行时已细化）

- **翻译点**：domain 返回类型化领域错误（如 `ErrInvalidCredential`、`ErrCredentialDisabled`、`ErrForbidden`、`ErrInvalidIdentityInput`、`ErrScopeNotAllowed`、`ErrIdentitySourceNotAllowed`、`ErrPersistenceUnavailable`）；service 不感知 HTTP；`handler/identity` 与鉴权中间件是唯一 HTTP 翻译点，统一调用 `apperror` 输出契约错误体。禁止 handler/service 直接拼错误 JSON 或把驱动错误/SQL/堆栈写入响应。
- **错误映射**：

| 条件 | HTTP | `code` | 副作用 |
|---|---|---|---|
| 请求体缺字段、未知字段/畸形 JSON、`principal_type` 非法、`scopes` 为空/语法非法/未知 scope、`provider`/`issuer`/`subject` 格式非法 | 400 | `INVALID_REQUEST` | 无写入 |
| 缺失/畸形凭据；平台访问令牌签名不合法、过期、算法不符或未知 `kid`；API Key 不存在、已撤销、哈希不匹配；app/principal/participant 为禁用状态 | 401 | `UNAUTHORIZED` | 无写入，不区分具体失败原因，不泄露账号是否存在 |
| app 断言未在 `app_identity_sources` 登记的命名空间；请求 scopes 不是 API Key 允许 scopes 的子集；合法 token 缺少接口所需 scope、跨 app 访问、冒用其他 principal/participant 或后续权限不足 | 403 | `FORBIDDEN` | 无写入，不泄露资源是否存在 |
| 数据库连接/事务不可用或超时 | 503 | `SERVICE_UNAVAILABLE` | 事务回滚，无部分写入；`retryable=true` |
| 未分类内部故障 | 500 | `INTERNAL_ERROR` | 不泄露内部细节 |

- **审计字段**：换票成功/失败与受保护请求鉴权拒绝输出结构化事件 `event=identity_token_exchange` 或 `identity_auth_failed`，字段含 `ts/level/service/req_id/event/result/app_id/api_key_id/principal_id/participant_id/principal_type/provider/issuer/scopes/error_code/duration_ms`（解析成功时填 ID，失败时按已知信息填，无值省略）。B1 通过脱敏结构化日志形成可追溯审计；持久化审计表在后续阶段统一落地。禁止记录 API Key 明文或完整 `key_prefix`、平台访问令牌、签名、Authorization/X-API-Key 头、外部 `subject`、昵称/头像/展示资料与请求体原文。
- **日志与脱敏点**：
  - 配置校验：只报键名与非法原因，脱敏签名密钥、previous verify keys、DSN、密码；
  - AccessLog/中间件：不记录请求 header/body；如记录路径，凭据不得出现在 query/path；`X-Request-Id` 贯穿换票与业务请求；
  - 换票响应：返回 `access_token`、`token_type`、`expires_in`、`scopes`，设置 `Cache-Control: no-store`，不返回 API Key、participant 标识或内部堆栈；
  - 错误响应：只含固定脱敏 message、`code`、`request_id`、`retryable`；不区分“账号不存在/已禁用”以免枚举；
  - Recovery/panic：沿用统一脱敏，不输出 token/header；
  - 仓储与审计：API Key 只从 `key_prefix` 定位后用恒定时间比较 SHA-256 哈希；token 只在签发响应与内存中存在；测试断言标记 API Key/token/签名/外部 subject/展示资料不出现在日志、错误与审计中。

### D4 环境行为与生产安全闸门（已按 IM 总设计第 2、3 章细化）

- `APP_ENV` 只控制 `dev`/`test`/`staging`/`prod` 的安全严格度；部署 `im` profile 只启动 Go `gateway` + PostgreSQL 17，不启动、不构建、不依赖 Python、LLM/embedding、models、R2、toolservice、ragservice、Redis/MQ。
- 配置在 composition root 一次性强类型加载；优先级为默认值 < 非密钥可选文件 < 本地开发 `.env` < 进程环境；生产密钥只从环境/受控注入读取；错误聚合 fail-fast。测试直接注入配置，不依赖进程环境。
- 命名空间：通用 `APP_ENV`/`SERVICE_NAME`/`VERSION`/`LOG_LEVEL`；进程 `GATEWAY_*`（`GATEWAY_HTTP_ADDR`、`GATEWAY_DATABASE_URL`、`GATEWAY_MIGRATION_DATABASE_URL`、`GATEWAY_SHUTDOWN_TIMEOUT_SECONDS` 等）；平台级身份与鉴权 `AUTH_*`（Go gateway 独占读取，IM 与未来 AI 共用同一套配置和令牌语义）；IM 能力 `IM_*` 只承载进程资源参数，不承载鉴权键。完整变量表与默认值以 [docs/environment.md](../../../../docs/environment.md) 为准，不在此复制。
- **平台级身份配置键设计（实现任务 5.1 与 `docs/environment.md`、`.env.example`、config 校验同一变更登记；本轮不修改 `.env`/`.env.example`）**：
  - `AUTH_TOKEN_SIGNING_KEY`：平台访问令牌 HMAC-SHA256 签名密钥，密钥类配置；`staging/prod` 必须显式注入且长度 ≥ 32 字节；`dev/test` 允许合成值或测试注入；prod 闸门拒绝缺失、已知弱密钥、默认密钥与示例密钥。
  - `AUTH_TOKEN_SIGNING_KEY_ID`：当前签名密钥的 `kid`，写入 token header 并与验签密钥表对应；非空、规范化且不得与 previous keys 中的 `kid` 重复；`staging/prod` 必须显式注入，`dev/test` 允许测试注入或非敏感默认值。
  - `AUTH_TOKEN_PREVIOUS_VERIFY_KEYS`：可选 `kid:key` 列表，仅在密钥轮换窗口用于验签旧 token，绝不用来签发；每项密钥长度与格式校验同签名密钥；prod 闸门拒绝畸形、弱密钥或与当前 `kid` 冲突的条目。
  - `AUTH_TOKEN_TTL_SECONDS`：平台访问令牌有效期（秒），默认 900，允许范围 60–3600；属于时长上限参数，不是能力策略开关。
  - `AUTH_MOCK_IDENTITY_ENABLED`：仅 `dev/test` 可显式开启的 mock 身份来源适配器开关，默认 `false`；`staging/prod` 启动时拒绝为 `true`，生产闸门不接受任何 mock 身份路径。
  - API Key 本身不是环境变量：仅以 `key_prefix + key_hash` 存数据库，scopes 存数据库；app、身份来源命名空间与 API Key 的受控发放由实现任务 5.10 提供，不写入迁移、启动自动 seed 或 docs 示例真实值。
  - 多平台/多身份来源通过数据库 `apps`、`api_keys`、`app_identity_sources` 与身份来源适配器区分，不使用单一环境变量枚举身份提供方；未来 AI 复用同一 `AUTH_*` 配置与平台访问令牌，不新增 IM 专属鉴权环境变量。
- IM-only 模式下未启用的 `AGENT_BASE_URL`、`TOOL_SERVICE_BASE_URL`、`RAG_SERVICE_BASE_URL` 等 AI 上游不是必填项，不参与 `/ready`；模型 API key 不注入 gateway，数据库凭据不注入 Python；能力开关存数据库能力策略（B3），不得用环境变量覆盖。
- `APP_ENV=prod` 安全闸门：禁止 mock、debug 与弱密钥；身份方面拒绝 `AUTH_MOCK_IDENTITY_ENABLED=true`、缺失/弱/默认 `AUTH_TOKEN_SIGNING_KEY`、缺失/非法/冲突的 `AUTH_TOKEN_SIGNING_KEY_ID`、畸形或弱 `AUTH_TOKEN_PREVIOUS_VERIFY_KEYS` 与越界 `AUTH_TOKEN_TTL_SECONDS`。缺失或非法必填配置启动失败并输出不含密钥的错误摘要；镜像固定 tag/digest、非 root；日志与错误响应不泄露 DSN、密码、token、完整消息正文或堆栈；迁移前备份、禁止 seed/reset；仅受控入口暴露 gateway，数据库不直接对外。

### D5 测试计划（环境、运行时与平台身份/鉴权测试已细化）

- **四类测试场景**：
  - 正面：
    - 运行时基线：合法 dev/prod 配置加载通过；`/health` 200；数据库与迁移就绪时 `/ready` 200；SIGTERM 预算内优雅退出；配置注入不依赖进程环境。
    - 换票与身份：启用 app 的 active API Key + 已登记身份来源 + 合法外部身份、`principal_type`、`scopes=["im"]` 换票成功，签发带 `kid` 的平台访问令牌，并各创建一条 account/external_identity/principal/participant；重复同一外部身份返回相同 account/principal/participant ID 且不新增行；同一 account 在同一 app 的第二个命名 API Key 换票复用同一 principal/participant；同一 account 在第二个 app 换票得到同一 account、不同 principal 与独立 participant（跨 app 隔离）。
    - 鉴权与协议：合法平台访问令牌访问所需 scope 的受保护接口成功；请求体/自定义头伪造身份字段被忽略；内部传播头只由 Gateway 鉴权后写入并覆盖；token 声明只含约定字段（`iss/aud/sub/app_id/scopes/jti/iat/exp` 与 header `kid`），不含 participant、外部 subject 或展示资料。
    - 扩展缝隙：通过注入替代 `IdentityAssertionVerifier` 提供已验证断言，复用同一账号解析、principal 投影与令牌签发链路，不修改鉴权中间件；在 unit 层以受控 scope 替身验证 token 不含 `im` scope 时不创建/不解析 IM participant，供未来 AI scope 复用。
  - 反面：
    - 运行时基线：缺失/非法配置一次聚合报错并非零退出；数据库不可用、迁移未完成/版本不匹配或 dirty 时 `/ready` 503 且无副作用；prod 遇 mock/debug/弱密钥/缺必填项启动失败；日志/响应不含标记密钥、DSN 或堆栈。
    - 身份凭据：缺失/非法/已撤销/过期 API Key → 401 且不写入；缺失/畸形/过期/篡改/错误算法/未知 `kid` 的平台访问令牌 → 401；禁用 app/principal/participant → 401 且不写入；未在 `app_identity_sources` 登记的 provider/issuer 断言 → 403 且不写入；请求 scopes 不是 API Key 允许 scopes 的子集 → 403 且不写入；合法 token 缺少接口所需 scope、跨 app 或冒用其他 principal/participant → 403 且不泄露存在性；非法 `principal_type`、未知/空 `scopes`、畸形 subject 或畸形字段 → 400；`X-API-Key` 不能直接访问业务接口，平台访问令牌不能用于换票接口；数据库不可用/事务失败 → 503 或回滚，无部分数据。
    - prod 闸门：`AUTH_MOCK_IDENTITY_ENABLED=true`、缺失/弱/默认 `AUTH_TOKEN_SIGNING_KEY`、缺失/非法/冲突 `AUTH_TOKEN_SIGNING_KEY_ID`、畸形或弱 `AUTH_TOKEN_PREVIOUS_VERIFY_KEYS`、TTL 越界启动失败且错误摘要不含密钥。
  - 对抗：
    - 并发：多个 goroutine 且使用相互独立的 service/repository 实例（不共享内存状态）以同一外部身份并发换票，真实 PostgreSQL 17 下最终各表仅一行、返回一致 ID，`go test -race -count=1` 通过；同一 app 两把命名 API Key 并发换票共享同一 principal/participant；API Key 轮换时新旧有效 key 均可换票，撤销一把不影响另一把。
    - 事务中断：在 account 写入后、participant 写入前注入故障，整事务回滚，无半套身份数据；下一个请求可正常换票。
    - 伪造与边界：使用错误密钥/none/非对称算法/缺少或未知 `kid` 伪造 token 被拒；恰好在 `exp` 边界过期被拒；token 中篡改 `app_id`/`sub`/`scopes` 字段因签名失败被拒；请求 query 携带 token 不被接受；外部传入 `X-App-Id`/`X-Principal-Id`/`X-Principal-Type`/`X-Scopes` 不会覆盖服务端身份上下文；超长/未知字段请求被严格 JSON 校验拒绝；标记 API Key/token/签名/外部 subject/展示资料不出现在日志、错误体与审计字段。
  - 补充：测试强制纯 Go 运行，不启动 Python，不调用外部 IdP 或 JoyMini 网络；handler/service 单测按需注入 clock/身份来源/scope 替身；仓储/迁移/并发集成测试使用同源 PostgreSQL 17 容器或 `TEST_DATABASE_URL` 和正式迁移，数据库不可用时显式失败；禁止包级共享可变 fixture，测试自备数据与清理。
- **测试替身**：HTTP handler 用可编程 readiness 探针；时钟由可注入 `Clock` 控制 token 过期边界与 TTL；B1 集成测试使用真实 App API Key 校验与真实 HMAC 令牌实现（仅使用测试专用密钥与 `kid`），不 mock 签名算法；`IdentityAssertionVerifier` 替身（或 `AUTH_MOCK_IDENTITY_ENABLED` 显式开启的 mock 适配器）仅用于证明未来登录提供方与 AI scope 可复用同一签发链路；数据库集成测试使用真实 PostgreSQL 17（`dev/test` 合成账号），不以内存库替代约束/迁移测试；mock 身份仅测试注入或 dev/test 显式配置，`staging/prod` 闸门拒绝。
- **不测项与原因**：Cairn 登录/OTP/OAuth/密码、账号凭据表、跨 provider 账号合并属未来统一登录迭代，B1 未实现故不在测试范围；平台级 RBAC/管理后台/API Key 配额与限流、B2–B7 的会话/消息/群组/能力策略行为待对应规格覆盖；前端、对象存储、RTC/语音（B7）不在 B1 范围；Python/AI 集成测试不属于 IM 首版纯 Go 测试，JoyMini 到 Cairn 的适配联调作为后续业务接入契约测试另立范围。

## Risks

| 风险 | 影响 | 触发/场景 | 缓解与验证 |
|---|---|---|---|
| 平台访问令牌被窃取或重放 | 在有效期内冒用 principal/IM participant | 客户端/日志/URL 泄漏凭据 | 短 TTL（默认 15 分钟）、无 refresh token、禁止 query/日志、生产强制加密入口；每次请求校验签名后回查 app/principal/participant 启用状态；测试覆盖过期/篡改/日志脱敏 |
| 签名密钥轮换窗口 | 旧密钥签发 token 立即失效或新密钥未同步 | 多实例滚动发布/密钥轮换 | 多实例共享同一 `AUTH_*` 注入；通过 `kid` 与 `AUTH_TOKEN_PREVIOUS_VERIFY_KEYS` 仅验旧 token，短 TTL 自然过期后移除旧 key；prod 闸门拒绝冲突/弱 key；测试覆盖新旧 `kid` 验签与未知 `kid` 拒绝 |
| API Key 泄漏 | 攻击者可为该 app 已允许的身份命名空间换票 | API Key 出现在日志/仓库/客户端 | 只存前缀+SHA-256 哈希、恒定时间比较、明文仅发放时显示一次、同 app 多命名 key 轮换/撤销、API Key `scopes` 最小化与结构化审计；B1 不做限流，后续在能力策略/网关层补；测试覆盖撤销/哈希存储/脱敏 |
| 并发换票产生重复账号或半套身份 | 同一用户多个 principal/参与者，越权或数据错乱 | 多实例同时首次换票 | 事务封装身份表 upsert 与 participant 投影 + 数据库唯一约束 + 冲突重读；无进程内锁；真实 PG17 并发和故障注入测试验证 |
| 外部身份声明错误、跨 app 或跨 namespace 冒用 | 用户被映射到错误账号或访问他 app 数据 | 业务后端传错 subject/type，或 API Key 断言未登记命名空间 | app 隔离边界 + `app_identity_sources` 白名单 + 服务端按 app 创建 principal；越界断言 403；JoyMini 适配层按约定映射并用契约测试校验；Cairn 不自动读取 JoyMini 用户表 |
| 多后端被拆成多个 app 导致用户与客服/管理员无法共享会话 | 同平台不同后端 principal/participant 分裂 | 把 JoyMini 客户端与管理端后端建成两个 app | 明确 app 是平台/租户边界；同一平台多后端用同一 app 下的多把命名 API Key；测试覆盖同 app 两 key 共享 principal/participant、不同 app 隔离 |
| 未来统一登录或 AI 接入需改 IM 表与鉴权中间件 | 迁移返工、参与者数据重做、Python 被迫持有 DB/签名密钥 | 后续接入手机号/OAuth/密码登录或 AI scope | B1 已拆分平台身份与 IM participant 所有权，预留 `accounts`/`external_identities`/`app_identity_sources`/`IdentityAssertionVerifier` 与 `scopes`；未来只新增适配器/入口与 scope，复用同一 token 签发与鉴权；Python 仅经 Go gateway 使用 `ai` scope；测试用替代 verifier/scope 验证复用 |
| 数据库不可用或事务中断 | 换票/鉴权失败或产生半套数据 | DB 故障、超时、请求中断 | 就绪闸门/身份路径返回 503；换票单事务失败整回滚；无外部 IdP 调用，token 校验只依赖本地 DB 与签名密钥；集成测试覆盖故障注入 |
| 日志/错误/审计泄露密钥或 PII | 凭据泄漏、合规风险 | 请求日志、错误响应、审计字段 | 统一脱敏点与固定错误映射；禁止记录 header/body/外部 subject/展示资料；测试插入标记密钥、token、subject 与展示资料断言不存在 |
| 配置漂移或生产弱密钥 | 未授权换票或启动失败 | 漏登记新键、使用示例密钥、误开 mock | `AUTH_*` 设计已列明，实现任务 5.1 必须同步 `docs/environment.md` 与 `.env.example`；prod 闸门 fail-fast 且不回显密钥；测试覆盖所有 prod 闸门条件 |
| JoyMini 映射偏差（Bot/管理员/哨兵） | principal/participant 类型错误或魔法值污染身份表 | 直接复用 JoyMini `User`/`handlerId='awaiting_human'` | 按总设计第 3 章映射：`User.id`→`(joymini, user, id)` HUMAN、`AdminUser.id`→`(joymini, admin, id)` OPERATOR、Bot→`bot` issuer BOT；不同 ID 空间用不同 issuer，不混用；Cairn 不存 `handlerId` 哨兵；接入联调时做映射契约测试 |
| 换票接口被暴力尝试/刷量 | DB/资源压力 | 公网暴露的换票接口被批量请求 | B1 依赖仅有有效 API Key 可进入校验与受控入口；限流/配额明确延期，上线前在网关/运营层评估；记录失败审计便于监控 |

## Open Questions

- 身份接入已结论：B1 采用业务后端用命名 App API Key 换取短期平台访问令牌；app 是平台/租户边界，同平台多后端共享 app；平台账号层与 `IdentityAssertionVerifier` 端口已预留；Cairn 不实现登录/OTP/OAuth。
- 平台级 app admin/operator 角色、完整 RBAC 与管理后台延后到后续能力策略/管理迭代，不在 B1 阻塞范围；会话角色 OWNER/ADMIN/MEMBER 由 B2/B5 定义。
- 跨身份提供方自动账号合并、账号凭据/登录会话表与凭据找回属未来 Cairn 统一登录迭代，届时基于现有 `accounts`/`external_identities` 增量扩展。
- app 之上的组织/多平台分组层、持久化审计表、换票限流与配额明确延期；B1 无待决阻塞问题，若评审认为需提前进入 B1 应在实现前更新本章与 tasks.md。
