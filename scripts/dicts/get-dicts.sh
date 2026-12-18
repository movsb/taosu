#!/bin/bash

set -eu

PREFIX='https://raw.githubusercontent.com/KyleBing/rime-wubi86-jidian/master'
# 所有下载词库仅供外部按需查询。
DICTS=(wubi86_jidian.dict.yaml wubi86_jidian_extra.dict.yaml wubi86_jidian_extra_district.dict.yaml)

cd "$(dirname "$0")/../.."
for dict in "${DICTS[@]}"; do
	mkdir -p dicts/external/bundle
	target="dicts/external/bundle/${dict%.dict.yaml}.txt"
	trap 'rm -f "$target.download" "$target.tmp"' EXIT
	curl --fail --location --retry 2 "$PREFIX/$dict" -o "$target.download"
	python3 scripts/dicts/normalize-external-dict.py "$target.download" "$target" --kind wubi --rime
	rm "$target.download"
done
