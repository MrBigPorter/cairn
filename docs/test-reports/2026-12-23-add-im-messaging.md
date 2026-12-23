# 测试报告：add-im-messaging（IM B2 会话与消息主链，2026-12-24 全量运行）

> 本报告只记录 2026-12-24 这一次全量自动化运行；第 5–7 节与第 9 节的所有 PASS/FAIL 结论只来自本次 verbose 日志 [2026-12-24-add-im-messaging-go-test-verbose.txt](evidence/2026-12-24-add-im-messaging-go-test-verbose.txt)。没有日志支撑的手工操作不写成 PASS，统一按「未验证 + 原因」记录。报告结构与字段遵循 [testing-standards.md](../standards/testing-standards.md) §8.1 与 [test-report 模板](../templates/test-report.md)。

## 1. 基本信息

| 项 | 值 |
|---|---|
| 变更 / OpenSpec change | `add-im-messaging`（capability `im-messaging`） |
| 阶段 / 风险档位 | IM B2 / L2（迁移、事务/并发/幂等、最小权限） |
| 运行日期 | 2026-12-24 01:21:49–01:22:23（本机时间，wall 34s） |
| 代码基线 | `48885f7`（`docs(im): record B2 verification report and acceptance evidence`）；本次运行工作区 HEAD `d346caf`（ADR 文档修订），`go/` 与 `contracts/` 自 `48885f7` 起无改动。`c11cec4` 改测试标准、报告模板、`api.md`、`bugs.md`、本报告及关联索引/任务文档与证据，不改 `go/`、`contracts/`；`7d24985` 同步归档引用；`d346caf` 仅改 `docs/adr/0000-tech-stack.md` |
| 仓库 / 分支 | `cairn` / `docs/im-identity-normalization` |
| 执行人 | AI（Claude Code） |
| 独立评审 | 2026-12-23 fresh reviewer（AI），审查最终工作区 diff、验收标准与风险表：0 Critical / 0 Important / 2 Minor，无阻塞项、无逃逸 bug；两条 Minor 已澄清/补注释并回归（见 §8.2） |
| 结果摘要 | 本次全量 35 包（30 `ok` + 5 `no test files`）、401 顶层测试（393 唯一名）/1517 RUN、0 FAIL、0 SKIP，exit 0；Requirement 3/3、Scenario 12/12 有验收用例；8.4 已于 2026-12-24 经人工确认勾选并归档，`[人写]` 核心 4.1/4.3/5.1/5.3 复选框保持未勾选（完成状态以人工确认为准） |

## 2. 测试范围与依据

- **需求 / 验收标准**：[spec.md](../../openspec/changes/archive/2026-12-24-add-im-messaging/specs/im-messaging/spec.md) 的 3 个 Requirement / 12 个 Scenario——会话基础与单聊唯一性、消息发送/分页与不可变存储、消息请求幂等。
- **设计 / 任务**：[proposal.md](../../openspec/changes/archive/2026-12-24-add-im-messaging/proposal.md)、[design.md](../../openspec/changes/archive/2026-12-24-add-im-messaging/design.md)、[tasks.md](../../openspec/changes/archive/2026-12-24-add-im-messaging/tasks.md)（第 7 节测试任务与七维矩阵、证据表）。
- **测试范围**：IM B2 六条 HTTP 路由（创建通用会话、单聊 get-or-create、会话列表、会话详情、消息发送、历史查询）、GORM 仓储与 PostgreSQL 17 `0003_im_messaging_baseline` 迁移、领域校验与类型化 payload/meta、请求幂等与事务边界、网关 `app.BuildServerOptions` 装配与路由保护、默认适配器（`SystemClock`、`UUIDv7Generator`、`AllowAllSendPolicy`、`NoopMessageEventRecorder`）及契约同步。
- **不在本次范围**：B3 策略配置、B4 durable outbox/实时推送、B5 群组生命周期、B6 已读/消息动作、B7 附件/语音信令、真实外部模型/AI 服务、生产部署、长时间容量压测与人工渗透测试。
- **依据文档**：[testing-standards.md](../standards/testing-standards.md)、[development-loop.md](../standards/development-loop.md)、[go-engineering.md](../standards/go-engineering.md)、[architecture.md](../architecture.md) §8.1、[contracts.md](../contracts.md)、[database.md](../database.md)、[api.md](../api.md)、[bugs.md](../bugs.md)。
- **脱敏声明**：本报告与附件不包含真实 API Key、令牌、签名密钥、数据库密码、消息正文、幂等键原文或请求体原文；测试只使用合成 fixture 与测试标记，不连接开发库业务表，不打印 `.env`/`.env.prod` 内容。

## 3. 测试计划摘要

按 [tasks.md](../../openspec/changes/archive/2026-12-24-add-im-messaging/tasks.md) 第 7 节与 design 测试计划执行：

1. **正面**：四类会话创建、单聊 get-or-create、成员可见详情/keyset 列表、七类消息存储与规范化、同请求重放、历史无游标/after/before 分页、契约 JSON 枚举/限制/路由/响应形态对齐、网关六路由受保护装配。
2. **反面**：畸形/未知字段/非法枚举/超长文本/超 1 MiB/非法引用/自聊/跨 app 或禁用参与者/缺失或非法幂等键/游标或 limit 错误/403/404/409，并断言无消息、seq、幂等、事件、分配器残留。
3. **对抗**：真实 PostgreSQL 17 多实例并发发送/同键并发/异内容冲突/并发单聊；10 万消息/会话 `EXPLAIN (ANALYZE, BUFFERS)` 索引验证与并发追加翻页；IDOR/跨 app/非成员已知幂等键、禁言边界与角色豁免、策略拒绝、SQL 注入参数化、日志/响应/错误脱敏 marker 扫描；`goleak`。
4. **补充**：事件端口失败/取消/DB 故障/关闭在途发送回滚与无跳号；迁移 up/down/再 up、dirty 恢复、最小权限；缺 `TEST_DATABASE_URL` 单跑 skip 与 `make test` 显式失败；`-race -count=1` 全量回归与 fresh 独立评审。

- **测试分层**：domain 表驱动纯单测；service fake 端口单测；repository/迁移/并发/故障/数据量/安全用临时 PostgreSQL 17 集成测试；handler 用 `httptest` 完整链路；`test/contract` 读取 `contracts/im-messaging.json`；`test/architecture` 与 `apps/gateway/app` 验证装配和依赖规则。
- **未执行项**：覆盖率百分比、mutation 变异测试、`make verify`/`make check`/`make check-matrix`/`make check-tests`/`make check-report` 与 `scripts/test-report-stats.sh`（随 I5 task 6.3 未落地）、真实 OS `SIGTERM` 进程退出、容器级 `SIGKILL`/断电/备份恢复、长稳压测、人工渗透、连接池耗尽 503 注入；逐项原因见 §5.5。

## 4. 环境与配置

| 项 | 值 |
|---|---|
| 操作系统 / 架构 | macOS（Darwin 25.6.0），arm64 |
| Go / Python | Go 1.27.4；本变更不涉及 Python |
| 数据库 | 与 compose 同源的 PostgreSQL 17.7（Debian 17.7-3.pgdg13+1）；由 `.env` 静默提供 `TEST_DATABASE_URL`/`GATEWAY_DATABASE_URL`，报告不记录连接串 |
| 测试库 / 迁移版本 | 每个集成用例创建随机命名临时数据库并执行全部迁移（含 `0003_im_messaging_baseline`），在 `t.Cleanup` 中 `DROP DATABASE ... WITH (FORCE)`；不读写开发库业务表 |
| 身份配置 | 测试内构造合成 `requestcontext.Identity`/JWT/API Key；网关与迁移测试使用合成强配置，不读取密钥值到报告 |
| 外部依赖 | 不启用 AI/Python；DB 不可用、事件端口失败、超时/取消与关闭在途请求通过注入端口/取消上下文/关闭流程验证 |
| 全量命令 | `cd go && set -a && source ../.env && set +a && go test -race -count=1 -v ./...`（`source` 在命令内静默加载，不打印值） |
| 证据日志 | [evidence/2026-12-24-add-im-messaging-go-test-verbose.txt](evidence/2026-12-24-add-im-messaging-go-test-verbose.txt)（约 244 KB，本次完整 verbose 日志）；统计输出 [evidence/2026-12-24-add-im-messaging-stats.md](evidence/2026-12-24-add-im-messaging-stats.md) |

## 5. 执行结果

### 5.1 运行信息与复现

- 命令：`cd go && set -a && source ../.env && set +a && go test -race -count=1 -v ./...`
- 退出码：`0`
- 运行时间：2026-12-24 01:21:49–01:22:23（本机时间，wall 34s）；`test/integration` 耗时 18.364s，为最慢包
- 完整 verbose 日志：[evidence/2026-12-24-add-im-messaging-go-test-verbose.txt](evidence/2026-12-24-add-im-messaging-go-test-verbose.txt)
- 统计口径：本次统计块按 [testing-standards.md](../standards/testing-standards.md) §8 与 homework4 `scripts/test-report-stats.sh` 相同口径，从上述真实 verbose 日志生成并逐字核对（人工核对，脚本尚未运行）；Cairn 的 `scripts/test-report-stats.sh` 与 `make check-report` 随 I5 task 6.3 尚未落地，本轮不新增脚本，脚本输出留存于 [evidence/2026-12-24-add-im-messaging-stats.md](evidence/2026-12-24-add-im-messaging-stats.md)。

### 5.2 结果总览

<!-- stats:begin -->
| 口径 | 数量 |
|---|---:|
| 顶层测试 | 401 |
| 子测试 | 1116 |
| 合计 RUN | 1517 |
| PASS | 1510 |
| FAIL | 0 |
| SKIP | 0 |

