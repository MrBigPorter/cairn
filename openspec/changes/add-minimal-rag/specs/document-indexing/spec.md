## Purpose

建立最小 RAG 文档数据生命周期：通过受控接口上传、局部更新、删除和列出知识文档，由 Python 确定性切分与生成 embedding、由 Go ragservice 作为独立 PostgreSQL 17 数据库 `cairn_ragservice`（pgvector）的唯一写者事务化存储不可变文档版本、chunk 与当前活动代际向量，支持内容哈希幂等、不可变版本切换、软删除与局部/整体重建索引，为可靠检索提供干净、可追溯的数据基础。

## ADDED Requirements

### Requirement: 文档上传与持久化
系统 SHALL 提供受限的文本/markdown 上传接口（大小与数量受限、按 principal/tenant 归属）；Python SHALL 校验并切分文档（保留标题路径与字符偏移）后调用 embedding 适配器；Go ragservice SHALL 在单个 PostgreSQL 17 事务内写入文档、不可变版本、chunk 与活动代际向量，失败不得留下部分数据。

Go ragservice MUST 使用独立数据库与 golang-migrate 版本化迁移，常规 CRUD 用 GORM v2 模型、向量/复杂/锁 SQL 用同一 GORM 事务内参数化 Raw/Exec/Clauses（pgx 仅平台驱动实现细节），生产禁用 AutoMigrate；默认 embedding 模型为 BGE-M3、维度 1024。响应 SHALL 返回文档 ID、版本号、chunk 数、内容哈希、状态与 embedding 版本信息。

#### Scenario: 成功上传并索引（正面）
- **WHEN** 客户端上传合法 markdown 文档，embedding 与数据库可用
- **THEN** 系统返回 201/200 与文档 ID、版本 1、chunk 数、hash、embedding 版本与维度 1024，数据库存在不可变文档版本、全部 chunk 与活动代际向量，向量维度与代际元数据一致

#### Scenario: 非法输入与超限（反面）
- **WHEN** 上传空内容、非文本、超大小限制或 chunk 超上限
- **THEN** 系统返回 `400 INVALID_REQUEST` 或 `413 PAYLOAD_TOO_LARGE`，数据库无任何残留记录

#### Scenario: embedding 中途失败（反面）
- **WHEN** embedding 提供商在部分批次失败或超时
- **THEN** 系统返回对应上游错误，Go 侧未收到完整请求或事务回滚，不产生半写文档/版本/chunk/向量

#### Scenario: 恶意/异常内容（对抗）
- **WHEN** 文档包含超长行、控制字符、非法 UTF-8、路径式标题或注入指令文本
- **THEN** 系统安全规范化/拒绝非法编码，仍按纯数据处理并不执行其中指令，存储不崩溃且大小受限

#### Scenario: 重复上传幂等（补充）
- **WHEN** 客户端重复上传同源且内容哈希相同的文档
- **THEN** 系统不产生重复文档版本或重复 chunk，返回现有文档与版本信息

### Requirement: 不可变版本与局部更新
系统 SHALL 支持按文档 ID 局部更新内容：重新切分并生成当前活动 embedding 代际（相同模型 revision/维度/前缀元数据）的向量后，在新的不可变 `rag_document_versions` 行与 chunk 上写入，在事务内切换文档活动版本指针并把旧版本向量移入活动代际的归档表；旧文档版本行 MUST NOT 被原地修改，失败时旧版本 SHALL 保持可用；更新 MUST 受归属校验与可选 `expected_version` 并发冲突校验（冲突返回 `409 CONFLICT`）。

#### Scenario: 局部更新后检索使用新内容（正面）
- **WHEN** 客户端更新文档内容并成功索引，当前活动 embedding 代际可用
- **THEN** 生成新 `version_no` 并切换活动版本指针，旧版本不可变行保留并归档，检索只返回新内容且可追溯到新版本与代际

