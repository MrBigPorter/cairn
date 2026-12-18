## Purpose

补齐 Agent 核心闭环的观测、身份与质量证据：以 principal 透传和内部鉴权建立最小信任边界，以每回合步骤 trace、结构化日志与最小指标让失败可定位，以统一脱敏保护密钥与 PII，并以固定用例评测和 `make eval` 持续证明对话/工具/审批/取消等核心行为符合预期。

## ADDED Requirements

### Requirement: 最小身份透传与内部鉴权
系统 SHALL 仅信任网关传递的内部身份头（`X-Principal-Id`、`X-Tenant-Id`），外部请求的伪造头 MUST 被网关覆盖或拒绝；网关按配置的 API key 或测试 principal 映射认证，未认证请求返回 `401 UNAUTHORIZED`，越权访问他人会话/审批返回 `403 FORBIDDEN` 或 `404 NOT_FOUND`；Go↔Python 内部调用 SHALL 使用共享内部令牌并拒绝来自外部的内部头绕过。

#### Scenario: 合法认证与透传（正面）
- **WHEN** 客户端以有效凭据请求并创建会话发起对话
- **THEN** 网关解析 principal，下游 Python 与 toolservice 日志/审计携带同一 principal，会话归属正确

#### Scenario: 未认证或伪造头（对抗）
- **WHEN** 请求缺少凭据或外部请求自行携带 `X-Principal-Id`/`X-Tenant-Id`
- **THEN** 未认证返回 `401`；伪造头被覆盖或拒绝，不能访问/操作其他 principal 的会话与审批

#### Scenario: 内部接口被外部直连（对抗）
- **WHEN** 外部直接访问 Python 内部接口且缺少/错误内部令牌
- **THEN** 请求被拒绝（`401`/`403`），不产生对话或数据访问

#### Scenario: 会话归属访问（反面）
- **WHEN** principal A 查询或向 principal B 的会话发消息
- **THEN** 返回 `403`/`404`，不泄露会话内容与是否存在细节

### Requirement: 每回合步骤 Trace 与审计
系统 SHALL 为每个请求/回合生成可关联的 trace 记录（步骤：请求开始、上下文构建、LLM 调用、工具调用、审批、持久化、流结束），字段统一为 `ts/level/service/req_id/session_id/principal_id/event/step/status/duration_ms/error_code`（适用字段），并持久化关键步骤摘要；同一 `req_id` MUST 贯穿 Go 网关、Python 与 toolservice 日志。系统 SHALL 审计会话创建、消息完成/取消/错误、审批决策与工具调用。

#### Scenario: req_id 全链路串联（正面）
- **WHEN** 一轮包含工具调用与审批的对话完成
- **THEN** 通过同一 `req_id` 可在三个服务日志与持久化 trace/审计中按序找到各步骤及耗时

#### Scenario: 失败可定位（反面）
- **WHEN** 工具超时或上游失败导致回合错误
- **THEN** trace 记录失败步骤与错误码，不记录堆栈到客户端，日志中有足够上下文用于 runbook 定位

#### Scenario: 日志/审计脱敏（对抗）
- **WHEN** 输入、工具参数或工具结果包含测试密钥、密码、邮箱/手机号等敏感标记
- **THEN** 日志、审计与 trace 中不出现明文敏感值（仅摘要或掩码），自动化测试扫描通过

#### Scenario: 高并发日志关联（补充）
- **WHEN** 多个请求并发执行且交织输出日志
- **THEN** 每条日志仅携带自身请求上下文，不串号，按 `req_id` 聚合结果准确

### Requirement: 最小指标
系统 SHALL 暴露最小运行指标（至少请求计数、按状态/错误码计数、流式请求耗时/首事件耗时、工具调用计数与耗时、审批计数），以可抓取的 `/metrics`（Prometheus 文本格式或契约约定的简单文本）提供，且 MUST NOT 包含高基数敏感标签（principal 原始值、消息内容、prompt）。

#### Scenario: 指标记录成功/失败（正面）
- **WHEN** 执行若干成功、失败、取消请求与工具调用
- **THEN** `/metrics` 中对应计数器/直方图按预期增加，标签仅限低基数维度（service、route、status、error_code、tool_name）

#### Scenario: 指标不泄露敏感信息（对抗）
- **WHEN** 抓取 `/metrics`
- **THEN** 内容不含 API key、prompt、用户输入或 principal 明文

#### Scenario: 并发安全（补充）
- **WHEN** 并发请求同时更新指标并被抓取
- **THEN** 无数据竞争（`go test -race` 通过），计数不丢更新

### Requirement: PII 与输出最小检查
系统 SHALL 提供集中脱敏/最小输出检查能力，在日志、审计、错误响应、trace 中间件层生效；对明确的密钥格式（如 `sk-*`、Bearer token、测试 secret 标记）与常见 PII 模式进行掩码；当模型输出被检测为包含内部提示词或凭据模式时 SHOULD 阻断或掩码并记录安全事件。

#### Scenario: 凭据/PII 掩码（对抗）
- **WHEN** 用户输入或工具结果包含密钥/PII 标记并进入日志或错误响应
- **THEN** 对外响应与日志仅显示掩码形式（如 `***`），测试断言原文不出现

#### Scenario: 正常内容不被破坏（正面）
- **WHEN** 普通文本包含普通数字或短字符串
- **THEN** 脱敏规则不误伤业务内容，结果与输入一致

#### Scenario: 模型输出泄露内部提示（对抗）
- **WHEN** mock 模型输出被配置为复述系统提示或包含密钥模式
- **THEN** 输出检查记录安全事件并按配置掩码/阻断，不把敏感内容持久化为最终消息

### Requirement: 固定评测用例与命令
系统 SHALL 提供版本化的评测用例集（JSON/YAML，合成数据），覆盖普通回答、工具调用、多工具并发、部分失败、预算/畸形输出、审批暂停批准/拒绝、取消、PII 脱敏等核心场景，通过 `make eval` 以 mock LLM 确定性地运行并输出通过/失败报告；评测 MUST 接入 `make check` 且不依赖真实网络/密钥。

#### Scenario: 评测全部通过（正面）
- **WHEN** 在 mock 模式运行 `make eval`
- **THEN** 所有固定用例按断言（答案内容、工具调用次数/顺序、审批状态、错误码、脱敏）通过并输出汇总，退出码为 0

#### Scenario: 行为回归被检出（反面）
- **WHEN** 人为引入使某核心行为偏离预期的改动并运行评测
- **THEN** 对应用例失败并给出可定位差异，命令退出码非 0

#### Scenario: 评测数据安全（对抗）
- **WHEN** 检查评测用例与报告文件
- **THEN** 仅含合成数据与假密钥标记，不含真实 PII/密钥/外部网络依赖

#### Scenario: 确定性（补充）
- **WHEN** 连续多次运行同一评测
- **THEN** 结果一致，无时间/随机导致的 flaky
