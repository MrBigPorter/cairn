# Proposal: add-gateway-smoke

## Why

仓库缺少“独立构建的 gateway 二进制 + 真实端口 + 真实 OS 信号”的可重复冒烟：B1 只有一次性手工记录，B3 只有进程内 HTTP 全栈集成测试；两者都不能在每次改动或后续 CI 中一条命令复跑，也没有覆盖真实进程的退出码与端口释放。

冒烟基线不是 B3 专属：当前已落地的 B1 身份换票、B2 会话/消息/幂等/历史、B3 能力策略读写与允许→拒绝都应一次跑通；后续 B4 实时事件、B5 群组与成员、B6 消息动作/已读、B7 附件与语音信令以及任何改变网关对外行为的 change，都需要在**同一个**冒烟脚本中追加场景并回归。

## What Changes

- 新增可执行脚本 `scripts/smoke/run-gateway-smoke.sh` 与 `make smoke` 入口：创建独立临时 PostgreSQL 17 库、执行正式迁移、用 `cmd/identityctl` 发放合成身份、独立构建并启动 `cmd/gateway`、用 curl 跑 B1/B2/B3 全链路断言、扫描日志与错误体脱敏、向自己启动的进程发送真实 `SIGTERM` 校验退出码与端口释放、清理临时库与临时目录。
- 脚本只读环境变量（`TEST_DATABASE_URL`、`GATEWAY_DATABASE_URL`），不依赖 `.env`、Docker 或固定端口；输出稳定 `PASS`/`FAIL` 行与退出码，兼容后续 CI；`SMOKE_KEEP_TMP=1` 可保留脱敏临时调试文件。
- 固化后续扩展义务：任何新增或改变网关对外行为的 change 都 SHALL 在同一脚本追加带稳定 ID 的检查，并在该 change 的 tasks/测试矩阵/报告留证；禁止另起互不回归的冒烟脚本。
- 全局说明落 `docs/testing.md`（冒烟基线、运行方式、CI 契约、扩展流程、证据入口），规范落 `docs/standards/testing-standards.md`；本 change 的细节规格/设计/任务按 OpenSpec 管理，归档后合并为 `openspec/specs/gateway-smoke/spec.md`。

## Capabilities

### New Capabilities

- `gateway-smoke`：网关真实进程冒烟基线的环境契约、全链路检查、隔离清理、脱敏与扩展义务。

### Modified Capabilities

（无。不改变任何产品 API、数据库迁移或既有能力规格。）

## Non-Goals

- 不新增 GitHub Actions workflow；本次只保证脚本 CI-ready 并写清 CI 接入契约。
- 不修改 Go 产品代码或 Go 测试，不实现尚未落地的 B4–B7 功能。
- 不补齐 `make check`/`make verify` 等 I5 6.3 规划门禁，不接入尚不存在的 `make verify`。
- 不在冒烟中重复并发、10 万数据量、故障注入等 Go 集成测试已覆盖的维度。
- 不触碰开发库业务表，不保留临时库，不停止非本脚本启动的进程。

## Impact

- `scripts/smoke/run-gateway-smoke.sh`、`Makefile`。
- `docs/testing.md`、`docs/development.md`、`docs/architecture.md`、`docs/README.md`、`docs/standards/testing-standards.md`、`docs/changes/README.md`、`docs/test-reports/`。
- 测试留档：`docs/test-reports/2026-12-26-add-gateway-smoke.md`、`docs/test-reports/evidence/2026-12-26-gateway-smoke.txt`；B3 报告引用同一次共享冒烟运行。
- 遵循 [architecture.md](../../../../docs/architecture.md)、[contracts.md](../../../../docs/contracts.md)、[testing-standards.md](../../../../docs/standards/testing-standards.md)。

## References

- B1 身份与鉴权冒烟记录：[docs/development.md](../../../../docs/development.md) §4
- B3 测试报告：[docs/test-reports/2026-12-26-add-im-capability-policy.md](../../../../docs/test-reports/2026-12-26-add-im-capability-policy.md)
- B1/B2/B3 规格：[openspec/specs/im-foundation/spec.md](../../../../openspec/specs/im-foundation/spec.md)、[openspec/specs/im-messaging/spec.md](../../../../openspec/specs/im-messaging/spec.md)、[add-im-capability-policy spec](../../add-im-capability-policy/specs/im-capability-policy/spec.md)
