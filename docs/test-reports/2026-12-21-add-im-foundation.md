# 测试报告：add-im-foundation（IM B1 平台地基与身份）

## 1. 基本信息

| 项目 | 内容 |
|---|---|
| 变更 | `add-im-foundation`（capability `im-foundation`） |
| 阶段 | IM B1：平台地基、身份模型、鉴权、环境/运行时与迁移基线 |
| 仓库/分支 | `cairn` / `docs/im-identity-normalization` |
| 实现提交 | `ffdba94`（`feat(im): implement platform identity and token auth foundation`）；评审修复提交 `25ab152`（`fix(im): address B1 review findings and record verification`）；归档 `2026-12-21-add-im-foundation` |
| 测试日期 | 2026-12-21 |
| 执行人 | AI（Claude Code） |
| 独立评审 | fresh reviewer（AI），审查 `b02acbe..ffdba94`，0 阻塞 / 12 建议 |
| 依据 | [proposal](../../openspec/changes/archive/2026-12-21-add-im-foundation/proposal.md)、[spec](../../openspec/changes/archive/2026-12-21-add-im-foundation/specs/im-foundation/spec.md)、[design](../../openspec/changes/archive/2026-12-21-add-im-foundation/design.md)、[tasks](../../openspec/changes/archive/2026-12-21-add-im-foundation/tasks.md) |

## 2. 测试范围与依据

- **测试范围**：B1 的环境/运行时基线（config、日志脱敏、统一错误体、Gin HTTP 层、`/health`/`/ready`、迁移与就绪闸门、优雅退出）以及平台身份/鉴权（七表迁移、API Key 哈希与受控发放、`IdentityAssertionVerifier`、`POST /v1/auth/token`、HS256 平台访问令牌与 `kid` 轮换、鉴权中间件与内部传播头、错误映射、脱敏审计、生产安全闸门）。
- **不在范围**：Cairn 登录/OTP/OAuth/password、refresh token、平台 RBAC 管理 API、B2–B7 业务路由与业务表、真实模型/外部 AI 依赖（B1 不读取未启用的 AI 变量，不启动 Python 服务）、生产部署与容量压测。
- **依据文档**：[testing-standards.md](../standards/testing-standards.md)、[development-loop.md](../standards/development-loop.md)、[architecture.md](../architecture.md) §8.1、[contracts.md](../contracts.md)、[environment.md](../environment.md)、[database.md](../database.md)。
- **脱敏声明**：本报告与附件不包含真实 API Key、平台访问令牌、签名密钥、数据库密码、外部 subject、展示资料或请求体原文；测试使用合成标记值与固定 `Req`/`Type` 测试数据，不写入生产或开发库数据。

## 3. 测试计划摘要

按 [design.md](../../openspec/changes/archive/2026-12-21-add-im-foundation/design.md) D5 与 [tasks.md](../../openspec/changes/archive/2026-12-21-add-im-foundation/tasks.md) 第 4 节执行：

1. **正例**：换票成功/幂等、同 app 多命名 Key 共享、跨 app 隔离、合法令牌访问与伪造头覆盖、替代 verifier 与受控扩展 scope、无 `im` 不投影 participant、受控发放/轮换/撤销、生产强配置启动。
2. **反例**：非法/撤销/缺失 API Key、非法字段与未知 scope、越权 scope、未登记来源、非子集 scope、畸形/缺失/过期/禁用身份令牌、缺 scope/跨 app/冒用、凭据混用与 query 凭据、超大请求体 413、非法迁移角色/权限。
3. **对抗**：伪造内部头与请求体身份字段、算法混淆/篡改/伪造密钥/未知 `kid`、低熵/默认/示例签名密钥、`APP_ENV` 空白绕过、query 点号值误报与凭据探测、marker 脱敏扫描、runtime 过度 DELETE 权限、迁移静默跳过授权、死断言清理。
4. **补充**：真实 PostgreSQL 17 并发换票、并发撤销、事务中途失败回滚、数据库断连 503、迁移 up/down/再 up 与失败无半套 schema、就绪闸门先于鉴权、令牌过期边界与多实例 `kid` 轮换、本地真实 PG17 进程冒烟。

