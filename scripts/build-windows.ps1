param(
	[ValidateSet('x64', 'ARM64')][string]$Architecture = 'x64',
	[ValidateSet('Debug', 'Release')][string]$Configuration = 'Release',
	[string]$QueryExecutable,
	[string]$CoreExecutable
)
$ErrorActionPreference = 'Stop'
$repo = Split-Path $PSScriptRoot -Parent
$buildDirectory = Join-Path $repo "build/windows-native-$Architecture"
$packageDirectory = Join-Path $repo "build/windows-$($Architecture.ToLower())"
$staging = Join-Path $repo "build/query-$([Guid]::NewGuid().ToString('N'))"
$previousGOOS = $env:GOOS
$previousGOARCH = $env:GOARCH
$previousCGO = $env:CGO_ENABLED
function Invoke-Checked([scriptblock]$Command) {
	& $Command
	if ($LASTEXITCODE -ne 0) { throw "命令执行失败，退出码 $LASTEXITCODE" }
}
Push-Location $repo
try {
	Invoke-Checked { cmake -S windows -B $buildDirectory -A $Architecture }
	Invoke-Checked { cmake --build $buildDirectory --config $Configuration }
	Invoke-Checked { ctest --test-dir $buildDirectory -C $Configuration --output-on-failure }
	New-Item -ItemType Directory -Force "$packageDirectory/resources", "$packageDirectory/licenses", "$staging/dictionaries/external/bundle" | Out-Null
	Remove-Item "$packageDirectory/resources/dicts/internal" -Recurse -Force -ErrorAction SilentlyContinue
	New-Item -ItemType Directory -Force "$packageDirectory/resources/dicts/internal" | Out-Null
	if (Test-Path dicts/internal) {
		Get-ChildItem dicts/internal | Copy-Item -Recurse -Force -Destination "$packageDirectory/resources/dicts/internal/"
	}
	New-Item -ItemType Directory -Force "$packageDirectory/resources/dicts/metadata" | Out-Null
	Copy-Item dicts/metadata/hanzi.tsv "$packageDirectory/resources/dicts/metadata/"
	$env:GOOS = 'windows'
	$env:GOARCH = if ($Architecture -eq 'ARM64') { 'arm64' } else { 'amd64' }
	$env:CGO_ENABLED = '0'
	if ($CoreExecutable) {
		Copy-Item (Resolve-Path $CoreExecutable).Path "$packageDirectory/TaosuCore.exe"
	} else {
		Invoke-Checked { go build -trimpath -ldflags '-H=windowsgui' -o "$packageDirectory/TaosuCore.exe" ./cmd/taosu-core }
	}
	(Get-FileHash -Algorithm SHA256 "$packageDirectory/TaosuCore.exe").Hash.ToLower() | Set-Content -Encoding Ascii "$packageDirectory/resources/CoreVersion.txt"
	if ($QueryExecutable) {
		$helper = (Resolve-Path $QueryExecutable).Path
		$bytes = [IO.File]::ReadAllBytes($helper)
		if ($bytes.Length -lt 64 -or $bytes[0] -ne 0x4d -or $bytes[1] -ne 0x5a) { throw '查询程序不是有效 PE 文件。' }
		$offset = [BitConverter]::ToInt32($bytes, 60)
		$machine = if ($Architecture -eq 'ARM64') { 0xaa64 } else { 0x8664 }
		if ($offset -lt 64 -or $offset -gt $bytes.Length - 6 -or [BitConverter]::ToUInt32($bytes, $offset) -ne 0x4550 -or [BitConverter]::ToUInt16($bytes, $offset + 4) -ne $machine) { throw '查询程序的 PE 架构与目标不匹配。' }
		Copy-Item $helper "$packageDirectory/TaosuQuery.exe"
	} else {
		Copy-Item cmd/taosu-query/main.go $staging
		Copy-Item cmd/taosu-query/dictionaries/README.md "$staging/dictionaries/"
		$bundle = 'dicts/external/bundle'
		if (Test-Path $bundle) {
			Get-ChildItem $bundle -Filter '*.txt' | Copy-Item -Destination "$staging/dictionaries/external/bundle/"
		}
		$env:GOOS = 'windows'
		$env:GOARCH = if ($Architecture -eq 'ARM64') { 'arm64' } else { 'amd64' }
		$env:CGO_ENABLED = '0'
		Invoke-Checked { go build -o "$packageDirectory/TaosuQuery.exe" $staging }
	}
	foreach ($binary in @('TaosuCore.exe', 'TaosuQuery.exe')) {
		$bytes = [IO.File]::ReadAllBytes((Join-Path $packageDirectory $binary))
		if ($bytes.Length -lt 64 -or $bytes[0] -ne 0x4d -or $bytes[1] -ne 0x5a) { throw "$binary 不是有效 PE 文件。" }
		$offset = [BitConverter]::ToInt32($bytes, 60)
		$machine = if ($Architecture -eq 'ARM64') { 0xaa64 } else { 0x8664 }
		if ($offset -lt 64 -or $offset -gt $bytes.Length - 6 -or [BitConverter]::ToUInt32($bytes, $offset) -ne 0x4550 -or [BitConverter]::ToUInt16($bytes, $offset + 4) -ne $machine) { throw "$binary 的 PE 架构与目标不匹配。" }
	}
	if (Test-Path dicts/external/bundle) { Get-ChildItem dicts/external/bundle -Filter '*.md' | Copy-Item -Destination "$packageDirectory/licenses/" }
	if (Test-Path dicts/external/bundle/LICENSE) { Copy-Item dicts/external/bundle/LICENSE "$packageDirectory/licenses/rime-ice-LICENSE" }
	Remove-Item "$packageDirectory/resources/wubi86_jidian.txt", "$packageDirectory/resources/pinyin_simp.txt" -ErrorAction SilentlyContinue
	Copy-Item licenses/* "$packageDirectory/licenses/"
	Copy-Item "$buildDirectory/$Configuration/taosu_cli.exe", "$buildDirectory/$Configuration/taosu_benchmark.exe" $packageDirectory
	Copy-Item "$buildDirectory/$Configuration/Taosu.dll" $packageDirectory
	Copy-Item "$buildDirectory/$Configuration/taosu_tsf_dll_tests.exe", "$buildDirectory/$Configuration/taosu_language_bar_tests.exe", "$buildDirectory/$Configuration/taosu_core_client_tests.exe", "$buildDirectory/$Configuration/taosu_host_tests.exe" $packageDirectory
	$packageBinaries = @('Taosu.dll', 'TaosuCore.exe', 'TaosuQuery.exe', 'taosu_cli.exe', 'taosu_benchmark.exe', 'taosu_tsf_dll_tests.exe', 'taosu_language_bar_tests.exe', 'taosu_core_client_tests.exe', 'taosu_host_tests.exe')
	Get-ChildItem $packageDirectory -File | Where-Object { $_.Extension -in @('.exe', '.dll') -and $_.Name -notin $packageBinaries } | Remove-Item
	Copy-Item scripts/register-windows.ps1, scripts/unregister-windows.ps1, scripts/install-windows.ps1, scripts/uninstall-windows.ps1, scripts/smoke-windows.ps1 $packageDirectory
	@{ architecture = $Architecture; developmentSourcePath = $repo; experimental = $true; service = '{8CAD2D91-42DC-4BA2-8EC9-0A76300F5772}' } | ConvertTo-Json | Set-Content -Encoding UTF8 "$packageDirectory/package.json"
	Write-Host "已构建 TSF DLL、核心调试程序及查询程序：$packageDirectory（请先在测试虚拟机验证）"
} finally {
	$env:GOOS = $previousGOOS
	$env:GOARCH = $previousGOARCH
	$env:CGO_ENABLED = $previousCGO
	if (Test-Path $staging) { Remove-Item -Recurse -Force $staging }
	Pop-Location
}
