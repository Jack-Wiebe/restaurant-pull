Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$script:Root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$script:PassCount = 0
$script:FailCount = 0

function Assert-True {
    param([bool]$Condition, [string]$Message)
    if ($Condition) {
        $script:PassCount++
        Write-Output "PASS: $Message"
    } else {
        $script:FailCount++
        Write-Output "FAIL: $Message"
    }
}

function Assert-Contains {
    param([string]$Text, [string]$Needle, [string]$Message)
    Assert-True -Condition ($Text.IndexOf($Needle, [System.StringComparison]::Ordinal) -ge 0) -Message $Message
}

function Assert-NotContains {
    param([string]$Text, [string]$Needle, [string]$Message)
    Assert-True -Condition ($Text.IndexOf($Needle, [System.StringComparison]::Ordinal) -lt 0) -Message $Message
}

function Assert-Equal {
    param($Expected, $Actual, [string]$Message)
    if ([object]::Equals($Expected, $Actual)) {
        $script:PassCount++
        Write-Output "PASS: $Message"
    } else {
        $script:FailCount++
        Write-Output "FAIL: $Message (expected '$Expected', got '$Actual')"
    }
}

function Invoke-MakeText {
    param([string[]]$MakeArgs)
    Push-Location $script:Root
    try {
        $output = & make @MakeArgs 2>&1
        $code = $LASTEXITCODE
        $text = ($output | Out-String)
        if ($code -ne 0) {
            throw "make $($MakeArgs -join ' ') failed with exit code $code`n$text"
        }
        return $text
    } finally {
        Pop-Location
    }
}

Write-Output '== Makefile platform dispatch =='

$winTest = Invoke-MakeText @('OS=Windows_NT', '-n', 'test')
Assert-Contains $winTest 'powershell -NoProfile -ExecutionPolicy Bypass -File scripts/contract-check.ps1' 'Windows test uses contract-check.ps1'
Assert-Contains $winTest 'powershell -NoProfile -ExecutionPolicy Bypass -File scripts/tests/ps-scripts.tests.ps1' 'Windows test uses full PowerShell invocation for script tests'
Assert-NotContains $winTest 'contract-check.sh' 'Windows test does not use contract-check.sh'

$unixTest = Invoke-MakeText @('OS=', '-n', 'test')
Assert-Contains $unixTest './scripts/contract-check.sh' 'Unix test uses contract-check.sh'
Assert-NotContains $unixTest 'contract-check.ps1' 'Unix test does not reference contract-check.ps1'
Assert-NotContains $unixTest 'ps-scripts.tests.ps1' 'Unix test does not run PowerShell script tests'

$winDev = Invoke-MakeText @('OS=Windows_NT', '-n', 'dev')
Assert-Contains $winDev 'powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1' 'Windows dev uses dev.ps1'
Assert-NotContains $winDev 'dev.sh' 'Windows dev does not use dev.sh'

$unixDev = Invoke-MakeText @('OS=', '-n', 'dev')
Assert-Contains $unixDev './scripts/dev.sh' 'Unix dev uses dev.sh'
Assert-NotContains $unixDev 'dev.ps1' 'Unix dev does not reference dev.ps1'

$winClean = Invoke-MakeText @('OS=Windows_NT', '-n', 'clean-local-data')
Assert-Contains $winClean 'Remove-Item' 'Windows clean-local-data uses Remove-Item'
Assert-Contains $winClean 'services/api/data/submissions.json' 'Windows clean-local-data targets submissions.json'
Assert-NotContains $winClean 'rm -f' 'Windows clean-local-data does not use rm -f'

$unixClean = Invoke-MakeText @('OS=', '-n', 'clean-local-data')
Assert-Contains $unixClean 'rm -f services/api/data/submissions.json' 'Unix clean-local-data uses rm -f'
Assert-NotContains $unixClean 'Remove-Item' 'Unix clean-local-data does not use Remove-Item'

Write-Output '== contract-check.ps1 helpers =='

