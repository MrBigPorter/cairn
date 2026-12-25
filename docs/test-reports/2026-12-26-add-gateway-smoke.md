# 测试报告：add-gateway-smoke（网关真实进程冒烟基线与 CI 契约，2026-12-26）

> 本报告只记录 2026-12-26 这一次 `make smoke` 真实进程冒烟运行（含 `SMOKE_KEEP_TMP=1` 验证与负向运行）；所有 PASS/FAIL 结论只来自 [evidence/2026-12-26-gateway-smoke.txt](evidence/2026-12-26-gateway-smoke.txt)。本变更未修改 Go 代码/测试，不产生新的 Go 覆盖率统计（见 §5.6）；Go 全量回归仅用于确认 Makefile 与文档改动未破坏既有基线。报告结构与字段遵循 [testing-standards.md](../standards/testing-standards.md) §8.1 与 [test-report 模板](../templates/test-report.md)。

## 1. 基本信息

| 项 | 值 |
|---|---|
| 变更 / OpenSpec change | `add-gateway-smoke`（capability `gateway-smoke`） |
| 归档 | 已归档（2026-12-26，用户确认）至 `openspec/changes/archive/2026-12-26-add-gateway-smoke/`；主 spec 已合并为 `openspec/specs/gateway-smoke/spec.md` |
| 阶段 / 风险档位 | 共享测试基础设施（真实进程冒烟基线与 CI 契约）/ L2（真实进程、临时库、OS 信号、脱敏与清理） |
| 运行日期 | 2026-12-26（本机时间；gateway 日志时区 +08:00） |
| 代码基线 | 工作区 HEAD `655d14b`（`chore(go): archive pending Go changes and harden runtime fixes`）+ 未提交工作区改动：B3 `add-im-capability-policy` 的 Go 代码、迁移 0004–0006 与契约（`SETUP_MIGRATE schema_version=6` 与 B3 冒烟检查依赖这些改动）以及本次 `add-gateway-smoke` 的脚本、Makefile、OpenSpec、文档与报告；本变更自身未修改 Go 代码/测试 |
| 仓库 / 分支 | `cairn` / `docs/im-identity-normalization` |
| 执行人 | AI（Claude Code） |
| 独立评审 | `6.1` 两轮 fresh reviewer 独立评审：第一轮 0 Critical / 3 Important / 9 Minor（3 Important 与 8 Minor 已修复，1 Minor 端口 TOCTOU 短窗口文档化接受）；第二轮 PASS，0 Critical / 0 Important / 3 Minor（文档计数/口径与基线描述已全部修复）；`6.1` 可勾选（详见 §8.2） |
| 结果摘要 | `make smoke` 40/40 PASS、`SMOKE PASSED`、exit 0；覆盖 B1/B2/B3 全链路、数据库无残留/版本/head/审计断言、真实 OS `SIGTERM` exit 0 + `server_stopped` + 端口拒绝连接、日志/错误响应脱敏扫描与临时库清理；5 组负向运行（缺 `TEST_DATABASE_URL`、`APP_ENV=prod`、缺工具、错误 runtime 凭据、`GRANT CONNECT` 失败清理）均按预期失败且失败路径清理完成；`SMOKE_KEEP_TMP=1` 保留目录权限/文件白名单/脱敏扫描通过；两轮独立评审完成；`6.2` 已于 2026-12-26 经用户确认归档至 `openspec/changes/archive/2026-12-26-add-gateway-smoke/`，主 spec 合并为 `openspec/specs/gateway-smoke/spec.md` |

## 2. 测试范围与依据

- **需求 / 验收标准**：[spec.md](../../openspec/specs/gateway-smoke/spec.md) 的 10 个 Requirement / 25 个 Scenario——共享真实进程冒烟入口与当前覆盖、环境契约与 CI 兼容、稳定输出与退出码、临时资源隔离与失败清理、敏感信息脱敏与最小暴露、B1 身份与鉴权冒烟场景、B2 会话与消息冒烟场景、B3 能力策略冒烟场景、真实 OS 优雅关停与端口释放、全局文档与后续功能扩展义务。
- **设计 / 任务**：[proposal.md](../../openspec/changes/archive/2026-12-26-add-gateway-smoke/proposal.md)、[design.md](../../openspec/changes/archive/2026-12-26-add-gateway-smoke/design.md)、[tasks.md](../../openspec/changes/archive/2026-12-26-add-gateway-smoke/tasks.md)（D1–D6、检查 ID 清单、测试矩阵与证据表）。
- **测试范围**：`scripts/smoke/run-gateway-smoke.sh`（独立构建 `cmd/migrate`、`cmd/identityctl`、`cmd/gateway`；随机临时库 `cairn_smoke_<12hex>` + 正式迁移 + runtime 最小权限；合成身份/API Key/签名密钥；随机端口启动 gateway；B1/B2/B3 全链路检查；DB 断言；真实 `SIGTERM`；脱敏扫描；清理）与 `Makefile` 的 `make smoke` 入口、全局/规范文档与 OpenSpec 产物。
- **不在本次范围**：不实现/不测试尚未落地的 B4 实时、B5 群组与成员、B6 消息动作与已读、B7 附件与语音信令；不新增 GitHub Actions workflow；不改 Go 代码/Go 测试与契约；不接入尚随 I5 task 6.3 未落地的 `make verify`/`make check*`；不提交；归档在 6.2 用户确认后执行（已于 2026-12-26 归档，见 §1）。
- **依据文档**：[testing.md](../testing.md)、[testing-standards.md](../standards/testing-standards.md)、[development-loop.md](../standards/development-loop.md)、[development.md](../development.md)、[architecture.md](../architecture.md)、[contracts.md](../contracts.md)。
- **脱敏声明**：本报告与证据不包含数据库连接串、密码、API Key、访问令牌、签名密钥、合成外部主体/昵称/消息正文或策略快照字段；所有 fixture 为脚本运行时生成的合成值；不读取/修改开发库业务表。

## 3. 测试计划摘要

- **测试分层**：真实进程冒烟（shell 脚本 + 内嵌 Python 断言 helper，位于 0700 临时目录）+ 真实 PostgreSQL 17 临时库 + 正式迁移 + `identityctl` 受控发放 + 真实 HTTP 调用 + 真实 OS 信号；不是 Go 单元/集成测试的替代。
- **覆盖方式**：稳定 `PASS`/`FAIL` 检查 ID（SETUP、B1、B2、B3、DB、LIFECYCLE、SEC、CLEANUP）；正向全链路运行；负向运行（缺环境、prod 守卫、缺工具、错误 runtime 凭据、`GRANT CONNECT` 失败清理）；`SMOKE_KEEP_TMP=1` 保留与脱敏扫描；失败路径 `trap` 清理验证。
- **未执行项**：无 `.env` 的独立 CI service container 环境实跑；缺少 `cairn_runtime` 角色的负向实跑；外部信号中断脚本自身的清理实跑；`make verify`/`make check*` 与自动报告核对（随 I5 task 6.3 未落地）；Go 覆盖率/mutation 不适用于本 shell 变更；容器级 `SIGKILL`/断电/备份恢复与 B4–B7 不在范围。逐项原因见 §5.5。

