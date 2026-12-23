# prod-safety-gate：生产安全闸门拒绝启动

> 阶段：运营 | 最后更新：2026-12-24 | 关联：[runbooks/README.md](README.md)、[environment.md](../environment.md)、[security.md](../security.md)

## 一、症状

- `gateway` 或 `migrate` 容器启动即退出；日志为配置校验/环境校验错误。
- 自动部署在 `Validate deployment secrets` 或 `compose config`/启动阶段失败。
- `/ready` 不返回 200，或容器因 `APP_ENV=prod` 闸门拒绝弱配置。

## 二、确认（不打印密钥值）

```bash
cd /opt/cairn
compose() { docker compose --env-file .env.prod -f deploy/docker/compose.prod.yaml "$@"; }

stat -c '%a %n' /opt/cairn/.env.prod /opt/cairn
compose config --quiet
compose ps -a
compose logs --tail=200 gateway
```

- `migrate` 是一次性容器（`compose run --rm`），其失败输出在部署终端或 GitHub Actions 日志中；若容器仍在，可用 `compose logs --tail=200 migrate` 查看。

- 不要 `cat`/`env`/`docker inspect` 输出环境文件或容器环境；排错只检查**键名是否存在**、格式与权限，不记录值。
- 核对 GitHub `production` environment 的 secret/variable 名称与 [environment.md](../environment.md) §4.2 一致；空的可选键应从来源删除以清理旧值。

## 三、常见失败与处置

| 现象 | 原因 | 处置 |
|---|---|---|
| `config` 报缺失变量 | `.env.prod` 缺必填键（Compose `${VAR:?}` fail-closed） | 按 [environment.md](../environment.md) §4.1 补 `POSTGRES_PASSWORD`、`POSTGRES_RUNTIME_PASSWORD`、`AUTH_TOKEN_SIGNING_KEY`、`AUTH_TOKEN_SIGNING_KEY_ID` |
| 启动拒绝签名密钥 | 弱密钥、高熵不足（`>=32` 字节）、占位符或模板值 | 生成新的高熵密钥，设置对应 `AUTH_TOKEN_SIGNING_KEY_ID`；轮换按 environment 文档执行 |
| 启动拒绝数据库口令 | 默认/示例口令、值不 URL-safe、权限/格式问题 | 使用强随机 URL-safe 口令；已有数据卷改密先按 [environment.md](../environment.md) §4.2 处理角色，再更新 `.env.prod` |
| 工作流拒绝写入 `.env.prod` | 值含换行或 `$` | 重新生成不含换行与 `$` 的值（数据库口令需 URL-safe）；不要绕过校验 |
| 启动拒绝 `LOG_LEVEL`/mock 相关配置 | prod 禁止 `debug` 与 mock 身份 | 将 `LOG_LEVEL` 设为 `info` 等非 debug；保持 `AUTH_MOCK_IDENTITY_ENABLED=false`，不要绕过闸门 |
| 容器安全加固失败（只读文件系统/权限） | 宿主机挂载或文件权限异常 | 确认 `gateway.yaml` 只读挂载存在、`.env.prod` 与目录权限符合要求；不要放宽 `read_only`/`cap_drop`/`no-new-privileges` |
| 数据库认证失败 | 角色密码与数据卷实际值不一致 | 按 [deploy/README.md](../../deploy/README.md) §6 与 [environment.md](../environment.md) §4.2 更新角色密码或恢复数据卷 |

## 四、恢复与验收

```bash
compose config --quiet
compose up -d --wait postgres
compose run --rm migrate
compose up -d --no-build --no-deps --wait gateway
curl -sS -i http://127.0.0.1:8080/ready
compose logs --tail=100 gateway migrate
```

- [ ] `APP_ENV=prod`、`AUTH_MOCK_IDENTITY_ENABLED=false` 未被修改
- [ ] 无 debug、默认/占位口令；`.env.prod` 权限 600、目录 700
- [ ] `/ready` 200；日志中无密钥、DSN、token 或堆栈
- [ ] 若曾怀疑密钥泄露，立即轮换并记录（见 [incident-response.md](../incident-response.md)）

## 五、未覆盖 / 待办

- 未接入自动密钥扫描/镜像漏洞扫描；上线前以人工检查与 CI 结果为准。
- 当前仅支持环境变量注入，尚不支持 `_FILE` secrets 文件（待办）。
