# 开发指南

> 状态：初版（2026-12-21）——IM 首版（`im` profile）本地开发与启动入口。环境变量、端口与密钥规则见 [environment.md](environment.md)；测试规范见 [testing-standards.md](standards/testing-standards.md)；接口与错误体契约见 [contracts.md](contracts.md)。

## 1. Prerequisites

- Go 1.27（仓库只使用 Go 标准库与 `go/go.mod` 锁定的依赖）。
- Docker Engine 与 Docker Compose v2（本地 PostgreSQL 17 与容器化 gateway）。
- `make`、`curl`。
- 本机端口：gateway `8080`；PostgreSQL 默认映射 `5432`，可覆盖。若本机已有服务占用 `5432`，在本地 `.env` 中同时修改 `POSTGRES_HOST_PORT`、`GATEWAY_DATABASE_URL`、`GATEWAY_MIGRATION_DATABASE_URL` 与 `TEST_DATABASE_URL` 的端口，保持四处一致。

## 2. 本地配置

```bash
cp .env.example .env
```

- `.env` 已被 `.gitignore` 忽略，禁止提交；`.env.example` 只保留合成开发值。
- 本地 `.env` 可按需复用本机已有开发凭据，但不得打印、提交或写入文档；生产密钥只从环境或受控注入读取。
- 配置优先级与完整变量表以 [environment.md](environment.md) 为准。`make migrate-local` 与 `make serve-gateway` 会自动 source `.env`；compose 目标在 `.env` 存在时自动传入 `--env-file .env`。
- `APP_ENV=prod` 会拒绝 debug 日志、弱口令与已知默认值；本地默认 `APP_ENV=dev`。

## 3. 容器化启动（推荐）

```bash
make up-db          # 启动 PostgreSQL 17 并等待 healthy，数据保存在 cairn_pgdata 卷
make migrate        # 一次性迁移容器，使用迁移角色执行 go/migrations/gateway/
make up-gateway     # 构建镜像，等待 migrate 成功后启动 gateway 并等待 healthcheck

curl -s http://127.0.0.1:8080/health
curl -s http://127.0.0.1:8080/ready
```

预期 `/health` 返回 `{"service":"gateway","status":"ok","version":"0.1.0"}`；`/ready` 在数据库可用且 schema 版本匹配、非 dirty 时返回 `{"service":"gateway","status":"ready","version":"0.1.0"}`。

- 运行时角色：`cairn_runtime` 仅拥有 DML/序列权限，无 DDL；迁移使用 `cairn_migrator`。gateway 启动进程不读取 `GATEWAY_MIGRATION_DATABASE_URL`，也不执行隐式迁移。
- 数据库异常、迁移未执行、版本不匹配或 dirty 时 `/ready` 返回 503 统一错误体，业务请求由就绪闸门拒绝且无副作用；`/health` 仍返回 200。
- 停止服务（保留数据卷）：

```bash
make stop-gateway
make stop-db
```

- 不提供自动化的数据卷删除/reset；如需清空本地库，先确认数据可丢弃，再手动移除对应的 Docker 卷，属于破坏性操作。

## 4. 本地 Go 进程开发

只启动 PostgreSQL，gateway 使用本机 Go 工具链运行：

```bash
make up-db
make migrate-local
make serve-gateway
```

- `make migrate-local`：source `.env` 后执行 `go run ./cmd/migrate`，可重复执行（无变更时成功退出）。
- `make serve-gateway`：source `.env` 后执行 `go run ./cmd/gateway`，监听 `GATEWAY_HTTP_ADDR`（默认 `:8080`）。
- 修改 Go 代码后重新运行目标即可；本地进程通过 `SIGINT`/`SIGTERM` 触发优雅退出。

## 5. 测试

```bash
make test-go             # 全部 Go 测试；缺少 TEST_DATABASE_URL 时集成用例显式跳过
make test-integration    # 仅 PostgreSQL 集成测试；要求 TEST_DATABASE_URL，缺失直接失败
TEST_DATABASE_URL='postgres://cairn_migrator:...@127.0.0.1:55432/cairn_gateway?sslmode=disable' make test
```

- 集成测试在 `TEST_DATABASE_URL` 指向的 PostgreSQL 17 实例上为每个用例创建并清理临时数据库，执行正式迁移并验证 schema 版本/dirty、连接池会话参数、down/up 与失败注入；不连接开发库的数据表。
- `make test-go` 不把缺失外部数据库当通过：缺少环境时集成包显式 skip；门禁请用 `make test` 或 `make test-integration`（缺少 `TEST_DATABASE_URL` 必须失败）。
- 类型检查与静态检查：

```bash
cd go && go vet ./... && go test -race -count=1 ./...
```

- 文档与规格检查：

```bash
make docs-check
make validate-spec
```

## 6. 常见问题

| 现象 | 处理 |
|---|---|
| `up-db` 报端口已分配 | 本机已有 PostgreSQL 占用映射端口；在本地 `.env` 修改 `POSTGRES_HOST_PORT` 并同步数据库 URL 端口 |
| `/ready` 返回 503 | 查看 gateway 日志中的脱敏失败原因；确认 `make up-db` healthy 且已执行 `make migrate`，并核对迁移版本与 dirty 状态 |
| `make test-integration` / `make test` 报缺少 `TEST_DATABASE_URL` | 这是预期门禁行为；先启动本地数据库，在 `.env` 或命令环境中设置 `TEST_DATABASE_URL` |
| 容器日志出现 `migrations_applied schema_version=1` | 迁移已成功执行；重复执行不产生新版本 |
| 需要清理本地数据 | 没有自动 reset 目标；确认可丢弃后手动移除 `cairn` compose 项目的数据卷，或使用独立测试库 |
