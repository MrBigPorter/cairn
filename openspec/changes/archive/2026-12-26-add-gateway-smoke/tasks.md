# Tasks

> 状态：实施、验证、两轮独立评审与归档完成（2026-12-26）。全部任务 `[AI写]`（无 `[人写]` 核心产品代码；用户已通过批准计划确认分工）；1.1、2.1–2.4、3.1、3.2、4.1–4.4、5.1、5.2、6.1、6.2 全部已完成并勾选；change 已于 2026-12-26 经用户确认归档至 `openspec/changes/archive/2026-12-26-add-gateway-smoke/`，规格合并至 `openspec/specs/gateway-smoke/spec.md`。

## 1. 规格与设计

- [x] 1.1 `[AI写]` 落地 OpenSpec change 产物：`.openspec.yaml`、`proposal.md`、`specs/gateway-smoke/spec.md`、`design.md`、`tasks.md` [Req: 共享真实进程冒烟入口与当前覆盖; 环境契约与 CI 兼容; 稳定输出与退出码; 临时资源隔离与失败清理; 敏感信息脱敏与最小暴露; B1 身份与鉴权冒烟场景; B2 会话与消息冒烟场景; B3 能力策略冒烟场景; 真实 OS 优雅关停与端口释放; 全局文档与后续功能扩展义务]

## 2. 冒烟脚本

- [x] 2.1 `[AI写]` 新增 `scripts/smoke/run-gateway-smoke.sh`（可执行，`set -euo pipefail`，英文注释/输出，不 `set -x`）：环境守卫（`APP_ENV=prod` 拒绝、必需 `TEST_DATABASE_URL`/`GATEWAY_DATABASE_URL`、工具与 `cairn_runtime` 检查）、0700 临时目录、trap 清理（仅自己的 PID、临时库 `DROP DATABASE ... WITH (FORCE)`、临时目录）[Req: 环境契约与 CI 兼容; 临时资源隔离与失败清理; 真实 OS 优雅关停与端口释放]
- [x] 2.2 `[AI写]` 实现构建、临时库创建与正式迁移、`identityctl` 合成身份发放、随机端口与随机签名密钥启动 gateway、`/health`/`/ready` 就绪轮询与启动失败脱敏输出 [Req: 共享真实进程冒烟入口与当前覆盖; 环境契约与 CI 兼容; 真实 OS 优雅关停与端口释放]
- [x] 2.3 `[AI写]` 实现 B1/B2/B3 全链路检查（稳定 `PASS`/`FAIL` ID、状态码、字段白名单、`Cache-Control: no-store`、错误码、幂等重放、历史、策略更新/陈旧/无变化/未知字段/超大、策略拒绝无残留）与 DB 断言（版本/head/审计 metadata 白名单）[Req: B1 身份与鉴权冒烟场景; B2 会话与消息冒烟场景; B3 能力策略冒烟场景; 稳定输出与退出码]
- [x] 2.4 `[AI写]` 实现脱敏扫描（日志与非 2xx 响应体、`SMOKE_KEEP_TMP=1` 仅保留已扫描日志）、真实 `SIGTERM`（exit 0、`server_stopped`、端口拒绝连接）与删库确认 [Req: 敏感信息脱敏与最小暴露; 真实 OS 优雅关停与端口释放; 稳定输出与退出码]

## 3. 入口与文档

- [x] 3.1 `[AI写]` `Makefile` 新增 `.PHONY: smoke` 与 `smoke` 目标（静默加载 `.env` 若存在，执行脚本）及 help 说明；不改 I5 门禁目标 [Req: 共享真实进程冒烟入口与当前覆盖; 环境契约与 CI 兼容]
- [x] 3.2 `[AI写]` 更新全局文档：`docs/testing.md`（冒烟基线、CI 契约、扩展步骤、证据入口）、`docs/standards/testing-standards.md` §1（真实进程冒烟行与后续功能扩展义务）、`docs/development.md` §5、`docs/architecture.md` scripts 说明、`docs/README.md`、`docs/changes/README.md`、`docs/test-reports/README.md` [Req: 全局文档与后续功能扩展义务]

## 4. 真实运行与负向验证

