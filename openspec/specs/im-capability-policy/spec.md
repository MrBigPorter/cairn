# im-capability-policy Specification

## Purpose

本能力定义按 app、会话角色、会话类型与 feature 声明能力策略、版本化审计与服务端强制执行的契约。B3 冻结策略判定、版本化、管理授权与接入顺序；语音信令的 HTTP 入口由 B7 实现，B3 只保证判定端口与语义能在信令副作用前拒绝语音 feature。

## Requirements

### Requirement: 能力策略判定模型

系统 SHALL 支持以 app、会话角色（`OWNER|ADMIN|MEMBER`）、会话类型（`DIRECT|GROUP|SUPPORT|BUSINESS`）与 feature 为维度声明 `ALLOW|DENY` 策略。会话角色与主体类型（`HUMAN|BOT|AGENT|OPERATOR|SERVICE`）MUST 分开建模；app 与身份 MUST 只取服务端已鉴权上下文。feature MUST 使用稳定注册标识，消息类型仅作判定上下文；未注册 feature MUST 拒绝。每个 feature MUST 显式声明 `default_effect` 与非空 `allowed_actor_types`。`allowed_actor_types` 是独立于规则的强制收窄条件，匹配主体不能绕过。规则按匹配精确度全序：角色+会话类型 > 仅角色 > 仅会话类型 > 全局；同精确度 `DENY` 优先；无匹配取显式默认；不得依赖存储顺序。

#### Scenario: 按匹配精确度选择最具体规则

- **WHEN** 同一 feature 同时存在“角色 `MEMBER` + 会话类型 `GROUP` 的 `ALLOW`”与“角色 `MEMBER` 的 `DENY`”规则，且 `MEMBER` 在 `GROUP` 会话触发该 feature
- **THEN** 系统按更精确的“角色 + 会话类型”规则返回 allow，并在判定结果中给出当前策略版本

#### Scenario: 主体约束拒绝被 ALLOW 规则放行的非人工主体

- **WHEN** 某 feature 的 `allowed_actor_types` 仅为 `["HUMAN"]`，且策略中存在覆盖当前上下文与主体类型的 `ALLOW` 规则，而主体类型为 `BOT` 或 `AGENT`
- **THEN** 服务端拒绝该判定（`DENY`），即使存在匹配的 `ALLOW` 规则也不放行

#### Scenario: 未注册 feature 被拒绝

- **WHEN** 调用方以未注册的 feature 请求策略判定
- **THEN** 判定结果为拒绝（`DENY`），受保护入口返回 403 且不产生任何副作用

#### Scenario: 未匹配规则采用显式默认值

- **WHEN** 当前上下文没有任何规则匹配某 feature
- **THEN** 系统使用该 feature 快照中的显式 `default_effect`（例如 `im.message.send` 允许、`im.voice.call` 拒绝），不使用规则数组顺序或其他隐式默认值

#### Scenario: 同精确度冲突时 DENY 优先

- **WHEN** 防御性路径下同一精确度出现多个匹配规则（正常写入时重复模式已被拒绝）
- **THEN** 判定结果取 `DENY`，不依赖规则顺序

### Requirement: 基线版本与判定结果

每个 app MUST 持久化不可变基线版本 0，包含所有注册 feature 的默认效果与主体约束；代码 MUST NOT 保留绕过版本与审计的可变默认回退。`im.message.send` 与 `im.conversation.create` 基线默认 `ALLOW`，人工专用与语音等新能力基线默认 `DENY`。判定 MUST 原子使用当前版本的完整快照并返回 allow/deny 与所用策略版本；判定 MUST 在副作用前完成；拒绝 MUST 返回 403 且不产生任何副作用；策略读取、快照损坏或存储故障 MUST fail closed 返回 503，不得伪装成 403；公共拒绝响应 MUST NOT 泄露策略内容、规则、版本或资源存在性。

#### Scenario: 首次判定持久化基线版本 0

- **WHEN** 某 app 尚无策略记录，首次发生策略判定或管理读取
- **THEN** 系统在同一事务内持久化不可变的 version 0 基线快照与当前指针，并返回该版本；并发首次请求只产生一个 version 0

#### Scenario: 策略技术故障 fail closed 且无副作用

- **WHEN** 判定阶段遇到策略存储不可用、快照损坏或哈希不匹配
- **THEN** 服务端返回 503（不返回 403），事务回滚，不产生消息、seq、幂等、事件、会话、成员或分配器残留

### Requirement: 策略版本化与并发更新

