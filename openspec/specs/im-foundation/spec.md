# im-foundation Specification

## Purpose
本能力定义 IM 首版共用的平台身份、访问与运行时地基，确保 IM 与后续 AI 复用同一套账号、主体、凭据与鉴权边界，并在统一错误/日志契约、迁移纪律与生产安全闸门内扩展。B1 保留平台账号层与身份来源扩展端口，只实现业务后端命名 API Key 换票与短期平台访问令牌的最小核心闭环。

## Requirements

### Requirement: 接入平台、身份来源与主体模型

系统 SHALL 显式区分接入平台（app）、API Key、身份来源 `(provider, issuer, subject)`、平台账号（account）、principal 与 IM participant：app 是平台/租户隔离边界，同一平台的多个后端共享 app 并使用多把命名 API Key；account 跨 app 共用，principal 属于单个 app，participant 仅为 IM scope 的投影且在 B1 与 principal 一对一。同一外部身份 MUST 唯一映射一个 account，app MUST 只在 `app_identity_sources` 登记的命名空间内断言身份。各层 MUST 使用显式类型与状态枚举，MUST NOT 使用魔法字符串（如 `awaiting_human`）或复用真实用户记录表达系统/Bot/人工身份。

#### Scenario: 同一 app 多命名 API Key 共享 principal 与 participant

- **WHEN** 同一 app 下两把命名 API Key 先后或并发为同一外部身份、同一 `principal_type` 与 `scopes=["im"]` 换取平台访问令牌
- **THEN** 两次换票复用同一 account、external identity、principal 与 participant，不创建重复 principal 或 participant，且两次审计可区分 `api_key_id`

#### Scenario: 同一平台账号跨 app 映射独立 principal

- **WHEN** 同一外部身份先后通过两个已启用 app 换取平台访问令牌
- **THEN** Cairn 复用同一平台账号与外部身份映射，但为两个 app 分别创建互不越权的 principal 与 participant

#### Scenario: 未登记身份来源命名空间被拒

- **WHEN** 业务后端使用有效 API Key，但断言的 `provider`/`issuer` 未登记在该 app 的 `app_identity_sources`
- **THEN** 服务端返回 403 `FORBIDDEN`，不创建或修改 account、external identity、principal 或 participant

#### Scenario: 显式类型映射且不使用魔法值

- **WHEN** 业务后端为 HUMAN、OPERATOR、BOT 等已登记身份断言对应的 `principal_type` 并携带 `scopes=["im"]`
- **THEN** 服务端创建显式类型的 principal 与一致的 participant_type，不写入 `awaiting_human` 等魔法值，也不复用其他真实用户记录表达 Bot 或人工身份

### Requirement: 平台访问令牌换发

系统 SHALL 提供 `POST /v1/auth/token`，仅接受 `X-API-Key` 与外部身份声明。换票成功 MUST 在单一事务内幂等 upsert account、external identity、app principal，并仅当 `scopes` 包含 `im` 时通过 IM 端口投影 participant，返回短时效 HS256 平台访问令牌（含标准身份、能力域、时效 claims 与 `kid`，不含 participant、外部 subject 或展示资料），不签发 refresh token。API Key MUST 仅存唯一前缀与 SHA-256 哈希并恒定时间比较，支持同 app 多命名 key 轮换/撤销；换票响应 MUST 设置 `Cache-Control: no-store`。B1 MUST NOT 提供 Cairn 登录、OTP 或 OAuth 接口。

#### Scenario: 换票成功且幂等

- **WHEN** 业务后端携带启用 app 的有效命名 API Key、已登记身份来源与合法外部身份、`principal_type`、`scopes=["im"]` 调用 `POST /v1/auth/token`
- **THEN** 服务端返回 200、带 `kid` 的短期 HS256 平台访问令牌、过期时间与 scopes，并在事务内创建或复用唯一 account、external identity、principal 与 participant；同一外部身份再次换票返回相同身份 ID 且各表不新增重复行；token claims 不含 participant、外部 subject 或展示资料

#### Scenario: 不含 im scope 不投影 participant

- **WHEN** 在受控扩展能力域下换票请求的 `scopes` 不包含 `im`，其余身份断言与 API Key 校验合法
- **THEN** 服务端仍签发平台访问令牌并解析 account/principal，但不创建或解析 IM participant

