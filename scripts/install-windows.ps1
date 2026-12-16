param([string]$PackageDirectory = $PSScriptRoot)
$ErrorActionPreference = 'Stop'
$service = '{8CAD2D91-42DC-4BA2-8EC9-0A76300F5772}'
$package = (Resolve-Path $PackageDirectory).Path
foreach ($required in @('Taosu.dll', 'TaosuCore.exe', 'WubiExternalQuery.exe', 'resources/wubi86_jidian.txt', 'resources/pinyin_simp.txt', 'resources/CoreVersion.txt', 'package.json', 'register-windows.ps1', 'unregister-windows.ps1')) {
	if (!(Test-Path (Join-Path $package $required) -PathType Leaf)) { throw "缺少完整安装文件：$required" }
}
$coreIdentity = (Get-Content -Raw (Join-Path $package 'resources/CoreVersion.txt')).Trim()
if ($coreIdentity -notmatch '^[0-9a-f]{64}$' -or (Get-FileHash -Algorithm SHA256 (Join-Path $package 'TaosuCore.exe')).Hash.ToLower() -ne $coreIdentity) { throw '共享核心版本摘要不匹配。' }
$manifest = Get-Content -Raw (Join-Path $package 'package.json') | ConvertFrom-Json
$architecture = (Get-ItemPropertyValue 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Environment' -Name PROCESSOR_ARCHITECTURE)
if ($architecture -ieq 'AMD64') { $architecture = 'X64' }
if ($manifest.service -ine $service -or $manifest.architecture -ine $architecture) { throw '包标识或架构不匹配，请安装与 Windows 系统架构一致的桃酥构建产物。' }
$base = Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) "Programs/Taosu/$architecture"
New-Item -ItemType Directory -Force $base | Out-Null
$statePath = Join-Path $base 'installation.json'
$previous = $null
if (Test-Path $statePath) {
	$previous = Get-Content -Raw $statePath | ConvertFrom-Json
	if ($previous.service -ine $service -or $previous.version -notmatch '^version-[0-9a-f]{32}$') { throw '现有安装记录无效，保留文件并停止更新。' }
}
$version = 'version-' + [Guid]::NewGuid().ToString('N')
$destination = Join-Path $base $version
$stateTemporary = Join-Path $base ('state-' + [Guid]::NewGuid().ToString('N') + '.tmp')
$stateBackup = $stateTemporary + '.bak'
$registered = $false
try {
	New-Item -ItemType Directory $destination | Out-Null
	foreach ($file in @('Taosu.dll', 'TaosuCore.exe', 'WubiExternalQuery.exe', 'package.json', 'register-windows.ps1', 'unregister-windows.ps1')) { Copy-Item (Join-Path $package $file) $destination }
	foreach ($folder in @('resources', 'licenses')) {
		if (Test-Path (Join-Path $package $folder) -PathType Container) { Copy-Item -Recurse (Join-Path $package $folder) $destination }
	}
	Copy-Item $PSCommandPath (Join-Path $destination 'install-windows.ps1')
	$uninstaller = Join-Path $PSScriptRoot 'uninstall-windows.ps1'
	if (Test-Path $uninstaller) { Copy-Item $uninstaller $destination }
	& (Join-Path $destination 'register-windows.ps1') -PackageDirectory $destination
	$registered = $true
	$state = @{ service = $service; architecture = $architecture; version = $version }
	[IO.File]::WriteAllText($stateTemporary, ($state | ConvertTo-Json), [Text.UTF8Encoding]::new($false))
	if (Test-Path $statePath) { [IO.File]::Replace($stateTemporary, $statePath, $stateBackup) }
	else { [IO.File]::Move($stateTemporary, $statePath) }
} catch {
	$failure = $_
	# Registration failure can partially remove the previous profile. Restore it when available.
	if ($previous) {
		$old = Join-Path $base $previous.version
		try { & (Join-Path $old 'register-windows.ps1') -PackageDirectory $old }
		catch { Write-Warning "旧版本恢复注册也失败：$_。保留所有版本目录供恢复。" }
	} elseif ($registered) {
		try { & (Join-Path $destination 'unregister-windows.ps1') -PackageDirectory $destination }
		catch { Write-Warning "新版本注销失败：$_。保留安装目录供恢复。" }
	}
	throw $failure
} finally {
	if (Test-Path $stateTemporary) { Remove-Item $stateTemporary }
	if (Test-Path $stateBackup) { Remove-Item $stateBackup }
}
Write-Host "已安装到 $destination。旧版本目录暂时保留，避免删除应用仍在使用的 DLL。"
Write-Host '已有应用可能继续使用旧版本，请关闭这些应用或注销登录后再测试新版本。'
