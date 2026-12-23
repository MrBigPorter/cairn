# 新人上手与交接

> 阶段：开发 | 最后更新：2026-12-24 | 关联：[README.md](../README.md)、[docs/README.md](README.md)、[development.md](development.md)、[environment.md](environment.md)

## 一、30 分钟跑通（IM profile）

1. **装环境**：Go 1.27、Python 3.12 + `uv`（Python 能力后续迭代用）、Docker Engine + Compose v2、`make`、`curl`；详见 [development.md](development.md) §1 与 [environment.md](environment.md)。
2. **准备本地配置**：
   ```bash
   cp .env.example .env
   ```
   `.env` 已被 gitignore；禁止提交或打印其中的真实开发凭据。
3. **起依赖并迁移**：
   ```bash
   make up-db
   make migrate
   ```
4. **启动 gateway 并验证**：
   ```bash
   make up-gateway
   curl -s http://127.0.0.1:8080/health
   curl -s http://127.0.0.1:8080/ready
   ```
   预期 `/health` 200；`/ready` 在数据库可用、schema 版本匹配且非 dirty 时 200。随后可按 [development.md](development.md) §4 用 `identityctl` 与换票示例做受保护调用。
5. **跑测试**：
   ```bash
   make test-go   # 快速测试；缺 TEST_DATABASE_URL 时集成用例 skip，不算门禁
   ```
   完整门禁需设置 `TEST_DATABASE_URL` 后运行 `make test`（缺少必须失败）。测试纪律见 [testing.md](testing.md) 与 [testing-standards.md](standards/testing-standards.md)。
6. **检查文档与规格**：
   ```bash
   make docs-check
   make validate-spec
   make arch-check
   ```

## 二、必读顺序

1. [README.md](../README.md) → [docs/README.md](README.md)（文档门户与权威来源表）
2. [architecture.md](architecture.md)、[database.md](database.md)
3. [environment.md](environment.md)、[development.md](development.md)、[testing.md](testing.md)
4. [contracts.md](contracts.md)（权威契约）、[api.md](api.md)（调用说明）
5. 当前任务与变更：[current-task.md](current-task.md)、[changes/README.md](changes/README.md)、对应 OpenSpec change 的 `design.md`/`tasks.md`
6. 运维与发布（需要时）：[deploy/README.md](../deploy/README.md)、[production.md](production.md)、[release.md](release.md)、[runbooks/README.md](runbooks/README.md)、[incident-response.md](incident-response.md)
7. 历史记录：[bugs.md](bugs.md)、[test-reports/README.md](test-reports/README.md)、[drills/README.md](drills/README.md)

| 你要做什么 | 先看 |
|---|---|
| 改代码/加功能 | [architecture.md](architecture.md) §7、[development.md](development.md)、对应 change 的 `design.md`/`tasks.md`、[CLAUDE.md](../CLAUDE.md) |
| 写/跑测试与报告 | [testing.md](testing.md)、[testing-standards.md](standards/testing-standards.md)、[templates/test-report.md](templates/test-report.md) |
| 部署/发布 | [deploy/README.md](../deploy/README.md)、[release.md](release.md)、[production.md](production.md) |
| 排障/处理事故 | [runbooks/README.md](runbooks/README.md)、[ops-cheatsheet.md](ops-cheatsheet.md)、[incident-response.md](incident-response.md) |
| 日常运维 | [maintenance.md](maintenance.md)、[observability.md](observability.md) |

## 三、交接清单

- [ ] 仓库权限与 GitHub `production` environment 访问/审批权限
- [ ] CI Secrets 名称与托管位置（值不在仓库）：SSH、数据库口令、签名密钥、可选 `VPS_GHCR_PAT`（清单见 [environment.md](environment.md) §4.2）
- [ ] 生产主机 `/opt/cairn` 访问方式、Docker socket 权限、前置反向代理/TLS 配置（在仓库外）
- [ ] `.env.prod` 所在位置与权限（600/700），不在文档/聊天中传递值
- [ ] 外部依赖：GHCR 镜像、域名/证书、后续 AI 服务凭据（尚未接入）
- [ ] 已知边界与已接受风险：单主机无高可用、无自动备份/异地/PITR、无监控告警、无 `_FILE` secrets、内部 DB 连接 `sslmode=disable`
- [ ] 已知待办：见 [production.md](production.md)、[operations.md](operations.md)、[observability.md](observability.md)、[drills/README.md](drills/README.md) 与 [current-task.md](current-task.md)
