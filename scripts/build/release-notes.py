#!/usr/bin/env python3
"""Generate release notes from commits since the preceding reachable version tag."""
import argparse
import re
import subprocess


VERSION = re.compile(r'v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)')


def git(*arguments):
	return subprocess.check_output(['git', *arguments], text=True).strip()


def main():
	parser = argparse.ArgumentParser(description=__doc__)
	parser.add_argument('tag')
	parser.add_argument('--repository', required=True, help='GitHub owner/repository')
	args = parser.parse_args()
	version = VERSION.fullmatch(args.tag)
	if not version:
		parser.error('版本标签必须为 vx.y.z')
	if not re.fullmatch(r'[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+', args.repository):
		parser.error('仓库必须为 owner/repository')
	current = tuple(map(int, version.groups()))
	ref = 'refs/tags/' + args.tag
	git('rev-parse', '--verify', ref + '^{commit}')
	versions = []
	for tag in git('for-each-ref', '--format=%(refname:strip=2)', '--merged=' + ref, 'refs/tags/').splitlines():
		match = VERSION.fullmatch(tag)
		if match:
			number = tuple(map(int, match.groups()))
			if number < current:
				versions.append((number, tag))
	previous = max(versions)[1] if versions else None
	span = 'refs/tags/' + previous + '..' + ref if previous else ref
	commits = git('log', '--reverse', '--format=%H%x09%s', span)
	url = 'https://github.com/' + args.repository
	print('## 更新内容\n')
	if commits:
		for line in commits.splitlines():
			commit, subject = line.split('\t', 1)
			print(f'- {subject} ([{commit[:7]}]({url}/commit/{commit}))')
	else:
		print('- 与上一版本相比没有新增提交。')
	if previous:
		print(f'\n[完整变更：{previous} → {args.tag}]({url}/compare/{previous}...{args.tag})')
	else:
		print(f'\n首次发布，包含截至 {args.tag} 的提交记录。')


if __name__ == '__main__':
	main()
