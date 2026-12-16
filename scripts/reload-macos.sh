#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
destination="$HOME/Library/Input Methods/桃酥.app"
legacy="$HOME/Library/Input Methods/Wubi.app"
installed="$destination"
if [ ! -d "$installed" ] && [ -d "$legacy" ]; then
	installed="$legacy"
fi
if [ ! -d "$installed" ]; then
	echo '请先运行 ./scripts/install-macos.sh 安装并在系统设置添加「桃酥」。' >&2
	exit 1
fi
for existing in "$destination" "$legacy"; do
	if [ -e "$existing" ]; then
		identifier=$(/usr/libexec/PlistBuddy -c 'Print CFBundleIdentifier' "$existing/Contents/Info.plist")
		if [ "$identifier" != 'com.movsb.inputmethod.Wubi' ]; then
			echo "包标识不匹配，停止替换：$existing" >&2
			exit 1
		fi
	fi
done
# InputMethodKit launches the menu command without the shell's Homebrew PATH.
if ! command -v go >/dev/null 2>&1; then
	export PATH="$PATH:/opt/homebrew/bin:/usr/local/bin"
fi
if ! command -v go >/dev/null 2>&1; then
	echo '找不到 Go。请安装 Go 后重新构建并加载桃酥。' >&2
	exit 1
fi
# Build and verify the complete replacement before interrupting the active IME.
./scripts/build-macos.sh
xcrun swiftc -module-cache-path "$PWD/build/module-cache" \
	macos/ProcessLifecycle.swift scripts/input-source.swift -o build/input-source
staging=$(mktemp -d "$HOME/Library/Input Methods/.Taosu-update.XXXXXX")
trap 'rm -rf "$staging"' EXIT
ditto "build/桃酥.app" "$staging/桃酥.app"
codesign --verify --strict "$staging/桃酥.app"
original=$(./build/input-source current)
backup="$staging/previous.app"
legacy_backup="$staging/legacy.app"

recover() {
	status=$?
	trap - ERR
	set +e
	if [ -d "$backup" ]; then
		./build/input-source stop >/dev/null 2>&1
		if [ -e "$destination" ]; then
			if ! mv "$destination" "$staging/failed.app"; then
				trap - EXIT
				echo "无法移开失败的新版本，旧版本保留在：$backup" >&2
				exit "$status"
			fi
		fi
		if ! mv "$backup" "$installed"; then
			trap - EXIT
			echo "无法自动恢复，旧版本保留在：$backup" >&2
			exit "$status"
		fi
	fi
	if [ -d "$legacy_backup" ]; then
		if ! mv "$legacy_backup" "$legacy"; then
			trap - EXIT
			echo "旧命名安装包保留在：$legacy_backup" >&2
			exit "$status"
		fi
	fi
	./build/input-source register "$installed"
	open -g "$installed"
	./build/input-source select "$original"
	if [ "${1:-}" = '--notify-success' ]; then
		./build/input-source notify-failure
	fi
	echo '重新加载失败，已尝试恢复原版本和输入源。' >&2
	exit "$status"
}
trap 'recover "${1:-}"' ERR
./build/input-source stop >/dev/null
mv "$installed" "$backup"
if [ "$installed" != "$legacy" ] && [ -d "$legacy" ]; then
	mv "$legacy" "$legacy_backup"
fi
mv "$staging/桃酥.app" "$destination"
codesign --verify --strict "$destination"
./build/input-source register "$destination"
open -g "$destination"
./build/input-source select "$original"
trap - ERR
echo '桃酥.app 已更新并重启，旧包名已移除，无需注销。'
if [ "${1:-}" = '--notify-success' ]; then
	./build/input-source notify-success
fi
