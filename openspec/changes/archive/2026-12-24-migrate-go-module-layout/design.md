# Design: migrate-go-module-layout

> 规则依据：[docs/architecture.md](../../../../docs/architecture.md) §7、[go-engineering.md](../../../../docs/standards/go-engineering.md)、[naming-conventions.md](../../../../docs/standards/naming-conventions.md) §3、[testing-standards.md](../../../../docs/standards/testing-standards.md)。本文件只记录本次迁移的决策、归属与风险，不复制规范全文。

## Context

- 迁移基线：当前工作区全量 `go test -race -count=1 ./...` 为绿；工作区另有 GORM/hardening 未提交改动，迁移基于现状内容，不 revert 无关改动。
- 目标：一次原子迁移，删除 `go/internal/gateway/**`，架构门禁无 legacy 白名单和 B1 例外。
- 分工：机械搬迁、DTO/错误/凭据拆分、审计 adapter、测试与文档为 `[AI写]`；鉴权判定提取为 `[AI写] + 人审关键 hunk（待人审）`，AI 不改判定条件。

## Decisions

### 1. 目录与 import 归属

| 现有位置 | 目标位置 | 规则 |
|---|---|---|
| `gateway/domain/identity` | `modules/identity/domain` | 按概念拆 `types.go`/`entities.go`/`identity_test.go`，测试与源文件同名 |
| `gateway/service/identity` | `modules/identity/service` | 换票、provisioning、assertion verifier + 新 authentication service/authorizer |
| `gateway/repository/identity`（含 `model/`） | `modules/identity/repository`（含 `model/`） | model 仍只由本模块 repository 导入 |
| `gateway/token` | `modules/identity/token` | JWT 签发/验签、`kid` 轮换 |
| `gateway/handler/identity/token_handler.go` | `modules/identity/handler/{token_handler.go,token_dto.go,errors.go,credentials.go}` | 薄 handler + DTO/mapper + 模块错误映射 + 凭据协议 |
| `gateway/middleware/authentication.go` | `modules/identity/service/authentication_service.go` + `modules/identity/handler/authentication.go` + `platform/requestcontext` | 判定在 service/domain；中间件只做协议适配与上下文写入 |
| `gateway/transport/audit.go` | `modules/identity/domain/audit.go` + `modules/audit/adapter` | 业务模块定义端口，audit adapter 用 `platform/logging` 实现 |
| `gateway/handler/health_handler.go`（含测试） | `apps/gateway/router/health_handler.go`（含测试） | 进程探针归进程壳 |
| `gateway/{domain,repository}/im`（含 `model/`） | `modules/im/{domain,repository}` | participant 仓储改 IM 自有类型 |
| `gateway/repository/im/participant_repository.go` 的 identity 绑定点 | `modules/im/adapter/participant_adapter.go` | 提供方 adapter 实现 identity domain 端口，唯一允许跨模块 import |

### 2. 请求身份与跨模块边界

- `platform/requestcontext` 仅存中性 `Identity{AppID, PrincipalID, PrincipalType string, Scopes, ParticipantID}`；`WithIdentity`/`IdentityFromContext` 克隆 Scopes，空值语义与旧 `RequestIdentity` 一致；不含业务授权方法。
- `platform/requestid` 仍只存请求关联 ID；identity handler 写内部 header（`X-App-Id`、`X-Principal-Id`、`X-Principal-Type`、`X-Scopes`，值不变）并写 `requestcontext`。
- 资源授权 `AuthorizeApp/AuthorizePrincipal/AuthorizeParticipant` 从 context 类型迁入 identity service/domain 的鉴权方法；未来其他模块用中性 requestcontext 字段做自身资源授权，不 import identity。
- `im/repository`、`im/domain` 不 import identity；仅 `modules/im/adapter` 与 `modules/audit/adapter` 可 import 消费方 `modules/identity/domain` 端口接口。

### 3. 鉴权拆分（关键 hunk，人审）

