# 运维手册入口

> 阶段：运营 | 最后更新：2026-12-24 | 关联：[deploy/README.md](../deploy/README.md)、[production.md](production.md)、[observability.md](observability.md)、[runbooks/README.md](runbooks/README.md)

本文汇总部署/启停、健康检查、日志、指标、发布回滚、容量与故障入口；具体命令与配置以 [deploy/README.md](../deploy/README.md) 和 [environment.md](environment.md) 为准，本文不复制完整变量表。

## 一、运行形态

| 项 | 当前状态 | 权威 |
|---|---|---|
| 服务 | `postgres`、一次性 `migrate`、`gateway`（IM profile） | [deploy/README.md](../deploy/README.md) §2 |
| 端口 | gateway `127.0.0.1:8080`（prod）；PostgreSQL 不发布宿主端口 | [environment.md](environment.md) §4.1 |
| 数据卷 | prod：`cairn_prod_pgdata`；本地：`cairn_pgdata` | [environment.md](environment.md) §4 |
| 配置 | 非密钥在 `deploy/docker/gateway.yaml`；密钥在 `.env.prod` / GitHub environment | [environment.md](environment.md) §4 |
| 主机目录 | `/opt/cairn`（自动部署同步 compose、gateway.yaml、初始化脚本） | [deploy/README.md](../deploy/README.md) §3 |

## 二、启停与部署

| 操作 | 入口 |
|---|---|
| 本地开发起停 | [development.md](development.md) §3；`make up-db`、`make migrate`、`make up-gateway`、`make stop-gateway` |
| 类生产本地验证 | `make prod-config`、`make up-prod`、`make stop-prod`（使用 `.env.prod`） |
| 生产自动部署 | push `main` 或触发 `Deploy Gateway` workflow；见 [deploy/README.md](../deploy/README.md) §4 |
| 生产手工部署/升级 | [deploy/README.md](../deploy/README.md) §3、§5 |
| 停止/重建 gateway | `compose stop gateway`；`compose up -d --no-build --no-deps --force-recreate gateway`（先 `cd /opt/cairn` 并定义 `compose`） |
| 数据卷 | 无自动 reset 目标；删除卷是破坏性操作，见 [development.md](development.md) §3、§6 |

## 三、健康检查与就绪

- `GET /health`：进程存活探针，不检查依赖，返回 200 与 `service/version`；不能据此判断可接流量。
- `GET /ready`：数据库可用、schema 版本匹配且非 dirty 时返回 200，否则 503 统一错误体（`SERVICE_UNAVAILABLE`，`details.status = "not_ready"`）；不泄露连接串、密钥或堆栈。契约见 [contracts.md](contracts.md) 与调用说明 [api.md](api.md) §3。
- 就绪闸门：未就绪时业务请求被统一拒绝且无副作用；`/health` 仍返回 200。
- 容器健康检查（`compose.prod.yaml`）：PostgreSQL 用 `pg_isready`（5s 间隔、3s 超时、10 次重试）；gateway 用 `wget /ready`（10s 间隔、3s 超时、5 次重试）。

## 四、日志

- prod 为结构化 JSON；dev 可读文本。公共字段、事件名与脱敏禁止项见 [contracts.md](contracts.md)「日志与审计字段」与 [standards/go-engineering.md](standards/go-engineering.md) §6。
- 日志只输出脱敏摘要与 `req_id`/`error_code` 等固定字段；禁止密钥、DSN、token、`Authorization`/`X-API-Key`、请求体原文、完整消息正文、PII 与堆栈。错误响应里的 `request_id` 可用于日志串联。
- 查看日志（生产主机）：

```bash
cd /opt/cairn
compose() { docker compose --env-file .env.prod -f deploy/docker/compose.prod.yaml "$@"; }
compose logs --tail=200 gateway
compose logs --since 10m gateway postgres
```

- 一次性 `migrate` 的输出在执行 `compose run --rm migrate` 的终端或 GitHub Actions `Deploy Gateway` 日志中；容器已被 `--rm` 清理时 `compose logs migrate` 可能为空。

- 容器日志轮转：`compose.prod.yaml` 的 `gateway`/`migrate`/`postgres` 使用 `json-file`，单文件 `10m`、保留 `3` 个；集中式日志采集未实现（待办），详见 [observability.md](observability.md)。

## 五、指标、告警与当前缺口

- 当前可用观测：`/health`、`/ready`、Docker 容器状态/healthcheck、结构化日志；**没有**指标端点（Prometheus/OTel）、trace 导出、日志聚合或告警通知系统（均为待办）。
- 指标与告警项要求见 [database.md](database.md) §7.1/§7.2 与 [architecture.md](architecture.md) §6：迁移失败/dirty、连接池耗尽、死锁、备份过期、任务积压/租约过期、索引缺失/退化、恢复演练超期等。
- 告警阈值与通知渠道尚未定义（待办）：接入告警系统后在本文件登记阈值与处置链接，并把条目映射到 [incident-response.md](incident-response.md)。
- 当前本地健康检查只反映容器状态，不会主动通知；不要把它当作告警系统。

## 六、发布与回滚

- 发布顺序与禁止条件见 [release.md](release.md)；本文件不重复清单。
- 回滚首选旧版本 gateway 镜像、保留新 schema；自动部署失败只回滚 gateway 镜像，不回滚已应用迁移。命令见 [deploy/README.md](../deploy/README.md) §5。
- 数据恢复/换密等高风险操作先停写并备份，见 [runbooks/postgres-backup-restore.md](runbooks/postgres-backup-restore.md) 与 [runbooks/migration-failed.md](runbooks/migration-failed.md)。

## 七、容量与运行参数基线

以下来自版本化的 `deploy/docker/gateway.yaml`（当前值，修改需同步配置测试并走发布流程）：

| 参数 | 当前值 |
|---|---|
| HTTP 读/写/空闲超时 | `10s` / `10s` / `30s`；读请求头 `5s`；请求超时 `5s` |
| 请求体上限 | `1048576` 字节（1 MiB） |
| 限流 | `10` RPS、burst `20` |
| 数据库连接池 | 最大 `10`、最小 `1`、连接最长寿命 `300s` |
| 数据库超时 | 连接 `5s`、statement `5000ms`、lock `2000ms`、idle tx `10000ms` |
| 就绪/关闭超时 | `2s` / `10s` |
| 访问令牌 TTL | `900s` |

主机 CPU/内存/磁盘容量与数据库增长基线尚未压测（待办）；限流与连接池为当前默认值，不代表容量承诺。

## 八、故障目录与演练

| 症状 | 手册 |
|---|---|
| `/ready` 503、gateway 不 ready 或 DB 不可用 | [runbooks/service-unavailable.md](runbooks/service-unavailable.md) |
| 迁移失败、dirty、版本不匹配 | [runbooks/migration-failed.md](runbooks/migration-failed.md) |
| 备份、恢复与恢复验证 | [runbooks/postgres-backup-restore.md](runbooks/postgres-backup-restore.md) |
| 优雅停机、容器崩溃/重启 | [runbooks/graceful-shutdown-and-crash-recovery.md](runbooks/graceful-shutdown-and-crash-recovery.md) |
| prod 安全闸门拒绝启动 | [runbooks/prod-safety-gate.md](runbooks/prod-safety-gate.md) |
| 总索引与待建手册 | [runbooks/README.md](runbooks/README.md) |

演练矩阵见 [architecture.md](architecture.md) §9；已执行记录与待办见 [drills/README.md](drills/README.md)。当前尚无已执行演练记录（待办）。