$contractScript = Join-Path $script:Root 'scripts\contract-check.ps1'
Assert-True (Test-Path -LiteralPath $contractScript) 'scripts/contract-check.ps1 exists'
if (Test-Path -LiteralPath $contractScript) {
    . $contractScript

    $sample = "package: api`noutput: internal/api/generated.go`ngenerate:`n  models: true`n"
    $updated = Update-CodegenConfigContent -Content $sample -OutputPath 'C:\tmp\dir\generated.go'
    Assert-Contains $updated 'output: C:/tmp/dir/generated.go' 'config rewrite points output to temp path'
    Assert-Contains $updated 'package: api' 'config rewrite keeps package line'
    Assert-Contains $updated '  models: true' 'config rewrite keeps generate options'
    Assert-NotContains $updated 'output: internal/api/generated.go' 'config rewrite replaces original output line'

    $threw = $false
    try {
        Update-CodegenConfigContent -Content "package: api`n" -OutputPath 'x' | Out-Null
    } catch {
        $threw = $true
    }
    Assert-True $threw 'config rewrite rejects a config without an output line'

    $tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("restaurant-pull-ps-test-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp -Force | Out-Null
    try {
        $src = Join-Path $tmp 'src.yaml'
        $dst = Join-Path $tmp 'temp-config.yaml'
        $generated = Join-Path $tmp 'generated.go'
        [System.IO.File]::WriteAllText($src, $sample)
        Write-CodegenConfig -SourceConfigPath $src -OutputConfigPath $dst -GeneratedOutputPath $generated
        $srcAfter = [System.IO.File]::ReadAllText($src)
        $dstAfter = [System.IO.File]::ReadAllText($dst)
        Assert-Equal $sample $srcAfter 'Write-CodegenConfig leaves source config untouched'
        $expectedOutputLine = 'output: ' + ($generated -replace '\\', '/')
        Assert-Contains $dstAfter $expectedOutputLine 'Write-CodegenConfig writes rewritten temp config'

        $a = Join-Path $tmp 'a.txt'
        $b = Join-Path $tmp 'b.txt'
        $c = Join-Path $tmp 'c.txt'
        [System.IO.File]::WriteAllLines($a, @('line1', 'line2'))
        [System.IO.File]::WriteAllLines($b, @('line1', 'line2'))
        [System.IO.File]::WriteAllLines($c, @('line1', 'changed'))
        $equalResult = Compare-ContractOutput -ExpectedPath $a -ActualPath $b
        Assert-True $equalResult.Equal 'identical files compare equal'
        Assert-Equal '' $equalResult.Diff 'identical files produce no diff text'
        $diffResult = Compare-ContractOutput -ExpectedPath $a -ActualPath $c
        Assert-True (-not $diffResult.Equal) 'changed files compare different'
        Assert-Contains $diffResult.Diff '+changed' 'mismatch diff includes the changed line'
        Assert-Contains $diffResult.Diff '-line2' 'mismatch diff includes the removed line'
    } finally {
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
}

Write-Output '== dev.ps1 helpers =='

$devScript = Join-Path $script:Root 'scripts\dev.ps1'
Assert-True (Test-Path -LiteralPath $devScript) 'scripts/dev.ps1 exists'
if (Test-Path -LiteralPath $devScript) {
    . $devScript

    $defaults = Get-DevSettings -ApiAddr '' -WebHost '' -WebPort ''
    Assert-Equal '127.0.0.1:8080' $defaults.ApiAddr 'dev default API_ADDR'
    Assert-Equal '127.0.0.1' $defaults.WebHost 'dev default WEB_HOST'
    Assert-Equal '3000' $defaults.WebPort 'dev default WEB_PORT'
    Assert-Equal 'http://127.0.0.1:8080' $defaults.ApiUrl 'dev default API URL'
    Assert-Equal 'http://127.0.0.1:3000' $defaults.WebUrl 'dev default Web URL'
    Assert-Equal 'http://127.0.0.1:8080' $defaults.GoApiUrl 'dev default GO_API_URL'

    $overrides = Get-DevSettings -ApiAddr '127.0.0.1:8099' -WebHost '0.0.0.0' -WebPort '3100'
    Assert-Equal '127.0.0.1:8099' $overrides.ApiAddr 'dev override API_ADDR'
    Assert-Equal '0.0.0.0' $overrides.WebHost 'dev override WEB_HOST'
    Assert-Equal '3100' $overrides.WebPort 'dev override WEB_PORT'
    Assert-Equal 'http://127.0.0.1:8099' $overrides.ApiUrl 'dev override API URL'
    Assert-Equal 'http://0.0.0.0:3100' $overrides.WebUrl 'dev override Web URL'
    Assert-Equal 'http://127.0.0.1:8099' $overrides.GoApiUrl 'dev override GO_API_URL'

    $mixed = Get-DevSettings -ApiAddr 'localhost:9000' -WebHost '' -WebPort '  '
    Assert-Equal 'localhost:9000' $mixed.ApiAddr 'dev mixed settings keep API override'
    Assert-Equal '127.0.0.1' $mixed.WebHost 'dev mixed settings keep host default'
    Assert-Equal '3000' $mixed.WebPort 'dev mixed settings treat whitespace port as unset'
}

Write-Output ''
Write-Output ("Tests: {0} passed, {1} failed" -f $script:PassCount, $script:FailCount)
if ($script:FailCount -gt 0) {
    exit 1
}
exit 0