| 包 | 顶层用例 | 结果 |
|---|---:|---|
| `github.com/MrBigPorter/cairn/go/cmd/gateway` | 0 | no test files |
| `github.com/MrBigPorter/cairn/go/cmd/identityctl` | 0 | no test files |
| `github.com/MrBigPorter/cairn/go/cmd/migrate` | 0 | no test files |
| `github.com/MrBigPorter/cairn/go/internal/apps/gateway/app` | 13 | ok |
| `github.com/MrBigPorter/cairn/go/internal/apps/gateway/router` | 11 | ok |
| `github.com/MrBigPorter/cairn/go/internal/apps/identityctl/app` | 6 | ok |
| `github.com/MrBigPorter/cairn/go/internal/apps/migrate/app` | 1 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/audit/adapter` | 2 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/identity/domain` | 21 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/identity/handler` | 25 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/identity/repository` | 12 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/identity/repository/model` | 0 | no test files |
| `github.com/MrBigPorter/cairn/go/internal/modules/identity/service` | 25 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/identity/token` | 5 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/im/adapter` | 4 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/im/domain` | 18 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/im/handler` | 32 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/im/repository` | 13 | ok |
| `github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model` | 0 | no test files |
| `github.com/MrBigPorter/cairn/go/internal/modules/im/service` | 39 | ok |
| `github.com/MrBigPorter/cairn/go/internal/platform/apperror` | 5 | ok |
| `github.com/MrBigPorter/cairn/go/internal/platform/config` | 26 | ok |
| `github.com/MrBigPorter/cairn/go/internal/platform/database` | 21 | ok |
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
| `github.com/MrBigPorter/cairn/go/test/contract` | 4 | ok |
| `github.com/MrBigPorter/cairn/go/test/integration` | 58 | ok |
<!-- stats:end -->

统计块说明：

- 本次全量 0 失败、0 SKIP：日志中无 `--- FAIL`、`--- SKIP`、包级 `FAIL` 或 panic；35 包中 30 个 `ok`、5 个 `no test files`（`cmd/gateway`、`cmd/identityctl`、`cmd/migrate` 仅入口 `main`；`identity/repository/model`、`im/repository/model` 仅 GORM 模型定义，实际映射由各自 repository 与集成测试覆盖）。
- 顶层测试 401 与唯一名 393 的差异：7 个测试名跨包重名——`TestRun_RejectsInvalidConfigurationWithoutLeakingSecrets` 出现 3 次（`apps/gateway/app`、`apps/identityctl/app`、`apps/migrate/app`），`TestTransactor_CommitsSuccessfulCallback`、`TestTransactor_MapsCommitFailureWithoutLeakingCause`、`TestTransactor_PassesThroughCallbackDomainErrorWithoutMapping`、`TestTransactor_PreservesCallbackErrorWhenRollbackFails`、`TestTransactor_RejectsNilDB` 与 `TestWriteError_LogsSafeFieldsForInternalErrors` 各出现 2 次；日志按 401 次运行计数。第 6 节 B2 验收用例（139 个运行实例）+ 全仓回归表（262 个运行实例）合计 401 个运行实例。
- RUN 1517 与 PASS 1510 相差 7：日志有 7 条三级嵌套子测试的 `--- PASS` 行缩进 8 个空格，而统计脚本正则只匹配顶层与一级子测试（4 空格缩进）的 PASS 行；顶层与子测试 RUN 行全部计入。0 FAIL / 0 SKIP 与全部包 `ok` 是结果判定依据，不靠 PASS 数补齐。

### 5.3 失败项

本次全量 0 FAIL / 0 SKIP，无失败日志原文可记录。评审发现 2 条 Minor 属建议项，无行为影响，见 §8.2；未执行/未采集项见 §5.5，均不属于本次测试失败。

### 5.4 门禁与静态检查

以下检查在本次重跑的工作区执行（2026-12-24，HEAD `d346caf`；`go/` 与 `contracts/` 自代码基线 `48885f7` 起无改动），命令与关键输出见 [evidence/2026-12-24-add-im-messaging-gates.txt](evidence/2026-12-24-add-im-messaging-gates.txt)：

| 检查 | 命令 | 结果 |
|---|---|---|
| 格式 | `test -z "$(gofmt -l go)"` | 无输出，exit 0 |
| 静态检查 | `cd go && go vet ./...` | 无输出，exit 0 |
| 全量测试（真实 PG17 + race） | `cd go && set -a && source ../.env && set +a && go test -race -count=1 -v ./...` | exit 0；401 顶层测试 / 1517 RUN / 0 FAIL / 0 SKIP，见 §5.2 |
| 文档检查 | `make docs-check` | `docs-check: OK`，exit 0 |
| OpenSpec 校验 | `make validate-spec` | 所有活跃 change 均 valid，exit 0（`add-im-messaging` 已归档，不在活跃列表） |
| 单变更严格校验 | `openspec validate add-im-messaging --strict` | 不适用（已归档）；归档前为 `Change 'add-im-messaging' is valid`，归档后命令返回 `Unknown item 'add-im-messaging'` |
| 架构门禁 | `make arch-check` | `ok github.com/MrBigPorter/cairn/go/test/architecture`，exit 0 |
| 空白/冲突检查 | `git diff --check` | 无输出，exit 0 |
| 缺环境失败行为 | `env -u TEST_DATABASE_URL -u GATEWAY_DATABASE_URL make test` | exit 2；输出 `TEST_DATABASE_URL is required for make test` 与 `make: *** [test] Error 1` |
| 缺环境单跑 skip | 不设置 `TEST_DATABASE_URL`，`go test -race -count=1 ./test/integration -run TestIMMessagingLeavesNoGoroutines` | exit 0；两个子测试显式 `skipping PostgreSQL integration test: TEST_DATABASE_URL is not set; PostgreSQL integration tests require it`（该次单跑不计入 §5.2 全量 0 SKIP） |

### 5.5 未执行 / 未采集项

| 项 | 状态 | 原因 / 后续落点 |
|---|---|---|
| 覆盖率百分比 / 分支覆盖 | 未验证 | `make check-tests` 与覆盖率门禁随 I5 task 6.3 未落地；本轮不编造百分比 |
| mutation 变异测试 / 改坏实现必变红的实跑 | 未验证 | 本轮不改 `go/` 实现，仅对关键用例做静态「审测试三问」抽审（§9）；未运行变异工具 |
| `make verify`、`make check`、`make check-matrix`、`make check-tests`、`make check-report`、`scripts/test-report-stats.sh` | 未验证 | 以上命令/脚本随 I5 task 6.3 尚未落地；本报告未声称它们已运行，stats 按同口径一次性核对并留存输出 |
| 真实 OS `SIGTERM` 进程退出码与端口释放（L2 运行时探针） | 未验证 | 本次通过取消 server context 的进程内优雅关闭/强制超时测试验证行为；未启动独立 gateway 进程发送 OS 信号，未采集真实退出码与端口释放 |
| 连接池耗尽 / 过载 503 探针 | 未验证 | 并发用例用 4 实例 × MaxConns=8 验证排队成功，未注入超过池上限的流量并断言 503 |
| 容器级 `SIGKILL`、整机断电、备份恢复 | 未验证 | 本轮不执行容器编排与杀进程演练；事务原子性与迁移 dirty 恢复由数据库回滚与迁移测试覆盖，不等同于断电演练 |
| 长时间稳定性与超过 10 万行容量压测 | 未验证 | 仅做 10 万行 `EXPLAIN`、keyset 列表与并发追页，未做长时间持续负载 |
| 人工安全渗透 / 真实外部模型 | 未验证 | 不在 B2 范围；无 AI/Python 服务接入 |
| 429 限流 / 队列积压 | 未验证 | 属平台中间件既有回归范围，B2 未新增队列/限流路径 |

## 6. 需求-用例-结果追踪矩阵

### 6.1 阅读约定

- **用例 ID**：`TC-B2-<域>-<三位序号>`（`CONV` 会话、`MSG` 消息、`IDEM` 幂等、`OPS` 运维/装配/契约）；一个 TC 对应一个可读验收点，可关联多个顶层测试。
- **默认前置条件**：除行内另注外，均包含在 §5.1 全量命令中——domain 用纯单测；service 用 fake 端口；repository/迁移/并发/故障/数据量/安全用真实 PostgreSQL 17 随机命名临时库并迁移到最新版本；handler 用 `httptest` 完整链路；所有测试合成 app/principal/UUID/消息内容，`t.Cleanup` 清理资源。
- **输入/步骤**：留 `—` 表示没有额外命令/参数，直接由全量运行中的自动化用例执行；并发用例注明 goroutine 数、独立实例数与同步原语。
- **预期结果**：取自 [spec.md](../../openspec/changes/archive/2026-12-24-add-im-messaging/specs/im-messaging/spec.md) 与 [testing-standards.md](../standards/testing-standards.md) §5 对应维度的可观察行为，不写实现细节。
- **本次实际 / 判定**：只依据本次 verbose 日志；失败行应保留实际值，本次 21 条 TC 均为 PASS。
- **顶层测试归属**：每个 B2 顶层测试至少出现一次且只归入一个主用例或全仓回归表。跨包同名测试按包分别归入：`im/repository` 的 5 个 Transactor 测试在 B2 验收用例中，`identity/repository` 的同名测试在全仓回归表中，以包路径区分；这是唯一的重名重叠。B2 验收用例 139 个运行实例，全仓回归表 262 个运行实例，合计 401，与 §5.2 一致。
- **全仓回归表**：§6.3 列出日志中其余顶层测试，仅证明未引入回归，不作为 B2 验收结论。

### 6.2 按 Requirement / Scenario 分组的验收用例

### 6.2.1 Requirement: 会话基础与单聊唯一性

| `TC-B2-CONV-001` | Scenario: 四种会话类型按规则创建 | 真实 PG17 临时库（迁移至 0003）或 fake 端口单测；合成 app/participant | — | 会话均为 ACTIVE；GROUP 创建者 OWNER、其余成员 MEMBER；SUPPORT/BUSINESS 初始成员及单聊双方为 MEMBER；只有 BUSINESS 保存成对外部引用；DIRECT 响应 200 且返回同一会话 | `TestCreateConversation_CreateAllTypes`、`TestCreateConversation_NormalizesAndDedupesMembers`、`TestGetOrCreateDirectConversation_NormalizesPairInTransaction`、`TestGetOrCreateDirectConversation_CanonicalizesUUIDInputs`、`TestConversationCreationRepository_CreateConversation`、`TestConversationType_ValidAndRules`、`TestConversationStatus_ValidAndActive`、`TestMemberRole_Valid`、`TestConversationEntity_Active`、`TestBuildInitialMembers_NormalizesUUIDCaseForDedupAndOwner`、`TestHandler_CreateGeneralConversation`、`TestHandler_GetOrCreateDirectConversation` | PASS（12 个测试全部通过；真实仓储用例覆盖四类会话创建与角色/外部引用） | PASS |

