# Tasks

> 状态：实施完成并通过 fresh 独立评审（0 Critical / 0 Important / 1 Minor 延后）与鉴权关键 hunk 人工复核（2026-12-24）；已归档。本 change 为行为保持的结构迁移；除鉴权判定关键 hunk 标 `[AI写]+人审关键 hunk（待人审）` 外，其余任务均为 `[AI写]`。不触碰 B2 `[人写]` 核心（4.1/4.3/5.1/5.3）与 hardening 延后修复。

## 1. 迁移主体与跨模块边界

- [x] 1.1 `[AI写]` 新建 `internal/platform/requestcontext`（中性 `Identity`、克隆 Scopes、读写测试）；中性字段补 `participant_id`
- [x] 1.2 `[AI写]` 搬迁 identity/im domain、service、repository（含 model）、token 到 `modules/{identity,im}` 并更新全部 import；按概念拆分 identity domain 泛名文件与测试
- [x] 1.3 `[AI写]` im participant 仓储改 IM 自有类型，新增 `modules/im/adapter/participant_adapter.go` 实现 identity `ParticipantProvisioner`/`ParticipantResolver`，补 adapter/repository 契约测试
- [x] 1.4 `[AI写]+人审关键 hunk（已人审 2026-12-24）` 鉴权验签/回查/scope/participant 判定下沉 identity service；`Authorize*` 迁入 service/domain；补关键拒绝条件对照测试

## 2. Handler、协议与审计拆分

- [x] 2.1 `[AI写]` 拆分 `modules/identity/handler` 为薄 `token_handler.go` + `token_dto.go`（DTO/mapper）+ `errors.go` + `credentials.go`；`platform/httpx` 增补保留原始错误安全分类的公共错误写出
- [x] 2.2 `[AI写]` 鉴权协议适配迁入 `modules/identity/handler/authentication.go`，写内部 header 与 `platform/requestcontext`；依赖配置校验与失败 abort 行为不变
- [x] 2.3 `[AI写]` identity domain 定义审计端口，新增 `modules/audit/adapter` 保持事件名/字段/脱敏；exchange/auth service 注入并记录审计，协议层早退经 service 记录
- [x] 2.4 `[AI写]` 迁移并补充 token/auth 审计与 DTO 测试；集成 smoke 验证事件与日志无秘密泄漏

## 3. 进程探针、装配与旧目录清理

- [x] 3.1 `[AI写]` `health_handler` 及测试迁入 `apps/gateway/router`；更新 `apps/{gateway,identityctl,migrate}` 装配与测试 import，注入 participant/audit adapter
- [x] 3.2 `[AI写]` 确认无 `internal/gateway` import 后删除整个 `go/internal/gateway/` 与空目录

## 4. 门禁与文档

- [x] 4.1 `[AI写]` 收紧 `go/test/architecture`：移除 legacy 白名单/例外/并存规则，新增跨模块 import 门禁与 fixture，更新 router 禁 import
- [x] 4.2 `[AI写]` 同步 `docs/architecture.md`、`docs/standards/{go-engineering,naming-conventions,testing-standards}.md`、`docs/changes/README.md`、`docs/current-task.md`、`CLAUDE.md` 现行状态

## 5. 集成验收与对抗性反查

### 测试矩阵

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | token 换票 DTO/状态/错误映射、鉴权成功写 header/context、identity/im 仓储与 adapter 契约、health 探针、真实 PostgreSQL 集成测试 |
| 反例 | 覆盖 | 非法/缺失凭据、query 凭据、混合凭据、禁用/不匹配 app/principal/participant、缺 scope、非法 DTO/unknown field、adapter 错误映射、架构门禁非法路径/import fixture |
| 并发 | 覆盖 | 保留现有认证并发/共享 token verifier、健康探针并发、集成并发换票与仓库并发测试；`-race -count=1` |
| 异常故障 | 覆盖 | 仓储不可用、审计/验证器/仓储错误映射不泄漏内部原因、token 换票事务回滚、探针失败返回 SERVICE_UNAVAILABLE |
| 生命周期 | 覆盖 | app 启动/优雅关闭与 health/readiness 测试、goleak 现有断言、CLI 装配测试不回归 |
| 数据量 | 不适用 | 本 change 不改变表结构、查询、分页或数据规模行为；数据量测试由既有 B2 集成测试覆盖并继续运行 |
| 安全 | 覆盖 | token/auth 响应与日志不含 API key/JWT/subject/profile/DB 错误/堆栈；旧路径无 import；`platform/requestcontext` 仅中性字段；跨模块越权 import 被门禁拒绝 |

### 动手前三问

1. **并发 100 个会怎样？** 迁移不改变并发模型；认证 service 保持无状态、依赖注入只读；保留 `-race` 下的并发认证、探针与集成并发换票测试，避免新增包级可变状态。
2. **数据 10 万条会怎样？** 不新增/修改 SQL 或分页；im repository 仅切换类型与 adapter，查询计划与返回结果不变；现有 100k 集成测试继续验证。
3. **进程被 kill 会怎样？** 不改变 app 生命周期、信号、迁移或关闭顺序；health handler 仅换文件位置；装配在启动时显式完成，无持久化副作用新增。

### 跨层时序三问