## 4. 环境与配置

| 项 | 值 |
|---|---|
| 操作系统 / 架构 | macOS 26.7.2（Darwin 25.6.0），arm64 |
| Go / Python | Go 1.27.4 darwin/arm64；Python 3.12.9（内嵌 helper） |
| 其他工具 | curl 8.7.1；psql 客户端 PostgreSQL 18.4 |
| 数据库 | PostgreSQL 17.7（Debian 17.7-3.pgdg13+1）；每次运行创建随机临时库 `cairn_smoke_<12hex>`，执行正式迁移到 `schema_version=6`、`dirty=false`，运行后删除并确认不存在；不读写开发库业务表 |
| 数据库角色 | `TEST_DATABASE_URL` 为可建库的 migrator/admin 连接；`GATEWAY_DATABASE_URL` 为 runtime 角色 `cairn_runtime`；连接串只通过 0600 临时文件/子进程环境使用，不进入 argv、日志或本报告 |
| 身份配置 | 合成 app、`joymini`/`user` 与 `joymini`/`admin` 身份来源、普通与管理员命名 API Key；随机签名密钥（`AUTH_TOKEN_SIGNING_KEY_ID=smoke-1`）；仅存于 0700 临时目录与 0600 文件 |
| 全量命令 | `make smoke`（本地 `.env` 由 Makefile 静默加载；脚本自身不读 `.env`） |
| 证据日志 | [evidence/2026-12-26-gateway-smoke.txt](evidence/2026-12-26-gateway-smoke.txt) |

## 5. 执行结果

### 5.1 运行信息与复现

- 命令：`make smoke`
- 退出码：`0`
- 输出顺序：SETUP → B1 → B3 GET → B2 → B3 update/deny → DB → LIFECYCLE → SEC → CLEANUP
- 完整脱敏输出见证据 §2；`SMOKE_KEEP_TMP=1 make smoke` 见证据 §3；负向运行见证据 §4。

### 5.2 结果总览

本变更为 shell 脚本与文档，**不生成 Go 测试统计块**（无新增/修改 Go 测试）；检查计数来自证据日志的 `PASS`/`FAIL` 行逐项核对（人工同口径统计，`scripts/test-report-stats.sh` 随 I5 task 6.3 未落地）：

| 检查组 | PASS | FAIL | 说明 |
|---|---:|---:|---|
| `SETUP_*` | 6 | 0 | 环境校验、构建、临时库创建、迁移非 dirty、合成身份、gateway 就绪 |
| `B1_*` | 6 | 0 | `/health`+`/ready`、用户/管理员/OPERATOR 换票、缺 Key 401、未知 issuer 403 |
| `B2_*` | 4 | 0 | GROUP 会话创建、首次发送 201、幂等重放 200、历史 1 条 |
| `B3_*`（读取权限与基线） | 4 | 0 | 无令牌 401、普通 scope 403、无 `im_admin` 的 OPERATOR 403、管理员基线 v0 |
| `B3_*`（更新/拒绝/非法输入） | 8 | 0 | 更新 v1、再次读取、过期版本 409、无变化 400、未知字段 400、超 1 MiB 413、发送拒绝 403、拒绝后历史仍 1 条 |
| `DB_*` | 6 | 0 | 消息/幂等/序列无残留、版本 0/1 与哈希数、head=1、审计 1 条且 metadata 键 5 个 |
| `LIFECYCLE_*` | 3 | 0 | 真实 `SIGTERM` exit 0、`server_stopped` 日志、端口拒绝连接 |
| `SEC_*` | 2 | 0 | 合计 14 个文件脱敏干净：`SEC_LOG_REDACTION` 扫描 `gateway.log` 1 个文件；`SEC_ERROR_RESPONSES_REDACTED` 扫描 13 个文件（`errors` 目录 12 个：10 个非 2xx 响应 + 2 个就绪轮询 000 占位；`check-results.txt` 1 个） |
| `CLEANUP_*` | 1 | 0 | 临时库已删除 |
| **合计** | **40** | **0** | `SMOKE PASSED`，exit 0 |

附加验证（不属于上述 40 项 PASS 行）：

| 验证 | 命令 / 条件 | 实际结果 | 判定 |
|---|---|---|---|
| 保留排障目录 | `SMOKE_KEEP_TMP=1 make smoke` | exit 0；保留 0700 目录仅含 `check-results.txt` 与 `gateway.log`；扫描干净；验证后删除 | PASS |
| 缺 `TEST_DATABASE_URL` | 加载 `.env` 后 unset 再直接执行脚本 | `FAIL SETUP_CONFIG missing required environment variable(s): TEST_DATABASE_URL`、`SMOKE FAILED`、exit 1 | PASS（预期失败） |
| `APP_ENV=prod` 守卫 | `APP_ENV=prod` 直接执行脚本 | `FAIL SETUP_CONFIG refusing to run with APP_ENV=prod`、`SMOKE FAILED`、exit 1 | PASS（预期失败） |
| 缺工具守卫 | 受限 `PATH`（不含 `go`/`psql`）直接执行脚本 | `FAIL SETUP_CONFIG missing required tool(s): go psql`、`SMOKE FAILED`、exit 1 | PASS（预期失败） |
| 仅缺 `ps` 守卫 | wrapper `PATH` 保留 `go`/`curl`/`psql`/`python3`、移除 `ps` 后直接执行脚本 | `FAIL SETUP_CONFIG missing required tool(s): ps`、`SMOKE FAILED`、exit 1；未创建资源 | PASS（预期失败） |
| `APP_ENV=prod` 经 `make smoke` 入口 | `APP_ENV=prod make smoke`（`.env` 不覆盖调用者显式变量） | 输出 `FAIL SETUP_CONFIG refusing to run with APP_ENV=prod`、`SMOKE FAILED`；make exit 2（脚本 exit 1） | PASS（预期失败） |
| 错误 runtime 凭据 | 内存替换 runtime 凭据后直接执行脚本 | 前 5 项 SETUP PASS；gateway 日志脱敏尾部显示 SQLSTATE `28P01` 与 `/ready` 503；`FAIL SETUP_GATEWAY_START gateway readiness timeout`、`SMOKE FAILED`、exit 1；随后无临时库/临时目录残留 | PASS（预期失败 + 清理） |
| `GRANT CONNECT` 失败后清理 | fake `psql` 拦截 `GRANT CONNECT` 返回非零后直接执行脚本 | `PASS SETUP_CONFIG`、`PASS SETUP_BUILD`、`FAIL SETUP_DB_CREATE grant connect on temporary database failed`、`SMOKE FAILED`、exit 1；已创建的临时库被 EXIT trap 删除（计数 0） | PASS（预期失败 + 清理） |

### 5.3 失败项

