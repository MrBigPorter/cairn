# 部署

> 状态：初版（2026-12-24）——IM profile 的 Docker Compose / GitHub Actions 部署入口。环境变量、Secrets 与部署配置以 [environment.md](../docs/environment.md) 为准；本地开发见 [development.md](../docs/development.md)；迁移与备份恢复纪律见 [database.md](../docs/database.md)。

## 1. 前提与边界

- Docker Engine、Docker Compose v2；本地类生产命令需要 `make` 与 `curl`。
- 生产宿主机目录为 `/opt/cairn`：`deploy/docker/` 下的文件同步到 `/opt/cairn/deploy/docker/`（保持相对挂载路径），`.env.prod` 位于 `/opt/cairn/.env.prod`。
- `gateway` 只绑定 `127.0.0.1:8080`，对外入口/反向代理不在本仓库内，需由宿主机环境提供；PostgreSQL 不发布宿主端口。
- 本仓库当前只包含 IM profile（`gateway`、`migrate`、PostgreSQL 17）；后续阶段见 [architecture.md](../docs/architecture.md) 与 [roadmap.md](../docs/roadmap.md)。

## 2. 文件职责

| 路径 | 作用 |
|---|---|
| `deploy/docker/compose.yaml` | 本地开发栈：PostgreSQL + 一次性 `migrate` + `gateway`，绑定 `8080:8080`，数据卷 `cairn_pgdata` |
| `deploy/docker/compose.prod.yaml` | 类生产/生产栈：固定 `APP_ENV=prod`、`AUTH_MOCK_IDENTITY_ENABLED=false`；`gateway`/`migrate` 非 root、只读根文件系统、`cap_drop: ALL`、`no-new-privileges`；数据卷 `cairn_prod_pgdata` |
| `deploy/docker/gateway.yaml` | 非密钥运行参数（HTTP 超时/限流/请求体、DB 池与会话超时、readiness/shutdown、Token TTL）；只读挂载到 `/etc/cairn/gateway.yaml` |
| `deploy/docker/gateway.Dockerfile` | 多阶段构建 `gateway` 与 `migrate`；运行镜像非 root（UID 10001） |
| `deploy/docker/prod.env.example` | `.env.prod` 模板；只放密钥与部署差异，占位符会被 prod 校验拒绝 |
| `deploy/docker/postgres/init/01-create-runtime-role.sh` | 首次初始化数据卷时创建/更新 `cairn_runtime` 角色与最小权限 |
| `.github/workflows/deploy-gateway.yml` | `main` 自动构建推送 GHCR 并经 SSH 部署到 `/opt/cairn` |
| `.dockerignore` | 构建上下文排除 `.env*`、`docs`、`openspec`、`scripts` 等 |

## 3. 首次准备（手工）

1. 将 `deploy/docker/` 同步到 `/opt/cairn/deploy/docker/`，保持相对路径，使 Compose 中的 `./gateway.yaml` 与 `./postgres/init/01-create-runtime-role.sh` 挂载有效。
2. 在 `/opt/cairn` 准备环境文件并校验：

```bash
cd /opt/cairn
cp deploy/docker/prod.env.example .env.prod
chmod 600 .env.prod
# 编辑 .env.prod 填入真实密钥与部署差异；不要提交、打印或写入日志
docker compose --env-file .env.prod -f deploy/docker/compose.prod.yaml config --quiet
```

- 必填/可选密钥、格式约束（不得含换行或 `$`、数据库密码需 URL-safe、签名密钥需高熵且 `>=32` 字节）见 [environment.md](../docs/environment.md) §4.1；本文件不复述完整变量表。
- `GATEWAY_IMAGE` 默认 `ghcr.io/mrbigporter/cairn-gateway:latest`；生产建议固定为 workflow 生成的 `<git-sha>` tag。`VERSION` 用作构建参数与容器内版本信息，自动部署传入 commit SHA。
- 在仓库根目录做本地类生产验证（默认读取 `.env.prod`，可用 `COMPOSE_PROD_ENV` 覆盖路径）：

```bash
make prod-config   # 仅校验 Compose 插值与必填变量
make up-prod       # postgres → migrate → gateway，等待 ready
make prod-migrate  # 仅执行一次性迁移
make stop-prod     # 停止容器，保留 cairn_prod_pgdata 卷
```

- 部署主机上的等价步骤：

```bash
compose() { docker compose --env-file /opt/cairn/.env.prod -f /opt/cairn/deploy/docker/compose.prod.yaml "$@"; }
compose up -d --wait postgres
compose run --rm migrate
compose up -d --no-build --no-deps --wait gateway
```

