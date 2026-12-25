# Design

> 状态：已按用户确认的方案与计划定稿（2026-12-26）。范围见 [proposal.md](proposal.md)，行为规格见 [spec.md](specs/gateway-smoke/spec.md)，任务与测试矩阵见 [tasks.md](tasks.md)。本 change 只新增真实进程冒烟基础设施与文档，不改任何 Go 产品代码或 Go 测试。

## Context

- B1 身份与鉴权只有一次性手工记录（[docs/development.md](../../../../docs/development.md) §4），不可复跑；B2 由进程内 HTTP 全栈集成测试覆盖；B3 能力策略有进程内全栈测试与并发/安全测试，但缺独立构建二进制、真实端口与真实 OS 信号验证。
- 现有脚本仅 `scripts/docs/check-docs.sh`；`Makefile` 本地命令 `migrate-local`/`serve-gateway` 静默 `source .env`。仓库没有测试类 GitHub Actions workflow，只有部署 workflow。
- 集成测试已使用 `TEST_DATABASE_URL` + 临时库 `cairn_test_<hex>` 模式（`go/test/integration/postgres_test.go`）；runtime 角色由 `deploy/docker/postgres/init/01-create-runtime-role.sh` 创建。

## 要做什么

- 新增一个共享、可复跑的网关真实进程冒烟脚本 `scripts/smoke/run-gateway-smoke.sh` 和入口 `make smoke`。
- 当前一次运行覆盖已落地的 B1（健康/就绪、换票、缺钥/未登记来源拒绝）、B2（建会话、幂等发送与重放、历史）、B3（策略读取权限矩阵、管理员更新、陈旧/无变化/未知字段/超大请求拒绝、策略拒绝无残留、数据库版本/head/审计）与真实 `SIGTERM` 生命周期与清理。
- 固化 CI 兼容契约与后续功能扩展义务：后续 B4–B7 及任何改变网关对外行为的 change 必须往同一脚本追加稳定 ID 检查并在 change 内留证。
- 全局说明落 `docs/testing.md` + 规范 `docs/standards/testing-standards.md`；细节规格/设计/任务在本 OpenSpec change 管理，归档后合并为 `openspec/specs/gateway-smoke/spec.md`。

## 不做什么

- 不新增 GitHub Actions workflow；不接入尚未落地的 `make verify`/`make check*`（I5 6.3）。
- 不修改 Go 代码/Go 测试，不实现 B4–B7，不补 `capabilityPolicyRuleKey/Equal` 覆盖率缺口。
- 不测并发、10 万数据量、故障注入（由 Go 集成测试覆盖）；不触碰开发库业务表；不保留临时库；不停止非本脚本启动的进程。

## 核心分工（已确认）

本 change 全部为 `[AI写]`：测试基础设施脚本、Makefile 入口、文档与报告均属细节代写，无 `[人写]` 核心产品代码。用户已通过批准本计划确认该分工。

## D1 脚本结构与检查 ID

脚本为英文注释与英文输出，`set -euo pipefail`，不 `set -x`，自身不读 `.env`（`make smoke` 负责本地静默 `source .env`）。流程：

1. 环境守卫：`APP_ENV=prod` 拒绝；必需 `TEST_DATABASE_URL`、`GATEWAY_DATABASE_URL` 非空；前置检查 `go`、`curl`、`psql`、`python3`；查询 `pg_roles` 确认 `cairn_runtime` 存在；检查构建无失败。
2. 构建：`go build` 到 0700 临时目录的 `cmd/migrate`、`cmd/identityctl`、`cmd/gateway`。
3. 临时库与迁移：以 `TEST_DATABASE_URL` 建 `cairn_smoke_<hex>` 并给 `cairn_runtime` 授予该库 `CONNECT`；python3 解析/派生 admin URL 与 runtime URL（库名替换为临时库，只写 0600 文件）；`migrate` 执行正式迁移；确认 `schema_migrations` 无 dirty，并由脚本对临时库显式授予 `cairn_runtime` `public` schema `USAGE`、撤销 `CREATE`、授予 `schema_migrations` `SELECT`（与部署 init 脚本的默认权限同等作用；迁移本身已授予各业务表权限）。不补这一步时 runtime 角色的 `/ready` 在 `information_schema` 看不到 `schema_migrations` 而返回 503。
4. 身份发放：`identityctl create-app`、`add-source`（`joymini`/`user`、`joymini`/`admin`）、`issue-key` 发放 `im` key 与 `im,im_admin` key；合成 subject/display_name；所有输出落 0600 临时文件不妥印。
5. 启动 gateway：独立二进制，环境变量设置临时 runtime URL、`127.0.0.1:<随机端口>`、合成签名密钥（`python3 secrets` 生成 ≥32 字节）与 `AUTH_TOKEN_SIGNING_KEY_ID=smoke-1`、`APP_ENV=dev`、`SERVICE_NAME=gateway`、`VERSION=0.1.0`、`LOG_LEVEL=info`、调高 `GATEWAY_HTTP_RATE_LIMIT_RPS/BURST`；不传 `GATEWAY_MIGRATION_DATABASE_URL`；日志写临时文件；轮询 `/health`、`/ready`。
6. 基线检查（每项 `PASS <ID> <描述>` / `FAIL <ID> <描述>`；失败不中断直至清理，最终非零退出）。
7. SIGTERM 生命周期与清理。

