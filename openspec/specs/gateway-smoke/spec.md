# gateway-smoke Specification

## Purpose

本能力定义 Cairn 网关共享的真实进程冒烟基线与 CI 契约：通过独立构建的二进制、真实端口、独立 PostgreSQL 17 临时库和真实 OS 信号验证已落地的 B1 身份、B2 会话/消息、B3 能力策略全链路，并约束后续任何改变网关对外行为的 change 在同一脚本扩展场景、留证与回归。

## Requirements

### Requirement: 共享真实进程冒烟入口与当前覆盖

仓库 SHALL 提供可执行脚本 `scripts/smoke/run-gateway-smoke.sh` 与 `make smoke` 入口，用真实二进制与真实端口执行一次全链路冒烟。脚本 MUST 独立构建 `cmd/migrate`、`cmd/identityctl`、`cmd/gateway`，在独立 PostgreSQL 17 临时库上执行正式迁移与受控身份发放，并启动自己记录的 gateway 进程。基线 SHALL 覆盖已落地的 B1 身份与鉴权、B2 会话/消息/幂等/历史、B3 能力策略读取/更新/拒绝与真实 `SIGTERM` 生命周期；MUST NOT 将尚未实现的功能写成必过检查。

#### Scenario: 全链路冒烟成功

- **WHEN** 环境满足脚本契约且当前二进制通过迁移与启动就绪
- **THEN** `make smoke` 执行 B1/B2/B3 基线检查并输出 `SMOKE PASSED`，进程退出码为 0

#### Scenario: 后续功能在同一脚本扩展

- **WHEN** 后续 B4/B5/B6/B7 或任意 change 新增或改变网关对外行为
- **THEN** 该 change 必须先在 `openspec/changes/<change>/` 说明场景，再在 `scripts/smoke/run-gateway-smoke.sh` 追加带稳定 ID 的检查并在其 tasks/测试矩阵/报告留证，最后运行 `make smoke`；不得另起互不回归的冒烟脚本

#### Scenario: 未实现功能不作为必过项

- **WHEN** B4–B7 尚未落地
- **THEN** 脚本不得调用或断言这些未实现路由，当前基线只验证 B1/B2/B3 已实现行为

### Requirement: 环境契约与 CI 兼容

脚本 MUST 只从环境变量读取输入，不读取 `.env`；本地 `make smoke` 可沿用静默加载 `.env` 的便利，但 CI 必须能在没有 `.env` 的环境直接执行脚本。脚本 MUST 要求 `TEST_DATABASE_URL`（可建库的 migrator/admin 连接）与 `GATEWAY_DATABASE_URL`（runtime 角色连接；脚本只取凭据/host/port 并替换库名），缺失或为空时 MUST 明确报错并非零退出。脚本 MUST 在执行前检查 `go`、`curl`、`psql`、`python3`、`ps` 与 `cairn_runtime` 角色存在，且 `APP_ENV=prod` 时 MUST 拒绝执行。脚本 MUST NOT 依赖本地 compose 容器名、Docker 守护进程或固定端口；临时库名与监听端口 MUST 每次随机。

#### Scenario: CI 环境无 .env 可运行

- **WHEN** CI 提供 PostgreSQL 17 服务容器、`TEST_DATABASE_URL`、`GATEWAY_DATABASE_URL` 与所需工具，仓库中没有 `.env`
- **THEN** 脚本不需要交互输入，使用随机临时库与随机端口完成冒烟并返回 0

#### Scenario: 缺少必需环境变量

- **WHEN** `TEST_DATABASE_URL` 或 `GATEWAY_DATABASE_URL` 未设置或为空
- **THEN** 脚本输出明确缺失变量名并立即以非零退出码结束

#### Scenario: 非生产守卫

- **WHEN** 调用环境设置 `APP_ENV=prod`
- **THEN** 脚本拒绝建库、发放密钥或启动 gateway，输出拒绝原因并以非零退出码结束

#### Scenario: 缺少工具或 runtime 角色

- **WHEN** 必需工具缺失或 `cairn_runtime` 角色不存在
- **THEN** 脚本在创建临时库或启动 gateway 前失败，提示缺失项与初始化脚本路径

### Requirement: 稳定输出与退出码

脚本 MUST 为每个基线检查输出稳定的 `PASS <ID> <描述>` 或 `FAIL <ID> <描述>` 行；全部通过时 MUST 输出 `SMOKE PASSED` 并以 0 退出，任一检查失败或初始化失败时 MUST 以非零退出码结束。失败详情 MUST 只包含脱敏后的结构信息（状态码、版本号、计数等），不得输出响应体原文、请求头或连接串。脚本 MUST NOT 使用 `set -x`。设置 `SMOKE_KEEP_TMP=1` 时，脚本可通过保留脱敏后的临时目录帮助 CI 排障，但 MUST 在保留前删除含令牌、API Key、Authorization 头的文件与连接串。

#### Scenario: 检查失败时退出码非零

