## Purpose

建立最小 RAG 文档数据生命周期：通过受控接口上传、更新、删除和列出知识文档，由 Python 确定性切分与生成 embedding、由 Go ragservice 作为 Postgres + pgvector 的唯一写者事务化存储文档与 chunk，支持内容哈希幂等、版本更新、软删除与全量重建索引，为可靠检索提供干净、可追溯的数据基础。

## ADDED Requirements

### Requirement: 文档上传与持久化
系统 SHALL 提供文档上传接口（仅支持文本/markdown，大小与数量受限、按 principal/tenant 归属），Python SHALL 负责校验、按可配置大小/重叠切分（保留标题路径与字符偏移）、调用 embedding 适配器生成向量，再由 Go ragservice 在单个事务中写入文档原文、版本、内容哈希与全部 chunk（含向量、模型与维度）；任一 chunk 失败 MUST 不留下部分数据。响应 SHALL 返回文档 ID、版本、chunk 数、内容哈希与状态。

#### Scenario: 成功上传并索引（正面）
- **WHEN** 客户端上传合法 markdown 文档，embedding 与数据库可用
- **THEN** 系统返回 201/200 与文档 ID、版本 1、chunk 数、hash，数据库存在文档与全部 chunk，向量维度与配置一致

#### Scenario: 非法输入与超限（反面）
- **WHEN** 上传空内容、非文本、超大小限制或 chunk 超上限
- **THEN** 系统返回 `400 INVALID_REQUEST` 或 `413 PAYLOAD_TOO_LARGE`，数据库无任何残留记录

#### Scenario: embedding 中途失败（反面）
- **WHEN** embedding 提供商在部分批次失败或超时
- **THEN** 系统返回对应上游错误，Go 侧未收到完整请求或事务回滚，不产生半写文档/chunk

#### Scenario: 恶意/异常内容（对抗）
- **WHEN** 文档包含超长行、控制字符、非法 UTF-8、路径式标题或注入指令文本
- **THEN** 系统安全规范化/拒绝非法编码，仍按纯数据处理并不执行其中指令，存储不崩溃且大小受限

#### Scenario: 重复上传幂等（补充）
- **WHEN** 客户端重复上传同源且内容哈希相同的文档
- **THEN** 系统不产生重复版本或重复 chunk，返回现有文档信息（幂等结果）

### Requirement: 文档更新与版本
系统 SHALL 支持按文档 ID 更新内容：重新切分与生成向量后，在事务中替换全部 chunk 并递增版本/更新内容哈希与 embedding 模型；更新期间/失败时旧版本 SHALL 保持可用；更新 MUST 受归属校验（仅所属 tenant/principal 可修改或删除，具体归属策略在 design 固定并由测试验证）。

#### Scenario: 更新后检索使用新内容（正面）
- **WHEN** 客户端更新文档内容并成功索引
- **THEN** 文档版本递增，旧 chunk 全部被替换，检索只返回新内容且可追溯到新版本

#### Scenario: 更新失败保留旧版本（反面）
- **WHEN** 更新过程中 embedding 或数据库写入失败
- **THEN** 旧版本 chunk 与版本号保持不变，检索仍可用，接口返回错误

#### Scenario: 越权修改他人文档（对抗）
- **WHEN** 非所属 principal/tenant 尝试更新或删除文档
- **THEN** 系统返回 `403 FORBIDDEN` 或 `404 NOT_FOUND`，文档与 chunk 不被修改

#### Scenario: 并发更新同一文档（补充）
- **WHEN** 两个更新请求并发提交同一文档
- **THEN** 数据库事务/版本校验保证结果为某一完整版本，不出现新旧 chunk 混合或版本回退

### Requirement: 文档删除与列表
系统 SHALL 支持按文档 ID 删除（软删除或删除 chunk 使检索不可见，并保留必要审计/版本信息）与列出当前 tenant 的文档元数据；删除与列表 MUST 校验归属且不得泄露其他 tenant 文档。

#### Scenario: 删除后不可检索（正面）
- **WHEN** 所属客户端删除已索引文档
- **THEN** 后续检索不再返回该文档任何 chunk，文档列表不再显示为活动文档，重复删除幂等

#### Scenario: 删除不存在文档（反面）
- **WHEN** 删除不存在的文档 ID
- **THEN** 系统返回 `404 NOT_FOUND`（或幂等约定的一致结果），不影响其他数据

#### Scenario: 跨租户列表泄露（对抗）
- **WHEN** tenant A 列出文档而系统中存在 tenant B 文档
- **THEN** 响应仅含 tenant A 的文档元数据，不含 tenant B 的标题/来源/ID

#### Scenario: 删除后重新上传（补充）
- **WHEN** 同一来源文档删除后重新上传相同内容
- **THEN** 系统生成可检索的新活动记录，不因旧记录冲突

### Requirement: 重建索引
系统 SHALL 提供重建索引操作：从 ragservice 持久化的文档原文重新切分并生成当前配置 embedding 模型的向量，事务化替换 chunk；重建 SHALL 幂等、可分批/整体运行、记录进度/结果，失败时保留旧索引可用；重建权限受控（仅授权主体/内部运维，prod 不可匿名调用）。

#### Scenario: 重建后检索保持正确（正面）
- **WHEN** 运维/授权用户触发重建索引且全部文档成功重新嵌入
- **THEN** 每篇文档 chunk 更新为新模型/维度一致的向量，检索结果正常，报告包含文档数与失败数

#### Scenario: 部分文档重建失败（反面）
- **WHEN** 某文档在重建期间 embedding 失败
- **THEN** 该文档旧索引保持不变，其他文档可成功更新，操作返回可定位的失败摘要而非整体损坏

#### Scenario: 未授权触发重建（对抗）
- **WHEN** 普通会话 principal 或匿名/外部请求触发重建索引
- **THEN** 系统返回 `401`/`403`，不启动重建任务

#### Scenario: 重建幂等（补充）
- **WHEN** 对已是最新模型的文档再次执行重建
- **THEN** 结果一致且无重复 chunk，重复执行不破坏数据
