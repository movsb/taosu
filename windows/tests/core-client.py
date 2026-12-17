#!/usr/bin/env python3
"""Exercise the production C++ proxy against an isolated Go service installation."""
import argparse
import json
import socket
import struct
import threading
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
		shutil.copy2(args.query, install / ("TaosuQuery" + executable_suffix))
		user = root / "user"
		(user / "external").mkdir(parents=True)
		(user / "wubi.txt").write_text("你\twq\n好\tvbg\n", encoding="utf-8")
		(user / "pinyin.txt").write_text("你\tni\n好\thao\n", encoding="utf-8")
		(user / "external/test.txt").write_text("你好好\tni hao hao\n", encoding="utf-8")
		internal = resources / "dicts/internal/characters"
		internal.mkdir(parents=True)
		(internal / "wubi.txt").write_text("你\twqiy\n好\tvbg\n", encoding="utf-8")
		# Missing installation executables make any fallback launch fail the test.
		mismatch_user = root / "mismatch-user"
		(mismatch_user / "tmp").mkdir(parents=True)
		endpoint_file = mismatch_user / "tmp/core.json"
		endpoint_file.write_text(json.dumps({"version": 3, "address": "127.0.0.1:1", "token": "x" * 64}))
		subprocess.run([str(args.client.resolve()), "--mismatch", str(root / "missing-installation"), str(mismatch_user)], check=True, timeout=5)
		with socket.socket() as listener:
			listener.bind(("127.0.0.1", 0))
			listener.listen()
			listener.settimeout(5)
			endpoint_file.write_text(json.dumps({"version": 2, "address": "127.0.0.1:" + str(listener.getsockname()[1]), "token": "x" * 64}))
			failures = []
			def incompatible_reply():
				try:
					with listener.accept()[0] as connection:
						connection.settimeout(5)
						def read_exact(size):
							data = b""
							while len(data) < size:
								part = connection.recv(size - len(data))
								if not part: raise RuntimeError("client closed before authentication")
								data += part
							return data
						read_exact(struct.unpack(">I", read_exact(4))[0])
						# Only the stable response kind/version prefix is readable.
						body = struct.pack(">BI", 2, 3)
						connection.sendall(struct.pack(">I", len(body)) + body)
				except Exception as error:
					failures.append(error)
			worker = threading.Thread(target=incompatible_reply, daemon=True)
			worker.start()
			subprocess.run([str(args.client.resolve()), "--mismatch", str(root / "missing-installation"), str(mismatch_user)], check=True, timeout=5)
			worker.join(timeout=5)
			if worker.is_alive() or failures: raise RuntimeError("mismatch server failed: " + str(failures))
		subprocess.run([str(args.client.resolve()), "--launch", str(install), str(user)], check=True, timeout=40)
		if args.cli:
			result = subprocess.run([str(args.cli.resolve()), str(install), str(root / "cli-user")],
				input="u?command\n:enter\np?ni3hao3\n:enter\n", text=True, encoding="utf-8", capture_output=True, check=True, timeout=40)
			if "commit: ⌘" not in result.stdout or "commit: nǐhǎo" not in result.stdout:
				raise AssertionError(result.stdout + result.stderr)
			print("PASS: C++ CLI uses the Go service for Unicode search and tone conversion")
	finally:
		for endpoint in root.glob("**/tmp/core.json"):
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
