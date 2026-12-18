#!/bin/bash
# Cross-build the shared Go core, offline query helper and resources. TSF is built separately.
set -euo pipefail
shopt -s nullglob
cd "$(dirname "$0")/../.."
arch=${1:-amd64}
case "$arch" in
	amd64|arm64) ;;
	*) echo '用法: build-windows.sh [amd64|arm64]' >&2; exit 2 ;;
esac
output="$PWD/build/windows-$arch"
rm -rf "$output"
mkdir -p "$output/resources"
GOOS=windows GOARCH="$arch" CGO_ENABLED=0 ./scripts/build/build-taosu-query.sh "$output/TaosuQuery.exe"
GOOS=windows GOARCH="$arch" CGO_ENABLED=0 GOCACHE="$PWD/build/go-cache" go build -trimpath -ldflags '-s -w -H=windowsgui' -o "$output/TaosuCore.exe" ./cmd/taosu-core
shasum -a 256 "$output/TaosuCore.exe" | cut -d ' ' -f 1 > "$output/resources/CoreVersion.txt"
python3 scripts/build/build-third-party-notices.py "$output/ThirdPartyNotices.txt"
printf '已生成 Windows %s 共享核心与查询程序：%s\n' "$arch" "$output"