| `TC-B2-CONV-002` | Scenario: 非法创建参数被拒且无写入 | fake 端口单测 / httptest；真实 PG17 仓储校验用例 | — | 未知字段/类型、自聊、非 BUSINESS 带外部引用、BUSINESS 缺任一引用、初始成员超 50、禁用/跨 app 参与者均返回 400 INVALID_REQUEST；不写入会话、成员或分配器行；端口失败不产生部分写入且不泄露内部原因 | `TestConversationValidation_ExternalReference`、`TestConversationValidation_Name`、`TestCreateConversation_RejectsInvalidInput`、`TestNormalizeInitialMembers_FiltersDuplicatesAndEnforcesLimit`、`TestBuildInitialMembers_RejectsInvalidMember`、`TestGetOrCreateDirectConversation_RejectsInvalidTarget`、`TestGetOrCreateDirectConversation_PropagatesPortErrors`、`TestCreateConversation_PropagatesPortErrors`、`TestHandler_CreateConversationRejectsInvalidRequestsBeforeService`、`TestHandler_DirectConversationRejectsInvalidRequestsBeforeService` | PASS（10 个测试全部通过） | PASS |

| `TC-B2-CONV-003` | Scenario: 单聊并发创建只产生一个会话 | 真实 PG17 临时库；64 个 goroutine、4 个独立 service/repository 实例、同步原语门闩同时发起 | — | 并发 get-or-create 只存在一个该对参与者的 ACTIVE 单聊，两名成员均为 MEMBER，仅一行分配器；所有成功响应返回同一会话 ID；已存在后再次发起返回同一会话 | `TestConcurrentDirectGetOrCreate` | PASS（64 并发/4 实例仅 1 个 DIRECT 会话、2 个 MEMBER、1 行分配器；重复发起同 ID） | PASS |

| `TC-B2-CONV-004` | Scenario: 会话列表与详情仅对成员可见 | 真实 PG17 临时库（含 10 万会话批量数据）或 fake 端口；成员/非成员/归档会话 | — | 成员获得按最近活动时间与会话 ID keyset 分页的列表（默认 20、1–100）与按 (conversation_id, last_seq) 派生的最后消息，无快照/未读；详情含角色与禁言截止时间；非成员、未知与归档会话统一 404 NOT_FOUND，不泄露存在性或内容；10 万会话查询计划命中索引且无 Seq Scan，响应受限 | `TestGetConversation_ReturnsVisibleDetail`、`TestGetConversation_FoldsHiddenConversationsToNotFound`、`TestGetConversation_PropagatesQueryErrors`、`TestListConversations_DefaultsLimitAndBatchesLastMessages`、`TestListConversations_LeavesLastMessageNilWhenBatchOmitsEntry`、`TestListConversations_RejectsInvalidCursorAndLimit`、`TestListConversations_PassesCursorAndLimit`、`TestListConversations_SkipsLastMessagesWhenNoPositiveSeq`、`TestListConversations_PropagatesQueryErrors`、`TestHandler_ListConversationsReturnsKeysetPage`、`TestHandler_ListConversationsReturnsEmptyArrayNotNull`、`TestHandler_ListConversationsParsesCursorAndLimit`、`TestHandler_ListConversationsRejectsInvalidQueryBeforeService`、`TestHandler_ListConversationsRejectsMalformedRawQuery`、`TestHandler_GetConversationReturnsDetail`、`TestHandler_GetConversationReturnsEmptyMembersArrayNotNull`、`TestHandler_ConversationDetailRejectsInvalidIDBeforeService`、`TestConversationQueryRepository_FindConversationMemberAndMembers`、`TestConversationQueryRepository_ListConversationsKeysetAndLastMessages`、`TestConversationListKeyset100k` | PASS（20 个测试全部通过；10 万会话首页与游标页命中 idx_conversation_sequences_app_activity，无 Seq Scan） | PASS |

| `TC-B2-CONV-005` | 支撑：会话基础与单聊唯一性 | 纯单测 / fake 端口 / httptest；真实 PG17 临时库（参与者投影读取） | — | 领域枚举、状态、参与者投影与中性端口契约正确；缺身份或不完整身份 401；领域与平台错误映射统一信封且不泄露内部细节；参与者适配器正确翻译不存在与存储错误 | `TestDomainError_SentinelsWrappingAndRedaction`、`TestErrorCode_Valid`、`TestParticipantType_Valid`、`TestParticipantStatus_ValidAndActive`、`TestParticipantEntityHasProjectionFieldsOnly`、`TestDomainPorts_NeutralContractsAndFakes`、`TestParticipantAdapter_MapsEnsureParticipantProjection`、`TestParticipantAdapter_TranslatesStoreErrors`、`TestParticipantAdapter_FindParticipantNotFound`、`TestParticipantRepository_FindParticipantByID`、`TestHandler_AllRoutesFailClosedWithoutIdentity`、`TestHandler_RequireIdentityRejectsIncompleteIdentity`、`TestHandler_ConversationErrorsUseUnifiedEnvelope`、`TestHandler_ErrorForMapsDomainAndPlatformErrors` | PASS（14 个测试全部通过） | PASS |

### 6.2.2 Requirement: 消息发送、分页与不可变存储

| `TC-B2-MSG-001` | Scenario: 消息类型、内容与 meta 校验 | 纯单测 / httptest；真实 PG17 HTTP 全链路（非法请求无残留） | — | 合法 TEXT/IMAGE/AUDIO/VIDEO/FILE/LOCATION 与类型化 meta 通过，SYSTEM 仅受信内部路径且发送者为空；未知字段/类型、公共 SYSTEM、空/超 64 KiB 文本、未知/类型错误/超 8 KiB 规范化 meta、非法或缺失 Idempotency-Key 返回 400（请求体超 1 MiB 返回 413），不写消息、不推进 seq；响应含 is_self 与规范化 content/meta | `TestMessageValidation`、`TestMessageValidation_CanonicalMetaLimitBoundary`、`TestMessageType_ValidAndSystem`、`TestIdempotencyKeyValidation`、`TestSendMessage_RejectsInvalidInputBeforeTransaction`、`TestHandler_SendMessageRejectsInvalidJSONAndSystemBeforeService`、`TestHandler_SendMessageValidatesIdempotencyKey`、`TestHandler_SendMessageAcceptsIdempotencyKeyBoundaries`、`TestHandler_SendMessageRejectsInvalidConversationIDBeforeService`、`TestHandler_BodyLimitReturnsPayloadTooLarge`、`TestHandler_SendMessageBodyLimitReturnsPayloadTooLarge`、`TestIMMessaging_HTTPRejectsInvalidRequestsWithoutResidue` | PASS（12 个测试全部通过；非法请求后无消息/seq/幂等残留） | PASS |

| `TC-B2-MSG-002` | 支撑：消息发送、分页与不可变存储（发送成功响应与事务顺序） | fake 端口单测 / httptest；真实 PG17 事务顺序用例 | — | 服务端生成 UUIDv7 消息 ID 与字符串消息类型；同一事务内分配 seq、插入消息、写入幂等占位并调用事件端口后提交；首次 201、重放 200；响应含 is_self 与规范化 content/meta；错误统一信封 | `TestSendMessage_CreatesMessageInTransactionOrder`、`TestHandler_SendMessageMapsPayloadAndReturnsCreated`、`TestHandler_SendMessageReplayReturnsOK`、`TestHandler_SendMessageMapsErrorsToUnifiedEnvelope`、`TestUUIDv7Generator_ProducesCanonicalVersion7Identifiers` | PASS（5 个测试全部通过） | PASS |

| `TC-B2-MSG-003` | Scenario: 并发发送产生无缺口单调 seq | 真实 PG17 临时库；64 个 goroutine、4 个独立实例、不同幂等键、同步原语同时发送；`-race -count=1` | — | 成功消息获得连续唯一会话内 seq（1..N），消息/seq 集合与数量一致，无重复/缺口；消息、幂等与事件数一致；无 DATA RACE | `TestConcurrentSendSeqContiguous` | PASS（64 并发/4 实例：seq=1..64 连续，last_seq=64，消息/幂等/事件各 64，无 DATA RACE） | PASS |

| `TC-B2-MSG-004` | Scenario: 拒绝与失败回滚无副作用 | fake 端口 / httptest；真实 PG17 注入事件失败、取消/超时、关闭连接池；禁言与策略用例 | — | 未认证/禁用身份 401；未知/归档/非成员 404 且不区分原因；禁言/策略 403；事件失败、DB 故障、取消/超时整事务回滚，无消息/seq/幂等占位/事件残留，后续成功发送不跳号；OWNER/ADMIN 免全员禁言但仍受个人禁言约束，muted_until 边界解除；关闭在途场景见 TC-B2-OPS-003 | `TestSendMessage_NotFoundFoldsConversationAndMemberFailures`、`TestSendMessage_ForbiddenPathsRollbackPlaceholder`、`TestSendMessage_MuteBoundariesAllowSend`、`TestSendMessage_EventFailureReturnsErrorWithoutResult`、`TestSendMessage_IDGenerationFailureSkipsTransaction`、`TestSendMessage_ReplayMissingMessageIsUnavailable`、`TestSendTransactionRollbackOnEventFailure`、`TestSendRollbackOnCancel`、`TestPersistenceUnavailable`、`TestMutedAndPolicyDenied`、`TestConversationMember_MutedAtBoundary` | PASS（11 个测试全部通过；注入失败/取消/故障后无残留且重试不跳号） | PASS |

| `TC-B2-MSG-005` | Scenario: 消息事实不可原地改写 | 真实 PG17 临时库（应用 0003 迁移后以运行时角色连接） | — | 运行时角色对 messages 执行 UPDATE/DELETE 被数据库拒绝；消息实体与响应只含核心消息事实，不含撤回、已读/未读、AI 来源、业务属性或会话快照字段 | `TestMessagingEntitiesStoreCoreFactsOnly`、`TestRuntimeRolePrivileges` | PASS（2 个测试全部通过；messages/message_idempotency 仅 SELECT/INSERT 生效） | PASS |

