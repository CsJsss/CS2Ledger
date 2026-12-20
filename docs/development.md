# 开发指南

环境配置、构建和测试命令见 [README 快速开始](../README.md#快速开始)，分支和提交流程见[贡献指南](../README.md#贡献指南)。

## 提交信息与 PR 标题

提交信息首行和 PR 标题遵循 [Conventional Commits](https://www.conventionalcommits.org/)。使用 `<type>(<scope>): <description>`，涉及整个项目时可省略范围和括号。

- 类型与 [lefthook.yml](../lefthook.yml) 保持一致，可选 `feat`、`fix`、`refactor`、`chore`、`docs`、`test`、`ci`、`style`。
- 范围填写受影响的模块。描述用简短的祈使句概括改动，PR 标题概括整个分支的变更。

示例

- `fix(lease): restore rental valuations and clarify YouPin listing errors`
- `docs: update the development guide`