1. **谁必须先于谁？** 必须先建 `platform/requestcontext` 与搬迁 domain/repository，再拆 handler/service/audit，最后装配并删除旧目录；运行时顺序不变：固定中间件 → 鉴权协议适配 → service 判定/审计 → 写 context/header → handler。
2. **一个成功、一个失败会怎样？** 换票失败在 service 内记录失败审计并由 handler 写错误封套，不写成功响应；鉴权失败写 401/403 并 abort，不调用 handler；早退解析失败经 service 记录审计后写错误；仓储/adapter 错误保持原有错误码翻译。
3. **两者之间进程被 kill 会留下什么状态？** 本 change 不改事务边界与持久化；换票事务仍全成或全败；审计仍只经请求 context logger 输出，不引入内存队列或 goroutine；kill 不产生额外残留状态。

### 证据表

| 需求/风险 | 证据（测试名或命令） | 最近结果 | 谁验的 |
|---|---|---|---|
| 基线全绿 | `cd go && set -a && . ../.env && set +a && go test -race -count=1 ./...` | 2026-12-22 全量通过（含真实 PostgreSQL 17 集成） | AI 运行 |
| 结构迁移与门禁 | `make arch-check`；`go test -race -count=1 ./...`；`rg -n 'internal/gateway|gateway/transport|gateway/middleware|RequestIdentityFromContext' go` | 2026-12-22 全量测试通过（含真实 PostgreSQL 17 集成）；`go/test/architecture` 零白名单/例外通过；`internal/gateway` 已删除，Go 代码无旧路径引用 | AI 运行 |
| 鉴权行为保持 | `TestAuthenticationService_RejectionsPreserveOrderAndAuditFields`、`TestAuthenticationService_ResolvesIdentityAndSkipsAuditOnSuccess`、`TestAuthentication_ValidTokenResolvesServerIdentityAndOverwritesForgedHeaders`、`TestAuthentication_RejectsDisabledOrMissingIdentities`、`TestAuthentication_RejectsMissingRequiredScopesWithForbidden`、`TestAuthentication_ContextAuthorizationEnforcesAppPrincipalAndParticipant`、`go/test/integration` identity smoke/exchange | 2026-12-22 通过；拒绝条件/顺序与旧实现逐项保持；2026-12-24 人工复核确认 | AI 运行；人工复核（2026-12-24） |
| 审计/脱敏 | `internal/modules/audit/adapter`、`internal/modules/identity/service` exchange/auth 审计测试、handler auth 审计测试与集成 smoke | 2026-12-22 通过；事件名/level/字段/省略规则/`duration_ms` 字段保持，响应与日志无凭据/token/内部错误（计时起点差异见独立评审 Minor） | AI 运行 |
| 文档与 OpenSpec | `make docs-check`、`make validate-spec`、`openspec validate migrate-go-module-layout --strict`、`git diff --check` | 2026-12-22 全部通过 | AI 运行 |

### 独立评审记录

- fresh 独立评审（2026-12-22）：0 Critical / 0 Important / 1 Minor。Minor：`go/internal/modules/identity/service/exchange_service.go:139,337-350`、`go/internal/modules/identity/service/authentication_service.go:107,119-121` 将 `duration_ms` 计时起点从协议入口移到 service/拒绝记录入口，协议层早退时统计范围缩小；不影响鉴权结果、错误码、响应或敏感信息输出，按 Minor 记录，留待后续处理。已核对旧目录删除、目录/跨模块门禁、鉴权条件顺序、审计字段与脱敏、health 探针、文档与证据。
- 鉴权关键 hunk 人工复核：2026-12-24 经人工确认通过并勾选 1.4；复核对象为 `authentication_service.go` 的 `validClaims`/拒绝条件顺序/依赖校验/required scope 与 `authorization.go` 的 `Authorize*` 比较条件（对照清单见下）。
  - 复核清单（旧 `internal/gateway/middleware/authentication.go` → 新代码逐项对照）：
    - 依赖校验（`NewAuthenticationService`）：token verifier/identity lookup 必填；`RequireParticipant` 时 participant lookup 必填且 required scopes 必须含 `im`；required scope 非法或重复拒绝；新增 `AuditSink` 必填（审计由 service/domain 端口承接，非协议层）。
    - `Authenticate`/`resolveIdentity` 拒绝顺序：验签失败 → `validClaims`（app_id/subject 非空、scopes 非空且全部合法）→ app 查询存在/active/id 匹配 → principal 查询存在/active/app/id 匹配/type 合法 → required scope 缺失 403 →（需要 participant 时）participant 查询存在/active/id 非空/app/principal 匹配；除 required scope 缺失外均为 `ErrInvalidCredential`，lookup 错误原样返回，顺序与旧 middleware 一致。
    - 协议提取（`handler/credentials.go`）：query 凭据拒绝、拒绝 `X-API-Key`、要求唯一 `Authorization`、Bearer scheme 大小写不敏感、token 非空且不含空白；失败走 `RecordAuthRejection` 写 `identity_auth_failed` 审计。
    - `domain/authorization.go`：`AuthorizeApp` 拒绝空 app/跨 app；`AuthorizePrincipal` 先 app 后空/不匹配 principal；`AuthorizeParticipant` 先 app 后空/不匹配 participant，条件与旧 `RequestIdentity.Authorize*` 一致。
    - 已知 Minor（不影响判定）：审计 `duration_ms` 起点从协议入口移到 service/拒绝记录入口。
