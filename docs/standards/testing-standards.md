# 测试规范

本文件规定 cairn 的测试分层、写法、数据与门禁，是 `docs/testing.md`（I5 落地）的先行约束。关联：[test-matrix.md](test-matrix.md)、[development-loop.md](development-loop.md)、[adversarial-checklist.md](adversarial-checklist.md)、[architecture.md](../architecture.md) §7/§9。

## 1. 测试分层与归属

| 层 | 工具 | 测什么 | 放在哪 |
|---|---|---|---|
| 单元 | Go 标准库 `testing`；Python `pytest` | 纯领域规则、service 用例（fake 端口） | Go 同包 `*_test.go`；Python `tests/unit/` |
| 组合根 | 标准库 `testing` + `net.Listen`/`httptest` | 启动顺序、装配、结构检查、优雅关闭 | Go 同包单测；Python `tests/integration/` |
| 集成 | `httptest` / 临时 SQLite / Docker pgvector | 路由、中间件、状态码、repository SQL、迁移 | Go `go/test/integration/` 或同包；Python `tests/integration/` |
| 契约 | fixture JSON + 双方测试 | `docs/contracts.md` 的 code/HTTP/retryable/字段/SSE 事件名 | Go `go/test/contract/`；Python `tests/contract/` |
| 并发 | `go test -race -count=1`；多 goroutine/task | 竞态、幂等、限流、取消、关闭 | 对应包内 |
| 外部依赖 | fake + compose 集成 | LLM/mock、工具服务、pgvector | 单测一律 fake；真实服务只在集成/e2e |
| 迁移 | migration runner + schema 断言 | up/down/重复执行/回填/索引 | `go/migrations/<service>/` 对应测试 |
| 基准 | `go test -bench` / pytest benchmark | 性能敏感路径 | 按需，产物不入 CI |
| 冒烟/e2e | mock e2e 脚本/`make e2e` | 端到端业务流 | `tests/e2e/` 或 `scripts/` |

## 2. 通用写法

- 表驱动 + 子测试：Go 用 `[]struct{...}` + `t.Run`；Python 用 `@pytest.mark.parametrize`。失败只报具体子用例，新增用例只加一行。
- 断言：Go 用 `errors.Is`/字段/结构断言，Python 用明确 `assert`；不靠字符串比对错误消息（契约明确要求文案一致的除外，需注释说明）。
- 每个用例自己准备数据，不依赖执行顺序；先 `t.Fatalf`/异常处理准备工作失败，再业务断言。
- helper 约定 `newXxx(t)` / fixture：
  1. 标记 helper（Go `t.Helper()`）；
  2. 缺必需环境变量时显式跳过或失败，并在输出中可见；
  3. 建连接、执行 migration、从空状态开始；
  4. 注册清理（`t.Cleanup` / pytest fixture teardown），用例中途失败也能清。
- 测试代码注释、测试名与失败说明使用英文（见 [language-conventions.md](language-conventions.md)）。

## 3. 分层要点

- **domain**：纯规则单测，不启动服务、不连 DB、不读文件系统。
- **service**：用 fake 端口测试业务编排、错误映射、取消/超时、预算与幂等；被依赖的真实约束（唯一索引、事务回滚）用临时 SQLite 或测试库验证，不 mock 掉要测的东西。
- **repository/infrastructure**：SQL 只在 repository；用临时 SQLite 或 Docker pgvector；覆盖成功、无记录、约束冲突、context 取消、连接池关闭错误原样上抛。
- **handler / HTTP**：`httptest` 走完整路由与中间件链路（Go 用 `package xxx_test` 避免循环依赖）；断言两层：HTTP 状态码 + 响应 JSON 的 `code`/`retryable`/`request_id` 字段。
- **契约**：Python 与 Go 分别读取 `contracts/*.json`，校验错误码、HTTP 状态、retryable、错误体字段、SSE 事件名逐项一致；I4 兼容契约作为回归基线。
- **Python 异步/SSE**：用 fake clock/事件与脚本化 mock，不用真实 sleep 猜时序；`asyncio.CancelledError` 必须原样重抛并有测试。
- **取消与超时**：传已取消的 context / 触发 deadline，断言返回取消/超时错误且不返回业务数据、不重复副作用。

