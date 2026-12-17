#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
prefix='https://raw.githubusercontent.com/rime/rime-pinyin-simp/master'
mkdir -p licenses dicts/external/bundle
target=dicts/external/bundle/pinyin_simp.txt
trap 'rm -f "$target.download" "$target.tmp"' EXIT
curl --fail --location --retry 2 "$prefix/pinyin_simp.dict.yaml" -o "$target.download"
awk -f scripts/rime-to-text.awk "$target.download" > "$target.tmp"
mv "$target.tmp" "$target"
rm "$target.download"
curl --fail --location --retry 2 "$prefix/LICENSE" -o licenses/rime-pinyin-simp-LICENSE.txt.tmp
mv licenses/rime-pinyin-simp-LICENSE.txt.tmp licenses/rime-pinyin-simp-LICENSE.txt
