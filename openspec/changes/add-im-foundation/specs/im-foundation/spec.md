## Purpose

骨架草案：待 IM 总设计 Step 2 对应章节确认后细化；确认前不得进入实现。本能力定义 IM 首版共用的身份、访问与运行时地基，确保后续阶段在统一的主体模型、鉴权边界、错误与日志契约、迁移纪律上扩展。

## ADDED Requirements

### Requirement: 应用、主体与参与者身份模型

系统 SHALL 以显式类型区分 app、principal 与 participant，MUST NOT 使用魔法字符串（如 `awaiting_human`）或复用真实用户记录表达系统/Bot/人工参与者；每个受保护请求 MUST 由服务端解析并校验 principal 及其所属 app、角色与参与者身份，MUST NOT 信任请求体或客户端声明的身份字段。

#### Scenario: 合法 principal 访问成功

- **WHEN** 调用方携带有效凭据访问 IM 接口，且凭据对应的 app、principal 与参与者均为启用状态
- **THEN** 服务端解析出显式 principal 与 participant，业务处理只使用服务端解析结果，忽略请求体中的伪造身份字段

#### Scenario: 非法或越权身份被拒

- **WHEN** 请求缺失凭据、凭据无效/过期，或 principal 试图以不属于自己的 app/participant 身份访问资源
- **THEN** 服务端返回契约定义的 401/403 错误体，不执行任何写操作，且响应不泄露资源是否存在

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

- **WHEN** `APP_ENV=prod` 且存在任一不安全项：身份提供方仍为 mock、缺少必需密钥、使用已知弱密钥或示例密钥、启用调试输出
- **THEN** 进程启动失败并输出不含密钥的错误摘要，不进入监听状态

### Requirement: IM 纯 Go 契约与测试基线

IM 首版测试 MUST 以 Go 运行并读取 `contracts/*.json` 契约测试，MUST NOT 依赖 Python 进程；并发、幂等与数据库约束测试 MUST 使用真实 PostgreSQL 17 与正式迁移，并在 `go test -race -count=1` 下运行；测试用例 MUST 自备数据、禁止包级共享可变 fixture。对端尚未实现时不做跨语言一致性测试，但契约维度仍 MUST 按 Go 契约测试覆盖。

#### Scenario: 纯 Go 契约测试通过

- **WHEN** IM 测试读取 `contracts/*.json` 并对 IM 错误码、HTTP 状态、retryable 与错误体字段执行 Go 契约测试
- **THEN** 契约测试通过，且运行过程中不启动 Python 服务或依赖 Python 环境

#### Scenario: 迁移与数据库约束在真实 PostgreSQL 17 验证

- **WHEN** 集成测试对空库执行正式 migration 并验证约束、事务回滚与索引行为
- **THEN** 测试在 PostgreSQL 17 上通过，并且每个用例自行准备与清理数据，不依赖执行顺序
