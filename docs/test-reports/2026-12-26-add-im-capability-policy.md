# 测试报告：add-im-capability-policy（IM B3 能力策略与配置，2026-12-26 全量运行）

> 本报告只记录 2026-12-26 这一次全量自动化运行；第 5–7 节与第 9 节的所有 PASS/FAIL 结论只来自本次 verbose 日志 [2026-12-26-add-im-capability-policy-go-test-verbose.txt](evidence/2026-12-26-add-im-capability-policy-go-test-verbose.txt)。覆盖率实测来自同一工作区、同一环境追加运行的覆盖率命令与聚合 profile（§5.6 与 [覆盖率证据](evidence/2026-12-26-add-im-capability-policy-coverage.txt)），不改变上述 PASS/FAIL 结论。没有日志支撑的手工操作不写成 PASS，统一按「未验证 + 原因」记录。报告结构与字段遵循 [testing-standards.md](../standards/testing-standards.md) §8.1 与 [test-report 模板](../templates/test-report.md)。

> **共享冒烟补充（2026-12-26）**：共享真实进程冒烟基线 `add-gateway-smoke` 另行运行 `make smoke`（真实二进制、随机端口、独立 PostgreSQL 17 临时库与真实 OS `SIGTERM`），证据见 [evidence/2026-12-26-gateway-smoke.txt](evidence/2026-12-26-gateway-smoke.txt) 与 [2026-12-26-add-gateway-smoke.md](2026-12-26-add-gateway-smoke.md)。该独立运行不改变本报告基于本文 Go verbose 日志的 PASS/FAIL 结论，只用于验证真实 OS `SIGTERM` 退出码/端口释放与 B1/B2/B3 进程级全链路。

## 1. 基本信息

| 项 | 值 |
|---|---|
| 变更 / OpenSpec change | `add-im-capability-policy`（capability `im-capability-policy`） |
| 阶段 / 风险档位 | IM B3 / L2（迁移、事务/并发/审计、权限与租户隔离、最小权限） |
| 运行日期 | 2026-12-26 02:22:44–02:23:15（本机时间 PST，wall 31s） |
| 代码基线 | 工作区 HEAD `655d14b`（`chore(go): archive pending Go changes and harden runtime fixes`）+ 本次未提交的 B3 实现/测试/文档改动；`go/`、`contracts/`、`go/migrations/`、`openspec/`、`docs/` 的 B3 改动尚未提交 |
| 仓库 / 分支 | `cairn` / `docs/im-identity-normalization` |
| 执行人 | AI（Claude Code） |
| 独立评审 | 2026-12-26 fresh reviewer（AI），审查最终工作区 diff、验收标准与风险表：0 Critical / 1 Important / 6 Minor；Important 与 6 条 Minor 均已修复并回归（见 §8.2），无阻塞项、无逃逸 bug |
| 结果摘要 | 本次全量 37 包（31 `ok` + 6 `no test files`）、486 顶层测试（478 唯一名）/1769 RUN、0 FAIL、0 SKIP，exit 0；Requirement 8/8、Scenario 25/25 有验收用例；8.1–8.3 完成；2026-12-26 用户确认 `[人写]` 3.1/4.1/5.1/5.2/5.3 完成状态、2.1/2.2 人工复审、1.1–1.4 与 8.4 并归档（全部 35/35 任务勾选，`[人写]` 标记保留） |
| 归档 | 已归档至 `openspec/changes/archive/2026-12-26-add-im-capability-policy/`；主 spec 为 `openspec/specs/im-capability-policy/spec.md`（8 个 Requirement / 25 个 Scenario，`openspec validate im-capability-policy --type spec` valid） |
| 覆盖率实测 | 全仓语句覆盖率 90.3%（3831/4244 statements，`-race -count=1 -covermode=atomic`，`-coverpkg=./internal/...,./migrations/...`）；B3 关键文件与未覆盖路径见 §5.6；证据 [2026-12-26-add-im-capability-policy-coverage.txt](evidence/2026-12-26-add-im-capability-policy-coverage.txt) |
| 共享真实进程冒烟（独立运行） | `add-gateway-smoke` 的 `make smoke` 40/40 PASS、`SMOKE PASSED` exit 0：真实 OS `SIGTERM` 退出码 0、`server_stopped`、端口拒绝连接、临时库已删除；B1/B2/B3 全链路进程级验证通过；证据见 [evidence/2026-12-26-gateway-smoke.txt](evidence/2026-12-26-gateway-smoke.txt) 与 [2026-12-26-add-gateway-smoke.md](2026-12-26-add-gateway-smoke.md)（不改变本报告全量 Go 运行结论） |

## 2. 测试范围与依据

- **需求 / 验收标准**：[spec.md](../../openspec/specs/im-capability-policy/spec.md) 的 8 个 Requirement / 25 个 Scenario——能力策略判定模型、基线版本与判定结果、策略版本化与并发更新、策略变更审计、策略管理授权与租户隔离、策略输入校验、能力判定端口与消息发送接入、会话创建与后续能力接入。
- **设计 / 任务**：[proposal.md](../../openspec/changes/archive/2026-12-26-add-im-capability-policy/proposal.md)、[design.md](../../openspec/changes/archive/2026-12-26-add-im-capability-policy/design.md)、[tasks.md](../../openspec/changes/archive/2026-12-26-add-im-capability-policy/tasks.md)（第 7 节测试任务与测试矩阵、证据表）。
- **测试范围**：两条管理 HTTP 路由（`GET/PUT /v1/im/capability-policy`）、domain 策略快照校验/规范化哈希/判定核心、策略仓储事务与行锁（基线 v0、版本推进、head 指针）、`CapabilityPolicyService`（判定/读取/更新/审计同事务）、`ScopePolicyAdminAuthorizer`/`DenyAllPolicyAdminAuthorizer`、`audit_events` 仓储与 `PolicyAuditAdapter`、identity `im_admin` scope 与迁移 `0004`–`0006`、消息发送与会话创建接入、网关 `app.BuildServerOptions` 真实策略装配、契约 `contracts/im-capability-policy.json`。
- **不在本次范围**：B4 durable outbox/实时推送、B5 群组生命周期、B6 已读/消息动作、B7 语音入口与附件（B3 只保证 `im.voice.call` 判定语义可拒绝，不生成通话记录或信令事件）、Python/AI 服务、生产部署、长时间容量压测与人工渗透测试。
- **依据文档**：[testing-standards.md](../standards/testing-standards.md)、[development-loop.md](../standards/development-loop.md)、[go-engineering.md](../standards/go-engineering.md)、[architecture.md](../architecture.md) §8.1、[contracts.md](../contracts.md)、[database.md](../database.md)、[api.md](../api.md)、[bugs.md](../bugs.md)。
- **脱敏声明**：本报告与附件不包含真实 API Key、令牌、签名密钥、数据库密码、连接串、策略快照原文或请求体原文；测试只使用合成 fixture 与测试 marker，不连接开发库业务表，不打印 `.env`/`.env.prod` 内容。

## 3. 测试计划摘要

按 [tasks.md](../../openspec/changes/archive/2026-12-26-add-im-capability-policy/tasks.md) 第 7 节与 design 测试计划执行：

1. **正面**：domain 精确度 3/2/1/0 全序、主体约束前置、未匹配显式默认、同精确度 DENY 优先、未知 feature 拒绝、基线 v0（含 `im.voice.call` 默认 DENY）、快照规范化 JSON + SHA-256；service 判定/读取/更新与基线确保、审计同事务；handler GET/PUT 严格 JSON 与响应形状；消息/会话创建接入传参；契约枚举/限制/路由/错误码对齐。
2. **反面**：非法快照（schema/feature 集合/枚举/空主体/重复规则/超 20 规则/超 64 KiB/未知或 `null` 字段）、`expected_version` 失配 409、无变化 400、未授权 403、仅 `OPERATOR` 或普通 `im` token 403、策略拒绝 403 无副作用、技术故障 503、损坏快照 fail closed、超 1 MiB 请求体 413、跨 app 管理拒绝。
3. **对抗**：真实 PostgreSQL 17 多实例并发创建基线（仅 1 条 v0）、100 并发同 `expected_version` 更新仅 1 成功且版本连续/审计一一对应、更新与判定并发不混用版本、更新与判定无死锁、策略拒绝并发发送无残留、10 万版本当前读取 `EXPLAIN (ANALYZE, BUFFERS)` 命中 `(app_id,version)` 路径无历史扫描、跨 app 隔离、客户端伪造 app/身份字段被忽略、SQL 注入参数化、日志/响应/错误/审计脱敏 marker 扫描、`goleak`。
4. **补充**：迁移 0004–0006 up/down/再 up、失败注入、dirty 恢复、最小权限、`im_admin` down 清理策略、`im_admin` 必须配 `im`；策略/发送关闭在途回滚与取消/超时；缺 `TEST_DATABASE_URL` 单跑 skip 与 `make test` 显式失败；`-race -count=1` 全量回归与 fresh 独立评审。

- **测试分层**：domain 表驱动纯单测；service fake 端口单测；repository/迁移/并发/故障/数据量/安全用临时 PostgreSQL 17 集成测试；handler 用 `httptest` 完整链路；`test/contract` 读取 `contracts/im-capability-policy.json`；`test/architecture` 与 `apps/gateway/app` 验证装配和依赖规则。
- **未执行项**：覆盖率阈值门禁（实测值见 §5.6）、分支覆盖率、mutation 变异测试、`make verify`/`make check`/`make check-matrix`/`make check-tests`/`make check-report` 与 `scripts/test-report-stats.sh`（随 I5 task 6.3 未落地）、容器级 `SIGKILL`/断电/备份恢复、长稳压测、人工渗透；逐项原因见 §5.5。真实 OS `SIGTERM` 进程退出码与端口释放已由共享冒烟基线独立运行验证（见 §5.5）。

## 4. 环境与配置