- 正向 `make smoke` 与 `SMOKE_KEEP_TMP=1 make smoke`：0 FAIL。
- 负向运行：均按预期失败（直接调用脚本 exit 1；`APP_ENV=prod make smoke` 经 make exit 2）并带明确 `FAIL` 行；错误 runtime 凭据与 `GRANT CONNECT` 失败路径均完成清理（临时库计数 0、临时目录无残留）。
- 开发过程中发现并已在最终运行前修复的问题（均非最终运行失败）见 §8.1。

### 5.4 门禁与静态检查

| 检查 | 命令 | 结果 |
|---|---|---|
| 脚本语法 | `bash -n scripts/smoke/run-gateway-smoke.sh` | 无输出，exit 0 |
| 真实进程冒烟 | `make smoke` | 40/40 PASS、`SMOKE PASSED`，exit 0；证据 §2 |
| 保留目录冒烟 | `SMOKE_KEEP_TMP=1 make smoke` | 40/40 PASS、保留目录校验通过，exit 0；证据 §3 |
| 负向运行 | 缺环境 / `APP_ENV=prod`（直接与 `make smoke`） / 缺工具（含仅缺 `ps`） / 错误 runtime 凭据 / `GRANT CONNECT` 失败 | 全部按预期失败（脚本 exit 1；`APP_ENV=prod make smoke` make exit 2），输出与清理见证据 §4 |
| Go 全量回归（未改 Go 代码） | `.env` 加载后 `make test`（`go test -race -count=1 ./...`） | 独立评审修复后复跑 exit 0；31 包 `ok` + 6 包 `[no test files]`、0 FAIL（证据 §6.2） |
| 文档检查 | `make docs-check` | OK，exit 0（修复 proposal 相对链接后复核；证据 §6） |
| OpenSpec 校验 | `make validate-spec` | 全部活跃 change valid，exit 0（修复 B3 Requirement 过长警告后复核；证据 §6） |
| 本变更严格校验 | `openspec validate add-gateway-smoke --strict` | valid，exit 0（证据 §6） |
| B3 严格校验 | `openspec validate add-im-capability-policy --strict` | valid，exit 0（证据 §6） |
| 架构门禁 | `make arch-check` | `ok .../go/test/architecture`，exit 0（证据 §6） |
| 空白/冲突检查 | `git diff --check` | 无输出，exit 0（证据 §6） |
| 证据/报告脱敏扫描 | `rg` 扫描证据与报告（连接串、口令赋值、API Key 前缀、授权头令牌、策略快照字段名、内部堆栈/Go 文件行号、合成标记） | 全部 CLEAN（证据 §6） |

### 5.5 未执行 / 未采集项

| 项 | 状态 | 原因 / 后续落点 |
|---|---|---|
| 无 `.env` 的独立 CI service container 环境实跑 | 未实跑 | 脚本只从环境变量读取输入且本次由环境变量驱动运行；本机仓库存在 `.env`，未在无 `.env` 的独立 CI 容器执行；CI 运行契约见 [testing.md](../testing.md) 第六节，待实际接入 CI 时验证 |
| 缺少 `cairn_runtime` 角色的负向实跑 | 未实跑 | 本机共享 PostgreSQL 已有该角色；脚本在启动前通过 `pg_roles` 查询并提示初始化脚本路径，仅完成代码审查；未删除共享角色以免影响其他测试 |
| 外部信号中断脚本自身的清理实跑 | 未实跑 | 脚本以 `trap` 将 INT/TERM 转为退出并经同一 `cleanup` 路径清理；失败路径（错误 runtime 凭据）已实跑清理；未单独向脚本自身发送中断信号 |
| `make verify`、`make check`、`make check-matrix`、`make check-tests`、`make check-report`、`scripts/test-report-stats.sh` | 未落地 | 随 I5 `add-tool-core` task 6.3 落地；本报告未声称这些命令已运行；落地后 `make smoke` 须纳入 `make verify` 或 CI 同等门禁 |
| GitHub Actions workflow | 不在本变更范围 | 本次只保证脚本 CI-ready 并写入运行契约，不新增 workflow |
| 并行执行两次 `make smoke` 的隔离实跑 | 未实跑 | 每次运行使用随机临时库 `cairn_smoke_<12hex>`、随机端口与独立 0700 临时目录，不共享状态；并发语义由 B3 Go 集成测试覆盖 |
| B4–B7 功能场景 | 不在范围 | 尚未实现；按规范在各自 change 落地时于同一脚本追加带稳定 ID 的检查并留证 |
| 容器级 `SIGKILL`、断电、备份恢复、长稳压测、人工渗透 | 未验证 | 不在共享冒烟基线范围；相应演练由运维/安全计划另行覆盖 |

### 5.6 覆盖率统计不适用说明

本变更只新增/修改 shell 脚本、`Makefile` 目标、OpenSpec 与文档，不修改 `go/` 或 `python/` 产品代码与测试。Go 覆盖率工具统计的是 Go 包语句覆盖，对 shell 脚本与内嵌 Python helper 不产生覆盖率数据；因此本报告不提供 Go 覆盖率统计块，也不以覆盖率作为本变更的判别力指标。脚本判别力由正向 40 项检查、5 组负向运行（含 `APP_ENV=prod make smoke` 与仅缺 `ps` 子项）、保留目录脱敏扫描与 `trap` 清理实跑支撑。

## 6. 需求-用例-结果追踪矩阵

### 6.1 阅读约定

- 用例 ID 直接使用脚本稳定检查 ID（如 `B3_POLICY_UPDATE`）或负向运行编号（`NEG-*`）；除特别说明外，均在 `make smoke` 正向运行中执行。
- 默认前置：环境满足契约（`TEST_DATABASE_URL`、`GATEWAY_DATABASE_URL`、`APP_ENV` 非 prod、工具齐全、`cairn_runtime` 存在）；脚本创建随机临时库、执行正式迁移、发放合成身份并用随机端口启动 gateway。
- 判定为「PASS」的实跑项均有证据 §2–§5 支撑；未实跑或仅代码审查的项在判定列如实标注。

### 6.2 共享真实进程冒烟入口与当前覆盖

| 用例 ID | 场景 | 前置条件 | 输入/步骤 | 预期结果 | 自动化用例 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|---|
| `SMOKE-BASELINE` | 全链路冒烟成功 | 环境满足契约 | `make smoke` | SETUP/B1/B2/B3/DB/LIFECYCLE/SEC/CLEANUP 全过，`SMOKE PASSED`，exit 0 | `scripts/smoke/run-gateway-smoke.sh` | 40 PASS / 0 FAIL，exit 0 | PASS |
| `SMOKE-SCOPE` | 当前只覆盖 B1/B2/B3，未实现功能不作为必过项 | 同左 | 脚本检查调用清单 | 不调用 B4–B7 路由 | 脚本代码与输出 | 仅调用 B1/B2/B3 已实现路由；无 B4–B7 检查 | PASS |
| `SMOKE-EXTEND` | 后续功能在同一脚本扩展 | 规范/文档已更新 | 查阅 `docs/testing.md` 第七节与 `testing-standards.md` §1 | 规范要求后续 change 在同一脚本追加稳定 ID 并留证 | 文档与 OpenSpec | 已在 `testing.md`、`testing-standards.md`、`add-gateway-smoke` spec/design 落盘 | PASS（规范落地） |

