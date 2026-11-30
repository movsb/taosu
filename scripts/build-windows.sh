#!/bin/bash
# Cross-build the existing offline query service; this is not a registered TSF input method.
set -euo pipefail
cd "$(dirname "$0")/.."
arch=${1:-amd64}
case "$arch" in
	amd64|arm64) ;;
	*) echo '用法: build-windows.sh [amd64|arm64]' >&2; exit 2 ;;
esac
output="$PWD/build/windows-$arch"
for dictionary in wubi86_jidian.txt pinyin_simp.txt; do
	if [ ! -f "$dictionary" ]; then echo "缺少词库：$dictionary，请先运行下载脚本" >&2; exit 1; fi
done
mkdir -p "$output/licenses" "$output/resources"
GOOS=windows GOARCH="$arch" CGO_ENABLED=0 ./scripts/build-external-query.sh "$output/WubiExternalQuery.exe"
cp wubi86_jidian.txt pinyin_simp.txt "$output/resources/"
cp licenses/* "$output/licenses/"
if [ -f cn_dicts/LICENSE ]; then cp cn_dicts/LICENSE "$output/licenses/rime-ice-LICENSE"; fi
printf '已生成 Windows %s 查询程序：%s\n' "$arch" "$output"