| 项 | 值 |
|---|---|
| 操作系统 / 架构 | macOS（Darwin 25.6.0），arm64 |
| Go / Python | Go 1.27.4；本变更不涉及 Python |
| 数据库 | 与 compose 同源的 PostgreSQL 17.7（Debian 17.7-3.pgdg13+1）；通过环境变量提供临时测试库连接，报告不记录连接串与口令 |
| 测试库 / 迁移版本 | 每个集成用例创建随机命名临时数据库并执行全部迁移（含 `0004_audit_events_baseline`、`0005_im_capability_policy_baseline`、`0006_identity_admin_scope`），在 `t.Cleanup` 中 `DROP DATABASE ... WITH (FORCE)`；不读写开发库业务表 |
| 身份配置 | 测试内构造合成 `requestcontext.Identity`/JWT/API Key；网关测试使用合成强配置，不读取密钥值到报告 |
| 外部依赖 | 不启用 AI/Python；DB 不可用、审计失败、超时/取消与关闭在途通过注入端口/取消上下文/关闭流程验证 |
| 全量命令 | `cd go && TEST_DATABASE_URL=... GATEWAY_DATABASE_URL=... go test -race -count=1 -v ./...`（连接串由环境变量注入，不写入报告与日志） |
| 覆盖率命令 | `cd go && TEST_DATABASE_URL=... GATEWAY_DATABASE_URL=... go test -race -count=1 -covermode=atomic -coverprofile=/tmp/cairn-b3-cover.out -coverpkg=./internal/...,./migrations/... ./...`（连接串由环境变量注入，不写入报告与日志） |
| 证据日志 | [evidence/2026-12-26-add-im-capability-policy-go-test-verbose.txt](evidence/2026-12-26-add-im-capability-policy-go-test-verbose.txt)（约 295 KB，本次完整 verbose 日志）；统计输出 [evidence/2026-12-26-add-im-capability-policy-stats.md](evidence/2026-12-26-add-im-capability-policy-stats.md)；覆盖率证据 [evidence/2026-12-26-add-im-capability-policy-coverage.txt](evidence/2026-12-26-add-im-capability-policy-coverage.txt)；共享真实进程冒烟证据 [evidence/2026-12-26-gateway-smoke.txt](evidence/2026-12-26-gateway-smoke.txt)（独立运行，见 [2026-12-26-add-gateway-smoke.md](2026-12-26-add-gateway-smoke.md)） |

## 5. 执行结果

### 5.1 运行信息与复现

- 命令：`cd go && TEST_DATABASE_URL=... GATEWAY_DATABASE_URL=... go test -race -count=1 -v ./...`
- 退出码：`0`
- 运行时间：2026-12-26 02:22:44–02:23:15（本机时间 PST，wall 31s）；`test/integration` 耗时 21.936s，为最慢包
- 完整 verbose 日志：[evidence/2026-12-26-add-im-capability-policy-go-test-verbose.txt](evidence/2026-12-26-add-im-capability-policy-go-test-verbose.txt)
- 统计口径：本次统计块按 [testing-standards.md](../standards/testing-standards.md) §8 与 B2 报告相同口径，从上述真实 verbose 日志生成并核对（人工同口径统计）；Cairn 的 `scripts/test-report-stats.sh` 与 `make check-report` 随 I5 task 6.3 尚未落地，脚本输出留存于 [evidence/2026-12-26-add-im-capability-policy-stats.md](evidence/2026-12-26-add-im-capability-policy-stats.md)。顶层测试 + 子测试 = 合计 RUN（486 + 1283 = 1769）；PASS 计数按顶层与一级子测试行（0/4 空格缩进）口径为 1762，与 RUN 的差值为 7 个二层嵌套 PASS 行（与 B2 同口径），无 FAIL/SKIP。

### 5.2 结果总览

<!-- stats:begin -->
| 口径 | 数量 |
|---|---:|
| 顶层测试 | 486 |
| 子测试 | 1283 |
| 合计 RUN | 1769 |
| PASS | 1762 |
| FAIL | 0 |
| SKIP | 0 |

| 包 | 顶层用例 | 结果 |
|---|---:|---|
| `github.com/MrBigPorter/cairn/go/cmd/gateway` | 0 | no test files |
| `github.com/MrBigPorter/cairn/go/cmd/identityctl` | 0 | no test files |
| `github.com/MrBigPorter/cairn/go/cmd/migrate` | 0 | no test files |
| `github.com/MrBigPorter/cairn/go/internal/apps/gateway/app` | 14 | ok |
| `github.com/MrBigPorter/cairn/go/internal/apps/gateway/router` | 11 | ok |
| `github.com/MrBigPorter/cairn/go/internal/apps/identityctl/app` | 6 | ok |
| `github.com/MrBigPorter/cairn/go/internal/apps/migrate/app` | 1 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/audit/adapter` | 6 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/audit/repository` | 2 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/audit/repository/model` | 0 | no test files |
| `github.com/MrBigPorter/cairn/go/internal/modules/identity/domain` | 21 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/identity/handler` | 25 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/identity/repository` | 12 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/identity/repository/model` | 0 | no test files |
| `github.com/MrBigPorter/cairn/go/internal/modules/identity/service` | 27 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/identity/token` | 5 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/im/adapter` | 4 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/im/domain` | 31 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/im/handler` | 44 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/im/repository` | 16 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model` | 0 | no test files |
| `github.com/MrBigPorter/cairn/go/internal/modules/im/service` | 60 | ok |
| `github.com/MrBigPorter/cairn/go/internal/platform/apperror` | 5 | ok |
| `github.com/MrBigPorter/cairn/go/internal/platform/config` | 26 | ok |
| `github.com/MrBigPorter/cairn/go/internal/platform/database` | 23 | ok |
| `github.com/MrBigPorter/cairn/go/internal/platform/httpx` | 8 | ok |
| `github.com/MrBigPorter/cairn/go/internal/platform/logging` | 5 | ok |
| `github.com/MrBigPorter/cairn/go/internal/platform/middleware` | 26 | ok |
| `github.com/MrBigPorter/cairn/go/internal/platform/redaction` | 2 | ok |
| `github.com/MrBigPorter/cairn/go/internal/platform/requestcontext` | 2 | ok |
| `github.com/MrBigPorter/cairn/go/internal/platform/requestid` | 2 | ok |
| `github.com/MrBigPorter/cairn/go/internal/platform/response` | 6 | ok |
| `github.com/MrBigPorter/cairn/go/internal/platform/version` | 1 | ok |
| `github.com/MrBigPorter/cairn/go/migrations/gateway` | 2 | ok |
| `github.com/MrBigPorter/cairn/go/test/architecture` | 6 | ok |
| `github.com/MrBigPorter/cairn/go/test/contract` | 6 | ok |
| `github.com/MrBigPorter/cairn/go/test/integration` | 81 | ok |
<!-- stats:end -->

### 5.3 失败项

本次全量 0 FAIL / 0 SKIP，无失败日志原文可记录。评审发现 1 条 Important 与 6 条 Minor 均已修复并回归，见 §8.2；未执行/未采集项见 §5.5，均不属于本次测试失败。

### 5.4 门禁与静态检查

以下检查在本次工作区执行（2026-12-26 02:26:46 PST，HEAD `655d14b` + 未提交 B3 改动），命令与关键输出见 [evidence/2026-12-26-add-im-capability-policy-gates.txt](evidence/2026-12-26-add-im-capability-policy-gates.txt)：

| 检查 | 命令 | 结果 |
|---|---|---|
| 格式 | `gofmt -l go` | 无输出，exit 0 |
| 静态检查 | `cd go && go vet ./...` | 无输出，exit 0 |
| 全量测试（真实 PG17 + race） | `cd go && TEST_DATABASE_URL=... GATEWAY_DATABASE_URL=... go test -race -count=1 -v ./...` | exit 0；486 顶层测试 / 1769 RUN / 0 FAIL / 0 SKIP，见 §5.2 |
| 文档检查 | `make docs-check` | `docs-check: OK`，exit 0 |
| OpenSpec 校验 | `make validate-spec` | 所有活跃 change 均 valid，exit 0 |
| 单变更严格校验 | `openspec validate add-im-capability-policy --strict` | `Change 'add-im-capability-policy' is valid`，exit 0 |
| 架构门禁 | `make arch-check` | `ok github.com/MrBigPorter/cairn/go/test/architecture`，exit 0 |
| 空白/冲突检查 | `git diff --check` | 无输出，exit 0 |
| 缺环境失败行为 | `env -u TEST_DATABASE_URL -u GATEWAY_DATABASE_URL make test` | exit 2；输出 `TEST_DATABASE_URL is required for make test` 与 `make: *** [test] Error 1` |
| 缺环境单跑 skip | 不设置 `TEST_DATABASE_URL`，`go test -race -count=1 -v ./test/integration -run TestCapabilityPolicyLeavesNoGoroutines` | exit 0；显式 `skipping PostgreSQL integration test: TEST_DATABASE_URL is not set; PostgreSQL integration tests require it`（该次单跑不计入 §5.2 全量 0 SKIP） |

覆盖率文档更新后的复核（2026-12-26 02:35:52 PST，仅文档/证据改动、未改 Go 代码）：`make docs-check`、`make validate-spec`、`openspec validate add-im-capability-policy --strict`、`git diff --check` 均 exit 0，输出追加在门禁证据末尾。

### 5.5 未执行 / 未采集项

