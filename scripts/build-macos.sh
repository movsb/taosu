#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
shopt -s nullglob
app="$PWD/build/桃酥.app"
mkdir -p build/module-cache
./scripts/test.sh
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp macos/Info.plist "$app/Contents/Info.plist"
mkdir -p "$app/Contents/Resources/dicts/internal"
cp -R dicts/internal/. "$app/Contents/Resources/dicts/internal/"
mkdir -p "$app/Contents/Resources/dicts/metadata"
cp dicts/metadata/hanzi.tsv "$app/Contents/Resources/dicts/metadata/"
xcrun swift -module-cache-path "$PWD/build/module-cache" scripts/generate-menu-icon.swift \
	"$app/Contents/Resources/TaosuTemplate.tiff" "$PWD/build/menu-icon-preview.png"
printf '%s\n' "$PWD" > "$app/Contents/Resources/DevelopmentSourcePath.txt"
ditto licenses "$app/Contents/Resources/licenses"
if [ -f dicts/external/bundle/LICENSE ]; then
	cp dicts/external/bundle/LICENSE "$app/Contents/Resources/licenses/rime-ice-LICENSE.txt"
fi
source_notes=(dicts/external/bundle/*.md)
if [ ${#source_notes[@]} -gt 0 ]; then
	cp "${source_notes[@]}" "$app/Contents/Resources/licenses/"
fi

xcrun swiftc -O -module-cache-path "$PWD/build/module-cache" \
	-target "$(uname -m)-apple-macosx13.0" -framework Cocoa -framework InputMethodKit \
	macos/NativeTypes.swift macos/CoreClient.swift macos/CoreService.swift macos/RemoteEngine.swift macos/KeyEvent.swift macos/InputController.swift macos/main.swift \
	-o "$app/Contents/MacOS/Taosu"
GOCACHE="$PWD/build/go-cache" go build -trimpath -o "$app/Contents/MacOS/TaosuCore" ./cmd/taosu-core
codesign --force --sign - "$app/Contents/MacOS/TaosuCore"
shasum -a 256 "$app/Contents/MacOS/TaosuCore" | cut -d ' ' -f 1 > "$app/Contents/Resources/CoreVersion.txt"

./scripts/build-taosu-query.sh "$app/Contents/MacOS/TaosuQuery"
codesign --force --sign - "$app/Contents/MacOS/TaosuQuery"
codesign --force --sign - "$app"
codesign --verify --strict "$app"
echo "构建完成：$app"
