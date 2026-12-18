#!/bin/bash
# Download and normalize external word/Pinyin dictionaries.
set -euo pipefail
cd "$(dirname "$0")/../.."
prefix='https://raw.githubusercontent.com/iDvel/rime-ice/main'
dicts=(41448 8105 base ext others tencent)
staging=$(mktemp -d)
trap 'rm -rf "$staging"' EXIT
for name in "${dicts[@]}"; do
	curl --fail --location --retry 2 "$prefix/cn_dicts/$name.dict.yaml" -o "$staging/$name.dict.yaml"
	python3 scripts/dicts/normalize-external-dict.py "$staging/$name.dict.yaml" "$staging/$name.txt" --kind pinyin --rime
done
curl --fail --location --retry 2 "$prefix/LICENSE" -o "$staging/LICENSE"
destination=dicts/external/bundle
mkdir -p "$destination"
for name in "${dicts[@]}"; do
	mv "$staging/$name.txt" "$staging/$name.md" "$destination/"
	rm -f "$destination/$name.dict.yaml"
done
mv "$staging/LICENSE" "$destination/LICENSE"
echo "下载完成：$destination/（仅词与拼音；来源说明和许可单独保存）"