| 项 | 状态 | 原因 / 后续落点 |
|---|---|---|
| 覆盖率阈值门禁（`make check-tests`） | 未验证 | 覆盖率实测见 §5.6，但自动阈值与 CI 回归门禁随 I5 task 6.3 尚未落地 |
| 分支覆盖率 / mutation 变异测试 / 改坏实现必变红的实跑 | 未验证 | Go `cover` 仅给语句覆盖率；未运行分支覆盖或变异工具，本轮仅对关键用例做静态「审测试三问」抽审（§9） |
| `make verify`、`make check`、`make check-matrix`、`make check-tests`、`make check-report`、`scripts/test-report-stats.sh` | 未验证 | 以上命令/脚本随 I5 task 6.3 尚未落地；本报告未声称它们已运行，stats 按同口径一次性核对并留存输出 |
| 真实 OS `SIGTERM` 进程退出码与端口释放（L2 运行时探针） | 已验证（共享冒烟） | 2026-12-26 共享真实进程冒烟基线 `add-gateway-smoke` 独立启动 gateway 进程并发送真实 `SIGTERM`：退出码 0、日志出现 `server_stopped`、端口连接被拒绝、临时库已删除（[evidence/2026-12-26-gateway-smoke.txt](evidence/2026-12-26-gateway-smoke.txt)、[2026-12-26-add-gateway-smoke.md](2026-12-26-add-gateway-smoke.md)）；本次 Go verbose 运行本身未启动独立进程，进程内取消/超时回滚仍由 `TestShutdownInFlightPolicyUpdate` 等覆盖 |
| 连接池耗尽 / 过载 503 探针 | 未验证 | 并发用例使用独立实例与受控连接，未注入超过池上限的流量并断言 503 |
| 容器级 `SIGKILL`、整机断电、备份恢复 | 未验证 | 本轮不执行容器编排与杀进程演练；事务原子性与迁移 dirty 恢复由数据库回滚与迁移测试覆盖，不等同于断电演练 |
| 长时间稳定性与超过 10 万版本容量压测 | 未验证 | 仅做 10 万版本 `EXPLAIN` 与当前读取断言，未做长时间持续负载或超 10 万规模 |
| 人工安全渗透 / 真实外部模型 | 未验证 | 不在 B3 范围；无 AI/Python 服务接入 |
| 真实语音入口（B7） | 不在本变更范围 | B3 只验证 `im.voice.call` 判定语义默认 DENY；语音信令入口与无通话记录/信令事件副作用由 B7 验收 |

### 5.6 覆盖率实测

- 运行时间：2026-12-26 02:32:57（本机时间 PST；覆盖率命令从同一工作区、同一真实 PostgreSQL 17 测试库追加运行）
- 命令：`cd go && TEST_DATABASE_URL=... GATEWAY_DATABASE_URL=... go test -race -count=1 -covermode=atomic -coverprofile=/tmp/cairn-b3-cover.out -coverpkg=./internal/...,./migrations/... ./...`
- 退出码：`0`；37 包全部 `ok` 或无测试文件；`test/integration` 22.914s
- 口径：`-coverpkg=./internal/...,./migrations/...` 统计 `internal/` 与 `migrations/` 的全部可执行语句（不含 `cmd/`、`go/test/`、`contracts/` 与测试文件本身）；聚合 profile 按 block 坐标合并，与 `go tool cover -func` 的 total 一致（3831/4244 = 90.3%）。`go test` 每包输出行里的百分比是「该测试二进制覆盖全部 coverpkg 语句的比例」，不是该包自身覆盖率，本表以合并 profile 为准。
- 证据：[evidence/2026-12-26-add-im-capability-policy-coverage.txt](evidence/2026-12-26-add-im-capability-policy-coverage.txt)（含命令、`go test -cover` 原始输出、合并口径、包/文件/函数覆盖率与未覆盖 block 清单）
- 说明：`make check-tests` 覆盖率阈值门禁随 I5 task 6.3 尚未落地；以下为本次实测值，不是 CI 门禁结果。

**总体**

| 指标 | 结果 |
|---|---:|
| 全仓语句覆盖率（`internal/` + `migrations/`） | 90.3%（3831/4244 statements） |

**B3 相关包（合并 profile）**

| 包 | 语句覆盖率 |
|---|---:|
| `internal/modules/im/domain` | 96.2%（301/313） |
| `internal/modules/im/service` | 88.6%（333/376） |
| `internal/modules/im/repository` | 87.3%（440/504） |
| `internal/modules/im/handler` | 94.0%（521/554） |
| `internal/modules/audit/adapter` | 95.2%（40/42） |
| `internal/modules/audit/repository` | 100.0%（36/36） |
| `internal/modules/identity/domain` | 97.8%（90/92） |
| `internal/modules/identity/service` | 94.7%（340/359） |
| `internal/apps/gateway/app` | 64.1%（82/128） |
| `migrations/gateway` | 77.8%（14/18） |

`internal/modules/im/service` 88.6% 与 `internal/modules/identity/service` 94.7% 均高于 [testing-standards.md](../standards/testing-standards.md) §8 的 service 层 70% 下限。

**B3 新增 / 修改文件（合并 profile）**

| 文件 | 类型 | 语句覆盖率 |
|---|---|---:|
| `go/internal/modules/im/domain/capability_policy.go` | 新增 | 96.3%（158/164） |
| `go/internal/modules/im/service/capability_policy_service.go` | 新增 | 75.0%（105/140） |
| `go/internal/modules/im/service/policy_admin_authorizer.go` | 新增 | 90.9%（10/11） |
| `go/internal/modules/im/repository/capability_policy_repository.go` | 新增 | 80.0%（64/80） |
| `go/internal/modules/im/repository/model/capability_policy.go` | 新增 | 100.0%（2/2） |
| `go/internal/modules/im/handler/capability_policy_handler.go` | 新增 | 95.1%（39/41） |
| `go/internal/modules/im/handler/capability_policy_dto.go` | 新增 | 91.2%（103/113） |
| `go/internal/modules/audit/adapter/policy_audit_adapter.go` | 新增 | 85.7%（12/14） |
| `go/internal/modules/audit/repository/audit_event_repository.go` | 新增 | 100.0%（36/36） |
| `go/internal/modules/audit/repository/model/audit_event.go` | 新增 | 100.0%（1/1） |
| `go/internal/modules/im/domain/ports.go` | 修改 | 100.0%（1/1） |
| `go/internal/modules/im/service/conversation_service.go` | 修改 | 99.2%（119/120） |
| `go/internal/modules/im/service/message_service.go` | 修改 | 90.2%（55/61） |
| `go/internal/modules/im/repository/mappers.go` | 修改 | 98.0%（48/49） |
| `go/internal/modules/im/handler/conversation_dto.go` | 修改 | 98.0%（49/50） |
| `go/internal/modules/im/handler/message_dto.go` | 修改 | 92.7%（51/55） |
| `go/internal/modules/identity/domain/scope.go` | 修改 | 100.0%（1/1） |
| `go/internal/modules/identity/service/exchange_service.go` | 修改 | 92.8%（155/167） |
| `go/internal/modules/identity/service/provisioning_service.go` | 修改 | 95.8%（69/72） |
| `go/internal/apps/gateway/app/run.go` | 修改 | 55.1%（43/78） |

**关键函数（`go tool cover -func`）**

| 函数 | 覆盖率 | 函数 | 覆盖率 |
|---|---:|---|---:|
| `im/domain.AuthorizeByPolicy` | 97.1% | `im/service.Authorize` | 100.0% |
| `im/domain.ValidatePolicySnapshot` | 90.0% | `im/service.GetCurrentPolicy` | 80.0% |
| `im/domain.ValidateAndHashPolicySnapshot` | 83.3% | `im/service.UpdatePolicy` | 86.7% |
| `im/repository.CreateBaselineIfAbsent` | 72.2% | `im/repository.GetCurrentVersionForUpdate` | 84.6% |
| `im/repository.GetCurrentVersion` | 81.2% | `im/repository.CreateVersionAndUpdateHead` | 81.2% |
| `im/handler.handleGetCapabilityPolicy` | 100.0% | `im/handler.handlePutCapabilityPolicy` | 90.9% |
| `audit/adapter.CreatePolicyAuditEvent` | 84.6% | `gateway/app.BuildServerOptions` | 87.2% |
| `im/service.capabilityPolicyRuleKey` | 0.0% | `im/service.capabilityPolicyRuleEqual` | 0.0% |

**未覆盖点与说明**

- `go/internal/modules/im/service/capability_policy_service.go:280` 的 `capabilityPolicyRuleKey` 与 `:292` 的 `capabilityPolicyRuleEqual` 实测 0.0%：两条 helper 只在两侧 `len(Rules)` 相同且非空、需要逐条比较时执行；现有 service/集成用例覆盖了「规则空 → 非空」等长度不同直接短路的路径，尚未覆盖「同长度规则在角色/会话类型/effect 上存在差异」的比较分支。这是本次实测暴露的测试缺口，列为后续补测项（§8.3）。
- `go/internal/apps/gateway/app/run.go` 55.1%，未覆盖部分主要是 `Run` 的进程循环与信号等待（测试通过 `BuildServerOptions` 与取消 context 验证装配与关闭）；B3 装配函数 `BuildServerOptions` 为 87.2%。
- `internal/platform/version` 只有包变量与测试、无可执行语句，未出现在 profile 中；`cmd/*` 无测试文件（见 §5.2）。
- 其余未覆盖 block 见证据文件；覆盖率只表示语句被执行到，不代表断言判别力，结论仍以 §7 与 §9 为准。

## 6. 需求-用例-结果追踪矩阵

### 6.1 阅读约定

- **用例 ID**：`TC-B3-<域>-<三位序号>`（`EVAL` 判定模型、`BASE` 基线与 fail closed、`VER` 版本化与并发、`AUD` 审计、`AUTH` 管理授权与租户隔离、`VAL` 输入校验、`SEND` 消息发送接入、`CONV` 会话创建接入、`OPS` 迁移/契约/装配/基础设施）；一个 TC 对应一个可读验收点，可关联多个顶层测试。
- **默认前置条件**：除行内另注外，均包含在 §5.1 全量命令中——domain 用纯单测；service 用 fake 端口；repository/迁移/并发/故障/数据量/安全用真实 PostgreSQL 17 随机命名临时库并迁移到 0006；handler 用 `httptest` 完整链路；所有测试合成 app/principal/UUID/规则，`t.Cleanup` 清理资源。
- **输入/步骤**：留 `—` 表示没有额外命令/参数，直接由全量运行中的自动化用例执行；并发用例注明 goroutine 数、独立实例数与同步原语。
- **预期结果**：取自 [spec.md](../../openspec/specs/im-capability-policy/spec.md) 与 [testing-standards.md](../standards/testing-standards.md) §5 对应维度的可观察行为，不写实现细节。
- **本次实际 / 判定**：只依据本次 verbose 日志；本次 38 条 TC 均为 PASS。
- **顶层测试归属**：§6.2 列出 B3 验收相关顶层测试；其余顶层测试（B1/B2 既有回归与平台包）在日志中全部 PASS，不重复展开；B3 验收用例与全仓回归共同构成 §5.2 的 486 个顶层测试运行实例。