## 4. 自动部署（GitHub Actions）

- 触发：`main` 分支上 `go/**`、`deploy/docker/**` 或 workflow 文件变化，以及手动 `workflow_dispatch`。
- `build` job 构建并推送 `linux/amd64` 镜像到 GHCR，tag 为 `ghcr.io/mrbigporter/cairn-gateway:<git-sha>` 与 `:latest`。
- `deploy` job 绑定 GitHub `production` environment：把 `compose.prod.yaml`、`gateway.yaml` 与 PostgreSQL 初始化脚本同步到 `/opt/cairn`，通过 SSH 写入 `/opt/cairn/.env.prod`（权限 600、不打印值），拉取目标镜像后按 `postgres → migrate → gateway` 顺序部署并等待 `/ready`。
- GitHub `production` environment 所需 secrets/vars 与安全边界见 [environment.md](../docs/environment.md) §4.2。

## 5. 升级与回滚

- 升级顺序：同步新版本 Compose/gateway 配置/初始化脚本 → 校验 `compose config --quiet` → 启动 `postgres` → 执行 `migrate` → 重建 `gateway` 并等待 `/ready`。迁移前备份与 expand-contract 纪律见 [database.md](../docs/database.md) §2、§7.3。
- 自动部署中 `gateway` 未 ready 时，workflow 会尝试用上一个 `gateway` 镜像重建；**只回滚容器镜像，不回滚已应用的数据库迁移**。
- 手工回滚 gateway 镜像（示例，替换为实际的上一版本 tag）：

```bash
GATEWAY_IMAGE=ghcr.io/mrbigporter/cairn-gateway:<previous-git-sha> \
  docker compose --env-file /opt/cairn/.env.prod \
  -f /opt/cairn/deploy/docker/compose.prod.yaml \
  up -d --no-build --no-deps --force-recreate --wait gateway
```

## 6. 部署后检查与常见失败

```bash
cd /opt/cairn
compose() { docker compose --env-file .env.prod -f deploy/docker/compose.prod.yaml "$@"; }
compose ps
curl -sS http://127.0.0.1:8080/health
curl -sS http://127.0.0.1:8080/ready
compose logs --tail=100 gateway migrate
```

- `/health` 返回 200；`/ready` 仅在数据库可用、schema 版本匹配且非 dirty 时返回 200，否则返回 503 统一错误体（接口见 [contracts.md](../docs/contracts.md)）。

| 常见失败 | 表现 | 处理 |
|---|---|---|
| 缺少必填变量 | Compose `${VAR:?}` fail-closed，`config` 或启动失败 | 按 `environment.md` §4.1 补齐 `.env.prod` |
| 弱/占位签名密钥或默认数据库密码 | `APP_ENV=prod` 校验拒绝启动 | 换用高熵签名密钥与强数据库密码 |
| 已有数据卷改数据库密码 | 初始化脚本只在首次初始化执行，密码不自动更新 | 先用迁移角色 `ALTER ROLE` 或按备份恢复流程重建数据卷，再更新 `.env.prod` 并重新部署 |
| 迁移失败或 dirty | `migrate` 非零退出，`gateway` 不会 ready | 查看 `migrate` 日志，按 `database.md` 的迁移/恢复纪律处理 |
| `gateway` 未 ready | workflow 回滚上一镜像；手工部署需排查 | 查看脱敏日志，确认数据库、迁移版本与 schema 状态 |

## 7. Secrets 与安全边界

- `.env.prod` 不提交、不进镜像、不作为构建参数或 artifact 上传；权限保持 600。非密钥参数放 `gateway.yaml`。
- `gateway` 与 `migrate` 分别只持有 runtime 与迁移凭据；`gateway` 不接收 `GATEWAY_MIGRATION_DATABASE_URL`。
- 宿主机登录、Docker socket/`docker` 组权限与 GitHub `production` environment 审批/分支保护共同控制部署权限；环境变量不是加密存储，当前应用不支持 `_FILE` secrets 文件注入（详见 `environment.md` §4.1/§4.2）。

## 8. 待办与未验证

- [ ] 自动定时备份、PITR 与跨地域灾备（`architecture.md` 列为后置项）。
- [ ] 备份恢复演练记录（`database.md` 有纪律、`architecture.md` §9 有演练矩阵，尚未产出演练记录）。
- [ ] 仓库内前置反向代理/入口配置（当前只绑定 `127.0.0.1:8080`）。
- [ ] `_FILE` secrets 文件注入（当前仅支持环境变量）。