#### Scenario: 非法或已撤销 API Key 被拒

- **WHEN** 换票请求缺失 `X-API-Key`、key 不存在、哈希不匹配、所属 app 被禁用或 key 已撤销
- **THEN** 服务端返回 401 `UNAUTHORIZED`，不创建或修改任何身份行，响应与日志不包含该 API Key

#### Scenario: 请求 scopes 或字段非法被拒

- **WHEN** 换票请求缺少外部身份标识、`principal_type` 不在显式枚举内、`scopes` 为空或包含未知能力域、`subject` 格式非法、包含未知字段或畸形 JSON
- **THEN** 服务端返回 400 `INVALID_REQUEST`，不新增或修改任何身份数据

#### Scenario: 请求 scopes 不是 API Key 允许子集被拒

- **WHEN** 换票请求携带的 `scopes` 包含该 API Key 的 `scopes` 未授权的合法能力域
- **THEN** 服务端返回 403 `FORBIDDEN`，不签发 token，不创建或修改任何身份数据

#### Scenario: 换票事务失败无部分身份数据

- **WHEN** 换票过程中数据库连接失败、超时或在写入 account/principal/participant 投影中途发生错误
- **THEN** 整个身份事务回滚，服务端返回 503 `SERVICE_UNAVAILABLE` 且不留下半个账号、孤立 principal 或缺失 participant

#### Scenario: API Key 仅以哈希存储且可轮换撤销

- **WHEN** 同一 app 被发放多把命名 API Key，其中一把被轮换或撤销
- **THEN** 数据库中只保存各 key 的 `key_prefix` 与 SHA-256 `key_hash` 而无明文，未撤销的 key 仍可换票，被撤销的 key 返回 401，明文仅在受控发放时返回一次且不进入迁移、启动 seed 或文档示例

### Requirement: 受保护接口鉴权与凭据安全

受保护业务接口 MUST 只接受 `Authorization: Bearer <平台访问令牌>` 并按接口所需 `scope` 授权；换票接口 MUST 只接受 `X-API-Key`；两者 MUST NOT 混用，凭据 MUST NOT 从 URL/query 读取。鉴权 MUST 验证签名、算法、`kid`、时间窗与 claim 后回查 app、principal 及 IM 路由的 participant 启用状态；令牌 MUST 只作认证凭据，数据库状态与 scope 才作授权依据。Gateway MUST 以服务端解析结果覆盖或拒绝外部传入的 `X-App-Id`/`X-Principal-Id`/`X-Principal-Type`/`X-Scopes` 内部头。B1 MUST NOT 提供平台 RBAC 管理接口。

#### Scenario: 合法令牌访问成功且忽略伪造身份字段

- **WHEN** 调用方携带合法平台访问令牌访问其 scope 允许的受保护接口，且在请求体或自定义请求头中伪造 `app_id`、`principal_id` 或 `participant_id`
- **THEN** 服务端回查并解析启用状态的 app、principal 与所需 participant，覆盖写入内部传播头，忽略伪造字段，仅按服务端解析结果执行

#### Scenario: 缺失或无效令牌被拒

- **WHEN** 受保护请求缺失 `Authorization: Bearer` 凭据、凭据格式非法、token 已过期、签名被篡改、算法不符、缺失或未知 `kid`
- **THEN** 服务端返回 401 `UNAUTHORIZED` 统一错误体，不执行任何写操作，且响应不泄露账号或资源是否存在

#### Scenario: 禁用身份被拒

- **WHEN** 令牌签名与 claim 有效，但其对应的 app、principal 或 IM 路由所需 participant 任一为禁用状态
- **THEN** 服务端返回 401 `UNAUTHORIZED`，不执行任何写操作，不泄露具体禁用对象

#### Scenario: 缺少所需 scope 或跨应用冒用被拒

- **WHEN** 令牌合法但 `scopes` 不包含接口所需能力域，或请求跨 app 访问、冒用其他 principal/participant 身份
- **THEN** 服务端返回 403 `FORBIDDEN` 统一错误体，不执行任何写操作，且不泄露资源是否存在

#### Scenario: 凭据类型不得混用

