# 测试规范

本文件是 cairn 测试与验证的唯一权威标准，覆盖测试分层、写法、对抗性反查、测试矩阵、测试数据与门禁；`docs/testing.md`（I5 落地）引用本文件，不再重复规则。关联：[development-loop.md](development-loop.md)、[architecture.md](../architecture.md) §7/§9。

## 1. 测试分层与归属

| 层 | 工具 | 测什么 | 放在哪 |
|---|---|---|---|
| 单元 | Go 标准库 `testing`；Python `pytest` | 纯领域规则、service 用例（fake 端口）、DTO/mapper 序列化与映射 | Go 同包 `*_test.go`；Python `tests/unit/` |
| 组合根 | 标准库 `testing` + `net.Listen`/`httptest` | 启动顺序、装配、结构检查、优雅关闭 | Go 同包单测；Python `tests/integration/` |
| 集成 | `httptest` / testcontainers PostgreSQL 17（pgvector + `pg_textsearch` + 中文分词）或 `TEST_DATABASE_URL` | 路由、中间件、状态码、repository SQL、迁移、索引/租约/向量代际 | Go `go/test/integration/` 或同包；Python `tests/integration/` |
| 契约 | fixture JSON + 双方测试（纯 Go 变更仍 MUST 跑 Go 契约测试） | `docs/contracts.md` 的 code/HTTP/retryable/字段/SSE 事件名 | Go `go/test/contract/`；Python `tests/contract/` |
| 并发 | `go test -race -count=1`；多 goroutine/task | 竞态、幂等、限流、取消、关闭 | 对应包内 |
| 外部依赖 | fake + compose 集成 | LLM/embedding/rerank/vision mock、工具服务、PostgreSQL、R2 内存 fake/S3 兼容 endpoint | 单测一律 fake；真实服务只在集成/e2e |
| 迁移 | migration runner + schema 断言 | up/down/重复执行/回填/索引 | `go/migrations/<service>/` 对应测试 |
| 基准 | `go test -bench` / pytest benchmark | 性能敏感路径 | 按需，产物不入 CI |
| 冒烟/e2e | mock e2e 脚本/`make e2e` | 端到端业务流 | `tests/e2e/` 或 `scripts/` |

## 2. 通用写法与断言

- 表驱动 + 子测试：Go 用 `[]struct{...}` + `t.Run`；Python 用 `@pytest.mark.parametrize`。失败只报具体子用例，新增用例只加一行。
- 断言：Go 用 `errors.Is`/字段/结构断言，Python 用明确 `assert`；不靠字符串比对错误消息（契约明确要求文案一致的除外，需注释说明）。除状态码与错误码外，还要断言「不该出现的东西」：
  - 成功响应不含密码哈希、密钥、token 明文、内部 ID 映射错误；
  - 500/错误响应不含堆栈、SQL、连接串、完整 prompt、内部实现细节；
  - 日志/指标/审计/SSE 事件不出现测试密钥、PII 标记、完整 prompt；
  - 错误响应不泄露「资源是否存在」的越权侧信道（按契约统一 404/403 语义）。
- 每个用例自己准备数据，不依赖执行顺序；先 `t.Fatalf`/异常处理准备工作失败，再业务断言。禁止包级共享可变 fixture；并行测试使用独立 schema 或数据命名空间，不得共享可变状态。
- helper 约定 `newXxx(t)` / fixture：
  1. 标记 helper（Go `t.Helper()`）；
  2. 缺必需环境变量时显式跳过或失败，并在输出中可见；
  3. 建连接、执行 migration、从空状态开始；
  4. 注册清理（`t.Cleanup` / pytest fixture teardown），用例中途失败也能清，并关闭连接池。
- 具体操作配方（测试库/schema 命名、清理与连接池写法）由 I5 的 `docs/testing.md` 提供，本规范不复制。
- 测试代码注释、测试名与失败说明使用英文（见 [language-conventions.md](language-conventions.md)）。

## 3. 分层要点