核心验收命令：`cd go && gofmt -l .`、`go vet ./...`、`set -a; . ../.env; set +a; go test -race -count=1 ./...`、`make docs-check`、`make validate-spec`、`openspec validate add-im-foundation --strict`、`git diff --check`。

## 4. 环境与配置

| 项 | 值 |
|---|---|
| 操作系统 | macOS（Darwin 25.6.0），Go 1.27 |
| HTTP/存储 | Gin v1.12、pgx v5、golang-migrate、Viper |
| 数据库 | Docker 容器 `cairn-postgres-1`，PostgreSQL 17.7，映射 `127.0.0.1:55432` |
| 测试数据库 | 从 `.env` 静默加载 `TEST_DATABASE_URL` 与 `GATEWAY_DATABASE_URL`；每个集成用例创建并清理独立临时数据库，不读写开发库数据表 |
| 身份配置 | 仅使用合成 `AUTH_TOKEN_SIGNING_KEY`（≥32 字节）、`AUTH_TOKEN_SIGNING_KEY_ID`、可选 previous keys、`AUTH_TOKEN_TTL_SECONDS` 与 `AUTH_MOCK_IDENTITY_ENABLED`；生产闸门用合成不安全值验证 |
| 进程冒烟 | 临时数据库 + `cmd/migrate`（迁移角色） + `cmd/identityctl`（受控发放合成 app/来源/命名 Key） + 独立构建的 `cmd/gateway` 进程监听临时端口；按 PID 停止、临时库删除，不触碰开发库 |
| 外部依赖 | 不启用 AI/Python；PostgreSQL 不可用场景通过故障注入/断连测试模拟 |

## 5. 执行结果

### 5.1 最终门禁命令

| 检查 | 命令 | 结果 |
|---|---|---|
| 格式 | `cd go && gofmt -l .` | 无输出（exit 0） |
| 静态检查 | `cd go && go vet ./...` | 无输出（exit 0） |
| 全量测试（含真实 PG17 集成与 race） | `cd go && set -a; . ../.env; set +a; go test -race -count=1 ./...` | 25 个包：24 个 `ok`，`internal/gateway/repository/im` `[no test files]`，0 失败 |
| 文档检查 | `make docs-check` | `docs-check: OK` |
| OpenSpec 校验 | `make validate-spec` | 所有活跃 change 均 `is valid`（含 `add-im-foundation`） |
| 单变更严格校验 | `openspec validate add-im-foundation --strict` | `Change 'add-im-foundation' is valid` |
| 空白/冲突检查 | `git diff --check` | 无输出（exit 0） |

### 5.2 关键测试执行摘要（2026-12-21，`-race -count=1`）

- 身份/鉴权单测与服务层：`./internal/gateway/...`、`./cmd/identityctl`、`./internal/platform/config`、`./internal/platform/httpx`、`./internal/platform/logging`、`./internal/platform/redaction` 全部 `ok`。
- 真实 PostgreSQL 17 集成：`./test/integration` 全部 `ok`，覆盖身份迁移、并发换票、事务失败注入、数据库断连 503、供应/撤销、进程内全栈冒烟。
- 契约：`./test/contract` `ok`，错误码与 SSE 契约 JSON 和运行时一致。
- 本地进程冒烟（[development.md](../development.md)「身份与鉴权冒烟证据」）：`/health` 200、`/ready` 200、有效 `X-API-Key` 换票 200 且 `Cache-Control: no-store`、重复换票 200、sibling Key 200、未登记来源 403、未知 scope 400、凭据混用/缺失 401、撤销 Key 401、禁用 app 401；日志出现 `identity_token_exchange` 且不含 API Key/令牌/签名/外部 subject/展示资料标记。受保护路由、过期重换票、缺 scope/跨 app 403、禁用 participant/principal、伪造头覆盖与 `identity_auth_failed` 审计由 `TestGatewayIdentitySmoke_FullStackFlowAndRejections` 与 `TestGatewayIdentitySmoke_TokenExpiryReexchangeAndDisabledIdentities` 在真实 PostgreSQL 17 上覆盖。
- 评审修复回归：新增/扩展的 `TestLoad_TrimsAppEnvBeforeProductionDotEnvGate`、`TestLoad_ProductionRejectsLowEntropySigningKeys`、`TestLoad_ProductionAcceptsExplicitKeyIDContainingDevPrefix`、`TestTokenIssuer_RejectsInvalidConfigurationAndIssueInput`、`TestHasQueryCredential_DetectsCredentialsUnderArbitraryNames`、`TestHasQueryCredential_AllowsOrdinaryDottedValues`、`TestExchangeService_RejectsInvalidAndInactiveCredentials`、`TestBindJSON_RejectsOversizedPayloadWithPayloadTooLarge`、`TestIdentityMigration_CreatesSchemaConstraintsAndRuntimeGrants` 均通过。

