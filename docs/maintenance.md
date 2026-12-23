# 例行维护与升级

> 阶段：维护 | 最后更新：2026-12-24 | 关联：[production.md](production.md)、[operations.md](operations.md)、[runbooks/README.md](runbooks/README.md)

## 一、例行维护总表

当前无自动定时任务；下列事项需人工执行或标待办。未执行过的演练/巡检不得写成已通过。

| 频率 | 事项 | 入口/现状 |
|---|---|---|
| 每日 | 备份成功、校验可读并复制到主机之外 | **待办**：尚无自动备份/异地副本，见 [production.md](production.md) §四 |
| 每日 | 查看告警与监控目标 | **待办**：未接入监控告警，见 [observability.md](observability.md) |
| 每次发布/迁移前 | 手工备份并校验；检查 `/ready` 与迁移状态 | [release.md](release.md) §二、[postgres-backup-restore.md](runbooks/postgres-backup-restore.md) |
| 每周 | 检查磁盘占用（数据库、Docker 日志、备份） | 人工：`df -h`、`docker system df`（尚无脚本/演练记录） |
| 每周 | 抽查错误日志与异常重启 | `compose logs --since 7d gateway`（见 [operations.md](operations.md) §四） |
| 每月 | 评估依赖、基础镜像与运行环境升级 | §二（人工评估） |
| 每季度 / 重大发布前 | 备份恢复演练并写记录 | [drills/README.md](drills/README.md)（**尚无记录，待办**） |
| 按需 | 数据排查、角色/密码变更、schema 变更 | [runbooks/README.md](runbooks/README.md) 对应手册 |

## 二、依赖与运行环境升级

通用步骤：**改版本/锁定 → 本地验证与全量测试 → 评审 → 按发布流程上线 → 异常则回滚**。

| 对象 | 位置 | 验证 |
|---|---|---|
| Go 运行时 | `go/go.mod`（`go 1.27`）、`deploy/docker/gateway.Dockerfile`（`golang:1.27-alpine@sha256:...`） | `cd go && go vet ./...`、`make test`、`make arch-check`、镜像构建 |
| Go 依赖 | `go/go.mod`、`go/go.sum` | `go mod tidy` 后有意识审查 diff；`make test`、`make arch-check` |
| 运行基础镜像 | `gateway.Dockerfile`（`alpine:3.22@sha256:...`） | 重新构建镜像、`/health`/`/ready`、非 root/只读验证 |
| PostgreSQL 镜像 | `deploy/docker/compose.prod.yaml`、`compose.yaml` 中固定 tag + digest | 迁移矩阵测试（真实 PostgreSQL 17）、备份/恢复兼容性 |
| Python 运行时/依赖 | `python/pyproject.toml`（`>=3.12,<3.13`）、`python/uv.lock` | `make sync`、`make fmt`、后续 Python 测试落地后跑全量测试 |
| GitHub Actions / 部署脚本 | `.github/workflows/deploy-gateway.yml`、`deploy/docker/postgres/init/` | 评审 diff、`compose config --quiet`、类生产栈 `make up-prod` 验证 |

升级后同步更新 [environment.md](environment.md)（如版本约束变化）、[architecture.md](architecture.md)/ADR 与发布记录；破坏性升级按 [release.md](release.md) 拆分为多次发布。

## 三、数据保留期总表

| 数据 | 保留 | 执行方式 | 出处 |
|---|---|---|---|
| 生产数据库数据 | 长期保留直到人工删除 | 命名卷 `cairn_prod_pgdata`；删除卷为破坏性操作，无自动 reset | [environment.md](environment.md) §4、[development.md](development.md) §3 |
| 本地开发数据库数据 | 长期保留直到人工删除 | 命名卷 `cairn_pgdata`；无自动 reset/清理目标 | [development.md](development.md) §3 |
| 生产容器日志 | 每个服务单文件 `10m`、最多 `3` 个 | Docker `json-file` 自动轮转（`compose.prod.yaml`） | [operations.md](operations.md) §四 |
| 逻辑备份 | **未定义** | 当前手工 `pg_dump`；保留/轮转/异地待办 | [production.md](production.md) §四 |
| 审计事件/业务消息 | 尚未定义保留期与清理任务 | 待办（随数据治理/后续阶段补齐） | [database.md](database.md) §7.1、[observability.md](observability.md) |
| 测试报告/证据 | 随仓库长期保留 | 归档后不覆盖修改，更正追加勘误 | [testing-standards.md](standards/testing-standards.md) §8.1 |
| 演练/事故记录 | 随仓库长期保留 | 人工写入 `docs/drills/YYYY-MM-DD-主题.md` | [drills/README.md](drills/README.md) |

## 四、文档保鲜

- 每轮迭代结束：更新 [current-task.md](current-task.md)、根 `README.md` 当前状态与 [changes/README.md](changes/README.md)，新文档登记到文档门户 [README.md](README.md)。
- 每次发布：涉及命令、配置、接口、保留期或演练日期的改动同步对应文档；演练日期索引在文档门户 [README.md](README.md)。
- 链接与契约基线检查：`make docs-check`、`make validate-spec`；历史演练与报告不改旧结论。
