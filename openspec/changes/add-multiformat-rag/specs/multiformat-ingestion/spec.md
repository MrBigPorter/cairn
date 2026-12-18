## ADDED Requirements

### Requirement: 多格式上传与类型校验
系统 SHALL 支持上传 PDF（原生文本与扫描）、DOCX 以及 PNG/JPG/WEBP 图片（单图与文档内嵌图片），通过网关认证与租户归属转发至 Go ragservice；服务端 MUST 结合 MIME 嗅探、文件魔数与受控扩展名判定真实类型，拒绝旧版 `.doc`、PPTX、XLSX 及其他不支持类型（`415 UNSUPPORTED_MEDIA_TYPE`）。上传 SHALL 受单文件大小、页数、图片像素、DOCX 解压总大小/压缩比、内嵌图片数量、chunk 上限等配置化限制约束，超限返回结构化 `413`/`422` 并保证不留半成品；多格式上传默认异步受理返回 `202` + `document_id`/`version_id`/`job_id`，重复上传相同内容与配置按幂等键返回既有任务，不破坏 I7 纯文本接口兼容性。

#### Scenario: 四种格式成功受理（正面）
- **WHEN** 客户端分别上传合法文本 PDF、扫描 PDF、DOCX（含表格与内嵌图片）与单张 PNG/JPG/WEBP
- **THEN** 系统返回 `202` 与 `job_id`，资产内容按 sha256 写入 R2（或测试 fake），任务处于 `queued`，后续 worker 完成后生成不可变文档版本与带模态元数据的 chunk

#### Scenario: 不支持或伪造类型（反面）
- **WHEN** 上传 `.doc`/PPTX/XLSX、扩展名伪装为 PDF 的非 PDF 文件、空文件、加密/损坏文件
- **THEN** 类型不符返回 `415`，损坏或空解析返回结构化 `422`/任务失败 `parse_corrupt`/`parse_empty`，不产生可检索版本与半成品数据

#### Scenario: 超限与 ZIP bomb（对抗）
- **WHEN** 上传超大小/超页数/超像素文件，或构造高压缩比、超解压总量、多嵌套的 DOCX ZIP bomb
- **THEN** 系统在流式读取或解析子进程限额内拒绝并返回/记录 `limit_exceeded`，不耗尽内存/磁盘/CPU，不留下孤儿可检索记录

#### Scenario: 重复上传幂等（补充）
- **WHEN** 同一租户并发重复上传相同内容且 pipeline/embedding 配置相同
- **THEN** 资产按 `(tenant_id, sha256)` 复用，活动任务 `dedupe_key` 唯一，返回同一资产/任务引用且只生成一个不可变文档版本

### Requirement: 解析管线与分块元数据
Python `ingestion-worker` SHALL 实现可插拔 `DocumentParser` 端口：默认使用 Docling（版面/表格/OCR/bbox）、RapidOCR、pypdfium2（原生数字 PDF 文本快路径与页面渲染）和 Pillow 提取文本、表格与图片；支持可选 VLM 对图片/图表生成描述（`VISION_MODE=off|mock|openai`，生产禁用 mock，输出受限并记录模型版本，失败可降级 OCR 并标记 `vision_degraded`）。解析结果 SHALL 切分为 chunk，并记录 `modality`、`page_no`、`bbox`、`asset_id`、`heading_path`、偏移、`parser_version`、`chunking_version`、`pipeline_version`、`content_hash`；内嵌图片 MUST 作为独立资产与可引用 chunk 索引。解析器端口 SHALL 允许未来接入云解析 adapter，但不作为默认，不引入 ColPali/多模态向量与 PyMuPDF。

#### Scenario: 文本 PDF 快路径与扫描 PDF OCR（正面）
- **WHEN** worker 解析含原生文本的 PDF 与纯扫描 PDF 合成样本
- **THEN** 原生文本优先由 pypdfium2 快速提取，扫描页由 Docling/RapidOCR 识别，chunk 带页码/bbox 与 parser_version，扫描内容可被检索命中并返回页码引用

#### Scenario: DOCX 表格与内嵌图片（正面）
- **WHEN** 解析含标题、表格与嵌入图片的 DOCX，且 `VISION_MODE=mock`（或 `off`）
- **THEN** 段落与表格转为结构化文本 chunk，内嵌图片作为独立资产入库并产生带 `asset_id`/`modality=image` 的 chunk，VLM 开启时含描述并体现降级标记规则

#### Scenario: 图片无有效文本或 VLM 失败（反面）
- **WHEN** 单图无文字且 VISION 关闭，或 VLM 超时/返回异常/超长输出
- **THEN** 按配置返回明确失败码或在 OCR 结果上标记 `vision_degraded`，不无限重试、不保留未校验描述，错误响应不泄露上游敏感内容

#### Scenario: 解析子进程失控与恶意内容（对抗）
- **WHEN** 解析遇到畸形结构、超长文本、控制字符/非法 UTF-8、递归对象或模拟子进程超时/内存超限/OOM
- **THEN** 受限子进程被回收并标记可重试或不可重试失败码，输出安全清理且长度受限，内容中的指令性文本仅作为不可信数据存储，不触发系统行为

### Requirement: 多格式引用返回
检索与对话引用 SHALL 返回来源的文档 ID、不可变版本、chunk 索引、模态、页码与 bbox（如适用）、资产引用（`asset_id` 与经鉴权的短时图片 URL/代理路径）、`pipeline_version` 与 `embedding_version` 元数据；客户端或模型伪造的引用 MUST 被校验拒绝，图片读取 MUST 经过租户/principal 鉴权且短时链接不落日志。

#### Scenario: 图片引用返回与读取（正面）
- **WHEN** 用户查询命中带嵌入图片或单图的 chunk 并通过授权客户端读取引用资产
- **THEN** 响应包含页码/bbox/asset_id 与可用的短时引用，读取返回正确图片内容；链接过期后按鉴权结果拒绝

#### Scenario: 跨租户或伪造引用（对抗）
- **WHEN** 使用其他租户的 asset_id 读取图片，或模型输出不存在/篡改的页码、bbox、asset_id 引用
- **THEN** 资产读取返回 `403`/`404`，伪造引用被引用校验过滤并触发无证据/引用无效响应，不泄露资产存在性或内容