## 6. 需求-用例-结果追踪矩阵

> 每个 Requirement/Scenario 至少映射 1 个真实测试；结果均为 2026-12-21 `-race -count=1` 通过。

| Requirement | Scenario | 用例（测试名） | 结果 |
|---|---|---|---|
| 接入平台、身份来源与主体模型 | 同一 app 多命名 API Key 共享 principal 与 participant | `TestIdentityExchange_IntegrationSuccessIdempotencySameAppKeysAndCrossAppIsolation`、`TestIdentityExchange_IntegrationConcurrentNamedKeysShareSingleIdentity`、`TestIdentityRepository_SameAppKeysShareIdentityAndDifferentAppsIsolate` | 通过 |
| 接入平台、身份来源与主体模型 | 同一平台账号跨 app 映射独立 principal | `TestExchangeService_IdempotentAndSharesWithinAppIsolatesAcrossApps`、`TestIdentityRepository_SameAppKeysShareIdentityAndDifferentAppsIsolate` | 通过 |
| 接入平台、身份来源与主体模型 | 未登记身份来源命名空间被拒 | `TestExchangeService_RejectsUnallowedScopesAndUnregisteredSources`、`TestAppIdentitySourceRepository_UnregisteredSourceHasNoWrites`、`TestIdentityExchange_IntegrationRejectionsReturnContractStatuses` | 通过 |
| 接入平台、身份来源与主体模型 | 显式类型映射且不使用魔法值 | `TestPrincipalType_Valid`、`TestExchangeService_SuccessIssuesTokenAndCreatesProjection`、`TestIdentityExchange_IntegrationSuccessIdempotencySameAppKeysAndCrossAppIsolation` | 通过 |
| 平台访问令牌换发 | 换票成功且幂等 | `TestExchangeService_SuccessIssuesTokenAndCreatesProjection`、`TestIdentityExchange_IntegrationSuccessIdempotencySameAppKeysAndCrossAppIsolation`、`TestTokenHandler_SuccessReturnsTokenResponseAndNoStore` | 通过 |
| 平台访问令牌换发 | 不含 im scope 不投影 participant | `TestExchangeService_AlternativeVerifierAndControlledScopeWithoutIM` | 通过 |
| 平台访问令牌换发 | 非法或已撤销 API Key 被拒 | `TestExchangeService_RejectsInvalidAndInactiveCredentials`、`TestAPIKeyRepository_RevokedKeyAndDatabaseFailure`、`TestIdentityProvisioningRepository_IssueRotateRevokeAndDisableApp` | 通过 |
| 平台访问令牌换发 | 请求 scopes 或字段非法被拒 | `TestExchangeService_RejectsInvalidInputWithoutWrites`、`TestTokenHandler_RejectsStrictJSONViolations`、`TestIdentityExchange_IntegrationRejectionsReturnContractStatuses`、`TestBindJSON_RejectsOversizedPayloadWithPayloadTooLarge` | 通过 |
| 平台访问令牌换发 | 请求 scopes 不是 API Key 允许子集被拒 | `TestExchangeService_RejectsUnallowedScopesAndUnregisteredSources`、`TestIdentityExchange_IntegrationRejectionsReturnContractStatuses` | 通过 |
| 平台访问令牌换发 | 换票事务失败无部分身份数据 | `TestIdentityExchange_IntegrationTransactionFailureRollsBackAndReturns503`、`TestExchangeService_PersistenceFailuresPropagateAndRollbackSignal`、`TestIdentityRepository_TransactionFailureRollsBackAllIdentityWrites`、`TestIdentityExchange_IntegrationDatabaseOutageReturns503` | 通过 |
| 平台访问令牌换发 | API Key 仅以哈希存储且可轮换撤销 | `TestProvisioningService_IssueAPIKeyReturnsPlaintextOnceAndStoresOnlyHash`、`TestGenerateAPIKeyMaterial_ProducesUniqueParseableHighEntropyKeys`、`TestRun_IssueKeyPrintsPlaintextOnceToStdoutOnly`、`TestIdentityProvisioningRepository_IssueRotateRevokeAndDisableApp`、`TestIdentityProvisioningRepository_ConcurrentRevokeKeepsPairedState` | 通过 |
| 受保护接口鉴权与凭据安全 | 合法令牌访问成功且忽略伪造身份字段 | `TestAuthentication_ValidTokenResolvesServerIdentityAndOverwritesForgedHeaders`、`TestGatewayIdentitySmoke_FullStackFlowAndRejections` | 通过 |
| 受保护接口鉴权与凭据安全 | 缺失或无效令牌被拒 | `TestAuthentication_RejectsMissingMalformedAndInvalidCredentials`、`TestTokenIssuer_ExpiryBoundary`、`TestTokenIssuer_RejectsTamperingWrongKeysAndAlgorithmConfusion`、`TestGatewayIdentitySmoke_TokenExpiryReexchangeAndDisabledIdentities` | 通过 |
| 受保护接口鉴权与凭据安全 | 禁用身份被拒 | `TestAuthentication_RejectsDisabledOrMissingIdentities`、`TestGatewayIdentitySmoke_TokenExpiryReexchangeAndDisabledIdentities` | 通过 |
| 受保护接口鉴权与凭据安全 | 缺少所需 scope 或跨应用冒用被拒 | `TestAuthentication_RejectsMissingRequiredScopesWithForbidden`、`TestAuthentication_ContextAuthorizationEnforcesAppPrincipalAndParticipant`、`TestGatewayIdentitySmoke_FullStackFlowAndRejections` | 通过 |
| 受保护接口鉴权与凭据安全 | 凭据类型不得混用 | `TestAuthentication_RejectsCredentialMixingAndQueryCredentials`、`TestTokenHandler_RejectsCredentialMixingAndQueryCredentials`、`TestHasQueryCredential_DetectsCredentialsUnderArbitraryNames` | 通过 |
| 受保护接口鉴权与凭据安全 | 外部伪造内部传播头无效 | `TestAuthentication_ValidTokenResolvesServerIdentityAndOverwritesForgedHeaders`、`TestGatewayIdentitySmoke_FullStackFlowAndRejections` | 通过 |
| 身份来源扩展与生产安全闸门 | 替代身份来源适配器复用同一签发链路 | `TestExchangeService_AlternativeVerifierAndControlledScopeWithoutIM`、`TestIdentityAssertionVerifierPortAcceptsContextAndReturnsAssertion`、`TestTrustedBackendAssertionVerifier_ReturnsVerifiedAssertion` | 通过 |
| 身份来源扩展与生产安全闸门 | 签名密钥通过 kid 轮换 | `TestTokenIssuer_KIDRotationAndMultiInstanceVerification` | 通过 |
| 身份来源扩展与生产安全闸门 | 生产拒绝不安全身份配置 | `TestLoad_ProductionRejectsUnsafeAuthConfiguration`、`TestLoad_StagingRequiresExplicitAuthConfiguration`、`TestLoad_ProductionRejectsLowEntropySigningKeys`、`TestLoad_TrimsAppEnvBeforeProductionDotEnvGate`、`TestLoad_AuthRejectsInvalidValues`、`TestTokenIssuer_RejectsInvalidConfigurationAndIssueInput`、`TestBuildServerOptions_RejectsInvalidAuthConfigurationWithoutLeakingSecrets` | 通过 |
| 身份来源扩展与生产安全闸门 | 凭据与展示资料日志脱敏 | `TestTokenHandler_EmitsSafeAuditOnSuccessAndOmitsSecrets`、`TestTokenHandler_EmitsFailedAuditWithoutLeakingSecrets`、`TestAuthentication_EmitsIdentityAuthFailedAuditWithoutLeakingCredentials`、`TestAuthentication_QueryCredentialRejectionDoesNotLogOrEchoMarker`、`TestNew_JSONLoggerRedactsSensitiveFieldsAndSecrets` | 通过 |
| IM 运行时、迁移与生产安全基线 | 配置缺失或非法时启动失败 | `TestLoad_AggregatesConfigurationErrors`、`TestLoad_EnforcesTimeoutAndPoolInvariants`、`TestRun_RejectsInvalidConfigurationWithoutLeakingSecrets` | 通过 |
| IM 运行时、迁移与生产安全基线 | 未启用的 AI 依赖不影响 IM 启动与就绪 | `TestLoad_IgnoresFutureAIProfileVariables` | 通过 |
| IM 运行时、迁移与生产安全基线 | 依赖可用时就绪 | `TestReady_ReturnsReadyWhenProbePasses`、`TestGatewayIdentitySmoke_FullStackFlowAndRejections` | 通过 |
| IM 运行时、迁移与生产安全基线 | 数据库不可用或迁移未完成 | `TestReady_RedactsProbeFailure`、`TestSchemaProbe_NilPoolIsUnavailable`、`TestBusinessRequest_Returns503WhenNotReadyWithoutSideEffects`、`TestIdentityExchange_IntegrationDatabaseOutageReturns503` | 通过 |
| IM 运行时、迁移与生产安全基线 | 运行时禁止隐式迁移 | `TestIdentityMigration_CreatesSchemaConstraintsAndRuntimeGrants`、`TestLoad_GatewayDoesNotReadMigrationDatabaseURL` | 通过 |
| IM 运行时、迁移与生产安全基线 | 优雅退出 | `TestServer_GracefulShutdownDrainsInflightRequest`、`TestServer_ShutdownTimeoutCancelsInflightRequests`、`TestListenAndServe_ClosesResourcesOnListenError` | 通过 |
| IM 运行时、迁移与生产安全基线 | 日志与错误脱敏 | `TestRecovery_PanicReturnsSanitizedInternalError`、`TestReady_RedactsProbeFailure`、`TestSanitize_RemovesSecretsAndDatabaseURLs`、`TestNew_JSONLoggerRedactsSensitiveFieldsAndSecrets` | 通过 |
| IM 运行时、迁移与生产安全基线 | 生产环境不安全配置 | `TestLoad_ProductionRejectsUnsafeConfiguration`、`TestLoad_ProductionAcceptsStrongConfiguration`、`TestLoad_ProductionSkipsDotEnvLayer`、`TestLoad_ProductionAcceptsExplicitKeyIDContainingDevPrefix` | 通过 |
| IM 纯 Go 契约与测试基线 | 纯 Go 契约测试通过 | `TestErrorCodes_ContractMatchesRuntimeSpecs`、`TestErrorFor_MapsIdentityErrorsToContractCodes`、`TestDomainPackagesStayFrameworkAndModuleIndependent` | 通过 |
| IM 纯 Go 契约与测试基线 | 迁移与数据库约束在真实 PostgreSQL 17 验证 | `TestIdentityMigration_CreatesSchemaConstraintsAndRuntimeGrants`、`TestIdentityMigration_DownAndReapply`、`TestIdentityMigration_FailureLeavesNoPartialIdentitySchema`、`TestIdentityProvisioningRepository_RejectsDuplicatesAndMissingRecords`、`TestIdentityRepository_ConcurrentExchangeCreatesSingleIdentityRows`、`TestGatewayMigrations_ApplyProbeRollbackAndReapply`、`TestMigrateUp_FailureLeavesNoPartialSchemaAndBlocksReadiness` | 通过 |