- **domain**：纯规则单测，不启动服务、不连 DB、不读文件系统。
- **service**：用 fake 端口测试业务编排、错误映射、取消/超时、预算与幂等；被依赖的真实约束（唯一索引、事务回滚、租约）用临时 PostgreSQL 17 测试库验证，不 mock 掉要测的东西。
- **repository/infrastructure**：SQL 只在 repository 且统一经 GORM v2（模型 CRUD 或同事务内参数化 `Raw`/`Exec`/`Clauses`）；用 testcontainers PostgreSQL 17（与 compose 同源自定义镜像）或 `TEST_DATABASE_URL`，覆盖成功、无记录、约束冲突（`23505`）、序列化失败/死锁（`40001`/`40P01`）、context 取消、连接池关闭错误原样上抛；所有业务 SQL 与迁移都走正式迁移，测试夹具/断言同走 GORM（迁移本身由 golang-migrate 执行）。
- **R2/任务/模型**：R2 测试默认内存 fake（同一 `aws-sdk-go-v2` 客户端可指向兼容 endpoint）；任务租约用真实 PostgreSQL 并发测试；模型测试默认确定性 mock，`APP_ENV=prod` 拒绝 mock。
- **DTO / mapper**：同包纯单测（`<resource>_dto_test.go` 或与被测源文件配对），表驱动断言请求/响应 JSON 字段名与类型符合契约、可选字段缺省与零值语义（指针区分）、nil/空切片输出 `[]`；响应 JSON 必须扫描并断言不出现密码哈希、内部 token 版本、凭据原文等非契约字段；只使用合成测试值，不依赖数据库或路由。
- **handler / HTTP**：`httptest` 走完整路由与中间件链路（Go 用 `package xxx_test` 避免循环依赖）；不得只绕过路由直接调用私有处理函数作为唯一覆盖。断言两层：HTTP 状态码 + 响应 JSON 的 `code`/`retryable`/`request_id` 字段；成功响应同时断言敏感/内部字段不出现，错误响应断言不含堆栈/SQL/内部原因；DTO 与 mapper 单测补齐字段映射和可选字段边界。
- **契约**：Python 与 Go 分别读取 `contracts/*.json`，校验错误码、HTTP 状态、retryable、错误体字段、SSE 事件名逐项一致；I4 兼容契约作为回归基线。即使当前变更只有纯 Go 一端，也 MUST 跑 `contracts/*.json` 的 Go 契约测试；对端尚未实现时不做跨语言一致性测试，但契约维度按 Go 契约测试覆盖，不得标「不适用」。
- **Python 异步/SSE**：用 fake clock/事件与脚本化 mock，不用真实 sleep 猜时序；`asyncio.CancelledError` 必须原样重抛并有测试。
- **取消与超时**：传已取消的 context / 触发 deadline，断言返回取消/超时错误且不返回业务数据、不重复副作用。

## 4. 并发、故障与跨层时序

- 并发测试必须跑在 `go test -race -count=1` 下；用 channel/`WaitGroup`/屏障同步，不用 `sleep` 猜时序；失败可复现。
- goroutine 泄漏用 `goleak` 在 `TestMain` 或单个测试后检查；后台 worker、队列、limiter、SSE hub 都要有生命周期测试。
- 模拟依赖故障：关闭连接池、注入超时、让 fake 返回错误/阻塞、断开流；断言错误分类正确且无部分写入。
- 受控交错：fake 阻塞在 channel 上，测试手动放行，覆盖最坏顺序。
- 启动期断言：超时预算、端口、配置不变量在启动校验里拒绝越界组合。
- 数据量：分页/搜索/列表用合成数据构造大表（或 `EXPLAIN` 断言走索引），验证响应大小与深分页行为。
- 反 flaky：固定合成 fixtures、时区 UTC、耗时留容差、脚本化 mock、不依赖真实网络与真实 LLM（`RUN_REAL_LLM=1` 默认跳过并说明）。测试目标是计数/行为而非延迟时，用即时 fake 隔离慢依赖，避免真实依赖延迟制造超时假失败；超时预算与延迟路径另开专门用例验证。

## 5. 对抗性反查清单

> 每个新功能或改接口前先过一遍。适用的项写进 OpenSpec `tasks.md` 的测试矩阵并带验证方式；不适用的写明原因，不要只在脑子里想「应该没问题」。正常路径只能证明「能用」，反面场景才能证明「不会坏」。动手前先回答第 6.1 节三问与第 6.3 节时序三问；答不上来的补测试或探针，补不了写「未验证 + 原因」。

### 5.1 并发与竞态

**要问的**

