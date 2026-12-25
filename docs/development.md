# 开发指南

> 状态：初版（2026-12-21）——IM 首版（`im` profile）本地开发与启动入口。环境变量、端口与密钥规则见 [environment.md](environment.md)；测试规范见 [testing-standards.md](standards/testing-standards.md)；接口与错误体契约见 [contracts.md](contracts.md)。

## 1. Prerequisites

- Go 1.27（仓库只使用 Go 标准库与 `go/go.mod` 锁定的依赖）。
- Docker Engine 与 Docker Compose v2（本地 PostgreSQL 17 与容器化 gateway）。
- `make`、`curl`。
- 本机端口：gateway `8080`；PostgreSQL 默认映射 `5432`，可覆盖。若本机已有服务占用 `5432`，在本地 `.env` 中同时修改 `POSTGRES_HOST_PORT`、`GATEWAY_DATABASE_URL`、`GATEWAY_MIGRATION_DATABASE_URL` 与 `TEST_DATABASE_URL` 的端口，保持四处一致。

## 2. 本地配置

```bash
cp .env.example .env
```

- `.env` 已被 `.gitignore` 忽略，禁止提交；`.env.example` 只保留合成开发值。
- 本地 `.env` 可按需复用本机已有开发凭据，但不得打印、提交或写入文档；生产密钥只从环境或受控注入读取。
- 配置优先级与完整变量表以 [environment.md](environment.md) 为准。`make migrate-local` 与 `make serve-gateway` 会自动 source `.env`；compose 目标在 `.env` 存在时自动传入 `--env-file .env`。
- `APP_ENV=prod` 会拒绝 debug 日志、弱口令与已知默认值；本地默认 `APP_ENV=dev`。

## 3. 容器化启动（推荐）

```bash
make up-db          # 启动 PostgreSQL 17 并等待 healthy，数据保存在 cairn_pgdata 卷
make migrate        # 一次性迁移容器，使用迁移角色执行 go/migrations/gateway/
make up-gateway     # 构建镜像，等待 migrate 成功后启动 gateway 并等待 healthcheck

curl -s http://127.0.0.1:8080/health
curl -s http://127.0.0.1:8080/ready
```

预期 `/health` 返回 `{"service":"gateway","status":"ok","version":"0.1.0"}`；`/ready` 在数据库可用且 schema 版本匹配、非 dirty 时返回 `{"service":"gateway","status":"ready","version":"0.1.0"}`。

- 运行时角色：`cairn_runtime` 仅拥有 DML/序列权限，无 DDL；迁移使用 `cairn_migrator`。gateway 启动进程不读取 `GATEWAY_MIGRATION_DATABASE_URL`，也不执行隐式迁移。
- 数据库异常、迁移未执行、版本不匹配或 dirty 时 `/ready` 返回 503 统一错误体，业务请求由就绪闸门拒绝且无副作用；`/health` 仍返回 200。
- 停止服务（保留数据卷）：

```bash
make stop-gateway
make stop-db
```

- 不提供自动化的数据卷删除/reset；如需清空本地库，先确认数据可丢弃，再手动移除对应的 Docker 卷，属于破坏性操作。

## 4. 本地 Go 进程开发

只启动 PostgreSQL，gateway 使用本机 Go 工具链运行：

```bash
make up-db
make migrate-local
make serve-gateway
```

- `make migrate-local`：source `.env` 后执行 `go run ./cmd/migrate`，可重复执行（无变更时成功退出）。
- `make serve-gateway`：source `.env` 后执行 `go run ./cmd/gateway`，监听 `GATEWAY_HTTP_ADDR`（默认 `:8080`）。
- 修改 Go 代码后重新运行目标即可；本地进程通过 `SIGINT`/`SIGTERM` 触发优雅退出。

### 受控发放 app、身份来源与 API Key（`cmd/identityctl`）