**需求覆盖**：6/6 Requirement 均有映射；spec 中全部 Scenario 均映射到真实测试（数据量维度按 B1 范围标注不适用，原因见 [tasks.md](../../openspec/changes/archive/2026-12-21-add-im-foundation/tasks.md) 矩阵）。

## 7. 四类场景与演练结果

| 类别 | 覆盖内容 | 结果 |
|---|---|---|
| 正面 | 换票成功/幂等、同 app 双 Key 共享、跨 app 独立 principal、合法令牌访问与伪造头覆盖、受控扩展 scope 无 participant、受控发放/轮换/撤销、健康/就绪与优雅退出 | 全部通过 |
| 反面 | 非法/撤销/缺失 Key、非法字段/未知 scope/非子集 scope/未登记来源、401/403/404/405/413 统一错误体、凭据混用/query 凭据、非法迁移角色/权限/约束、数据库断连 503、就绪闸门拒绝 | 全部通过 |
| 对抗 | 伪造内部头与请求体身份字段、算法混淆/篡改/错误密钥/未知 `kid`、低熵/默认/示例签名密钥、`APP_ENV` 空白绕过、query 点号值误报与凭据探测、marker 脱敏扫描、runtime 过度 DELETE 权限、迁移静默跳过授权、死断言 | 全部通过 |
| 补充 | 真实 PG17 8 连接池并发换票、4 worker/2 命名 Key 并发、6 worker 并发撤销、事务中途失败回滚、多实例 `kid` 轮换、过期边界、迁移 up/down/再 up 与失败无半套 schema、本地进程冒烟 | 全部通过 |

