## Purpose

确保最小 RAG 在真实故障与配置漂移下行为可控：对 embedding 超时/不可用、PostgreSQL 17/pgvector 不可用、模型 revision/维度不匹配、代际/schema/索引缺失或为空、备份恢复与重建/切换/回滚场景给出结构化降级与可操作诊断，绝不静默返回错误结果或破坏旧数据，并为备份恢复、索引重建与 embedding 版本切换/回滚演练提供可验证行为。

## ADDED Requirements

### Requirement: 依赖不可用与超时降级
当 embedding 提供商或 PostgreSQL 17/pgvector 不可用、超时或返回 5xx/429 时，系统 SHALL 在有限重试（仅瞬时错误、受剩余 deadline 约束、不重试 4xx）后返回统一错误码与安全信息：上游模型/embedding 问题映射为 `UPSTREAM_UNAVAILABLE`/`UPSTREAM_TIMEOUT`，ragservice/数据库不可用映射为 `SERVICE_UNAVAILABLE`；`/ready` SHALL 反映 ragservice 依赖状态（未就绪 503），且流式对话中启用 RAG 时不得静默忽略检索失败。

#### Scenario: 数据库不可用（反面）
- **WHEN** PostgreSQL 停止而 ragservice 收到检索/写入请求
- **THEN** ragservice `/ready` 返回 503，接口返回 `503 SERVICE_UNAVAILABLE`（retryable=true）与 `request_id`，不崩溃且不返回空结果冒充成功

#### Scenario: embedding 超时/5xx（反面）
- **WHEN** embedding 服务在部分/全部文档或查询上超时或返回 5xx
- **THEN** 有限重试后返回 `UPSTREAM_TIMEOUT`/`UPSTREAM_UNAVAILABLE`，上传事务未产生半写数据，检索不返回伪造命中

#### Scenario: 4xx 不重试（补充）
- **WHEN** embedding 服务返回 400/401 等非瞬时错误
- **THEN** 系统不重试并立即返回结构化上游错误，日志含 attempt 与状态但不含密钥

#### Scenario: 依赖恢复后自愈（补充）
- **WHEN** PostgreSQL/embedding 恢复可用
- **THEN** `/ready` 重新返回 200，后续检索/上传恢复正常，无需重启进程

### Requirement: 维度与模型/代际一致性
系统 SHALL 在启动/就绪与请求边界校验 embedding 配置（model key、revision、归一化、查询前缀、维度）与活动代际注册表、schema/数据表维度的一致性；模型/维度不匹配或代际/索引/schema 缺失时 MUST 拒绝产生错误向量或查询，返回结构化 `SERVICE_UNAVAILABLE`（或请求级 `model_mismatch`/`index_stale`），`/ready` 未就绪并输出安全诊断日志，不得静默截断/填充向量或跨代混查。

#### Scenario: 配置维度与活动代际不一致（对抗/反面）
- **WHEN** `EMBEDDING_DIMENSION`/模型输出维度与活动代际表列维度或注册表元数据不一致
- **THEN** 启动校验或请求校验失败，`/ready` 503，检索/上传返回明确服务错误，不写入错误向量也不返回错位结果

#### Scenario: embedding 返回错误长度向量（对抗）
- **WHEN** 上游 embedding 返回长度不符或含 NaN/Inf 的向量
- **THEN** Python/Go 校验拒绝，返回结构化错误，事务回滚，无脏数据入库

#### Scenario: 模型 revision/前缀漂移（补充）
- **WHEN** 文档以旧模型 revision 或旧查询前缀入库而当前配置/活动代际为另一版本
- **THEN** 系统检测不一致并 fail-closed（`model_mismatch`/`index_stale`），提示创建新代际/重建，禁止用不匹配查询向量检索

### Requirement: 索引为空/缺失的明确行为
系统 SHALL 区分“索引为空（无文档）”与“服务故障”：无活动文档或检索无命中时返回成功但 `refused=true` 与明确原因（如 `no_documents`/`below_threshold`）；代际表/HNSW 索引/schema 缺失或无效等结构故障 MUST 视为服务错误（`SERVICE_UNAVAILABLE`）并触发 `/ready` 未就绪与告警日志，不得伪装为“无答案”。

#### Scenario: 空索引拒答（正面）
- **WHEN** 系统尚无任何文档，用户发起 RAG 检索/对话
- **THEN** `/ready` 正常（若 schema/代际就绪）、检索返回 `refused=true` 且 reason=`no_documents`，对话给出无依据拒答

#### Scenario: 代际表/索引/schema 缺失（反面）
- **WHEN** 数据库连接可用但缺少代际表、HNSW 索引或 schema 版本不匹配
- **THEN** `/ready` 返回 503，接口返回 `SERVICE_UNAVAILABLE`，日志有可操作诊断，不返回空命中

#### Scenario: 索引被删除/损坏后恢复（补充）
- **WHEN** 运维按 runbook 重建或恢复索引后请求检索
- **THEN** `/ready` 恢复，检索结果与数据一致；演练记录验证步骤与结果

### Requirement: 备份恢复、重建与版本切换回滚可用性
系统 SHALL 提供并验证 PostgreSQL 17 + pgvector 的备份/恢复、索引重建与 embedding 代际切换/回滚流程：使用版本匹配的 `pg_dump`/`pg_restore`，恢复后文档、不可变版本、chunk、注册表与代际向量完整、检索结果一致；重建索引（同代际或新代际）后检索可用；回滚在保留窗口内成功且窗口外拒绝；演练 MUST 记录前后状态与证据，恢复/重建/切换过程不得暴露数据库凭据或真实数据。

#### Scenario: 备份后恢复（补充）
- **WHEN** 按 runbook 对含合成文档的 PostgreSQL 17 + pgvector 数据执行 `pg_dump` 备份、清空/替换并 `pg_restore` 恢复
- **THEN** 恢复后文档数、版本、chunk 数、注册表、向量与检索结果与备份前一致，`/ready` 200，应用无需手工改数据即可检索

#### Scenario: 恢复数据目录缺失/失败（反面）
- **WHEN** 恢复到损坏或空数据库并启动 ragservice
- **THEN** golang-migrate/启动校验检测 schema 或代际表不完整并保持 `/ready` 503 或按流程重新应用迁移，不返回错误结果

#### Scenario: 版本切换失败/回滚演练（补充）
- **WHEN** 新代际门禁不满足或切换后指标退化
- **THEN** 门禁失败不切换，保留窗口内可按 runbook 原子回滚旧代际并记录审计与演练日期

#### Scenario: 诊断日志不含敏感信息（对抗）
- **WHEN** 发生连接失败、模型不匹配或恢复错误并记录日志/错误响应
- **THEN** 凭据、连接串密码、文档原文与向量不出现，仅含安全原因、`request_id` 与必要低基数标签