B1 不提供管理 API、迁移 seed 或启动自动 seed；app、`app_identity_sources` 与命名 API Key 只通过受控运维 CLI `go run ./cmd/identityctl` 创建。该命令读取 `GATEWAY_MIGRATION_DATABASE_URL`（或 `--config`/`--dotenv`），属于离线运维操作，gateway 运行进程不读取迁移凭据。

```bash
cd go
go run ./cmd/identityctl create-app --dotenv ../.env --code joymini --name JoyMini
go run ./cmd/identityctl add-source --dotenv ../.env --app joymini --provider joymini --issuer user
go run ./cmd/identityctl add-source --dotenv ../.env --app joymini --provider joymini --issuer admin
go run ./cmd/identityctl issue-key  --dotenv ../.env --app joymini --name joymini-client --scopes im
go run ./cmd/identityctl issue-key  --dotenv ../.env --app joymini --name joymini-admin  --scopes im
go run ./cmd/identityctl revoke-key --dotenv ../.env --app joymini --name joymini-client
go run ./cmd/identityctl disable-app --dotenv ../.env --code joymini
```

- `issue-key` 生成 `cairn_ak_<prefix>_<secret>`，stdout 的 JSON `api_key` 字段是唯一一次出现的明文；数据库只保存唯一 `key_prefix` 与 SHA-256 `key_hash`（及 scopes），不保存明文。
- 同一 app 可发放多把命名 key（`(app_id, name)` 唯一），用于不同后端或轮换：先 `issue-key` 新名称并在调用方切换，再 `revoke-key` 旧名称；撤销是幂等的并保留首次 `revoked_at`，`status=REVOKED` 与 `revoked_at` 成对。
- `--scopes` 为逗号分隔的允许能力域列表（B1 仅 `im`）；`disable-app` 后该 app 的 API Key 与已签发令牌在后续请求/换票时被拒绝。
- 命令不打印、不记录密钥明文；示例与测试只使用合成值，不要把真实 API Key 写入仓库、`.env.example` 或日志。

### 接入、换票与受保护调用（B1）

**Cairn 不负责登录**：B1 不提供密码、OTP、OAuth 登录或 refresh token。业务后端完成自身用户登录后，使用所属 app 的命名 API Key 调用 `POST /v1/auth/token`，把已认证用户断言为平台外部身份；API Key 只保存在业务后端，不得下发到浏览器/客户端。

**平台边界与 JoyMini 映射：**

| 概念 | 规则 |
|---|---|
| `app` | 接入平台/租户隔离边界；JoyMini 客户端后端与管理端后端**同属 app `joymini`**，各自持有命名 API Key（如 `joymini-client`、`joymini-admin`），共享同一 app 内的 account/principal/participant，用户与客服才能进入同一会话；其他业务平台是独立 app，principal/participant 与数据不跨 app 共享 |
| 用户 | JoyMini `User.id` → `provider=joymini, issuer=user, subject=<User.id>`，`principal_type=HUMAN` |
| 管理员/客服 | JoyMini `AdminUser.id` → `provider=joymini, issuer=admin, subject=<AdminUser.id>`，`principal_type=OPERATOR` |
| Bot | JoyMini Bot/虚拟账号 → `provider=joymini, issuer=bot, subject=<稳定 bot id>`，`principal_type=BOT`；不同 ID 空间绝不混用 `User.id` 与 `AdminUser.id` |
| `scope` | 能力域而非接入平台；B1 仅 `im`，后续 `ai` 复用同一平台访问令牌与 `AUTH_*` 配置 |

**换票（业务后端 → Gateway）：**

```bash
curl -sS -X POST http://127.0.0.1:8080/v1/auth/token \
  -H "X-API-Key: $CAIRN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "provider": "joymini",
    "issuer": "user",
    "subject": "42",
    "principal_type": "HUMAN",
    "scopes": ["im"],
    "profile": {"display_name": "示例用户"}
  }'
```