基线检查 ID（后续在对应模块小节追加，不改既有 ID）：

| 小节 | 检查 ID | 断言摘要 |
|---|---|---|
| SETUP | `SETUP_CONFIG`、`SETUP_BUILD`、`SETUP_DB_CREATE`、`SETUP_MIGRATE`、`SETUP_IDENTITY`、`SETUP_GATEWAY_START` | 守卫、构建、临时库、迁移非 dirty、合成身份、就绪 |
| B1 | `B1_HEALTH_READY`、`B1_TOKEN_USER`、`B1_TOKEN_ADMIN`、`B1_TOKEN_MISSING_KEY`、`B1_TOKEN_UNKNOWN_ISSUER`、`B1_OPERATOR_TOKEN` | 200；换票 200 + `Cache-Control: no-store` + 字段白名单 + 无凭据/主体/展示名；401；403；普通 `im` key 换 `OPERATOR` 票用于后续 403 |
| B2 | `B2_CONVERSATION_CREATE`、`B2_MESSAGE_SEND`、`B2_MESSAGE_REPLAY`、`B2_HISTORY_SINGLE` | 201；带 `Idempotency-Key` 201；同键重放 200 且 id 相同；历史 1 条 |
| B3 | `B3_POLICY_GET_NO_TOKEN`、`B3_POLICY_GET_NORMAL_SCOPE`、`B3_POLICY_GET_OPERATOR_WITHOUT_ADMIN`、`B3_POLICY_GET_ADMIN_BASELINE`、`B3_POLICY_UPDATE`、`B3_POLICY_GET_AFTER_UPDATE`、`B3_POLICY_STALE_VERSION`、`B3_POLICY_UNCHANGED`、`B3_POLICY_UNKNOWN_FIELD`、`B3_POLICY_OVERSIZE`、`B3_SEND_DENIED`、`B3_HISTORY_AFTER_DENY` | 401/403/403/200 基线；PUT 200 version 1；GET 新规则；409 `CONFLICT`；400 `INVALID_REQUEST`；400；413 `PAYLOAD_TOO_LARGE`；发送 403 `FORBIDDEN`；历史仍 1 条 |
| DB | `DB_RESIDUE_MESSAGES`、`DB_RESIDUE_IDEMPOTENCY`、`DB_RESIDUE_SEQUENCE`、`DB_POLICY_VERSIONS`、`DB_POLICY_HEAD`、`DB_AUDIT` | 仅临时库 psql 断言：messages=1、被拒 key 无记录、seq=1；版本 0/1；head=1；恰 1 条审计且 metadata 字段白名单、无快照/正文 |
| LIFECYCLE | `LIFECYCLE_SIGTERM`、`LIFECYCLE_SERVER_STOPPED`、`LIFECYCLE_PORT_RELEASED` | 真实 SIGTERM 后 exit 0；日志含 `server_stopped`；端口拒绝连接 |
| SEC | `SEC_LOG_REDACTION`、`SEC_ERROR_RESPONSES_REDACTED` | 关停后用完整 gateway 日志与错误体、检查摘要扫描：无密钥/令牌/签名密钥/合成主体/正文标记/`default_effect`/`allowed_actor_types`/规则/`postgres://`/`password=`/goroutine/堆栈/Go 文件行号 |
| CLEANUP | `CLEANUP_DB_DROPPED` | 临时库已不存在（成功路径在 `SMOKE PASSED` 前确认） |

## D2 环境变量契约（CI 兼容）

| 变量 | 必需 | 用途 |
|---|---|---|
| `TEST_DATABASE_URL` | 是 | admin/migrator 连接（需 `CREATEDB`），建临时库、迁移、psql 断言 |
| `GATEWAY_DATABASE_URL` | 是 | runtime 角色连接；脚本只取凭据/host/port，库名替换为临时库 |
| `APP_ENV` | 否 | 等于 `prod` 时拒绝执行 |
| `SMOKE_KEEP_TMP` | 否 | `1` 时脱敏保留 0700 临时目录 |

