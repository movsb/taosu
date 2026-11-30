param([string]$PackageDirectory = $PSScriptRoot)
$ErrorActionPreference = 'Stop'
$package = (Resolve-Path $PackageDirectory).Path
$manifest = Get-Content -Raw (Join-Path $package 'package.json') | ConvertFrom-Json
$architecture = (Get-ItemPropertyValue 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Environment' -Name PROCESSOR_ARCHITECTURE)
if ($architecture -ieq 'AMD64') { $architecture = 'X64' }
if ($manifest.architecture -ine $architecture) { throw '请使用与 Windows 系统架构一致的测试包。' }
$temporary = Join-Path ([IO.Path]::GetTempPath()) ('taosu-smoke-' + [Guid]::NewGuid().ToString('N'))
$oldConsoleEncoding = [Console]::OutputEncoding
$oldPipelineEncoding = $OutputEncoding
try {
	[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
	$OutputEncoding = [Text.UTF8Encoding]::new($false)
	foreach ($test in @('taosu_tsf_dll_tests.exe', 'taosu_language_bar_tests.exe')) {
		$executable = Join-Path $package $test
		if (!(Test-Path $executable -PathType Leaf)) { throw "缺少测试程序：$test" }
		if ($test -eq 'taosu_tsf_dll_tests.exe') { & $executable (Join-Path $package 'Taosu.dll') }
		else { & $executable }
		if ($LASTEXITCODE -ne 0) { throw "$test 失败，退出码 $LASTEXITCODE" }
	}
	$helper = Join-Path $package 'WubiExternalQuery.exe'
	$unicode = & $helper unicode command
	if ($LASTEXITCODE -ne 0) { throw 'Unicode 查询程序运行失败。' }
	$results = $unicode | ConvertFrom-Json
	if (!($results | Where-Object text -eq ([string][char]0x2318))) { throw 'Unicode 搜索没有返回预期字符。' }
	$cli = Join-Path $package 'taosu_cli.exe'
	$wubi = Join-Path $package 'resources/wubi86_jidian.txt'
	$pinyin = Join-Path $package 'resources/pinyin_simp.txt'
	$output = @('u?command', ':enter', 'p?ni3hao3', ':enter') | & $cli $wubi $pinyin $temporary $helper
	if ($LASTEXITCODE -ne 0) { throw '输入核心联动测试失败。' }
	$text = $output -join "`n"
	if (!$text.Contains('commit: ' + [char]0x2318) -or !$text.Contains('commit: nǐhǎo')) { throw '查询或声调提交结果不匹配。' }
	Write-Host '通过：DLL 加载/卸载、语言栏接口、真实 Unicode 查询及核心提交。'
	Write-Host '本测试没有注册输入法；实际应用输入还需单独验证。'
} finally {
	[Console]::OutputEncoding = $oldConsoleEncoding
	$OutputEncoding = $oldPipelineEncoding
	if (Test-Path $temporary) { Remove-Item -Recurse -Force $temporary }
}
