# service-unavailable：`/ready` 503 / gateway 不可用

> 阶段：运营 | 最后更新：2026-12-24 | 关联：[runbooks/README.md](README.md)、[operations.md](../operations.md)、[release.md](../release.md)

## 一、症状

- `GET /ready` 返回 503（统一错误体，`SERVICE_UNAVAILABLE`，`details.status = "not_ready"`），业务请求被就绪闸门拒绝。
- `GET /health` 可能仍是 200（只表示进程存活，不代表可服务）。
- 生产发布后 gateway 容器不断重启或 Docker healthcheck 标记 unhealthy。

## 二、确认

```bash
cd /opt/cairn
compose() { docker compose --env-file .env.prod -f deploy/docker/compose.prod.yaml "$@"; }

compose ps
compose logs --tail=200 gateway
compose logs --tail=200 postgres
curl -sS -i http://127.0.0.1:8080/health
curl -sS -i http://127.0.0.1:8080/ready
```

本地开发对应命令见 [development.md](../development.md) §3、§6；类生产本地栈用 `make prod-config`/`make up-prod`。

## 三、常见原因与处置

| 现象 | 可能原因 | 处置 |
|---|---|---|
| 仅 `/ready` 503，日志提示数据库连接失败/超时 | PostgreSQL 未启动、未 healthy、连接串/凭据错误 | 先修 PostgreSQL（见下行）；检查 `.env.prod` 中凭据与角色是否匹配，**不要打印环境文件** |
| `postgres` 容器未 healthy | 容器停止、数据卷/磁盘问题 | 查看 `compose logs --tail=200 postgres` 与宿主磁盘；配置未变且仅进程停止时可 `compose up -d --wait postgres`；仍失败转入 [postgres-backup-restore.md](postgres-backup-restore.md) |
| `/ready` 提示 schema 版本不匹配或 dirty | 迁移未执行/失败/版本不兼容 | 按 [migration-failed.md](migration-failed.md) 处理；不要绕过就绪闸门 |
| 改过数据库密码后 gateway 认证失败 | 初始化脚本只在首次初始化执行，已有数据卷不会自动改角色密码 | 按 [environment.md](../environment.md) §4.1/§4.2 与 [deploy/README.md](../../deploy/README.md) §6 更新角色密码或恢复数据卷 |
| gateway 启动即退出，日志为配置校验错误 | 缺失/弱密钥、`APP_ENV=prod` 闸门拒绝 | 按 [prod-safety-gate.md](prod-safety-gate.md) 处理 |
| 刚发布后出现，之前正常 | 新镜像/配置/迁移问题 | 先评估回滚 gateway 镜像（保留 schema）：[deploy/README.md](../../deploy/README.md) §5；同时保留日志与 `request_id` |
| 请求量突增后出现 503/超时 | 限流、连接池或上游超时 | 核对 [operations.md](../operations.md) §七 当前限流/连接池值；记录时间线，容量评估列为待办 |

## 四、恢复与验收

```bash
compose ps
curl -sS -i http://127.0.0.1:8080/health
curl -sS -i http://127.0.0.1:8080/ready
compose logs --tail=100 gateway
```

- [ ] `postgres`、`gateway` 为 healthy，`migrate` 正常完成
- [ ] `/health` 与 `/ready` 均返回 200
- [ ] 调用一个受保护业务接口验证读写正常（见 [api.md](../api.md)）；不要只看健康检查
- [ ] 日志无新增 ERROR/panic，无密钥、DSN、token 或消息正文
- [ ] 若导致用户影响或回滚，按 [incident-response.md](../incident-response.md) 留痕

## 五、未覆盖 / 待办

- 告警通知、连接池耗尽/自动重启等尚未自动化（见 [observability.md](../observability.md)）。
- 多实例与自动故障转移不在当前范围；恢复过程可能包含停机。