### 6.2 按 Requirement / Scenario 分组的验收用例

### 6.2.1 Requirement: 能力策略判定模型

| TC | Scenario | 前置 / 输入 / 步骤 | 预期结果（spec） | 关联测试 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|
| `TC-B3-EVAL-001` | 按匹配精确度选择最具体规则 | 纯单测；角色+类型 / 仅角色 / 仅类型 / 全局规则组合 | 精确度满足 角色+类型(3) > 仅角色(2) > 仅类型(1) > 全局(0)，取最具体规则 | `TestCapabilityPolicyEvaluator_MatchesMostSpecificRule`、`TestCapabilityPolicyEvaluator_RoleOnlyBeatsConversationTypeOnly` | PASS | PASS |
| `TC-B3-EVAL-002` | 主体约束拒绝被 ALLOW 规则放行的非人工主体 | 纯单测；`allowed_actor_types` 不含请求主体类型 | 主体约束先于规则判定，返回拒绝 | `TestCapabilityPolicyEvaluator_ActorConstraintNarrowsAllow` | PASS | PASS |
| `TC-B3-EVAL-003` | 未注册 feature 被拒绝 | 纯单测；输入未注册 feature | 拒绝且不按快照杂项放行 | `TestCapabilityPolicyEvaluator_DeniesUnknownFeature` | PASS | PASS |
| `TC-B3-EVAL-004` | 未匹配规则采用显式默认值 | 纯单测；显式默认 DENY/ALLOW 且规则不匹配 | 使用 `default_effect`，不依赖规则数组顺序或隐式默认 | `TestCapabilityPolicyEvaluator_FallsBackToExplicitDefault` | PASS | PASS |
| `TC-B3-EVAL-005` | 同精确度冲突时 DENY 优先 | 纯单测；同精确度 ALLOW 与 DENY 规则 | 防御性取 DENY | `TestCapabilityPolicyEvaluator_DefensiveDenyOnTie` | PASS | PASS |
| `TC-B3-EVAL-006` | 支撑：上下文与基线语义 | 纯单测；空角色会话创建、非法输入上下文、基线快照 | 会话创建角色必须为空；非法上下文返回技术错误而非误判；基线 3 feature 默认值与独立副本；`im.voice.call` 默认 DENY 且人工调用被拒 | `TestCapabilityPolicyEvaluator_ConversationCreateUsesEmptyRole`、`TestCapabilityPolicyEvaluator_RejectsInvalidInputContext`、`TestBaselinePolicy_DefaultsForRegisteredFeatures`、`TestCapabilityPolicySnapshot_ValidateAndHash` | PASS | PASS |

### 6.2.2 Requirement: 基线版本与判定结果

| TC | Scenario | 前置 / 输入 / 步骤 | 预期结果（spec） | 关联测试 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|
| `TC-B3-BASE-001` | 首次判定持久化基线版本 0 | fake 端口 / 真实 PG17；首次 Authorize | 确保基线 v0 后判定返回 `PolicyVersion=0`；并发首次只产生一条 v0 | `TestCapabilityPolicyService_AuthorizeEnsuresBaselineAndReturnsVersion`、`TestCapabilityPolicyRepository_CreateBaselineIfAbsentConcurrentCreatesOneVersion` | PASS | PASS |
| `TC-B3-BASE-002` | 策略技术故障 fail closed 且无副作用 | fake 端口 / 真实 PG17；损坏快照、仓储错误、取消、超时、关闭在途 | 返回 `ErrServiceUnavailable` 且拒绝；无消息/seq/幂等/版本/审计残留；关闭在途更新回滚 | `TestCapabilityPolicyService_AuthorizeFailsClosedOnCorruptSnapshot`、`TestCapabilityPolicyService_AuthorizePropagatesRepositoryFailure`、`TestCapabilityPolicyCancelAndTimeout`、`TestShutdownInFlightPolicyUpdate` | PASS | PASS |

### 6.2.3 Requirement: 策略版本化与并发更新

| TC | Scenario | 前置 / 输入 / 步骤 | 预期结果（spec） | 关联测试 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|
| `TC-B3-VER-001` | 策略更新推进当前版本并保留旧版本 | fake 端口 / 真实 PG17；更新一次快照 | 新版本号 +1、head 指向新版本、旧版本仍存在且可追溯；每次成功恰一条审计 | `TestCapabilityPolicyService_UpdatePolicyCreatesVersionAndAudit`、`TestCapabilityPolicyRepository_ConcurrentDecisionsNeverMixVersions` | PASS | PASS |
| `TC-B3-VER-002` | 并发更新策略不丢更新 | 真实 PG17；100 worker 同 `expected_version`、独立实例、同步原语 | 仅 1 个成功，其余 409；版本连续、无重复基线、每次成功恰一条审计 | `TestCapabilityPolicyRepository_ConcurrentUpdatesSameExpectedOnlyOneSucceeds` | PASS（100 并发） | PASS |
| `TC-B3-VER-003` | 更新提交后新判定使用新版本且不混用 | 真实 PG17；更新与判定并发；真实策略服务 + 真实消息栈 | 判定读取完整版本不混用；更新后新判定按新规则执行；无死锁 | `TestCapabilityPolicyRepository_ConcurrentDecisionsNeverMixVersions`、`TestCapabilityPolicyRepository_UpdateDoesNotDeadlockWithDecisions`、`TestCapabilityPolicy_RealServiceAllowsMessagingThenDeniesUpdatedRule` | PASS | PASS |
| `TC-B3-VER-004` | 支撑：仓储输入防御 | 真实 PG17；直接调用 repo 传错误哈希/跳号版本 | 返回 `ErrInvalidRequest`，不写入版本/指针/审计 | `TestCapabilityPolicyRepository_RejectsMismatchedHashAndSkippedVersion`、`TestCapabilityPolicyVersionFromModel_RejectsCorruptRows`、`TestCapabilityPolicyVersionFromModel_MapsSnapshotAndActor`、`TestCapabilityPolicyVersionFromModel_KeepsBaselineActorNil` | PASS | PASS |

### 6.2.4 Requirement: 策略变更审计

| TC | Scenario | 前置 / 输入 / 步骤 | 预期结果（spec） | 关联测试 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|
| `TC-B3-AUD-001` | 策略更新生成新版本与审计 | fake 端口 / 真实 PG17；更新策略 | 同事务内写 `audit_events`，metadata 含版本/变更 feature 摘要且无快照/密钥/规则原文；空 `changed_features` 为 JSON 数组 | `TestPolicyAuditAdapter_CreatesPolicyAuditEvent`、`TestPolicyAuditAdapter_CreatesEmptyChangedFeaturesAsJSONArray`、`TestPolicyAuditAdapter_WritesAuditInSameTransaction`、`TestAuditEventRepository_CreateAuditEventPersistsRow`、`TestAuditEventRepository_CreateAuditEventPersistsNullOptionalFields`、`TestAuditEventRepository_CreateAuditEventUsesCallerTransaction` | PASS | PASS |
| `TC-B3-AUD-002` | 审计写入失败回滚策略更新 | fake 端口 / 真实 PG17；注入审计失败 | 策略更新整体回滚，无新版本/head 变化/审计；错误映射 503 不泄露内部细节 | `TestCapabilityPolicyService_UpdatePolicyRollsBackOnAuditFailure`、`TestPolicyAuditAdapter_RollsBackOnAuditFailure`、`TestPolicyAuditAdapter_WrapsRepositoryFailureAsServiceUnavailable`、`TestAuditEventRepository_CreateAuditEventMapsDatabaseFailureWithoutLeakingDetails` | PASS | PASS |
| `TC-B3-AUD-003` | 读取当前策略不产生新版本或审计 | fake 端口 / 真实 PG17；GET 当前策略 | 只确保基线并读取当前，不插入版本/审计 | `TestCapabilityPolicyService_GetCurrentPolicyEnsuresBaseline` | PASS | PASS |
| `TC-B3-AUD-004` | 支撑：审计脱敏 | 单测；marker 扫描 | 审计 metadata 无密钥、快照、规则、PII | `TestCapabilityPolicy_AuditMetadataHasNoSecretsOrSnapshot` | PASS | PASS |

### 6.2.5 Requirement: 策略管理授权与租户隔离

| TC | Scenario | 前置 / 输入 / 步骤 | 预期结果（spec） | 关联测试 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|
| `TC-B3-AUTH-001` | 未认证管理调用被拒绝 | httptest / 网关装配；无身份或不完整身份 | 401，不进入 service | `TestHandler_CapabilityPolicyRequiresIdentityAndBodyLimit`、`TestBuildServerOptions_CapabilityPolicyRequiresIMAdminBehindProtectedAuth` | PASS | PASS |
| `TC-B3-AUTH-002` | 仅 OPERATOR 主体类型不足以修改策略 | fake 端口 / httptest；`OPERATOR` 无 `im_admin` | 403 且无写入；不得按主体类型、环境变量或请求体放行 | `TestHandler_CapabilityPolicyRejectsOperatorWithoutAdminGrant`、`TestScopePolicyAdminAuthorizer_DeniesMissingIdentityAndOperatorType`、`TestDenyAllPolicyAdminAuthorizer_AlwaysDenies`、`TestCapabilityPolicyService_UpdatePolicyRejectsUnauthorizedWithoutWrites` | PASS | PASS |
| `TC-B3-AUTH-003` | 普通 im scope 不足以管理策略 | httptest / 网关装配；仅 `im` scope | 403，不进入管理操作；`im_admin` 单独或配合 `im` 按规则处理 | `TestHandler_CapabilityPolicyRejectsNormalScope`、`TestBuildServerOptions_MountsIMRoutesBehindProtectedAuth`、`TestScopePolicyAdminAuthorizer_AllowsOnlyIMAdminScope` | PASS | PASS |
| `TC-B3-AUTH-004` | 跨 app 管理请求被拒绝 | 真实 PG17 / handler；客户端伪造 `app_id` 或身份字段 | 只取服务端身份 app，跨 app 不可读写；请求体/查询参数 app 字段被忽略 | `TestCapabilityPolicy_CrossAppIsolation`、`TestCapabilityPolicy_IgnoresClientAppAndIdentityFields` | PASS | PASS |
| `TC-B3-AUTH-005` | 支撑：管理员凭据发放与 scope 约束 | 纯单测；identity 服务 | 默认 KnownScopes 接受 `im`+`im_admin`；仅 `im_admin` 缺 `im` 被拒；0006 down 对混合/仅 admin key 清理后可回滚 | `TestValidScope`、`TestExchangeService_DefaultKnownScopesAllowIMAdmin`、`TestProvisioningService_DefaultKnownScopesAllowIMAdmin`、`TestProvisioningService_RejectsMalformedKeyInputsAndGeneratorFailures`、`TestIdentityMigration_AdminScopeDownStripsMixedAndRemovesAdminOnlyKeys` | PASS | PASS |

