# 迭代路线：从单轮对话到可上线的 Agent（I1–I4、I5–I8 与 I7.5）

每个迭代按 2–5 次会话（每次 1–2 小时）估算。切分依据是**可运行的交付物**，不是天数。I1–I4 打基础，I5 起按企业级核心链路交付，每阶段有 OpenSpec 规格、分层/错误/环境/测试/文档要求与测试报告。

> **当前状态**：I1–I4 的旧实现与历史文档已删除，仅保存在 git tag `i4-gateway`；工作区只有文档、契约、OpenSpec 规格与脚手架，代码需要手写。技术栈基线见 [ADR 0000](adr/0000-tech-stack.md)，数据库设计基线见 [database.md](database.md)。

- **项目定位**：Cairn 是电商 Agent 中台，采用**核心先行 + I8 后扩展多 Agent 中台 + 参考应用验证**路线。I5–I8（含 I7.5）只交付通用平台核心；业务数据不进入中台核心库，参考应用（商品发布审核闭环、经营分析、客服售后）通过提示词/业务规则、工具适配、知识内容与最小演示入口薄接入，不作为独立业务后端，也不扩大当前核心交付与 DoD。详见 [docs/reference-apps.md](reference-apps.md)。
- **全局总纲（必读）**：[docs/architecture.md](architecture.md) —— 完整 Agent 核心能力表、中台边界与扩展点、硬约束（核心链路完整不可裁剪、每环先核心最小版再扩展）、分层/错误治理、环境矩阵、文档与测试报告标准、数据演练矩阵、后置扩展清单。
- **技术栈与许可**：[docs/adr/0000-tech-stack.md](adr/0000-tech-stack.md)；**数据库设计**：[docs/database.md](database.md)。
- **契约事实来源**：[docs/contracts.md](contracts.md) 与 `contracts/*.json`。
- **规格管理**：I5 起使用 OpenSpec（`openspec/changes/<change-id>/`），流程见 README。
- **每阶段规格**：
  - I5 `add-tool-core`：`openspec/changes/add-tool-core/`
  - I6 `add-core-loop-closure`：`openspec/changes/add-core-loop-closure/`
  - I7 `add-minimal-rag`：`openspec/changes/add-minimal-rag/`
  - I7.5 `add-multiformat-rag`：`openspec/changes/add-multiformat-rag/`
  - I8 `add-long-task-deploy`：`openspec/changes/add-long-task-deploy/`
- **固定节奏**：见 `README.md` 的“每阶段固定流程”。每轮结束打 tag：`i1-hello`、`i2-chat`、`i3-tools`、`i4-gateway`、`i5-tool-core`、`i6-core-loop`、`i7-rag`、`i7-5-multiformat-rag`、`i8-deploy`。
- **每轮完成定义（I5 起）**：核心功能可运行；正面/反面/对抗/补充测试通过；按 `docs/testing.md` 标准产出 `docs/test-reports/YYYY-MM-DD-<change-id>.md`；契约/文档/runbook 同步；`make check` 通过（lint、架构检查、测试、race、e2e、docs-check）；能演示失败场景；准备讲解要点。文档和 `make docs-check` 在对应 change 实施时落地。

---

## I1 单轮对话 CLI（2–3 次）（历史实现已删除，待手写）

- **Python 新点**：变量与类型、dict/list、f-string、函数、`if __name__ == "__main__"`、异常、uv/pyproject、httpx POST、`.env`
- **Agent 概念**：一次 chat completions 调用；messages 数组的形状；token 与成本
- **历史交付物（已删除，见 tag `i4-gateway`）**：`python/scripts/01_hello.py`
- **验收**：`make i1 Q="..."` 打印模型回答；key 只从 `.env` 读；错误提示可操作；mock 可跑通
- **Go 对照**：`uv` ≈ `go mod`；`Settings` ≈ 带校验的 Config struct

## I2 多轮 + 流式（2–3 次）（历史实现已删除，待手写）

- **Python 新点**：循环、列表追加、生成器 `yield`、`with`、argparse、pydantic 配置
- **Agent 概念**：对话历史、SSE `data:` 解析、流式输出、按 token 裁剪历史
- **历史交付物（已删除，见 tag `i4-gateway`）**：`python/scripts/02_chat.py` REPL
- **验收**：多轮记忆、首 token 明显更早、Ctrl-C 干净退出
- **Go 对照**：`yield` ≈ channel 生产者；`with` ≈ `defer`

## I3 手写工具循环（3–4 次，核心）（历史实现已删除，待手写）

