# 测试指南与命令索引

> 阶段：开发 | 最后更新：2026-12-24 | 关联：[standards/testing-standards.md](standards/testing-standards.md)、[development.md](development.md)、[test-reports/README.md](test-reports/README.md)

规范性规则（分层、写法、对抗性反查清单、七维测试矩阵、数据与门禁）以 [testing-standards.md](standards/testing-standards.md) 为唯一权威；本文只给**当前可执行的命令、目录与报告入口**，不复述规则。

## 一、当前测试落点

| 层级 | 位置 | 说明 |
|---|---|---|
| Go 单元/服务测试 | `go/internal/**/..._test.go` | domain 纯单测；service 用 fake 端口；handler 走 `httptest` 完整链路 |
| 集成测试 | `go/test/integration/` | 真实 PostgreSQL 17（`TEST_DATABASE_URL`），每用例临时数据库、正式迁移与清理 |
| 架构门禁 | `go/test/architecture/` | `make arch-check` 校验目录落位与跨模块 import |
| 契约 fixtures | `contracts/*.json` | 错误码/SSE 契约由测试读取校验 |
| Python | `python/`（骨架） | 测试随 Python 能力（I5+）落地；当前尚无实现的测试命令 |
| 文档/规格 | `scripts/docs/check-docs.sh` + OpenSpec | `make docs-check`、`make validate-spec` |

## 二、命令索引

| 目的 | 命令 | 说明 |
|---|---|---|
| 快速 Go 测试 | `make test-go` | `go test -race -count=1 ./...`；缺 `TEST_DATABASE_URL` 时集成用例显式 skip，**不能当门禁** |
| 仅集成测试 | `make test-integration` | 缺少 `TEST_DATABASE_URL` 必须失败；只跑 `./test/integration` |
| 全量门禁测试 | `make test` | 缺少 `TEST_DATABASE_URL` 必须失败；`-race -count=1 ./...` |
| 静态检查 | `cd go && go vet ./...` | 与测试配合使用 |
| 架构门禁 | `make arch-check` | `go test -race -count=1 ./test/architecture` |
| 文档基线 | `make docs-check` | 相对链接、标准文件、契约 JSON |
| 规格校验 | `make validate-spec` | 校验活跃 OpenSpec change（`--strict`） |
| 身份鉴权冒烟 | `cd go && go test -race -count=1 ./test/integration -run 'TestGatewayIdentitySmoke'` | 需真实 PostgreSQL 17（见 [development.md](development.md) §4） |

测试库准备与端口/环境变量见 [development.md](development.md) §5 与 [environment.md](environment.md) §3.2；`TEST_DATABASE_URL` 示例只使用占位符，不得在文档/日志写真实凭据。

## 三、测试数据与环境纪律

- 只用合成 fixtures；测试必须自清理，不连接开发库业务表，不依赖本机 `.env`；集成测试使用独立测试库/临时数据库。
- 并发/生命周期测试使用 `go test -race -count=1` 与同步原语；goroutine 泄漏使用 `goleak`（详见 [testing-standards.md](standards/testing-standards.md) §4、§7）。
- 缺失必需环境时显式失败（`make test`/`make test-integration`）；`make test-go` 的 skip 不算通过证据。
- 日志/响应断言同时检查「不该出现的东西」：测试密钥、DSN、token、完整消息正文、PII 标记等。

## 四、报告与证据入口

- 模板：[templates/test-report.md](templates/test-report.md)（固定 11 章；规则见 [testing-standards.md](standards/testing-standards.md) §8.1）。
- 索引：[test-reports/README.md](test-reports/README.md)；现有报告：
  - [2026-12-21-add-im-foundation.md](test-reports/2026-12-21-add-im-foundation.md)
  - [2026-12-23-add-im-messaging.md](test-reports/2026-12-23-add-im-messaging.md)
- 证据日志位于 `docs/test-reports/evidence/`；报告与代码同一变更提交，归档后不覆盖修改，更正追加勘误。
- 缺陷/踩坑与逃逸 bug 回灌见 [bugs.md](bugs.md) 与 [development-loop.md](standards/development-loop.md)。

## 五、门禁落地现状

- **当前可执行**：`make docs-check`、`make validate-spec`、`make arch-check`、`make test`、`make test-integration`、`make test-go`、`go vet`。
- **规划中（未落地）**：`make check`、`make check-matrix`、`make check-tests`、`make check-report TEST_LOG=<log>`、`make verify`、`scripts/test-report-stats.sh`，随 I5 `add-tool-core` task 6.3 落地；落地前按规范人工核对并留证据，不得声称这些命令已运行。
- 覆盖率百分比、mutation 抽检与自动化报告核对在门禁落地后启用；当前报告中的统计来自真实测试日志人工核对并注明。