- 不依赖 `.env`、Docker、compose 容器名、固定端口或外网；CI 提供 PostgreSQL 17 服务容器与两项 URL 即可。
- 工具：`go`、`curl`、`psql`、`python3`、`ps`。`cairn_runtime` 角色必须已由 `deploy/docker/postgres/init/01-create-runtime-role.sh` 初始化；该脚本的 `ALTER DEFAULT PRIVILEGES` 只作用于原始库的后续对象，因此冒烟脚本需在随机临时库上补齐 runtime 连库与 `schema_migrations` 只读权限（业务表授权由迁移文件负责）。
- 输出稳定，`PASS`/`FAIL` 行与 `SMOKE PASSED` 可作为日志检索与 CI 判定依据；退出码 0/1。
- 测试报告/证据不记录连接串、密码、API Key、令牌、签名密钥或 `.env` 内容。

## D3 临时资源生命周期与清理顺序

1. 创建 `mktemp -d` 临时目录（`chmod 700`），记录 `gateway_pid`、`created_db` 状态。
2. `trap cleanup EXIT INT TERM`：先向已记录的 `gateway_pid` 发 `TERM` 并限时等待/必要时 `KILL`（只按自己 PID）；再用 admin URL 执行 `DROP DATABASE IF EXISTS <db> WITH (FORCE)`；最后删除临时目录（仅 `SMOKE_KEEP_TMP=1` 且脱敏扫描通过时先删除含敏感内容文件再保留日志与摘要）。
3. 正常路径在 SIGTERM 检查后显式删库并用 `psql` 确认不存在，再输出 `SMOKE PASSED`。
4. 失败路径（断言失败、gateway 启动失败、外部中断）：仍按 trap 顺序停进程、删库、删目录，脚本非零退出。
5. runtime URL 只作为 gateway 子进程环境变量传递，落 0600 临时文件或 shell 变量，不进入 argv 或日志。

## D4 脱敏扫描

- 扫描对象：gateway 日志、所有非 2xx 响应体（成功响应只在 python 内校验字段白名单，不写入输出）、保留的调试日志。
- 禁止出现：两枚 API Key 原文、两枚访问令牌（用户/管理员/OPERATOR）、合成签名密钥、合成 subject/display_name（及其中文/标记子串）、合成消息正文标记、`im_capability_policy_updated` 之外的策略快照字段 `default_effect`/`allowed_actor_types`（日志与错误体中）、`postgres://`、`password=`、`goroutine`、`.go:` 堆栈帧。
- 审计 metadata 断言字段集合为契约白名单，且不含 `default_effect`、`allowed_actor_types`、规则内容或正文。
- 扫描失败（有命中）时：输出 `FAIL SEC_*` 只给命中类别计数，不输出命中原文；`SMOKE_KEEP_TMP=1` 时不保留日志目录。

## D5 后续功能扩展约定

- B4 实时事件、B5 群组与成员、B6 消息动作/已读、B7 附件与语音信令落地时，在同一脚本追加独立小节（如 `B4_*`、`B5_*` 前缀）与稳定 ID，复用现有临时库、网关进程与合成身份（必要时追加合成身份，仍放 0600 临时文件）。
- 只追加已实现路由，不预埋未实现功能为必过项；新增场景必须遵守脱敏、临时资源与清理约定。
- 该 change 的 tasks 测试矩阵、证据表与测试报告必须列出新增检查 ID 与 `make smoke` 运行证据。

## D6 全局文档分工

- `docs/testing.md`：全局冒烟入口（当前基线、运行方式、环境/CI 契约、扩展步骤、证据入口）。
- `docs/standards/testing-standards.md` §1：真实进程冒烟行与扩展义务（规范性）。
- 本 change：Requirement/Scenario/Design/Tasks；归档后合并为 `openspec/specs/gateway-smoke/spec.md`。

## 风险与缓解

| 风险 | 缓解 |
|---|---|
| 误连开发库或遗留临时库 | 临时库名随机、仅用随机库；trap 删库并做存在性断言；禁止读取开发库业务表 |
| 密钥/令牌泄漏到输出或证据 | 0600 临时文件、不 `set -x`、字段白名单校验、脱敏扫描、证据人工复核 |
| 误杀其他进程 | 只记录并停止自己启动的 PID |
| 端口冲突 | `127.0.0.1:0` 探测后绑定，随机库隔离；探测到 gateway 监听之间存在短 TOCTOU 窗口，若被并行任务抢占则 `SETUP_GATEWAY_START` 失败，重跑即可（不遗留临时库） |
| 限流导致误报 | 调高网关 rate limit 环境变量 |
| 失败后未清理 | `trap` 覆盖 EXIT/INT/TERM，负向验证覆盖错误凭据与强制失败 |