- **WHEN** 任一全链路断言或清理断言失败
- **THEN** 脚本输出对应的 `FAIL <ID> ...` 行并以非零退出码结束

#### Scenario: 调试临时目录脱敏保留

- **WHEN** 用户以 `SMOKE_KEEP_TMP=1` 运行脚本且日志脱敏扫描通过
- **THEN** 临时目录保留已扫描的 gateway 日志，所有含令牌、API Key、鉴权头与连接串的临时文件均已删除

### Requirement: 临时资源隔离与失败清理

脚本 MUST 为每次运行创建唯一临时库 `cairn_smoke_<hex>`，只在该临时库和临时目录内操作，不得读取或修改既有开发库业务表。脚本 MUST 在启动 gateway 前为临时库补齐 `cairn_runtime` 所需的最小权限（库 `CONNECT`、`public` schema `USAGE`、`schema_migrations` `SELECT`，不授予其 DDL 或额外写权限），使 runtime 角色的 `/ready` 能读取迁移状态；业务表权限由正式迁移授予。脚本 MUST 使用 `trap` 在退出（含失败与中断）时停止自己启动的 gateway 进程、删除临时库（`DROP DATABASE ... WITH (FORCE)`）并删除临时目录（`SMOKE_KEEP_TMP=1` 且脱敏通过时除外）。脚本 MUST 只按自己记录的 PID 停止进程，不得按进程名杀进程。正常路径 MUST 在输出 `SMOKE PASSED` 前确认临时库已不存在。

#### Scenario: 成功运行后清理

- **WHEN** 冒烟全部检查通过并正常退出
- **THEN** gateway 进程已退出、临时库已删除、临时目录已移除（或按保留契约处理），脚本确认临时库不存在

#### Scenario: 失败与中断后清理

- **WHEN** 冒烟因断言失败、gateway 启动失败或外部中断退出
- **THEN** `trap` 仍停止自己启动的进程并删除临时库与临时目录，不遗留可连接的业务数据

### Requirement: 敏感信息脱敏与最小暴露

脚本 MUST 将所有 API Key、平台访问令牌、合成签名密钥、临时连接串、identityctl 输出与响应体放在权限 0700 临时目录内受控使用，不得打印到标准输出或写入证据。gateway 运行环境 MUST NOT 获得 `GATEWAY_MIGRATION_DATABASE_URL`。脚本 MUST 扫描 gateway 日志与所有非 2xx 响应体，确认不包含 API Key、访问令牌、签名密钥、合成 subject/display_name、消息正文标记、`default_effect`/`allowed_actor_types`/策略规则、`postgres://`、`password=`、goroutine/堆栈或 Go 文件行号。数据库审计断言 MUST 确认审计 metadata 不含策略快照字段、消息正文或凭据。

#### Scenario: 日志与错误体扫描通过

- **WHEN** 冒烟完成全部 HTTP 调用并产生 gateway 日志与错误响应
- **THEN** 脱敏扫描检查为 `PASS`，没有任何敏感标记、策略快照字段或内部堆栈出现

#### Scenario: 审计 metadata 不含快照

- **WHEN** 管理员成功更新能力策略版本 0 到 1 后查询 `audit_events`
- **THEN** 审计事件类型为 `im_capability_policy_updated`，metadata 仅包含契约列出的版本与哈希/变更 feature 字段，不含 `default_effect`、`allowed_actor_types`、规则内容或消息正文

### Requirement: B1 身份与鉴权冒烟场景

冒烟 MUST 验证 `GET /health` 与 `GET /ready` 返回 200；使用合成用户与管理员身份及各自 API Key 调用 `POST /v1/auth/token` 返回 200、`Cache-Control: no-store`，响应只包含令牌字段且不含 API Key、外部 subject 或展示资料；缺少 `X-API-Key` 返回 401，使用未登记 issuer 返回 403。脚本 MUST 获取普通 `im` 用户令牌、管理员 `OPERATOR` 令牌（`im` + `im_admin`）与无 `im_admin` 的 `OPERATOR` 令牌供后续场景使用。

#### Scenario: 用户与管理员换票成功

- **WHEN** 使用各自命名 API Key 与已登记身份来源调用换票接口
- **THEN** 返回 200、`Cache-Control: no-store`、有效 `access_token` 与约定字段，响应字符串不出现密钥、subject 或 display_name

#### Scenario: 缺失密钥与未登记来源被拒绝

- **WHEN** 换票请求缺少 `X-API-Key` 或使用未登记 issuer
- **THEN** 分别返回 401 `UNAUTHORIZED` 与 403 `FORBIDDEN`

### Requirement: B2 会话与消息冒烟场景

冒烟 MUST 使用普通用户令牌创建 GROUP 会话（201）、发送一条带 `Idempotency-Key` 的 TEXT 消息（首次 201）、用相同幂等键与相同请求体重放（200 且消息 id 相同），并查询历史确认只有 1 条消息。

#### Scenario: 创建会话与幂等发送