- 两个请求同时改同一资源的不同字段，后写的会不会覆盖先写的？
- 同一请求重复提交（双击、重试、消息重投、幂等键重放）会不会产生重复数据或重复副作用？
- 「先查再写」的两步之间数据被删/改/抢占，代码是否处理？
- 同一 `idempotency_key` 并发到达：是否只有一次真正执行，其余返回同一结果或冲突？
- 会话/任务/审批的 CAS/锁顺序是否一致，会不会死锁或重复释放？
- 后台 goroutine/task 是否会在请求结束后继续写已失效状态？
- SSE 多订阅/多请求是否共用可变状态导致串流或顺序错乱？
- 并发首访缓存/索引未命中会不会全部回源（击穿）？
- 并发搜索/翻页时 `items` 与 `total` 是否同一快照？

**怎么测**

- 两个 goroutine/task 同时发请求，循环 ≥ 50 轮；单轮不算数。
- 同一幂等键并发（50–100 并发），断言恰好一次副作用、其余结果一致。
- 用 `-race -count=1` 跑全部并发测试；用 channel/WaitGroup/屏障同步，不用 sleep 猜时序。
- 并发后检查数据库行数/状态、审计条数与 goroutine 泄漏（`goleak`/任务追踪）。

### 5.2 数据量

**要问的**

- 列表会不会全量返回？分页上限是否真的生效？深分页会不会拖垮？
- 查询走不走索引？N+1 是否存在？响应体是否有上限？
- 超大输入/文档/chunk/工具结果是否截断？截断后标记是否正确？
- 大量事件/消息/任务的历史读取是否按 `seq`/游标分页？是否限制窗口？
- 日志/指标/审计表是否无限增长？保留策略是否存在？

**怎么测**

- 合成大表（如 10 万行）跑 `EXPLAIN (ANALYZE, BUFFERS)` 断言索引命中和扫描行数。
- 断言分页响应大小、`items` 数量、游标边界（空页/越界/逆序）。
- 超大输入/结果截断断言长度上限与不可信标记。
- 队列满/积压上限：构造满载并断言拒绝策略（429/503/drop 计数）与无阻塞。

### 5.3 生命周期与恢复

**要问的**

- SIGTERM/SIGKILL、滚动发布、容器重启时在途请求、流、任务、数据连接会怎样？
- 后台 ticker/worker/清理器是否随进程退出？先停信号再 Wait 还是反了？
- 缓冲/内存增量在关闭时是否排空？排空时数据库挂了进程能否退出？
- 进程被 `kill -9` 后重启：未完成消息/任务/审批/租约如何恢复？会不会双跑或丢数据？
- migration up/down/重复执行/中途失败是否幂等可恢复？
- 后台任务恢复是否遵守最多执行次数？

**怎么测**

- 杀进程/容器（SIGTERM 与 SIGKILL 各一次）→ 重启 → 断言数据状态、恢复动作、无重复副作用。
- migration `Up → Down 1 → Up`、重复执行、失败注入后重试；dirty 状态与扩展/中文 `text_config` 校验；并发索引步骤按独立流程验证。
- `goleak` 断言关闭后无残留 goroutine；有超时的优雅关闭测试。
- 启动恢复扫描与租约过期的确定性用例（利用可注入 clock，不靠 sleep）。

### 5.4 权限与越权

**要问的**

- 同一 ID 换一个用户/tenant 访问是否被拒（IDOR/水平越权）？
- 普通用户能否访问管理接口、他人会话/审批/任务/文档/文件？
- 内部接口是否只能由网关/内部令牌访问？伪造 `X-Internal-Token`/principal/tenant 头是否被拒？
- 审批 token、验证 token 是否一次性、过期、归属校验、防篡改？
- 资源不存在与无权访问的返回是否一致，避免存在性侧信道？
- 401 与 403 的分界是否正确（认证失败 vs 已认证无权限）？依赖故障是否误报 401？

**怎么测**

- 每个受保护接口的表驱动越权矩阵：匿名/错误 token/过期 token/其他用户/管理员/伪造内部头。
- 审批双决策并发 CAS、过期与篡改 token 用例。
- 断言敏感资源不可见；错误响应不含内部存在性差异。

### 5.5 坏输入与注入

**要问的**