### 6.2.6 Requirement: 策略输入校验

| TC | Scenario | 前置 / 输入 / 步骤 | 预期结果（spec） | 关联测试 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|
| `TC-B3-VAL-001` | 非法策略快照写入被拒绝且无写入 | 纯单测 / fake 端口 / httptest；schema、feature 集合、枚举、主体集合、重复规则、未知/null 字段、错误类型 | 400 `INVALID_REQUEST`，无版本/指针/审计写入；未知字段与显式 null 在 DTO/service 前置拒绝；`im.message.send` 非法数组顺序等被拒 | `TestCapabilityPolicySnapshot_Validation`、`TestCapabilityPolicySnapshot_RejectsInvalidShapes`、`TestCapabilityPolicyService_UpdatePolicyRejectsInvalidBeforeLock`、`TestHandler_CapabilityPolicyRejectsUnknownFieldsAndNulls`、`TestHandler_CapabilityPolicyRejectsMalformedRequestBeforeService`、`TestHandler_CapabilityPolicyMapsErrorsToUnifiedEnvelope` | PASS | PASS |
| `TC-B3-VAL-002` | 过期 expected_version 冲突 | fake 端口 / 真实 PG17 / handler；`expected_version` 小于当前 | 409 `CONFLICT`，无版本/审计写入；冲突优先于无变化 400 | `TestCapabilityPolicyService_UpdatePolicyRejectsStaleExpectedVersion`、`TestHandler_PutCapabilityPolicyUpdatesAndReturnsVersion` | PASS | PASS |
| `TC-B3-VAL-003` | 支撑：快照上限与大小边界 | 纯单测 / handler；20 规则边界、64 KiB 边界、1 MiB 请求体 | 超 20 规则或超 64 KiB 被拒（size guard 在 feature 语义校验前触发，sentinel 可判定）；1 MiB 请求体 413；无变化 400 | `TestCapabilityPolicySnapshot_RejectsOversizeAndRuleLimit`（含子测试 `snapshot larger than 64 KiB is rejected by size guard`）、`TestCapabilityPolicySnapshotLimitBoundary`、`TestHandler_CapabilityPolicyRequiresIdentityAndBodyLimit`、`TestCapabilityPolicyService_UpdatePolicyRejectsUnchangedSnapshot` | PASS | PASS |
| `TC-B3-VAL-004` | 支撑：策略读写响应与错误映射 | httptest；GET/PUT 成功与错误路径 | 返回裸 JSON `version/schema_version/features`；统一错误信封 400/401/403/409/413/503，不泄露策略详情 | `TestHandler_GetCapabilityPolicyReturnsCurrentPolicy`、`TestHandler_PutCapabilityPolicyUpdatesAndReturnsVersion`、`TestHandler_CapabilityPolicyMapsErrorsToUnifiedEnvelope` | PASS | PASS |

### 6.2.7 Requirement: 能力判定端口与消息发送接入

| TC | Scenario | 前置 / 输入 / 步骤 | 预期结果（spec） | 关联测试 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|
| `TC-B3-SEND-001` | 消息发送策略拒绝回滚幂等占位且不写消息 | fake 端口 / 真实 PG17；策略拒绝 | 返回 `ErrForbidden`；幂等占位回滚，无消息/seq/幂等/事件残留；并发拒绝无残留 | `TestSendMessage_PolicyDeniedRollsBackPlaceholder`、`TestCapabilityPolicyRepository_ConcurrentSendsPolicyDeniedNoResidue`、`TestMutedAndPolicyDenied` | PASS | PASS |
| `TC-B3-SEND-002` | 同键重放不重新判定策略 | fake 端口；同键重复请求 | 重放提前返回原消息，不再调用策略端口 | `TestSendMessage_ReplaySkipsPolicyEvaluation` | PASS | PASS |
| `TC-B3-SEND-003` | 消息发送判定收到服务端会话角色与主体类型 | fake 端口 / 真实 PG17；发送消息 | 输入包含服务端成员角色、会话类型、消息类型、主体类型与 principal，且不回查成员 | `TestSendMessage_PolicyReceivesRoleAndPrincipalType`、`TestCapabilityPolicyService_AuthorizePassesContextWithoutMembershipLookup` | PASS | PASS |
| `TC-B3-SEND-004` | 支撑：策略技术故障映射 | fake 端口；策略端口返回技术故障 | 503 `SERVICE_UNAVAILABLE`，不泄露内部细节；不写消息/幂等/seq | `TestSendMessage_PolicyFailureReturnsServiceUnavailable` | PASS | PASS |

### 6.2.8 Requirement: 会话创建与后续能力接入

| TC | Scenario | 前置 / 输入 / 步骤 | 预期结果（spec） | 关联测试 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|
| `TC-B3-CONV-001` | 通用会话创建策略拒绝不写入 | fake 端口；策略拒绝 | 403 `ErrForbidden`；不写会话/成员/分配器/事件 | `TestCreateConversation_PolicyDeniedLeavesNoSideEffects` | PASS | PASS |
| `TC-B3-CONV-002` | 单聊 get-or-create 策略拒绝不写入 | fake 端口；策略拒绝 | 403 且不写会话/成员/分配器/事件 | `TestGetOrCreateDirectConversation_PolicyDeniedLeavesNoSideEffects` | PASS | PASS |
| `TC-B3-CONV-003` | 语音关闭时判定层拒绝 | 纯单测；基线 `im.voice.call` 默认 DENY，人工主体调用 | 判定返回拒绝且版本为基线版本；无通话记录/信令事件（B7 入口不在本变更） | `TestBaselinePolicy_DefaultsForRegisteredFeatures`（子测试 `voice call baseline denies human caller`） | PASS | PASS |
| `TC-B3-CONV-004` | 支撑：会话接入传参、技术故障与真实服务放行 | fake 端口 / 真实 PG17；会话创建与真实策略服务 | 会话创建传空角色与请求会话类型；技术故障 503 无写入；允许路径建单聊/发消息后更新规则再拒绝 | `TestCreateConversation_PolicyReceivesTypeAndEmptyRole`、`TestCreateConversation_PolicyFailureReturnsServiceUnavailable`、`TestCapabilityPolicy_RealServiceAllowsMessagingThenDeniesUpdatedRule` | PASS | PASS |

### 6.2.9 支撑：迁移、契约、装配与基础设施

| TC | Scenario | 前置 / 输入 / 步骤 | 预期结果（spec） | 关联测试 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|
| `TC-B3-OPS-001` | 支撑：迁移与最小权限 | 真实 PG17；0004–0006 up/down/再 up、约束/权限/失败恢复 | 审计/版本 append-only、heads 无 DELETE、复合外键与 CHECK 生效、运行时角色权限最小化；失败不留下半套 schema；`im_admin` down 可回滚 | `TestCapabilityPolicyMigrationUpDownUp`、`TestCapabilityPolicyMigrationConstraintsAndPrivileges`、`TestPolicyTablesRuntimeRolePrivileges`、`TestAuditEventRepository_CreateAuditEventMapsDatabaseFailureWithoutLeakingDetails`、`TestIdentityMigration_AdminScopeDownStripsMixedAndRemovesAdminOnlyKeys` | PASS | PASS |
| `TC-B3-OPS-002` | 支撑：契约对齐 | 读取 `contracts/im-capability-policy.json` | 枚举、规则/大小上限、路由、状态码/错误码与 domain/handler 一致 | `TestIMCapabilityPolicy_ContractEnumsLimitsAndRoutesMatchDomain`、`TestIMCapabilityPolicy_ContractErrorCodesMatchHandler` | PASS | PASS |
| `TC-B3-OPS-003` | 支撑：数据量 | 真实 PG17；构造 10 万版本 | `EXPLAIN (ANALYZE, BUFFERS)` 当前读取命中 `(app_id,version)` 路径、无历史扫描；响应大小受限 | `TestCapabilityPolicyCurrentLookup100kVersions` | PASS | PASS |
| `TC-B3-OPS-004` | 支撑：安全与观测 | 真实 PG17 / httptest；marker 扫描、SQL 注入 payload | 日志/响应/错误/审计无策略快照/规则/密钥/堆栈；SQL 参数化；`request_id` 元数据日志；`goleak` 无泄漏 | `TestCapabilityPolicy_LogsAndErrorsRedactPolicyDetails`、`TestHandler_CapabilityPolicyLogsMetadataOnlyWithoutSnapshot`、`TestCapabilityPolicy_SQLInjectionParameters`、`TestCapabilityPolicyLeavesNoGoroutines` | PASS | PASS |
| `TC-B3-OPS-005` | 支撑：装配与缺环境行为 | `app.BuildServerOptions`、Makefile 门禁 | 真实策略替换 `AllowAllSendPolicy`，管理路由受 `im_admin` 保护；缺 `TEST_DATABASE_URL` 单跑显式 skip、`make test` 显式失败 | `TestBuildServerOptions_MountsIMRoutesBehindProtectedAuth`、`TestBuildServerOptions_CapabilityPolicyRequiresIMAdminBehindProtectedAuth`、`TestCapabilityPolicyLeavesNoGoroutines`（单跑）、`make test` | PASS | PASS |

### 6.3 Scenario 覆盖索引

25 个 spec Scenario 均映射到 §6.2 的验收用例行：