- **WHEN** 调用方在业务接口提交 `X-API-Key`，或在换票接口提交 `Authorization: Bearer <平台访问令牌>`，或在 query 参数中携带任一凭据
- **THEN** 服务端拒绝该请求且不执行身份解析或写操作，不读取 query 凭据

#### Scenario: 外部伪造内部传播头无效

- **WHEN** 外部调用方在请求中携带 `X-App-Id`、`X-Principal-Id`、`X-Principal-Type` 或 `X-Scopes`
- **THEN** Gateway 剥离或拒绝外部同名头，不使用其值，并以鉴权后的服务端身份上下文覆盖写入

### Requirement: 身份来源扩展与生产安全闸门

系统 MUST 通过 `IdentityAssertionVerifier` 端口接收已验证身份断言 `{provider, issuer, subject, principal_type, profile}`，账号解析、principal/participant 映射与平台访问令牌签发 MUST 复用同一服务与数据模型。B1 MUST 只实现 App API Key 信任的后端断言适配器与仅 dev/test 的 mock 适配器；未来 Cairn 手机号验证码/OAuth/密码等登录与 `ai` scope MUST 只新增适配器、入口与 scope 并复用现有链路，不修改 IM 鉴权中间件或身份表。生产 MUST fail-fast 拒绝 mock 身份、缺失/弱/默认签名密钥、非法或冲突签名密钥标识、畸形/弱轮换验签密钥与越界 TTL；API Key、平台访问令牌、签名、外部 subject 与展示资料 MUST NOT 写入日志、错误响应或审计字段。

#### Scenario: 替代身份来源适配器复用同一签发链路

- **WHEN** 测试或未来迭代向账号解析与签发服务注入一个返回已验证断言的替代 `IdentityAssertionVerifier`
- **THEN** 该适配器复用与 B1 换票相同的 account、external identity、app principal、按 scope 的 participant 投影与平台访问令牌签发语义，鉴权中间件无需修改即可接受签发的 token

#### Scenario: 签名密钥通过 kid 轮换

- **WHEN** 配置当前签名密钥标识与一个或多个仅验签的 previous keys
- **THEN** 新 token 只由当前 `kid` 签名，轮换窗口内旧 `kid` 签发的未过期 token 仍可通过验签，未知 `kid` 被拒绝，previous keys 永不用于签发

#### Scenario: 生产拒绝不安全身份配置

- **WHEN** `APP_ENV=prod` 且身份配置存在 `AUTH_MOCK_IDENTITY_ENABLED=true`、缺失/默认/弱 `AUTH_TOKEN_SIGNING_KEY`、缺失/非法/冲突 `AUTH_TOKEN_SIGNING_KEY_ID`、畸形或弱 `AUTH_TOKEN_PREVIOUS_VERIFY_KEYS`、或 `AUTH_TOKEN_TTL_SECONDS` 不在 60–3600 范围
- **THEN** 进程启动失败、不监听端口，错误摘要只包含配置键名与非法原因，不回显密钥值

#### Scenario: 凭据与展示资料日志脱敏

- **WHEN** 换票成功/失败、鉴权失败或业务请求出错需要记录日志、审计或返回错误响应
- **THEN** 日志、审计字段与响应不出现 API Key、平台访问令牌、签名、Authorization/X-API-Key 头、外部 subject、昵称、头像、展示资料或请求体原文，只保留服务端 `request_id`、安全的错误码、`app_id`/`api_key_id`/`principal_id`/`participant_id`/`issuer`/`scopes` 等安全字段与脱敏摘要

### Requirement: IM 运行时、迁移与生产安全基线

IM Gateway SHALL 启动时在 composition root 一次加载并聚合校验配置，失败 MUST fail-fast 且脱敏；IM Profile MUST 仅依赖 Go Gateway 与 PostgreSQL 17，未启用 AI 依赖 MUST NOT 成为必填或参与就绪。Gateway SHALL 提供统一错误体、request id、脱敏结构化日志、`/health` 与 `/ready`、优雅退出和 PostgreSQL 17 + golang-migrate 迁移基线；迁移 MUST 用迁移角色独立执行，运行时 MUST NOT 自动迁移或 DDL。生产 MUST fail-fast 拒绝不安全配置、mock 身份、调试与弱密钥；日志与错误 MUST NOT 泄露凭据、DSN、堆栈或 PII；schema 版本与 dirty 状态 MUST 启动/就绪校验，未就绪 MUST 拒绝新请求且无副作用。