- **Python 新点**：关键字参数/`**kwargs`、dict schema、装饰器、异常→tool_result、JSON 往返
- **Agent 概念**：function calling、`while` 控制循环、工具结果回填、工具报错让模型自我纠正
- **历史交付物（已删除，见 tag `i4-gateway`）**：`python/scripts/03_tool_agent.py`（计算器、`read_file`、HTTP GET）
- **验收**：多步任务跑完；工具抛错不崩；每轮 messages 可 trace
- **Go 对照**：工具分发 ≈ `map[string]func`；tool schema ≈ 接口约定

## I4 打成服务 + Go 外壳（3–4 次）（历史实现已删除，待手写）

- **Python 新点**：FastAPI 最小服务、async/await 入门、SSE 响应
- **Go 新点**：SSE（Gin + 底层 `net/http` Flusher）、`context` 取消、超时、request id
- **历史交付物（已删除，见 tag `i4-gateway`）**：Python agent 服务 + `go/gateway`；目标结构为 `go/cmd/gateway` + `go/internal/platform` + `go/internal/modules` + `go/internal/apps/gateway` + Python 分层（目录唯一口径见 [architecture.md](architecture.md) §7.2）
- **契约**：`POST /v1/chat`，SSE `delta/tool_call/done/error`，请求头 `X-Request-Id`
- **验收**：断开取消传播、Go 超时生效、同一 request id 串起两侧日志
- **分工确认**：Go 拥有连接、鉴权、取消；Python 拥有循环与模型调用

## I5 工具核心与工程基线 —— `add-tool-core`

> 目标：把“工具调用”做成可控、可测、可运维的核心服务，并按企业级分层从零实现基线（旧 I1–I4 实现已删除，仅冻结契约）。

- **核心能力**：
  - Python 工具并发（`asyncio.gather` + semaphore）、每轮/总调用上限、单工具超时、部分失败隔离、有限重试（瞬时错误、复用幂等键、4xx 不重试）、结果截断与不可信标记、循环保护与取消传播
  - Go `toolservice`：`POST /v1/tools/{name}` 白名单（calculator / 受限 read_file / SSRF 防护 http_get / search_docs）、参数校验、幂等/冲突/并发上限、超时与限流、PostgreSQL 17 + golang-migrate migration/事务/参数化 SQL、审计
  - 技术栈基线：PostgreSQL 17 自定义镜像（pgvector + `pg_textsearch` + 中文分词）+ GORM v2（唯一业务 SQL/事务 API，pgx 仅平台驱动/连接池细节）+ golang-migrate、Viper 显式配置、Python pydantic-settings，详见 [ADR 0000](adr/0000-tech-stack.md) 与 [database.md](database.md)
  - 分层重构：Go `cmd/` + `internal/platform|modules|apps` + `migrations/`；Python `api/services/domain/infrastructure`；依赖方向与架构检查（import 边界）
  - 统一错误码/envelope（`contracts/error-codes.json` + 契约测试）、结构化日志与脱敏、`/health` + `/ready`、请求大小/deadline/优雅退出、`APP_ENV` 环境分层与 prod 安全闸门、非 root 多阶段 Dockerfile + 最小 compose、`make check`
  - 最小文档体系落地（`docs/README.md`、architecture/development/environment/database 扩展/operations/security/testing、ADR、runbooks、测试报告模板）
- **交付物**：并发工具编排 + Go toolservice + 分层基线 + 首份测试报告 `docs/test-reports/YYYY-MM-DD-add-tool-core.md`
- **重点验收**：并发总耗时 ≈ 最慢工具；超时/部分失败/重试/限流/幂等；路径穿越与 SSRF 对抗测试；prod 拒绝 mock；`make check`、`go test -race`、mock e2e、备份/迁移演练
- **讲解要点**：Python 并发与 Go 并发模型对比；幂等键与唯一约束；SSRF/路径穿越防御；分层依赖规则；统一错误契约与跨语言测试
- **Go 对照**：`asyncio.gather` ≈ `errgroup`；`wait_for` ≈ `context.WithTimeout`；`Protocol` 端口 ≈ Go 消费方接口
- **后置扩展**：熔断、分布式限流、MCP/插件、真实业务库接入

## I6 核心闭环：状态 · 护栏 · 审批 · 流式可靠性 · 观测评测 —— `add-core-loop-closure`

> 目标：让对话成为可恢复、可审计、有边界、可证明正确的完整闭环。

