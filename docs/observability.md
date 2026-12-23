# 可观测性：健康、日志与指标入口

> 阶段：运营 | 最后更新：2026-12-24 | 关联：[operations.md](operations.md)、[contracts.md](contracts.md)、[database.md](database.md)、[standards/go-engineering.md](standards/go-engineering.md)

本文只说明当前可用的观测入口与缺口；字段/事件权威定义在 [contracts.md](contracts.md)「日志与审计字段」、[architecture.md](architecture.md) §6 与 [database.md](database.md) §7，不复述规则。

## 一、当前状态

| 能力 | 状态 | 入口/说明 |
|---|---|---|
| 存活/就绪探针 | 已实现 | `GET /health`、`GET /ready`；契约见 [contracts.md](contracts.md)，示例见 [api.md](api.md) §3 |
| 结构化日志 | 已实现 | stdout/stderr；dev 可读文本，prod JSON；字段与脱敏见下文 |
| 容器健康检查 | 已实现 | `compose.prod.yaml`：PostgreSQL `pg_isready`，gateway `wget /ready` |
| 容器日志轮转 | 已实现（prod） | `json-file`，单文件 `10m`、最多 `3` 个（gateway/migrate/postgres） |
| 指标端点（Prometheus 等） | 未实现（待办） | 当前无 `/metrics` |
| trace/span 导出 | 未实现（待办） | 现以 `req_id` 串联日志与错误响应 |
| 日志聚合/检索平台 | 未实现（待办） | 仅宿主机 `docker compose logs` |
| 告警与通知 | 未实现（待办） | 无 alert 规则、无通知渠道 |

## 二、健康检查

- `GET /health`：仅表示进程可响应，不检查数据库；返回 `status/service/version`。容器 Uptime 或 `/health` 正常不能代表可服务。
- `GET /ready`：检查当前 IM profile 的数据库连接、schema 版本匹配且非 dirty；成功 200，否则 503 统一错误体（`SERVICE_UNAVAILABLE`，`details.status = "not_ready"`），不泄露 DSN/密钥/堆栈。
- 就绪闸门拒绝未就绪期间的业务请求；`/health` 不鉴权也可访问，但不得泄露内部配置。

```bash
curl -sS -i http://127.0.0.1:8080/health
curl -sS -i http://127.0.0.1:8080/ready
```

## 三、日志

- 公共字段：`ts/level/service/req_id/session_id/event/upstream/status/duration_ms/error_code/attempt`（无值省略）；事件名与审计字段见 [contracts.md](contracts.md)「日志与审计字段」。当前 IM 落地的事件示例：`request_completed`、`panic_recovered`、`migrations_applied`、`identity_token_exchange`、`identity_auth_failed`。
- 脱敏红线：不记录 API key、访问令牌、密码、签名、`Authorization`/`X-API-Key`、外部身份 subject、昵称/头像/展示资料、请求体原文、完整 prompt、完整消息正文、`Idempotency-Key` 或 PII；错误响应带 `request_id`，日志按 `req_id` 串联。
- 查看日志：

```bash
# 生产主机（先 cd /opt/cairn 并定义 compose()，见 operations.md §四）
compose logs --tail=200 gateway
compose logs --tail=200 postgres
compose logs --since 10m gateway
```

- 本地开发：`docker compose -f deploy/docker/compose.yaml logs -f gateway`；`make migrate-local` / `make serve-gateway` 输出到当前终端。
- 按请求追踪：从错误响应取 `request_id`，只按该 ID 或固定 `error_code` 检索，不把请求正文贴入工单。

## 四、指标与告警（要求 vs 现状）

- [database.md](database.md) §7.1 列出目标指标（连接池、查询延迟/SQLSTATE、慢查询、锁等待、autovacuum/膨胀、schema 版本、迁移/任务/索引/检索等）；[architecture.md](architecture.md) §6 要求最小指标/trace 与审计。当前 IM 阶段**尚未实现指标导出**，不得声称已有监控覆盖。
- [database.md](database.md) §7.2 要求告警项：迁移失败/dirty、连接池耗尽、死锁、备份过期、任务积压/租约过期、索引缺失或退化、恢复演练超期。阈值与通知渠道尚未定义（待办），接入后登记到 [operations.md](operations.md) §五与 [incident-response.md](incident-response.md)。
- 在接入前，发布后与日常巡检只能依赖 `/ready`、容器健康状态与日志；人工巡检步骤见 [maintenance.md](maintenance.md)。

## 五、审计

- 平台身份审计事件（`identity_token_exchange`/`identity_auth_failed`）字段与禁止项见 [contracts.md](contracts.md)「日志与审计字段」；IM 业务审计/消息相关留存要求见各 change 规格与 [database.md](database.md) §7.1。
- 审计日志与普通 JSON 日志当前共用 stdout 输出，尚无独立审计存储/防篡改导出（待办，随后续阶段扩展）。

## 六、待办清单

- [ ] 指标端点与采集（连接池、请求、数据库、后续任务/检索指标）
- [ ] trace/span 导出与跨服务 `req_id` 关联（Python/Go 全链路）
- [ ] 日志聚合、保留与访问控制
- [ ] 告警规则、阈值、通知渠道与 runbook 映射
- [ ] 独立审计存储与保留策略
