# postgres-backup-restore：备份、独立库恢复与验证

> 阶段：运营 | 最后更新：2026-12-24 | 关联：[runbooks/README.md](README.md)、[production.md](../production.md)、[database.md](../database.md)

## 一、当前能力与边界

- **仅支持手工逻辑备份/恢复**（`pg_dump`/`pg_restore`，PostgreSQL 17，与服务器主版本匹配）；自动定时备份、异地复制、保留轮转与 PITR 尚未实现（待办）。
- 生产迁移/发布前必须备份并校验可读；没有已验证备份不得执行高风险迁移（[release.md](../release.md) §二）。
- 先恢复到**独立临时数据库**验证，不直接覆盖生产数据；生产覆盖式恢复的切换步骤尚未演练（待办）。
- 先在隔离环境/临时主机演练并写 [drills](../drills/README.md) 记录后，再宣称恢复流程已演练。

## 二、备份

```bash
cd /opt/cairn
compose() { docker compose --env-file .env.prod -f deploy/docker/compose.prod.yaml "$@"; }

umask 077
mkdir -p /opt/cairn/backups
BACKUP="/opt/cairn/backups/cairn_gateway-$(date -u +%Y%m%dT%H%M%SZ).dump"
compose exec -T postgres sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc' > "$BACKUP"
```

- 备份文件含业务数据，按敏感数据保护：权限仅维护者可读、**不要提交仓库或上传到公开位置**；复制到主机之外的方式尚未实现（待办）。
- 校验可读（不打印数据内容）：

```bash
test -s "$BACKUP"
compose exec -T postgres pg_restore --list < "$BACKUP" > /dev/null
echo "backup readable: $BACKUP"
```

- 记录备份文件路径、UTC 时间与大小到发布/事故记录；若任一步失败，停止发布。

## 三、恢复到独立临时库（验证）

> 仅在临时验证库执行；不要将 `RESTORE_DB` 设为生产库名。恢复前确认该库不存在或可丢弃。

```bash
RESTORE_DB=cairn_restore_check
compose exec -T postgres sh -c 'dropdb -U "$POSTGRES_USER" --if-exists "$1"' sh "$RESTORE_DB"
compose exec -T postgres sh -c 'createdb -U "$POSTGRES_USER" "$1"' sh "$RESTORE_DB"
compose exec -T postgres sh -c 'pg_restore -U "$POSTGRES_USER" -d "$1" --no-owner --exit-on-error' sh "$RESTORE_DB" < "$BACKUP"
compose exec -T postgres sh -c 'psql -U "$POSTGRES_USER" -d "$1" -c "SELECT version, dirty FROM schema_migrations;"' sh "$RESTORE_DB"
```

- 恢复后核对 schema 版本、非 dirty 与关键业务数据（表/计数/最近记录按备份时点核对；具体查询随数据模型补充）。
- 验证完成后删除临时库（破坏性操作，确认库名后执行）：

```bash
compose exec -T postgres sh -c 'dropdb -U "$POSTGRES_USER" --if-exists "$1"' sh "$RESTORE_DB"
```

## 四、生产数据回滚（原则）

1. 确认数据丢失/损坏范围，停止写流量（`compose stop gateway`）并保留当前现场（如还能备份则先另行备份）。
2. 选择最近一个已校验的迁移前/定期备份，先在独立库验证恢复成功与数据一致性。
3. 生产覆盖恢复需要在停机窗口替换数据源（新实例/新卷），并重新验证 `/ready` 与业务数据；该切换流程**尚未演练**，需先补齐步骤并演练后才执行。
4. 不用破坏性 down 迁移代替备份恢复（[database.md](../database.md) §7.3）。

## 五、验收与留痕

- [ ] 备份文件可读，`pg_restore --list` 成功
- [ ] 独立库恢复退出码 0；`schema_migrations.dirty = false`
- [ ] 关键业务数据与备份时点一致
- [ ] 恢复过程与耗时记录到 [drills/](../drills/README.md) 或事故记录
- [ ] 操作全程未泄露 `.env.prod`、连接串、密码或业务正文

## 六、未覆盖 / 待办

- 自动定时备份、异地副本、保留轮转与 PITR（见 [production.md](../production.md) §四）。
- 生产覆盖式恢复的切换步骤与首次完整演练（当前无演练记录）。