- 仅接受 `X-API-Key`，不接受 `Authorization` 或 query 凭据；响应设置 `Cache-Control: no-store`，返回 `access_token`、`token_type=Bearer`、`expires_in`、`scopes`（不返回 subject、profile 或 participant）。
- `(provider, issuer)` 必须在目标 app 的 `app_identity_sources` 白名单内，否则 403；请求 `scopes` 必须是 API Key 允许 scopes 的子集，越权 403；未知 scope 返回 400。同一外部身份重复换票（含同 app 的 sibling 命名 Key）幂等复用 account/principal/participant，并发由数据库唯一约束兜底。
- 平台访问令牌为 HS256 JWT，claims 为 `iss=cairn`、`aud=cairn-api`、`sub=<principal_id>`、`app_id`、`scopes`、`jti`、`iat`、`exp`，header 含 `kid`；不包含 participant、外部 subject 或展示资料。

**携带平台访问令牌调用：**

```bash
curl -sS http://127.0.0.1:8080/<受保护业务路由> \
  -H "Authorization: Bearer $CAIRN_ACCESS_TOKEN"
```

- 受保护路由只接受 `Authorization: Bearer`，`X-API-Key` 不能替代；Gateway 验签/`kid`/时间窗后回查 app 与 principal 启用状态，IM 路由再校验 `im` scope 与 participant；失败返回 401（缺失/非法/过期/禁用身份）或 403（缺 scope/跨 app/冒用）。Gateway 以服务端解析结果覆盖写入内部头 `X-App-Id`/`X-Principal-Id`/`X-Principal-Type`/`X-Scopes`，外部同名头与请求体中伪造身份字段必须被忽略。
- B1 规格不包含受保护业务路由，`cmd/gateway` 仅装配 `ProtectedAuth` 供 B2 挂载；受保护路由冒烟由真实 PostgreSQL 17 全栈集成测试 `TestGatewayIdentitySmoke_FullStackFlowAndRejections`（覆盖伪造 query/内部头被覆盖、跨 app 403、缺 scope 403、凭据混用 401）与 `TestGatewayIdentitySmoke_TokenExpiryReexchangeAndDisabledIdentities` 覆盖。

**过期重换票：** 令牌过期后受保护请求返回 401；业务后端用原命名 API Key 和同一外部身份再次调用 `POST /v1/auth/token` 即可获得新令牌，无需 refresh token；旧令牌时间窗内无状态，过期后必须重换。

**`AUTH_*` 签名密钥轮换：**

1. 生成新签名密钥，先以 `AUTH_TOKEN_SIGNING_KEY=<new key>`、`AUTH_TOKEN_SIGNING_KEY_ID=<new kid>`、`AUTH_TOKEN_PREVIOUS_VERIFY_KEYS=<old kid>:<old key>` 更新**所有** gateway 实例。
2. 轮换窗口内新令牌由新 `kid` 签发；携带旧 `kid` 的未过期令牌仍按 previous keys 验签；未知 `kid` 返回 401。`previous` 中 `kid` 不得与当前 `kid` 冲突，各项密钥长度 ≥32 字节。
3. 等待至少一个 `AUTH_TOKEN_TTL_SECONDS` 周期让旧令牌全部过期后，从 `AUTH_TOKEN_PREVIOUS_VERIFY_KEYS` 移除旧密钥并重启/滚动发布；轮换前后多实例必须使用同一组配置。
4. API Key 轮换与签名密钥轮换独立：`identityctl issue-key` 新名称 → 调用方切换 → `identityctl revoke-key` 旧名称（撤销幂等）。

### 身份与鉴权冒烟证据（2026-12-21，本地真实 PostgreSQL 17.7）

环境：Docker 容器 `cairn-postgres-1`（PostgreSQL 17.7），为本次冒烟创建并清理独立临时数据库；使用 `cmd/migrate` 迁移、`cmd/identityctl` 发放合成 `joymini` app/身份来源/命名 Key、独立构建的 `cmd/gateway` 进程监听临时端口，使用合成签名密钥；进程按 PID 停止、临时库删除，不触碰开发库数据。

