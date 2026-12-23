# 事故响应与复盘

> 阶段：运营 | 最后更新：2026-12-24 | 关联：[runbooks/README.md](runbooks/README.md)、[operations.md](operations.md)、[production.md](production.md)

## 一、分级

按用户影响定级，不机械照搬告警级别；当前尚无自动告警，可由人工/用户反馈触发。

| 级别 | 定义 | 典型例子 |
|---|---|---|
| SEV1 | 全站不可用、核心写链路中断或有数据丢失风险 | gateway/PostgreSQL 整体不可用、`/ready` 持续 503 且无可用实例、数据卷损坏或误删、疑似数据泄露 |
| SEV2 | 核心功能持续出错、迁移失败阻断发布或关键安全配置失效 | 消息发送持续失败/大量 5xx、迁移失败导致无法上线、令牌验签全部失败、备份失败 |
| SEV3 | 局部降级、单条错误、可自愈 | 个别请求 4xx/5xx、限流触发的短时 429、单次重启后自动恢复 |

## 二、角色与升级

- 当前未定义值班体系：由维护者兼任发现、处置与记录；多人协作后需明确值班/处置/记录分工。
- 响应目标尚未承诺（待办）：无 7×24 告警与 SLA；发生事故时先记录时间线，后续按演练与真实事故数据设定响应时限。
- 升级规则：
  - 最近有发布/迁移 → 先评估回滚 gateway 镜像（保留 schema），见 [release.md](release.md) §六。
  - 疑似数据损坏/泄露 → 立即停写（`compose stop gateway`），保留现场，按备份恢复或凭据轮换处理。
  - 短时无法恢复 → 对外说明影响与预计恢复时间（渠道由维护者确定，待办）。
  - 无法判断根因 → 按 [runbooks/README.md](runbooks/README.md) §四 通用排查顺序收集证据，不反复试错破坏现场。

## 三、流程

1. **发现**：人工巡检、发布验证、用户反馈或日志/探针异常；记下 UTC 时间、影响接口、错误码、`request_id`，不记录密钥/正文。
2. **止血**：确认影响面；最近有发布/配置变更 → 优先回滚镜像或恢复上一版配置；未就绪时保持就绪闸门拒绝流量。
3. **恢复**：按 [runbooks/](runbooks/README.md) 对应手册执行；数据问题走 [postgres-backup-restore.md](runbooks/postgres-backup-restore.md)，迁移问题走 [migration-failed.md](runbooks/migration-failed.md)。
4. **验证**：`/health`、`/ready` 恢复；业务接口冒烟通过；日志错误停止增长；无重复副作用；备份/数据一致性核对。
5. **留痕与复盘**：保存时间线、执行的命令与脱敏输出；SEV1/SEV2 在恢复后 3 个工作日内（目标）写入 `docs/drills/YYYY-MM-DD-<incident>.md` 并补充测试或文档；该期限为初定目标，尚未经实际演练校准。

## 四、告警处置索引

- 当前**未接入告警系统**（见 [observability.md](observability.md)）；下表按故障症状映射到手册入口，接入告警后替换为实际告警名与级别。

| 症状类别 | 常见级别 | 处置 |
|---|---|---|
| `/ready` 503、gateway 不 ready、DB 不可用 | SEV1/SEV2 | [service-unavailable.md](runbooks/service-unavailable.md) |
| 迁移失败、dirty、版本不匹配 | SEV2 | [migration-failed.md](runbooks/migration-failed.md) |
| 备份/恢复操作与恢复校验 | SEV1/SEV2 | [postgres-backup-restore.md](runbooks/postgres-backup-restore.md) |
| 优雅停机/容器崩溃后重启 | SEV2/SEV3 | [graceful-shutdown-and-crash-recovery.md](runbooks/graceful-shutdown-and-crash-recovery.md) |
| prod 安全闸门拒绝启动 | SEV2 | [prod-safety-gate.md](runbooks/prod-safety-gate.md) |

- 恢复后确认探针与容器状态自动恢复；**不要**靠静默告警、放宽阈值或绕过安全闸门冒充恢复。

## 五、复盘模板

```markdown
# 事故复盘：<标题>（YYYY-MM-DD）
- 级别：SEV1/2/3
- 时间线：发现 / 止血 / 恢复（UTC）
- 影响：接口或数据范围、持续时长
- 根因：直接原因 + 为什么没提前发现/挡住
- 处置：止血与恢复步骤、回滚版本、备份使用情况
- 改进项：改进 | 负责人 | 期限 | 状态（含补回测试/文档/告警）
```

原则：对事不对人；每条改进项有负责人与期限；能回灌为测试或检查的必须落地（见 [development-loop.md](standards/development-loop.md) 与 [testing-standards.md](standards/testing-standards.md)）。
