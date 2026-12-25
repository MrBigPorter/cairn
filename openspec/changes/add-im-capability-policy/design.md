# Design

> 状态：设计已确认（2026-12-24；其中 5.4 会话创建接入由 `[人写]` 改标为 `[AI写]`）。依据已确认的 [IM 总设计第 5 章](../add-im-core/design.md#capability-policy-boundary-b3) 补齐 B3 的 D1–D7、对齐点、风险与已确认决定；实现时按 `tasks.md` 测试先行与 `[人写]`/`[AI写]` 分工执行。范围见 [proposal.md](proposal.md)，行为规格见 [spec.md](specs/im-capability-policy/spec.md)，任务与测试矩阵见 [tasks.md](tasks.md)。本 change 属 L2（策略判定、版本化权限、迁移与并发事务）。

## Context

- 依赖 B1 身份与运行时基线（[B1 设计](../archive/2026-12-21-add-im-foundation/design.md)）与已归档 B2 消息主链（[B2 设计](../archive/2026-12-24-add-im-messaging/design.md)）。
- B2 仅在消息发送事务中保留中性 `SendPolicy` 端口，默认实现为 `AllowAllSendPolicy`；端口输入缺少会话角色与主体类型（`go/internal/modules/im/domain/ports.go`）。
- B1 无平台级管理员授权原语；`OPERATOR` principal type 由业务后端断言，不能单独作为策略管理授权（IM 总设计第 3 章）。
- 现有 audit 模块只有结构化日志适配器，没有 `audit_events` 表与持久化仓储；`go/migrations/gateway/` 当前只有 0001–0003。

## 要做什么

- 按 `app + 会话角色 + 会话类型 + feature` 声明能力策略；效果为 `ALLOW | DENY`，主体类型通过 `allowed_actor_types` 做强制收窄。
- 每个 app 维护持久化的不可变基线版本 0 与单调递增的不可变版本快照；判定原子读取当前指针与对应快照，返回 allow/deny 与所用策略版本。
- 策略更新在单事务内完成：管理员授权（默认拒绝）→ 输入校验与 `expected_version` 检查 → 行锁推进当前指针 → 写入新版本与同事务审计。
- 替换 B2 `AllowAllSendPolicy`：消息发送与通用/单聊会话创建在副作用前调用真实策略；保持 B2 鉴权、成员、幂等/重放、禁言、seq、消息与事件的顺序不变量。
- 提供通用能力判定端口与首版 feature 注册表（`im.message.send`、`im.conversation.create`、`im.voice.call`），为 B4–B7 复用。
- 经 audit 模块的端口与仓储把变更审计写入 append-only `audit_events`；IM 不自建审计表、不直接写审计 SQL。

## 不做什么

- 不做管理控制台/UI、完整多租户 RBAC、按用户粒度的策略覆盖、灰度发布/审批流。
- 不实现语音媒体面或语音信令入口（B7）、附件/实时投递（B4/B7）、AI/LLM 调度；B3 只保证判定端口/语义能拒绝 `im.voice.call`。
- 不引入跨实例缓存、Redis、新服务、新进程或后台 worker；不新增策略环境变量。
- 不在 B3 提供发放管理员凭据的 UI/流程；管理授权 v1 采用 API key 的 `im_admin` scope（2026-12-24 已确认），管理员 key 仍由现有 `identityctl issue-key` 流程发放。

## 核心分工（已确认）

按 [development-loop.md §3.1](../../../docs/standards/development-loop.md#31-核心手写细节代写)，未经明确改标 AI 不生成或改写 `[人写]` 核心。

| 标注 | 核心范围 | 不可退让的不变量 |
|---|---|---|
| `[人写]` | `domain/im/capability_policy.go` 策略模型与判定核心 | feature 注册表与基线快照；快照校验与规范化哈希；`allowed_actor_types` 先于规则；按 `(角色精确, 会话类型精确)` 精确度全序；同精确度防御性 `DENY` 优先；无匹配取显式默认；未知 feature 拒绝；输出 allow/deny + 版本 |
| `[人写]` | `service/im/capability_policy_service.go` + `repository/im/capability_policy_repository.go` 版本化判定与更新核心 | 同一事务内 `Authorize` 确保基线、原子读当前版本；`UpdatePolicy` 授权→校验→行锁/`expected_version`→新版本→更新 head→同事务审计；失败全回滚；冲突 409、非法 400、未授权 403、技术故障 503 |
| `[人写]` | `service/im/message_service.go` 消息发送策略接入点 | 传入会话角色、主体类型、会话类型、feature 与消息类型上下文；策略不回查成员；消息顺序保持鉴权→会话/成员→幂等/重放→禁言→策略→seq/消息/事件；拒绝回滚占位；同键重放跳过策略 |
| `[AI写]` | `modules/audit/repository/audit_event_repository.go` + `modules/audit/adapter/policy_audit_adapter.go` 审计同事务持久化（2026-12-25 由人明确改标为 `[AI写]`：样板映射，非核心业务） | 通过 `database.Resolve`（内部先查 `FromContext` 事务）复用调用方事务上下文追加写 `audit_events`；写入失败使策略更新事务回滚；只写摘要、操作者、版本、时间与 request id，不写完整快照/密钥/PII |

`[AI写]`：迁移脚手架与 `audit_events`/策略表模型（核心约束、外键与最小权限 hunk 交人审查）、默认拒绝/scope 管理员授权适配器、`service/im/conversation_service.go` 会话创建策略接入（2026-12-24 由人明确改标）、审计同事务持久化与策略审计适配器（2026-12-25 由人明确改标）、DTO/handler/路由/错误映射、gateway 装配、`contracts/*.json` 与契约测试、测试替身/fixtures、测试补齐与文档同步。

## D1 目录与分层

- **IM 模块**沿用 `handler → service → domain ← repository`：`domain/im/capability_policy.go`（类型、feature 注册表、快照校验、规范化序列化/哈希、判定）、`domain/im/ports.go`（判定/管理/仓储/审计/管理员授权端口）、`service/im/capability_policy_service.go`、`repository/im/capability_policy_repository.go` + `repository/im/model/capability_policy.go`、`handler/im/capability_policy_handler.go` + `capability_policy_dto.go`。domain 仅标准库，不感知 HTTP/DB/配置。
- **audit 模块**新增 `repository/audit/audit_event_repository.go` + `repository/audit/model/audit_event.go`；`adapter/policy_audit_adapter.go` 实现 IM domain 的 `PolicyAuditEventCreator` 并调用本模块仓储。adapter 不持有 SQL；不跨模块 JOIN；事务通过调用方上下文中的 GORM 事务句柄传递。
- **装配**在 `go/internal/apps/gateway/app/run.go` 组装策略仓储/服务与审计仓储/适配器，用真实策略替换 `AllowAllSendPolicy`，并删除 B2 的 `SendPolicy`/`SendPolicyInput` 与 `AllowAllSendPolicy`（含对应单测）。受保护业务路由与 `/v1` 分组沿用现有鉴权；管理路由要求服务端身份上下文含 `im_admin` scope（见 D7）。
- **身份 scope（方案 A 已确认）**：`identity/domain/scope.go` 增 `ScopeIMAdmin = "im_admin"`（`ValidScope` 已接受该语法）；新增 identity 迁移放宽 `api_keys_scopes_chk` 为 `scopes <@ ARRAY['im','im_admin']::text[]`；`identityctl issue-key --scopes im,im_admin` 复用现有发放/撤销/哈希机制。不改其他身份表。
- 不新增服务、进程、worker 或缓存依赖；不新增 `IM_*`/策略环境变量。

## D2 数据所有权、迁移与约束

新增迁移（均含 `up/down`，down 逆序清理并撤销授权；生产禁 AutoMigrate）：

1. `go/migrations/gateway/0004_audit_events_baseline.up/down.sql`（audit 模块）
2. `go/migrations/gateway/0005_im_capability_policy_baseline.up/down.sql`（IM 模块）
3. `go/migrations/gateway/0006_identity_admin_scope.up/down.sql`（identity 模块，仅更新 `api_keys_scopes_chk` 以允许 `im_admin`）

| 表 | 归属 | 关键字段与约束 | 运行时权限 |
|---|---|---|---|
| `audit_events` | audit | `id uuid PK`、`app_id uuid NOT NULL REFERENCES apps(id)`、`event_type text NOT NULL`、`actor_principal_id uuid NULL`、`actor_principal_type text NULL`（非空时 CHECK 在 `HUMAN/BOT/AGENT/OPERATOR/SERVICE`）、`request_id text NULL`、`resource_type text NOT NULL`、`resource_id uuid NULL`、`metadata jsonb NOT NULL`（`jsonb_typeof='object'`）、`created_at timestamptz NOT NULL`；索引 `(app_id, created_at DESC)`、`(app_id, event_type, created_at DESC)`；无 `updated_at` | SELECT/INSERT（append-only） |
| `im_capability_policy_versions` | IM | `(app_id, version)` 主键，`app_id uuid NOT NULL REFERENCES apps(id)`，`version bigint NOT NULL CHECK (version >= 0)`，`snapshot jsonb NOT NULL`（object 且 `pg_column_size(snapshot) <= 65536`），`snapshot_hash bytea NOT NULL CHECK (octet_length(snapshot_hash) = 32)`，`created_by_principal_id uuid NULL`、`created_by_principal_type text NULL`、`request_id text NULL`、`created_at timestamptz NOT NULL`；CHECK 三者为全空（系统基线）或全非空（操作者更新）且主体类型在五类内；不可变 | SELECT/INSERT（无 UPDATE/DELETE） |
| `im_capability_policy_heads` | IM | `app_id uuid PRIMARY KEY REFERENCES apps(id)`，`current_version bigint NOT NULL CHECK (current_version >= 0)`，`updated_at timestamptz NOT NULL`；复合外键 `(app_id, current_version) REFERENCES im_capability_policy_versions(app_id, version)` | SELECT/INSERT/UPDATE（无 DELETE） |

### 快照 schema v1 与基线

- `CapabilityPolicySnapshot` 包含 `schema_version=1` 与 `features` 映射；`features` 必须**恰好**等于当前 feature 注册表（未知/缺失 feature 均非法），不保留代码侧可变默认回退。新增/删除 feature 必须通过后续 change 定义 schema 迁移或新版本语义。
- 每个 feature：`default_effect`（`ALLOW|DENY`）、`allowed_actor_types`（非空、去重、限定五类主体，是独立于规则的强制收窄条件）、`rules`（最多 20 条，对应 4 种角色状态 × 5 种会话类型状态的唯一模式上限）。
- 规则含可选 `role`（`OWNER|ADMIN|MEMBER`，缺省=通配）、可选 `conversation_type`（`DIRECT|GROUP|SUPPORT|BUSINESS`，缺省=通配）与 `effect`（`ALLOW|DENY`）；同一 feature 内重复 `(role, conversation_type)` 模式在写入时拒绝。
- 规范化 JSON：features 按键字典序、`allowed_actor_types` 按字典序、rules 按 `(role, conversation_type)`（空值在前）排序后编码；`snapshot_hash = SHA-256(canonical JSON)`。读取时重新规范化并校验哈希，不匹配按损坏 fail closed（503）。
- 基线版本 0（持久化，无操作者/request id，不写审计）：

| feature | 默认效果 | `allowed_actor_types` | 说明 |
|---|---|---|---|
| `im.message.send` | `ALLOW` | 全部五类 | 保持 B2 行为；消息类型仅作上下文，不是独立 feature |
| `im.conversation.create` | `ALLOW` | 全部五类 | 会话创建入口（角色上下文为空）；保持 B2 行为 |
| `im.voice.call` | `DENY` | `HUMAN` | 人工专用 + 语音默认关闭；实际信令入口归 B7 |

- **基线确保**（同一事务）：`INSERT versions(version=0, ...) ON CONFLICT (app_id, version) DO NOTHING` → `INSERT heads(current_version=0, ...) ON CONFLICT (app_id) DO NOTHING`；并发首请求由唯一键收敛到同一 version 0。
- **判定读取**（单条 SQL，READ COMMITTED）：`SELECT h.current_version, v.snapshot, v.snapshot_hash FROM im_capability_policy_heads h JOIN im_capability_policy_versions v ON v.app_id=h.app_id AND v.version=h.current_version WHERE h.app_id=$1`，保证版本号与快照来自同一不可变版本；不加锁、不跨语句重读。

### 更新事务

单事务顺序：① `PolicyAdminAuthorizer` 校验（默认拒绝）；② 校验 payload（schema、feature 集合、枚举、主体集合、重复规则、大小、未知字段）；③ 确保基线；④ `SELECT current_version FROM im_capability_policy_heads WHERE app_id=$1 FOR UPDATE` 行锁并比对 `expected_version`，不等返回 409；④b 读取当前版本快照并校验存储哈希，若请求快照哈希与当前相同返回 400（过期版本的 409 优先于无变化的 400）；⑤ 插入 `version = current+1` 不可变版本；⑥ 更新 head 到新版本（`updated_at` 由注入时钟提供）；⑦ 计算 `changed_features`，经 `PolicyAuditEventCreator.CreatePolicyAuditEvent` 在同一事务写 `audit_events`；⑧ 提交。任一步失败整事务回滚，不留下版本、指针或审计半套状态。决策读取不加行锁，提交前已开始的判定可继续使用旧版本；提交后的新判定读取新版本。

## D3 错误翻译、日志与审计

| 条件 | HTTP / `code` | 副作用 |
|---|---|---|
| 策略拒绝（含主体约束、规则 DENY、默认 DENY、未知/未注册 feature） | 403 `FORBIDDEN` | 回滚，无消息/seq/幂等/事件/会话/成员/分配器写入；响应不含策略内容、规则、版本或资源存在性 |
| 管理调用身份缺失/非法 | 401 `UNAUTHORIZED`（B1 中间件） | 无 |
| 管理调用已认证但未获 app 管理员授权 | 403 `FORBIDDEN` | 无版本/审计写入 |
| 管理 payload 非法（未知字段/显式 null/未知或缺失 feature/未知角色或会话类型或主体类型/空主体集合/重复规则/空变化/超 64 KiB 快照/非对象） | 400 `INVALID_REQUEST` | 无版本/审计写入 |
| 管理请求体超 1 MiB | 413 `PAYLOAD_TOO_LARGE` | 无 |
| `expected_version` 与当前版本不一致 | 409 `CONFLICT` | 无版本/审计写入（并发失败方不写入） |
| 策略读取/写入、哈希校验失败、快照损坏、审计写入或 DB 故障 | 503 `SERVICE_UNAVAILABLE`（可重试） | 事务回滚，fail closed；不伪装成 403 |
| 请求取消/超时；未分类错误 | 499/504 `CANCELLED`/`UPSTREAM_TIMEOUT`；500 `INTERNAL_ERROR` | 不泄露内部细节 |

- 领域错误沿用 `im.ErrForbidden`/`ErrInvalidRequest`/`ErrConflict`/`ErrServiceUnavailable`；`handler/im` 是唯一 HTTP 翻译点，统一信封带 `request_id`，不返回策略版本、规则列表、快照、SQL、堆栈或驱动原文。
- 日志只含元数据：`request_id/app_id/principal_id/participant_id/principal_type/conversation_id/conversation_type/role/feature/policy_version/operation/result/error_code/duration_ms`；禁止完整 snapshot、规则列表、token、API Key、DSN、消息正文与原始幂等键。判定拒绝返回 403 时不向日志输出规则细节。
- **审计**：IM domain 定义 `PolicyAuditEvent`/`PolicyAuditEventCreator`，audit adapter 转成 `audit_events` 行并在调用方事务写入。固定字段：`event_type='im_capability_policy_updated'`、`app_id`、`actor_principal_id/type`、`request_id`、`resource_type='im_capability_policy'`、`resource_id=app_id`、`created_at`；`metadata` 只存 `{previous_version, version, previous_snapshot_hash, snapshot_hash, changed_features}`（哈希为小写 hex，feature 列表排序）。不写完整快照、规则内容、密钥或 PII。基线 version 0 初始化不写审计（无操作者）；更新失败回滚时审计也不存在。

## D4 环境行为、生产闸门与平台化设计自检

- **无新增配置/环境变量**：feature 注册表与基线为编译期常量；策略不通过环境变量下发或覆盖；`APP_ENV=prod` 仍要求真实 PostgreSQL 17 与正式迁移。任何环境不得装配 `AllowAllSendPolicy` 或绕过策略的开关；`dev/test` 的服务单测可用 fake 端口，但真实约束用 PG17 验证。
- 启动/构造时校验 feature 注册表与基线快照合法（ID 唯一、默认效果与主体集合非空合法、快照可规范化）；不合法直接失败，不静默降级。
- 策略表最小权限如 D2；`audit_events` 与 versions append-only；无缓存、无后台清理/worker。管理授权使用 `im_admin` scope（已确认），默认拒绝，禁止以 `OPERATOR` 类型或环境变量白名单放行。
- 风险等级 L2：需真实迁移/权限/并发/回滚测试、fresh 独立评审与运行时探针（在途发送/更新关停、超时/取消、连接池故障）。

### 平台化设计自检（development-loop §1.2）

| 检查项 | 结论 |
|---|---|
| 1 命名是否绑死首个使用方 | 表/端口以 IM 能力域命名（`im_capability_policy_*`），feature 使用 `im.*` 稳定标识；不新增 `IM_*` 环境变量；未来能力域复用先抽象平台端口，不直接复用 IM 表。 |
| 2 接入边界是否分清 | 判定只用服务端 `requestcontext` 的 app/principal/participant/principal type/scopes 与调用方传入的会话上下文，不读客户端 app 字段。 |
| 3 多接入/多凭据是否显式 | 方案 A 已确认：复用 B1 每 app 多命名 API Key（唯一前缀+哈希、状态/撤销成对、明文只展示一次）；`im_admin` 作为显式凭据 scope，不在迁移/启动 seed 写明文。 |
| 4 身份来源与授权是否服务端收敛 | 策略管理授权默认拒绝且 app 作用域；`OPERATOR` 类型不足以授权；跨 app 管理拒绝；内部传播头只由可信网关写入，策略层忽略客户端伪造身份。 |
| 5 模块所有权与扩展端口是否清晰 | 策略/版本归 IM；`audit_events` 归 audit；IM 通过 `PolicyAuditEventCreator` 委托 audit adapter/repository 在同事务写入；不跨表 JOIN；B4–B7 复用统一端口。 |
| 6 配置与生产闸门是否平台级 | 无新增环境变量；prod 要求真实 PG17 与迁移；无 allow-all 或 mock 策略降级；配置校验失败 fail-fast。 |
| 7 凭据、资料与日志边界 | 响应/日志/审计不含 token、API Key、DSN、完整快照、规则列表或消息正文；公共错误不泄露策略与版本细节。 |
| 8 反向验收是否齐备 | 覆盖跨 app、未授权/仅 OPERATOR、`im` scope 不足、并发更新丢版本、基线并发、审计失败回滚、DB 故障 fail closed、日志/错误脱敏、SQL 注入与重放不重新判定，详见 `tasks.md` 测试矩阵与 D5。 |

## D5 测试策略

- **正例**：domain 表驱动覆盖角色/会话类型/feature 匹配、精确度全序、同精确度防御性 DENY、主体约束收窄、默认值、未知 feature、空角色会话创建、快照校验/规范化哈希与基线；service fake 端口覆盖 ensure baseline、读取、更新审计、授权与错误映射；handler `httptest` 覆盖 GET/PUT、严格 JSON、状态码与统一信封；契约读取 `contracts/im-capability-policy.json`；B2/会话接入验证传参与顺序。
- **反例**：非法快照（未知/缺失 feature、未知角色/类型/主体、空主体集合、重复规则、非法 effect、非对象、超 64 KiB、未知/`null` 字段）、`expected_version` 失配 409、无变化 400、未授权 403、仅 `OPERATOR` 无管理员授权 403、普通 `im` token 403、策略拒绝 403 无副作用、技术故障 503、损坏快照 fail closed；断言响应/日志不泄露策略详情。
- **对抗与并发**（真实 PG17、独立实例、同步原语、`go test -race -count=1`）：并发首请求只产生一个基线 v0；100 并发同 `expected_version` 更新仅一个成功、版本连续、每次成功恰有一条审计；更新与判定并发时版本号与快照不混用、无混合版本；策略拒绝并发发送无 seq/消息/幂等残留；行锁无死锁；更新/发送中关闭不留下半套状态。
- **补充与替身**：迁移 up/down/再 up、失败注入与 dirty 恢复、最小权限（versions/audit append-only、heads 无 DELETE）；10 万版本下当前读取 `EXPLAIN (ANALYZE, BUFFERS)` 走主键/外键索引；上限边界（20 规则、64 KiB 快照、1 MiB 请求体）；`goleak`；service/domain 用 fake `CapabilityPolicyRepository`/`PolicyAuditEventCreator`/`PolicyAdminAuthorizer`/`Clock`/UUIDv7；handler 用 fake service；真实仓储、锁、约束、审计同事务回滚必须真实 PG17（同源容器或 `TEST_DATABASE_URL`）。helper `newXxx(t)` 负责 `t.Helper()`/`t.Cleanup`/临时库隔离；缺必需 PG17 环境时 `make test`/`make check` 必须失败。
- **不测项与原因**：B7 语音信令 HTTP 端点端到端流程不在 B3（由 B7 实现并覆盖，B3 只测判定语义拒绝 `im.voice.call`）；管理 UI、完整 RBAC、灰度/审批、缓存一致性（B3 无缓存）、B4–B6 能力入口、AI 调度不在本 change。

## D6 仓储接口、事务边界与内部端口

### 通用规则

- **事务归 service**：service 通过 `Transactor.WithinTransaction(ctx, fn)` 开始/加入 GORM 事务；仓储不自行 `Begin/Commit`，统一用 `database.FromContext(ctx, db)` 取同一事务句柄；策略判定在调用方已开启的事务中自动加入，不另开嵌套事务。
- **SQL 与租户**：所有 SQL 仅操作本模块归属表并参数化、接收 `ctx`、条件带 `app_id`；IM 不写 `audit_events`，audit 不读写策略表；不跨模块 JOIN。
- **时间**：业务时间来自注入 `Clock`，SQL 不依赖 `now()` 生成版本/指针/审计时间，保证边界可测。
- **错误边界**：仓储返回领域错误或包装后的 `im.ErrServiceUnavailable`（附内部 operation，不回传 pg 文本）；唯一冲突/外键失败/快照哈希不匹配按持久化故障或 fail closed 处理，不吞错。

### 领域端口（`domain/im/ports.go`）

| 端口/方法 | 契约 |
|---|---|
| `CapabilityPolicy.Authorize(ctx, CapabilityPolicyInput) (CapabilityPolicyDecision, error)` | 输入含 `AppID`、`PrincipalID`、`ParticipantID`、`PrincipalType`、`ConversationID`（可空）、`ConversationRole`（可空）、`ConversationType`（可空于非会话能力）、`Feature`、`MessageType`（可选上下文）；先确保基线再原子读当前策略并判定；拒绝返回 `Allowed=false` 与所用 `PolicyVersion`（`nil` error）；未知 feature 按拒绝返回；输入上下文缺失/损坏快照/存储故障返回技术错误，由调用方映射 503。策略实现不得回查成员关系。 |
| `CapabilityPolicyManager.GetCurrentPolicy(ctx, appID) (CapabilityPolicyCurrent, error)` | 确保基线后返回当前 `Version`、`Snapshot`、`SnapshotHash`；供管理读接口与测试。 |
| `CapabilityPolicyManager.UpdatePolicy(ctx, CapabilityPolicyUpdateInput) (CapabilityPolicyUpdateResult, error)` | 输入含 `AppID`、操作者身份/类型/scopes、`RequestID`、`ExpectedVersion`、`Snapshot`；执行 D2 更新事务，返回新版本/快照/哈希；无变化返回 `ErrInvalidRequest`。 |
| `CapabilityPolicyRepository` | `CreateBaselineIfAbsent(ctx, appID, snapshot, hash, createdAt)`；`GetCurrentVersionForUpdate(ctx, appID) (version, found, error)`（`FOR UPDATE`）；`GetCurrentVersion(ctx, appID) (record, found, error)`（单条 head+snapshot join）；`CreateVersionAndUpdateHead(ctx, record, expectedVersion, updatedAt)`（同事务插入 `im_capability_policy_versions` 并条件更新 `im_capability_policy_heads` 的 `current_version`/`updated_at`，冲突返回 `ErrConflict`）。 |
| `PolicyAuditEventCreator.CreatePolicyAuditEvent(ctx, PolicyAuditEvent) error` | 在调用方事务上下文追加写 `audit_events`；返回错误使更新事务回滚。 |
| `PolicyAdminAuthorizer.AuthorizePolicyAdmin(ctx, PolicyAdminInput) error` | `PolicyAdminInput` 含 `AppID`、`PrincipalID`、`PrincipalType`、`Scopes`；默认拒绝实现返回 `ErrForbidden`；授权原语已确认（2026-12-24）为服务端身份 API key 的 `im_admin` scope，`OPERATOR` 类型本身不放行。 |

### 服务事务边界

- **消息发送**：保持 B2 顺序：鉴权 → 会话/成员校验（404）→ 幂等占位/同键重放/冲突 → 禁言 → `CapabilityPolicy.Authorize(im.message.send, 成员角色, 会话类型, 消息类型)` → 分配 seq/写消息/事件 → 提交。`SendMessageInput` 增加 `PrincipalType`（handler 从服务端身份上下文传入）；策略拒绝返回 `ErrForbidden` 并回滚幂等占位；同键重放继续在策略前返回，不重新判定；策略技术错误返回 `ErrServiceUnavailable` 并回滚。
- **会话创建**：`CreateConversation` 与 `GetOrCreateDirectConversation` 在既有输入校验（类型/名称/外部引用/成员/目标参与者/自聊）后、进入事务写入前调用 `CapabilityPolicy.Authorize(im.conversation.create, ConversationRole="", ConversationType=请求类型, ConversationID="", MessageType=nil)`；输入增加 `PrincipalID`/`PrincipalType`（handler 传入）。拒绝返回 `ErrForbidden`，不创建会话/成员/分配器/事件。
- **策略服务内部**：`Authorize`/`GetCurrentPolicy` 通过 `Transactor.WithinTransaction` 加入或开启事务，确保基线与读当前在同一事务视图；`UpdatePolicy` 单事务完成 D2 全部步骤；`UpdatePolicy` 先授权后校验，避免未授权请求探测校验细节。

## D7 管理 HTTP 契约与接口对齐点

> 管理员授权原语已于 2026-12-24 确认为方案 A：管理路由要求服务端身份上下文含 `im_admin` scope（管理 API Key 使用 `["im","im_admin"]`，复用 B1 换票/撤销）；普通受保护业务路由保持要求 `im`。未获授权（含仅 `OPERATOR` 无 `im_admin` 或仅普通 `im` scope）在 handler/service 前/内被拒绝，不暴露 payload 校验细节。

- 路由（受保护 `/v1` 下，`app_id` 仅取服务端身份上下文，不接受请求体/查询/头中的 app 参数）：
  - `GET /v1/im/capability-policy` → `200`：`{"version": <int64>, "schema_version": 1, "features": {...}}`
  - `PUT /v1/im/capability-policy` → `200`：请求 `{"expected_version": <int64>, "schema_version": 1, "features": {...}}`；响应同 GET 形状（返回新版本）。严格 JSON：拒绝未知字段、尾随数据、显式 `null` 枚举；`version` 类型为整数；省略 `role`/`conversation_type` 表示通配。
  - 状态码：未认证 401；无管理授权 403；非法输入/无变化 400；`expected_version` 冲突 409；请求体超限 413；DB/审计故障 503；取消/超时 499/504。错误沿用统一信封；不返回策略/版本细节。
- 更新接口**不引入 `Idempotency-Key`**（已确认）：`expected_version` 提供乐观并发保护；成功响应丢失后重试同 payload 会得到 409，客户端 GET 当前版本后协调，不产生重复版本/审计。
- 新契约 fixture：`contracts/im-capability-policy.json`（feature 列表、默认效果/主体集合、规则上限、快照大小上限、路由方法/路径、错误状态映射），Go 契约测试读取并与 domain/handler 校对。

### 接口对齐点清单

| 对齐点 | 约定 |
|---|---|
| DB 字段 | `audit_events`、`im_capability_policy_versions`、`im_capability_policy_heads` 的列、类型、可空、默认、主键/唯一/外键/CHECK、索引与运行时权限如 D2；迁移 0004/0005（及可选 0006）；`docs/database.md` 登记归属 |
| HTTP | `GET/PUT /v1/im/capability-policy`；请求/响应 JSON 字段名、类型、通配缺省与显式 `null` 拒绝；状态码/错误码如 D3/D7；`contracts/im-capability-policy.json` |
| 内部端口 | `CapabilityPolicyInput/Decision`、`CapabilityPolicyManager`、`CapabilityPolicyRepository`、`PolicyAuditEventCreator`/`PolicyAuditEvent`、`PolicyAdminAuthorizer` 签名与错误语义如 D6；B2 `SendPolicy`/`AllowAllSendPolicy` 移除 |
| 配置/注册表 | 无新增环境变量；feature 注册表三项与基线默认见 D2；schema v1 与规范化哈希规则；启动校验失败 fail-fast |
| 审计/日志 | 审计事件名 `im_capability_policy_updated`、资源类型 `im_capability_policy`、metadata 键与日志字段白名单如 D3；登记 `docs/contracts.md` |
| 需求 → 测试 | `能力策略判定模型` → `TestCapabilityPolicyEvaluator_*`、`TestCapabilityPolicySnapshot_ValidateAndHash`；`基线版本与判定结果` → `TestBaselinePolicy_DefaultsForRegisteredFeatures`、`TestCapabilityPolicyService_AuthorizeEnsuresBaselineAndReturnsVersion`；`策略版本化与并发更新` → `TestCapabilityPolicyService_UpdatePolicyCreatesVersionAndAudit`、`TestCapabilityPolicyRepository_ConcurrentUpdatesSameExpectedOnlyOneSucceeds`、`TestCapabilityPolicyRepository_ConcurrentDecisionsNeverMixVersions`；`策略变更审计` → `TestCapabilityPolicyService_UpdatePolicyCreatesVersionAndAudit`、`TestCapabilityPolicyService_UpdatePolicyRollsBackOnAuditFailure`、`TestPolicyAuditAdapter_*`；`策略管理授权与租户隔离` → `TestHandler_CapabilityPolicyRejectsOperatorWithoutAdminGrant`、`TestCapabilityPolicy_CrossAppIsolation`；`策略输入校验` → `TestCapabilityPolicySnapshot_Validation`、`TestCapabilityPolicyService_UpdatePolicyRejectsStaleExpectedVersion`、`TestHandler_CapabilityPolicyRejectsUnknownFieldsAndNulls`；`能力判定端口与消息发送接入` → `TestSendMessage_Policy*`、`TestSendMessage_ReplaySkipsPolicyEvaluation`；`会话创建与后续能力接入` → `TestCreateConversation_Policy*`、`TestGetOrCreateDirectConversation_Policy*`（完整用例名与矩阵见 `tasks.md`） |

## Risks

| 风险 | 影响 | 缓解 / 验证 |
|---|---|---|
| 默认放行导致未声明能力被允许 | 越权能力执行 | 基线快照持久化；feature 集合精确校验；未知 feature 拒绝；无匹配取显式默认；D5 反例与安全测试 |
| 管理员授权误用或越权 | 普通 IM key 也能改策略 | 方案 A：仅服务端验证的 `im_admin` scope 放行；默认拒绝；不以 `OPERATOR` 类型放行；测试覆盖未授权、普通 `im` scope 与仅 `OPERATOR` 被拒 |
| 并发更新丢版本/双版本 | 审计不完整或后写覆盖 | head 行锁 + `expected_version` 比对 + 唯一 `(app_id, version)`；并发测试与真实 PG17 验证 |
| 判定与更新混用版本 | 同一请求规则不一致 | 单条 SQL 原子读取 head+version；更新/判定交错测试 |
| 审计缺失或脱离事务 | 无法追溯或半套更新 | `PolicyAuditEventCreator` 同事务写 `audit_events`；审计失败回滚测试；runtime 仅 append |
| 快照演化/哈希漂移 | 新 feature 与旧快照不兼容或误判 | `schema_version`、精确 feature 集合、规范化序列化与哈希校验；未来 schema 变更需迁移/新版本，不静默回退 |
| 无变化更新/重试语义 | 冗余版本或客户端误判 | 无变化拒绝 400；无 Idempotency-Key 时以 409 + GET 协调；记录在契约与已确认决定 |
| 策略判定放在发送事务内导致首请求锁竞争 | 首消息延迟/冲突 | 基线 `ON CONFLICT DO NOTHING` 收敛；无缓存；并发基线测试；决策读取不加锁 |
| 跨模块审计事务/依赖故障 | 更新失败或泄漏 | 同事务 `database.FromContext`；失败回滚；错误映射 503；fresh 评审 + 真实 PG 测试 |
| 日志/错误泄露策略细节 | 策略被探测 | 403/503 固定文案；日志/响应白名单与扫描测试；审计只存哈希+feature 列表 |

## 已确认决定

全部决定与 `[人写]`/`[AI写]` 分工已于 2026-12-24 经人工确认；5.4 会话创建接入由 `[人写]` 改标为 `[AI写]`。

1. **管理员授权原语**：采用方案 A：为 B1 API Key 增加 `im_admin` scope（`Scopes` 子集 `im`/`im_admin`），管理路由/服务要求该 scope；默认拒绝，仅按服务端验证的 scope 授权，`OPERATOR` 类型与普通 `im` scope 本身不放行。管理 API Key 使用 `["im","im_admin"]`，复用现有发放/撤销/哈希机制；不采用另建管理员名单或独立管理凭据。
2. **规则全序优先级**：同时精确限定角色与会话类型（3）> 仅角色（2）> 仅会话类型（1）> 全局（0）；重复 `(role, conversation_type)` 模式写入拒绝；同精确度防御性 `DENY` 优先；无匹配取 feature 默认。
3. **更新接口幂等语义**：B3 不要求 `Idempotency-Key`，以 `expected_version` 防丢更新；成功响应丢失后重试返回 409，由客户端 GET 重新协调；不新增持久化请求幂等表。
4. **首版 feature 清单与可配置限制**：固定三个 feature：`im.message.send`（默认允许）、`im.conversation.create`（默认允许）、`im.voice.call`（默认拒绝、主体约束仅 `HUMAN`）；快照允许更新 `default_effect`、`allowed_actor_types` 与规则；消息类型仅作上下文，不作为规则维度。
5. **语音场景归属**：B3 spec 只承诺判定端口/语义对 `im.voice.call` 拒绝且任何接入入口在信令副作用前返回 403；HTTP 信令端点与端到端场景由 B7 实现并验收。
6. **无变化更新处理**：提交与当前规范化快照完全一致的更新返回 400 `INVALID_REQUEST`，不产生新版本/审计。
