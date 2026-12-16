#!/usr/bin/env python3
"""Exercise the production C++ proxy against an isolated Go service installation."""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time


def main():
	parser = argparse.ArgumentParser(description=__doc__)
	parser.add_argument("--client", type=Path, required=True)
	parser.add_argument("--core", type=Path, required=True)
	parser.add_argument("--query", type=Path, required=True)
	parser.add_argument("--cli", type=Path)
	args = parser.parse_args()
	root = Path(tempfile.mkdtemp(prefix="taosu-cpp-"))
	executable_suffix = ".exe" if os.name == "nt" else ""
	install = root / "installation"
	resources = install / "resources"
	resources.mkdir(parents=True)
	try:
		shutil.copy2(args.core, install / ("TaosuCore" + executable_suffix))
		shutil.copy2(args.query, install / ("WubiExternalQuery" + executable_suffix))
		(resources / "CoreVersion.txt").write_text(hashlib.sha256(args.core.read_bytes()).hexdigest() + "\n")
		(resources / "wubi86_jidian.txt").write_text("你\twq\n好\tvbg\n", encoding="utf-8")
		(resources / "pinyin_simp.txt").write_text("你\tni\n好\thao\n", encoding="utf-8")
		user = root / "user"
		(user / "external").mkdir(parents=True)
		(user / "external/test.txt").write_text("你好好\twvvb\n", encoding="utf-8")
		subprocess.run([str(args.client.resolve()), "--launch", str(install), str(user)], check=True, timeout=40)
		if args.cli:
			result = subprocess.run([str(args.cli.resolve()), str(install), str(root / "cli-user")],
				input="u?command\n:enter\np?ni3hao3\n:enter\n", text=True, encoding="utf-8", capture_output=True, check=True, timeout=40)
			if "commit: ⌘" not in result.stdout or "commit: nǐhǎo" not in result.stdout:
				raise AssertionError(result.stdout + result.stderr)
			print("PASS: C++ CLI uses the Go service for Unicode search and tone conversion")
	finally:
		for endpoint in root.glob("**/core-v2-*.json"):
			subprocess.run([str(args.client.resolve()), "--shutdown", str(endpoint)], capture_output=True, timeout=5)
		# A Windows executable stays locked briefly while the daemon flushes usage.
		deadline = time.monotonic() + 5
		while True:
			try:
				shutil.rmtree(root)
				break
			except PermissionError:
				if time.monotonic() >= deadline:
					raise
				time.sleep(0.05)


if __name__ == "__main__":
	main()
