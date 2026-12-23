# graceful-shutdown-and-crash-recovery：优雅停机与崩溃恢复

> 阶段：运营 | 最后更新：2026-12-24 | 关联：[runbooks/README.md](README.md)、[operations.md](../operations.md)、[architecture.md](../architecture.md)

## 一、行为基线

- `gateway` 收到 `SIGTERM`/`SIGINT` 时优雅退出：停止接收新请求 → 等待在途请求（关闭超时 `GATEWAY_SHUTDOWN_TIMEOUT_SECONDS=10`，见 `deploy/docker/gateway.yaml`）→ 关闭数据库连接池。
- 关闭期间被拒绝的新请求返回统一错误体 `SERVICE_UNAVAILABLE`（503，retryable）；客户端应带退避重试，必要时复用同一 `Idempotency-Key`（语义见 [api.md](../api.md) 与 [contracts.md](../contracts.md)）。
- `compose.prod.yaml`：`postgres` 与 `gateway` 为 `restart: unless-stopped`；`migrate` 为一次性任务（`restart: "no"`）。数据保存在命名卷 `cairn_prod_pgdata`，容器重启不会清空数据。
- 卷/容器删除是破坏性操作；仓库不提供自动 reset 或清理命令。

## 二、正常停机与重启（生产）

```bash
cd /opt/cairn
compose() { docker compose --env-file .env.prod -f deploy/docker/compose.prod.yaml "$@"; }

compose stop gateway
compose up -d --no-build --no-deps --wait gateway
compose ps
curl -sS http://127.0.0.1:8080/health
curl -sS http://127.0.0.1:8080/ready
```

- 数据库停止：`compose stop postgres`（会中断所有数据库访问）；确认无写流量后再执行；恢复用 `compose up -d --wait postgres`，随后确认 gateway `/ready`。
- 本地开发：`make stop-gateway`、`make up-gateway`、`make stop-db`、`make up-db`（见 [development.md](../development.md) §3）。

## 三、崩溃/重启后的确认

```bash
compose ps
compose logs --tail=200 gateway
compose logs --tail=200 postgres
curl -sS http://127.0.0.1:8080/ready
compose exec -T postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT version, dirty FROM schema_migrations;"'
```

- `restart: unless-stopped` 会自动拉起异常退出的 `gateway`/`postgres`；若反复重启，查看日志并按 [service-unavailable.md](service-unavailable.md)、[prod-safety-gate.md](prod-safety-gate.md) 或 [migration-failed.md](migration-failed.md) 处理。
- 检查数据卷仍存在（`docker volume ls | grep cairn_prod_pgdata`），确认未发生误删卷。
- 崩溃时未完成请求的结果以数据库事务与幂等语义为准；按 [api.md](../api.md) 验证重试/重放行为，不假设未完成请求已成功。

## 四、验收

- [ ] `postgres`、`gateway` 为 healthy；`/health`、`/ready` 返回 200
- [ ] `schema_migrations` 非 dirty，版本符合预期
- [ ] 业务接口冒烟通过；重试未产生重复副作用
- [ ] 日志中无堆栈、密钥、DSN、token 或消息正文
- [ ] 异常停止/恢复时间线记录到事故或演练记录

## 五、未覆盖 / 待办

- 容器级 `SIGKILL`、断电、磁盘满与跨主机恢复尚无演练记录（见 [drills/README.md](../drills/README.md)）。
- 未部署多实例/负载均衡；重启窗口可能导致短时不可用。
