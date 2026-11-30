param([string]$PackageDirectory = $PSScriptRoot)
$ErrorActionPreference = 'Stop'
$package = (Resolve-Path $PackageDirectory).Path
$manifestPath = Join-Path $package 'package.json'
$dll = Join-Path $package 'Taosu.dll'
if (!(Test-Path $manifestPath -PathType Leaf) -or !(Test-Path $dll -PathType Leaf)) { throw '请指定原来注册的完整构建产物目录。' }
$manifest = Get-Content -Raw $manifestPath | ConvertFrom-Json
if ($manifest.service -ine '{8CAD2D91-42DC-4BA2-8EC9-0A76300F5772}') { throw '包标识不是桃酥，停止注销。' }
$processArchitecture = (Get-ItemPropertyValue 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Environment' -Name PROCESSOR_ARCHITECTURE)
if ($processArchitecture -ieq 'AMD64') { $processArchitecture = 'X64' }
if ($manifest.architecture -ine $processArchitecture) { throw "请使用 $($manifest.architecture) Windows 测试包注销 DLL。" }
$registration = Start-Process -FilePath "$env:WINDIR/System32/regsvr32.exe" -ArgumentList '/u /s', ('"' + $dll + '"') -Wait -PassThru
if ($registration.ExitCode -ne 0) { throw "注销失败（退出码 $($registration.ExitCode)），保留文件供重试。" }
Write-Host '已注销桃酥，个人词库保留。注销登录并关闭使用过输入法的应用后，可手动删除构建产物目录。'
