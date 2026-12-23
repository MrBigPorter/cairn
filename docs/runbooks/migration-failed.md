# migration-failed：迁移失败、dirty 或 schema 版本不匹配

> 阶段：运营 | 最后更新：2026-12-24 | 关联：[runbooks/README.md](README.md)、[database.md](../database.md)、[release.md](../release.md)

## 一、症状

- 自动部署在 `compose run --rm migrate` 阶段失败；gateway 未重建或未 ready。
- 日志出现 `migration_failed`；或 `schema_migrations.dirty = true`。
- `/ready` 503，日志提示 schema 版本不匹配/未迁移；gateway 拒绝就绪。

## 二、确认（只读优先）

```bash
cd /opt/cairn
compose() { docker compose --env-file .env.prod -f deploy/docker/compose.prod.yaml "$@"; }

compose ps -a
compose logs --tail=200 postgres
compose logs --tail=200 gateway
compose exec -T postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT version, dirty FROM schema_migrations;"'
curl -sS -i http://127.0.0.1:8080/ready
```

- 自动部署的失败原文在 GitHub Actions `Deploy Gateway` 的 `Deploy via SSH` 日志中（日志不含 secret 值）。
- 手工复现/查看迁移输出（确认数据库状态后再执行，避免反复重试）：

```bash
compose run --rm migrate
```

## 三、处置

| 状态 | 处置 |
|---|---|
| 迁移前失败（连接、权限、配置、数据库不可用） | 先修 PostgreSQL/凭据/配置；数据库恢复后重新执行迁移，再做发布后验证 |
| 迁移失败且 `dirty = false` | 按失败日志定位具体 migration；已合并的 migration **不可修改**，修复只能追加新迁移（见 [database.md](../database.md) §2）；在测试库验证后走发布流程 |
| 迁移失败且 `dirty = true` | **不要**把 dirty 手工改成成功，也不要直接重跑期望自动修复；先核对实际 schema 与失败 migration，保留现场与备份，由维护者决定前向修复或从备份恢复。当前 `migrate` 命令只执行 up，不提供受控 force/down 参数（待办：补齐并演练 dirty 恢复流程） |
| schema 版本与代码不匹配 | 确认是否漏跑 `migrate` 或回滚到了不兼容镜像；部署必须使用兼容 schema 的镜像（expand-contract，见 [database.md](../database.md) §2） |
| 怀疑数据损坏或迁移留下半套 schema | 停写 gateway，按 [postgres-backup-restore.md](postgres-backup-restore.md) 从迁移前备份恢复；记录事故 |

迁移前必须已有可读备份；若未备份，先停下评估，不要执行破坏性修复。回滚应用镜像不会回滚已应用的迁移（见 [release.md](../release.md) §六）。

## 四、恢复与验收

```bash
compose exec -T postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT version, dirty FROM schema_migrations;"'
compose run --rm migrate
compose up -d --no-build --no-deps --wait gateway
curl -sS -i http://127.0.0.1:8080/health
curl -sS -i http://127.0.0.1:8080/ready
```

- [ ] `schema_migrations` 的 `version` 符合预期且 `dirty = false`
- [ ] `compose run --rm migrate` 退出码 0（重复执行为幂等成功）
- [ ] `/health`、`/ready` 返回 200
- [ ] 业务冒烟通过（[api.md](../api.md)），日志无 ERROR/敏感信息
- [ ] 迁移/恢复过程已留证据，必要时写事故复盘

## 五、未覆盖 / 待办

- 受控 force/down 流程尚未固化与演练（当前命令不暴露这些参数）；生产优先前向修复或备份恢复。
- 尚无已完成的生产迁移失败/恢复演练记录，见 [drills/README.md](../drills/README.md)。
