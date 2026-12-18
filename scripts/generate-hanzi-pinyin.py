#!/usr/bin/env python3
"""Extract internal characters and all available readings from pinyin-data."""
import argparse
import hashlib
import pathlib
import re
import unicodedata

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('source', type=pathlib.Path)
args = parser.parse_args()
root = pathlib.Path(__file__).resolve().parent.parent
characters = set()
for path in (root / 'dicts/internal/characters').glob('wubi*.txt'):
	for line in path.read_text().splitlines():
		if not line.startswith('#') and '\t' in line:
			characters.add(line.split('\t')[0])
readings = {}
for line in args.source.read_text().splitlines():
	match = re.match(r'U\+([0-9A-F]+):\s*([^#]+)', line)
	if not match:
		continue
	char = chr(int(match[1], 16))
	if char not in characters:
		continue
	values = []
	for value in match[2].strip().split(','):
		value = ''.join('v' if c in 'üǖǘǚǜ' else c for c in value)
		value = ''.join(c for c in unicodedata.normalize('NFD', value) if not unicodedata.combining(c))
		if not re.fullmatch('[a-z]+', value):
			raise ValueError((char, value))
		if value not in values:
			values.append(value)
	readings[char] = values
output = root / 'dicts/metadata/hanzi.tsv'
levels = {}
for line in output.read_text().splitlines():
	if line.startswith('#') or line.startswith('hanzi') or not line:
		continue
	fields = line.split('\t')
	levels[fields[0]] = fields[1]
assert characters == levels.keys(), '单字与规范等级范围不一致，请先更新等级数据'
with output.open('w') as file:
	file.write('# standard_level：1=规范一级，2=规范二级，3=规范三级，9=规范表外。\n')
	file.write('# 规范等级依据《通用规范汉字表》，与五笔简码级别无关；表外不等于生僻字。\n')
	file.write('# pinyin：去重后的无声调读音，以逗号分隔，ü 使用 v；缺少可靠读音时留空。\n')
	file.write('# 拼音来源：https://github.com/mozillazg/pinyin-data\n')
	file.write('# 来源 pinyin.txt SHA256: ' + hashlib.sha256(args.source.read_bytes()).hexdigest() + '\n')
	file.write('hanzi\tstandard_level\tpinyin\n')
	for char in sorted(characters):
		file.write(char + '\t' + levels[char] + '\t' + ','.join(readings.get(char, [])) + '\n')
print(f'characters={len(characters)}, with_readings={len(readings)}, unresolved={len(characters - readings.keys())}')
