# 测试指南与命令索引

> 阶段：开发 | 最后更新：2026-12-26 | 关联：[standards/testing-standards.md](standards/testing-standards.md)、[development.md](development.md)、[test-reports/README.md](test-reports/README.md)

规范性规则（分层、写法、对抗性反查清单、七维测试矩阵、数据与门禁）以 [testing-standards.md](standards/testing-standards.md) 为唯一权威；本文只给**当前可执行的命令、目录与报告入口**，不复述规则。

## 一、当前测试落点

| 层级 | 位置 | 说明 |
|---|---|---|
| Go 单元/服务测试 | `go/internal/**/..._test.go` | domain 纯单测；service 用 fake 端口；handler 走 `httptest` 完整链路 |
| 集成测试 | `go/test/integration/` | 真实 PostgreSQL 17（`TEST_DATABASE_URL`），每用例临时数据库、正式迁移与清理 |
| 架构门禁 | `go/test/architecture/` | `make arch-check` 校验目录落位与跨模块 import |
| 契约 fixtures | `contracts/*.json` | 错误码/SSE 契约由测试读取校验 |
| 真实进程冒烟 | `scripts/smoke/run-gateway-smoke.sh` + `make smoke` | 独立构建二进制、真实端口、真实 PostgreSQL 17 临时库与真实 OS 信号；当前覆盖 B1/B2/B3 基线，后续功能在同一脚本追加 |
| Python | `python/`（骨架） | 测试随 Python 能力（I5+）落地；当前尚无实现的测试命令 |
| 文档/规格 | `scripts/docs/check-docs.sh` + OpenSpec | `make docs-check`、`make validate-spec` |

## 二、命令索引

| 目的 | 命令 | 说明 |
|---|---|---|
| 快速 Go 测试 | `make test-go` | `go test -race -count=1 ./...`；缺 `TEST_DATABASE_URL` 时集成用例显式 skip，**不能当门禁** |
| 仅集成测试 | `make test-integration` | 缺少 `TEST_DATABASE_URL` 必须失败；只跑 `./test/integration` |
| 全量门禁测试 | `make test` | 缺少 `TEST_DATABASE_URL` 必须失败；`-race -count=1 ./...` |
| 真实进程冒烟 | `make smoke` | 需要 `TEST_DATABASE_URL` 与 `GATEWAY_DATABASE_URL`；详见本文“真实进程冒烟基线”与“CI 运行契约” |
| 静态检查 | `cd go && go vet ./...` | 与测试配合使用 |
| 架构门禁 | `make arch-check` | `go test -race -count=1 ./test/architecture` |
| 文档基线 | `make docs-check` | 相对链接、标准文件、契约 JSON |
| 规格校验 | `make validate-spec` | 校验活跃 OpenSpec change（`--strict`） |
| 身份鉴权集成用例 | `cd go && go test -race -count=1 ./test/integration -run 'TestGatewayIdentitySmoke'` | 需真实 PostgreSQL 17（见 [development.md](development.md) §4）；真实进程基线用 `make smoke` |

测试库准备与端口/环境变量见 [development.md](development.md) §5 与 [environment.md](environment.md) §3.2；`TEST_DATABASE_URL` 示例只使用占位符，不得在文档/日志写真实凭据。

## 三、测试数据与环境纪律

- 只用合成 fixtures；测试必须自清理，不连接开发库业务表，不依赖本机 `.env`；集成测试使用独立测试库/临时数据库。
- 并发/生命周期测试使用 `go test -race -count=1` 与同步原语；goroutine 泄漏使用 `goleak`（详见 [testing-standards.md](standards/testing-standards.md) §4、§7）。
- 缺失必需环境时显式失败（`make test`/`make test-integration`/`make smoke`）；`make test-go` 的 skip 不算通过证据。
- 日志/响应断言同时检查「不该出现的东西」：测试密钥、DSN、token、完整消息正文、PII 标记等。

## 四、报告与证据入口

- 模板：[templates/test-report.md](templates/test-report.md)（固定 11 章；规则见 [testing-standards.md](standards/testing-standards.md) §8.1）。
- 索引：[test-reports/README.md](test-reports/README.md)；现有报告：
  - [2026-12-21-add-im-foundation.md](test-reports/2026-12-21-add-im-foundation.md)
  - [2026-12-23-add-im-messaging.md](test-reports/2026-12-23-add-im-messaging.md)
  - [2026-12-26-add-im-capability-policy.md](test-reports/2026-12-26-add-im-capability-policy.md)
  - [2026-12-26-add-gateway-smoke.md](test-reports/2026-12-26-add-gateway-smoke.md)（真实进程冒烟基线）
- 证据日志位于 `docs/test-reports/evidence/`；报告与代码同一变更提交，归档后不覆盖修改，更正追加勘误。
- 缺陷/踩坑与逃逸 bug 回灌见 [bugs.md](bugs.md) 与 [development-loop.md](standards/development-loop.md)。

## 五、真实进程冒烟基线