- [x] 4.1 `[AI写]` `bash -n scripts/smoke/run-gateway-smoke.sh` 通过 [Req: 共享真实进程冒烟入口与当前覆盖]
- [x] 4.2 `[AI写]` 真实执行 `make smoke` → 退出码 0、`SMOKE PASSED`；结束后确认临时库不存在、gateway 进程与端口已释放 [Req: 共享真实进程冒烟入口与当前覆盖; B1 身份与鉴权冒烟场景; B2 会话与消息冒烟场景; B3 能力策略冒烟场景; 真实 OS 优雅关停与端口释放; 临时资源隔离与失败清理]
- [x] 4.3 `[AI写]` 负向验证：缺 `TEST_DATABASE_URL` 非零且提示缺失；`APP_ENV=prod` 拒绝（含 `make smoke` 入口）；缺必需工具（含 `ps`）拒绝；错误 runtime 凭据触发失败并确认 trap 已删临时库与停进程；`GRANT CONNECT` 失败后确认 trap 已删临时库 [Req: 环境契约与 CI 兼容; 临时资源隔离与失败清理]
- [x] 4.4 `[AI写]` 脱敏与门禁复核：证据/报告无连接串、密码、API Key、令牌、签名密钥、合成 subject/display_name；`make docs-check`、`make validate-spec`、`openspec validate add-gateway-smoke --strict`、`openspec validate add-im-capability-policy --strict`、`git diff --check` 通过 [Req: 敏感信息脱敏与最小暴露; 全局文档与后续功能扩展义务]

## 5. 报告与留档

- [x] 5.1 `[AI写]` 生成 `docs/test-reports/evidence/2026-12-26-gateway-smoke.txt`（环境描述不含凭据 + 脱敏输出 + 负向验证 + 清理确认）与 `openspec validate` 门禁证据 [Req: 稳定输出与退出码; 敏感信息脱敏与最小暴露]
- [x] 5.2 `[AI写]` 生成 `docs/test-reports/2026-12-26-add-gateway-smoke.md`（固定 11 章模板，说明 shell 脚本无 Go 覆盖率统计原因），更新 `docs/test-reports/README.md`、`docs/changes/README.md`、B3 报告相关章节与 B3 tasks 证据表、`docs/current-task.md` [Req: 全局文档与后续功能扩展义务; 稳定输出与退出码]

## 6. 集成验收与对抗性反查

### 动手前三问

1. **并发 100 个会怎样？** 冒烟脚本是单进程顺序执行，不做并发验证；并发策略/消息语义由 B3 真实 PG17 集成测试覆盖（`TestCapabilityPolicyRepository_ConcurrentUpdatesSameExpectedOnlyOneSucceeds`、`TestCapabilityPolicyRepository_ConcurrentDecisionsNeverMixVersions`、`TestCapabilityPolicyRepository_ConcurrentSendsPolicyDeniedNoResidue`）。并发执行两次 `make smoke` 时各自使用随机临时库、随机端口与独立临时目录，互不干扰（脚本不共享状态）；临时库名碰撞概率可忽略。
2. **数据 10 万条会怎样？** 冒烟不构造 10 万数据；10 万版本查询性能由 B3 `TestCapabilityPolicyCurrentLookup100kVersions` 覆盖。脚本只对单条会话、单条消息与单次策略更新做端到端验证；超大请求体走 1 MiB 上限的 413 路径。
3. **进程被 kill 会怎样？** 脚本用 trap 覆盖 EXIT/INT/TERM：被 kill 时停止自己启动的 gateway（记录 PID）、删除随机临时库并清理临时目录；若 gateway 自身被 SIGKILL，脚本后续检查失败并在 trap 中清理。正常路径通过真实 `SIGTERM` 验证 gateway 退出码 0、`server_stopped` 与端口释放；gateway 启动失败（错误 runtime 凭据）与建库授权失败（`GRANT CONNECT`）路径由负向验证覆盖。

### 跨层时序三问

