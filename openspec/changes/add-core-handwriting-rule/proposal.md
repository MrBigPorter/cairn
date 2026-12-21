# Proposal: 核心手写与细节代写分工

## Why

项目是面向完整链路理解的作品与实践载体：只由 AI 实现全部代码，难以保证人能独立画出、讲清并修改核心链路；只由人写全部代码，又会把时间耗在配置、DTO、样板与测试脚手架上。需要一条明确、可执行、可检查的分工规则。

## What Changes

- 在 `docs/standards/development-loop.md` 固化「核心手写、细节代写」规则：每个 change 必须在 `design.md` / `tasks.md` 标注 `[人写]` 核心与 `[AI写]` 细节，并经人确认后才进入实现。
- 明确默认核心范围（主链路控制循环/状态机/事务边界、安全关键路径、RAG 核心检索路径）与细节范围（配置、装配、DTO/路由、样板映射、测试替身、脚本与文档）。
- 明确 AI 对 `[人写]` 任务的边界：可出设计、接口、测试用例、验收标准与评审意见，未经人明确改标不得直接生成或改写核心实现；人写完后由 AI 补齐细节、测试与文档。
- 在 `CLAUDE.md` 增加对应红线并登记本 change。

## Capabilities

纯流程/文档规范变更，无运行时行为与主 spec 变化（`skip_specs: true`）。

## Non-Goals

- 不修改任何 `.go` / `.py` 实现代码或既有测试。
- 不改变完成定义、测试标准与独立评审要求。
- 不预先把未来所有任务逐条标好人写/AI 写；由各 change 开工前标注并由人确认。

## Impact

- `docs/standards/development-loop.md`
- `CLAUDE.md`
- `docs/changes/README.md`
- `openspec/changes/add-core-handwriting-rule/`