- **入口**：`scripts/smoke/run-gateway-smoke.sh`（可执行，`set -euo pipefail`，英文注释与输出，不 `set -x`，自身不读 `.env`）。本地 `make smoke` 在 `.env` 存在时静默 `source` 后执行脚本；CI 直接调用脚本并传环境变量。
- **定位**：独立构建 `cmd/migrate`、`cmd/identityctl`、`cmd/gateway`，使用随机端口、随机签名密钥、随机临时库与真实 OS `SIGTERM`，验证已落地网关基线；与 Go 集成测试互补，**不替代**并发、故障注入、数据量、契约与迁移测试。
- **当前检查（40 项，稳定 ID）**：
  - `SETUP_*`：`SETUP_CONFIG`、`SETUP_BUILD`、`SETUP_DB_CREATE`、`SETUP_MIGRATE`、`SETUP_IDENTITY`、`SETUP_GATEWAY_START`。
  - `B1_*`：`B1_HEALTH_READY`、`B1_TOKEN_USER`、`B1_TOKEN_ADMIN`、`B1_TOKEN_MISSING_KEY`、`B1_TOKEN_UNKNOWN_ISSUER`、`B1_OPERATOR_TOKEN`。
  - `B2_*`：`B2_CONVERSATION_CREATE`、`B2_MESSAGE_SEND`、`B2_MESSAGE_REPLAY`、`B2_HISTORY_SINGLE`。
  - `B3_*`：`B3_POLICY_GET_NO_TOKEN`、`B3_POLICY_GET_NORMAL_SCOPE`、`B3_POLICY_GET_OPERATOR_WITHOUT_ADMIN`、`B3_POLICY_GET_ADMIN_BASELINE`、`B3_POLICY_UPDATE`、`B3_POLICY_GET_AFTER_UPDATE`、`B3_POLICY_STALE_VERSION`、`B3_POLICY_UNCHANGED`、`B3_POLICY_UNKNOWN_FIELD`、`B3_POLICY_OVERSIZE`、`B3_SEND_DENIED`、`B3_HISTORY_AFTER_DENY`。
  - `DB_*`：`DB_RESIDUE_MESSAGES`、`DB_RESIDUE_IDEMPOTENCY`、`DB_RESIDUE_SEQUENCE`、`DB_POLICY_VERSIONS`、`DB_POLICY_HEAD`、`DB_AUDIT`。
  - 生命周期：`LIFECYCLE_SIGTERM`、`LIFECYCLE_SERVER_STOPPED`、`LIFECYCLE_PORT_RELEASED`。
  - 安全：`SEC_LOG_REDACTION`、`SEC_ERROR_RESPONSES_REDACTED`。
  - 清理：`CLEANUP_DB_DROPPED`。
- **输出契约**：每项输出 `PASS <ID> <说明>` 或 `FAIL <ID> <说明>`；全部通过输出 `SMOKE PASSED` 且退出码 0，任一失败输出 `SMOKE FAILED` 且非零退出。失败说明只含状态码、版本号、计数等脱敏结构信息。
- **临时资源**：每次创建随机临时库 `cairn_smoke_<12hex>`（建库后授予 `cairn_runtime` `CONNECT`，迁移后授予 `public` schema `USAGE` 与 `schema_migrations` `SELECT`、撤销 `CREATE`；业务表权限由正式迁移授予）、0700 临时目录、0600 临时文件；`trap` 只停止自己记录的 gateway PID、`DROP DATABASE ... WITH (FORCE)` 并确认不存在、删除临时目录。
- **排障保留**：`SMOKE_KEEP_TMP=1` 仅在日志/错误响应脱敏扫描通过后保留 0700 目录，且只保留 `check-results.txt` 与 `gateway.log`；含令牌、API Key、连接串的文件在保留前删除。扫描失败或不满足保留条件时打印 `KEEP_TMP_SKIPPED` 并删除目录。
- **证据与报告**：本次基线运行见 [2026-12-26-add-gateway-smoke.md](test-reports/2026-12-26-add-gateway-smoke.md) 与 [evidence/2026-12-26-gateway-smoke.txt](test-reports/evidence/2026-12-26-gateway-smoke.txt)。
- **细节权威**：规格见 [openspec/specs/gateway-smoke/spec.md](../openspec/specs/gateway-smoke/spec.md)；归档 change 的 proposal、设计与检查扩展约定见 `openspec/changes/archive/2026-12-26-add-gateway-smoke/`。

## 六、CI 运行契约