### 6.3 环境契约与 CI 兼容

| 用例 ID | 场景 | 前置条件 | 输入/步骤 | 预期结果 | 自动化用例 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|---|
| `SMOKE-ENV` | 环境变量驱动、不读 `.env` | 本地 `.env` 存在但脚本不读取 | 直接执行脚本（负向运行与保留目录运行） | 脚本只靠环境变量运行 | 脚本 + 负向运行 | 直接调用脚本在缺少变量/守卫/错误凭据路径均按预期响应；未在无 `.env` 的独立 CI 容器实跑 | PASS（环境变量驱动）；CI 容器未实跑 |
| `NEG-MISSING-ENV` | 缺少必需环境变量 | 加载 `.env` 后 unset `TEST_DATABASE_URL` | 直接执行脚本 | 明确缺失变量名并非零退出 | 负向运行 4.1 | `FAIL SETUP_CONFIG missing required environment variable(s): TEST_DATABASE_URL`、`SMOKE FAILED`、exit 1 | PASS |
| `NEG-PROD` | 非生产守卫 | 设置 `APP_ENV=prod` | 直接执行脚本；`APP_ENV=prod make smoke` | 拒绝执行并非零退出 | 负向运行 4.2 | 直接调用 exit 1；`make smoke` 入口 make exit 2，均输出 `FAIL SETUP_CONFIG refusing to run with APP_ENV=prod` 与 `SMOKE FAILED` | PASS |
| `NEG-MISSING-TOOL` | 缺少必需工具或 runtime 角色 | 受限 `PATH`（不含 `go`/`psql` 或只提供 `go`/`curl`/`psql`/`python3`） | 直接执行脚本 | 在创建临时库/启动前失败并提示缺失项 | 负向运行 4.4（缺工具与仅缺 `ps`） | `FAIL SETUP_CONFIG missing required tool(s): go psql` 与 `FAIL SETUP_CONFIG missing required tool(s): ps` 两组均 `SMOKE FAILED`、exit 1；缺少 `cairn_runtime` 角色未实跑（仅代码审查） | PASS（缺工具）；角色缺失未实跑 |

### 6.4 稳定输出与退出码

| 用例 ID | 场景 | 前置条件 | 输入/步骤 | 预期结果 | 自动化用例 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|---|
| `SMOKE-EXIT` | 检查失败时退出码非零 | 五类失败条件 | 缺环境 / prod（直接与 `make smoke` 入口）/ 缺工具 / 错误 runtime 凭据 / `GRANT CONNECT` 失败 | 输出 `FAIL <ID>` 与 `SMOKE FAILED`，非零退出 | 负向运行 4.1–4.5 | 直接调用均 exit 1，含明确 `FAIL` 与 `SMOKE FAILED`；`APP_ENV=prod make smoke` 经 `make` exit 2 并拒绝；`GRANT CONNECT` 失败后临时库清理计数 0 | PASS |
| `SMOKE-KEEP` | 调试临时目录脱敏保留 | 修改后全部检查通过且扫描通过 | `SMOKE_KEEP_TMP=1 make smoke` | 保留 0700 目录仅含已扫描日志/结果，其他敏感文件已删除 | 保留目录运行 | exit 0；`drwx------`；仅 `check-results.txt` 与 `gateway.log`；扫描 clean；已删除验证 | PASS（`KEEP_TMP_SKIPPED` 分支未实跑，由扫描失败路径共用） |

### 6.5 临时资源隔离与失败清理

| 用例 ID | 场景 | 前置条件 | 输入/步骤 | 预期结果 | 自动化用例 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|---|
| `SMOKE-CLEAN-OK` | 成功运行后清理 | 正向运行 | `make smoke` | 进程退出、临时库删除、目录移除、确认库不存在 | `CLEANUP_DB_DROPPED` + 运行后查询 | `CLEANUP_DB_DROPPED` PASS；`pg_database` 计数 0；临时目录无残留 | PASS |
| `SMOKE-CLEAN-FAIL` | 失败与中断后清理 | 错误 runtime 凭据；`GRANT CONNECT` 失败 | 直接执行脚本 | `trap` 停止进程、删除临时库与目录 | 负向运行 4.3、4.5 + 运行后查询 | 两组均 exit 1；无脚本启动进程残留；`pg_database` 计数 0；临时目录无残留；外部中断脚本自身未实跑 | PASS（失败路径）；外部中断未实跑 |

### 6.6 敏感信息脱敏与最小暴露

| 用例 ID | 场景 | 前置条件 | 输入/步骤 | 预期结果 | 自动化用例 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|---|
| `SMOKE-REDACT` | 日志与错误体扫描通过 | 正向运行 | 脚本 `SEC_*` 检查 | 日志与非 2xx 响应体不含敏感标记、策略快照字段、堆栈/Go 行号 | `SEC_LOG_REDACTION`、`SEC_ERROR_RESPONSES_REDACTED` | `clean files=1`、`clean files=13`，均 PASS | PASS |
| `SMOKE-AUDIT` | 审计 metadata 不含快照 | 策略更新成功 | `psql` 查询 + helper 校验 | 事件 1 条、metadata 仅契约 5 字段、不含快照字段/正文/凭据 | `DB_AUDIT` | `events=1 metadata_keys=5`，PASS | PASS |

### 6.7 B1 身份与鉴权冒烟场景

| 用例 ID | 场景 | 前置条件 | 输入/步骤 | 预期结果 | 自动化用例 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|---|
| `B1-TOKEN-OK` | 用户与管理员换票成功 | 合成身份与 API Key 已发放 | 用户/管理员调用换票 | 200、`Cache-Control: no-store`、仅令牌字段、无敏感标记 | `B1_TOKEN_USER`、`B1_TOKEN_ADMIN`、`B1_OPERATOR_TOKEN` | 3 项均 PASS | PASS |
| `B1-TOKEN-DENY` | 缺失密钥与未登记来源被拒绝 | 同左 | 缺 `X-API-Key` / 未登记 issuer | 401 / 403 | `B1_TOKEN_MISSING_KEY`、`B1_TOKEN_UNKNOWN_ISSUER` | 401 `UNAUTHORIZED`、403 `FORBIDDEN`，PASS | PASS |
| `B1-HEALTH` | 健康与就绪 | gateway 已启动 | `GET /health`、`GET /ready` | 均 200 | `B1_HEALTH_READY` | `health=200 ready=200`，PASS | PASS |

### 6.8 B2 会话与消息冒烟场景