## 4. 断言「不该出现的东西」

除正向断言外，必须验证敏感与内部信息不泄漏：

- 成功响应不含密码哈希、密钥、token 明文、内部 ID 映射错误；
- 500/错误响应不含堆栈、SQL、连接串、完整 prompt、内部实现细节；
- 日志/指标/审计/SSE 事件不出现测试密钥、PII 标记、完整 prompt；
- 错误响应不泄露「资源是否存在」的越权侧信道（按契约统一 404/403 语义）。

## 5. 并发、故障与跨层时序

- 并发测试必须跑在 `go test -race -count=1` 下；用 channel/`WaitGroup`/屏障同步，不用 `sleep` 猜时序；失败可复现。
- goroutine 泄漏用 `goleak` 在 `TestMain` 或单个测试后检查；后台 worker、队列、limiter、SSE hub 都要有生命周期测试。
- 模拟依赖故障：关闭连接池、注入超时、让 fake 返回错误/阻塞、断开流；断言错误分类正确且无部分写入。
- 受控交错：fake 阻塞在 channel 上，测试手动放行，覆盖最坏顺序。
- 启动期断言：超时预算、端口、配置不变量在启动校验里拒绝越界组合。
- 数据量：分页/搜索/列表用合成数据构造大表（或 `EXPLAIN` 断言走索引），验证响应大小与深分页行为。
- 反 flaky：固定合成 fixtures、时区 UTC、耗时留容差、脚本化 mock、不依赖真实网络与真实 LLM（`RUN_REAL_LLM=1` 默认跳过并说明）。

## 6. 测试数据与环境

- 只用合成 fixtures，固定、可重复、自清理；真实模型 smoke 默认跳过。
- 需要外部服务（DB、pgvector）的测试：单跑 `go test`/`pytest` 在缺环境时显式 skip；`make test`/`make check` 缺失必需环境变量时**直接失败**并提示，不得假全绿。
- 测试使用独立库/临时文件/独立 schema，禁止连开发库；并行测试互不清理对方数据。
- migration 测试以正式迁移为准（`Up → Down 1 → Up`），不用 AutoMigrate 替代；验证版本表、约束、索引与幂等。

## 7. 覆盖率与门禁

- 每个包/模块必须有测试文件；不能有 0.0% 覆盖率；service 层（Python `services/` 与 Go `internal/*/service/`）覆盖率下限 70%（I5 起按 `make check-tests` 检查）。
- 覆盖率只是「有没有测到」的下限，不是质量结论；测试判别力看失败路径、故障注入、受控交错、review 三问与按需 mutation 抽检。
- 功能算完成必须同时满足：
  1. 测试文件存在（Go `*_test.go`、Python `tests/` 对应文件）；
  2. 包级门禁通过（`make check-tests`）；
  3. 测试矩阵可定位（`make check-matrix`，覆盖行写测试名/命令/tasks 编号，已开工变更的测试名真实存在）；
  4. 测试报告可核对：报告统计块只能由 `scripts/test-report-stats.sh <log>` 从真实测试日志生成，`make check-report TEST_LOG=<log>` 要求统计块逐字一致、日志里的用例都出现、报告里的测试名都存在。
- 提交前自检：`make verify`（矩阵 + 包级门禁，带 `TEST_LOG` 时核对报告）；全量审计 `make check-matrix ALL=1`。
- 用例编号与标注沿用 `docs/architecture.md` §8.1：`TC-<stage>-<capability>-<序号>`，测试代码标注 `Req` 与 `Type: positive|negative|adversarial|supplementary`。

（门禁脚本随 I5 的 `add-tool-core` 任务 6.3/6.7 落地；落地前按本规范人工执行。）
