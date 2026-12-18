# Proposal

## Why

I4 的契约已冻结（`POST /v1/chat`、SSE `delta/tool_call/done/error`、`X-Request-Id`），但旧 I1–I4 实现与历史文档已删除（仅保存在 git tag `i4-gateway`）。当前仓库只有文档、契约 fixture、OpenSpec 规格与脚手架。需要在不裁剪核心链路的前提下，按企业级分层从零手写工具系统与运行时基线，把“工具系统”做成可讲、可测、可运维的核心最小版，并为 I6–I8 打底。

关联全局文档：[docs/architecture.md](../../../docs/architecture.md)、[docs/contracts.md](../../../docs/contracts.md)。

## What Changes

- **工具并发与循环保护（Python）**：`ToolExecutor`/`ToolClient` 端口；`asyncio.gather` + 并发上限 + 每工具超时/剩余 deadline；部分失败结构化回填；仅瞬时错误有限重试且复用 `X-Idempotency-Key`；每轮工具数/总调用数上限、重复调用检测、结果截断、工具结果不可信标记；取消传播 `CancelledError`。
- **Go toolservice 最小执行服务**：`POST /v1/tools/{name}`；白名单与参数 schema 校验；`calculator`、受限 `read_file`、受限 `http_get`（SSRF 防护）、`search_docs`（SQLite 索引）；SQLite migration/事务/参数化 SQL；幂等键、并发/限流、审计、统一错误与日志、`/health`+`/ready`、优雅退出。
- **企业级分层从零落地**：Go 在 `cmd/` + `internal/platform|gateway|toolservice` 实现；Python 在 `api/services/domain/infrastructure` 实现；`internal/platform/apperror` 与 `domain/errors.py` 统一错误；architecture/import 检查接入 `make check`；保持 I4 接口、SSE 事件与回归测试兼容。
- **运行时基础**：`APP_ENV` 分层与 fail-fast 配置校验、`.env.example`、统一错误码 fixture、结构化日志与 `req_id` 透传、请求体/超时/取消边界、SIGTERM 优雅退出、非 root 多阶段 Dockerfile + 最小 compose + healthcheck、`make dev/up/down/check/e2e/docs-check`。
- **文档体系 I5 落点**：建立文档门户、architecture/development/environment/database/operations/security/testing、ADR 0001/0003、4 份基础 runbook、测试报告模板/索引与首份 I5 测试报告；更新 [contracts.md](../../../docs/contracts.md)、[roadmap.md](../../../docs/roadmap.md)、[README.md](../../../README.md)。
- **仓库基线归一化（task 1.0）**：合并测试标准为单一权威 `docs/standards/testing-standards.md`、收敛文档权威关系、`go.mod` 迁至 `go/`（module `github.com/MrBigPorter/cairn/go`）、补齐 `.editorconfig`/`.gitattributes`/`.gitignore`/`Makefile` 与 `scripts/docs/check-docs.sh`。
- **兼容性注意**：`POST /v1/chat` 与 SSE 事件名保持兼容；非流式错误体允许增量字段并保留 `error` 别名，SSE `error` 保留 `message` 并增量增加 `code/request_id/retryable`；旧客户端不受破坏。

## Capabilities

### New Capabilities

- `tool-execution`: Python 侧 Agent 工具调用编排——并发、每轮/总上限、超时、部分失败、有限重试、循环保护、结果截断、不可信结果标记、取消与工具日志。
- `tool-service`: Go 工具执行服务——工具契约与白名单校验、SQLite 数据/文件索引、幂等/并发/限流、工具级权限与安全边界、审计、错误翻译。
- `runtime-foundations`: 跨服务运行时基线——环境感知配置、健康/就绪、统一错误模型与日志、请求边界/取消/优雅退出、分层可测试与容器化检查。

### Modified Capabilities

（无。I1–I4 未建立 OpenSpec 能力规格；其旧实现与历史文档已删除，仅保存在 git tag `i4-gateway`。）

## Impact

- 影响代码：从零实现 `python/src/cairn/**`、`python/tests/**`、`go/go.mod`、`go/cmd/{gateway,toolservice}/**`、`go/internal/{platform,gateway,toolservice}/**`、`go/migrations/toolservice/**`、`deploy/docker/**`、`mock/**`、`Makefile`、`scripts/docs/**`。
- 影响契约与文档：`docs/contracts.md`、`contracts/error-codes.json`、`contracts/sse-events.json`、`docs/**`、`README.md`。
- 新依赖：Go SQLite 驱动（I5 design 确认选型）；Python 不新增重型框架；Docker 用于本地 compose。
- 非目标（后置扩展，不在本 change 实现）：工具熔断、动态插件、MCP、分布式限流/幂等存储、多租户平台、K8s、OTel/Prometheus/Loki；LLM 的真实生产 fallback。
- 破坏性变更：无对外破坏性变更；从零实现必须保持 I4 契约与回归测试通过。
