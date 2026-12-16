#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
./scripts/build-macos.sh
destination="$HOME/Library/Input Methods/桃酥.app"
legacy="$HOME/Library/Input Methods/Wubi.app"
if [ -e "$destination" ] || [ -e "$legacy" ]; then
	echo '输入法已安装，请运行 ./scripts/reload-macos.sh 更新并迁移包名。' >&2
	exit 1
fi
mkdir -p "$HOME/Library/Input Methods"
ditto "build/桃酥.app" "$destination"
echo '安装完成。请注销并重新登录，然后在系统设置 → 键盘 → 文本输入 → 编辑 → + → 简体中文中添加「桃酥」。'