系统 SHALL 为每个 app 维护单调递增版本、不可变版本快照与当前版本指针，基线 version 0 不可修改。策略更新 MUST 在单个数据库事务内依次完成管理员授权校验、payload 与 `expected_version` 校验、行锁或 CAS 推进指针、写入新版本与同事务审计；并发更新 MUST 通过行锁/CAS/唯一约束保证版本单调且不丢更新。版本冲突 MUST 返回 409；非法 payload 400；未授权 401/403；任一步失败 MUST 回滚，无版本/指针/审计半套状态。更新提交后新判定 MUST 用新版本；提交前已开始判定 MAY 用旧版本，但单次判定 MUST NOT 混用版本。B3 不引入跨实例缓存；未来缓存 MUST 按版本失效。

#### Scenario: 策略更新推进当前版本并保留旧版本

- **WHEN** 授权操作者以合法快照与当前 `expected_version` 更新策略
- **THEN** 系统生成 `current_version + 1` 的不可变版本并推进当前指针；旧版本快照仍可追溯，后续读取返回新版本

#### Scenario: 并发更新策略不丢更新

- **WHEN** 多个请求使用相同 `expected_version` 并发更新同一 app 的策略
- **THEN** 至多一个请求成功并生成一个新版本，其余请求返回 409；版本号保持单调，不出现后写覆盖先写或审计丢失

#### Scenario: 更新提交后新判定使用新版本且不混用

- **WHEN** 一次判定在策略更新提交前读取到旧版本，另一次判定在提交后开始
- **THEN** 前者可完整使用旧版本完成，后者使用新版本；任何单次判定只对应一个版本号与该版本的完整快照，不混合两个版本的规则

### Requirement: 策略变更审计

策略变更审计 MUST 通过 IM 领域审计端口由 audit 模块在同一事务写入 append-only 的 `audit_events`；IM MUST NOT 自建审计表或直接写审计 SQL。审计 MUST 记录操作者、app、旧/新版本、变更前后摘要与 request id，并 MUST NOT 包含密钥、token、PII、完整快照或规则列表。审计写入失败 MUST 使策略更新回滚。基线 version 0 初始化不写审计；读取当前策略 MUST NOT 创建版本或审计记录。

#### Scenario: 策略更新生成新版本与审计

- **WHEN** 获得该 app 管理授权的操作者提交合法策略更新
- **THEN** 系统在同一事务写入新版本、推进当前指针并写入一条 `audit_events` 审计记录；后续判定使用新版本

#### Scenario: 审计写入失败回滚策略更新

- **WHEN** 策略更新事务在写入新版本后审计写入失败
- **THEN** 事务整体回滚，不新增版本、不推进当前指针、不留下审计记录，调用返回可重试的 503，后续判定仍使用原版本

#### Scenario: 读取当前策略不产生新版本或审计

- **WHEN** 获得授权的操作者读取当前策略
- **THEN** 系统返回当前版本号与快照，不创建新版本，也不写入审计记录

### Requirement: 策略管理授权与租户隔离

策略管理操作 MUST 要求 app 作用域管理员授权（v1 为服务端验证的身份 API key `im_admin` scope），默认拒绝，且 MUST NOT 仅凭 `OPERATOR` principal type 或普通 `im` scope 放行。授权凭据或授权关系 MUST 来自服务端可信配置或身份上下文，MUST NOT 从请求体或自定义头读取；`app_id` MUST 只取自服务端身份上下文，管理操作 MUST NOT 跨 app 读写。未认证调用 MUST 返回 401；已认证但无该 app 管理授权 MUST 返回 403，且不产生版本或审计写入。

#### Scenario: 未认证管理调用被拒绝

- **WHEN** 未携带有效平台访问令牌的调用者请求读取或更新策略
- **THEN** 服务端返回 401，不返回策略内容，不产生版本或审计写入

#### Scenario: 仅 OPERATOR 主体类型不足以修改策略

- **WHEN** 调用者通过身份认证且 principal type 为 `OPERATOR`，但未被授予该 app 的策略管理授权
- **THEN** 服务端返回 403，不生成新版本或审计记录，也不暴露策略内容或校验细节

#### Scenario: 普通 im scope 不足以管理策略

- **WHEN** 调用者的 API key 仅有普通 `im` scope，不带 `im_admin` scope，请求读取或更新策略
- **THEN** 服务端返回 403，不返回策略内容，不生成新版本或审计记录

#### Scenario: 跨 app 管理请求被拒绝

- **WHEN** 一个 app 的管理请求试图通过请求体、查询参数或自定义头指定或修改另一个 app 的策略
- **THEN** 服务端只使用身份上下文中的 app（或拒绝非法字段），不读取或修改其他 app 的策略，其他 app 的版本与审计保持不变