- 空值、超长、错误类型、缺字段、非法 JSON、超大 body、负数/0/超大 ID 是否返回契约错误？
- 路径穿越、符号链接、非白名单协议/主机、SSRF 内网/回环/元数据 IP 是否被拒？
- SQL 是否全部参数化？排序字段/表名是否白名单？
- 工具参数、模型输出、SSE 事件畸形/未知工具/重复工具/无限循环是否安全终止？
- prompt/文档注入、伪造引用、不可信数据标记是否生效？
- 4xx 与 5xx 是否误判？上游 4xx 不重试、5xx/超时按策略重试？

**怎么测**

- 表驱动覆盖每类坏输入，断言 HTTP 状态 + 契约 code + `retryable` + 错误体字段。
- 路径/URL 穿越用例（含编码绕过、重定向、IPv6、十进制 IP）；注入载荷用例。
- 畸形上游响应/流中断/慢流/乱序事件注入；断言终止、降级与不误重试。

### 5.6 异常故障与降级

**要问的**

- 数据库断开、连接池耗尽、上游超时/5xx/断流时返回什么？是否误判成业务错误？
- 工具/LLM/RAG 依赖不可用时是 fail-closed 还是降级？是否有明确策略与提示？
- 事务中途失败是否留下部分写入？跨表/跨服务双写不一致时谁补偿？
- 限流/过载是否返回 429/503 + `Retry-After`？队列满是否阻塞请求线程？
- `/ready` 是否反映关键依赖状态？启动失败是否 fail-fast？
- 是否把数据库故障误报成 404/403/401？

**怎么测**

- 主动关闭连接池、注入超时、让 fake 返回错误/阻塞、断开上游流。
- 断言错误类别、错误码、无部分写入、无 goroutine 泄漏。
- 受控交错：fake 在 channel/barrier 上阻塞，手动放行验证最坏顺序。
- 启动期断言：非法配置、超时预算越界、prod 闸门拒绝。

### 5.7 敏感信息与观测

**要问的**

- 日志、错误响应、指标、审计、SSE 事件、测试报告是否出现密钥/PII/完整 prompt/密码哈希/连接串？
- 日志字段与事件名是否遵循统一 snake_case 字段表？`req_id` 是否贯穿 Go/Python/toolservice？
- 是否记录可排查所需的 `error_code` 与 cause（只在内部日志）？
- 数据库日志/指标/span 是否泄露 SQL 文本、参数、文档正文、向量或高基数 `tenant_id`/文档 ID 标签？
- 上传/解析是否执行 MIME 嗅探、ZIP bomb/页数/像素限制、解析子进程隔离与不可信内容标记？
- 脱敏是否覆盖新增字段/新增外部调用？

**怎么测**

- 使用独特测试标记值（如 `TEST_SECRET_MARKER`），扫描日志/响应/指标/审计原文确认不出现。
- 按 `req_id` 聚合跨服务日志断言链路完整且并发不串号。
- 断言 500 响应不含堆栈/SQL/连接串，成功响应不含密码/密钥字段。

### 5.8 跨层时序

**要问的**

- 双写（DB + 事件/缓存/外部调用）谁先谁后？一个成功一个失败的最坏结果？
- 缓存回填与写操作并发时如何防止旧值覆盖新值？
- SSE 终态（done/error/cancelled）是否唯一，断流/心跳/空闲超时如何判定？
- 审批/长任务恢复时，状态机与持久化事件是否一致？
- 关闭顺序：先停什么、等什么、再关什么？顺序反了会怎样？

**怎么测**

- 故障注入（断依赖/杀进程）、受控交错（fake 阻塞放行）、启动期断言三类工具。
- 运行时探针：关停时在途请求完成、取消传播到上游、无重复副作用。
- 结论写入 `tasks.md` 跨层时序三问与矩阵对应行。

## 6. 测试矩阵与验收索引

### 6.1 动手前三问

任何新功能或改动，先回答：

1. **并发 100 个会怎样？** 同一资源被同时改、重复提交、检查与写入之间被插队，会不会丢数据、重复副作用或返回错状态？
2. **数据 10 万条会怎样？** 列表会不会全量返回、响应多大、查询走不走索引、分页参数是否生效？
3. **进程被 kill 会怎样？** `SIGTERM`/`SIGKILL`、滚动发布、容器重启时，在途请求、数据库连接、后台任务、SSE 流会不会丢或卡住？

三问中任何一个答不上来，就补测试或探针；补不了就在 `tasks.md` 写「未验证 + 原因」，不要默认通过。

### 6.2 七维测试矩阵

**位置**

