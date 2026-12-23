# 运维速查卡

> 阶段：运营 | 最后更新：2026-12-24 | 关联：[incident-response.md](incident-response.md)、[runbooks/README.md](runbooks/README.md)、[operations.md](operations.md)

一页命令卡，只放最常用入口；完整步骤见 runbook 与部署文档。生产命令默认在 `/opt/cairn` 执行。

```bash
cd /opt/cairn
compose() { docker compose --env-file .env.prod -f deploy/docker/compose.prod.yaml "$@"; }
```

## 一、先看状态

```bash
compose ps
curl -sS -i http://127.0.0.1:8080/health
curl -sS -i http://127.0.0.1:8080/ready
```

`/health` 200 只表示进程存活；`/ready` 200 才表示数据库可用、schema 版本匹配且非 dirty（见 [contracts.md](contracts.md)）。

## 二、看告警

- 告警入口：**未接入**（见 [observability.md](observability.md)）。
- 当前替代：`compose ps` 容器健康状态、`/ready`、日志抽查。
- 告警处置：接入后映射到 [incident-response.md](incident-response.md) §四；当前按 [runbooks/README.md](runbooks/README.md) §四 通用排查。

## 三、看日志

```bash
compose logs --tail=200 gateway
compose logs --since 10m gateway postgres
```

一次性 `migrate` 的输出在执行 `compose run --rm migrate` 的终端或 Actions 部署日志中；`--rm` 后 `compose logs migrate` 可能为空。

日志脱敏：不要输出 `.env.prod`、数据库 URL、token、请求正文或消息正文；按错误响应里的 `request_id` 关联。

## 四、最近发生了什么

```bash
compose ps
docker inspect -f '{{.Config.Image}}' "$(compose ps -q gateway)"
compose exec -T postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT version, dirty FROM schema_migrations;"'
compose logs --tail=100 gateway
```

最近发布版本：GitHub Actions `Deploy Gateway` 运行记录 + 当前 gateway 镜像 tag（workflow 传入 commit SHA）；发布记录表见 [release.md](release.md) §七。

## 五、常用处置

| 场景 | 命令 / 入口 |
|---|---|
| 回滚到上一版 gateway 镜像（不回滚 schema） | [deploy/README.md](../deploy/README.md) §5 |
| 重启 gateway | `compose up -d --no-build --no-deps --force-recreate gateway` |
| 停写 / 恢复写 | `compose stop gateway`；`compose up -d --no-build --no-deps --wait gateway` |
| 进入数据库命令行（只读排查） | `compose exec postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"'` |
| 备份 / 恢复 | [postgres-backup-restore.md](runbooks/postgres-backup-restore.md) |
| `/ready` 503 / 服务不可用 | [service-unavailable.md](runbooks/service-unavailable.md) |
| 迁移失败 / dirty | [migration-failed.md](runbooks/migration-failed.md) |
| prod 安全闸门拒绝启动 | [prod-safety-gate.md](runbooks/prod-safety-gate.md) |

## 六、本地开发速查

```bash
make up-db
make migrate
make up-gateway
make test-go
make docs-check
make validate-spec
make arch-check
```

完整开发流程见 [development.md](development.md)；测试命令索引见 [testing.md](testing.md)。

## 七、升级为事故

- 分级、流程与复盘：[incident-response.md](incident-response.md)
- 证据保存：UTC 时间线、指令与脱敏输出、`request_id`、镜像/迁移版本；不要把密钥或消息正文写入记录。
- 恢复后写复盘/演练记录到 `docs/drills/YYYY-MM-DD-主题.md`，改进项回灌测试或文档（见 [development-loop.md](standards/development-loop.md)）。
