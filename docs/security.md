# 安全基线

> 阶段：全局/运营 | 最后更新：2026-12-24 | 关联：[environment.md](environment.md)、[deploy/README.md](../deploy/README.md)、[contracts.md](contracts.md)、[production.md](production.md)

本文汇总信任边界、鉴权、输入/日志保护、密钥与容器发布检查；环境变量与密钥格式以 [environment.md](environment.md) 为准，接口鉴权契约以 [contracts.md](contracts.md) 与 [api.md](api.md) 为准。

## 一、信任边界

```text
外部客户端 ──TLS(前置反代, 仓库外)──> gateway 127.0.0.1:8080
                                         │
业务后端（持有 API Key）──POST /v1/auth/token──> gateway
                                         │
                                 PostgreSQL 17（Compose 内网，无宿主端口）
                                  ├─ migrate：迁移角色（DDL）
                                  └─ gateway：cairn_runtime（仅 DML/序列，无 DDL）
```

- 公网只应经前置反向代理进入 gateway；代理/TLS 配置在仓库外，部署时需确认（待办：仓库内无代理配置）。
- 身份传播：gateway 只信任自己从平台访问令牌解析出的身份并写入内部传播头；外部伪造的内部头或请求体身份字段一律忽略。
- 数据库不发布宿主端口；gateway 与 migrate 使用不同数据库角色，gateway 不接收迁移数据库 URL，也不执行 DDL/AutoMigrate。
- 后续 Python/toolservice/ragservice 落地时按同样原则划分边界与凭据，另行更新本文。

## 二、身份与鉴权

- 业务后端用命名 API Key（`X-API-Key: cairn_ak_<prefix>_<secret>`）调用 `POST /v1/auth/token` 换取短时效 HS256 JWT；API Key 不下发客户端。
- 受保护 `/v1/im/*` 只接受 `Authorization: Bearer`，校验签名、`kid`、过期时间、启用中的 app/principal/participant 与 `im` scope；401/403 语义不泄露内部细节。
- 令牌 TTL 当前 `AUTH_TOKEN_TTL_SECONDS=900`（`deploy/docker/gateway.yaml`）；轮换使用 `AUTH_TOKEN_SIGNING_KEY_ID` 与 `AUTH_TOKEN_PREVIOUS_VERIFY_KEYS`，旧校验键在窗口结束后从来源清空并重新部署（[environment.md](environment.md) §4.1/§4.2）。
- 生产固定 `APP_ENV=prod`、`AUTH_MOCK_IDENTITY_ENABLED=false`；mock 身份仅限非生产测试。`/health`、`/ready` 不要求鉴权，但响应不含内部配置细节。
- 平台身份审计事件（`identity_token_exchange`/`identity_auth_failed`）字段与禁止记录项见 [contracts.md](contracts.md)。

## 三、输入、错误与数据保护

- HTTP 上限：请求体 `1048576` 字节（1 MiB）、限流 `10` RPS / burst `20`、请求超时 `5s`、读头 `5s`、读写/空闲 `10s/10s/30s`（`gateway.yaml`）。
- 错误响应使用统一错误体与固定错误码，不回显堆栈、DSN、密钥或内部实现细节；`request_id` 用于排障关联。
- 日志脱敏：禁止 API key、token、密码、签名、`Authorization`/`X-API-Key`、外部 subject、展示资料、请求体原文、完整消息正文、`Idempotency-Key`、PII；测试断言不得出现测试密钥与 PII 标记（[testing-standards.md](standards/testing-standards.md)）。
- 幂等键不写入日志、不明文落库（`api.md` §1.2）；SQL 只经 repository 参数化并接收 `ctx`（[go-engineering.md](standards/go-engineering.md)）。
- 测试、文档与示例只用合成数据；禁止真实 PII、生产消息正文与真实连接串（[language-conventions.md](standards/language-conventions.md) 与提交红线）。

## 四、密钥与部署安全

- 密钥只存在于 `.env.prod`（权限 600、目录 700）或 GitHub `production` environment secrets/受控密钥管理器；仓库只保留 `.env.example` 与 `deploy/docker/prod.env.example` 占位符。
- 禁止：提交 `.env*`、把密钥作为 Docker build arg 或 artifact、打印密钥、弱/默认口令、关闭 prod 闸门、把数据库暴露公网。
- 环境变量不是加密存储：宿主机与 Docker socket/`docker` 组权限、GitHub environment 审批/分支保护共同控制部署权限；当前不支持 `_FILE` secrets 文件注入（待办）。
- 轮换/泄露处置：更新 secret/密钥与 `kid` → 重新部署 → 清空旧键 → 吊销泄露凭据（API Key 撤销/禁用 app 或 principal）→ 查日志/审计评估影响 → 复盘。
- 数据库内网连接当前使用 `sslmode=disable`（Compose 受控网络且无宿主端口）；跨主机/不可信网络部署前须评估启用 TLS（待办）。

## 五、容器与供应链检查

| 检查项 | 当前状态 |
|---|---|
| 镜像多阶段构建、运行镜像非 root（UID 10001） | 已实现（`gateway.Dockerfile`） |
| `.dockerignore` 排除 `.env*`、`.git`、docs/openspec 等 | 已实现 |
| `gateway`/`migrate`：`read_only`、`cap_drop: ALL`、`no-new-privileges` | 已实现（`compose.prod.yaml`） |
| PostgreSQL 固定 tag + digest；gateway 使用 GHCR `<git-sha>` | 已实现 |
| PostgreSQL 无宿主端口；gateway 仅绑定 `127.0.0.1:8080` | 已实现 |
| 依赖/镜像漏洞扫描、SBOM、签名 | 未实现（待办） |
| GitHub Actions 按 commit SHA 固定 | 未实现（当前按版本 tag，待办加固） |
| `_FILE` secrets 注入 | 未实现（待办） |

## 六、上线前检查

- [ ] 生产密钥为随机强值且与开发值不同；`.env.prod` 600/700，未进入仓库、镜像或日志
- [ ] `APP_ENV=prod` 闸门通过：无 debug、无 mock、无默认/占位口令
- [ ] gateway 仅 `127.0.0.1:8080`，PostgreSQL 无宿主端口；前置反代终止 TLS（部署确认）
- [ ] CORS 白名单显式配置（默认空）；无通配来源
- [ ] 数据库角色隔离生效：runtime 无 DDL，migrate 凭据不注入 gateway
- [ ] `/ready` 通过；错误响应与日志抽检无密钥、堆栈、消息正文或 PII
- [ ] 已完成发布前备份与恢复校验；回滚镜像可获取
- [ ] 未完成的漏洞扫描/告警/演练项在发布记录中列明（待办）

## 七、事件衔接

疑似泄露按 §四 轮换处置并立即记录；数据损坏/不可用按 [incident-response.md](incident-response.md) 定级，涉及恢复时使用 [runbooks/postgres-backup-restore.md](runbooks/postgres-backup-restore.md)。