- **核心能力**：
  - 会话状态：Go 网关 PostgreSQL 17 拥有 session/message/event/approval/audit/idempotency（独立数据库与迁移目录），Python 不直连 DB；会话回合锁、单调 `seq`、消息状态机 `streaming/done/cancelled/error`、请求幂等、取消落库、重启恢复
  - 上下文与护栏：token 估算/裁剪/摘要、context 预算、token/费用统计与上限、外部 system prompt、结构化输出/工具参数校验、畸形输出处理、Prompt 注入隔离
  - 人在回路：工具审批策略、`approval_required`、审批持久化/一次性/过期/归属/token 校验、批准续跑与拒绝回填、篡改参数防护、审计
  - 流式可靠性：heartbeat、空闲超时、终态唯一与 flush、上游截断/乱序检测、断开取消传播、流开始后不重试
  - 观测/评测/身份：principal 透传与内部令牌、PII/密钥脱敏与输出检查、req_id 全链路 trace、`/metrics` 低基数指标、固定评测用例与 `make eval`
- **交付物**：有状态会话与审批 API、护栏/预算/评测、runbook（崩溃恢复、幂等重放）、测试报告 `docs/test-reports/YYYY-MM-DD-add-core-loop-closure.md`
- **重点验收**：同会话并发 409；断开/超时落库；审批批准/拒绝/过期/越权/双决策并发；心跳与截断；注入与脱敏扫描；`make eval` 确定性与失败检出；备份恢复演练
- **讲解要点**：消息生命周期与幂等/顺序设计；审批状态机 CAS；SSE 单 writer 与心跳；预算与护栏分层；评测如何防回归；脱敏为何不是简单正则就完事
- **后置扩展**：Redis session、多级审批/策略引擎、LLM 摘要服务化、LLM-as-judge、OTel/Langfuse

## I7 最小 RAG（PostgreSQL 17 + pgvector）—— `add-minimal-rag`

> 目标：知识可上传、可更新、可删除、可重建、可引用、可拒答，数据生命周期、版本回退与故障降级完整。

- **核心能力**：
  - Go `ragservice` 拥有 PostgreSQL 17 + pgvector schema/golang-migrate/写入/KNN 查询（统一经 GORM 模型与同事务参数化 Raw SQL）；Python 负责 markdown 切分、embedding 编排（默认确定性 mock，真实默认 BGE-M3 1024 维、超时重试、维度校验）、阈值/拒答、context 预算、引用组装与校验，不直连数据库
  - 数据生命周期：上传/更新（事务替换）/删除/列表/全量重建索引、幂等 hash、不可变 `rag_document_versions` 与活动版本指针、独立向量代际表/归档、局部+整体更新与回退基线、来源元数据、租户过滤（详见 [database.md](database.md)）
  - 检索与安全：余弦相似度、top_k/阈值、无证据拒答、引用防伪造、文档注入隔离（不可信标记）、`use_rag` 与 `search_knowledge` 对话集成
  - 韧性：embedding/DB 不可用与超时、4xx 不重试、维度不匹配/NaN 向量拒绝、模型/索引版本漂移 stale 检测、混合版本拒绝、空索引 vs 故障区分、备份恢复与索引重建演练
  - 工程：PostgreSQL 17 自定义 compose 服务与 healthcheck、`make test-rag`、ADR、runbooks、测试报告
- **交付物**：ragservice + Python RAG 服务 + 合成文档带引用问答 + 测试报告 `docs/test-reports/YYYY-MM-DD-add-minimal-rag.md`
- **重点验收**：上传→检索→引用→拒答；更新/删除后检索变化；版本回退/旧代际隔离；跨租户/RAG 注入/SQL 注入对抗；DB 停机降级与恢复；维度不匹配拒绝；备份恢复后检索一致；`make test-rag`
- **讲解要点**：为什么 Python 不直连数据库；pgvector 索引与距离；文档/向量版本与回退；阈值/拒答与引用校验；切分与 context 预算；embedding 维度/模型漂移治理；RAG 注入面与租户隔离
- **后置扩展**：多格式解析、混合检索、rerank、R2 资产、异步任务与完整增量索引见 I7.5 `add-multiformat-rag`；外部向量库、完整多租户 RBAC 另立 change

## I7.5 多格式与混合检索 RAG —— `add-multiformat-rag`

> 目标：在最小 RAG 上补齐 PDF/DOCX/图片解析、真 BM25 混合检索、R2 资产、异步任务与向量代际回滚；排在 I7 之后、I8 之前。

