#!/usr/bin/env python3
"""Convert external dictionaries to word + optional toneless Pinyin TSV."""
import argparse
import pathlib
import re
import unicodedata


def normalize_reading(text):
	variants = []
	for variant in text.lower().replace('ü', 'v').split('、'):
		variant = ''.join('v' if c in 'ǖǘǚǜ' else c for c in variant)
		variant = ''.join(c for c in unicodedata.normalize('NFD', variant) if not unicodedata.combining(c))
		variant = re.sub('[1-5]', '', variant)
		variant = ' '.join(variant.replace("'", ' ').split())
		if not variant or not re.fullmatch('[a-z]+(?: [a-z]+)*', variant):
			return ''
		if variant not in variants:
			variants.append(variant)
	return '、'.join(variants)


def render_source_notes(name, metadata):
	"""Render upstream comments as prose and keep YAML in a fenced block."""
	notes, configuration = [], []
	in_configuration = False
	for original in metadata:
		line = re.sub(r'^#+ ?', '', original)
		if line.strip() in ('---', '...'):
			in_configuration = line.strip() == '---'
			continue
		if re.match(r'^[a-zA-Z_]+:(?:\s|$)', line):
			in_configuration = True
			configuration.append(line)
			continue
		if in_configuration and (line.startswith((' ', '\t')) or not line.strip()):
			configuration.append(line)
			continue
		in_configuration = False
		if not line.strip():
			if notes and notes[-1] != '':
				notes.append('')
			continue
		if line.startswith('- ') and notes and notes[-1] and not notes[-1].lstrip().startswith('- '):
			notes.append('')
		notes.append(line)
	body = f'# {name} 词库来源说明\n\n'
	body += '以下保留上游的来源、署名及说明。许可文件单独保存；查询数据只包含词条和可选拼音。\n\n'
	if notes:
		body += '## 上游说明\n\n' + '\n'.join(notes).strip() + '\n'
	if configuration:
		body += '\n## 上游配置记录\n\n以下配置仅供溯源，不参与当前词库加载。\n\n```yaml\n'
		body += '\n'.join(configuration).strip() + '\n```\n'
	return body


def convert(source, destination, kind, rime=False):
	seen = set()
	metadata = []
	started = not rime
	count = 0
	temporary = destination.with_suffix(destination.suffix + '.tmp')
	try:
		with source.open(encoding='utf-8-sig') as incoming, temporary.open('w', encoding='utf-8', newline='') as output:
			for line in incoming:
				line = line.rstrip('\r\n')
				if not started:
					metadata.append(line)
					if line.strip() == '...':
						started = True
					continue
				if not line or line.startswith('#'):
					if line.startswith('#'):
						metadata.append(line)
					continue
				fields = line.split('\t')
				word = fields[0].strip()
				if not word:
					continue
				reading = ''
				if kind == 'pinyin' and len(fields) > 1 and not re.fullmatch(r'[\d.]+%?', fields[1]):
					reading = normalize_reading(fields[1])
				key = (word, reading)
				if key not in seen:
					seen.add(key)
					output.write(word + '\t' + reading + '\n')
					count += 1
		if not started:
			raise ValueError('下载的词库缺少 Rime 数据分隔符')
		temporary.replace(destination)
	finally:
		temporary.unlink(missing_ok=True)
	if metadata:
		# Keep attribution outside the query data, without retaining raw dictionaries.
		destination.with_suffix('.md').write_text(render_source_notes(destination.stem, metadata), encoding='utf-8')
	return count


def main():
	parser = argparse.ArgumentParser(description=__doc__)
	parser.add_argument('source', type=pathlib.Path)
	parser.add_argument('destination', type=pathlib.Path)
	parser.add_argument('--kind', choices=['wubi', 'pinyin'], required=True)
	parser.add_argument('--rime', action='store_true')
	args = parser.parse_args()
	count = convert(args.source, args.destination, args.kind, args.rime)
	print(f'{args.destination.name}: {count} rows')


if __name__ == '__main__':
	main()
