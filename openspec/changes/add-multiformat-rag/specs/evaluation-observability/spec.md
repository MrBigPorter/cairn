## ADDED Requirements

### Requirement: 评测集 SSOT 与确定性评测
仓库 JSON 评测集 MUST 作为评测 SSOT，扩展多格式合成 fixtures（文本 PDF、扫描 PDF、DOCX 表格、内嵌图片、PNG/JPG/WEBP 单图、损坏/超限文件、VLM mock 场景）与断言（关键词型号召回、BM25+向量 RRF 结果、rerank 顺序与降级回退、阈值拒答、页码/bbox/图片引用正确性、跨租户隔离、混合代际拒绝、任务重试恢复、词法回退分支）；`make eval` SHALL 在无外部账号条件下确定性运行并产出报告/指标引用，评测报告 SHALL 绑定 `(corpus/document_version, pipeline_version, embedding_version, vector_index_version)`；离线评测结果作为代际切换门禁之一，不取代核心单测/集成测试。

#### Scenario: 确定性评测运行（正面）
- **WHEN** 在 CI/本地使用 mock 模型、MockTransport 与合成 fixtures 执行 `make eval`
- **THEN** 评测结果可重复且包含各能力断言通过/失败与版本绑定元数据，无真实网络/账号依赖

#### Scenario: 退化或不稳定评测（反面）
- **WHEN** 测试数据缺少版本元数据、评测结果随运行环境变化或断言阈值退化
- **THEN** 评测失败并阻止代际切换/验收，错误指出失败用例，不产生假绿报告

### Requirement: Langfuse 概念映射与 OTel GenAI 兼容字段
系统 SHALL 在文档/设计中记录评测与追踪字段到 Langfuse 核心概念的映射（trace/span、dataset、experiment run、score、annotation queue）并让 JSON 日志/trace 字段对齐 OpenTelemetry GenAI 语义（如模型/调用/用量字段命名预留），供未来可选同步或独立自研轻量账本；本期 MUST NOT 引入 Langfuse 服务、SDK 或云依赖，不引入 OTel/Prometheus/Loki SDK；所有导出/日志/评测字段 MUST 脱敏，不记录原始文件内容、完整 prompt、向量、密钥或未授权文档文本，数据外发边界写入 `docs/security.md`。

#### Scenario: 字段映射与脱敏（正面）
- **WHEN** 生成检索/解析/模型调用日志与评测报告字段
- **THEN** 字段符合预留的 trace/span/score 语义且只含脱敏标识与低基数信息，无内容正文/向量/密钥，文档明确映射与本期无依赖范围

### Requirement: 低基数可观测性与索引计划验收
系统 SHALL 暴露低基数指标与安全 JSON 日志：任务各状态数量/最老等待/租约过期/重试/死信/人工重试/解析失败码、资产上传/孤儿/GC 失败、BM25 与向量分支命中数/融合候选数/零结果率/过滤后候选数/rerank 降级、活动代际/覆盖率/陈旧 chunk/模型版本不匹配拒绝、数据库连接池/查询延迟/SQLSTATE 类错误/锁等待/事务重试/备份状态；MUST NOT 将 `tenant_id`/文档 ID 作为指标标签或记录 SQL 参数/正文/向量/DSN/敏感信息；测试 SHALL 通过 `EXPLAIN (ANALYZE, BUFFERS)` 验证 BM25 与 HNSW 索引使用及过滤饥饿场景，并覆盖告警阈值与恢复/回退演练的可观测性证据。

#### Scenario: 指标与日志脱敏（正面/安全）
- **WHEN** 执行上传、任务重试/死信、检索（含降级）、代际切换与 GC
- **THEN** 指标显示对应低基数计数且无高基数标签，JSON 日志带 `req_id`/安全字段，不出现正文、向量、密钥、SQL 参数或租户 ID 标签

#### Scenario: 索引退化或依赖故障被观测（异常故障）
- **WHEN** 模拟 BM25/HNSW 索引缺失、查询计划退化、rerank 失败、任务积压或迁移 dirty
- **THEN** 相关指标/告警与 `/ready` 状态反映问题，监控测试断言可观测输出，问题恢复后指标与就绪状态恢复

#### Scenario: 演练与备份恢复证据（生命周期）
- **WHEN** 执行任务崩溃恢复、R2 一致性核对、PostgreSQL 三库 `pg_dump`/`pg_restore`、模型升级与代际切换/回退演练
- **THEN** 输出可核对的记录（前后状态、命令、结果、日期）纳入测试报告与运维 runbook，恢复后文档版本/向量/任务/资产引用一致且服务 ready
