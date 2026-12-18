# 语言规范（代码标注与提交信息）

本文件规定仓库内代码标注、注释与提交信息的语言标准；与 [naming-conventions.md](naming-conventions.md) 配合使用。

## 1. 必须使用英文

以下内容必须全部使用英文，不得混入中文：

- 代码注释（单行、多行、块注释）与 TODO/FIXME/NOTE 等标注
- 函数、类、模块的 docstring / 文档注释
- 提交信息（commit message）：标题与正文，使用 Conventional Commits（`feat:`、`fix:`、`chore:` 等）
- 测试名称、测试注释与失败说明
- SQL、migration、Shell 脚本、Dockerfile、配置文件的注释
- 日志事件名、字段名与错误码（与 `docs/contracts.md` / `contracts/*.json` 一致）

## 2. 保持中文

以下内容继续使用中文（zh-CN），不因本规范改动：

- 项目文档（`README.md`、`docs/`、OpenSpec 规格与设计文档）
- 面向用户的回复与说明

## 3. 原因

- 代码与提交历史面向跨语言、跨工具链；英文注释与提交信息便于检索、审查与协作。
- 英文提交信息与 Conventional Commits 一致，便于生成变更记录与发布说明。