1. **谁必须先于谁？** 环境守卫（prod 拒绝/必需变量/工具/角色）→ 构建 → 建临时库 → 正式迁移（非 dirty）→ 合成身份发放 → 启动 gateway 并等待 `/health`、`/ready` → B1 换票 → B3 策略读取权限矩阵与基线 → B2 建会话/发送/重放/历史 → B3 策略更新为 DENY → B3 拒绝发送与历史/DB 无残留断言 → SIGTERM 与端口释放 → 删库确认 → `SMOKE PASSED`。顺序颠倒会导致无凭据、无库表、在拒绝下发消息或未清理即成功。
2. **一个成功、一个失败会怎样？** 任一 HTTP 断言失败记录 `FAIL <ID>` 并继续执行仍可运行的检查以收集信息，最终非零退出；初始化/构建/迁移/启动失败立即非零退出并由 trap 清理已创建资源。策略更新失败则后续依赖检查失败但不会伪造版本或消息；拒绝发送失败时仍断言 DB 无新增。清理阶段任一步失败输出 `FAIL CLEANUP_*` 并非零退出。
3. **两者之间进程被 kill 会留下什么？** 脚本自身被中断时 trap 停止自己的 gateway 并删临时库/目录，不触碰其他进程或既有数据库；gateway 在 SIGTERM 检查前退出则 `LIFECYCLE_SIGTERM` 失败并清理；被中断后无持久状态，唯一外部副作用是临时库（trap 尝试删除），随机库名不污染业务库。

### 测试矩阵

> 冒烟脚本为 shell 集成入口，验证方式为 `make smoke` 实测与负向运行；Go 测试对应能力由既有 Go 测试覆盖。状态仅 `覆盖` 或 `不适用`。

| 维度 | 状态 | 验证方式 / 不适用原因 |
|---|---|---|
| 正例 | 覆盖 | `make smoke`：`SETUP_*`、`B1_HEALTH_READY`、`B1_TOKEN_USER`、`B1_TOKEN_ADMIN`、`B2_CONVERSATION_CREATE`、`B2_MESSAGE_SEND`、`B2_MESSAGE_REPLAY`、`B2_HISTORY_SINGLE`、`B3_POLICY_GET_ADMIN_BASELINE`、`B3_POLICY_UPDATE`、`B3_POLICY_GET_AFTER_UPDATE`、`DB_POLICY_VERSIONS`、`DB_POLICY_HEAD`、`DB_AUDIT`、`LIFECYCLE_SIGTERM`、`LIFECYCLE_SERVER_STOPPED`、`LIFECYCLE_PORT_RELEASED`；tasks 2.1–2.4、4.2 |
| 反例 | 覆盖 | `make smoke`：`B1_TOKEN_MISSING_KEY`、`B1_TOKEN_UNKNOWN_ISSUER`、`B3_POLICY_GET_NO_TOKEN`、`B3_POLICY_GET_NORMAL_SCOPE`、`B3_POLICY_GET_OPERATOR_WITHOUT_ADMIN`、`B3_POLICY_STALE_VERSION`、`B3_POLICY_UNCHANGED`、`B3_POLICY_UNKNOWN_FIELD`、`B3_POLICY_OVERSIZE`、`B3_SEND_DENIED`、`B3_HISTORY_AFTER_DENY`、`DB_RESIDUE_MESSAGES`、`DB_RESIDUE_IDEMPOTENCY`、`DB_RESIDUE_SEQUENCE`；负向运行缺 `TEST_DATABASE_URL`、`APP_ENV=prod`（直接与 `make smoke` 入口）、缺必需工具（含 `ps`）、错误 runtime 凭据、`GRANT CONNECT` 失败后临时库清理；tasks 2.3、4.3 |
| 并发 | 不适用 | 脚本顺序执行单实例冒烟；并发策略/消息语义由 B3 真实 PG17 集成测试覆盖（见动手前三问 1）。并行运行两次 `make smoke` 的隔离依赖随机临时库/端口，不属本矩阵必测项 |
| 异常故障 | 覆盖 | 错误 runtime 凭据导致 gateway 启动/就绪失败 → 非零退出且 trap 清理临时库与进程（tasks 4.3）；`B1_TOKEN_UNKNOWN_ISSUER`、陈旧版本 409 与超大请求 413 覆盖错误分支 |
| 生命周期 | 覆盖 | 正式迁移非 dirty（`SETUP_MIGRATE`）；真实 OS `SIGTERM` → exit 0、`server_stopped`、端口拒绝连接；删库确认 `CLEANUP_DB_DROPPED` 与失败路径清理；tasks 2.1–2.4、4.2–4.3 |
| 数据量 | 不适用 | 冒烟只验证单会话/单消息/单次策略更新与 1 MiB 超大请求拒绝；10 万版本性能由 B3 `TestCapabilityPolicyCurrentLookup100kVersions` 覆盖（见动手前三问 2） |
| 安全 | 覆盖 | `SEC_LOG_REDACTION`、`SEC_ERROR_RESPONSES_REDACTED`（日志与非 2xx 响应不含密钥/令牌/签名密钥/合成主体/正文/快照字段/连接串/堆栈）、`DB_AUDIT` metadata 白名单、`B1_TOKEN_*` 字段白名单与 `Cache-Control: no-store`、`B3_*` 授权拒绝（401/403）；tasks 2.3–2.4、4.4 |

