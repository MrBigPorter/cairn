# Design: clarify-go-module-layering

> 本文件记录本次规范收敛的决策；规则正文落在 [docs/architecture.md](../../../../docs/architecture.md) §7、[go-engineering.md](../../../../docs/standards/go-engineering.md) §3、[naming-conventions.md](../../../../docs/standards/naming-conventions.md) §2–§3、[testing-standards.md](../../../../docs/standards/testing-standards.md) §1/§3/§8，本文件不复制完整规则。

## Context

- 目标结构已在 `add-platform-architecture` 冻结，但当前代码仍位于过渡期白名单 `internal/gateway/*`，尚未迁移。
- 现有实现中 identity 的 DTO、映射、凭据解析、错误翻译、审计日志与鉴权上下文分散在 `handler/identity`、`transport`、`middleware` 与 `service/identity`；`health_handler` 作为进程探针留在 `gateway/handler`。
- 约束：本轮只改文档与 OpenSpec；代码注释/测试/commit 英文，文档简体中文；不迁移目录；不触碰 B2 `[人写]` 核心与 hardening 评审状态。

## Approaches

| 方案 | 描述 | 取舍 |
|---|---|---|
| A（选定） | 在既有权威文档中补清 handler/DTO/protocol 边界、请求上下文与现有→目标映射，并新建纯文档 change 记录；代码迁移后续独立进行 | 不扩大范围、不打断 B2；规范先统一，后续 DTO 小收口与 identity 迁移有明确依据 |
| B | 直接按新规范重构 handler、迁移 identity 模块并删除 `transport`/旧 middleware | 一次到位但改动面大，会与 B2 核心实现和 hardening 待办冲突 |
| C | 新建独立架构规范文档 | 会出现与 `architecture.md`、`go-engineering.md`、`naming-conventions.md` 重叠的第二个权威来源 |

选定方案 A：规则只写入现有权威文档，迁移映射补齐到 `architecture.md` §7.2。

## Decisions

### 1. 模块竖切与 handler 协议边界

- 目标模块为 `internal/modules/<capability>`，模块内 `handler → service → domain ← repository`；可选适配目录 `token/ executor/ storage/ client/ adapter/`、`repository/model/`。
- `handler` 是协议层：解析/绑定 HTTP 请求，映射 DTO 为一次 service 调用的输入，调用一个 service，写出成功响应或契约错误；禁止业务分支、SQL、事务、模型 SDK、跨 service 编排与审计逻辑。
- DTO 与显式 mapper 放 `handler/<resource>_dto.go`：请求/响应 DTO 与映射函数同文件；可选字段用指针区分缺省与零值，空切片输出 `[]`，响应 DTO 不包含密码哈希、内部 token 版本、凭据或非契约内部字段。
- HTTP DTO、domain model、DB row/GORM record 三者分离：handler/DTO 不引用 `repository/model` 或 GORM record；repository mapper 只做 DB row ↔ domain，handler mapper 只做 HTTP DTO ↔ service/domain 边界类型。
- 校验分工：JSON 解码、未知字段拒绝、基础必填/绑定校验走 `platform/httpx.BindJSON`；长度、格式与业务规则在 service/domain；DTO 不承载领域规则。
- 成功响应只用 `platform/response`（`OK`/`Created`/`WriteJSON`/`WriteNoContent`），错误只用 `platform/apperror.WriteHTTP`；禁止 handler 本地 `response.go`、直接 `c.JSON` 或手写错误信封。

### 2. 协议适配归模块 handler，不设通用 `transport/`

- 模块错误映射固定放模块 `handler/errors.go`（domain 错误 → `platform/apperror`）；通用错误写出与安全日志走 `platform/apperror` / `platform/httpx` 公共出口。
- 鉴权协议适配与凭据解析放模块 `handler/`（如 `authentication.go`、`credentials.go`）；验签、`kid`、回查、scope 与授权判断仍在 identity service/domain。
- 审计事件由 service 通过本模块 domain 定义的审计端口记录，由 `modules/audit/adapter` 实现；不把审计逻辑放进 handler 或通用 transport。
- 目标结构不设通用 `transport/` 目录，现有 `internal/gateway/transport` 仅为过渡路径，迁移时拆分归位后删除，不得作为新代码模板。
- 进程级 `/health`、`/ready` 探针属于进程壳，放 `apps/<process>/router`（如 `health_handler.go`），不放进业务模块 handler。

### 3. 请求上下文与请求 ID 边界

