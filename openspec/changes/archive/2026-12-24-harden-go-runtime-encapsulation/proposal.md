# Proposal: harden-go-runtime-encapsulation

## Why

GORM 对齐后业务 SQL 已统一，但对照参考实现 homework4，Cairn 的运行时横切封装仍不完整：

- GORM logger 固定为 `Discard`，请求上下文里的 `req_id` 无法进入数据库层日志。
- `go-engineering.md` 已规定固定中间件顺序与 Timeout/RateLimit/BodyLimit/CORS 职责，但当前只实现 Recovery/RequestID/AccessLog/ReadinessGate；请求体上限只藏在 `BindJSON` 中。
- 成功/错误响应写入分散在 `c.JSON`、`transport.WriteError`、`apperror.WriteHTTP`，缺重复写保护，5xx 未带请求上下文写内部日志。
- 仓储方法重复句柄解析、nil 检查与 `ErrRecordNotFound` 判断。
- `cmd/gateway`、`cmd/identityctl`、`cmd/migrate` 仍包含装配与生命周期，偏离 `cmd` 只留 flags/信号/退出码的约定。

## What Changes

- `internal/platform/database` 的 `Open` 增加 options，接入请求感知、参数化且脱敏的 GORM logger；默认 info 只记慢查询与错误，debug 才输出脱敏 SQL，任何级别不记参数。
- 在 `internal/platform/middleware` 补齐并适配 RateLimit、Timeout、BodyLimit、CORS；Recovery 保持只记录 panic 类型与统一 500。新增配置项、校验、文档与 `.env.example`。
- 新增 `platform/requestid` 与 `platform/response`；错误封套仍由 `apperror.WriteHTTP` 唯一写出并加重复写保护；错误边界记录 5xx 内部日志。
- `platform/database` 增加句柄解析/未找到判断 helper，各仓储模块用私有 `base` 收敛重复样板；修复 UUID 大小写去重与事务失败测试缺口。
- 新增 `internal/apps/{gateway,identityctl,migrate}` 进程壳，把装配与生命周期从 `cmd/*/main.go` 移入 composition root；gateway router 只管中间件顺序与路由装配。

## Capabilities

### New Capabilities

（无。本 change 不改变对外 HTTP/领域行为与错误契约，`skip_specs: true`。）

### Modified Capabilities

（无。）

## Non-Goals

- 不改数据库表结构、迁移、领域状态机、B2 `[人写]` 4.1/4.3/5.1/5.3。
- 不搬迁 `internal/gateway` 遗留模块目录，不拆 `platform/config`。
- 不实现 Metrics/`/metrics`、异步 logqueue、分布式限流、Tracing。
- 不改变 404/405、限流、超时、BodyLimit、CORS 之外的对外接口语义。

## Impact

- `docs/environment.md`、`.env.example`、`docs/current-task.md`、`docs/changes/README.md`、`openspec/changes/{align-go-data-access-gorm,add-im-messaging}/tasks.md`。
- `go/internal/platform/{database,requestid,response,middleware,httpx,apperror,config}`、`go/internal/gateway/{transport,handler,middleware,repository}`。
- `go/internal/apps/{gateway,identityctl,migrate}`、`go/cmd/{gateway,identityctl,migrate}/main.go`、`go/go.mod`、`go/test/architecture`。