| 用例 ID | 场景 | 前置条件 | 输入/步骤 | 预期结果 | 自动化用例 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|---|
| `B2-SEND` | 创建会话与幂等发送 | 用户令牌 | 创建 GROUP 会话；同幂等键发送两次 | 201、201、重放 200 且消息 id 相同 | `B2_CONVERSATION_CREATE`、`B2_MESSAGE_SEND`、`B2_MESSAGE_REPLAY` | 201、201 seq=1、200 seq=1，均 PASS | PASS |
| `B2-HISTORY` | 历史查询仅返回已提交消息 | 发送与重放成功 | `GET .../messages` | 200、items 长度 1、id 一致 | `B2_HISTORY_SINGLE` | `items=1`，PASS | PASS |

### 6.9 B3 能力策略冒烟场景

| 用例 ID | 场景 | 前置条件 | 输入/步骤 | 预期结果 | 自动化用例 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|---|
| `B3-READ-MATRIX` | 策略读取权限矩阵 | 各类令牌已获取 | 无令牌 / 普通 scope / 无 `im_admin` 的 OPERATOR / 管理员读取 | 401 / 403 / 403 / 200 基线 v0 | `B3_POLICY_GET_NO_TOKEN`、`B3_POLICY_GET_NORMAL_SCOPE`、`B3_POLICY_GET_OPERATOR_WITHOUT_ADMIN`、`B3_POLICY_GET_ADMIN_BASELINE` | 401、403、403、200（version=0 schema=1 features=3），均 PASS | PASS |
| `B3-UPDATE` | 管理员从允许更新为拒绝并产生版本与审计 | 已读取基线 | 基于基线构造仅含一条拒绝规则的快照，`expected_version=0` 更新 | 200 version 1；再次 GET 返回 version 1 与新规则；DB 版本 0/1、head=1、审计 1 条 | `B3_POLICY_UPDATE`、`B3_POLICY_GET_AFTER_UPDATE`、`DB_POLICY_VERSIONS`、`DB_POLICY_HEAD`、`DB_AUDIT` | version=1 rules=1；versions=0,1 hashes=2；head=1；events=1 metadata_keys=5；均 PASS | PASS |
| `B3-DENY` | 策略拒绝无副作用 | 已更新为拒绝 | OWNER 以新幂等键发送 | 403 `FORBIDDEN`；历史仍 1 条；消息/幂等/seq 无新增 | `B3_SEND_DENIED`、`B3_HISTORY_AFTER_DENY`、`DB_RESIDUE_MESSAGES`、`DB_RESIDUE_IDEMPOTENCY`、`DB_RESIDUE_SEQUENCE` | 403；items=1；rows=1、rows=1、last_seq=1；均 PASS | PASS |
| `B3-INVALID` | 陈旧版本与非法请求被拒绝 | 当前 version=1 | 过期 expected=0 / 相同快照 / 未知字段 / 超 1 MiB | 409 / 400 / 400 / 413 | `B3_POLICY_STALE_VERSION`、`B3_POLICY_UNCHANGED`、`B3_POLICY_UNKNOWN_FIELD`、`B3_POLICY_OVERSIZE` | 409 `CONFLICT`、400 `INVALID_REQUEST`、400 `INVALID_REQUEST`、413 `PAYLOAD_TOO_LARGE`；均 PASS | PASS |

### 6.10 真实 OS 优雅关停与端口释放

| 用例 ID | 场景 | 前置条件 | 输入/步骤 | 预期结果 | 自动化用例 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|---|
| `B3-SIGTERM` | SIGTERM 优雅退出并释放端口 | 全部 HTTP 检查完成 | 向脚本自身启动的 gateway PID 发 `SIGTERM` | 退出码 0、日志 `server_stopped`、端口拒绝连接 | `LIFECYCLE_SIGTERM`、`LIFECYCLE_SERVER_STOPPED`、`LIFECYCLE_PORT_RELEASED` | `exit_code=0`、`server_stopped logged`、`connection-refused`；均 PASS | PASS |
| `B3-START-FAIL-CLEAN` | 启动失败路径清理 | 错误 runtime 凭据 | 直接执行脚本 | 非零退出，停止自己的进程并删临时库 | 负向运行 4.3 | `FAIL SETUP_GATEWAY_START`、exit 1；临时库与临时目录无残留 | PASS |

### 6.11 全局文档与后续功能扩展义务

| 用例 ID | 场景 | 前置条件 | 输入/步骤 | 预期结果 | 自动化用例 | 本次实际 | 判定 |
|---|---|---|---|---|---|---|---|
| `DOC-EXTEND` | 新功能变更必须扩展基线 | 规范/文档已更新 | 查阅 `testing.md` 第七节、`testing-standards.md` §1、本 change 报告 | 明确后续 change 扩展同一脚本并在 tasks/矩阵/报告留证 | `make docs-check`、`make validate-spec`、文档审查 | 规范与全局入口已落盘；门禁结果见 §5.4 与证据 §6 | PASS（规范落地） |
| `DOC-SPLIT` | 全局文档与 OpenSpec 分工 | 同上 | 查阅 `testing.md` 第五–七节与 `openspec/changes/archive/2026-12-26-add-gateway-smoke/` | 全局入口/CI 契约/扩展步骤在 `testing.md`，主 spec 在 `openspec/specs/gateway-smoke/spec.md`，历史细节在归档 change | 文档审查 + `openspec validate gateway-smoke --type spec` | 结构与链接已落盘；change 归档并合并主 spec，主 spec 校验 valid | PASS（已归档） |

### 6.12 全仓回归用例（非本变更验收结论）

| 包 / 行为 | 自动化用例 | 本次实际 | 判定 |
|---|---|---|---|
| Go 全量（含单元、契约、集成、架构门禁） | `.env` 加载后 `make test`（`go test -race -count=1 ./...`） | exit 0；31 包 `ok` + 6 包 `[no test files]`；未修改 Go 代码/测试 | PASS |
| 架构门禁 | `make arch-check` | `cd go && go test -race -count=1 ./test/architecture` → `ok`，exit 0（见 §5.4 与证据 §6） | PASS |

## 7. 四类场景与演练结果