#### Scenario: 配置缺失或非法时启动失败

- **WHEN** 启动时存在缺失或非法的必填配置（例如空 `GATEWAY_DATABASE_URL` 或非法 `GATEWAY_SHUTDOWN_TIMEOUT_SECONDS`）
- **THEN** 进程聚合报告全部配置错误、以非零码退出且不监听端口，错误摘要不含密钥值、完整 DSN 或堆栈

#### Scenario: 未启用的 AI 依赖不影响 IM 启动与就绪

- **WHEN** `im` profile 启动时未配置 `AGENT_BASE_URL`、`TOOL_SERVICE_BASE_URL`、`RAG_SERVICE_BASE_URL` 等 AI 上游，且 Python/AI 服务未运行
- **THEN** Gateway 正常完成配置校验与启动；`/health` 返回 200；数据库与迁移就绪时 `/ready` 返回 200

#### Scenario: 依赖可用时就绪

- **WHEN** IM Gateway 启动完成且 PostgreSQL 17 连接可用、schema 版本与二进制期望一致、迁移非 dirty，当前启用依赖均通过校验
- **THEN** `/health` 返回 200，`/ready` 返回 200，响应包含服务名与版本且不含敏感信息

#### Scenario: 数据库不可用或迁移未完成

- **WHEN** PostgreSQL 连接失败/超时、schema 版本低于或高于期望、迁移版本表缺失或迁移处于 dirty 状态
- **THEN** `/ready` 返回 503，新业务请求返回 503 且不执行写副作用；`/health` 仍仅反映进程存活；日志记录脱敏后的失败原因，不含连接串与凭据

#### Scenario: 运行时禁止隐式迁移

- **WHEN** Gateway 以运行时连接启动且数据库 schema 版本落后于二进制期望
- **THEN** Gateway 不执行迁移或任何 DDL，`/ready` 返回 503 且业务请求被拒绝并返回 503

#### Scenario: 优雅退出

- **WHEN** 进程收到 SIGTERM 或 SIGINT 且存在在途请求
- **THEN** 停止接受新连接，在 `GATEWAY_SHUTDOWN_TIMEOUT_SECONDS` 预算内等待在途请求完成并关闭连接池后退出；超过预算则取消在途请求并关闭剩余资源

#### Scenario: 日志与错误脱敏

- **WHEN** 启动校验、就绪失败或业务请求出错需要记录日志或返回错误响应
- **THEN** 日志和响应中不出现数据库密码、完整 DSN、token、身份凭据、堆栈或 PII，只保留配置键名/脱敏标识、服务端 request id 与安全的错误码

#### Scenario: 生产环境不安全配置

- **WHEN** `APP_ENV=prod` 且存在任一不安全项：`AUTH_MOCK_IDENTITY_ENABLED=true`、缺少必需的身份签名密钥、使用已知弱密钥或示例密钥、启用调试输出
- **THEN** 进程启动失败并输出不含密钥的错误摘要，不进入监听状态

### Requirement: IM 纯 Go 契约与测试基线

IM 首版测试 MUST 以 Go 运行并读取 `contracts/*.json` 契约测试，MUST NOT 依赖 Python 进程；并发、幂等与数据库约束测试 MUST 使用真实 PostgreSQL 17 与正式迁移，并在 `go test -race -count=1` 下运行；测试用例 MUST 自备数据、禁止包级共享可变 fixture。对端尚未实现时不做跨语言一致性测试，但契约维度仍 MUST 按 Go 契约测试覆盖。

#### Scenario: 纯 Go 契约测试通过

- **WHEN** IM 测试读取 `contracts/*.json` 并对 IM 错误码、HTTP 状态、retryable 与错误体字段执行 Go 契约测试
- **THEN** 契约测试通过，且运行过程中不启动 Python 服务或依赖 Python 环境

#### Scenario: 迁移与数据库约束在真实 PostgreSQL 17 验证

- **WHEN** 集成测试对空库执行正式 migration 并验证约束、事务回滚与索引行为
- **THEN** 测试在 PostgreSQL 17 上通过，并且每个用例自行准备与清理数据，不依赖执行顺序