| Requirement | Scenario | 主要 TC |
|---|---|---|
| 能力策略判定模型 | 按匹配精确度选择最具体规则 | `TC-B3-EVAL-001` |
| 能力策略判定模型 | 主体约束拒绝被 ALLOW 规则放行的非人工主体 | `TC-B3-EVAL-002` |
| 能力策略判定模型 | 未注册 feature 被拒绝 | `TC-B3-EVAL-003` |
| 能力策略判定模型 | 未匹配规则采用显式默认值 | `TC-B3-EVAL-004` |
| 能力策略判定模型 | 同精确度冲突时 DENY 优先 | `TC-B3-EVAL-005` |
| 基线版本与判定结果 | 首次判定持久化基线版本 0 | `TC-B3-BASE-001` |
| 基线版本与判定结果 | 策略技术故障 fail closed 且无副作用 | `TC-B3-BASE-002` |
| 策略版本化与并发更新 | 策略更新推进当前版本并保留旧版本 | `TC-B3-VER-001` |
| 策略版本化与并发更新 | 并发更新策略不丢更新 | `TC-B3-VER-002` |
| 策略版本化与并发更新 | 更新提交后新判定使用新版本且不混用 | `TC-B3-VER-003` |
| 策略变更审计 | 策略更新生成新版本与审计 | `TC-B3-AUD-001` |
| 策略变更审计 | 审计写入失败回滚策略更新 | `TC-B3-AUD-002` |
| 策略变更审计 | 读取当前策略不产生新版本或审计 | `TC-B3-AUD-003` |
| 策略管理授权与租户隔离 | 未认证管理调用被拒绝 | `TC-B3-AUTH-001` |
| 策略管理授权与租户隔离 | 仅 OPERATOR 主体类型不足以修改策略 | `TC-B3-AUTH-002` |
| 策略管理授权与租户隔离 | 普通 im scope 不足以管理策略 | `TC-B3-AUTH-003` |
| 策略管理授权与租户隔离 | 跨 app 管理请求被拒绝 | `TC-B3-AUTH-004` |
| 策略输入校验 | 非法策略快照写入被拒绝且无写入 | `TC-B3-VAL-001` |
| 策略输入校验 | 过期 expected_version 冲突 | `TC-B3-VAL-002` |
| 能力判定端口与消息发送接入 | 消息发送策略拒绝回滚幂等占位且不写消息 | `TC-B3-SEND-001` |
| 能力判定端口与消息发送接入 | 同键重放不重新判定策略 | `TC-B3-SEND-002` |
| 能力判定端口与消息发送接入 | 消息发送判定收到服务端会话角色与主体类型 | `TC-B3-SEND-003` |
| 会话创建与后续能力接入 | 通用会话创建策略拒绝不写入 | `TC-B3-CONV-001` |
| 会话创建与后续能力接入 | 单聊 get-or-create 策略拒绝不写入 | `TC-B3-CONV-002` |
| 会话创建与后续能力接入 | 语音关闭时判定层拒绝 | `TC-B3-CONV-003` |

## 7. 四类场景与演练结果

| 场景类别 | 用例 ID | 验收标准（预期） | 本次实际 / 证据 | 判定 |
|---|---|---|---|---|
| 正面 | `TC-B3-EVAL-001`–`004`、`TC-B3-BASE-001`、`TC-B3-VER-001`/`003`、`TC-B3-AUD-001`/`003`、`TC-B3-AUTH-003`/`005`、`TC-B3-VAL-004`、`TC-B3-SEND-002`/`003`、`TC-B3-CONV-004`、`TC-B3-OPS-002`/`005` | 精确度全序、主体约束前置、显式默认、基线 v0、读取/更新与审计同事务、真实策略服务接消息栈、管理路由与契约对齐 | 对应测试全部 PASS；真实 PG17 仓储/HTTP 链路与 fake 端口单测一致 | PASS |
| 反面 | `TC-B3-EVAL-002`/`003`/`005`、`TC-B3-BASE-002`、`TC-B3-VAL-001`–`004`、`TC-B3-AUTH-001`–`004`、`TC-B3-SEND-001`/`004`、`TC-B3-CONV-001`–`003`、`TC-B3-AUD-002` | 非法快照 400、无变化 400、超体 413、未授权/普通 scope/OPERATOR 403、过期版本 409、技术故障 503、审计失败回滚；拒绝后无版本/审计/消息/seq/幂等/会话/成员残留 | 对应测试全部 PASS；残留扫描 0 命中，统一信封与状态码符合契约 | PASS |
| 对抗 | `TC-B3-VER-002`/`003`、`TC-B3-AUTH-004`、`TC-B3-OPS-003`/`004` | 100 并发同 expected 仅一成功、版本连续、判定不混用版本、无死锁；策略拒绝并发发送无残留；10 万版本 EXPLAIN 命中索引；跨 app/伪造字段/SQL 注入/日志脱敏；无 DATA RACE | 对应测试全部 PASS（详细量化见 §7.1 与 §5.2） | PASS |
| 补充 | `TC-B3-BASE-001`/`002`、`TC-B3-VER-004`、`TC-B3-AUD-004`、`TC-B3-AUTH-005`、`TC-B3-VAL-003`、`TC-B3-OPS-001`/`004`/`005` | 迁移 up/down/再 up 与 dirty 恢复、最小权限、`im_admin` down 清理、取消/超时/关闭在途回滚、`goleak`、快照大小边界、契约/装配、缺环境显式失败/跳过 | 对应测试全部 PASS；未执行项见 §5.5 与下方探针表 | PASS（已做项）；未验证项见 §5.5 |

### 7.1 七维对抗性反查（[testing-standards.md](../standards/testing-standards.md) §5）

| 维度 | 验收标准（预期） | 本次实际 / 证据 | 判定 |
|---|---|---|---|
| §5.1 并发与竞态 | 不丢更新；重复提交不产生重复基线；冲突映射 409 而非 500；`go test -race -count=1` 无 DATA RACE；用 goroutine + 同步原语而非 sleep | `TestCapabilityPolicyRepository_CreateBaselineIfAbsentConcurrentCreatesOneVersion` 并发仅 1 条 v0；`TestCapabilityPolicyRepository_ConcurrentUpdatesSameExpectedOnlyOneSucceeds` 100 worker 仅 1 成功其余 409、版本连续、审计一一对应；`TestCapabilityPolicyRepository_ConcurrentDecisionsNeverMixVersions` 更新与判定并发不混用；`TestCapabilityPolicyRepository_UpdateDoesNotDeadlockWithDecisions` 无死锁；`TestCapabilityPolicyRepository_ConcurrentSendsPolicyDeniedNoResidue` 策略拒绝并发发送无残留；全量 `-race -count=1` 无 DATA RACE | PASS |
| §5.2 数据量 | 当前读取只读 head+单个版本，不扫描历史；快照与请求体上限生效；响应大小受契约约束 | `TestCapabilityPolicyCurrentLookup100kVersions`（真实 PG17 构造 10 万版本，`EXPLAIN (ANALYZE, BUFFERS)` 断言命中 `(app_id,version)` 路径、无历史扫描）；`TestCapabilityPolicySnapshotLimitBoundary` 与 `TestCapabilityPolicySnapshot_RejectsOversizeAndRuleLimit`（20 规则/64 KiB 边界与 size guard）；`TestHandler_CapabilityPolicyRequiresIdentityAndBodyLimit`（1 MiB 413） | PASS |
| §5.3 生命周期与恢复 | 迁移可逆、失败不留下半套 schema、dirty 可恢复；优雅关停排空或超时取消回滚；goroutine 无泄漏 | `TestCapabilityPolicyMigrationUpDownUp`、`TestCapabilityPolicyMigrationConstraintsAndPrivileges`、`TestIdentityMigration_AdminScopeDownStripsMixedAndRemovesAdminOnlyKeys`、`TestPolicyTablesRuntimeRolePrivileges` 通过；`TestShutdownInFlightPolicyUpdate` 以取消 server context 模拟关闭，覆盖排空与强制超时回滚；`TestCapabilityPolicyLeavesNoGoroutines`（`goleak`）无泄漏；真实 OS `SIGTERM` 已由共享冒烟基线验证（§5.5），容器级演练见 §5.5 | PASS（进程内 + 共享冒烟真实 `SIGTERM`）；其余 L2 探针见 §5.5 |
| §5.4 权限与越权 | 管理路由只取服务端身份；`im_admin` 默认拒绝（不看 OPERATOR/环境变量/请求体）；跨 app 不可读写；数据库最小权限 | `TestScopePolicyAdminAuthorizer_AllowsOnlyIMAdminScope`、`TestScopePolicyAdminAuthorizer_DeniesMissingIdentityAndOperatorType`、`TestDenyAllPolicyAdminAuthorizer_AlwaysDenies`、`TestHandler_CapabilityPolicyRejectsOperatorWithoutAdminGrant`、`TestHandler_CapabilityPolicyRejectsNormalScope`、`TestCapabilityPolicy_IgnoresClientAppAndIdentityFields`、`TestCapabilityPolicy_CrossAppIsolation` 通过；`TestPolicyTablesRuntimeRolePrivileges` 与迁移测试验证运行时角色对审计/版本仅 SELECT/INSERT、heads 无 DELETE | PASS |
| §5.5 坏输入与注入 | 非法输入明确 400/413 且不写库；注入参数化；错误不泄露内部细节 | `TestCapabilityPolicySnapshot_Validation`、`TestCapabilityPolicySnapshot_RejectsInvalidShapes`、`TestCapabilityPolicySnapshot_RejectsOversizeAndRuleLimit`、`TestCapabilityPolicyEvaluator_RejectsInvalidInputContext`、`TestHandler_CapabilityPolicyRejectsUnknownFieldsAndNulls`、`TestHandler_CapabilityPolicyRejectsMalformedRequestBeforeService`、`TestHandler_CapabilityPolicyRequiresIdentityAndBodyLimit` 通过；`TestCapabilityPolicy_SQLInjectionParameters` 参数化且表数据完整；`TestHandler_CapabilityPolicyMapsErrorsToUnifiedEnvelope` 验证统一信封 | PASS |
| §5.6 异常故障与降级 | 基础设施故障映射 503 与业务 4xx 区分；事务全成或全滚；失败后可重试不跳号且无残留 | `TestCapabilityPolicyService_UpdatePolicyRollsBackOnAuditFailure`、`TestPolicyAuditAdapter_RollsBackOnAuditFailure`、`TestCapabilityPolicyService_AuthorizePropagatesRepositoryFailure`、`TestCapabilityPolicyService_AuthorizeFailsClosedOnCorruptSnapshot`、`TestSendMessage_PolicyFailureReturnsServiceUnavailable`、`TestCreateConversation_PolicyFailureReturnsServiceUnavailable`、`TestCapabilityPolicyCancelAndTimeout`、`TestShutdownInFlightPolicyUpdate`、`TestAuditEventRepository_CreateAuditEventMapsDatabaseFailureWithoutLeakingDetails` 通过；失败路径断言无版本/审计/消息/seq/幂等残留 | PASS |
| §5.7 敏感信息与观测 | `request_id` 贯通；日志/响应/错误/审计/报告无密钥、token、DSN、快照、规则原文、请求体原文；仅元数据观测 | `TestHandler_CapabilityPolicyLogsMetadataOnlyWithoutSnapshot`、`TestCapabilityPolicy_LogsAndErrorsRedactPolicyDetails`、`TestCapabilityPolicy_AuditMetadataHasNoSecretsOrSnapshot` 通过，成功与失败路径 marker 扫描 0 命中；全仓 `httpx`/`middleware` 回归通过 `request_id` 贯通；本次证据日志扫描不含连接串/密码 | PASS |
| §5.8 跨层时序 | 管理更新按授权→校验→行锁/expected→版本/head→同事务审计提交顺序；消息发送在幂等/禁言后判定、失败回滚；启动装配顺序可断言 | `TestCapabilityPolicyService_UpdatePolicyRejectsUnauthorizedWithoutWrites`、`TestCapabilityPolicyService_UpdatePolicyRejectsInvalidBeforeLock`、`TestCapabilityPolicyService_UpdatePolicyRejectsStaleExpectedVersion`、`TestCapabilityPolicyService_UpdatePolicyRollsBackOnAuditFailure`、`TestPolicyAuditAdapter_WritesAuditInSameTransaction`、`TestSendMessage_PolicyDeniedRollsBackPlaceholder`、`TestSendMessage_ReplaySkipsPolicyEvaluation`、`TestCreateConversation_PolicyDeniedLeavesNoSideEffects`、`TestBuildServerOptions_MountsIMRoutesBehindProtectedAuth` 验证顺序与原子性 | PASS |