| 检查 | 结果 |
|---|---|
| `GET /health`、`GET /ready` | 200、200（schema 版本匹配且非 dirty） |
| 有效 `X-API-Key` 换票（`joymini-client`） | 200，`Cache-Control: no-store`，返回令牌；重复换票 200；同 app sibling Key `joymini-admin` 换票 200 |
| 未登记身份来源 `(joymini, admin)` 断言 | 403 `FORBIDDEN` |
| 请求未支持 scope `["ai"]`（im-only Key，B1） | 400 `INVALID_REQUEST`（非子集 scope 越权 403 由集成测试覆盖） |
| 换票带 `Authorization: Bearer` / 缺失 `X-API-Key` | 401 / 401 |
| 撤销 `joymini-admin` 后换票 | 401 `UNAUTHORIZED` |
| 禁用 app `joymini` 后换票 | 401 `UNAUTHORIZED` |
| Gateway 日志 | 出现 `identity_token_exchange` 事件；日志中未出现 API Key、访问令牌、签名密钥、外部 subject 或展示资料标记 |
| 受保护路由、令牌过期重换票、缺 scope/跨 app 403、禁用 participant/principal、伪造头覆盖、`identity_auth_failed` 审计 | `go test -race -count=1 ./test/integration -run 'TestGatewayIdentitySmoke'` 在真实 PostgreSQL 17 上通过（全栈 server + 真实仓储/中间件/令牌） |

## 5. 测试

```bash
make test-go             # 全部 Go 测试；缺少 TEST_DATABASE_URL 时集成用例显式跳过
make test-integration    # 仅 PostgreSQL 集成测试；要求 TEST_DATABASE_URL，缺失直接失败
TEST_DATABASE_URL='postgres://cairn_migrator:...@127.0.0.1:55432/cairn_gateway?sslmode=disable' make test
make smoke               # 真实进程冒烟基线；要求 TEST_DATABASE_URL（可建库）与 GATEWAY_DATABASE_URL（runtime 角色），缺一失败
```

- 集成测试在 `TEST_DATABASE_URL` 指向的 PostgreSQL 17 实例上为每个用例创建并清理临时数据库，执行正式迁移并验证 schema 版本/dirty、连接池会话参数、down/up 与失败注入；不连接开发库的数据表。
- `make test-go` 不把缺失外部数据库当通过：缺少环境时集成包显式 skip；门禁请用 `make test` 或 `make test-integration`（缺少 `TEST_DATABASE_URL` 必须失败）。
- `make smoke` 在 `.env` 存在时静默加载后执行 `scripts/smoke/run-gateway-smoke.sh`：独立构建三个二进制、创建随机临时库并迁移、发放合成身份、用随机端口与随机签名密钥启动 gateway，验证 B1/B2/B3 基线、真实 `SIGTERM` 优雅退出与清理；不依赖 Docker compose 或固定端口，适合 CI。检查清单、CI 运行契约与扩展步骤见 [testing.md](testing.md) 第五–七节。
- 类型检查与静态检查：

```bash
cd go && go vet ./... && go test -race -count=1 ./...
```

- 文档与规格检查：

```bash
make docs-check
make validate-spec
```

## 6. 常见问题

| 现象 | 处理 |
|---|---|
| `up-db` 报端口已分配 | 本机已有 PostgreSQL 占用映射端口；在本地 `.env` 修改 `POSTGRES_HOST_PORT` 并同步数据库 URL 端口 |
| `/ready` 返回 503 | 查看 gateway 日志中的脱敏失败原因；确认 `make up-db` healthy 且已执行 `make migrate`，并核对迁移版本与 dirty 状态 |
| `make test-integration` / `make test` 报缺少 `TEST_DATABASE_URL` | 这是预期门禁行为；先启动本地数据库，在 `.env` 或命令环境中设置 `TEST_DATABASE_URL` |
| 容器日志出现 `migrations_applied schema_version=2` | 迁移已成功执行；重复执行不产生新版本 |
| 需要清理本地数据 | 没有自动 reset 目标；确认可丢弃后手动移除 `cairn` compose 项目的数据卷，或使用独立测试库 |