**演练结果**：

- **迁移空库/增量/重复/失败恢复**：`TestIdentityMigration_CreatesSchemaConstraintsAndRuntimeGrants`、`TestIdentityMigration_DownAndReapply`、`TestIdentityMigration_FailureLeavesNoPartialIdentitySchema`、`TestGatewayMigrations_ApplyProbeRollbackAndReapply`、`TestMigrateUp_FailureLeavesNoPartialSchemaAndBlocksReadiness` 通过；迁移要求 `cairn_runtime` 角色存在，缺失时显式报错而非静默跳过授权；runtime 对 7 张表有 SELECT/INSERT/UPDATE，仅 `accounts` 可 DELETE，且无 schema CREATE 权限。
- **事务失败注入**：`TestIdentityExchange_IntegrationTransactionFailureRollsBackAndReturns503`、`TestIdentityRepository_TransactionFailureRollsBackAllIdentityWrites`、`TestExchangeService_PersistenceFailuresPropagateAndRollbackSignal` 通过，不留下半个账号/孤立 principal/缺失 participant。
- **数据库不可用/就绪闸门**：`TestIdentityExchange_IntegrationDatabaseOutageReturns503`、`TestTransactor_MapsDatabaseUnavailableToIdentitySentinel`、`TestNewServerWithOptions_ReadinessGateRunsBeforeAuthentication`、`TestBusinessRequest_Returns503WhenNotReadyWithoutSideEffects` 通过。
- **本地进程冒烟**：见 [development.md](../development.md)「身份与鉴权冒烟证据」表；进程按 PID 停止、临时库清理。
- **未执行的演练**：100 并发容量/10 万行容量压测、容器 `SIGKILL`/全栈故障演练、备份恢复演练不在 B1 范围，按 `docs/architecture.md` §9 留待 I6/I8 及会话/消息阶段；本报告不声称这些演练已通过。