### 7.2 L2 运行时探针（[testing-standards.md](../standards/testing-standards.md) §5.3）

| 探针 | 状态 | 实际结果 / 原因 |
|---|---|---|
| 迁移与前滚/回滚 | 已验证 | `TestCapabilityPolicyMigrationUpDownUp`、`TestCapabilityPolicyMigrationConstraintsAndPrivileges`、`TestPolicyTablesRuntimeRolePrivileges`、`TestIdentityMigration_AdminScopeDownStripsMixedAndRemovesAdminOnlyKeys` 在真实 PG17 临时库 up/down/再 up 与权限验证通过 |
| 优雅关停与在途请求 | 已验证 | `TestShutdownInFlightPolicyUpdate`、`TestShutdownInFlightSend` 通过取消 server context 模拟关闭，验证排空与强制超时回滚；共享冒烟基线 `add-gateway-smoke` 向独立 gateway 进程发送真实 OS `SIGTERM`，验证退出码 0、`server_stopped`、端口拒绝连接与临时库清理（见 §5.5 与 [evidence/2026-12-26-gateway-smoke.txt](evidence/2026-12-26-gateway-smoke.txt)） |
| 超时预算 | 已验证（测试内） | `TestCapabilityPolicyCancelAndTimeout` 验证策略调用取消/超时返回技术故障且无半套状态；未做真实外部依赖超时环境注入 |
| 连接池上限 | 未验证 | 并发测试未注入超限流量断言 503（见 §5.5） |
| 持久化幂等 | 已验证 | 同键重放不重新判定策略由 `TestSendMessage_ReplaySkipsPolicyEvaluation` 验证；策略版本推进与审计一一对应由 `TestCapabilityPolicyRepository_ConcurrentUpdatesSameExpectedOnlyOneSucceeds` 等真实 PG17 用例验证 |
| 缓存或对象存储失效/回源 | 不适用 | B3 不缓存策略、不引入对象存储；每次判定/读取走数据库当前版本 |
| 容器 `SIGKILL` / 断电 / 备份恢复 | 未验证 | 见 §5.5，本轮未执行编排与故障演练 |

## 8. 缺陷与已知问题

### 8.1 本次测试失败

0 个失败；本次全量日志中无 `--- FAIL`、无包级 `FAIL`、无 panic、无 SKIP（详见 §5.2、§5.3）。

### 8.2 评审发现

2026-12-26 fresh 独立评审（只给验收标准、diff 与风险表，未读取 `.env`/`.env.prod`，未修改文件）结论：0 Critical / 1 Important / 6 Minor，无阻塞项、无逃逸 bug。Important 与 6 条 Minor 均已修复并回归：

1. `go/migrations/gateway/0006_identity_admin_scope.down.sql:4-9` | Important | 库中已存在含 `im_admin` scope 的 `api_keys` 时执行 0006 down | 重建旧 `scopes <@ ARRAY['im']` CHECK 失败，迁移无法回滚；**处置**：down 先删除仅含 `im_admin`（不含 `im`）的不可用 key、对混合 key `array_remove(scopes, 'im_admin')`，再恢复旧约束；补 `TestIdentityMigration_AdminScopeDownStripsMixedAndRemovesAdminOnlyKeys` 覆盖混合 key、仅 admin key、旧约束拒绝与再 up，`docs/database.md` 同步说明。
2. `go/internal/modules/im/domain/capability_policy.go:123-166` / `capability_policy_test.go:959` | Minor | 原 64 KiB 超限用例用超多规则构造，先被 20 规则上限拒绝 | 测试虚假通过、size guard 未被执行；**处置**：新增 `errCapabilityPolicySnapshotTooLarge` sentinel，在 feature 语义校验前先规范化并校验 64 KiB 上限，子测试断言 `encodePolicySnapshot` 长度确实 > 64 KiB 且 `errors.Is` 命中 sentinel。
3. `go/internal/modules/im/repository/capability_policy_repository.go:155-158` | Minor | 直接调用 repo 传入错误哈希或跳号版本 | 可能写入不一致版本/head；**处置**：`CreateVersionAndUpdateHead` 校验快照哈希与 `version == expectedVersion+1`，不匹配返回 `ErrInvalidRequest`；补 `TestCapabilityPolicyRepository_RejectsMismatchedHashAndSkippedVersion` 断言无版本/指针/审计残留。
4. `openspec/changes/add-im-capability-policy/design.md:82` | Minor | 设计文字与实现顺序不一致（无变化 400 与行锁 `expected_version` 409 的先后） | 实现为过期版本 409 优先于无变化 400，设计未写明；**处置**：更新 D2 单事务顺序为 ② 校验 payload → ③ 确保基线 → ④ 行锁并比对 expected（409）→ ④b 读当前并校哈希/无变化（400）→ ⑤ 插入 → ⑥ 更新 head → ⑦ 审计 → ⑧ 提交。
5. `go/test/integration/im_capability_policy_test.go:457` | Minor | 并发更新用例仅 4 worker，覆盖面偏小 | 难以暴露高并发竞争；**处置**：提升为 100 worker，同 `expected_version` 仍仅 1 成功、版本连续、审计一一对应。
6. `go/internal/modules/identity/service/provisioning_service.go:159` | Minor | 发放 API Key 时只含 `im_admin` 而缺少 `im` | B1 下受保护路由要求 `im` scope，key 不可用且易误导；**处置**：`validateScopes` 拒绝该组合，补单测用例，`docs/contracts.md` 同步说明。
7. `openspec/changes/add-im-capability-policy/tasks.md`、`docs/current-task.md`、`docs/changes/README.md`、`docs/test-reports/` | Minor | 任务勾选、证据表与测试报告未随实现/评审更新 | 状态不可追溯；**处置**：本轮按真实运行结果更新任务状态（仅 `[AI写]`）、证据表、当前任务/变更台账与本报告。

同步补强（非独立 finding，随修复回归补齐）：新增 `TestCapabilityPolicy_RealServiceAllowsMessagingThenDeniesUpdatedRule` 覆盖真实策略服务 + 真实消息栈的允许→更新规则→拒绝端到端路径；新增 `TestBaselinePolicy_DefaultsForRegisteredFeatures` 子测试 `voice call baseline denies human caller` 直接验证 `im.voice.call` 基线拒绝语义。

### 8.3 已知限制 / 后续项

- `make verify`、`make check`、`make check-matrix`、`make check-tests`、`make check-report` 与 `scripts/test-report-stats.sh` 随 I5 task 6.3 落地；本报告统计为真实日志按同口径一次性核对并留存输出，未声称这些脚本已运行。
- 覆盖率已实测（§5.6：全仓 90.3%，`internal/modules/im/service` 88.6%），但 `make check-tests` 阈值门禁、分支覆盖率与 mutation 变异测试仍未落地/未采集；实测发现 `capabilityPolicyRuleKey`/`capabilityPolicyRuleEqual` 的同长度非空规则逐条比较路径 0.0% 未覆盖，列为后续补测项，判别力结论仍以 §9 的静态三问抽审为主。
- L2 的真实 OS `SIGTERM` 退出码/端口释放已由共享真实进程冒烟基线验证（见 §5.5 与 [2026-12-26-add-gateway-smoke.md](2026-12-26-add-gateway-smoke.md)）；连接池耗尽 503、容器 `SIGKILL`/断电/备份恢复、长稳压测与人工渗透仍未验证（原因见 §5.5）。
- B7 语音入口尚未实现，B3 只覆盖 `im.voice.call` 的判定语义（默认 DENY）；B4–B7 能力入口接入后需复用同一策略端口并补各自集成测试。
- `2.1`/`2.2` 的迁移核心约束/授权 hunk 待人工复审，复选框保持未勾选；`[人写]` 核心 3.1/4.1/5.1/5.2/5.3 复选框保持未勾选、未改写标记，完成状态以人工确认为准。
- `1.x` 设计/规格/分工确认项与 `8.4` 归档确认保持未勾选，待人工确认后决定是否归档；本次未执行归档与 `openspec archive`。