| 场景类别 | 用例 ID | 验收标准（预期） | 本次实际 / 证据 | 判定 |
|---|---|---|---|---|
| 正面 | `SETUP_*`、`B1_*`、`B2_*`、`B3_POLICY_GET_ADMIN_BASELINE`、`B3_POLICY_UPDATE`、`B3_POLICY_GET_AFTER_UPDATE`、`DB_POLICY_VERSIONS`、`DB_POLICY_HEAD`、`DB_AUDIT`、`LIFECYCLE_*`、`CLEANUP_DB_DROPPED` | 环境/迁移/身份/网关启动、B1 换票与健康、B2 会话与幂等、B3 策略更新与审计、真实 `SIGTERM`、清理 | 40/40 PASS、`SMOKE PASSED`、exit 0；证据 §2、§5 | PASS |
| 反面 | `B1_TOKEN_MISSING_KEY`、`B1_TOKEN_UNKNOWN_ISSUER`、`B3_POLICY_GET_NO_TOKEN`、`B3_POLICY_GET_NORMAL_SCOPE`、`B3_POLICY_GET_OPERATOR_WITHOUT_ADMIN`、`B3_POLICY_STALE_VERSION`、`B3_POLICY_UNCHANGED`、`B3_POLICY_UNKNOWN_FIELD`、`B3_POLICY_OVERSIZE`、`B3_SEND_DENIED`、`B3_HISTORY_AFTER_DENY`、`DB_RESIDUE_*`；`NEG-*` | 401/403/409/400/413、拒绝无副作用、错误环境/守卫/凭据/建库授权失败拒绝 | 对应检查全部 PASS；负向运行均按预期失败（脚本 exit 1；`APP_ENV=prod make smoke` make exit 2）且失败路径清理完成；证据 §2、§4 | PASS |
| 对抗 | `SEC_LOG_REDACTION`、`SEC_ERROR_RESPONSES_REDACTED`、`DB_AUDIT`、`B3_POLICY_GET_*`（权限矩阵）、`B3_POLICY_OVERSIZE`、随机临时库/端口/签名密钥 | 日志/错误响应无敏感标记与快照字段、审计 metadata 5 键、管理路由默认拒绝、超大请求拒绝、资源不共享 | 扫描 `clean files=1`/`clean files=13`；审计 1 条 5 键；权限矩阵 401/403/403/200；413 PASS；随机临时库/端口运行成功 | PASS |
| 补充 | `SMOKE-KEEP`、`SMOKE-CLEAN-OK`、`SMOKE-CLEAN-FAIL`、`NEG-MISSING-ENV`、`NEG-PROD`、`NEG-MISSING-TOOL`、`DOC-*`、全仓回归 | 保留目录白名单与脱敏、成功/失败清理、环境守卫、文档与规范落盘、既有 Go 回归 | 保留目录 0700 且仅两文件、扫描 clean；清理计数 0；守卫 exit 1；文档落盘；`make test` exit 0 | PASS；未实跑项见 §5.5 |

七维反查未验证项：并发与数据量对本 shell 脚本不适用（并发策略/消息语义由 B3 真实 PG17 集成测试覆盖）；外部中断脚本自身清理、无 `.env` CI 容器实跑、缺少 `cairn_runtime` 角色负向实跑见 §5.5。

## 8. 缺陷与已知问题

### 8.1 本次测试失败与开发期修复

- 最终正向 `make smoke` 与保留目录运行：0 FAIL、0 SKIP。
- 开发过程中发现并修复的问题（均已在最终运行前修复，不逃逸到最终基线）：
  1. `scripts/smoke/run-gateway-smoke.sh` 临时库未给 runtime 角色 `schema_migrations` 读权限，导致 `/ready` 持续 503、`SETUP_GATEWAY_START` 超时。**修复**：建库后授予 `cairn_runtime` `CONNECT`，迁移后授予 `public` schema `USAGE`、撤销 `CREATE`、授予 `schema_migrations` `SELECT`；同步更新 `design.md` 与 `spec.md`。永久检查：`SETUP_GATEWAY_START` 就绪轮询覆盖该权限缺口。
  2. 策略响应规范化后的主体列表顺序与契约 baseline 顺序不同，导致基线/更新后比较误报。**修复**：helper 比较前对规则与主体列表做语义归一化，并输出不含敏感字段名的定位标签。永久检查：`B3_POLICY_GET_ADMIN_BASELINE`、`B3_POLICY_UPDATE`、`B3_POLICY_GET_AFTER_UPDATE`。
  3. 诊断标签曾包含策略快照字段名，触发 `SEC_ERROR_RESPONSES_REDACTED` 对失败结果的扫描命中。**修复**：改用中性标签（`default`/`actors`/`rules`），避免检查输出泄露快照字段名。永久检查：`SEC_ERROR_RESPONSES_REDACTED` 扫描包含检查结果文件。
- 逃逸缺陷：0。

### 8.2 评审发现

`6.1` 第一轮 fresh 独立评审结论：**0 Critical / 3 Important / 9 Minor**，要求修复 Important 与相关 Minor 后复审，修复前不得勾选 `6.1` 或归档。逐条处置如下（格式：`文件:行号 | 级别 | 触发条件 | 错误结果`）：

| # | Finding | 处置 | 回归证据 |
|---|---|---|---|
| 1 | `scripts/smoke/run-gateway-smoke.sh:1281 | Important | CREATE DATABASE 成功但 GRANT CONNECT 失败或期间收到 INT/TERM | DB_CREATED 未置位导致 EXIT trap 跳过删库，遗留 cairn_smoke_* 临时库` | 已修：新增 `DB_CREATE_ATTEMPTED`，建库前预置；cleanup 按 attempted 清理，正常删除后同时清零两个标记 | 证据 §4.5（fake psql 拦截 GRANT CONNECT：`FAIL SETUP_DB_CREATE`、exit 1、临时库计数 0）；正向 40/40 无 EXIT trap 二次清理回归 |
| 2 | `scripts/smoke/run-gateway-smoke.sh:48 | Important | 缺少 ps 或 ps -o stat= 失败返回空 stat | pid_exited 将未知状态当已退出，清理跳过 TERM/KILL 并可能永久等待` | 已修：`pid_exited` 仅在 `kill -0` 失败或 stat 为 `Z*` 时判定退出，未知状态按存活处理；工具守卫增加 `ps`；spec/design/testing.md 同步 | 证据 §4.4（仅缺 `ps`：`FAIL SETUP_CONFIG missing required tool(s): ps`、exit 1）；正向生命周期检查通过 |
| 3 | `Makefile:91 | Important | 调用者设 APP_ENV=prod 执行 make smoke 且仓库有 .env | source .env 覆盖 APP_ENV，生产守卫被绕过` | 已修：`smoke` 目标在 source `.env` 前保存调用者显式设置的 `APP_ENV`、`TEST_DATABASE_URL`、`GATEWAY_DATABASE_URL`、`SMOKE_KEEP_TMP`，source 后恢复 | 证据 §4.2（`APP_ENV=prod make smoke`：`FAIL SETUP_CONFIG refusing to run with APP_ENV=prod`、make exit 2） |
| 4 | `scripts/smoke/run-gateway-smoke.sh:1449 | Minor | curl 请求挂起 | 就绪轮询最坏等待约 50 分钟` | 已修：就绪轮询增加 30 秒总预算并使用 `CURL_MAX_TIME=2` 短超时 | 正向运行就绪正常通过 |
| 5 | `scripts/smoke/run-gateway-smoke.sh:1374 | Minor | identityctl fixtures 失败 | `SETUP_IDENTITY` 同一 ID 先 PASS 后 FAIL` | 已修：仅 fixtures 全部成功后才输出 `PASS SETUP_IDENTITY`，失败归入 identity error | 正向 40/40 PASS 顺序不变 |
| 6 | `scripts/smoke/run-gateway-smoke.sh:536 | Minor | 端口探测到 gateway 绑定之间的短窗口被抢占 | TOCTOU 导致 `SETUP_GATEWAY_START` 失败` | 文档化接受（不重试）：`design.md` 风险表与 §8.3 如实说明短窗口，失败时重跑即可且不遗留临时库 | 已记录限制 |
| 7 | `tasks.md:25 | Minor | 4.3 与测试矩阵反例行 | 缺少“缺必需工具（含 ps）”验收描述` | 已修：4.3 与反例行补入缺必需工具（含 `ps`），4.3 补 `APP_ENV=prod` 含 `make smoke` 入口 | 文档审查 |
| 8 | `docs/test-reports/2026-12-26-add-gateway-smoke.md §6.3 | Minor | 引用负向运行 4.3（缺工具） | 与证据 §4.4 编号不一致` | 已修：引用改为负向运行 4.4 | 报告一致性复核 |
| 9 | `docs/test-reports/2026-12-26-add-gateway-smoke.md §6 | Minor | 检查 ID 拼写为 B3_POLICY_UGET_* | 与实际输出检查 ID 不一致` | 已修：改为 `B3_POLICY_GET_*` | 报告一致性复核 |
| 10 | `docs/test-reports/2026-12-26-add-gateway-smoke.md §5.4；evidence §6 | Minor | 缺 `make test` 回归证据且 §6.1 为空占位 | 报告证据不完整、门禁复核缺失` | 已修：复跑 `make test` 并补证据 §6.2；门禁复核结果写入证据 §6.1 | 证据 §6.1、§6.2 |
| 11 | `docs/testing.md CI 示例 | Minor | 示例未挂载 runtime 角色初始化脚本且镜像 tag 浮动 | CI 照抄示例将因缺 cairn_runtime 失败或镜像漂移` | 已修：补 init 脚本挂载、`POSTGRES_RUNTIME_PASSWORD`、固定 digest 镜像与未挂载时的说明 | 文档审查 + `make docs-check` |
| 12 | `docs/test-reports/2026-12-26-add-gateway-smoke.md §5.2；docs/current-task.md | Minor | “13 个非 2xx 响应体”措辞 | 实际扫描 13 个文件含 1 个 check-results.txt 与 2 个就绪轮询 000 占位` | 已修：改为“错误响应/结果共 13 个文件”并列出构成；第二轮复核后进一步明确为 `SEC_LOG_REDACTION` 1 个（`gateway.log`）+ `SEC_ERROR_RESPONSES_REDACTED` 13 个，合计 14 个文件 | 报告与 current-task 一致性复核 |