| `TC-B2-MSG-006` | Scenario: 历史分页按 seq 稳定返回 | fake 端口 / httptest；真实 PG17 临时库（10 万消息与并发追加） | — | 无游标返回最新 limit 条，after_seq 返回更大 seq，before_seq 返回更小 seq 中最近 limit 条，均按 seq 升序并带 has_more；limit 默认 50、范围 1–100；互斥游标/非法游标/limit 越界 400；非成员/未知 404；响应不含总数/未读；10 万行查询命中索引无 Seq Scan；并发追加期间翻页无重复/丢失 | `TestListHistory_DefaultsLimitAndMarksSelf`、`TestListHistory_PassesCursorsAndLimit`、`TestListHistory_RejectsInvalidCursorsAndLimit`、`TestListHistory_FoldsHiddenConversationsToNotFound`、`TestListHistory_PropagatesPortErrors`、`TestMessageHistoryRepository_ListHistoryPagination`、`TestHistoryExplain100k`、`TestHistoryConcurrentAppendStable`、`TestHandler_ListHistoryReturnsMessagesAndIsSelf`、`TestHandler_ListHistoryReturnsEmptyArrayNotNull`、`TestHandler_ListHistoryPassesCursorsAndLimit`、`TestHandler_ListHistoryRejectsInvalidQueryBeforeService`、`TestHandler_ListHistoryRejectsMalformedRawQuery`、`TestHandler_ListHistoryRejectsInvalidConversationIDBeforeService` | PASS（14 个测试全部通过；10 万行 EXPLAIN 命中 messages_conversation_seq_uq 无 Seq Scan；并发追加 8×30 条期间页内 seq 连续无重复） | PASS |

| `TC-B2-MSG-007` | 支撑：消息发送、分页与不可变存储（默认适配器与注入防护） | 纯单测 / fake 端口；真实 PG17 参数化查询用例 | — | B2 默认 SendPolicy 放行、no-op 事件端口无副作用（无 goroutine/内存 emit）；所有 SQL 参数化，恶意输入不改变表数据、不执行注入 | `TestAllowAllSendPolicy_AllowsAllRequests`、`TestNoopMessageEventRecorder_ReturnsNilWithoutMutatingEvent`、`TestSQLInjectionParameters` | PASS（3 个测试全部通过） | PASS |

| `TC-B2-MSG-008` | 支撑：消息发送、分页与不可变存储（仓储映射与事务器错误翻译） | 纯单测 / 真实 PG17 临时库（列类型往返与非法 UUID） | — | 数据库不可用、提交失败、回滚失败均映射为领域可翻译错误且不泄露驱动原因；回调领域错误原样透传；成功回调按事务提交；模型投影/JSONB/UUID 列映射正确 | `TestTransactor_MapsDatabaseUnavailableWithoutLeakingCause`、`TestTransactor_CommitsSuccessfulCallback`、`TestTransactor_PassesThroughCallbackDomainErrorWithoutMapping`、`TestTransactor_RejectsNilDB`、`TestTransactor_MapsCommitFailureWithoutLeakingCause`、`TestTransactor_PreservesCallbackErrorWhenRollbackFails`、`TestRepository_NilHandleReturnsServiceUnavailable`、`TestIMColumnProjections_UseBareDatabaseColumns`、`TestConversationFromModel_MapsUUIDAndNullableColumns`、`TestMessageFromModel_CopiesJSONBAndMapsNullableSender`、`TestMemberAndParticipantMappers_MapUUIDs`、`TestRepositoryColumnTypes_IMRoundTripAndInvalidUUID` | PASS（12 个测试全部通过） | PASS |

### 6.2.3 Requirement: 消息请求幂等

| `TC-B2-IDEM-001` | 支撑：消息请求幂等（幂等键与请求哈希规范化） | 纯单测（固定向量、长度前缀碰撞、字段变更与 SHA-256 断言） | — | 语义相同（不同 JSON 空白/字段顺序）请求哈希稳定；会话/类型/内容/meta 变化使哈希改变；长度前缀避免字段边界碰撞；幂等键以原始 SHA-256 哈希参与作用域 | `TestHashSendRequest_FixedVector`、`TestHashSendRequest_LengthPrefixesPreventFieldBoundaryCollision`、`TestHashSendRequest_ChangesWithNormalizedFields`、`TestHashIdempotencyKey_IsRawSHA256` | PASS（4 个测试全部通过） | PASS |

| `TC-B2-IDEM-002` | Scenario: 幂等重放与异内容冲突 | fake 端口单测 / 真实 PG17 临时库 | — | 首次 201；同键同哈希重放返回 200 与同一消息 ID、seq、content/meta，不新增消息/seq/幂等行；同键异哈希返回 409 CONFLICT，不写新消息/seq，原消息不变 | `TestSendMessage_ReplaysExistingMessage`、`TestSendMessage_RejectsDifferentRequestHash` | PASS（2 个测试全部通过） | PASS |

| `TC-B2-IDEM-003` | Scenario: 并发重复及异内容提交 | 真实 PG17 临时库；64 并发同键同请求 / 32 并发同键异请求、4 个独立实例、同步原语；`-race -count=1` | — | 同键同请求精确产生一条消息与一次 seq（一个 201、其余 200 同 ID/seq）；异请求至多一个成功、其余 409，最终仅一条消息与一个 seq；不同 principal/operation 作用域互不影响 | `TestConcurrentIdempotencySameKey`、`TestConcurrentIdempotencyConflict` | PASS（64 并发同键：1 次新建 + 63 次重放，1 条消息/seq=1；32 并发异内容：至多 1 个成功其余 409） | PASS |

| `TC-B2-IDEM-004` | Scenario: 幂等作用域隔离与拒绝不落记录 | fake 端口 / httptest；真实 PG17 临时库（跨 app/principal、非成员已知键、注入失败 marker 扫描） | — | 不同 principal 复用同一键互不影响；失败请求不留下幂等占位，修复条件后同键同请求可正常创建；非成员带已知幂等键折叠为 404 且无残留；原始幂等键、消息正文、meta、token、DSN、SQL、堆栈不出现在日志与响应中，日志仅含元数据 | `TestMembershipAndIdempotencyNoLeak`、`TestLogsRedactMessageAndKey`、`TestHandler_LogsMetadataOnlyWithoutPayloadOrIdempotencyKey` | PASS（3 个测试全部通过；成功与失败路径日志/响应 marker 扫描 0 命中） | PASS |

| `TC-B2-OPS-001` | 支撑：B2 迁移、约束与最小权限 | 真实 PG17 临时库（空库、失败注入、dirty 状态） | — | 空库 up/down/再 up 成功；同 app 复合外键、幂等延迟外键、类型化 meta/控制字符 CHECK、唯一与部分唯一索引生效；失败注入不留下半套 schema 且 dirty 可恢复；运行时角色仅获得必要表权限 | `TestIMB2MigrationUpDownUp`、`TestIMB2MigrationConstraints`、`TestIMB2MigrationFailureLeavesNoPartialSchemaAndRecoversDirty` | PASS（3 个测试全部通过） | PASS |

| `TC-B2-OPS-002` | 支撑：网关装配 IM 路由受保护 | 纯单测（网关 app 装配）；httptest | — | 六条 IM 路由挂载在受保护 `/v1` 组，缺少或非法身份被拒；服务错误返回统一信封且不泄露内部原因 | `TestBuildServerOptions_MountsIMRoutesBehindProtectedAuth`、`TestBuildServerOptions_IMRoutesReachWiredServiceWithoutLeakingCause` | PASS（2 个测试全部通过） | PASS |

| `TC-B2-OPS-003` | 支撑：关闭在途发送与 goroutine 生命周期 | 真实 PG17 临时库 + httptest + 网关关闭流程；`goleak` | — | 优雅关闭排空在途发送后再关闭资源，或超时取消并回滚在途事务；服务/handler 栈与网关优雅关闭后无 goroutine 泄漏 | `TestShutdownInFlightSend`、`TestIMMessagingLeavesNoGoroutines` | PASS（2 个测试全部通过；goleak 未发现泄漏） | PASS |

| `TC-B2-OPS-004` | 支撑：契约对齐与测试基础设施 | 读取 `contracts/im-messaging.json`；纯单测 | — | 契约 JSON 中的字符串枚举、限制、分页默认/上限、六条路由、状态码、响应形态与错误码与 domain/handler 一致；缺失 `TEST_DATABASE_URL` 时集成 helper 显式报错 | `TestIMMessaging_ContractEnumsLimitsAndPaginationMatchDomain`、`TestIMMessaging_ContractRoutesAndResponseShapesMatchHandler`、`TestIMMessaging_ContractMissingIdentityAndErrorCodesMatchHandler`、`TestRequireTestDatabaseURL_ExplicitlyFailsWhenUnset` | PASS（4 个测试全部通过） | PASS |

### 6.3 全仓回归用例（非本变更验收结论）

以下按包列出本次全量日志中除 B2 验收用例之外的其余顶层测试（262 个运行实例、259 个唯一名、25 个包行），全部 PASS，仅证明本次改动未引入既有行为回归；这些不是 B2 的验收结论。