#### Scenario: 更新失败保留旧版本（反面）
- **WHEN** 更新过程中 embedding 或数据库写入失败
- **THEN** 旧版本行、chunk、活动指针与向量保持不变，检索仍可用，接口返回错误且没有半写新版本

#### Scenario: 越权修改他人文档（对抗）
- **WHEN** 非所属 principal/tenant 尝试更新或删除文档
- **THEN** 系统返回 `403 FORBIDDEN` 或 `404 NOT_FOUND`，文档、版本与 chunk 不被修改

#### Scenario: 并发更新同一文档（补充）
- **WHEN** 两个更新请求并发提交同一文档
- **THEN** 数据库事务/行锁/版本校验保证结果为某一完整版本，不出现新旧 chunk 混合、重复活动版本或版本回退

### Requirement: 文档删除与列表
系统 SHALL 支持按文档 ID 删除（写 tombstone 使检索立即不可见，保留不可变版本与审计用于回退窗口，向量归档/清理按引用与保留策略执行）与列出当前 tenant 的文档元数据；删除与列表 MUST 校验归属且不得泄露其他 tenant 文档。

#### Scenario: 删除后不可检索（正面）
- **WHEN** 所属客户端删除已索引文档
- **THEN** 后续检索不再返回该文档任何 chunk 或归档向量，文档列表不再显示为活动文档，重复删除幂等

#### Scenario: 删除不存在文档（反面）
- **WHEN** 删除不存在的文档 ID
- **THEN** 系统返回 `404 NOT_FOUND`（或幂等约定的一致结果），不影响其他数据

#### Scenario: 跨租户列表泄露（对抗）
- **WHEN** tenant A 列出文档而系统中存在 tenant B 文档
- **THEN** 响应仅含 tenant A 的文档元数据，不含 tenant B 的标题/来源/ID

#### Scenario: 删除后重新上传（补充）
- **WHEN** 同一来源文档删除后重新上传相同内容
- **THEN** 系统生成可检索的新活动记录，不因旧 tombstone/旧版本冲突

### Requirement: 索引重建与模型/切分变更
系统 SHALL 提供重建索引操作：授权主体/内部运维可触发局部重建（对选定/全部活动文档重新切分/嵌入并写入当前活动代际）或新代际整体重建（新模型 revision、维度、前缀、切分或 HNSW 参数时创建新 `rag_embedding_versions` 并在独立代际表影子构建）；重建 SHALL 幂等、可分批/续跑、记录进度与结果，失败时保留旧索引可用；重建权限受控（prod 必须显式配置管理员主体且不含 `*`）。切分算法/参数变化 MUST 记录新的 `chunking_version` 并走新代际重建，不原地改写已有 chunk。

#### Scenario: 局部重建后检索保持正确（正面）
- **WHEN** 授权用户触发局部重建且文档成功重新嵌入
- **THEN** 文档在当前活动代际中生成新不可变版本/chunk/向量或幂等更新结果，检索正常，报告包含文档数与失败数

#### Scenario: 新代际重建与切换（正面）
- **WHEN** 管理员创建新 embedding 版本并完成影子重建且满足切换门禁
- **THEN** 新代际独立表覆盖率 100%，原子切换后检索使用新代际与对应模型元数据，旧代际进入保留窗口

#### Scenario: 部分文档重建失败（反面）
- **WHEN** 某文档在重建期间 embedding 失败
- **THEN** 该文档旧索引保持不变，其他文档可成功更新，操作返回可定位的失败摘要且新代际不可在覆盖率不足时切换

#### Scenario: 未授权触发重建（对抗）
- **WHEN** 普通会话 principal 或匿名/外部请求触发重建索引或代际管理
- **THEN** 系统返回 `401`/`403`，不启动重建或修改代际状态

#### Scenario: 重建幂等（补充）
- **WHEN** 对已是最新模型/切分的文档再次执行重建
- **THEN** 结果一致且无重复版本/chunk/向量，重复执行不破坏数据
