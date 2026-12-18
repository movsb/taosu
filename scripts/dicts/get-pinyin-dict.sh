#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
prefix='https://raw.githubusercontent.com/rime/rime-pinyin-simp/master'
mkdir -p build/license-cache dicts/external/bundle
target=dicts/external/bundle/pinyin_simp.txt
trap 'rm -f "$target.download" "$target.tmp"' EXIT
curl --fail --location --retry 2 "$prefix/pinyin_simp.dict.yaml" -o "$target.download"
python3 scripts/dicts/normalize-external-dict.py "$target.download" "$target" --kind pinyin --rime
rm "$target.download"
curl --fail --location --retry 2 "$prefix/LICENSE" -o build/license-cache/apache-2.0.txt.tmp
mv build/license-cache/apache-2.0.txt.tmp build/license-cache/apache-2.0.txt
