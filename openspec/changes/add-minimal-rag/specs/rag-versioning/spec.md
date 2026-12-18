## Purpose

将知识库 embedding 模型与向量索引作为显式版本治理：用 `rag_embedding_versions` 注册模型/revision/预处理/维度/度量/精度与 pgvector/HNSW 构建参数，为每个代际使用独立向量表与归档表；支持局部文档更新与整体影子重建共存、切换门禁与原子指针切换、活动代际回滚、保留活动代际 + 1 个旧代际与 GC，并通过代际解析器/存储定位字段预留扩展，确保任何查询只使用与查询向量完全匹配的单一活动代际，禁止混用不同模型/维度向量。

## ADDED Requirements

### Requirement: Embedding 版本注册表与独立代际存储
系统 SHALL 在 `rag_embedding_versions` 中分别记录 embedding 版本（model key、revision/权重校验、tokenizer、归一化、查询/文档前缀、维度、距离度量、精度）与向量索引版本（pgvector 版本、HNSW `m`/`ef_construction`、构建代次、源向量版本、时间/状态），并记录 `building`/`active`/`retired`/`archived` 状态、评测报告引用与存储定位字段（独立向量表/归档表名）；每个代际 MUST 使用独立向量表与归档表（默认维度 1024，不同维度/代际建新表），活动代际表内只包含当前活动文档版本的 chunk 向量并建立独立 HNSW，旧文档版本向量归档到无 HNSW 的归档表；任意时刻 MUST 仅有一个 active 代际，表名只能由注册表白名单经 generation resolver 解析，运行时角色无 DDL 权限。

#### Scenario: 注册新模型/维度代际（正面）
- **WHEN** 管理员创建携带新模型 revision 或不同维度的 embedding 版本
- **THEN** 注册表新增 `building` 行并记录完整元数据与独立存储定位，旧 active 代际保持不变，未完成前不参与查询

#### Scenario: 混合模型/维度被拒绝（对抗）
- **WHEN** 查询向量由与 active 代际不同的模型 revision、归一化、查询前缀或维度生成
- **THEN** 服务端校验失败并 fail-closed（`model_mismatch`），不执行跨代/混合向量检索，不写入混合向量

#### Scenario: 非法代际表名/越权 DDL（对抗）
- **WHEN** 请求尝试注入非注册表表名或运行时角色尝试创建/修改代际表结构
- **THEN** generation resolver 拒绝非白名单定位，数据库权限拒绝 DDL，返回结构化错误且无数据变更

#### Scenario: 归档不污染活动索引（补充）
- **WHEN** 文档局部更新或回退产生旧版本向量归档
- **THEN** 活动代际 HNSW 仅包含当前活动文档版本向量，归档表无 HNSW 且查询默认不访问归档数据

### Requirement: 局部更新与整体影子重建共存
系统 SHALL 支持两类更新：局部文档更新只重嵌入该文档并写入当前 active 代际、事务内切换文档活动版本指针；整体重建（新模型/维度/切分/HNSW 参数）创建新代际并在独立表上影子构建。影子重建 MUST 可分批、幂等、可续跑并记录覆盖率/进度；重建期间局部更新 MUST 继续写入 active 代际并在同一事务内把该文档版本标记为待写入新代际，保证切换前补齐；构建使用 `CREATE INDEX CONCURRENTLY` 建 HNSW 并记录 pgvector 扩展版本与参数。

#### Scenario: 影子重建期间局部更新（正面）
- **WHEN** 新代际正在影子重建时某文档被局部更新
- **THEN** 当前 active 代际立即可检索新版本，该文档版本被排队/标记并在切换前写入新代际，最终新代际覆盖最新活动版本

#### Scenario: 重建失败/中断后保留旧索引（反面）
- **WHEN** 影子重建中途失败或进程被 kill
- **THEN** active 代际与旧索引仍可正常检索，新代际保持 `building`/未激活状态并可从检查点续跑，不出现半切换

#### Scenario: 并发局部更新与切换（对抗）
- **WHEN** 切换门禁检查与局部更新并发发生
- **THEN** 切换短事务锁定注册表/指针并再次校验覆盖率与待处理项，要么拒绝切换返回结构化冲突，要么确保该更新已纳入新代际，不丢更新

#### Scenario: 重建幂等续跑（补充）
- **WHEN** 同一代际重复执行构建批次
- **THEN** 已写入向量按 chunk/代际幂等去重，覆盖率与结果一致，无重复行或损坏

### Requirement: 切换门禁与原子活动指针切换
系统 SHALL 仅在切换门禁全部满足时激活新代际：新代际对全部活动文档版本 chunk 覆盖率 100%、无待处理/失败项、索引有效（`EXPLAIN` 可验证）、离线评估通过且评测报告引用有效；切换 MUST 在短事务内锁活动指针行并原子更新旧代际为 `retired`、新代际为 `active` 及 `rag_index_meta`，写审计事件。门禁不满足 MUST 拒绝切换并保持旧代际 active。

