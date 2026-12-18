## ADDED Requirements

### Requirement: Cloudflare R2 单一资产存储
系统 SHALL 使用 Cloudflare R2（S3 API，Go 侧锁定 `aws-sdk-go-v2` 单一实现）存储原始文件与提取图片，不提供本地文件系统实现或 `ASSET_STORE` 多后端开关；对象键 MUST 按租户隔离且内容寻址（包含 `tenant_id` 与 sha256），桶 MUST 为私有且禁止公共读；只有 Go `ragservice` 持有 R2 凭证（环境变量注入、支持轮换、不入日志/镜像/响应），Python 进程 MUST NOT 持有 R2 凭证；元数据、sha256、大小、MIME、引用计数与 tombstone SHALL 存于 `cairn_ragservice` PostgreSQL 并以 `tenant_id` 前缀索引；测试 MUST 使用同一 R2 客户端代码指向内存 fake/S3 兼容 endpoint，不依赖真实 Cloudflare 账号。

#### Scenario: 上传写入 R2 并记录元数据（正面）
- **WHEN** 合法文件经 Go 鉴权流式上传代理通过后写入对象存储
- **THEN** 对象键为租户隔离的内容寻址键，PostgreSQL 写入唯一 `(tenant_id, sha256)` 资产与文档/版本引用记录，桶保持私有，生产配置缺失凭证时启动失败

#### Scenario: 缺少凭证或错误配置（反面）
- **WHEN** `APP_ENV=prod` 缺失任意 `R2_*` 必填项，或开发环境误用 fake endpoint
- **THEN** 服务 fail-fast 启动失败；生产禁止 fake/mock endpoint，错误信息不含密钥值

#### Scenario: 对象键与路径注入（对抗）
- **WHEN** 上传原始文件名包含 `../`、控制字符、超长名称或跨租户标识，或客户端尝试指定对象键/桶名
- **THEN** 对象键只由系统按 tenant + sha256 生成，原始文件名安全化仅作元数据，客户端输入不能改变桶/前缀/租户隔离

### Requirement: 流式上传代理与资产读取
Go ragservice SHALL 提供默认流式上传代理（经网关认证、租户与请求体上限约束），边读边计算 sha256、嗅探 MIME 并限制大小，不将整文件无界缓存在内存；成功写入 R2 与元数据/任务后返回 `202` + 任务标识；预签名直传明确后置。资产读取 SHALL 默认经 Go 鉴权代理或短时签名 URL（有效期短、不写日志、不可跨租户），任何读取 MUST 校验 principal/tenant 归属。

#### Scenario: 流式代理上传成功（正面）
- **WHEN** 客户端携带合法令牌与 multipart 文件上传支持格式
- **THEN** Go 限长流式接收并计算 sha256、写入 R2、创建资产/文档版本/任务后返回 `202 + job_id`；超过大小上限时中途终止且无残留对象/记录

#### Scenario: 越权读取或过期链接（反面）
- **WHEN** 不同租户/未认证用户请求资产读取或短时链接，或链接超过有效期
- **THEN** 返回 `401`/`403`/`404`（不泄露对象是否存在）或签名失效，不返回桶地址/内部对象键/凭证

#### Scenario: 客户端篡改上传字段（对抗）
- **WHEN** 客户端伪造 MIME、Content-Length、sha256、tenant 头或 multipart 边界异常
- **THEN** 服务端重新嗅探并校验实际内容与限额，忽略伪造归属头，拒绝畸形请求且不产生跨租户引用

### Requirement: 引用计数、删除与一致性核对
系统 SHALL 在文档/版本替换或删除时先写 tombstone 使相关 chunk 不可检索，再根据资产引用关系与引用计数延迟执行 R2 删除与元数据清理；同一内容被多个版本/文档引用时 MUST NOT 提前删除 blob；清理失败 SHALL 可重试并写审计；系统 SHALL 提供一致性核对任务/脚本报告并修复 R2 孤儿对象、缺失对象与引用计数偏差，写审计事件；删除后生成的新引用/检索 MUST NOT 返回已删除内容。

#### Scenario: 共享资产删除与 GC（正面）
- **WHEN** 两个文档版本引用同一租户内相同 sha256 资产，删除其中一个版本后等待 GC，再删除最后一个引用
- **THEN** 第一次删除只移除引用并保持资产可读，最后一次删除后对象被清理，审计记录完整且其他租户相同内容不受影响

#### Scenario: 清理失败与重试（异常故障）
- **WHEN** GC 过程中 R2 临时失败或数据库瞬态错误、进程被杀
- **THEN** tombstone 与待清理状态保留，重试后完成且不重复删除有效引用，失败指标与安全日志可观测

#### Scenario: 孤儿对象与缺失对象修复（补充）
- **WHEN** 故障注入造成 R2 存在无 DB 引用对象，或 DB 引用指向已不存在对象
- **THEN** 核对任务分别报告孤儿与缺失、按策略清理孤儿/标记缺失资产并写审计，受影响的检索引用返回明确错误而非悬空链接