| 包（相对 `go/`） | 自动化用例（本次全量日志 PASS） | 顶层数 | 判定 |
|---|---|---:|---|
| `go/internal/apps/gateway/app` | `TestRun_RejectsInvalidConfigurationWithoutLeakingSecrets`、`TestBuildServerOptions_MountsTokenExchangeAndProtectedAuth`、`TestBuildServerOptions_RejectsInvalidAuthConfigurationWithoutLeakingSecrets`、`TestNewServer_ConfiguresHTTPServerTimeouts`、`TestServer_GracefulShutdownDrainsInflightRequest`、`TestServer_ShutdownTimeoutCancelsInflightRequests`、`TestListenAndServe_ClosesResourcesOnListenError`、`TestNewServer_WiresMiddlewareInFixedOrder`、`TestNewServerWithOptions_MountsTokenAndProtectedRoutesBehindGlobalChain`、`TestNewServerWithOptions_ReadinessGateRunsBeforeAuthentication`、`TestNewServerWithOptions_RejectsProtectedRoutesWithoutAuth` | 11 | PASS |
| `go/internal/apps/gateway/router` | `TestHealth_ReturnsLivenessWithoutDependencies`、`TestReady_ReturnsReadyWhenProbePasses`、`TestReady_ConcurrentRequestsShareNoMutableState`、`TestReady_RedactsProbeFailure`、`TestReady_BoundsSlowProbe`、`TestBusinessRequest_Returns503WhenNotReadyWithoutSideEffects`、`TestHealth_RejectsUnsupportedMethodAndUnknownPath`、`TestEngine_RejectsTrailingSlashWithoutRedirect`、`TestNew_ValidatesOptions`、`TestRouter_FixedMiddlewareOrder`、`TestRouter_RequestIDLoggingAndPanicRecovery` | 11 | PASS |
| `go/internal/apps/identityctl/app` | `TestRun_IssueKeyPrintsPlaintextOnceToStdoutOnly`、`TestRun_AppSourceAndRevokeCommands`、`TestRun_ServiceErrorPrintsOnlySanitizedErrorAndClosesProvisioner`、`TestRun_RejectsInvalidArgumentsWithoutCallingProvisioner`、`TestRun_RejectsInvalidConfigurationWithoutLeakingSecrets`、`TestOpenProvisionerLoadsMigrationDatabaseConfig` | 6 | PASS |
| `go/internal/apps/migrate/app` | `TestRun_RejectsInvalidConfigurationWithoutLeakingSecrets` | 1 | PASS |
| `go/internal/modules/audit/adapter` | `TestAuditAdapter_EmitsTokenExchangeSuccessFields`、`TestAuditAdapter_EmitsFailureFieldsAndOmitsEmptyValues` | 2 | PASS |
| `go/internal/modules/identity/domain` | `TestAccountActiveFollowsStatus`、`TestAPIKeyStatus_ValidAndActive`、`TestAPIKey_GrantsScopesAndActiveState`、`TestAppActiveFollowsStatus`、`TestDomainPackagesStayFrameworkAndModuleIndependent`、`TestAuthorizationIdentity_AllowsMatchingTargets`、`TestAuthorizationIdentity_RejectsMismatches`、`TestSystemClockDefaultsToUTC`、`TestParseAPIKey_ValidFormat`、`TestParseAPIKey_RejectsMalformed`、`TestAPIKeyHash_ConstantTimeMatch`、`TestGenerateAPIKeyMaterial_ProducesUniqueParseableHighEntropyKeys`、`TestErrorCategoryOf_MapsIdentitySentinels`、`TestIdentityAssertionVerifierPortAcceptsContextAndReturnsAssertion`、`TestPrincipalActiveFollowsStatus`、`TestPrincipalType_Valid`、`TestProfileValidation`、`TestValidScope`、`TestValidSlug`、`TestStatus_ValidAndActive`、`TestValidSubject` | 21 | PASS |
| `go/internal/modules/identity/handler` | `TestHasQueryCredential_DetectsCredentialsUnderArbitraryNames`、`TestHasQueryCredential_AllowsOrdinaryDottedValues`、`TestAuthentication_ValidTokenResolvesServerIdentityAndOverwritesForgedHeaders`、`TestAuthentication_NonIMRouteAcceptsControlledScopeWithoutParticipantResolution`、`TestAuthentication_RejectsMissingMalformedAndInvalidCredentials`、`TestAuthentication_RejectsCredentialMixingAndQueryCredentials`、`TestAuthentication_RejectsDisabledOrMissingIdentities`、`TestAuthentication_RejectsMissingRequiredScopesWithForbidden`、`TestAuthentication_ContextAuthorizationEnforcesAppPrincipalAndParticipant`、`TestAuthentication_MapsLookupFailuresWithoutLeakingInternals`、`TestAuthentication_RejectsInvalidConfiguration`、`TestAuthentication_RejectsNilService`、`TestAuthentication_EmitsIdentityAuthFailedAuditWithoutLeakingCredentials`、`TestAuthentication_QueryCredentialRejectionDoesNotLogOrEchoMarker`、`TestErrorFor_MapsIdentityErrorsToContractCodes`、`TestErrorFor_PreservesExistingAppError`、`TestWriteError_LogsSafeFieldsForInternalErrors`、`TestTokenHandler_SuccessReturnsTokenResponseAndNoStore`、`TestTokenHandler_AllowsOptionalProfileOmitted`、`TestTokenHandler_RejectsStrictJSONViolations`、`TestTokenHandler_RejectsCredentialMixingAndQueryCredentials`、`TestTokenHandler_MapsServiceErrorsWithoutLeakingDetails`、`TestTokenHandler_RecordsProtocolRejectionAuditForCredentialAndJSONFailures`、`TestTokenHandler_SuccessDoesNotEmitProtocolRejectionAudit`、`TestTokenHandler_RejectsUnsupportedMethod` | 25 | PASS |
| `go/internal/modules/identity/repository` | `TestPrincipalFromModel_MapsUUIDAndNullableColumns`、`TestPrincipalFromModel_PreservesNilNullableColumns`、`TestAPIKeyFromModel_MapsUUIDAndScopesWithoutAliasing`、`TestAPIKeyFromModel_EmptyScopesStayNonNil`、`TestIdentityColumnProjections_UseBareDatabaseColumns`、`TestTransactor_MapsDatabaseUnavailableToIdentitySentinel`、`TestTransactor_CommitsSuccessfulCallback`、`TestTransactor_PassesThroughCallbackDomainErrorWithoutMapping`、`TestTransactor_RejectsNilDB`、`TestTransactor_MapsCommitFailureWithoutLeakingCause`、`TestTransactor_PreservesCallbackErrorWhenRollbackFails`、`TestRepository_NilHandleReturnsPersistenceUnavailable` | 12 | PASS |
| `go/internal/modules/identity/service` | `TestAuthenticationService_ResolvesIdentityAndSkipsAuditOnSuccess`、`TestAuthenticationService_NonParticipantRouteSkipsParticipantLookup`、`TestAuthenticationService_RejectionsPreserveOrderAndAuditFields`、`TestAuthenticationService_RecordRejectionAuditsWithoutIdentityFields`、`TestNewAuthenticationService_RejectsInvalidConfiguration`、`TestExchangeService_SuccessIssuesTokenAndCreatesProjection`、`TestExchangeService_IdempotentAndSharesWithinAppIsolatesAcrossApps`、`TestExchangeService_AlternativeVerifierAndControlledScopeWithoutIM`、`TestExchangeService_RejectsInvalidInputWithoutWrites`、`TestExchangeService_RejectsUnallowedScopesAndUnregisteredSources`、`TestExchangeService_RejectsInvalidAndInactiveCredentials`、`TestExchangeService_PersistenceFailuresPropagateAndRollbackSignal`、`TestNewExchangeService_RejectsMissingDependenciesAndInvalidKnownScopes`、`TestExchangeService_EmitsTokenExchangeAudit`、`TestExchangeService_RecordRejectionAuditsWithoutRequestFields`、`TestTrustedBackendAssertionVerifier_ReturnsVerifiedAssertion`、`TestAssertionVerifiers_RejectMalformedAssertionFields`、`TestAssertionVerifiers_AcceptBoundaryValues`、`TestNewAssertionVerifier_SelectsBackendAndGatesMockToDevTest`、`TestProvisioningService_CreateDisableAppAndAddSource`、`TestProvisioningService_RejectsInvalidAppAndSourceInput`、`TestProvisioningService_IssueAPIKeyReturnsPlaintextOnceAndStoresOnlyHash`、`TestProvisioningService_RejectsMalformedKeyInputsAndGeneratorFailures`、`TestProvisioningService_RevokeAPIKeyUsesInjectedClockAndPropagatesRepositoryErrors`、`TestNewProvisioningService_RejectsMissingRepositoryAndInvalidKnownScopes` | 25 | PASS |
| `go/internal/modules/identity/token` | `TestTokenIssuer_IssueAndVerifyClaims`、`TestTokenIssuer_ExpiryBoundary`、`TestTokenIssuer_RejectsTamperingWrongKeysAndAlgorithmConfusion`、`TestTokenIssuer_KIDRotationAndMultiInstanceVerification`、`TestTokenIssuer_RejectsInvalidConfigurationAndIssueInput` | 5 | PASS |
| `go/internal/platform/apperror` | `TestSpec_MatchesContracts`、`TestFromError_MapsKnownErrors`、`TestWriteHTTP_UnifiedErrorEnvelope`、`TestWriteHTTP_IncludesDetailsWhenSet`、`TestWriteHTTP_DoesNotWriteSecondEnvelope` | 5 | PASS |
| `go/internal/platform/config` | `TestLoad_AuthDefaults`、`TestLoad_AuthParsesPreviousVerifyKeysAndTTL`、`TestLoad_AuthRejectsInvalidValues`、`TestLoad_ProductionRejectsUnsafeAuthConfiguration`、`TestLoad_StagingRequiresExplicitAuthConfiguration`、`TestLoad_ProductionAcceptStrongAuthConfiguration`、`TestLoad_TrimsAppEnvBeforeProductionDotEnvGate`、`TestLoad_ProductionRejectsLowEntropySigningKeys`、`TestLoad_ProductionAcceptsExplicitKeyIDContainingDevPrefix`、`TestLoad_Defaults`、`TestLoad_AggregatesConfigurationErrors`、`TestLoad_IgnoresFutureAIProfileVariables`、`TestLoad_GatewayDoesNotReadMigrationDatabaseURL`、`TestLoad_LayerPrecedence`、`TestLoad_BundledGatewayConfigFile`、`TestLoad_ProductionSkipsDotEnvLayer`、`TestLoad_ProductionRejectsUnsafeConfiguration`、`TestLoad_ProductionAcceptsStrongConfiguration`、`TestLoad_RejectsInvalidDatabaseURLWithoutLeakingValue`、`TestLoad_EnforcesTimeoutAndPoolInvariants`、`TestLoad_ValidatesMiddlewareBudgetRateLimitAndCORS`、`TestLoad_ParsesRateLimitAndCORSOrigins`、`TestLoad_RejectsInvalidHTTPAddress`、`TestLoadMigration_DefaultsAndIsolation`、`TestLoadMigration_ProductionRejectsDefaultPassword`、`TestSecretValues_IncludesDSNAndPassword` | 26 | PASS |
| `go/internal/platform/database` | `TestOpen_RejectsInvalidURLWithoutLeakingCredentials`、`TestOpen_ReturnsLazyGORMHandleWithSilentLoggerAndNoDefaultTransaction`、`TestNewCloser_ClosesInOrderAndIsIdempotent`、`TestSchemaProbe_NilDBIsUnavailable`、`TestMigrateDownSteps_RejectsNonPositiveSteps`、`TestGormLogger_RequestContextLogsSafeErrorWithoutSQLOrCause`、`TestGormLogger_SlowQueryWarnWithoutSQLAtInfo`、`TestGormLogger_DebugLogsRedactedSQL`、`TestGormLogger_IgnoresRecordNotFound`、`TestGormLogger_ParamsFilterDropsParameterValues`、`TestResolve_NilFallbackReturnsUnavailable`、`TestIsNotFound_MatchesWrappedSentinelOnly`、`TestJSONB_ScanHandlesSupportedSourcesAndCopiesBytes`、`TestJSONB_ScanRejectsUnsupportedTypeWithoutLeakingValue`、`TestParseUUID_AcceptsCanonicalUppercaseAndLowercase`、`TestParseUUID_RejectsNonCanonicalForms`、`TestTextArray_ScanParsesPostgreSQLTextFormat`、`TestTextArray_ScanRejectsNullElementsAndMalformedInput`、`TestSQLState_ReadsSQLStateWithoutDriverDependency`、`TestWithinTransaction_NilDBIsUnavailable`、`TestFromContext_NilFallbackReturnsNil` | 21 | PASS |
| `go/internal/platform/httpx` | `TestConfigure_SetsReleaseMode`、`TestBindJSON_AcceptsValidPayload`、`TestBindJSON_RejectsUnknownAndMalformedPayloads`、`TestEngine_MethodNotAllowedSetsAllowAndUnifiedEnvelope`、`TestEngine_NoRouteReturnsUnifiedEnvelope`、`TestBindJSON_RejectsOversizedPayloadWithPayloadTooLarge`、`TestWriteError_LogsSafeFieldsForInternalErrors`、`TestWriteMappedError_PreservesRawErrorClassification` | 8 | PASS |
| `go/internal/platform/logging` | `TestNew_JSONLoggerRedactsSensitiveFieldsAndSecrets`、`TestNew_AuditLoggerKeepsSafeIDsAndRedactsSecrets`、`TestNew_DevLoggerUsesTextFormat`、`TestContextLoggerRoundTrip`、`TestNew_RejectsInvalidOptions` | 5 | PASS |
| `go/internal/platform/middleware` | `TestBodyLimit_ReplacesBodyWithoutReadingItEarly`、`TestBodyLimit_AllowsBodyAtExactLimit`、`TestCORS_AllowedOriginSetsHeadersWithoutCredentials`、`TestCORS_DisallowedOriginGetsNoAllowHeader`、`TestCORS_PreflightShortCircuitsBeforeDownstream`、`TestCORS_EmptyAllowlistDisablesCORSHeaders`、`TestAccessLog_RecordsRequestContextAndStatus`、`TestRecovery_PanicReturnsSanitizedInternalError`、`TestRecovery_DoesNotWriteSecondResponseAfterHeadersSent`、`TestAccessLogAndRecovery_NeverLogHeadersBodyOrQueryCredentials`、`TestRecovery_SetsPanicMarkerAndSafeLogFields`、`TestMiddleware_RunsInRegisteredOrder`、`TestRateLimit_RejectsBeyondBurstWithRetryAfterEnvelope`、`TestRateLimit_IsolatesClientsByIP`、`TestRateLimit_OPTIONSPreflightDoesNotConsumeToken`、`TestRateLimiter_CleanupRemovesIdleAndEvictsOldestAtCapacity`、`TestRateLimit_RetryAfterRoundsUpToWholeSeconds`、`TestRateLimiter_ConcurrentAllowAndCloseAreRaceFree`、`TestNewRateLimiter_RejectsInvalidConfiguration`、`TestReadinessGate_RejectsBusinessRequestsWhenNotReady`、`TestReadinessGate_AllowsProbesAndBusinessRequestsWhenReady`、`TestRequestID_PreservesValidClientID`、`TestRequestID_ReplacesMissingOrInvalidClientID`、`TestTimeout_DeadlineExceededReturnsUnified504AndPropagatesContext`、`TestTimeout_ClientCancellationDoesNotWriteResponse`、`TestTimeout_DoesNotWriteSecondResponseAfterHeadersSent` | 26 | PASS |
| `go/internal/platform/redaction` | `TestSanitize_RemovesSecretsAndDatabaseURLs`、`TestIsSensitiveKey` | 2 | PASS |
| `go/internal/platform/requestcontext` | `TestIdentityRoundTripClonesScopes`、`TestIdentityFromContext_EmptyOrNil` | 2 | PASS |
| `go/internal/platform/requestid` | `TestContextRoundTrip`、`TestFromContext_EmptyOrNilReturnsEmpty` | 2 | PASS |
| `go/internal/platform/response` | `TestWriteJSON_WritesStatusHeaderAndBody`、`TestWriteJSON_DoesNotWriteTwice`、`TestWriteNoContent_Writes204WithoutBody`、`TestWriteNoContent_DoesNotOverwriteStartedResponse`、`TestOKWrites200JSON`、`TestCreatedWrites201JSON` | 6 | PASS |
| `go/internal/platform/version` | `TestVersion_HasDefaultBuildVersion` | 1 | PASS |
| `go/migrations/gateway` | `TestLatestVersion_ReturnsBaselineVersion`、`TestMigrationFiles_ArePairedAndOrdered` | 2 | PASS |
| `go/test/architecture` | `TestInternalLayoutPasses`、`TestScanInternalRejectsLayoutViolations`、`TestScanInternalAllowsTargetLayoutAndAdapters`、`TestScanInternalMissingRootReturnsError`、`TestScanInternalPropagatesParseError`、`TestGatewayRouterDoesNotImportRepositoriesOrDatabase` | 6 | PASS |
| `go/test/contract` | `TestErrorCodes_ContractMatchesRuntimeSpecs` | 1 | PASS |
| `go/test/integration` | `TestGormTransaction_ModelAndRawShareTransaction`、`TestGormTransaction_RollsBackModelAndRawTogether`、`TestGormTransaction_NestedJoinsOuterTransaction`、`TestGormTransaction_PanicRollsBackAndRepanics`、`TestGormTransaction_CanceledContextPropagatesAndRollsBack`、`TestGormErrorTranslation_RecordNotFoundAndSQLState`、`TestGormLogger_DoesNotLogSensitiveSQLParameters`、`TestDatabaseOpen_CloseIsIdempotentAndQueriesFailAfterClose`、`TestIdentityExchange_IntegrationSuccessIdempotencySameAppKeysAndCrossAppIsolation`、`TestIdentityExchange_IntegrationTransactionFailureRollsBackAndReturns503`、`TestIdentityExchange_IntegrationRejectionsReturnContractStatuses`、`TestIdentityExchange_IntegrationDatabaseOutageReturns503`、`TestIdentityExchange_IntegrationConcurrentNamedKeysShareSingleIdentity`、`TestIdentityMigration_CreatesSchemaConstraintsAndRuntimeGrants`、`TestIdentityMigration_DownAndReapply`、`TestIdentityMigration_FailureLeavesNoPartialIdentitySchema`、`TestIdentityProvisioningRepository_IssueRotateRevokeAndDisableApp`、`TestIdentityProvisioningRepository_RejectsDuplicatesAndMissingRecords`、`TestIdentityProvisioningRepository_ConcurrentRevokeKeepsPairedState`、`TestIdentityRepository_ConcurrentExchangeCreatesSingleIdentityRows`、`TestIdentityRepository_SameAppKeysShareIdentityAndDifferentAppsIsolate`、`TestAppIdentitySourceRepository_UnregisteredSourceHasNoWrites`、`TestIdentityRepository_TransactionFailureRollsBackAllIdentityWrites`、`TestAPIKeyRepository_RevokedKeyAndDatabaseFailure`、`TestGatewayIdentitySmoke_FullStackFlowAndRejections`、`TestGatewayIdentitySmoke_TokenExpiryReexchangeAndDisabledIdentities`、`TestGatewayMigrations_ApplyProbeRollbackAndReapply`、`TestMigrateUp_FailureLeavesNoPartialSchemaAndBlocksReadiness`、`TestTempDatabaseNameIsSafeIdentifier`、`TestRepositoryColumnTypes_IdentityRoundTripAndInvalidUUID` | 30 | PASS |

