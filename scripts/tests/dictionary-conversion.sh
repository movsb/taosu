#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
temporary=$(mktemp -d)
trap 'rm -rf "$temporary"' EXIT
printf '# copyright\r\n---\r\nname: fixture\r\n...\r\n甲\tjiǎ\t100\tstem\r\n# comment\r\n乙\t100\r\n甲\tjiǎ\t2\r\n女\tnǚ\t1' > "$temporary/source"
printf '甲\tjia\n乙\t\n女\tnv\n' > "$temporary/expected"
python3 scripts/dicts/normalize-external-dict.py "$temporary/source" "$temporary/actual" --kind pinyin --rime
cmp "$temporary/expected" "$temporary/actual"
grep -q copyright "$temporary/actual.md"
printf '甲\t\n乙\t\n女\t\n' > "$temporary/expected"
python3 scripts/dicts/normalize-external-dict.py "$temporary/source" "$temporary/actual" --kind wubi --rime
cmp "$temporary/expected" "$temporary/actual"
printf 'invalid download\n' > "$temporary/invalid"
if python3 scripts/dicts/normalize-external-dict.py "$temporary/invalid" "$temporary/invalid-output" --kind pinyin --rime > /dev/null 2>&1; then
	echo 'FAIL: invalid downloaded dictionary was accepted' >&2
	exit 1
fi
echo 'PASS: external conversion retains only unique words/readings and separates attribution'