## 8. 缺陷与已知问题

- **阻塞/严重/主要缺陷**：0 个未关闭。
- **独立评审处理**（fresh reviewer，`b02acbe..ffdba94`，0 阻塞 / 12 建议）：
  1. `token.New` 缺少防御性配置校验 → 已补密钥长度/空白/熵、`kid` 格式与弱片段、TTL 60–3600 整秒、previous keys 校验，并补 `TestTokenIssuer_RejectsInvalidConfigurationAndIssueInput`。
  2. 换票事务内未复核 app 状态（预查询后被禁用仍可能提交）→ 已在事务内重查 app 状态并补 `TestExchangeService_RejectsInvalidAndInactiveCredentials` 子用例。
  3. query 凭据检测把 `version=1.2.3` 等普通点号值误判为 JWT → 已改为仅对合法 JWT header（`alg`/`typ`）判定并补正反测试。
  4. scope 缺少时先返回 403、不查询 participant（与「禁用 participant 先 401」的潜在顺序争议）→ **按设计保留**：避免未授权请求额外读取 participant，符合 spec「缺少所需 scope → 403」与既有 `TestAuthentication_RejectsMissingRequiredScopesWithForbidden` 断言；若未来产品要求禁用 participant 优先于缺 scope，需同步修改 spec 与测试。
  5. `BindJSON` 无请求体上限，与 `docs/contracts.md` 413 不一致 → 已加 1 MiB 上限并映射 `PAYLOAD_TOO_LARGE`，补 `TestBindJSON_RejectsOversizedPayloadWithPayloadTooLarge`。
  6. prod 仅检查密钥长度/片段，低熵或重复字符密钥可通过 → 已加低熵检测并补 `TestLoad_ProductionRejectsLowEntropySigningKeys`。
  7. `kid` 误拒 `device-2026` / `developer-1`（`strings.Contains("dev")`）→ 已改为 token 化检查并补 `TestLoad_ProductionAcceptsExplicitKeyIDContainingDevPrefix`。
  8. `APP_ENV` 带首尾空白可绕过 prod 闸门 → 已 trim 后再判定并补 `TestLoad_TrimsAppEnvBeforeProductionDotEnvGate`。
  9. runtime 对全部身份表授予 DELETE 过宽 → 已收窄为仅 `accounts` 可 DELETE，并同步 init 脚本默认权限与迁移测试。
  10. 迁移在 `cairn_runtime` 角色不存在时静默跳过授权 → 已改为 `RAISE EXCEPTION` 显式失败。
  11. `TestBuildServerOptions_RejectsInvalidAuthConfigurationWithoutLeakingSecrets` 的密钥标记未真正进入错误路径（死断言）→ 已改为短密钥含标记并断言错误指向 signing key 且不含标记。
  12. `provisioning_service_test.go` 中永远为假的双重条件死断言 → 已删除。
