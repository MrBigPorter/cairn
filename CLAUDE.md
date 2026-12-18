# 项目约定（Claude Code 必须遵守）

本文件是 cairn 的强制操作规则；细节以 `docs/standards/` 下的标准为准。

## 语言

- 代码注释、docstring、TODO/FIXME 标注、测试名与 commit message（标题与正文）**全部使用英文**。
- 项目文档（`README.md`、`docs/`、OpenSpec 产物）使用简体中文；OpenSpec 结构标题与 SHALL/MUST 关键字保留英文。
- 详见 `docs/standards/language-conventions.md`。

## Python 工程约定

- 分层：`api → services → domain ← infrastructure`；domain 不 import FastAPI/httpx/pydantic 请求模型，不做 IO 或读环境变量；`create_app()` 显式构造注入，禁止 import 时读配置/连服务。
- 异步 I/O 全部带超时并受剩余 `deadline` 约束；`asyncio.CancelledError` 原样重抛；禁止事件循环里阻塞调用；后台任务必须被追踪并在关闭时取消等待。
- 错误用 `domain/errors.py` 的 `AppError` 层级在 adapter 翻译，`api/exception_handlers.py` 统一映射；禁止裸 `except` 吞错。
- 配置在 composition root 一次性加载为强类型对象并 fail-fast 校验；`APP_ENV=prod` 闸门在配置测试中覆盖。
- 使用 `ruff` 统一格式与 lint；公共接口写类型注解与英文 docstring。
- 详见 `docs/standards/python-engineering.md`。

## 规格先行

- 任何新功能/变更先在 `openspec/changes/<change>/` 更新 `proposal.md`、`specs/`、`design.md`、`tasks.md`，再写实现。
- 实现前先读 `docs/architecture.md`、`docs/contracts.md`、当前 change 的 `design.md` 与 `tasks.md`。
- 每个 change 的 `tasks.md` 必须在「集成验收与对抗性反查」下内联 `### 测试矩阵`，固定七行：正例、反例、并发、异常故障、生命周期、数据量、安全。
- 每行状态只能是「覆盖」或「不适用」：
  - 覆盖：验证列写具体测试名、命令或 tasks 编号，不能只写「已测试」；已开工变更（至少一个 `- [x]`）里的 `TestXxx` 必须真实存在。
  - 不适用：验证列写具体原因，不能留空或写「无」「N/A」「待补」。
- 动手前回答三问：并发 100 个会怎样？数据 10 万条会怎样？进程被 kill 会怎样？跨层副作用再答时序三问（谁先于谁、一个成功一个失败、中间被 kill 留下什么状态）。结论写入 `tasks.md`。
- 详见 `docs/standards/test-matrix.md` 与 `docs/standards/adversarial-checklist.md`（并发、数据量、生命周期、权限、坏输入、故障、敏感信息、跨层时序反查清单）。

## 完成定义（Definition of Done）

- 功能完成 = 代码 + 测试 + 测试矩阵 + 测试报告/证据，缺一件不算完成。
- 新增/修改功能必须同时新增或更新测试；新增包必须有测试（Go `*_test.go`、Python `tests/` 对应文件）。
- 禁止只写「已测试」：每条验收标准必须有可复跑的测试名、命令或证据（测试报告与 `tasks.md` 证据表）。
- 实现者与评审者不能是同一个上下文；评审使用 fresh 子代理，只给验收标准、diff 与风险表；finding 必须写成 `文件:行号 | 级别 | 触发条件 | 错误结果`。
- 逃逸到合并后的 bug 修完必须变成永久检查（新测试、门禁或清单项）。
- 详见 `docs/standards/development-loop.md`。

## 测试规则

- 分层：Python `tests/{unit,integration,contract,e2e,fakes}`；Go 同包单测 + `go/test/{integration,contract}`；依赖方向见 `docs/architecture.md` §7。
- 表驱动 + 子测试；helper `newXxx(t)` 负责 `t.Helper()`、缺环境跳过、准备/迁移、`t.Cleanup`。
- 被依赖的真实约束不能 mock（如唯一约束用临时 SQLite/测试库验证）；domain 单测不启动服务/DB；service 用 fake 端口；handler 用 `httptest` 走完整路由与中间件链路。
- 断言用 `errors.Is`/结构字段，不比字符串；除状态码与错误码外，还要断言「不该出现的东西」（无密码/密钥/堆栈/完整 prompt/内部细节）。
- 并发测试必须在 `go test -race -count=1` 下通过；用 channel/`WaitGroup`/屏障同步，不用 sleep 猜时序；goroutine 泄漏用 `goleak` 检查；Python 用 fake clock/确定性事件，避免真实网络与随机睡眠。
- 缺失必需测试环境时 `make check`/`make test` 必须失败而不是假绿；单跑 `go test` 时数据库用例可 skip，但需显式可见。
- 覆盖率不是质量结论：每包有测试、无 0% 覆盖、service ≥ 70% 只是下限；测试判别力靠失败路径用例、故障注入、受控交错与按需 mutation 抽检。
- 详见 `docs/standards/testing-standards.md`。

## Go 工程约定

- `cmd/<service>/main.go` 只管信号与退出码；装配、依赖构造与生命周期在 `internal/<service>` / composition root。
- `http.Server` 必须设置 `ReadHeaderTimeout`、`ReadTimeout`、`WriteTimeout`、`IdleTimeout`；优雅关闭使用新的 `context.Background()` 超时 ctx，并写清关闭顺序（停 ticker → 等在途 goroutine → 排空缓冲 → 关连接池）。
- 中间件顺序固定：recovery → request id/deadline → access log/metrics → body size limit → 鉴权/principal → 路由/service。
- 统一响应只有一个写入口，写入前检查响应是否已写出；handler 不直接构造错误响应体。
- 配置在 composition root 一次性加载为强类型并校验，用 `errors.Join` 一次报告全部非法项；不 import 时读环境变量、不放在包级可变单例里。
- SQL 只在 repository/infrastructure；参数化查询、显式列投影、驱动错误翻译为领域错误；所有方法接收 `ctx`。
- `.golangci.yml` 使用 standard 集；任何豁免必须限定路径与文本并写明原因，禁止全局关闭。
- 详见 `docs/standards/go-engineering.md`。

## 门禁与提交

- 提交前（脚本随 I5 落地）：`make check-matrix`、`make check-tests`、`make verify`；带报告改动时 `make check-report TEST_LOG=<log>`；全量 `make check` 与 `openspec validate <change> --strict`。
- `make check-matrix ALL=1` 用于阶段审计；测试报告统计块必须由 `scripts/test-report-stats.sh <log>` 从日志生成，不能手抄。
- 文档与规格用简体中文，代码注释与 commit message 用英文；文档随代码同一 change 更新，详见 `docs/architecture.md` §8。
- 提交前确认无密钥、真实 PII、未脱敏 prompt；示例与测试数据只用合成 fixtures。
- 提交前运行 `openspec validate <change-id> --strict`；归档前按 `docs/standards/development-loop.md` 确认证据与评审记录。