### 6.4 Scenario 覆盖索引

12 个 spec Scenario 均映射到 §6.2 的验收用例行：

| Requirement | Scenario | 主要 TC |
|---|---|---|
| 会话基础与单聊唯一性 | 四种会话类型按规则创建 | `TC-B2-CONV-001` |
| 会话基础与单聊唯一性 | 非法创建参数被拒且无写入 | `TC-B2-CONV-002` |
| 会话基础与单聊唯一性 | 单聊并发创建只产生一个会话 | `TC-B2-CONV-003` |
| 会话基础与单聊唯一性 | 会话列表与详情仅对成员可见 | `TC-B2-CONV-004` |
| 消息发送、分页与不可变存储 | 消息类型、内容与 meta 校验 | `TC-B2-MSG-001` |
| 消息发送、分页与不可变存储 | 并发发送产生无缺口单调 seq | `TC-B2-MSG-003` |
| 消息发送、分页与不可变存储 | 拒绝与失败回滚无副作用 | `TC-B2-MSG-004` |
| 消息发送、分页与不可变存储 | 消息事实不可原地改写 | `TC-B2-MSG-005` |
| 消息发送、分页与不可变存储 | 历史分页按 seq 稳定返回 | `TC-B2-MSG-006` |
| 消息请求幂等 | 幂等重放与异内容冲突 | `TC-B2-IDEM-002` |
| 消息请求幂等 | 并发重复及异内容提交 | `TC-B2-IDEM-003` |
| 消息请求幂等 | 幂等作用域隔离与拒绝不落记录 | `TC-B2-IDEM-004` |

## 7. 四类场景与演练结果

