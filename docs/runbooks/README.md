# 运行手册索引（Runbooks）

> 阶段：运营 | 最后更新：2026-12-24 | 关联：[operations.md](../operations.md)、[release.md](../release.md)、[environment.md](../environment.md)

按故障症状组织的可复制操作手册。配置项含义以 [environment.md](../environment.md) 为准；发布规则见 [release.md](../release.md)；演练记录见 [drills/README.md](../drills/README.md)。

## 一、使用约定

- 生产命令默认在 `/opt/cairn` 执行，先定义：

```bash
cd /opt/cairn
compose() { docker compose --env-file .env.prod -f deploy/docker/compose.prod.yaml "$@"; }
```

- 禁止把 `.env.prod`、数据库 URL、token 或 secret 值打印到终端/工单；日志与输出只保留脱敏摘要。
- 涉及删除数据、覆盖数据库、改角色密码或强制改迁移状态的操作，先停写、备份并确认可回滚；未验证的步骤不得写成已演练。
- 每个手册按「症状 → 确认 → 处置 → 恢复验收 → 未覆盖/待办」组织；未验证项明确标注。

## 二、当前适用手册（IM profile）

| 症状/场景 | 手册 | 状态 |
|---|---|---|
| `/ready` 503、gateway 不 ready、数据库不可用 | [service-unavailable.md](service-unavailable.md) | 初版 |
| `migrate` 失败、schema dirty、版本不匹配 | [migration-failed.md](migration-failed.md) | 初版（force/down 流程待补齐） |
| 备份、恢复到独立库与验证 | [postgres-backup-restore.md](postgres-backup-restore.md) | 初版（手工备份，无自动定时/异地） |
| 优雅停机、容器崩溃后重启与恢复 | [graceful-shutdown-and-crash-recovery.md](graceful-shutdown-and-crash-recovery.md) | 初版 |
| `APP_ENV=prod` 安全闸门拒绝启动 | [prod-safety-gate.md](prod-safety-gate.md) | 初版 |

## 三、后续阶段待建手册

按 [architecture.md](../architecture.md) §8 规划，随对应能力落地后创建，当前阶段不适用：

- `upstream-timeout-sse-disconnect`（Python/网关流式链路）
- `rag-index-rebuild`、`embedding-version-switch-rollback`（RAG / 向量代际）
- `task-recovery-idempotent-replay`（长任务与租约）
- 上述手册落地前，相关故障按 [incident-response.md](../incident-response.md) 升级处理并记入待办。

## 四、通用排查顺序

1. **确认影响面**：是全站失败还是单接口/单请求；记录发现时间、错误码与 `request_id`。
2. **看容器与探针**：`compose ps`、`/health`、`/ready`（语义见 [contracts.md](../contracts.md)）。
3. **看日志**：`compose logs --tail=200 gateway`、`compose logs --tail=200 postgres`；过滤时只用 `request_id`/`error_code`，不要输出敏感值。
4. **核对数据库与迁移**：检查 `schema_migrations` 的 `version`/`dirty`，确认 PostgreSQL 容器健康。
5. **关联最近变更**：最近是否发布、迁移或修改 `.env.prod`/`gateway.yaml`；有则优先评估回滚（[deploy/README.md](../../deploy/README.md) §5）。
6. **止血与记录**：按对应手册处置；升级为事故时按 [incident-response.md](../incident-response.md) 记录时间线与证据。

## 五、常用只读命令

```bash
cd /opt/cairn
compose() { docker compose --env-file .env.prod -f deploy/docker/compose.prod.yaml "$@"; }

compose ps
compose logs --tail=100 gateway
curl -sS http://127.0.0.1:8080/health
curl -sS http://127.0.0.1:8080/ready
compose exec -T postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT version, dirty FROM schema_migrations;"'
```

## 六、告警处置入口

当前未接入告警系统（见 [observability.md](../observability.md)）；收到人工/用户报告时，从 §四 开始并按 [incident-response.md](../incident-response.md) 定级。接入告警后，在 `incident-response.md`「告警处置索引」逐条映射到本目录手册。
