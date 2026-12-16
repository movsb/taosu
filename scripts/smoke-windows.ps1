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
	foreach ($test in @('taosu_host_tests.exe', 'taosu_tsf_dll_tests.exe', 'taosu_language_bar_tests.exe')) {
		$executable = Join-Path $package $test
		if (!(Test-Path $executable -PathType Leaf)) { throw "缺少测试程序：$test" }
		if ($test -eq 'taosu_tsf_dll_tests.exe') { & $executable (Join-Path $package 'Taosu.dll') }
		else { & $executable }
		if ($LASTEXITCODE -ne 0) { throw "$test 失败，退出码 $LASTEXITCODE" }
	}
	$core = Join-Path $package 'TaosuCore.exe'
	$identity = (Get-Content -Raw (Join-Path $package 'resources/CoreVersion.txt')).Trim()
	if ((Get-FileHash -Algorithm SHA256 $core).Hash.ToLower() -ne $identity) { throw '共享核心版本摘要不匹配。' }
	$fixture = Join-Path $temporary 'fixture'
	$userDirectory = Join-Path $temporary 'user'
	New-Item -ItemType Directory -Force "$fixture/resources", "$userDirectory/external" | Out-Null
	Copy-Item $core "$fixture/TaosuCore.exe"
	Copy-Item (Join-Path $package 'WubiExternalQuery.exe') "$fixture/WubiExternalQuery.exe"
	Copy-Item (Join-Path $package 'resources/CoreVersion.txt') "$fixture/resources/CoreVersion.txt"
	$utf8 = [Text.UTF8Encoding]::new($false)
	[IO.File]::WriteAllText("$fixture/resources/wubi86_jidian.txt", "你`twq`n好`tvbg`n", $utf8)
	[IO.File]::WriteAllText("$fixture/resources/pinyin_simp.txt", "你`tni`n好`thao`n", $utf8)
	[IO.File]::WriteAllText("$userDirectory/external/test.txt", "你好好`twvvb`n", $utf8)
	$clientTest = Join-Path $package 'taosu_core_client_tests.exe'
	& $clientTest --launch $fixture $userDirectory
	if ($LASTEXITCODE -ne 0) { throw 'C++ 与 Go 核心服务联动测试失败。' }
	$helper = Join-Path $package 'WubiExternalQuery.exe'
	$unicode = & $helper unicode command
	if ($LASTEXITCODE -ne 0) { throw 'Unicode 查询程序运行失败。' }
	$results = $unicode | ConvertFrom-Json
	if (!($results | Where-Object text -eq ([string][char]0x2318))) { throw 'Unicode 搜索没有返回预期字符。' }
	$cli = Join-Path $package 'taosu_cli.exe'
	$wubi = Join-Path $package 'resources/wubi86_jidian.txt'
	$pinyin = Join-Path $package 'resources/pinyin_simp.txt'
	$output = @('u?command', ':enter', 'p?ni3hao3', ':enter') | & $cli $package (Join-Path $temporary 'cli-user')
	if ($LASTEXITCODE -ne 0) { throw '输入核心联动测试失败。' }
	$text = $output -join "`n"
	if (!$text.Contains('commit: ' + [char]0x2318) -or !$text.Contains('commit: nǐhǎo')) { throw '查询或声调提交结果不匹配。' }
	Write-Host '通过：DLL 加载/卸载、语言栏接口、C++/Go 服务工作流、真实 Unicode 查询及核心提交。'
	Write-Host '本测试没有注册输入法；实际应用输入还需单独验证。'
} finally {
	if (Test-Path $temporary) {
		Get-ChildItem -Recurse -Path $temporary -Filter 'core-v2-*.json' | ForEach-Object {
			& (Join-Path $package 'taosu_core_client_tests.exe') --shutdown $_.FullName
		}
	}
	[Console]::OutputEncoding = $oldConsoleEncoding
	$OutputEncoding = $oldPipelineEncoding
	if (Test-Path $temporary) {
		for ($attempt = 0; $attempt -lt 100; $attempt++) {
			try { Remove-Item -Recurse -Force $temporary; break }
			catch { if ($attempt -eq 99) { throw }; Start-Sleep -Milliseconds 50 }
		}
	}
}
