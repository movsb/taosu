param([string]$PackageDirectory = $PSScriptRoot)
$ErrorActionPreference = 'Stop'
$package = (Resolve-Path $PackageDirectory).Path
foreach ($required in @('Taosu.dll', 'TaosuCore.exe', 'TaosuQuery.exe', 'resources/wubi86_jidian.txt', 'resources/pinyin_simp.txt', 'package.json')) {
	if (!(Test-Path (Join-Path $package $required) -PathType Leaf)) { throw "缺少文件：$required。请指定完整的 Windows 构建产物目录。" }
}
$manifest = Get-Content -Raw (Join-Path $package 'package.json') | ConvertFrom-Json
if ($manifest.service -ine '{8CAD2D91-42DC-4BA2-8EC9-0A76300F5772}') { throw '包标识不是桃酥，停止注册。' }
$processArchitecture = (Get-ItemPropertyValue 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Environment' -Name PROCESSOR_ARCHITECTURE)
if ($processArchitecture -ieq 'AMD64') { $processArchitecture = 'X64' }
if ($manifest.architecture -ine $processArchitecture) {
	throw "请使用 $($manifest.architecture) Windows 测试包注册 DLL。当前系统是 $processArchitecture。"
}
$dll = Join-Path $package 'Taosu.dll'
$registration = Start-Process -FilePath "$env:WINDIR/System32/regsvr32.exe" -ArgumentList '/s', ('"' + $dll + '"') -Wait -PassThru
if ($registration.ExitCode -ne 0) { throw "注册失败（退出码 $($registration.ExitCode)）。DLL 和注册流程仍需 Windows 实机验证。" }
$activation = Start-Process -FilePath (Join-Path $package 'TaosuCore.exe') -ArgumentList '--activate', '--resources', ('"' + (Join-Path $package 'resources') + '"') -Wait -PassThru
if ($activation.ExitCode -ne 0) { throw "切换共享核心失败（退出码 $($activation.ExitCode)）。" }
Write-Host '已注册桃酥。请在 Windows 语言设置中添加/选择桃酥输入法；必要时注销再登录。'
Write-Host "注册直接引用此目录，请保留：$package"