#### Scenario: 门禁通过后原子切换（正面）
- **WHEN** 新代际覆盖率达到 100%、无 pending 且评审通过，管理员触发切换
- **THEN** 单个短事务完成状态与 meta 指针更新，之后检索全部使用新代际且旧代际进入保留窗口

#### Scenario: 覆盖率不足/存在失败项拒绝切换（反面）
- **WHEN** 新代际仍有未嵌入 chunk、失败文档或缺失评测报告
- **THEN** 切换返回结构化错误，旧代际保持 active，检索不受影响

#### Scenario: 并发切换/重复激活（对抗）
- **WHEN** 两个管理员并发请求激活不同代际或重复激活同一代际
- **THEN** 行锁/条件更新保证最多一个请求成功且仅存在一个 active 代际，其余返回冲突，无中间双 active 状态

#### Scenario: 切换审计（补充）
- **WHEN** 切换成功或失败
- **THEN** 记录 append-only 审计事件（操作者、前后代际、门禁摘要、request_id），日志不含向量/文档正文

### Requirement: 回滚、保留策略与 GC
系统 SHALL 支持在保留窗口内通过短事务切换活动指针回滚到上一 `retired` 代际（要求旧模型 endpoint/revision 权重仍可用），并支持同一代际内文档版本局部回退；跨代际文档回退 MUST 重新嵌入或回退代际指针，禁止复用旧代际向量。系统 MUST 默认保留 active + 1 个旧代际（以及回退窗口内旧模型），超出窗口的代际可 GC（清理代际表/归档表数据与索引数据、状态更新，写审计）；已 GC 代际不可直接回滚。GC MUST 核对无活动/回退引用，失败可重试，不误删 active/保留代际数据。

#### Scenario: 回滚到上一代际（正面）
- **WHEN** 新代际切换后指标退化，管理员在保留窗口内触发回滚且旧模型仍可用
- **THEN** 指针原子切回旧 `retired` 代际并恢复检索结果，当前代际转为 `retired` 保留，审计记录回滚

#### Scenario: 保留窗口外/已 GC 代际回滚（反面）
- **WHEN** 管理员尝试回滚到已超出保留窗口或已 GC 的代际
- **THEN** 系统拒绝并返回结构化错误，不恢复不完整数据，提示需重新嵌入/重建

#### Scenario: GC 不误删保留数据（对抗）
- **WHEN** 多个旧代际存在或 GC 与查询/回滚并发执行
- **THEN** 仅超出保留数量的旧代际数据被清理，active 与保留的 1 个旧代际完整可用，并发查询/回滚不读到半删数据，操作写审计

#### Scenario: 跨代文档回退禁止复用向量（补充）
- **WHEN** 尝试将文档回退到只存在于旧代际的版本而当前 active 为新代际
- **THEN** 系统重新嵌入该版本到当前代际或提示回退代际指针，不直接跨代复用旧向量

### Requirement: 版本扩展性与可观测性
系统 SHALL 通过代际存储定位字段与 Go 仓储 generation resolver 统一解析活动向量表/归档表，业务 SQL 不硬编码表名；表结构 MUST 允许未来扩展 per-tenant 活动指针或 knowledge release 发布清单而不要求当前实现这些功能。系统 SHALL 暴露低基数指标与安全健康状态：活动 embedding 版本/模型/revision/维度、各代际覆盖率、陈旧 chunk 数、构建耗时/失败/续跑、版本不匹配拒绝、切换/回滚/GC 次数以及按版本聚合的检索延迟/命中（不把 tenant_id/文档 ID 作为标签；SQL 参数/向量/正文不进日志）；`/ready` 校验活动代际表/索引存在与配置模型一致。评测报告 SHALL 绑定 `(corpus/document_version, pipeline_version, embedding_version, vector_index_version)`。

#### Scenario: 版本元数据可观测（正面）
- **WHEN** 系统完成上传、构建、切换或检索
- **THEN** `/metrics` 与结构化日志/span 暴露活动版本、覆盖率、构建与检索低基数指标及 request_id，无租户高基数标签或文档正文/向量

#### Scenario: 新增存储定位无需改业务 SQL（补充）
- **WHEN** 注册表新增/切换不同存储定位的代际
- **THEN** generation resolver 解析目标表，业务查询不变即可读取新代际；单测覆盖定位解析与非法表名拒绝

#### Scenario: 版本不匹配与陈旧告警（对抗/反面）
- **WHEN** 客户端使用过期模型元数据查询或活动代际覆盖不完整
- **THEN** 拒绝请求并计数 `model_mismatch`/`index_stale`，`/ready` 或告警反映不一致，不静默返回降级结果