### Requirement: 策略输入校验

管理写入 MUST 在写入前严格校验：`schema_version` 受支持；feature 集合与注册表完全一致（无未知、无缺失）；角色、会话类型、主体类型与 effect 为合法枚举；`allowed_actor_types` 非空且无重复；无重复 `(role, conversation_type)` 模式；快照为对象且不超过 64 KiB；拒绝未知字段与显式 `null`；`expected_version` 合法且等于当前版本。任一校验失败 MUST 返回 400（过期版本 MUST 返回 409），且不产生版本、指针推进或审计写入。

#### Scenario: 非法策略快照写入被拒绝且无写入

- **WHEN** 调用者提交包含未知或缺失 feature、未知枚举值、空 `allowed_actor_types`、重复规则模式、非法 effect、超 64 KiB 快照、未知字段或显式 `null` 的更新
- **THEN** 服务端返回 400，不新增版本、不推进当前指针、不写入审计记录

#### Scenario: 过期 expected_version 冲突

- **WHEN** 调用者提交的 `expected_version` 与当前已提交版本不一致
- **THEN** 服务端返回 409，不新增版本、不推进当前指针、不写入审计记录

### Requirement: 能力判定端口与消息发送接入

系统 SHALL 提供统一能力判定端口，输入至少含 app、principal、participant、主体类型、会话、会话角色（无既有会话可空）、会话类型、feature 与动作上下文，输出 allow/deny 与策略版本。策略实现 MUST 只消费调用方传入的服务端上下文，MUST NOT 回查成员关系。消息发送 MUST 保持顺序：鉴权 → 会话/成员 → 幂等占位与重放/冲突 → 禁言 → 能力策略 → seq/消息/事件；策略拒绝 MUST 返回 403 并回滚幂等占位，不写 seq/消息/事件；同键重放 MUST 在禁言与策略前返回原消息，不重新判定策略；策略技术故障 MUST 返回 503 并回滚。handler MUST NOT 散落硬编码开关。

#### Scenario: 消息发送策略拒绝回滚幂等占位且不写消息

- **WHEN** 新建消息发送请求通过成员与禁言校验后被能力策略拒绝
- **THEN** 服务端返回 403，事务回滚，不留下幂等占位、seq 消耗、消息或事件记录

#### Scenario: 同键重放不重新判定策略

- **WHEN** 同一幂等键与同请求内容重放一条已成功发送的消息，而该 feature 的当前策略已经变为拒绝
- **THEN** 服务端仍按 B2 幂等语义返回原消息（200），不重新执行策略判定，不生成新消息或新事件

#### Scenario: 消息发送判定收到服务端会话角色与主体类型

- **WHEN** 成员在会话中发送允许的消息
- **THEN** 策略判定收到调用方传入的 app、principal、participant、主体类型、会话角色、会话类型、`im.message.send` 与消息类型上下文；策略实现不回查成员关系，允许后按 B2 顺序写入消息

### Requirement: 会话创建与后续能力接入

通用会话创建与单聊 get-or-create MUST 在写入前以空会话角色与请求的会话类型调用统一判定端口；拒绝 MUST 返回 403 且不创建会话、成员、分配器或事件。B4–B7 的能力入口 MUST 复用同一端口并在各自副作用前调用；语音信令业务入口归 B7，B3 只保证判定语义能拒绝 `im.voice.call` 且任何接入入口在信令副作用前返回 403，不生成通话记录或信令事件。

#### Scenario: 通用会话创建策略拒绝不写入

- **WHEN** 调用者为 `GROUP`/`SUPPORT`/`BUSINESS` 会话创建请求，且 `im.conversation.create` 策略对当前主体或会话类型拒绝
- **THEN** 服务端返回 403，不创建会话、成员、分配器或事件记录

#### Scenario: 单聊 get-or-create 策略拒绝不写入

- **WHEN** 调用者请求与目标参与者建立或获取单聊，且 `im.conversation.create` 策略对 `DIRECT` 拒绝
- **THEN** 服务端返回 403，不创建单聊会话、成员或分配器记录；已有会话不被修改

#### Scenario: 语音关闭时判定层拒绝

- **WHEN** 某 app 的 `im.voice.call` 保持基线默认 `DENY`（或配置为 `DENY`），调用方向策略端口请求该能力
- **THEN** 判定返回拒绝（`DENY`）与当前版本；任何接入该端口的入口 MUST 在信令副作用前返回 403，不生成通话记录或信令事件（B7 的 HTTP 信令端点及其端到端场景由 B7 验收）