## 9. 质量指标（参考）

| 指标 | 结果 | 说明 |
|---|---|---|
| Requirement / Scenario 覆盖 | 8/8；25/25 | 每个 Requirement/Scenario 均有验收用例行（§6.2、§6.3），无「不适用」 |
| 七维测试矩阵 | 7/7 覆盖 | 见 [tasks.md](../../openspec/changes/archive/2026-12-26-add-im-capability-policy/tasks.md) 测试矩阵与本文 §7.1 |
| B3 验收用例 | 38 个 TC | 全部在本次日志 PASS；覆盖 domain/service/handler/repository/contract/integration/gateway/identity 相关顶层测试 |
| 全仓回归 | 486 个顶层测试运行实例 / 478 唯一名 / 37 包行 | 全部 PASS；含 B1/B2 既有回归与平台包 |
| 全量 Go 测试 | 37 包：31 `ok` + 6 `no test files`；486 顶层测试 / 1283 子测试 / 1769 RUN / 1762 PASS / 0 FAIL / 0 SKIP | `-race -count=1 -v`，exit 0；`test/integration` 21.936s；统计块见 §5.2 |
| 测试代码规模 | 116 个 `*_test.go`；486 个顶层 `Test` 函数；449 处 `// Req:`、455 处 `// Type:` | 测试名与注释为英文；`Req`/`Type` 标注保留 |
| 测试判别力抽审（审测试三问） | 关键用例静态抽审通过；局限见下 | 抽审：`TestCapabilityPolicyRepository_ConcurrentUpdatesSameExpectedOnlyOneSucceeds`、`TestCapabilityPolicyRepository_ConcurrentDecisionsNeverMixVersions`、`TestCapabilityPolicyRepository_ConcurrentSendsPolicyDeniedNoResidue`、`TestCapabilityPolicyService_UpdatePolicyRollsBackOnAuditFailure`、`TestPolicyAuditAdapter_RollsBackOnAuditFailure`、`TestCapabilityPolicyService_AuthorizeFailsClosedOnCorruptSnapshot`、`TestCapabilityPolicy_RealServiceAllowsMessagingThenDeniesUpdatedRule`、`TestCapabilityPolicyCurrentLookup100kVersions`、`TestCapabilityPolicyMigrationUpDownUp`、`TestIdentityMigration_AdminScopeDownStripsMixedAndRemovesAdminOnlyKeys`、`TestCapabilityPolicy_AuditMetadataHasNoSecretsOrSnapshot`、`TestShutdownInFlightPolicyUpdate`。三问结论：① 均断言可观察业务结果/数据库状态，而非调用计数或 mock 自身；② 若对应实现被改坏（如去掉行锁条件、跳过哈希校验、放宽 scope、允许 UPDATE/DELETE、去掉 404/403 映射），断言会变红；③ 失败/回滚路径有专门用例，并发用 goroutine + 独立实例 + 同步原语而非 sleep。**局限**：未运行变异测试，「改坏必变红」未实跑；其余用例未逐条抽审 |
| 语句覆盖率（实测） | 全仓 90.3%（3831/4244 statements）；`im/service` 88.6%、`im/domain` 96.2%、`im/repository` 87.3%、`im/handler` 94.0%、`audit/adapter` 95.2%、`audit/repository` 100.0% | `-race -count=1 -covermode=atomic -coverpkg=./internal/...,./migrations/...`，合并聚合 profile；文件/函数明细与未覆盖点见 §5.6；`make check-tests` 阈值门禁未落地 |
| 分支覆盖率 / mutation | 未采集 | Go `cover` 仅统计语句覆盖；未运行分支覆盖或变异工具，判别力结论仅来自关键用例静态三问抽审 |
| 独立评审 | 0 阻塞；0 Critical / 1 Important / 6 Minor | Important 与 6 Minor 已修复并回归（§8.2） |
| 共享真实进程冒烟 | 40/40 PASS；exit 0 | `add-gateway-smoke` 的 `make smoke`：真实 OS `SIGTERM` 退出码 0、`server_stopped`、端口拒绝连接、临时库已删除；B1/B2/B3 全链路进程级通过；证据 [evidence/2026-12-26-gateway-smoke.txt](evidence/2026-12-26-gateway-smoke.txt)（独立运行，不改本报告 Go 运行统计） |
| 逃逸缺陷 | 0 | 无逃逸 bug 需回灌永久检查；历史踩坑与评审项见 [bugs.md](../bugs.md) |

## 10. 风险 / 结论 / 签署

- **结论**：本次全量自动化运行（真实 PostgreSQL 17、`-race -count=1 -v`）37 包全部 `ok` 或有明确无测试文件说明，486 顶层测试 / 1769 RUN 中 0 FAIL、0 SKIP；spec 的 8 个 Requirement、25 个 Scenario 均有 PASS 验收用例；门禁与静态检查通过；追加覆盖率运行实测全仓语句覆盖率 90.3%（§5.6）；fresh 独立评审 0 Critical / 1 Important / 6 Minor 均已修复并回归，无阻塞项、无逃逸 bug。8.1–8.3 由 AI 完成；2026-12-26 用户确认 `[人写]` 3.1/4.1/5.1/5.2/5.3 完成状态、2.1/2.2 人工复审、1.1–1.4 与 8.4 并归档至 `openspec/changes/archive/2026-12-26-add-im-capability-policy/`（主 spec `openspec/specs/im-capability-policy/spec.md`，全部 35/35 任务勾选；`[人写]` 标记保留）。
- **残余风险**：
  - 真实 OS `SIGTERM` 退出码与端口释放由共享冒烟基线验证；未做容器级 `SIGKILL`/断电、备份恢复、长时间稳定性与超 10 万版本容量压测、连接池耗尽注入与人工渗透（§5.5）。
  - 覆盖率仅为本次实测（90.3%），尚无 `make check-tests` 阈值门禁；`capabilityPolicyRuleKey`/`capabilityPolicyRuleEqual` 同长度非空规则比较路径 0.0% 未覆盖，且未做分支覆盖率与 mutation 测试，判别力结论仍以关键用例静态三问抽审为主（§5.6、§9）。
  - 测试报告 stats 与矩阵的自动核对脚本（I5 task 6.3）尚未落地，当前由真实日志 + 一次性同口径统计 + 人工核对；报告全量核对已在提交前完成。
  - B7 语音入口尚未实现，B3 仅覆盖判定语义；B4–B7 能力入口接入后需补各自端到端测试。
  - 2.1/2.2 迁移核心约束/授权 hunk 与 `[人写]` 核心已于 2026-12-26 经人工复审/确认并归档；后续修改仍须按 `[人写]`/`[AI写]` 分工执行。
- **签署**：

| 角色 | 姓名/标识 | 结论 | 日期 |
|---|---|---|---|
| 开发与测试执行 | AI（Claude Code） | 本次全量运行与证据留存完成，提交人工复核 | 2026-12-26 |
| 独立评审 | fresh reviewer（AI） | 0 阻塞 / 1 Important / 6 Minor，已全部修复并回归 | 2026-12-26 |
| 用户/负责人验收 | 用户 | 确认 `[人写]` 完成状态、2.1/2.2 人工复审、8.4 与归档（2026-12-26） | 2026-12-26 |

## 11. 附件与证据

- 本报告：[docs/test-reports/2026-12-26-add-im-capability-policy.md](2026-12-26-add-im-capability-policy.md)
- 本次全量 verbose 日志：[evidence/2026-12-26-add-im-capability-policy-go-test-verbose.txt](evidence/2026-12-26-add-im-capability-policy-go-test-verbose.txt)（完整 `go test -race -count=1 -v ./...` 输出，exit 0）
- 本次统计输出：[evidence/2026-12-26-add-im-capability-policy-stats.md](evidence/2026-12-26-add-im-capability-policy-stats.md)（与 §5.2 逐字一致）
- 本次门禁与缺环境日志：[evidence/2026-12-26-add-im-capability-policy-gates.txt](evidence/2026-12-26-add-im-capability-policy-gates.txt)
- 本次覆盖率实测证据：[evidence/2026-12-26-add-im-capability-policy-coverage.txt](evidence/2026-12-26-add-im-capability-policy-coverage.txt)（命令、`go test -cover` 原始输出、合并 profile 口径、包/文件/函数覆盖率与未覆盖 block）
- 任务清单、测试矩阵与证据表：[openspec/changes/archive/2026-12-26-add-im-capability-policy/tasks.md](../../openspec/changes/archive/2026-12-26-add-im-capability-policy/tasks.md)
- 规格与场景：[spec.md](../../openspec/specs/im-capability-policy/spec.md)
- 设计与测试计划：[design.md](../../openspec/changes/archive/2026-12-26-add-im-capability-policy/design.md)
- 契约核对：[contracts.md](../contracts.md) 与 [`contracts/im-capability-policy.json`](../../contracts/im-capability-policy.json)
- 接口使用说明：[api.md](../api.md)；缺陷/踩坑台账：[bugs.md](../bugs.md)
- 数据库所有权/约束说明：[database.md](../database.md)
- 报告规则与模板：[testing-standards.md](../standards/testing-standards.md) §8.1、[test-report.md](../templates/test-report.md)
- 独立评审：2026-12-26 fresh reviewer，0 Critical / 1 Important / 6 Minor（无逃逸 bug，全部已修复并回归）。
- 共享真实进程冒烟（独立运行，真实 OS `SIGTERM` 与 B1/B2/B3 进程级证据）：[2026-12-26-add-gateway-smoke.md](2026-12-26-add-gateway-smoke.md)、[evidence/2026-12-26-gateway-smoke.txt](evidence/2026-12-26-gateway-smoke.txt)
