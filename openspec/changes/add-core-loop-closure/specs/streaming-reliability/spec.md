## Purpose

提升跨 Go 网关与 Python Agent 的 SSE 流式链路可靠性：以 heartbeat、空闲超时、严格事件顺序与结束刷新避免代理或网络抖动导致的假死与截断，以下游断开取消与不重试原则防止重复生成或副作用，并定义上游截断与错误事件的统一行为，使客户端可判断流是否完整。

## ADDED Requirements

### Requirement: Heartbeat 与空闲超时
系统 SHALL 在 SSE 流空闲达到可配置间隔时发送 `heartbeat` 事件（带时间戳），并 SHOULD 在流持续空闲超过可配置上限时以 `UPSTREAM_TIMEOUT` 终止；heartbeat 与空闲计时 SHALL 可配置并可注入时钟/间隔以便测试。

#### Scenario: 长等待期间收到心跳（正面）
- **WHEN** 模型或工具在流开始后长时间没有增量输出但未超过空闲上限
- **THEN** 客户端定期收到 `heartbeat` 事件，连接保持，最终正常收到结果

#### Scenario: 空闲超时终止（反面）
- **WHEN** 上游持续无任何事件超过空闲超时上限
- **THEN** 系统终止流、发送 `error` 事件（`UPSTREAM_TIMEOUT`）并按生命周期落库，不无限挂起连接

#### Scenario: 心跳不泄露业务内容（对抗）
- **WHEN** heartbeat 事件被外部代理缓存或记录
- **THEN** 事件仅含时间戳等非敏感字段，不包含模型输出、prompt 或内部堆栈

#### Scenario: 心跳间隔边界（补充）
- **WHEN** 事件间隔恰好落在心跳间隔/超时阈值边界
- **THEN** 行为确定且测试可复现，不产生重复终态或竞态发送

### Requirement: 事件顺序、结束刷新与终态唯一
系统 SHALL 保证 SSE 事件带会话内单调 `seq`（或网关分配的流内单调序号，按契约固定其一），每个流 MUST 恰好有一个终态事件（`done` 或 `error`），终态发送后 MUST 立即 flush 并关闭流；MUST NOT 在终态后发送任何业务或提示事件。

#### Scenario: 事件顺序与顺序刷新（正面）
- **WHEN** 一轮对话产生 text/tool/heartbeat 事件并完成
- **THEN** 客户端按序收到事件，最后一个业务事件后恰好一个 `done`，网关不缓冲吞掉尾事件

#### Scenario: 终态后不追加事件（反面）
- **WHEN** 上游在发送 `done` 后仍写入多余数据或错误
- **THEN** 网关停止转发并关闭流，客户端不会看到终态后的业务事件

#### Scenario: 乱序/重复上游事件（对抗）
- **WHEN** 上游返回乱序、重复或带非法 `seq` 的事件
- **THEN** 网关/客户端按契约检测并忽略或终止为 `error`，不破坏本地 `seq` 顺序

#### Scenario: 客户端取消后不再发送（补充）
- **WHEN** 客户端在流中关闭连接
- **THEN** 写入失败被识别，网关停止生成/转发并取消上游，不重复尝试写流

### Requirement: 上游截断检测与流内错误
系统 SHALL 检测上游流在未收到终态前关闭、连接重置或畸形 SSE 帧的情况，并 MUST 根据是否已向客户端发送数据选择行为：尚未发送数据时返回适当 HTTP 错误码，已发送时发送 SSE `error` 终态并落库；流开始后 MUST NOT 自动重试上游。

#### Scenario: 上游中途断开（反面）
- **WHEN** Python 上游发送部分 delta 后连接被重置
- **THEN** 网关发送 SSE `error`（`UPSTREAM_UNAVAILABLE` 或契约定义码）、关闭流、消息以 `error` 落库，不重试上游

#### Scenario: 流开始前上游不可用（反面）
- **WHEN** 网关尚未向客户端发送流数据时上游连接失败
- **THEN** 返回 HTTP 502/504 + 统一错误 JSON（含 `request_id`、`retryable`），客户端可安全重试

#### Scenario: 截断帧/非法 UTF-8/超大事件（对抗）
- **WHEN** 上游发送不完整 SSE 帧、非法 UTF-8 或超大单事件
- **THEN** 系统安全终止为结构化错误，不崩溃、不内存无界增长、不把畸形内容写入消息正文

#### Scenario: 代理缓冲配置（补充）
- **WHEN** SSE 响应经过反向代理
- **THEN** 响应包含禁用缓冲的必要头（如 `Cache-Control: no-cache`、`X-Accel-Buffering: no`），测试断言请求头与逐事件 flush 行为

### Requirement: 客户端断开取消传播
系统 SHALL 在客户端断开或请求 deadline 到期时取消上游 Python 请求并传播取消到工具执行，释放并发槽位与数据库锁；取消 MUST 被视为正常生命周期事件（落库 `cancelled`），日志不得误报为内部错误。

#### Scenario: 断开的资源清理（补充）
- **WHEN** 客户端在工具并发执行期间断开连接
- **THEN** 上游请求被取消、工具任务停止、会话锁释放、后续请求可立即进入且没有泄漏的后台任务

#### Scenario: deadline 到期（反面）
- **WHEN** 请求携带的 `X-Deadline` 在流式期间到达
- **THEN** 系统以超时/取消终态结束流并落库，不继续调用模型或工具