- 每个变更的 `openspec/changes/<change>/tasks.md` 必须在最终验收节 `## N. 集成验收与对抗性反查` 下新增 `### 测试矩阵`。
- 不放 `design.md`/`proposal.md`：tasks 是执行与验收的唯一落点。
- 矩阵是 `###` 子节，不新增顶层编号，不影响现有 `N.M` 任务编号。
- 一个变更涉及多个接口/服务时仍用一张表；验证列写清接口、服务或任务编号。

**七个维度**

| 矩阵维度 | 覆盖内容 | 典型内容 |
|---|---|---|
| 正例 | 主路径、成功响应、幂等成功 | 正常请求、契约回归、状态机正向转换 |
| 反例 | 坏输入、非法状态、不存在 | 空值、超长、类型错误、400/401/403/404/409、非法状态 |
| 并发 | 竞态、重复提交、并发上限 | 丢更新、重复副作用、同一幂等键并发、并发流式请求 |
| 异常故障 | 依赖故障、超时、回滚、降级 | DB/工具/上游断开、超时、唯一键冲突、事务回滚、404 不误报 500 |
| 生命周期 | 启停、迁移、后台任务、恢复 | SIGTERM/SIGKILL、迁移 up/down、ticker/goroutine 退出、重启恢复 |
| 数据量 | 分页、大表、索引、响应大小 | 10 万行 `EXPLAIN`、深分页、N+1、响应体上限 |
| 安全 | 权限、注入、敏感信息 | IDOR/越权、坏 token、伪造身份、SQL/路径/prompt/文档注入、凭据与 PII 泄露 |

与 spec 四类 Scenario 的映射：spec 仍按「正面 / 反面 / 对抗 / 补充」写 Scenario；矩阵是验收索引，把验证落到具体测试名、命令或任务编号。四类 Scenario 中的对抗项通常落在「反例 / 并发 / 安全」，补充项落在「生命周期 / 数据量 / 异常故障」。

**标准模板**