- 跨模块请求身份/作用域唯一通道是 `platform/requestcontext`；identity 模块写入中性字段 `app_id/principal_id/type/scopes`，其他模块只读，不 import identity handler/middleware，不在 platform 定义业务 principal 实体。
- `platform/requestid` 是只保存请求关联 ID 的中性叶子包，不承载 principal/作用域；两者互不替代。
- 当前 `internal/gateway/middleware/authentication.go` 自建请求身份 context 并带业务授权方法，属迁移前过渡实现；迁移时协议适配移入 `modules/identity/handler/`，身份写入改走 `platform/requestcontext`。

### 4. Composition root、路由注册与 Nest 概念映射

- `apps/<process>/app` 是唯一 composition root，显式构造函数注入依赖并负责生命周期；`apps/<process>/router` 只依赖模块暴露的路由注册接口与已构造中间件，不 import repository、不碰 DB/业务 service。
- 不引入 DI 容器、装饰器或反射式模块扫描；模块注册路由的方法只接收 `gin.IRoutes` 等路由接口，由 router 显式调用。
- Nest 概念只用于解释职责，不照搬实现：

| Nest 概念 | Cairn 对应 | 说明 |
|---|---|---|
| Module | `internal/modules/<capability>` | 按业务能力竖切，内部按层组织 |
| Controller | `handler/<resource>_handler.go` | 只做协议绑定、调用一个 service、写响应 |
| Provider | `apps/<process>/app` 显式装配 | 构造函数注入，无 DI 容器/反射扫描 |
| Guard | `modules/identity/handler` 鉴权协议适配 + service/domain 授权 | 中间件只做协议适配并写 `platform/requestcontext` |
| Interceptor | `platform/middleware` 通用中间件 | 固定顺序只在 `apps/<process>/router` 注册一次 |
| Exception Filter | 模块 `handler/errors.go` + `platform/apperror` | domain 错误翻译为契约错误，统一信封写出 |
| Pipes | `platform/httpx.BindJSON` + service/domain 校验 | 解码/未知字段/基础绑定在协议层，业务规则在领域层 |

- 继续使用契约规定的 `{code,message,request_id,retryable,details?}` 错误封套，不采用 Nest 默认的 HTTP 状态字符串封套。

### 5. 现有 `internal/gateway/*` → 目标归属

权威映射表落在 [architecture.md](../../../../docs/architecture.md) §7.2，核心归属：

| 现有位置 | 目标位置 | 说明 |
|---|---|---|
| `gateway/domain/identity` | `modules/identity/domain` | 实体/端口/领域错误 |
| `gateway/service/identity` | `modules/identity/service` | 换票/鉴权/provisioning 用例 |
| `gateway/repository/identity`（含 `model/`） | `modules/identity/repository`（含 `model/`） | GORM 模型、SQL 与行映射 |
| `gateway/handler/identity` | `modules/identity/handler` | 拆分 `token_handler.go`、`token_dto.go`（DTO+mapper） |
| `gateway/token` | `modules/identity/token` | JWT 签发/验签、`kid` 轮换 |
| `gateway/middleware/authentication.go` | `modules/identity/handler/authentication.go` + `platform/requestcontext` | 协议适配与中性上下文写入 |
| `gateway/transport/errors.go` | `modules/identity/handler/errors.go` + `platform/apperror`/`platform/httpx` | 模块错误翻译与通用安全写出 |
| `gateway/transport/credentials.go` | `modules/identity/handler/credentials.go` | 凭据来源协议校验 |
| `gateway/transport/audit.go` | `modules/identity/{domain,service}` + `modules/audit/adapter` | 审计经 domain 端口记录 |
| `gateway/handler/health_handler.go` | `apps/gateway/router/health_handler.go` | 进程级探针 |
| `gateway/{domain,repository}/im` | `modules/im/{domain,repository}` | 当前已有；B2 后续 service/handler 同属 `modules/im/*` |

### 6. 边界与状态

- 现有过渡白名单与 `go/test/architecture` 门禁不变，白名单只减不增，迁移后清零；本轮不修改门禁代码。
- 文档明确区分“当前已存在”与“冻结迁移目标”，不把尚未执行的迁移写成已完成。

## 风险与缓解

| 风险 | 缓解 |
|---|---|
| 文档规则与当前代码不一致，读者误以为已迁移 | §7.1/§7.2/§7.4 明确标注过渡路径与当前实现，映射表标明“后续迁移” |
| 规则分散在多个文档产生冲突 | 只修订现有权威文档：目录树在 architecture §7.2，实现规则在 go-engineering，命名在 naming-conventions，测试在 testing-standards |
| 后续 change 继续往 `transport/` 加代码 | 目标结构禁止 `transport/`，go-engineering/naming-conventions 明确过渡路径不得作为模板 |
