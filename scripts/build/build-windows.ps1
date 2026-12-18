param(
	[ValidateSet('x64', 'ARM64')][string]$Architecture = 'x64',
	[ValidateSet('Debug', 'Release')][string]$Configuration = 'Release',
	[string]$QueryExecutable,
	[string]$CoreExecutable
)
$ErrorActionPreference = 'Stop'
$repo = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
$buildDirectory = Join-Path $repo "build/windows-native-$Architecture"
$packageDirectory = Join-Path $repo "build/windows-$($Architecture.ToLower())"
$previousGOOS = $env:GOOS
$previousGOARCH = $env:GOARCH
$previousCGO = $env:CGO_ENABLED
$queryBuildFlags = @('-trimpath')
$coreLinkFlags = '-H=windowsgui'
if ($Configuration -eq 'Release') {
	$queryBuildFlags += @('-ldflags', '-s -w')
	$coreLinkFlags += ' -s -w'
}
function Invoke-Checked([scriptblock]$Command) {
	& $Command
	if ($LASTEXITCODE -ne 0) { throw "命令执行失败，退出码 $LASTEXITCODE" }
}
Push-Location $repo
try {
	Invoke-Checked { cmake -S windows -B $buildDirectory -A $Architecture }
	Invoke-Checked { cmake --build $buildDirectory --config $Configuration }
	Invoke-Checked { ctest --test-dir $buildDirectory -C $Configuration --output-on-failure }
	# Clear package resources so old loose external dictionaries are never shipped.
	foreach ($folder in @('resources', 'dicts', 'external')) {
		Remove-Item (Join-Path $packageDirectory $folder) -Recurse -Force -ErrorAction SilentlyContinue
	}
	New-Item -ItemType Directory -Force "$packageDirectory/resources" | Out-Null
	$env:GOOS = 'windows'
	$env:GOARCH = if ($Architecture -eq 'ARM64') { 'arm64' } else { 'amd64' }
	$env:CGO_ENABLED = '0'
	if ($CoreExecutable) {
		Copy-Item (Resolve-Path $CoreExecutable).Path "$packageDirectory/TaosuCore.exe"
	} else {
		Invoke-Checked { go build -trimpath -ldflags $coreLinkFlags -o "$packageDirectory/TaosuCore.exe" ./cmd/taosu-core }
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
		Invoke-Checked { go build @queryBuildFlags -o "$packageDirectory/TaosuQuery.exe" ./cmd/taosu-query }
	}
	foreach ($binary in @('TaosuCore.exe', 'TaosuQuery.exe')) {
		$bytes = [IO.File]::ReadAllBytes((Join-Path $packageDirectory $binary))
		if ($bytes.Length -lt 64 -or $bytes[0] -ne 0x4d -or $bytes[1] -ne 0x5a) { throw "$binary 不是有效 PE 文件。" }
		$offset = [BitConverter]::ToInt32($bytes, 60)
		$machine = if ($Architecture -eq 'ARM64') { 0xaa64 } else { 0x8664 }
		if ($offset -lt 64 -or $offset -gt $bytes.Length - 6 -or [BitConverter]::ToUInt32($bytes, $offset) -ne 0x4550 -or [BitConverter]::ToUInt16($bytes, $offset + 4) -ne $machine) { throw "$binary 的 PE 架构与目标不匹配。" }
	}
	Remove-Item "$packageDirectory/licenses" -Recurse -Force -ErrorAction SilentlyContinue
	Invoke-Checked { python scripts/build/build-third-party-notices.py "$packageDirectory/ThirdPartyNotices.txt" }

	Copy-Item "$buildDirectory/$Configuration/taosu_cli.exe", "$buildDirectory/$Configuration/taosu_benchmark.exe" $packageDirectory
	Copy-Item "$buildDirectory/$Configuration/Taosu.dll" $packageDirectory
	Copy-Item "$buildDirectory/$Configuration/taosu_tsf_dll_tests.exe", "$buildDirectory/$Configuration/taosu_language_bar_tests.exe", "$buildDirectory/$Configuration/taosu_core_client_tests.exe", "$buildDirectory/$Configuration/taosu_host_tests.exe" $packageDirectory
	$packageBinaries = @('Taosu.dll', 'TaosuCore.exe', 'TaosuQuery.exe', 'taosu_cli.exe', 'taosu_benchmark.exe', 'taosu_tsf_dll_tests.exe', 'taosu_language_bar_tests.exe', 'taosu_core_client_tests.exe', 'taosu_host_tests.exe')
	Get-ChildItem $packageDirectory -File | Where-Object { $_.Extension -in @('.exe', '.dll') -and $_.Name -notin $packageBinaries } | Remove-Item
	Copy-Item scripts/deploy/register-windows.ps1, scripts/deploy/unregister-windows.ps1, scripts/deploy/install-windows.ps1, scripts/deploy/uninstall-windows.ps1, scripts/tests/smoke-windows.ps1 $packageDirectory
	@{ architecture = $Architecture; experimental = $true; service = '{8CAD2D91-42DC-4BA2-8EC9-0A76300F5772}' } | ConvertTo-Json | Set-Content -Encoding UTF8 "$packageDirectory/package.json"
	Write-Host "已构建 TSF DLL、核心调试程序及查询程序：$packageDirectory（请先在测试虚拟机验证）"
} finally {
	$env:GOOS = $previousGOOS
	$env:GOARCH = $previousGOARCH
	$env:CGO_ENABLED = $previousCGO
	Pop-Location
}