- **已知限制/后续项**：
  - 自动化门禁脚本 `make check-matrix` / `check-tests` / `check-report` / `scripts/test-report-stats.sh` 按 `docs/standards/testing-standards.md` §8 计划随 I5 `add-tool-core` task 6.3 落地；本报告统计来自手工执行的真实命令，未声称这些脚本已运行。
  - 请求体 1 MiB 上限目前在 `httpx.BindJSON` 解码入口执行；B1 只有 JSON 换票路由，所有 JSON 入口都经 `BindJSON`。后续新增非 JSON 路由时需按 `docs/architecture.md` 固定中间件顺序补独立 body-limit 中间件。
  - B1 不包含受保护业务路由，`cmd/gateway` 仅装配 `ProtectedAuth` 供 B2 挂载；受保护路由覆盖由真实 PG17 全栈测试 `TestGatewayIdentitySmoke_FullStackFlowAndRejections` / `TestGatewayIdentitySmoke_TokenExpiryReexchangeAndDisabledIdentities` 提供，本地进程冒烟覆盖公开的 `/health`、`/ready` 与 `/v1/auth/token`。
  - 评审未执行变异测试、人工渗透或 100 并发/10 万行容量测试；Gin 基线评审曾执行 overlay 变异测试，身份/鉴权部分依赖故障注入、真实 PG17 并发与 `-race`。
  - 39 个 Go 测试文件共 167 个顶层 `Test` 函数，166 处带 `Req`/`Type` 注释（1 个既有测试未标注，属轻微文档缺口，不影响行为验证）。

