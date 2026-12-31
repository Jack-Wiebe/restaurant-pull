Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Update-CodegenConfigContent {
    param(
        [string]$Content,
        [string]$OutputPath
    )
    $normalized = $OutputPath -replace '\\', '/'
    $pattern = '(?m)^output:.*$'
    if (-not [regex]::IsMatch($Content, $pattern)) {
        throw "oapi-codegen config is missing an 'output:' line"
    }
    $replacement = ('output: ' + $normalized).Replace('$', '$$')
    return [regex]::Replace($Content, $pattern, $replacement)
}

function Write-CodegenConfig {
    param(
        [string]$SourceConfigPath,
        [string]$OutputConfigPath,
        [string]$GeneratedOutputPath
    )
    $content = [System.IO.File]::ReadAllText($SourceConfigPath)
    $updated = Update-CodegenConfigContent -Content $content -OutputPath $GeneratedOutputPath
    [System.IO.File]::WriteAllText($OutputConfigPath, $updated)
}

function Get-UnifiedDiffText {
    param(
        [string]$ExpectedPath,
        [string]$ActualPath
    )
    $git = Get-Command git -ErrorAction SilentlyContinue
    if ($null -ne $git) {
        $previous = $ErrorActionPreference
        $ErrorActionPreference = 'Continue'
        try {
            $lines = & $git.Source diff --no-index --no-color -- $ExpectedPath $ActualPath 2>$null
            $code = $LASTEXITCODE
        } finally {
            $ErrorActionPreference = $previous
        }
        if ($code -eq 1) {
            return (($lines | Out-String).TrimEnd())
        }
        if ($code -ne 0) {
            throw "git diff --no-index failed with exit code $code"
        }
    }
    $expectedLines = [System.IO.File]::ReadAllLines($ExpectedPath)
    $actualLines = [System.IO.File]::ReadAllLines($ActualPath)
    $diff = Compare-Object -ReferenceObject $expectedLines -DifferenceObject $actualLines
    $text = @()
    foreach ($entry in $diff) {
        $prefix = if ($entry.SideIndicator -eq '<=') { '- ' } else { '+ ' }
        $text += ($prefix + [string]$entry.InputObject)
    }
    return ($text -join "`n")
}

function Compare-ContractOutput {
    param(
        [string]$ExpectedPath,
        [string]$ActualPath
    )
    $expected = [System.IO.File]::ReadAllLines($ExpectedPath)
    $actual = [System.IO.File]::ReadAllLines($ActualPath)
    $same = ($expected.Length -eq $actual.Length)
    if ($same) {
        for ($i = 0; $i -lt $expected.Length; $i++) {
            if (-not [string]::Equals($expected[$i], $actual[$i], [System.StringComparison]::Ordinal)) {
                $same = $false
                break
            }
        }
    }
    if ($same) {
        return [pscustomobject]@{ Equal = $true; Diff = '' }
    }
    $diff = Get-UnifiedDiffText -ExpectedPath $ExpectedPath -ActualPath $ActualPath
    return [pscustomobject]@{ Equal = $false; Diff = $diff }
}

function Invoke-CheckedCommand {
    param(
        [string]$FilePath,
        [string[]]$Arguments,
        [string]$WorkingDirectory,
        [string]$Description
    )
    Push-Location -LiteralPath $WorkingDirectory
    try {
        & $FilePath @Arguments
        $code = $LASTEXITCODE
        if ($code -ne 0) {
            throw "$Description failed with exit code $code"
        }
    } finally {
        Pop-Location
    }
}

function Invoke-ContractCheck {
    param([string]$Root)
    $tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("restaurant-pull-contract-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp -Force | Out-Null
    try {
        $configPath = Join-Path $tmp 'oapi-codegen.yaml'
        $generatedGo = Join-Path $tmp 'generated.go'
        $generatedTs = Join-Path $tmp 'schema.d.ts'
        $openapiPath = Join-Path $Root 'contracts\openapi.yaml'

        Write-CodegenConfig -SourceConfigPath (Join-Path $Root 'services\api\oapi-codegen.yaml') -OutputConfigPath $configPath -GeneratedOutputPath $generatedGo

        Invoke-CheckedCommand -FilePath 'go' -Arguments @('tool', 'oapi-codegen', '-config', $configPath, $openapiPath) -WorkingDirectory (Join-Path $Root 'services\api') -Description 'Go API code generation'

        Invoke-CheckedCommand -FilePath 'pnpm' -Arguments @('exec', 'openapi-typescript', $openapiPath, '-o', $generatedTs) -WorkingDirectory (Join-Path $Root 'web') -Description 'TypeScript API schema generation'

        $ok = $true
        $goResult = Compare-ContractOutput -ExpectedPath (Join-Path $Root 'services\api\internal\api\generated.go') -ActualPath $generatedGo
        if (-not $goResult.Equal) {
            Write-Output 'services/api/internal/api/generated.go does not match regenerated output:'
            Write-Output $goResult.Diff
            $ok = $false
        }
        $tsResult = Compare-ContractOutput -ExpectedPath (Join-Path $Root 'web\src\lib\api\schema.d.ts') -ActualPath $generatedTs
        if (-not $tsResult.Equal) {
            Write-Output 'web/src/lib/api/schema.d.ts does not match regenerated output:'
            Write-Output $tsResult.Diff
            $ok = $false
        }
        if (-not $ok) {
            throw 'Generated files do not match contracts/openapi.yaml.'
        }
        Write-Output 'Generated Go and TypeScript API files match contracts/openapi.yaml.'
    } finally {
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
}

if ($MyInvocation.InvocationName -ne '.') {
    $root = Split-Path -Parent $PSScriptRoot
    Invoke-ContractCheck -Root $root
}