第二轮 fresh 独立评审结论：**PASS，0 Critical / 0 Important / 3 Minor**（Prior-fix areas 1–8 全部验证成立；无阻塞项，允许勾选 `6.1`）。三条 Minor 均为文档计数/口径与基线描述问题，已修复：

| # | Finding | 处置 | 回归证据 |
|---|---|---|---|
| 13 | `docs/test-reports/2026-12-26-add-gateway-smoke.md:16,154；docs/current-task.md:3,19,39；openspec/changes/add-gateway-smoke/tasks.md:25,54,66；docs/changes/README.md:26 | Minor | 按 evidence §4（4.1–4.5）核对负向运行组数 | 多处仍写“4 组负向运行”/“四类”，未列 `GRANT CONNECT` 失败清理，与 §5.6/§9/§10 的“5 组”不一致` | 已修：报告 §1/§3/§6.4/§7/§9/§10、任务清单、`current-task.md` 与变更台账统一为 5 组（含 `GRANT CONNECT` 失败清理；`APP_ENV=prod make smoke` 经 make exit 2），§6.4 改为五类失败条件与 4.1–4.5 | 文档一致性复核 + `make docs-check` |
| 14 | `docs/test-reports/2026-12-26-add-gateway-smoke.md:68；docs/current-task.md:39；docs/test-reports/evidence/2026-12-26-gateway-smoke.txt:61-62 | Minor | 按 evidence §2 的 `SEC_LOG_REDACTION clean files=1` 与 `SEC_ERROR_RESPONSES_REDACTED clean files=13` 核对 | 表述“gateway 日志与错误响应/结果共 13 个扫描文件”把 `gateway.log` 算进 13；实际为 1 + 13 = 14 个文件` | 已修：报告 §5.2 与 `current-task.md` 明确拆分为 `gateway.log` 1 个 + errors/check-results 13 个（合计 14 个）；证据 §6 扫描记录口径同步 | 报告/证据/current-task 逐项核对 |
| 15 | `docs/test-reports/2026-12-26-add-gateway-smoke.md:12；docs/test-reports/evidence/2026-12-26-gateway-smoke.txt:10 | Minor | 按 `git status` 与 evidence §2 的 `SETUP_MIGRATE schema_version=6` 核对代码基线 | 基线只写 HEAD `655d14b` + add-gateway-smoke 改动，遗漏工作区未提交的 B3 Go/迁移 0004–0006/契约改动（冒烟检查与 schema_version=6 依赖它们），无法仅从 HEAD 复现` | 已修：报告 §1 与证据 §1 代码基线补充未提交工作区包含 B3 `add-im-capability-policy` 的 Go 代码/迁移 0004–0006/契约，并说明本变更自身未改 Go 代码/测试 | 报告与证据一致性复核 |

- 残余风险：无 Critical/Important；1 条第一轮 Minor（端口探测 TOCTOU 短窗口）按 §8.3 文档化接受。第二轮 3 条 Minor 修复后已由复核前门禁与人工一致性核对确认，未再引入脚本/Makefile 改动。

### 8.3 已知限制 / 后续项

- 未在无 `.env` 的独立 CI service container 环境实跑；未实跑缺少 `cairn_runtime` 角色与外部信号中断脚本自身的清理（原因见 §5.5）。
- 端口分配采用 `127.0.0.1:0` 探测后传给 gateway 的短 TOCTOU 窗口：若被其他进程抢占，`SETUP_GATEWAY_START` 失败且失败路径会清理临时库，重跑即可（评审 Minor #6，文档化接受）。
- `SMOKE_KEEP_TMP=1` 的 `KEEP_TMP_SKIPPED` 分支（脱敏扫描失败时不保留）未单独实跑；保留逻辑与删除逻辑共用 `SEC_SCAN_OK` 判定。
- 真实 OS `SIGTERM` 已验证；容器级 `SIGKILL`、断电、备份恢复、长稳压测与人工渗透不在本基线范围。
- `make verify`/`make check*` 与 `scripts/test-report-stats.sh` 随 I5 task 6.3 未落地；本变更不新增 GitHub Actions workflow，落地后 `make smoke` 须纳入 `make verify` 或 CI 同等门禁。
- B4–B7 尚未实现，不在本次基线；后续任何改变网关对外行为的 change 须按 `docs/testing.md` 第七节在同一脚本追加检查并留证。
- `add-gateway-smoke` 已于 2026-12-26 经用户确认归档至 `openspec/changes/archive/2026-12-26-add-gateway-smoke/` 并同步主 spec `openspec/specs/gateway-smoke/spec.md`；`6.2` 已完成。

