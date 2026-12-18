## Purpose

为有副作用或高风险的 Agent 工具调用提供最小人在回路能力：在工具执行前根据策略暂停并持久化审批请求，通过受控的决策接口批准或拒绝，批准后安全恢复并保持消息顺序与幂等，拒绝则把拒绝结果作为工具结果回填，确保人工介入不破坏会话状态与审计。

## ADDED Requirements

### Requirement: 审批触发与暂停
系统 SHALL 在工具调用执行前按工具级策略判定是否需要人工审批（配置化白名单/风险级别）；需要审批时 MUST 在真正执行工具前暂停，持久化审批记录（含审批 ID、会话/消息、待执行工具与参数摘要、状态、过期时间），向客户端发送 `approval_required` 事件并结束或挂起当前 SSE 流，且 MUST NOT 执行该工具。

#### Scenario: 高风险工具触发暂停（正面）
- **WHEN** 模型请求调用被策略标记为需审批的工具
- **THEN** 工具不被执行，系统返回 `approval_required` 事件与审批 ID，审批记录为 `pending`，助手消息状态可查为等待审批

#### Scenario: 低风险工具不触发（反面）
- **WHEN** 模型请求调用不在审批策略内的只读工具
- **THEN** 工具按 I5 流程正常执行，不产生审批记录或 `approval_required` 事件

#### Scenario: 审批记录持久化与重启可见（补充）
- **WHEN** 审批创建后服务重启
- **THEN** 待审批记录仍可查询且不会因重启而自动执行工具

### Requirement: 审批决策与恢复执行
系统 SHALL 提供决策接口，仅允许会话所属 principal 对未过期且 `pending` 的审批做一次 `approve` 或 `reject` 决策，并携带审批令牌/校验；批准后系统 SHALL 恢复执行待审批工具（或重新进入循环），返回续流 SSE（`delta`/工具事件/`done`/`error`）并保持同一会话 `seq` 顺序；拒绝时 MUST 不执行工具，把结构化拒绝结果作为工具结果回填并继续模型循环。

#### Scenario: 批准后恢复（正面）
- **WHEN** 合法 principal 批准未过期的待审批工具调用
- **THEN** 工具被执行（复用幂等键避免重复副作用），续流事件携带连续 `seq`，最终消息 `done` 且记录审批审计

#### Scenario: 拒绝后继续对话（正面）
- **WHEN** 合法 principal 拒绝待审批调用
- **THEN** 工具不执行，模型收到“调用被拒绝”的结构化工具结果并给出后续回答，不产生工具副作用

#### Scenario: 伪造/越权审批（对抗）
- **WHEN** 其他 principal、无令牌、伪造令牌或已过期/已决策的审批被再次提交
- **THEN** 系统按情况返回 `403`、`404` 或 `409 CONFLICT`（过期/已使用），不执行工具且不改变状态

#### Scenario: 重复提交同一决策（补充）
- **WHEN** 同一审批决策请求以相同幂等键重放
- **THEN** 返回幂等结果且工具最多执行一次；不同决策返回冲突

### Requirement: 审批超时与清理
系统 SHALL 为每个审批设置过期时间；过期的 `pending` 审批 MUST 不可再被批准（返回冲突/过期错误）并可被清理或标记为 `expired`；客户端查询待审批列表时只返回未过期项。

#### Scenario: 审批过期后批准（反面）
- **WHEN** 审批超过过期时间后客户端发送批准
- **THEN** 系统拒绝执行，返回明确过期/冲突错误，工具未被调用

#### Scenario: 过期清理不误删有效审批（补充）
- **WHEN** 清理任务运行且同时存在已过期与未过期审批
- **THEN** 仅过期项被标记/清理，未过期项仍可正常决策

### Requirement: 转人工暂停与恢复
系统 SHALL 支持将对话暂停并转交人工：所属 principal 显式请求或模型通过受控 `request_handoff` 工具发起转人工时，系统持久化 handoff 记录（会话、原因、状态 `pending/resolved/cancelled`），以 `handoff_required` 事件结束当前回合并把会话置为 `paused`；暂停期间普通新消息 MUST 返回 `409 CONFLICT`。具备操作员权限（配置化 `HANDOFF_OPERATOR_PRINCIPALS`）的 principal SHALL 可回复人工消息（以 `operator` 角色持久化并分配会话 `seq`），使 handoff 变为 `resolved` 且会话恢复 `active`；所属 principal 可取消待处理 handoff；handoff 状态变更 SHALL 审计、并发重复回复 MUST 仅一次成功。

#### Scenario: 请求转人工并暂停（正面）
- **WHEN** 所属用户在会话中发起转人工（或模型调用 `request_handoff` 工具）且当前无待处理 handoff
- **THEN** 系统持久化 `pending` 记录，发送 `handoff_required` 事件（含 `handoff_id`/原因）以 `done`（`finish_reason:"awaiting_human"`）结束本轮流，会话状态为 `paused`

#### Scenario: 暂停期间继续发消息（反面）
- **WHEN** 会话处于 `paused` 且 handoff 未解决时客户端发送新用户消息
- **THEN** 系统返回 `409 CONFLICT`，不调用模型、不写消息

#### Scenario: 无权限伪造操作员回复（对抗）
- **WHEN** 非操作员 principal 尝试回复 handoff，或非所属 principal 尝试取消/查看他人 handoff
- **THEN** 返回 `403 FORBIDDEN` 或 `404 NOT_FOUND`，handoff 与会话状态不变

#### Scenario: 操作员回复恢复与并发重复回复（补充）
- **WHEN** 合法操作员回复待处理 handoff（含并发重复提交）
- **THEN** 仅一次成功：追加 `operator` 消息并分配连续 `seq`，handoff 变 `resolved`，会话恢复 `active`，后续用户消息可继续对话并看到人工回复上下文；重复提交返回 `409` 或幂等结果，不产生重复消息

#### Scenario: 主人取消与重启保留（补充）
- **WHEN** 所属 principal 取消 pending handoff，或服务在 handoff pending 期间重启
- **THEN** 取消后状态 `cancelled` 且会话恢复 `active`；重启后 pending handoff 仍可查询/回复，会话保持暂停不丢失

### Requirement: 审批审计与恢复安全
系统 SHALL 记录审批创建、决策、执行结果的审计事件（操作者、时间、审批 ID、工具名、决策、脱敏参数摘要），并 SHALL 保证续跑时使用持久化的待执行调用内容而不是信任客户端重新提交的参数；审批与执行记录 MUST 在日志与错误中脱敏。

#### Scenario: 审计可追踪（补充）
- **WHEN** 审批从创建到批准/拒绝并完成执行
- **THEN** 审计记录包含完整状态迁移与执行结果，可通过 request id/审批 ID 关联日志

#### Scenario: 客户端篡改恢复参数（对抗）
- **WHEN** 客户端在批准请求中附带修改后的工具参数
- **THEN** 系统忽略或拒绝客户端参数，仅执行持久化审批记录中的原始调用参数

#### Scenario: 恢复时依赖不可用（反面）
- **WHEN** 批准后下游工具服务不可用或超时
- **THEN** 工具失败作为结构化结果回填（或统一错误事件），不重复执行审批/副作用，审批状态与消息状态正确落库
