# 演练与复盘记录

> 阶段：运营 | 最后更新：2026-12-24 | 关联：[architecture.md](../architecture.md) §9、[operations.md](../operations.md)、[production.md](../production.md)、[runbooks/README.md](../runbooks/README.md)

## 一、当前状态

**尚无已执行演练记录**（上次演练日期：无）。本文只登记已真实执行的演练；未执行项标待办，不得用历史测试或口头确认代替演练记录。

## 二、演练矩阵（当前 IM 适用项）

完整矩阵与预期结果见 [architecture.md](../architecture.md) §9；相关步骤见对应 runbook。

| 演练主题 | 状态 | Runbook/入口 |
|---|---|---|
| migration 空库/增量/重复执行/失败恢复 | 部分自动化覆盖；未做完整演练记录 | [migration-failed.md](../runbooks/migration-failed.md)、测试报告 |
| PostgreSQL 备份/恢复（独立库验证） | **待办**（尚未执行并留记录） | [postgres-backup-restore.md](../runbooks/postgres-backup-restore.md) |
| 重启/崩溃恢复（容器级 kill/断电） | **待办**（优雅退出有代码测试；容器/断电未演练） | [graceful-shutdown-and-crash-recovery.md](../runbooks/graceful-shutdown-and-crash-recovery.md) |
| prod 安全闸门拒绝弱配置/占位符 | **待办**（单测覆盖闸门；生产栈未演练记录） | [prod-safety-gate.md](../runbooks/prod-safety-gate.md) |
| 幂等重放/事务一致性 | 由自动化测试覆盖；生产级演练待办 | [api.md](../api.md)、测试报告 |
| RAG/embedding 代际重建与回退 | 不适用（后续 I7/I7.5 阶段） | [architecture.md](../architecture.md) §8/§9 |
| 全栈容器故障（I8） | 不适用（后续阶段） | [architecture.md](../architecture.md) §9 |

## 三、记录格式与命名

- 文件：`docs/drills/YYYY-MM-DD-<主题>.md`（如 `YYYY-MM-DD-postgres-backup-restore.md`）；事故复盘同样存放于此，主题用 `<incident>` 并标注级别。
- 每份记录至少包含：
  1. **环境**：时间（UTC）、主机/系统、代码基线/镜像 tag、隔离措施（临时库/隔离网络，不触碰生产）；
  2. **步骤与真实输出**：实际执行命令与关键输出（脱敏，不含密钥/连接串/消息正文）；
  3. **结论**：通过/未通过、口径说明（与正式环境差异）、未覆盖/遗留项；
  4. **改进项**：负责人、期限、回灌的测试或文档。
- 记录写入后同步更新 [docs/README.md](../README.md)「演练日期索引」；历史记录不改旧结论，更正追加说明。

## 四、待办

- [ ] 完成首次 PostgreSQL 备份/独立库恢复演练并写记录
- [ ] 完成首次容器崩溃/重启与迁移失败恢复演练
- [ ] 确定演练频率（建议季度/重大发布前，待确认）与备份保留策略
