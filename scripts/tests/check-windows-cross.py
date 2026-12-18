#!/usr/bin/env python3
"""Compile-only Windows checks with Zig and public Microsoft TSF headers.

The generated MinGW UUID adapter is a local compiler compatibility layer, not
part of the MSVC production build. No binaries are executed or registered.
"""
import argparse
import os
import json
import struct
import tempfile
import zipfile
import hashlib
from pathlib import Path
import re
import shutil
import subprocess
import uuid

ROOT = Path(__file__).resolve().parents[2]


def guid_initializer(value):
	guid = uuid.UUID(value)
	return "{0x%08x,0x%04x,0x%04x,{%s}}" % (
		guid.time_low, guid.time_mid, guid.time_hi_version,
		",".join("0x%02x" % byte for byte in guid.bytes[8:]),
	)


def main():
	parser = argparse.ArgumentParser(description=__doc__)
	parser.add_argument("--headers", type=Path, default=ROOT / "build/windows-sdk-headers")
	parser.add_argument("--arch", choices=("x64", "arm64"), default="x64")
	parser.add_argument("--package", action="store_true", help="assemble an experimental Windows smoke-test ZIP")
	args = parser.parse_args()
	zig = shutil.which("zig")
	if not zig:
		parser.error("zig is required (verified with Zig 0.15.1)")
	headers = args.headers.resolve()
	interfaces = {}
	for name in ("msctf.h", "ctfutb.h"):
		path = headers / name
		if not path.is_file():
			parser.error(f"missing {path}; see windows/README.md for header sources")
		text = path.read_text(encoding="utf-8-sig")
		for guid, interface in re.findall(r'MIDL_INTERFACE\("([0-9a-fA-F-]+)"\)\s*(\w+)', text):
			interfaces[interface] = guid
	if not interfaces:
		parser.error("no MIDL interface declarations found")

	output = ROOT / f"build/windows-zig-{args.arch}"
	output.mkdir(parents=True, exist_ok=True)
	adapter = output / "uuid-adapter.h"
	adapter.write_text(
		'#pragma once\n#include <windows.h>\n#include <msctf.h>\n#include <ctfutb.h>\n' +
		"\n".join(
			"template<> inline const GUID& __mingw_uuidof<%s>() { static const GUID value=%s; return value; }"
			% (name, guid_initializer(guid)) for name, guid in interfaces.items()
		), encoding="utf-8",
	)
	guids = output / "uuid-definitions.cpp"
	missing = ("ITfLangBarItemButton", "ITfDisplayAttributeProvider", "ITfTextInputProcessorEx", "ITfTextLayoutSink")
	guids.write_text('#include "uuid-adapter.h"\n' + "\n".join(
		'extern "C" const IID IID_%s=%s;' % (name, guid_initializer(interfaces[name])) for name in missing
	), encoding="utf-8")
	environment = dict(os.environ)
	environment["ZIG_GLOBAL_CACHE_DIR"] = str(ROOT / "build/zig-global-cache")
	environment["ZIG_LOCAL_CACHE_DIR"] = str(ROOT / "build/zig-local-cache")
	target = "x86_64-windows-gnu" if args.arch == "x64" else "aarch64-windows-gnu"
	common = [zig, "c++", "-target", target, "-std=c++17", "-O2", "-fms-extensions",
		"-DUNICODE", "-D_UNICODE", "-DWIN32_LEAN_AND_MEAN", "-D_WIN32_WINNT=0x0a00", "-DNOMINMAX",
		"-I" + str(headers), "-I" + str(ROOT / "windows/src"), "-I" + str(ROOT / "windows/tsf"),
		"-include", str(adapter)]
	host = [ROOT / "windows/src" / (name + ".cpp") for name in ("core_client", "remote_session", "text", "json", "file_io", "key_tracker")]
	native = sorted((ROOT / "windows/tsf").glob("*.cpp"))
	libraries = ["-lole32", "-loleaut32", "-luuid", "-luser32", "-lgdi32", "-ladvapi32", "-lshell32", "-lws2_32"]

	def compile(name, sources, flags=()):
		print(f"Cross-compiling {args.arch}: {name}", flush=True)
		# Output basenames avoid a relative import-library path issue in Zig 0.15.1.
		subprocess.run(common + list(map(str, sources)) + list(flags) + libraries + ["-o", name],
			cwd=output, env=environment, check=True)

	resource = output / "taosu.res"
	resource_compiler = shutil.which("llvm-rc")
	if not resource_compiler and Path("/opt/homebrew/opt/llvm/bin/llvm-rc").is_file():
		resource_compiler = "/opt/homebrew/opt/llvm/bin/llvm-rc"
	resource_command = [resource_compiler] if resource_compiler else [zig, "rc"]
	subprocess.run(resource_command + ["/fo", str(resource), "resources.rc"],
		cwd=ROOT / "windows/tsf", env=environment, check=True)
	compile("Taosu.dll", host + native + [resource, guids, ROOT / "windows/tsf/Taosu.def"], ["-shared"])
	compile("taosu_benchmark.exe", host + [ROOT / "windows/tools/benchmark.cpp", guids])
	compile("taosu_cli.exe", host + [ROOT / "windows/tools/core_cli.cpp", guids], ["-municode"])
	compile("taosu_tsf_dll_tests.exe", [ROOT / "windows/tests/tsf_dll_test.cpp", guids], ["-municode"])
	compile("taosu_host_tests.exe", host + [ROOT / "windows/tests/host_test.cpp", guids])
	compile("taosu_core_client_tests.exe", host + [ROOT / "windows/tests/core_client_test.cpp", guids], ["-municode"])
	compile("taosu_language_bar_tests.exe", [ROOT / "windows/tests/language_bar_test.cpp", ROOT / "windows/tsf/language_bar.cpp", resource, guids])
	print(f"Compiled only; Windows runtime tests still required: {output}")
	if args.package:
		package_preview(args.arch, output)