## 9. 质量指标（参考）

| 指标 | 结果 | 说明 |
|---|---|---|
| Requirement 覆盖 | 6/6（100%） | 全部映射至真实测试并在第 6 章给出结果 |
| Scenario 覆盖 | 31/31 | 每个 spec Scenario 至少 1 个测试；数据量维度按 B1 范围不适用并写明原因 |
| 七维测试矩阵 | 6 维覆盖 + 数据量不适用 | 运行时基线与身份/鉴权两张表均为 `覆盖`×6、`不适用`×1（原因具体） |
| 全量 Go 测试 | 25 包：24 ok + 1 无测试文件 | `-race -count=1`，0 失败 |
| 测试代码规模 | 39 个 `*_test.go`、167 个顶层 `Test` 函数 | 含真实 PostgreSQL 17 集成与契约测试 |
| 独立评审 | 0 阻塞 / 12 建议 | 11 条已修复并补测，1 条按设计保留 |
| 生产闸门与脱敏 | 覆盖 | 合成不安全配置 fail-fast；marker 扫描日志/审计/错误响应 |
| 覆盖率百分比 | 未采集 | `make check-tests` 门禁脚本未落地；不以无门禁的近似值作结论 |

## 10. 风险/结论/签署

- **结论**：`add-im-foundation` 第 1–5 节任务完成；本地与真实 PostgreSQL 17 验证通过；独立评审无阻塞 finding；2026-12-21 经用户确认提交并归档为 `2026-12-21-add-im-foundation`，主 spec 已同步到 `openspec/specs/im-foundation/spec.md`。
- **残余风险**：
  - B2 必须实际挂载 `ProtectedAuth` 并在真实受保护业务路由上复用内部传播头与 scope 校验；本阶段只验证到测试路由与进程级公开接口。
  - 生产部署、密钥管理（KMS/Secret Manager）与多实例滚动发布未在真实环境演练；本轮仅验证配置闸门与多实例同配置验签/轮换单测。
  - 容量与长稳压测、人工安全渗透测试留待后续阶段。
- **签署**：

| 角色 | 姓名/标识 | 结论 | 日期 |
|---|---|---|---|
| 开发与测试执行 | AI（Claude Code） | 实现与本地验证完成，提交人工复核 | 2026-12-21 |
| 独立评审 | fresh reviewer（AI） | 0 阻塞 / 12 建议，处置见第 8 章 | 2026-12-21 |
| 用户/负责人验收 | 用户 | 确认提交并归档 | 2026-12-21 |

## 11. 附件与证据

- 本报告：[docs/test-reports/2026-12-21-add-im-foundation.md](2026-12-21-add-im-foundation.md)
- 任务清单、七维矩阵与证据表：[openspec/changes/add-im-foundation/tasks.md](../../openspec/changes/archive/2026-12-21-add-im-foundation/tasks.md)
- 规格与场景：[openspec/changes/add-im-foundation/specs/im-foundation/spec.md](../../openspec/changes/archive/2026-12-21-add-im-foundation/specs/im-foundation/spec.md)
- 设计与 D5 测试计划：[openspec/changes/add-im-foundation/design.md](../../openspec/changes/archive/2026-12-21-add-im-foundation/design.md)
- 环境、发放/换票/轮换说明与冒烟证据：[docs/development.md](../development.md)「身份与鉴权冒烟证据」
- 契约核对：[docs/contracts.md](../contracts.md)（平台访问令牌、内部传播头、401/403/413、脱敏审计字段）
- 实现提交：`ffdba94`；评审修复提交：`25ab152`（14 个既有代码/脚本/测试文件、新增 `go/internal/gateway/transport/credentials_test.go`、文档修正与测试报告）；归档：`openspec/changes/archive/2026-12-21-add-im-foundation/`，主 spec：`openspec/specs/im-foundation/spec.md`。
- 原始测试输出：2026-12-21 终端执行结果（第 5 章摘要）；未单独保存日志文件，自动化报告统计脚本尚未落地。
