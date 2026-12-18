#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
destination="$HOME/Library/Input Methods/桃酥.app"
installed="$destination"
if [ ! -d "$installed" ]; then
	echo '请先运行 ./scripts/deploy/install-macos.sh 安装并在系统设置添加「桃酥」。' >&2
	exit 1
fi
identifier=$(/usr/libexec/PlistBuddy -c 'Print CFBundleIdentifier' "$installed/Contents/Info.plist")
if [ "$identifier" != 'com.movsb.inputmethod.Taosu' ]; then
	echo "包标识不匹配，停止替换：$installed" >&2
	exit 1
fi
# Include common Go installation paths when the caller's PATH is minimal.
if ! command -v go >/dev/null 2>&1; then
	export PATH="$PATH:/opt/homebrew/bin:/usr/local/bin"
fi
if ! command -v go >/dev/null 2>&1; then
	echo '找不到 Go。请安装 Go 后重新构建并加载桃酥。' >&2
	exit 1
fi
# Build and verify the complete replacement before interrupting the active IME.
./scripts/build/build-macos.sh
xcrun swiftc -module-cache-path "$PWD/build/module-cache" \
	macos/ProcessLifecycle.swift scripts/deploy/input-source.swift -o build/input-source
staging=$(mktemp -d "$HOME/Library/Input Methods/.Taosu-update.XXXXXX")
trap 'rm -rf "$staging"' EXIT
ditto "build/桃酥.app" "$staging/桃酥.app"
codesign --verify --strict "$staging/桃酥.app"
original=$(./build/input-source current)
backup="$staging/previous.app"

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
	"$installed/Contents/MacOS/TaosuCore" --resources "$installed/Contents/Resources" --activate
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
mv "$staging/桃酥.app" "$destination"
codesign --verify --strict "$destination"
"$destination/Contents/MacOS/TaosuCore" --resources "$destination/Contents/Resources" --activate
./build/input-source register "$destination"
open -g "$destination"
./build/input-source select "$original"
trap - ERR
echo '桃酥.app 已更新并重启，无需注销。'
if [ "${1:-}" = '--notify-success' ]; then
	./build/input-source notify-success
fi