## 9. 质量指标（参考）

| 指标 | 结果 | 说明 |
|---|---|---|
| Requirement / Scenario 覆盖 | 10/10；25/25 | 每个 Requirement/Scenario 均有检查 ID、负向运行或规范/文档证据（§6）；其中「无 `.env` CI 容器」「缺 runtime 角色」「外部中断脚本」如实标注未实跑（§5.5） |
| 冒烟检查结果 | 40/40 PASS；0 FAIL；exit 0 | 证据 §2；分组见 §5.2 |
| 负向运行 | 5 组均按预期失败 | 缺 `TEST_DATABASE_URL`、`APP_ENV=prod`（直接与 `make smoke`）、缺工具（含仅缺 `ps`）、错误 runtime 凭据、`GRANT CONNECT` 失败清理；脚本 exit 1，`make smoke` 入口 make exit 2；证据 §4 |
| 生命周期与清理 | 已验证 | 真实 `SIGTERM` exit 0、`server_stopped`、端口 connection-refused；临时库计数 0；临时目录无残留；证据 §5 |
| 脱敏与最小暴露 | 已验证 | `SEC_LOG_REDACTION`、`SEC_ERROR_RESPONSES_REDACTED` clean；保留目录仅两文件且扫描 clean；证据 §3、§6 |
| 测试判别力抽审 | 关键断言可观察且结构断言 | 检查断言 HTTP 状态码/错误码/版本/计数/DB 行数/审计 metadata 键集合，不比对原始响应体；负向运行证明缺失环境、prod、缺工具、错误凭据与 `GRANT CONNECT` 失败会使脚本失败并清理 |
| 覆盖率 / mutation | 不适用 | shell 脚本与内嵌 Python helper 不产生 Go 覆盖率；本变更未改 Go 代码/测试（§5.6） |
| 独立评审 | 两轮通过：第一轮 0 Critical / 3 Important / 9 Minor（3 Important + 8 Minor 修复，1 Minor 文档化接受）；第二轮 PASS，0 Critical / 0 Important / 3 Minor（已修复） | 详见 §8.2 |
| 逃逸缺陷 | 0 | 开发期问题已在最终运行前修复并固化检查（§8.1） |

## 10. 风险 / 结论 / 签署

- **结论**：2026-12-26 `make smoke` 在真实独立 gateway 进程、随机端口、随机临时库与真实 PostgreSQL 17 上 40/40 PASS、`SMOKE PASSED`、exit 0；覆盖 B1/B2/B3 基线、DB 无残留/版本/head/审计断言、真实 OS `SIGTERM` 退出码 0/`server_stopped`/端口拒绝连接、日志与错误响应脱敏扫描及临时库清理。5 组负向运行均按预期失败并完成失败路径清理；`SMOKE_KEEP_TMP=1` 保留目录满足 0700/文件白名单/脱敏扫描；`make docs-check`、`make validate-spec`、OpenSpec 严格校验、`make arch-check`、`git diff --check` 与 Go 全量回归全部通过（见 §5.4 与证据 §6）。两轮独立评审通过：第一轮 0 Critical / 3 Important / 9 Minor（3 Important 与 8 Minor 已修复，1 Minor 端口 TOCTOU 短窗口文档化接受），第二轮 PASS 0 Critical / 0 Important / 3 Minor（文档计数/口径与基线描述已修复）；`6.2` 已于 2026-12-26 经用户确认归档至 `openspec/changes/archive/2026-12-26-add-gateway-smoke/`，主 spec 合并为 `openspec/specs/gateway-smoke/spec.md`；未执行提交。
- **残余风险**：
  - 未在无 `.env` 的独立 CI service container 实跑；CI 接入时需按 [testing.md](../testing.md) 第六节提供 PostgreSQL 17 与 `cairn_runtime` 角色并验证。
  - 端口探测与绑定之间存在短 TOCTOU 窗口（评审 Minor #6）：被抢占时启动失败并清理临时库，重跑即可。
  - `SMOKE_KEEP_TMP=1` 的扫描失败分支、缺少 `cairn_runtime` 角色负向、外部中断脚本自身清理未实跑（§5.5）。
  - 并发、故障注入、数据量、契约测试仍由既有 Go 测试覆盖，冒烟基线不替代；B4–B7 落地时需扩展同一脚本。
  - `make verify`/`make check*` 尚未落地，自动化报告核对与 CI 强制门禁待 I5 task 6.3。
- **签署**：

| 角色 | 姓名/标识 | 结论 | 日期 |
|---|---|---|---|
| 开发与测试执行 | AI（Claude Code） | 冒烟基线实现、真实运行、负向验证与证据留存完成；两轮评审 findings 已修复/记录并回归；提交用户确认 | 2026-12-26 |
| 独立评审 | fresh reviewer（AI） | 第一轮：0 Critical / 3 Important / 9 Minor；第二轮：PASS，0 Critical / 0 Important / 3 Minor（已修复）；6.1 通过 | 2026-12-26 |
| 用户/负责人验收 | 用户 | 确认 6.2，同意归档（2026-12-26） | 2026-12-26 |

## 11. 附件与证据

- 本报告：[docs/test-reports/2026-12-26-add-gateway-smoke.md](2026-12-26-add-gateway-smoke.md)
- 本次冒烟与负向验证证据：[evidence/2026-12-26-gateway-smoke.txt](evidence/2026-12-26-gateway-smoke.txt)（环境描述、`make smoke` 脱敏原始输出、`SMOKE_KEEP_TMP=1` 验证、负向运行、清理确认、门禁结果与 Go 回归 §6.1–§6.2）
- 脚本：[scripts/smoke/run-gateway-smoke.sh](../../scripts/smoke/run-gateway-smoke.sh)
- 入口：[Makefile](../../Makefile) `smoke` 目标
- 规格与场景（主 spec）：[spec.md](../../openspec/specs/gateway-smoke/spec.md)；归档 delta spec：[spec.md](../../openspec/changes/archive/2026-12-26-add-gateway-smoke/specs/gateway-smoke/spec.md)
- 设计与检查清单：[design.md](../../openspec/changes/archive/2026-12-26-add-gateway-smoke/design.md)
- 任务清单、测试矩阵与证据表：[tasks.md](../../openspec/changes/archive/2026-12-26-add-gateway-smoke/tasks.md)
- 全局冒烟入口与 CI 契约：[testing.md](../testing.md) 第五–七节；规范：[testing-standards.md](../standards/testing-standards.md) §1
- 被引用的 B3 报告：[2026-12-26-add-im-capability-policy.md](2026-12-26-add-im-capability-policy.md)（共享冒烟用于真实 OS `SIGTERM` 与 B1/B2/B3 进程级补充证据，不改其 Go 全量运行结论）
- 报告规则与模板：[testing-standards.md](../standards/testing-standards.md) §8.1、[test-report.md](../templates/test-report.md)
