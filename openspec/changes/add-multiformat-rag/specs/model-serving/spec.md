## ADDED Requirements

### Requirement: Infinity 模型服务与固定版本
compose SHALL 提供可选 `models` profile，以单容器 Infinity 同时提供 BGE-M3 embedding（默认维度 1024）与 `bge-reranker-v2-m3` rerank，内部暴露 `/embeddings` 与 `/rerank`；镜像 MUST 固定精确 tag/digest 与模型 revision，权重使用缓存卷（`models-cache`），启动/健康检查 MUST 校验模型加载与元数据（`/ready`），并随镜像/仓库保留 LICENSE/NOTICE；模型选择与许可证必须可商用（禁止默认引入 AGPL 的 PyMuPDF、ColPali）；测试默认使用确定性 mock（固定维度/确定性分数），不依赖真实模型或账号；`APP_ENV=prod` MUST 禁止 mock/假模型并校验模型配置存在。

#### Scenario: 模型 profile 就绪与调用（正面）
- **WHEN** 在 dev/compose 启用 `models` profile 且模型缓存就绪
- **THEN** Infinity 容器健康通过并响应 embedding/rerank 请求，维度 1024 与响应元数据一致，ragservice/agent 通过内部端口调用，NOTICE/LICENSE 随镜像存在

#### Scenario: 模型缺失、mock 误用或 OOM（异常故障）
- **WHEN** 模型未下载/加载失败，或生产环境配置 `VISION_MODE=mock`/mock reranker/embedding，或模型服务 OOM/超时
- **THEN** 生产配置校验 fail-fast；运行期模型失败返回结构化错误或按策略降级（rerank 回退 RRF、vision 降级 OCR），`/ready` 反映依赖不可用且不泄露模型路径/凭证

### Requirement: 模型端口与适配扩展
系统 SHALL 定义 `EmbeddingClient`、`Reranker`、`VisionClient` 端口与统一模型元数据（model key、revision、tokenizer/归一化、query/document 前缀、dimension、metric），并提供可替换 adapter 预留（TEI、OpenAI-compatible/托管 API、mock）；本期默认实现为 Infinity/mock/off-or-openai VLM，不提前引入未使用的重型实现；所有适配器 SHALL 遵守超时、deadline 约束、有限重试策略、`asyncio.CancelledError` 原样重抛与脱敏日志；模型调用失败不得静默伪造向量或分数。

#### Scenario: 适配器切换与元数据校验（正面）
- **WHEN** 配置切换到兼容 adapter 或 mock（dev/test），模型元数据声明 revision/前缀/维度
- **THEN** 端口返回统一元数据供 Go 服务端校验，调用带剩余 deadline 与超时，日志不含密钥/完整文本/向量

#### Scenario: 超时/取消/异常响应（反面）
- **WHEN** 模型调用超时、客户端取消、返回维度不符/NaN/空结果或非法 JSON
- **THEN** 取消原样传播、维度/NaN 被拒绝并返回结构化错误，不写入损坏向量或伪造分数，不吞错

### Requirement: 模型版本变更触发新代际重建
任何模型 key/revision、池化/归一化、查询或文档前缀、维度或 reranker 模型变化 MUST 作为新的 `embedding_version`/配置版本记录，禁止在现有代际上混写或静默替换；系统 SHALL 通过影子重建为新版本构建独立代际表与 HNSW 索引，完成覆盖率与离线评测门禁后原子切换活动指针，回退窗口内保留活动代际 + 1 个旧代际且旧模型 endpoint/权重仍可用，超窗 GC；解析器/chunking/pipeline 变化同样创建新 pipeline 版本并走代际重建；查询发现版本不一致 fail-closed。

#### Scenario: 模型升级影子重建与切换回滚（正例/生命周期）
- **WHEN** 将 BGE-M3 revision 或查询前缀升级为新版本并触发影子重建
- **THEN** 新代际独立表异步重建、旧代际持续服务查询，覆盖率 100%、无待处理任务且评测通过后原子切换；回退窗口内可切回旧代际，超窗 GC 后拒绝回滚

#### Scenario: 模型元数据漂移（对抗）
- **WHEN** 模型服务实际返回的 revision/维度/元数据与代际注册表声明不一致
- **THEN** 系统检测漂移并 fail-closed 标记 `model_mismatch`，不写入新代际向量，告警并阻止切换