| 场景类别 | 用例 ID | 验收标准（预期） | 本次实际 / 证据 | 判定 |
|---|---|---|---|---|
| 正面 | `TC-B2-CONV-001`、`TC-B2-CONV-004`、`TC-B2-MSG-001`、`TC-B2-MSG-002`、`TC-B2-MSG-006`、`TC-B2-IDEM-002` | 四类会话按规则创建、成员可见详情/keyset 列表、七类消息与类型化 meta 规范化、事务顺序内发送与重放、历史三种分页、首次 201/重放 200、契约与网关装配 | 对应测试全部 PASS；真实 PG17 仓储/HTTP 链路与 fake 端口单测一致 | PASS |
| 反面 | `TC-B2-CONV-002`、`TC-B2-MSG-001`、`TC-B2-MSG-004`、`TC-B2-MSG-006`、`TC-B2-IDEM-004` | 非法输入 400/413、非成员/未知/归档 404、禁言/策略 403、异内容冲突 409、DB 不可用/超时 503/504；不写消息/seq/幂等占位且错误统一信封不泄露内部细节 | 对应测试全部 PASS；非法请求后残留扫描 0 命中，封套与状态码符合契约 | PASS |
| 对抗 | `TC-B2-CONV-003`、`TC-B2-MSG-003`、`TC-B2-MSG-005`、`TC-B2-IDEM-003`、`TC-B2-MSG-007`、`TC-B2-MSG-008` | 64/32 并发使用独立实例与同步原语，seq 无缺口、同键至多一条、异内容至多一个成功；运行时角色拒绝 UPDATE/DELETE；10 万行命中索引无 Seq Scan；SQL 参数化；日志/响应脱敏；无 DATA RACE | 对应测试全部 PASS（详细量化见下方七维反查表与 §5.2） | PASS |
| 补充 | `TC-B2-CONV-005`、`TC-B2-IDEM-001`、`TC-B2-OPS-001`、`TC-B2-OPS-002`、`TC-B2-OPS-003`、`TC-B2-OPS-004`、`TC-B2-MSG-004` | 迁移 up/down/再 up 与 dirty 恢复、最小权限、关闭在途发送与 `goleak`、契约对齐、缺环境显式失败/跳过、对象生命周期与哈希确定 | 对应测试全部 PASS；未执行的真实进程/容器演练见 §5.5 与下方探针表 | PASS（已做项）；未验证项见 §5.5 |

### 7.1 七维对抗性反查（[testing-standards.md](../standards/testing-standards.md) §5）

| 维度 | 验收标准（预期） | 本次实际 / 证据 | 判定 |
|---|---|---|---|
| §5.1 并发与竞态 | 不丢更新；重复提交不产生重复业务结果；冲突映射为业务 4xx 而非 500；`go test -race -count=1` 无 DATA RACE；用 goroutine + 同步原语而非 sleep | `TestConcurrentSendSeqContiguous`：64 worker × 4 实例，seq=1..64 连续、last_seq=64、消息/幂等/事件各 64；`TestConcurrentIdempotencySameKey`：64×4，1 fresh + 63 replay，仅 1 消息/seq=1；`TestConcurrentIdempotencyConflict`：32×4，至多 1 成功其余 409；`TestConcurrentDirectGetOrCreate`：64×4，仅 1 DIRECT/2 MEMBER/1 分配器；`TestHistoryConcurrentAppendStable`：seed 250 + 8×30 追加期间翻页无重复/丢失；全量 `-race -count=1` 无 DATA RACE | PASS |
| §5.2 数据量 | 分页默认值/上限生效；响应不随总条数线性增长；查询命中索引、无 Seq Scan、无 N+1 | `TestHistoryExplain100k`（`imVolumeRows=100_000`）断言命中 `messages_conversation_seq_uq`、无 `Seq Scan on messages`；`TestConversationListKeyset100k` 断言命中 `idx_conversation_sequences_app_activity`、无 Seq Scan；`TestListConversations_DefaultsLimitAndBatchesLastMessages` 验证批量最后消息避免 N+1；`TestHistoryConcurrentAppendStable` 以 limit=25 翻页 | PASS |
| §5.3 生命周期与恢复 | 迁移可逆、失败不留下半套 schema、dirty 可恢复；优雅关停排空或超时取消回滚；goroutine 无泄漏 | `TestIMB2MigrationUpDownUp`、`TestIMB2MigrationConstraints`、`TestIMB2MigrationFailureLeavesNoPartialSchemaAndRecoversDirty`、`TestRuntimeRolePrivileges` 通过；`TestShutdownInFlightSend` 以取消 server context + `imSignalListener` 模拟关闭，覆盖优雅 drain 与强制超时回滚；`TestIMMessagingLeavesNoGoroutines`（`goleak`）无泄漏；真实 OS 信号与容器级演练见 §5.5 | PASS（进程内）；L2 部分探针未验证（见下） |
| §5.4 权限与越权 | 越权与不存在语义稳定（404 折叠不泄露存在性）；身份字段只来自鉴权上下文；不同用途投影不整行读取；数据库最小权限 | `TestMembershipAndIdempotencyNoLeak`、`TestSendMessage_NotFoundFoldsConversationAndMemberFailures`、`TestListHistory_FoldsHiddenConversationsToNotFound`、`TestMutedAndPolicyDenied`、`TestConversationMember_MutedAtBoundary` 通过；`TestRuntimeRolePrivileges` 验证运行时角色对 `messages`/`message_idempotency` 仅 SELECT/INSERT、UPDATE/DELETE 被拒；`TestParticipantEntityHasProjectionFieldsOnly`、`TestMessagingEntitiesStoreCoreFactsOnly`、`TestHandler_AllRoutesFailClosedWithoutIdentity`、`TestHandler_RequireIdentityRejectsIncompleteIdentity` 通过 | PASS |
| §5.5 坏输入与注入 | 非法输入明确 400/413 且不写库；注入参数化；错误不泄露内部细节 | `TestMessageValidation`、`TestMessageValidation_CanonicalMetaLimitBoundary`、`TestIdempotencyKeyValidation`、`TestConversationValidation_Name`、`TestConversationValidation_ExternalReference`、`TestCreateConversation_RejectsInvalidInput`、`TestHandler_BodyLimitReturnsPayloadTooLarge`、`TestHandler_SendMessageBodyLimitReturnsPayloadTooLarge` 通过；`TestIMMessaging_HTTPRejectsInvalidRequestsWithoutResidue` 断言非法请求无消息/seq/幂等残留；`TestSQLInjectionParameters` 参数化且表数据完整；`TestHandler_ConversationErrorsUseUnifiedEnvelope`、`TestHandler_SendMessageMapsErrorsToUnifiedEnvelope`、`TestHandler_ErrorForMapsDomainAndPlatformErrors` 验证统一信封且不泄露内部细节 | PASS |
| §5.6 异常故障与降级 | 基础设施故障映射 503/500 与业务 4xx 区分；事务全成或全滚；失败后可重试不跳号且无残留 | `TestSendTransactionRollbackOnEventFailure`、`TestSendRollbackOnCancel`、`TestPersistenceUnavailable`、`TestSendMessage_EventFailureReturnsErrorWithoutResult`、`TestTransactor_MapsDatabaseUnavailableWithoutLeakingCause`、`TestTransactor_MapsCommitFailureWithoutLeakingCause`、`TestTransactor_PreservesCallbackErrorWhenRollbackFails`、`TestSendMessage_ReplayMissingMessageIsUnavailable` 通过；事件失败/取消/DB 故障/超时断言无消息/seq/幂等/事件残留且后续成功发送不跳号；`TestShutdownInFlightSend` 验证关闭时超时取消并回滚 | PASS |
| §5.7 敏感信息与观测 | `request_id` 贯通；日志/响应/错误/报告无密钥、token、DSN、消息正文、meta 原文、原始幂等键、SQL、堆栈；仅元数据观测 | `TestMembershipAndIdempotencyNoLeak`、`TestLogsRedactMessageAndKey`、`TestHandler_LogsMetadataOnlyWithoutPayloadOrIdempotencyKey` 通过，成功与失败路径 marker 扫描 0 命中；`TestHandler_AllRoutesFailClosedWithoutIdentity` 与响应信封测试确认错误体含统一字段；全仓 `httpx`/`middleware` 回归通过 `request_id` 贯通；本次证据日志经扫描不含 DSN/token/消息正文/幂等键原文 | PASS |
| §5.8 跨层时序 | 双写/顺序/关闭按故障注入或受控交错验证，启动/提交顺序可断言 | `TestSendMessage_CreatesMessageInTransactionOrder` 断言同一事务内分配 seq → 插入消息 → 写入幂等占位 → 调用事件端口 → 提交；`TestSendTransactionRollbackOnEventFailure`、`TestSendRollbackOnCancel` 验证任一步失败整事务回滚；`TestShutdownInFlightSend` 验证排空在途请求后再关资源或超时取消回滚；`TestBuildServerOptions_MountsIMRoutesBehindProtectedAuth`、`TestNewServer_WiresMiddlewareInFixedOrder` 验证装配与中间件顺序 | PASS |

### 7.2 L2 运行时探针（[testing-standards.md](../standards/testing-standards.md) §5.3）

| 探针 | 状态 | 实际结果 / 原因 |
|---|---|---|
| 迁移与前滚/回滚 | 已验证 | `TestIMB2MigrationUpDownUp`、`TestIMB2MigrationConstraints`、`TestIMB2MigrationFailureLeavesNoPartialSchemaAndRecoversDirty` 在真实 PG17 临时库 up/down/再 up、失败注入不留下部分 schema、dirty 恢复通过 |
| 优雅关停与在途请求 | 已部分验证 | `TestShutdownInFlightSend` 通过取消 server context 模拟关闭，验证排空与强制超时回滚；真实 OS `SIGTERM`、独立进程退出码与端口释放未验证（见 §5.5） |
| 超时预算 | 已验证（测试内） | handler/service 超时与取消路径在 `TestSendRollbackOnCancel`、连接关闭/超时用例中验证；未做真实外部依赖超时环境注入 |
| 连接池上限 | 未验证 | 并发测试为 4 实例 × MaxConns=8 且全部成功排空，未注入超限流量断言 503 |
| 持久化幂等 | 已验证 | `TestSendMessage_ReplaysExistingMessage`、`TestSendMessage_RejectsDifferentRequestHash`、`TestConcurrentIdempotencySameKey`、`TestConcurrentIdempotencyConflict` 在真实 PG17 持久化幂等行上验证重放、冲突与并发 |
| 缓存或对象存储失效/回源 | 不适用 | B2 未引入缓存或对象存储写入（附件属于 B7，不在范围） |
| 容器 `SIGKILL` / 断电 / 备份恢复 | 未验证 | 见 §5.5，本轮未执行编排与故障演练 |