def package_preview(architecture, binaries):
	go_arch = "amd64" if architecture == "x64" else "arm64"
	subprocess.run(["bash", str(ROOT / "scripts/build/build-windows.sh"), go_arch], cwd=ROOT, check=True)
	query_package = ROOT / f"build/windows-{go_arch}"
	with tempfile.TemporaryDirectory(prefix=".windows-preview-", dir=ROOT / "build") as temporary:
		stage=Path(temporary)/f"taosu-windows-{architecture}-preview"
		stage.mkdir()
		for name in ("TaosuQuery.exe", "TaosuCore.exe"):
			shutil.copy2(query_package/name,stage/name)
		for directory in ("resources",):
			shutil.copytree(query_package/directory,stage/directory)
		shutil.copy2(query_package/"ThirdPartyNotices.txt",stage/"ThirdPartyNotices.txt")
		zig=Path(shutil.which("zig")).resolve()
		env_text=subprocess.check_output([str(zig),"env"],text=True)
		match=re.search(r'\.lib_dir\s*=\s*"([^"\n]+)"',env_text)
		if not match: raise ValueError("cannot locate Zig runtime license files")
		lib=Path(match.group(1))
		notices={"libcxx-LICENSE.txt":lib/"libcxx/LICENSE.TXT","libcxxabi-LICENSE.txt":lib/"libcxxabi/LICENSE.TXT","libunwind-LICENSE.txt":lib/"libunwind/LICENSE.TXT","mingw-COPYING.txt":lib/"libc/mingw/COPYING"}
		zig_license=next((path for path in (zig.parent/"LICENSE",zig.parent.parent/"LICENSE") if path.is_file()),None)
		if not zig_license: raise ValueError("missing Zig license")
		notices["zig-LICENSE.txt"]=zig_license
		with (stage/"ThirdPartyNotices.txt").open("a", encoding="utf-8") as combined:
			for name,path in notices.items():
				combined.write("\n\n"+"="*72+"\n\n"+name+"\n\n"+path.read_text(encoding="utf-8"))
		for name in ("Taosu.dll","taosu_cli.exe","taosu_benchmark.exe","taosu_tsf_dll_tests.exe","taosu_language_bar_tests.exe","taosu_core_client_tests.exe","taosu_host_tests.exe"):
			shutil.copy2(binaries/name,stage/name)
		for name in ("register-windows.ps1","unregister-windows.ps1","install-windows.ps1","uninstall-windows.ps1","smoke-windows.ps1"):
			shutil.copy2(ROOT/"scripts"/("tests" if name == "smoke-windows.ps1" else "deploy")/name,stage/name)
		manifest={"architecture":architecture,"experimental":True,"compiler":"Zig cross-check","service":"{8CAD2D91-42DC-4BA2-8EC9-0A76300F5772}"}
		(stage/"package.json").write_text(json.dumps(manifest,ensure_ascii=False,indent=2),encoding="utf-8-sig")
		(stage/"README.txt").write_text("交叉检查测试包，尚未经过 Windows SDK/MSVC 构建和系统输入验证。\n解压到 Windows 本地目录，在同架构 PowerShell 中先运行 ./smoke-windows.ps1。\n该测试不注册输入法。通过后再依据仓库 Windows 文档进行系统输入测试。\n",encoding="utf-8-sig")
		machine=0x8664 if architecture=="x64" else 0xaa64
		for binary in list(stage.glob("*.exe"))+list(stage.glob("*.dll")):
			with binary.open("rb") as stream:
				if stream.read(2)!=b"MZ": raise ValueError(f"not a PE binary: {binary.name}")
				stream.seek(0x3c); offset=struct.unpack("<I",stream.read(4))[0]
				stream.seek(offset)
				if stream.read(4)!=b"PE\0\0" or struct.unpack("<H",stream.read(2))[0]!=machine:
					raise ValueError(f"wrong PE architecture: {binary.name}")
		checksums=[]
		for path in sorted(stage.rglob("*")):
			if path.is_file(): checksums.append(hashlib.sha256(path.read_bytes()).hexdigest()+"  "+path.relative_to(stage).as_posix())
		(stage/"SHA256SUMS.txt").write_text("\n".join(checksums)+"\n",encoding="utf-8")
		archive=ROOT/f"build/taosu-windows-{architecture}-preview.zip"
		with zipfile.ZipFile(archive,"w",zipfile.ZIP_DEFLATED) as output:
			for path in sorted(stage.rglob("*")):
				if path.is_file(): output.write(path,path.relative_to(stage.parent))
		print(f"Experimental package (not installed or executed): {archive}")


if __name__ == "__main__":
	main()