- **核心能力**：
  - 解析：PDF（文本/扫描）、DOCX、PNG/JPG/WEBP 单图与文档内嵌图片；Docling（版面/表格/OCR/bbox）+ pypdfium2（原生数字 PDF 快路径与页面渲染）+ RapidOCR + 可选 VLM 描述（`VISION_MODE=off|mock|openai`）；不解析旧 `.doc`/PPTX/XLSX；parser 端口预留云 adapter
  - 检索：Go `ragservice` 执行 `pg_textsearch` BM25 + pgvector HNSW 两路 CTE 召回（租户/状态过滤前置、RRF k=60、候选约 `top_k×5`），Python 调用 reranker（Infinity `bge-reranker-v2-m3`）并做阈值/拒答/引用；reranker 超时/失败回退 RRF；中文分词用合成评测锁定
  - 存储/异步：原文件与图片直接写 Cloudflare R2（`aws-sdk-go-v2`、内容寻址、租户隔离、私有桶、Go 鉴权代理/短时 URL）；PostgreSQL 任务表 + `FOR UPDATE SKIP LOCKED` 租约与重试/死信；Python 无状态幂等 worker；上传返回 `202 + job_id`
  - 版本：`rag_embedding_versions`、独立代际表/分区与归档表、整体影子重建与局部文档更新并存、切换门禁、保留活动+1 旧代际、回退与 GC；不同模型/维度/预处理向量禁止混用
  - 模型：Infinity 单容器提供 BGE-M3 embedding（1024 维）与 rerank；固定 revision/digest 与 LICENSE/NOTICE；mock 为默认测试实现
  - 工程：自定义 PostgreSQL 17 镜像（pgvector + `pg_textsearch` + 中文分词）、`EXPLAIN (ANALYZE, BUFFERS)` 索引命中与过滤饥饿测试、观测/告警、回退/恢复演练、评测集与 Langfuse 概念映射记录
- **交付物**：多格式解析 worker + 混合检索/重排 + R2 上传/GC + 版本切换/回退 + 测试报告 `docs/test-reports/YYYY-MM-DD-add-multiformat-rag.md`
- **重点验收**：四种格式与损坏/超限文件；BM25+向量 RRF/过滤/降级；图片引用返回；任务并发租约/重试/恢复；影子重建/局部更新并发/切换门禁/回退/旧代 GC；跨代混合拒绝；SQL/注入/文件安全；`make test-rag`
- **讲解要点**：真 BM25 与 `ts_rank` 的区别；混合检索/RRF/重排降级；向量代际与影子重建回滚；R2 单写者与任务租约；内容寻址与 GC
- **后置扩展**：PPTX/XLSX、旧 `.doc`、ColPali/多模态向量、云解析默认化、外部向量库、按租户活动指针、Langfuse/OTel 平台化

## I8 长任务与部署上线 —— `add-long-task-deploy`

> 目标：长耗时工作离开连接也能可靠完成，系统可重复部署、可回滚、可恢复、可演练。

- **核心能力**：
  - 长任务：Go 网关 PostgreSQL 17 任务与事件表、幂等提交、worker 池/租约/心跳、重试分类与指数退避、取消传播、进度 SSE 重放/续订、启动/崩溃恢复、后台任务权限边界（禁审批/副作用工具）
  - 部署：生产多阶段非 root 镜像、版本注入与 `/health`、不可变镜像标签、全栈 compose（mock/Python/gateway/toolservice/ragservice/PostgreSQL 17 自定义镜像/Infinity models profile/ingestion worker）+ prod-like overlay、healthcheck/依赖顺序/卷/内部网络
  - 发布治理：`/v1` 兼容、契约回归阻断破坏、migration 前置备份、expand-contract 回滚顺序；prod 安全闸门脚本 `make prod-gate`
  - 演练：杀容器数据保留、任务中断恢复/幂等重放、全栈备份恢复、依赖故障降级恢复、seed/reset 拒绝 prod、全链路 e2e；runbook 演练日期与汇总报告
- **交付物**：任务 API/SSE + 全栈 compose + 闸门/备份/演练脚本 + 阶段测试报告 + 全链路回归与演练汇总报告
- **重点验收**：任务幂等/重试/取消/崩溃恢复不双跑不重复副作用；SSE 重放不丢不重；`make up` 就绪与依赖失败不假就绪；prod 闸门正负场景；备份恢复/杀容器演练；`make check`、`make prod-gate`
- **讲解要点**：任务状态机与租约/CAS；幂等键如何防重复副作用；PostgreSQL 任务表与租约的边界/分布式演进；expand-contract 回滚；生产闸门与演练闭环
- **后置扩展**：分布式队列/多实例 worker、K8s/Helm、Secret Manager、定时备份/PITR、云 CI/镜像仓库、监控平台、灰度发布、多地域灾备

---

## 核心完成之后

核心链路完成后，按后续需求选 2 个方向深挖（如 RAG 检索质量/评测或分布式任务/可观测）。每项扩展单独创建一个 OpenSpec change（`proposal.md` + delta `specs/` + `design.md` + `tasks.md`），实现验证后 `openspec archive`，原有核心验收测试必须继续通过。扩展清单见 `docs/architecture.md`。