## 8. 缺陷与已知问题

### 8.1 本次测试失败

0 个失败；本次全量日志中无 `--- FAIL`、无包级 `FAIL`、无 panic、无 SKIP（详见 §5.2、§5.3）。

### 8.2 评审发现

2026-12-23 fresh 独立评审的 2 条 Minor（均为文档/注释澄清，无行为影响，已在提交 `9939112` 中处置并回归）：

1. `go/migrations/gateway/0003_im_messaging_baseline.up.sql:142-145`（对应 `docs/database.md:24`）| Minor | 文档称「同 app 参与者/成员/消息引用由含 `app_id` 的复合外键保证」 | `messages_sender_member_fk` 实际为 `(conversation_id, sender_participant_id)` 引用成员，不含 `app_id`；同 app 由会话与成员的含 `app_id` 复合外键传递保证，无正确性影响，仅措辞不精确。**处置**：已精确化 `docs/database.md` 表述，未改约束语义。
2. `go/migrations/gateway/0003_im_messaging_baseline.up.sql:163` | Minor | 阅读 `octet_length(meta::text) <= 8256` 与 domain `MaxCanonicalMetaBytes = 8192` 时 | 8256 为未解释魔法数；实际为 canonical 8192 字节加 `jsonb::text` 重序列化空格余量，domain 仍为写入门禁。**处置**：已在 SQL 约束处补英文注释说明，未改约束语义。

独立评审结论：0 Critical / 0 Important / 2 Minor，无阻塞项、无逃逸 bug；评审未修改文件、未读取 `.env`/`.env.prod`。

### 8.3 已知限制 / 后续项

- `make verify`、`make check`、`make check-matrix`、`make check-tests`、`make check-report` 与 `scripts/test-report-stats.sh` 随 I5 task 6.3 落地；本报告统计为真实日志按同口径一次性核对并留存输出，未声称这些脚本已运行。
- 覆盖率百分比与 mutation 测试未采集；`make check-tests` 未落地前不编造数字，判别力以 §9 的静态三问抽审为限。
- L2 的真实 OS `SIGTERM` 退出码/端口释放、连接池耗尽 503、容器 `SIGKILL`/断电/备份恢复、长稳压测与人工渗透未验证（原因见 §5.5）。
- B2 默认 `AllowAllSendPolicy`/`NoopMessageEventRecorder`；B3 策略与 B4 durable outbox 接入后需补同事务与集成测试。
- `[人写]` 核心 4.1/4.3/5.1/5.3 复选框保持未勾选；本次报告验证其集成行为与 AI 测试覆盖，未改写核心实现，完成状态以人工确认为准。
- 8.4 已于 2026-12-24 经人工确认勾选并归档为 [2026-12-24-add-im-messaging](../../openspec/changes/archive/2026-12-24-add-im-messaging/tasks.md)，主 spec 同步为 [openspec/specs/im-messaging/spec.md](../../openspec/specs/im-messaging/spec.md)。

## 9. 质量指标（参考）

| 指标 | 结果 | 说明 |
|---|---|---|
| Requirement / Scenario 覆盖 | 3/3；12/12 | 每个 Requirement/Scenario 均有验收用例行（§6.2、§6.4），无「不适用」 |
| 七维测试矩阵 | 7/7 覆盖 | 见 [tasks.md](../../openspec/changes/archive/2026-12-24-add-im-messaging/tasks.md) 测试矩阵与本文 §7.1 |
| B2 验收用例 | 21 个 TC；139 个顶层测试运行实例 | 全部在本次日志 PASS；im 5 包 + gateway app 2 个 + contract 3 个 + integration 28 个 |
| 全仓回归 | 262 个运行实例 / 259 个唯一名 / 25 个包行 | 全部 PASS；与 B2 139 合计 401 运行实例、393 唯一名 |
| 全量 Go 测试 | 35 包：30 `ok` + 5 `no test files`；401 顶层测试 / 1116 子测试 / 1517 RUN / 1510 PASS / 0 FAIL / 0 SKIP | `-race -count=1 -v`，exit 0；`test/integration` 18.364s；统计块见 §5.2 |
| 测试代码规模 | 106 个 `*_test.go`；401 个顶层 `Test` 函数；363 处 `// Req:`、370 处 `// Type:` | 测试名与注释为英文；`Req`/`Type` 标注保留 |
| 测试判别力抽审（审测试三问） | 关键用例静态抽审通过；局限见下 | 抽审：`TestConcurrentSendSeqContiguous`、`TestConcurrentIdempotencySameKey`、`TestConcurrentIdempotencyConflict`、`TestConcurrentDirectGetOrCreate`、`TestSendTransactionRollbackOnEventFailure`、`TestSendRollbackOnCancel`、`TestRuntimeRolePrivileges`、`TestMembershipAndIdempotencyNoLeak`、`TestHistoryExplain100k`、`TestConversationListKeyset100k`、`TestShutdownInFlightSend`、`TestIMB2MigrationFailureLeavesNoPartialSchemaAndRecoversDirty`。三问结论：① 均断言可观察业务结果/数据库状态，而非调用计数或 mock 自身；② 若对应实现被改坏（如去掉唯一约束、改为非原子 seq、把 404 改为 200、允许 UPDATE），断言会变红；③ 失败/回滚路径有专门用例，并发用 goroutine + 独立实例 + 同步原语而非 sleep。**局限**：未运行变异测试，「改坏必变红」未实跑；其余用例未逐条抽审 |
| 覆盖率 / mutation | 未采集 | `make check-tests` 未落地；不编造百分比 |
| 独立评审 | 0 阻塞；0 Critical / 0 Important / 2 Minor | 2 Minor 已澄清/补注释并回归（§8.2） |
| 逃逸缺陷 | 0 | 无逃逸 bug 需回灌永久检查；历史踩坑与评审项见 [bugs.md](../bugs.md) |

## 10. 风险 / 结论 / 签署

- **结论**：本次全量自动化运行（真实 PostgreSQL 17、`-race -count=1 -v`）35 包全部 `ok` 或有明确无测试文件说明，401 顶层测试 / 1517 RUN 中 0 FAIL、0 SKIP；spec 的 3 个 Requirement、12 个 Scenario 均有 PASS 验收用例；门禁与静态检查通过；独立评审无阻塞项、无逃逸 bug。8.4 已于 2026-12-24 经人工确认勾选并归档，主 spec 已同步；`[人写]` 核心 4.1/4.3/5.1/5.3 复选框保持未勾选，完成状态以人工确认为准。
- **残余风险**：
  - 未做真实 OS `SIGTERM`、容器级 `SIGKILL`/断电、备份恢复、长时间稳定性与超过 10 万行容量压测、连接池耗尽注入与人工渗透（§5.5）。
  - 覆盖率百分比与 mutation 测试未采集，判别力结论仅来自关键用例的静态三问抽审（§9）。
  - 测试报告 stats 与矩阵的自动核对脚本（I5 task 6.3）尚未落地，当前由真实日志 + 一次性同口径脚本 + 人工逐字核对；报告全量核对已在提交前完成。
  - B2 默认 `AllowAllSendPolicy`/`NoopMessageEventRecorder`，B3/B4 接入后需补充策略与 outbox 的同事务/集成测试。
- **签署**：

| 角色 | 姓名/标识 | 结论 | 日期 |
|---|---|---|---|
| 开发与测试执行 | AI（Claude Code） | 本次全量运行与证据留存完成，提交人工复核 | 2026-12-24 |
| 独立评审 | fresh reviewer（AI） | 0 阻塞 / 2 Minor，已处置 | 2026-12-23 |
| 用户/负责人验收 | 用户 | 已确认 8.4 并同意归档（2026-12-24，归档为 `2026-12-24-add-im-messaging`；`[人写]` 复选框未由 AI 改动） | 2026-12-24 |

## 11. 附件与证据

- 本报告：[docs/test-reports/2026-12-23-add-im-messaging.md](2026-12-23-add-im-messaging.md)（文件名沿用首版日期，内容为 2026-12-24 全量运行）
- 本次全量 verbose 日志：[evidence/2026-12-24-add-im-messaging-go-test-verbose.txt](evidence/2026-12-24-add-im-messaging-go-test-verbose.txt)（完整 `go test -race -count=1 -v ./...` 输出，exit 0）
- 本次统计输出：[evidence/2026-12-24-add-im-messaging-stats.md](evidence/2026-12-24-add-im-messaging-stats.md)（与 §5.2 逐字一致）
- 本次门禁与缺环境日志：[evidence/2026-12-24-add-im-messaging-gates.txt](evidence/2026-12-24-add-im-messaging-gates.txt)
- 首版包级日志与门禁证据（2026-12-23）：[evidence/2026-12-23-add-im-messaging-go-test.txt](evidence/2026-12-23-add-im-messaging-go-test.txt)、[evidence/2026-12-23-add-im-messaging-gates.txt](evidence/2026-12-23-add-im-messaging-gates.txt)
- 任务清单、七维矩阵与证据表：[openspec/changes/archive/2026-12-24-add-im-messaging/tasks.md](../../openspec/changes/archive/2026-12-24-add-im-messaging/tasks.md)
- 规格与场景：[spec.md](../../openspec/changes/archive/2026-12-24-add-im-messaging/specs/im-messaging/spec.md)
- 设计与测试计划：[design.md](../../openspec/changes/archive/2026-12-24-add-im-messaging/design.md)
- 契约核对：[contracts.md](../contracts.md) 与 [`contracts/im-messaging.json`](../../contracts/im-messaging.json)
- 接口使用说明：[api.md](../api.md)；缺陷/踩坑台账：[bugs.md](../bugs.md)
- 数据库所有权/约束说明：[database.md](../database.md)
- 报告规则与模板：[testing-standards.md](../standards/testing-standards.md) §8.1、[test-report.md](../templates/test-report.md)
- 实现/测试提交：`20bcccc`（send/direct flows）、`567b509`（conversation services and HTTP handlers）、`9939112`（B2 contract/concurrency/failure/lifecycle/volume/security tests 与装配/文档）；配置标准化提交：`7c88fa2`；报告基线：`48885f7`；本次重跑工作区 HEAD：`d346caf`（`go/` 未改）。
- 独立评审：2026-12-23 fresh reviewer，0 Critical / 0 Important / 2 Minor（无逃逸 bug，两条 Minor 已处理）。
