# 发布与变更规范

> 阶段：部署 | 最后更新：2026-12-24 | 关联：[deploy/README.md](../deploy/README.md)、[production.md](production.md)、[runbooks/README.md](runbooks/README.md)

本文只定规则：**能不能发、发前查什么、何时回滚**。部署命令与环境变量见 [deploy/README.md](../deploy/README.md) 与 [environment.md](environment.md)；数据迁移与备份纪律见 [database.md](database.md)。

## 一、版本与责任

- 镜像版本：`ghcr.io/mrbigporter/cairn-gateway:<git-sha>`；自动部署固定到当前 commit SHA。`latest` 只作辅助 tag，不用于生产回滚目标。
- 当前没有 `vX.Y.Z` 发布 tag 或独立 staging 环境；生产部署由 `main` 分支变更触发，或经 `workflow_dispatch` 手动触发。
- 自动链路：`main` 上 `go/**`、`deploy/docker/**` 或 workflow 变化 → `build` 构建并推送 GHCR → `deploy` job（GitHub `production` environment）同步配置、写入 `.env.prod`、执行迁移并启动 gateway。
- 操作人即责任人：发布前自查本清单，发布后填写 §七记录；未完成备份与回滚路径确认不得发布。

## 二、发布前检查

- [ ] 变更已合入 `main`，工作区无未提交改动
- [ ] 本地门禁通过：`make docs-check`、`make validate-spec`、`make arch-check`
- [ ] 全量测试通过：`make test`（需 `TEST_DATABASE_URL`；缺环境必须失败，不得用 `make test-go` 替代门禁）
- [ ] 接口/契约文档同步：`docs/contracts.md`、`contracts/*.json`、[api.md](api.md) 无漂移
- [ ] 涉及迁移：已在测试库验证 up/down 与失败恢复；按 expand-contract 保持对 N-1 应用兼容（见 [database.md](database.md) §2）
- [ ] 文档已同步：`docs/README.md`、[current-task.md](current-task.md)、相关 runbook/报告
- [ ] 已过 [production.md](production.md) §六 上线前检查（未完成项须在发布记录中列明）
- [ ] 生产迁移前已备份并校验可读；备份未完成不得执行迁移（当前无自动备份，见 [runbooks/postgres-backup-restore.md](runbooks/postgres-backup-restore.md)）
- [ ] 迁移状态非 dirty；`/ready` 反映的 schema 版本符合预期
- [ ] 回滚路径确认：上一版本 `<git-sha>` 镜像可获取，知道如何切回

## 三、禁止发布

- 本地门禁、全量测试或独立评审未通过。
- 备份失败、不可读或校验不通过。
- 迁移处于 dirty 或数据库不可用；先按 [migration-failed runbook](runbooks/migration-failed.md) 处理。
- 没有可回滚的旧版本镜像。
- 破坏性变更（删表/删列/改语义/删除数据）未拆成多次发布，或未准备已验证恢复点。
- 需要绕过 `APP_ENV=prod` 安全闸门（debug、mock 身份、默认口令、占位符密钥）才能启动。

## 四、发布流程（入口）

固定顺序：**备份并校验 → 检查迁移状态 → 执行迁移 → 启动新版本 → 健康检查与冒烟**；备份或迁移失败必须停在启动前。

| 方式 | 操作入口 | 说明 |
|---|---|---|
| 自动发布 | push 到 `main` 或在 Actions 触发 `workflow_dispatch` | workflow 负责同步文件、拉镜像、迁移、重建 gateway 并等待 `/ready` |
| 手工发布 | [deploy/README.md](../deploy/README.md) §3、§5 | 按 `compose up -d --wait postgres` → `compose run --rm migrate` → `compose up ... gateway` 顺序执行 |
| 类生产本地验证 | `make prod-config`、`make up-prod` | 只用于本地验证，不等同于生产发布 |

当前没有 staging 环境；差异与补齐项见 [production.md](production.md) §六 与 `docs/README.md` 目标文档清单。

## 五、发布后验证

- [ ] `compose ps`：`postgres`、`gateway` 为 healthy，`migrate` 正常退出
- [ ] `GET /health` 返回 200，`GET /ready` 返回 200（语义见 [contracts.md](contracts.md)）
- [ ] 调用本次变更相关的业务接口（健康检查不等于业务正确；IM 接口见 [api.md](api.md)）
- [ ] 日志无新增 ERROR/panic，未出现密钥、DSN、token 或消息正文
- [ ] 迁移版本符合预期，无 dirty
- [ ] 监控/告警入口正常；当前告警尚未接入，记入待办（见 [observability.md](observability.md)）

## 六、回滚

- **首选**：切回旧版本 gateway 镜像，不自动执行迁移；保留新 schema（expand 兼容 N-1 应用）。
- 自动回滚：`gateway` 未 ready 时，workflow 尝试用上一个镜像重建；**只回滚容器镜像，不回滚已应用的数据库迁移**。
- 手工回滚：按 [deploy/README.md](../deploy/README.md) §5 指定 `GATEWAY_IMAGE` 重建 gateway。
- **禁止**用旧版本跑不兼容的新 schema；破坏性 down 迁移仅作最后手段且须明确数据损失并事先备份。
- 数据回滚：先停写（`compose stop gateway`），再按 [postgres-backup-restore.md](runbooks/postgres-backup-restore.md) 从已验证备份恢复。
- 触发回滚：`/ready` 持续失败、核心告警、业务冒烟失败、数据不一致或错误持续增长。

## 七、发布记录

| 版本（`<git-sha>`） | 时间（UTC） | 操作人 | 结果 | 备注 |
|---|---|---|---|---|
| 待开始生产发布后填写 | — | — | 成功 / 回滚 / 中止 | 摘要、异常处理、备份位置与回滚版本 |
