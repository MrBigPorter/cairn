# 生产环境基线

> 阶段：生产 | 最后更新：2026-12-24 | 关联：[deploy/README.md](../deploy/README.md)、[release.md](release.md)、[environment.md](environment.md)、[database.md](database.md)

本文定义「生产应该长什么样」和上线验收项；具体命令见部署文档与 [runbooks/](runbooks/README.md)。

## 一、拓扑与边界

- 部署形态：单台 Linux 主机 + Docker Engine / Compose v2，目录 `/opt/cairn`，镜像来自 GHCR（`linux/amd64`）。
- 服务组成（当前 IM profile）：`postgres`（PostgreSQL 17.7，固定镜像 digest）、一次性 `migrate`、`gateway`；`gateway` / `postgres` 带 `restart: unless-stopped`。
- 是否高可用：**否**。主机、PostgreSQL 单实例、GHCR 与部署链路均为单点；维护窗口、重装或磁盘故障会造成停机。多实例/自动故障转移不在当前范围。
- 端口：`gateway` 仅绑定 `127.0.0.1:8080`；PostgreSQL 不发布宿主端口。公网入口与 TLS 终止由宿主机前置反向代理提供，仓库内不含该配置（待办）。
- 数据目录：命名卷 `cairn_prod_pgdata`（PostgreSQL 数据）；配置目录 `/opt/cairn`；镜像 `.env.prod` 位于 `/opt/cairn/.env.prod`。

## 二、主机与资源基线

| 项 | 基线 | 出处/状态 |
|---|---|---|
| 系统 | Linux amd64，Docker Engine + Compose v2，SSH 可达，`curl`/`wget` 可用 | workflow 构建 `linux/amd64`；其余为部署前提 |
| CPU / 内存 | 未压测 | 待办：按 IM 限流（10 RPS、burst 20）与连接池上限做容量测试后确定 |
| 磁盘 | 需容纳 PostgreSQL 数据卷、Docker 日志与备份 | 备份保留策略未定，待办（见 §四） |
| 域名 / TLS | 由前置反向代理提供 | 仓库外，待部署确认 |
| 代理 / 网关 | 反代到 `127.0.0.1:8080`；未来 SSE 需关闭代理缓冲 | 仓库外，待办 |

## 三、配置与密钥

- 权威变量表、格式约束与注入方式见 [environment.md](environment.md) §4.1/§4.2；非密钥运行参数来自只读挂载的 `deploy/docker/gateway.yaml`。
- `.env.prod` 只放密钥与部署差异：权限 `600`（目录 `700`），不提交、不进镜像、不作为 build arg/artifact；生产值由 GitHub `production` environment secrets 或受控密钥管理器提供。
- 禁止：默认/示例数据库口令、弱或占位签名密钥、`debug` 日志、mock 身份、数据库公网暴露、把 `.env.prod` 内容打印到日志或终端。
- 强制闸门：`APP_ENV=prod` 拒绝 debug、mock 身份与占位符密钥；`compose.prod.yaml` 固定 `AUTH_MOCK_IDENTITY_ENABLED=false`；`gateway` / `migrate` 只读根文件系统、`cap_drop: ALL`、`no-new-privileges`、非 root（UID 10001）。
- 轮换与既有数据卷改密：按 [environment.md](environment.md) §4.1/§4.2 更新 secrets 并重新部署；初始化脚本不会在已有数据卷上自动改数据库角色密码，需先用迁移角色 `ALTER ROLE` 或按备份恢复流程重建。

## 四、备份与恢复

| 项 | 要求 | 出处/状态 |
|---|---|---|
| 备份方式 | 手工 `pg_dump -Fc`（PostgreSQL 17.7，与服务器主版本匹配），恢复前用 `pg_restore --list` 校验可读 | [postgres-backup-restore.md](runbooks/postgres-backup-restore.md)；自动备份待办 |
| 时机 | 每次生产迁移/发布前必须备份；每日定时备份未实现 | [release.md](release.md) §二；自动定时任务待办 |
| 位置 | 至少一份复制到主机之外；异地/对象存储未实现 | 待办 |
| 保留 / 轮转 | 未定义 | 待办；在自动备份落地时一并确定 |
| 恢复验证 | 恢复到独立临时数据库并核对数据，禁止直接覆盖生产验证 | [postgres-backup-restore.md](runbooks/postgres-backup-restore.md) |
| 演练记录 | 尚无已执行演练记录 | [drills/README.md](drills/README.md)（待办） |

数据回滚原则：优先用已验证备份恢复，不用破坏性 down 迁移代替；生产覆盖式恢复的切换步骤尚未演练，首次操作前必须在隔离环境演练并留记录。

## 五、目标与口径（项目自定，非 SLA）

| 指标 | 目标 | 依据 / 限制 |
|---|---|---|
| RPO | 未定义 | 无自动备份；当前只能保证「发布前手工备份」所覆盖的时间点 |
| RTO | 未定义 | 依赖手工恢复与主机重建，尚未演练 |
| 可用性 | 未承诺 | 单主机单实例，发布与重启会造成停机 |
| 数据丢失容忍 | 未定义 | 无 PITR/WAL 归档；数据库损坏时只能恢复到最近手工备份 |
| 容量 | 未承诺 | 未做压测；限流与连接池上限见 `deploy/docker/gateway.yaml` |

## 六、上线前检查

- [ ] 密钥为随机强值，与开发值不同；`.env.prod` 权限 600、目录 700
- [ ] `APP_ENV=prod` 闸门通过：无 debug、无 mock 身份、无默认/占位口令
- [ ] 数据库连接与角色隔离符合 `environment.md` §4.1（runtime 无 DDL）
- [ ] 内部端口未对公网暴露：gateway 仅 `127.0.0.1:8080`，PostgreSQL 无宿主端口
- [ ] 前置反向代理终止 TLS 并转发到 gateway（仓库外，需部署确认）
- [ ] 日志入口可用且无敏感信息；结构化 JSON 与脱敏规则见 `environment.md` §5、[observability.md](observability.md)
- [ ] 监控/告警入口可用（当前未接入，列入待办并在发布记录中注明）
- [ ] 已在迁移前完成备份并校验可读；已复制到主机之外（未实现，待办）
- [ ] 已演练恢复（或明确标待办）
- [ ] 从零部署验收：在目标主机照 [deploy/README.md](../deploy/README.md) 走一遍并留记录
- [ ] 已确认回滚镜像 `<git-sha>` 可拉取，并按 [release.md](release.md) 填写发布记录
