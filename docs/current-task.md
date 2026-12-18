# 当前任务

> 更新时间：2026-12-19（技术栈收口与规格同步完成）
> 本文件只记录“现在做到哪、下一步做什么”；详细规格以 OpenSpec change 为准，不在此复述。

## 当前阶段

- **迭代**：I5
- **OpenSpec change**：`add-tool-core`
- **规格入口**：[openspec/changes/add-tool-core/tasks.md](../openspec/changes/add-tool-core/tasks.md)
- **设计入口**：[openspec/changes/add-tool-core/design.md](../openspec/changes/add-tool-core/design.md)
- **状态**：⬜ 待开始（尚未实现任何实现代码）

## 当前任务

按 `add-tool-core` 的分层设计与已同步的技术栈基线，从零手写运行时基线与工具核心：

1. 先读 [docs/architecture.md](architecture.md) 的分层/错误/环境规范、[docs/contracts.md](contracts.md) 的 I4 冻结契约、[ADR 0000](adr/0000-tech-stack.md) 与 [database.md](database.md) 的数据/迁移/索引基线。
2. `tasks.md` 1.0（规范与结构归一化）与技术栈收口/规格同步已完成；从 1.1 开始：建立 I4 契约回归基线，创建目标目录，实现 Go `internal/platform` 与 Python `domain/infrastructure` 基础，并按 tasks 纳入 PostgreSQL 17 自定义镜像、GORM/pgx/golang-migrate、Viper/pydantic-settings、`.golangci.yml` 与 `.env.example` 基线。
3. 每完成一项：勾选 `tasks.md` 对应条目，运行对应测试，并更新本文件“最近完成 / 下一步”。
4. 阶段完成后：产出 `docs/test-reports/YYYY-MM-DD-add-tool-core.md`，通过 `make check` 与 `openspec validate add-tool-core --strict`，再执行 `openspec archive add-tool-core`。

## 下一步

- [x] 完成 `tasks.md` 1.0：仓库规范与结构归一化（`docs/README.md` 权威表、测试标准合并、`go/go.mod` 迁移、根工程文件、`make docs-check`/`validate-spec`）
- [x] 完成技术栈收口与规格同步：建立 `docs/adr/0000-tech-stack.md`、`docs/database.md` 初版基线；四个现有 change 全量切到 PostgreSQL 17/GORM/pgx/golang-migrate/Viper 与 BGE-M3 1024 维；新增 I7.5 `add-multiformat-rag` 规格（多格式/混合检索/R2/异步任务/向量代际回滚）
- [ ] 阅读 `add-tool-core` 的 `design.md`、`proposal.md` 与 specs
- [ ] 开始 `tasks.md` 1.1：建立 I4 契约回归基线
- [ ] 开始 `tasks.md` 1.2：创建 Go/Python 目标分层目录

## 最近完成

- 2026-12-19：完成技术栈收口与规格同步：新增 `docs/adr/0000-tech-stack.md` 与 `docs/database.md` 初版基线；四个现有 change（`add-tool-core`、`add-core-loop-closure`、`add-minimal-rag`、`add-long-task-deploy`）从嵌入式单机库/裸驱动切换到 PostgreSQL 17 + GORM/pgx + golang-migrate、Viper/pydantic-settings，`add-minimal-rag` 改用 BGE-M3 1024 维与版本化向量代际/回退；新增 I7.5 `add-multiformat-rag`（PDF/DOCX/图片、Docling/RapidOCR、`pg_textsearch` BM25 + pgvector 混合检索/RRF/rerank、R2、任务表租约、embeddings 代际影子重建/回滚）；更新 `python/pyproject.toml`、`.golangci.yml`、`.env.example` 与 `Makefile`。
- 2026-12-19：完成仓库规范与结构归一化（task 1.0）：测试标准合并为 `docs/standards/testing-standards.md`、建立 `docs/README.md` 权威来源表、去重 CLAUDE/README/architecture/openspec config、Go 模块迁至 `go/go.mod`（`github.com/MrBigPorter/cairn/go`）、补齐 `.editorconfig`/`.gitattributes`/`.gitignore`/`Makefile` 与 `scripts/docs/check-docs.sh`。
- 2026-12-19：删除 I1–I4 旧实现、旧测试、旧脚本与历史文档（保留在 git tag `i4-gateway`）；仓库现为文档/契约/OpenSpec 规格/脚手架基线。

## 已知状态与约束

- 当前工作区没有任何业务实现代码，只有空包标记 `python/src/cairn/__init__.py`。
- 旧实现仅可通过 git 历史或 tag `i4-gateway` 查阅，不作为新代码基线。
- 服务名与文件命名遵守 [docs/standards/naming-conventions.md](standards/naming-conventions.md)。
- 技术栈以 [docs/adr/0000-tech-stack.md](adr/0000-tech-stack.md) 为唯一基线；数据库设计以 [docs/database.md](database.md) 为基线（初版已建立，I5 起扩展）。
- I5 未完成前，`docs/development.md`、`docs/environment.md`、`docs/operations.md`、`docs/security.md`、`docs/testing.md`、其余 ADR、runbooks 与 `docs/test-reports/` 仍待随实现落地；`docs/database.md` 与 `docs/adr/0000-tech-stack.md` 已先建立初版。