```markdown
### 测试矩阵

> 每行对应 `specs/*/spec.md` 的 `#### Scenario:` 或具体测试；第三列写测试名、命令或 tasks 编号。
> 不适用必须写具体原因，不能写「无 / N/A / 待补」。

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | `TestXxxSuccess`；tasks N.1 |
| 反例 | 覆盖 | 非法输入/401/403/404 表驱动；tasks N.2 |
| 并发 | 覆盖 | `TestXxxConcurrent`（20 goroutine）；tasks N.3 |
| 异常故障 | 覆盖 | 关闭连接池/超时注入；tasks N.4 |
| 生命周期 | 覆盖 | `kill -TERM` 在途请求；tasks N.5 |
| 数据量 | 覆盖 | 10 万行 `EXPLAIN (ANALYZE, BUFFERS)`；tasks N.6 |
| 安全 | 覆盖 | 越权/坏 token/注入；tasks N.7 |
```

不适用示例：

```markdown
| 生命周期 | 不适用 | 本变更只新增只读查询，不涉及进程启动/关闭、后台任务或迁移 |
```

**状态规则**

- 维度名固定：`正例`、`反例`、`并发`、`异常故障`、`生命周期`、`数据量`、`安全`。
- 状态只能是 `覆盖` 或 `不适用`；`已覆盖`、`不适用：…`、空值都不合法。
- `覆盖`：验证列必须非空且包含可定位内容——测试名（Go `TestXxx` / Python `test_xxx`）、命令（`go test`/`pytest`/`make <target>`/`scripts/`）或 tasks 编号（`N.M`）。只写「已测试」「都覆盖了」不算。
- 已开工的变更（`tasks.md` 里至少有一个 `- [x]`）中，验证列提到的每个 `TestXxx`/`test_xxx` 必须在测试文件里真实存在；规划中的变更跳过存在性检查。
- `不适用`：验证列必须写具体原因（不能留空或只写一个字），例如「本变更只新增只读查询，无共享写状态」。
- 同一维度只能出现一行，防止一张表里塞两套结论。

### 6.3 跨层时序三问

单测与 `-race` 证明「逻辑对」，证明不了跨层事件的「顺序对」。凡涉及双写、缓存回填、超时预算、SSE 流式终态、审批恢复、任务调度、关闭顺序的变更，设计前必须回答：

1. **谁必须先于谁？** 如果反过来，最坏结果是什么？
2. **一个成功、一个失败会怎样？** 两个方向都要答（库成功消息失败 / 消息成功库失败）。
3. **两者之间进程被 kill 会留下什么状态？** 重启后由谁收拾？

结论写进 `tasks.md` 验收节；不适用的写具体原因。验证工具：故障注入、受控交错（fake 阻塞在 channel 上手动放行）、启动期预算断言。

## 7. 测试数据与环境

- 只用合成 fixtures，固定、可重复、自清理；真实模型 smoke 默认跳过。
- 需要外部服务（PostgreSQL 17 自定义镜像、Docker、测试库）的测试：单跑 `go test`/`pytest` 在缺环境时显式 skip；`make test`/`make check` 缺失必需环境或 `TEST_DATABASE_URL` 不可用时**直接失败**并提示，不得假全绿。数据库仓储/迁移用 testcontainers-go 启动与 compose 同源镜像，`TEST_DATABASE_URL` 可覆盖外部测试库。
- 测试使用独立库/临时文件/独立 schema，禁止连开发库；并行测试互不清理对方数据。
- migration 测试以正式 `golang-migrate` 迁移为准（`Up → Down 1 → Up`），不用 AutoMigrate 替代；验证 `schema_migrations`、约束、索引、扩展与中文 `text_config`、重复执行/幂等、失败注入不留下半套 schema、dirty 恢复。
- 数据库专项：`EXPLAIN (ANALYZE, BUFFERS)` 验证 BM25/HNSW/过滤查询命中；租户/状态过滤饥饿；`FOR UPDATE SKIP LOCKED` 并发租约与过期回收；混合 embedding 版本拒绝、维度变更 migration、影子重建续跑、切换门禁与回退、旧代际保留/GC。

## 8. 覆盖率、报告与门禁

- 每个包/模块必须有测试文件；不能有 0.0% 覆盖率；service 层（Python `services/` 与 Go `internal/*/service/`）覆盖率下限 70%（I5 起按 `make check-tests` 检查）。
- 覆盖率只是「有没有测到」的下限，不是质量结论；测试判别力看失败路径、故障注入、受控交错、review 三问与按需 mutation 抽检。
- 架构门禁：`make arch-check`（`go/test/architecture`）持续守护目录归属（拒绝 `gateway/**` 与 `transport/` 等泛名目录）、跨层/跨模块 import 方向（domain 仅标准库、platform 不 import modules/apps、`repository/model` 仅本模块 repository 导入、仅提供方 `adapter/` 可 import 另一模块 `domain`），无白名单/legacy 例外；新增或移动文件必须同时通过门禁并保持 [architecture.md](../architecture.md) §7.2 映射一致。
- 功能算完成必须同时满足：
  1. 测试文件存在（Go `*_test.go`、Python `tests/` 对应文件）；
  2. 包级门禁通过（`make check-tests`）；
  3. 测试矩阵可定位（`make check-matrix`，覆盖行写测试名/命令/tasks 编号，已开工变更的测试名真实存在）；
  4. 测试报告可核对：报告统计块只能由 `scripts/test-report-stats.sh <log>` 从真实测试日志生成，`make check-report TEST_LOG=<log>` 要求统计块逐字一致、日志里的用例都出现、报告里的测试名都存在。
- 目标门禁（随 I5 在 `make check` 中落地）：

```bash
make check-matrix          # 只查暂存区涉及的变更（默认）
make check-matrix ALL=1    # 查所有活动变更，阶段审计用
make check-tests           # 每个包有测试、无 0% 覆盖、service ≥ 70%
make check-report TEST_LOG=/tmp/full.log   # 报告统计块与日志一致、用例不漏、测试名存在
make verify                # 矩阵 + 包级测试门禁（给了 TEST_LOG 时再核对报告）
```

- 提交前自检：`make verify`（矩阵 + 包级门禁，带 `TEST_LOG` 时核对报告）；全量审计 `make check-matrix ALL=1`。
- 用例编号与标注沿用 `docs/architecture.md` §8.1：`TC-<stage>-<capability>-<序号>`，测试代码标注 `Req` 与 `Type: positive|negative|adversarial|supplementary`。

（测试门禁脚本随 I5 的 `add-tool-core` 任务 6.3/6.7 落地；落地前按本规范人工执行。矩阵缺失、维度不全、状态非法、原因为空、覆盖行没有可定位内容、测试名不存在时，检查必须失败并指出变更名与行号。）
