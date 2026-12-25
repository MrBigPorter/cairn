# 测试报告索引

| 日期 | 变更 | 阶段 | 报告 |
|---|---|---|---|
| 2026-12-21 | `add-im-foundation` | IM B1 平台地基与身份 | [2026-12-21-add-im-foundation.md](2026-12-21-add-im-foundation.md) |
| 2026-12-23 | `add-im-messaging` | IM B2 会话与消息主链 | [2026-12-23-add-im-messaging.md](2026-12-23-add-im-messaging.md) |
| 2026-12-26 | `add-im-capability-policy` | IM B3 能力策略与配置 | [2026-12-26-add-im-capability-policy.md](2026-12-26-add-im-capability-policy.md) |
| 2026-12-26 | `add-gateway-smoke` | 网关真实进程冒烟基线与 CI 契约（B1/B2/B3 覆盖） | [2026-12-26-add-gateway-smoke.md](2026-12-26-add-gateway-smoke.md) |

报告模板见 [docs/templates/test-report.md](../templates/test-report.md)；报告正文、stats 块、用例表与未验证/评审/失败分栏规则见 [testing-standards.md](../standards/testing-standards.md) §8.1。

说明：当前报告统计来自真实测试日志人工核对；`scripts/test-report-stats.sh`、`make check-report` 与 `make check-matrix` 等自动门禁随 I5 `add-tool-core` task 6.3 落地，落地前不声称这些脚本已运行。证据日志位于 [evidence/](evidence/)。
