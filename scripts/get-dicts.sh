#!/bin/bash

set -eu

PREFIX='https://raw.githubusercontent.com/KyleBing/rime-wubi86-jidian/master'
# 所有下载词库仅供外部按需查询。
DICTS=(wubi86_jidian.dict.yaml wubi86_jidian_extra.dict.yaml wubi86_jidian_extra_district.dict.yaml)

cd "$(dirname "$0")/.."
for dict in "${DICTS[@]}"; do
	mkdir -p dicts/external/bundle
	target="dicts/external/bundle/${dict%.dict.yaml}.txt"
	trap 'rm -f "$target.download" "$target.tmp"' EXIT
	curl --fail --location --retry 2 "$PREFIX/$dict" -o "$target.download"
	awk -f scripts/rime-to-text.awk "$target.download" > "$target.tmp"
	mv "$target.tmp" "$target"
	rm "$target.download"
done
