#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
./scripts/build/build-macos.sh
destination="$HOME/Library/Input Methods/桃酥.app"
if [ -e "$destination" ]; then
	echo '输入法已安装，请运行 ./scripts/deploy/reload-macos.sh 更新。' >&2
	exit 1
fi
mkdir -p "$HOME/Library/Input Methods"
ditto "build/桃酥.app" "$destination"
echo '安装完成。请注销并重新登录，然后在系统设置 → 键盘 → 文本输入 → 编辑 → + → 简体中文中添加「桃酥」。'