| 项 | 要求 |
|---|---|
| `TEST_DATABASE_URL` | 必需；migrator/admin 角色连接，需能 `CREATE DATABASE` 与删除自己创建的临时库；用于建临时库、执行正式迁移与 `psql` 断言 |
| `GATEWAY_DATABASE_URL` | 必需；runtime 角色连接；脚本只取凭据/host/port，把库名替换为本次临时库；不得把迁移凭据交给 gateway 进程 |
| `APP_ENV` | 不得为 `prod`；为 `prod` 时脚本拒绝执行 |
| `SMOKE_KEEP_TMP` | 可选；设为 `1` 时按保留契约留下已脱敏日志目录供 CI 上传排障 |
| `cairn_runtime` 角色 | 必须已存在于目标 PostgreSQL 实例（初始化脚本 [01-create-runtime-role.sh](../deploy/docker/postgres/init/01-create-runtime-role.sh)）；缺失时脚本在启动前失败并提示该路径 |
| 工具 | `go`、`curl`、`psql`、`python3`、`ps`；不依赖 Docker 守护进程、compose 容器名或固定端口 |
| `.env` | CI 不提供 `.env`；脚本自身不读取 `.env`，只读环境变量 |
| 输出与退出码 | 稳定 `PASS`/`FAIL` 行与 `SMOKE PASSED`/`SMOKE FAILED`；全过 0、任一失败非零；不 `set -x`、不回显凭据 |

CI 接入时的环境变量占位符示例（本次不新增 workflow）：

```yaml
services:
  postgres:
    image: postgres:17.7@sha256:2006493727bd5277eece187319af1ef82b4cf82cf4fc1ed00da0775b646ac2a4
    env:
      POSTGRES_DB: cairn_gateway
      POSTGRES_USER: cairn_migrator
      POSTGRES_PASSWORD: ${{ secrets.CI_POSTGRES_PASSWORD }}
      POSTGRES_RUNTIME_PASSWORD: ${{ secrets.CI_POSTGRES_RUNTIME_PASSWORD }}
    volumes:
      - ./deploy/docker/postgres/init/01-create-runtime-role.sh:/docker-entrypoint-initdb.d/01-create-runtime-role.sh:ro
    ports: ["5432:5432"]
env:
  APP_ENV: test
  TEST_DATABASE_URL: postgres://cairn_migrator:<password>@127.0.0.1:5432/cairn_gateway?sslmode=disable
  GATEWAY_DATABASE_URL: postgres://cairn_runtime:<runtime-password>@127.0.0.1:5432/cairn_gateway?sslmode=disable
```

- 示例镜像与 [compose.yaml](../deploy/docker/compose.yaml) 同源（PostgreSQL 17.7 固定 digest），并通过挂载初始化脚本创建 `cairn_runtime` 角色；若 CI 不使用该挂载，必须预先在目标实例创建同名角色，否则脚本在启动前失败并提示初始化脚本路径。
- 示例只使用占位符；真实凭据由 CI secrets 注入，不得写入仓库、日志或证据。`POSTGRES_DB` 中的库只作为建库/连接入口，脚本不会读写该库的业务表。
- CI 运行后应检查退出码；失败时可上传 `SMOKE_KEEP_TMP=1` 保留目录中的 `gateway.log` 与 `check-results.txt`（已扫描脱敏）。
- 待 I5 `make verify` 落地后，`make smoke` 纳入 `make verify` 或 CI 同等门禁，并与 `make test` 使用相同的 PostgreSQL 17 环境契约。

## 七、新增功能如何扩展冒烟基线

任何新增或改变网关对外行为（HTTP、SSE、长连接、进程生命周期、启动配置）的 change——包括后续 B4 实时事件、B5 群组与成员、B6 消息动作与已读、B7 附件与语音信令及后续需求——MUST 在同一 `scripts/smoke/run-gateway-smoke.sh` 追加带稳定 ID 的检查，不得另起互不回归的冒烟脚本：

1. 先在该 change 的 `openspec/changes/<change>/` 说明冒烟场景与预期检查 ID。
2. 在脚本中追加独立小节（例如 `B4_*`），复用公共准备（临时库、迁移、`identityctl`、启动/停止）与现有 fixture 约定，不重复实现平台启动逻辑；只写已实现功能，未实现功能不得作为必过项。
3. 新场景只使用合成 fixture；若引入新的敏感标记（新密钥/令牌/主体/正文样式），同步加入脚本的脱敏扫描。
4. 在该 change 的 `tasks.md`「测试矩阵」与证据表、测试报告记录新增检查 ID 与 `make smoke` 真实输出。
5. 运行 `make smoke` 确认全过（含新增检查），把脱敏输出写入 `docs/test-reports/evidence/`；同步更新本文第五节检查清单与 [openspec/specs/gateway-smoke/spec.md](../openspec/specs/gateway-smoke/spec.md)（归档 change 的详细设计/任务在 `openspec/changes/archive/2026-12-26-add-gateway-smoke/`）。

## 八、门禁落地现状

- **当前可执行**：`make docs-check`、`make validate-spec`、`make arch-check`、`make test`、`make test-integration`、`make test-go`、`make smoke`、`go vet`。
- **规划中（未落地）**：`make check`、`make check-matrix`、`make check-tests`、`make check-report TEST_LOG=<log>`、`make verify`、`scripts/test-report-stats.sh`，随 I5 `add-tool-core` task 6.3 落地；落地前按规范人工核对并留证据，不得声称这些命令已运行。
- 覆盖率百分比、mutation 抽检与自动化报告核对在门禁落地后启用；当前报告中的统计来自真实测试日志人工核对并注明。