- `AuthenticationService` 构造校验依赖、required scopes 合法性/重复、`RequireParticipant` 必须包含 `im`；逐行保留旧校验顺序。
- 认证顺序与拒绝条件原样保留：验签 → claims 完整（AppID/Subject/非空 scopes/合法 scope）→ app 存在/ACTIVE/ID 匹配 → principal 存在/ACTIVE/AppID 与 ID 匹配/类型合法 → required scopes → 可选 participant 存在/ACTIVE/ID 非空/AppID 与 PrincipalID 匹配。
- 错误保持 sentinel：凭据/identity 不可用用 `ErrInvalidCredential`，缺 scope 用 `ErrForbidden`；依赖配置错误返回构造错误。
- 兼容保留：凭据提取失败时仍产生 `identity_auth_failed` 审计；handler 调用 identity service 的拒绝记录方法，事件字段构造在 service/domain，handler 不直接访问审计端口。
- 人审清单：`authentication_service.go` 的全部拒绝条件/顺序、`validClaims`、required scope 校验、构造校验、`Authorize*` 比较条件；人工确认后勾选 tasks 对应项。

### 4. 错误出口与 DTO

- `platform/httpx` 新增公共 `WriteMappedError(c, rawErr, appErr)`（名称以实现为准），保留 `request_failed` 的 `error_type` 基于原始错误的安全分类与不记录原始 cause；`modules/identity/handler/errors.go` 提供 `ErrorFor`/`WriteError`。
- `token_dto.go`：profile 请求字段继续使用指针；响应 DTO 只含 `access_token/token_type/expires_in/scopes`；切片复制且空切片输出 `[]`，不暴露审计/凭据/内部错误。
- `credentials.go`：迁移 query credential/JWT-like 判定、X-API-Key 提取与 Authorization bearer 提取，错误条件与文案保持。

### 5. 审计协议

- `identity/domain/audit.go` 定义事件常量、字段结构与记录端口；字段仅安全 ID/type/provider/issuer/scopes/error code/duration。
- `modules/audit/adapter` 使用 `platform/logging` 输出，保持 `identity_token_exchange`/`identity_auth_failed`、`result=success|failure`、字段名、省略规则、level 与 `duration_ms` 不变。
- `ExchangeService.Exchange` 成功/失败均记录 `identity_token_exchange`；`AuthenticationService` 失败记录 `identity_auth_failed`。协议解析早退由同一 service 的拒绝记录方法保持既有审计行为。
- 审计 logger 仍来自请求 context 的 `logging`，不得记录凭据、token、subject、profile、原始 cause 或 DB/内部细节。

### 6. 架构门禁

- `go/test/architecture`：删除 `allowedGatewayDirectories`、`allowedGatewayContainers`、`legacyDomainFileExceptions`、`legacyTestFileExceptions`、legacy module 识别/并存规则、legacy model import 分支；`gateway/**` 一律非法。
- 新增跨模块 import 检查：仅 `modules/<provider>/adapter` 可 import 另一方 `modules/<consumer>/domain`；其余跨模块 import（含 model、repository、service、handler、token）报错。
- 更新 router 禁止 import 检查：`internal/modules/<name>/repository`、`internal/platform/database`、`gorm.io/gorm`。
- 新增/更新 fixture：旧 gateway 路径被拒、例外移除、adapter→consumer domain 允许、非 adapter 跨模块 import 被拒、model 仍仅本模块 repository 可导入、孤儿 domain 测试被拒。

## Risks and Mitigations

| 风险 | 缓解 |
|---|---|
| 鉴权条件/顺序搬迁回归 | 逐行搬迁；保留现有鉴权单测与集成 smoke；补关键拒绝条件表驱动对照；关键 hunk 标注待人审 |
| 审计事件/字段/脱敏行为变化 | service 定义端口、adapter 复刻 emit 字段与省略规则；迁移现有审计断言并跑集成 smoke 断言无秘密泄漏 |
| 协议层早期拒绝不再审计 | service 提供拒绝记录入口；补早期凭据/JSON 失败审计测试 |
| participant 跨模块映射或错误语义变化 | adapter 契约测试覆盖 ensure 冲突重读、find 未命中、非法 UUID、持久化错误映射与错误翻译 |
| 模型/跨模块 import 泄漏 | repository 改用 IM 自有类型；门禁新增跨模块规则与 fixture |
| 旧路径/空目录残留 | 全量 `rg` 检查 import；删除整树；门禁拒绝 `gateway` 顶层目录 |
| 与工作区既有未提交改动冲突 | 基于当前工作区搬迁，不 revert 无关改动；每步跑定向测试，最终全量测试与 diff 核对 |

## Non-Goals

- 不改 API/DB/配置/中间件顺序；不拆分 `platform/config`；不处理 hardening 延后修复；不触碰 B2 `[人写]` 核心。