### 证据表

| 需求/风险 | 证据（测试名或命令） | 最近结果 | 谁验的 |
|---|---|---|---|
| 正例：B1/B2/B3 全链路 + 真实 SIGTERM + 清理 | `make smoke`（40 项 PASS） | 40/40 PASS、`SMOKE PASSED`、exit 0；证据 `docs/test-reports/evidence/2026-12-26-gateway-smoke.txt` §2；报告 `docs/test-reports/2026-12-26-add-gateway-smoke.md` §5 | AI（2026-12-26） |
| 反例与守卫：缺环境、prod（直接与 `make smoke`）、缺工具（含仅缺 `ps`）、错误 runtime 凭据、`GRANT CONNECT` 失败 | 直接执行脚本 / `APP_ENV=prod make smoke` | 5 组均按预期失败（脚本 exit 1，`APP_ENV=prod make smoke` make exit 2），失败路径临时库/临时目录计数 0；证据 §4.1–§4.5 | AI（2026-12-26） |
| 脱敏与保留目录 | `SMOKE_KEEP_TMP=1 make smoke` + `SEC_*` | 保留目录 0700 仅含 `check-results.txt`/`gateway.log`，扫描 CLEAN；`SEC_LOG_REDACTION`、`SEC_ERROR_RESPONSES_REDACTED` PASS；证据 §3 | AI（2026-12-26） |
| 静态与门禁 | `bash -n`、`make docs-check`、`make validate-spec`、`openspec validate add-gateway-smoke --strict`、`openspec validate add-im-capability-policy --strict`、`make arch-check`、`git diff --check`、脱敏扫描 | 全部通过（独立评审修复与第二轮 Minor 修复后两次复核）；证据 §6、§6.1 | AI（2026-12-26） |
| 既有基线回归 | `.env` 加载后 `make test` | exit 0；31 包 ok + 6 无测试文件、0 FAIL；证据 §6.2 | AI（2026-12-26） |
| 独立评审 | 6.1 fresh reviewer（两轮） | 第一轮 0 Critical / 3 Important / 9 Minor（3 Important + 8 Minor 修复，1 Minor 文档化接受）；第二轮 PASS 0 Critical / 0 Important / 3 Minor（文档计数/口径/基线描述已修复）；报告 §8.2 | fresh reviewer（2026-12-26） |
| 归档与主 spec | 用户确认后归档并同步主 spec | 已归档至 `openspec/changes/archive/2026-12-26-add-gateway-smoke/`；主 spec `openspec/specs/gateway-smoke/spec.md`（10 Requirements / 25 Scenarios，strict valid）；报告、证据与 `docs/current-task.md` 已同步 | 用户确认（2026-12-26） |

### 验收任务

- [x] 6.1 `[AI写]` 独立评审与整改（按验收标准、diff、风险表；findings 修复并回灌永久检查；两轮 fresh 独立评审通过，报告 §8.2）[Req: 共享真实进程冒烟入口与当前覆盖; 全局文档与后续功能扩展义务]
- [x] 6.2 `[AI写]` 报告、证据与 `docs/current-task.md` 一致；用户于 2026-12-26 确认后归档 `add-gateway-smoke` 至 `openspec/changes/archive/2026-12-26-add-gateway-smoke/` 并同步 `openspec/specs/gateway-smoke/spec.md` [Req: 全局文档与后续功能扩展义务]
