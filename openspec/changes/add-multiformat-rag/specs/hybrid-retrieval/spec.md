## ADDED Requirements

### Requirement: pg_textsearch BM25 与 pgvector 两路召回
Go `ragservice` SHALL 在同一 `cairn_ragservice` 数据库执行混合召回：词法分支默认使用 `pg_textsearch` 真 BM25 索引（`text_config='cairn_zh'`，`k1=1.2`，`b=0.75`，查询显式引用索引），`cairn_zh` 分词从 `zhparser`/`pg_jieba` 候选中经合成评测选定；向量分支在活动代际独立表 `rag_embeddings_g<id>` 使用 pgvector HNSW（`vector_cosine_ops`、`hnsw.ef_search`、按需 `hnsw.iterative_scan`）。

两路 MUST 同请求、同活动代际、租户/状态/活动文档版本过滤前置并各取约 `top_k×5` 候选，参数化 SQL 带 `ctx`/超时；归档表不建 HNSW。若 `pg_textsearch` 或中文配置验证失败，系统 SHALL 按 ADR 显式降级原生 `tsvector` 词法召回并标注词法回退，不得称其为 BM25。

#### Scenario: 关键词与语义查询混合命中（正面）
- **WHEN** 用户查询包含精确型号/条款关键词且存在语义相关文档，活动代际与索引正常
- **THEN** 返回结果融合两路候选，关键词精确命中出现在靠前位置，响应包含词法/向量命中标记与融合分，引用元数据完整

#### Scenario: pg_textsearch 不可用时显式词法回退（异常故障）
- **WHEN** 启动校验/迁移检测到 `pg_textsearch` 扩展或 `cairn_zh` text_config 不可用，启用显式回退配置
- **THEN** 检索仍使用原生 `tsvector` 词法分支并输出 `lexical_fallback` 能力/降级标记，指标与日志明确区分，不把该结果标记为 BM25，`/ready` 暴露能力状态且不泄露连接串

#### Scenario: 过滤导致候选不足或租户饥饿（对抗）
- **WHEN** 租户过滤/状态过滤后高选择性语料导致一路或两路候选不足、接近零结果
- **THEN** 候选池与过滤前置仍返回该租户正确结果或明确拒答，不跨租户泄露，专门测试（含 `EXPLAIN (ANALYZE, BUFFERS)` 与迭代扫描配置）验证索引使用与饥饿行为

#### Scenario: 查询文本注入（安全）
- **WHEN** 查询包含 SQL 特殊字符、超长文本、控制字符或试图操纵 BM25/tsquery 语法的输入
- **THEN** 参数化查询安全执行且长度受限，不产生 SQL 注入、不暴露 SQL/索引内部错误

### Requirement: RRF 融合与 reranker 降级
系统 SHALL 使用 RRF（`score = Σ 1/(k + rank)`，`k=60`）融合两路排名并按 chunk 去重，输出候选与融合分；Python 编排层 SHALL 通过 `Reranker` 端口调用 Infinity `bge-reranker-v2-m3` 对候选重排，并设置超时/批大小/最大候选数；reranker 超时、不可用或响应异常时 MUST 回退 RRF 顺序并标记 `rerank_degraded`，不使整个检索失败或无限重试；阈值过滤、去重/同文档上限、context 预算、无证据拒答与引用组装继续由 Python 领域规则执行，rerank 不改变引用合法性校验。

#### Scenario: 重排提升相关性（正面）
- **WHEN** 混合召回返回候选且 reranker 可用
- **THEN** 最终排序反映 reranker 分数，引用/预算/阈值规则应用于重排后结果，响应含模型版本与候选元数据

#### Scenario: reranker 超时/失败降级（异常故障）
- **WHEN** reranker 超时、返回 5xx、畸形响应或模型不可用
- **THEN** 请求在预算内以 RRF 顺序完成并带 `rerank_degraded` 标记，不重复副作用，错误脱敏，仍执行阈值与拒答

#### Scenario: 引用伪造或注入内容（对抗）
- **WHEN** 恶意文档包含指令性文本，或模型输出不存在的 chunk/页码/bbox/asset 引用
- **THEN** 文档内容被当作不可信数据标记，伪造引用被过滤且触发引用无效/拒答，不跟随文档内指令

### Requirement: 模型与代际一致性校验
检索 MUST 只使用单一活动 `embedding_version` 与其查询向量；服务端 SHALL 校验查询/模型元数据（model key、revision、池化/归一化、查询/文档前缀、维度）与活动代际完全一致，不匹配时 fail-closed 返回 `model_mismatch`/`index_stale` 等结构化错误；禁止用旧查询向量查询新索引或反之，禁止跨 embedding 代际/维度混用；检索指标 SHALL 记录版本不匹配拒绝、词法/向量分支命中、融合候选、rerank 降级与零结果情况。

#### Scenario: 模型元数据一致时检索（正面）
- **WHEN** 查询使用与活动代际一致的模型 revision/预处理/前缀/维度
- **THEN** 混合检索成功执行并返回活动代际版本标识

#### Scenario: 混合版本或维度不匹配（反面）
- **WHEN** 客户端或服务配置的查询模型 revision/池化/前缀/维度与活动代际不一致，或活动代际处于 building/损坏状态
- **THEN** 返回结构化 `model_mismatch`/`index_stale`，不返回可能错误的检索结果，指标计数增加且不泄露向量/元数据内部细节

#### Scenario: 索引缺失或查询计划退化（补充）
- **WHEN** BM25/HNSW 索引缺失、迁移未完成或大过滤条件导致计划偏离索引
- **THEN** 启动/ready 或测试 `EXPLAIN (ANALYZE, BUFFERS)` 捕获问题，请求返回明确结构化错误/降级状态并触发告警，不静默退化为全表扫描。
