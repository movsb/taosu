$ErrorActionPreference = 'Stop'
$service = '{8CAD2D91-42DC-4BA2-8EC9-0A76300F5772}'
$architecture = [System.Runtime.InteropServices.RuntimeInformation]::ProcessArchitecture.ToString()
$base = Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) "Programs/Taosu/$architecture"
$statePath = Join-Path $base 'installation.json'
if (!(Test-Path $statePath -PathType Leaf)) { throw '没有找到此架构的桃酥安装记录。直接注册过构建目录时，请使用该目录的 unregister-windows.ps1。' }
$state = Get-Content -Raw $statePath | ConvertFrom-Json
if ($state.service -ine $service -or $state.architecture -ine $architecture -or $state.version -notmatch '^version-[0-9a-f]{32}$') { throw '安装记录不匹配，停止卸载。' }
$active = Join-Path $base $state.version
& (Join-Path $active 'unregister-windows.ps1') -PackageDirectory $active
# Only remove the installation pointer after successful profile removal. Loaded DLLs stay in place.
Remove-Item $statePath
Write-Host "已注销输入法。关闭所有应用并注销登录后，可手动删除 $base。"
Write-Host "个人词库保留在 $env:APPDATA/Taosu。"
