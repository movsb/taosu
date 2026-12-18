param([ValidateSet('x64', 'ARM64')][string]$Architecture = 'x64')
$ErrorActionPreference = 'Stop'
$repo = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
$logDirectory = Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'Taosu/logs'
New-Item -ItemType Directory -Force $logDirectory | Out-Null
$log = Join-Path $logDirectory 'reload.log'
$guard = [Threading.Mutex]::new($false, "Local\TaosuReload-$Architecture")
$acquired = $false
$transcript = $false
try {
	try { $acquired = $guard.WaitOne(0) } catch [Threading.AbandonedMutexException] { $acquired = $true }
	if (!$acquired) { throw '此架构的桃酥更新已经在运行。' }
	Start-Transcript -Path $log -Append | Out-Null
	$transcript = $true
	& (Join-Path $repo 'scripts/build/build-windows.ps1') -Architecture $Architecture
	$package = Join-Path $repo "build/windows-$($Architecture.ToLower())"
	& (Join-Path $package 'install-windows.ps1') -PackageDirectory $package
	Write-Host '构建与注册完成。已打开的应用可能仍使用旧 DLL，请关闭应用或注销登录后验证。'
} finally {
	if ($transcript) { Stop-Transcript | Out-Null }
	if ($acquired) { $guard.ReleaseMutex() }
	$guard.Dispose()
}
