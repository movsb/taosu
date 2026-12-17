#!/usr/bin/env python3
"""Generate distribution notices from the compact source manifest and cached licenses."""
import argparse
import hashlib
import json
import pathlib
import urllib.request


def build_notices(destination, offline=False):
	root = pathlib.Path(__file__).resolve().parent.parent
	manifest = json.loads((root / 'licenses/sources.json').read_text(encoding='utf-8'))
	cache = root / 'build/license-cache'
	cache.mkdir(parents=True, exist_ok=True)
	def included(source):
		paths = source.get('include_if', [])
		if isinstance(paths, str):
			paths = [paths]
		return not paths or any((root / path).exists() for path in paths)
	sources = [source for source in manifest['sources'] if included(source)]
	parts = ['第三方来源、修改说明与许可证\n']
	for source in sources:
		parts.append('\n'.join([source['name'], source['url'], source.get('related_url', ''), source['notice'], 'License: ' + source.get('license', '未确认')]).replace('\n\n', '\n'))
	for key in sorted({source['license'] for source in sources if 'license' in source}):
		license_info = manifest['licenses'][key]
		path = cache / (key + '.txt')
		data = path.read_bytes() if path.exists() else b''
		if hashlib.sha256(data).hexdigest() != license_info['sha256']:
			if offline:
				raise ValueError(f'许可缓存缺失或摘要不符：{key}')
			with urllib.request.urlopen(license_info['url'], timeout=30) as response:
				data = response.read()
			if hashlib.sha256(data).hexdigest() != license_info['sha256']:
				raise ValueError(f'上游许可已变化，请核对并更新来源清单：{key}')
			path.write_bytes(data)
		parts.append(key + '\n\n' + data.decode('utf-8'))
	# Retain original attribution supplied with downloaded dictionaries separately
	# from the compact, tracked manifest; these files are not added to source control.
	for note in sorted((root / 'dicts/external/bundle').glob('*.md')):
		parts.append(note.read_text(encoding='utf-8'))
	destination.parent.mkdir(parents=True, exist_ok=True)
	destination.write_text('\n\n' + ('\n\n' + '=' * 72 + '\n\n').join(parts), encoding='utf-8')


if __name__ == '__main__':
	parser = argparse.ArgumentParser(description=__doc__)
	parser.add_argument('destination', type=pathlib.Path)
	parser.add_argument('--offline', action='store_true')
	args = parser.parse_args()
	build_notices(args.destination, args.offline)