- **WHEN** 普通用户令牌创建 GROUP 会话并连续两次以相同幂等键发送同一条消息
- **THEN** 会话创建返回 201，首次发送返回 201，重放返回 200 且两次消息 id 相同，历史列表返回 1 条

#### Scenario: 历史查询仅返回已提交消息

- **WHEN** 首次发送与重放成功后调用 `GET /v1/im/conversations/:id/messages`
- **THEN** 返回 200，`items` 长度为 1，消息 id 与发送结果一致

### Requirement: B3 能力策略冒烟场景

冒烟 MUST 验证 `GET /v1/im/capability-policy` 的权限矩阵（无令牌 401、普通 `im` 令牌 403、无 `im_admin` 的 `OPERATOR` 令牌 403、管理员 200 基线 `version=0` 且 `schema_version=1`）。管理员 MUST 基于基线提交仅把 `im.message.send` 的 GROUP/OWNER 规则改为 DENY 的快照（`expected_version=0`），验证更新生效、拒绝无副作用与非法请求被拒；数据库 MUST 存在版本 0/1、head=1 与一条不含快照字段的审计事件。

#### Scenario: 管理员从允许更新为拒绝并产生版本与审计

- **WHEN** 管理员以基线 `expected_version=0` 提交仅修改 `im.message.send` GROUP/OWNER 规则为 DENY 的快照（其余字段与 features 原样保留，基线 features 符合 `contracts/im-capability-policy.json`）
- **THEN** 返回 200 version 1，再次 GET 返回 version 1 与新规则，数据库版本 0/1、head=1 与一条审计事件一致

#### Scenario: 策略拒绝无副作用

- **WHEN** OWNER 在更新后以新的 `Idempotency-Key` 发送消息
- **THEN** 返回 403 `FORBIDDEN`，历史仍 1 条，`messages` 与 `message_idempotency` 无新增、`conversation_sequences.last_seq` 保持 1

#### Scenario: 陈旧版本与非法请求被拒绝

- **WHEN** 管理员分别提交过期 `expected_version=0`、与当前相同快照、未知字段或超过 1 MiB 的请求体
- **THEN** 分别返回 409 `CONFLICT`、400 `INVALID_REQUEST`、400 `INVALID_REQUEST`、413 `PAYLOAD_TOO_LARGE`

#### Scenario: 策略读取权限矩阵

- **WHEN** 无令牌、普通 `im` 令牌、无 `im_admin` 的 `OPERATOR` 令牌与管理员令牌分别读取策略
- **THEN** 分别返回 401、403、403 与 200 基线版本 0

### Requirement: 真实 OS 优雅关停与端口释放

冒烟 MUST 向脚本自己启动的 gateway PID 发送真实 `SIGTERM` 并在限定时间内等待退出。脚本 MUST 断言进程退出码为 0、gateway 日志出现 `server_stopped` 事件、监听端口不再接受连接；清理阶段 MUST 删除临时库并确认其不存在。

#### Scenario: SIGTERM 优雅退出并释放端口

- **WHEN** 全部 HTTP 检查完成后脚本向自己的 gateway PID 发送 `SIGTERM`
- **THEN** 进程以退出码 0 结束，日志包含 `server_stopped`，端口连接被拒绝

#### Scenario: 启动失败路径清理

- **WHEN** gateway 因凭据错误或启动就绪超时而失败
- **THEN** 脚本输出失败信息并以非零退出，同时停止自己启动的进程并删除临时库

### Requirement: 全局文档与后续功能扩展义务

仓库 MUST 在 `docs/testing.md` 维护全局冒烟入口（当前基线与检查清单、运行方式、CI 运行契约、后续功能扩展步骤、证据入口），并在 `docs/standards/testing-standards.md` 规定规范要求：任何新增或改变网关对外行为（HTTP、SSE、长连接、进程生命周期）的 change MUST 扩展同一 `scripts/smoke/run-gateway-smoke.sh`、在 tasks/测试矩阵/报告中留证并运行 `make smoke`。本 change 的细节规格、设计与任务 MUST 以 OpenSpec change 管理，归档后合并为 `openspec/specs/gateway-smoke/spec.md`。待 I5 `make verify` 落地后，`make smoke` MUST 纳入 `make verify` 或 CI 同等门禁。

#### Scenario: 新功能变更必须扩展基线

- **WHEN** 一个 change 新增或修改网关对外行为（例如 B4 实时事件或 B5 群组成员接口）
- **THEN** 该 change 的 tasks/测试矩阵/报告必须包含新增的冒烟检查 ID 与 `make smoke` 运行证据，否则验收不完整

#### Scenario: 全局文档与 OpenSpec 分工

- **WHEN** 开发者查阅冒烟怎么跑、CI 需要什么环境或如何追加场景
- **THEN** `docs/testing.md` 提供全局入口与 CI 契约，细节 Requirement/Scenario 与实现任务在 OpenSpec change（归档后为主 spec）
