# 提交规范

- Git 提交标题和正文使用中文，可保留必要的技术名称、标识符和命令。

# 本地构建

- 修改会影响桃酥运行的代码或资源后，主动运行 `./scripts/deploy/reload-macos.sh` 重新构建并加载本机已安装的输入法，确认结果后再汇报。未安装时运行 `./scripts/build/build-macos.sh` 验证构建。仅修改文档时无需重建。

# 代码规范

- 能用 TAB 缩进的，就用 TAB 缩进，不要用 SPACE
