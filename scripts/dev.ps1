Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Get-DevSettings {
    param(
        [string]$ApiAddr,
        [string]$WebHost,
        [string]$WebPort
    )
    $resolvedApi = if ([string]::IsNullOrWhiteSpace($ApiAddr)) { '127.0.0.1:8080' } else { $ApiAddr.Trim() }
    $resolvedHost = if ([string]::IsNullOrWhiteSpace($WebHost)) { '127.0.0.1' } else { $WebHost.Trim() }
    $resolvedPort = if ([string]::IsNullOrWhiteSpace($WebPort)) { '3000' } else { $WebPort.Trim() }
    if ($resolvedPort -notmatch '^\d+$') {
        throw "WEB_PORT must be numeric, got '$resolvedPort'"
    }
    $apiUrl = "http://$resolvedApi"
    return [pscustomobject]@{
        ApiAddr = $resolvedApi
        WebHost = $resolvedHost
        WebPort = $resolvedPort
        ApiUrl = $apiUrl
        WebUrl = "http://${resolvedHost}:${resolvedPort}"
        GoApiUrl = $apiUrl
    }
}

function Invoke-DevBuild {
    param(
        [string]$Root,
        [string]$OutputPath
    )
    Push-Location -LiteralPath (Join-Path $Root 'services\api')
    try {
        & go build -o $OutputPath ./cmd/server | Out-Host
        $code = $LASTEXITCODE
        if ($code -ne 0) {
            throw "API build failed with exit code $code"
        }
    } finally {
        Pop-Location
    }
}

function Start-DevProcess {
    param(
        [string]$FilePath,
        [string[]]$Arguments,
        [string]$WorkingDirectory,
        [hashtable]$Environment
    )
    $saved = @{}
    foreach ($key in $Environment.Keys) {
        $saved[$key] = [System.Environment]::GetEnvironmentVariable($key, 'Process')
        [System.Environment]::SetEnvironmentVariable($key, [string]$Environment[$key], 'Process')
    }
    try {
        return Start-Process -FilePath $FilePath -ArgumentList $Arguments -WorkingDirectory $WorkingDirectory -PassThru -NoNewWindow
    } finally {
        foreach ($key in $saved.Keys) {
            [System.Environment]::SetEnvironmentVariable($key, $saved[$key], 'Process')
        }
    }
}

function Stop-DevProcessTree {
    param($Process)
    if ($null -eq $Process) {
        return
    }
    try {
        if ($Process.HasExited) {
            return
        }
        if ($env:OS -eq 'Windows_NT') {
            $previous = $ErrorActionPreference
            $ErrorActionPreference = 'Continue'
            try {
                & taskkill.exe /PID $Process.Id /T /F 2>$null | Out-Null
            } finally {
                $ErrorActionPreference = $previous
            }
        } else {
            Stop-Process -Id $Process.Id -Force -ErrorAction SilentlyContinue
        }
    } catch {
        # Process already gone.
    }
}

function Remove-DevTempDir {
    param([string]$Path)
    for ($i = 0; $i -lt 15; $i++) {
        if (-not (Test-Path -LiteralPath $Path)) {
            return
        }
        try {
            Remove-Item -LiteralPath $Path -Recurse -Force -ErrorAction Stop
            return
        } catch {
            Start-Sleep -Milliseconds 200
        }
    }
    Remove-Item -LiteralPath $Path -Recurse -Force -ErrorAction SilentlyContinue
}

function Invoke-Dev {
    param([string]$Root)
    $settings = Get-DevSettings -ApiAddr $env:API_ADDR -WebHost $env:WEB_HOST -WebPort $env:WEB_PORT
    $isWindows = ($env:OS -eq 'Windows_NT')
    $tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("restaurant-pull-dev-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmpDir -Force | Out-Null

    $apiProcess = $null
    $webProcess = $null
    try {
        $apiName = if ($isWindows) { 'restaurant-pull-api.exe' } else { 'restaurant-pull-api' }
        $apiExe = Join-Path $tmpDir $apiName
        Invoke-DevBuild -Root $Root -OutputPath $apiExe

        $apiArgs = @('-addr', $settings.ApiAddr, '-fixtures', '../../fixtures', '-data', 'data/submissions.json')
        $apiProcess = Start-DevProcess -FilePath $apiExe -Arguments $apiArgs -WorkingDirectory (Join-Path $Root 'services\api') -Environment @{}

        if ($isWindows) {
            $webFilePath = 'cmd.exe'
            $webArgs = @('/d', '/c', "pnpm exec next dev -H $($settings.WebHost) -p $($settings.WebPort)")
        } else {
            $webFilePath = 'pnpm'
            $webArgs = @('exec', 'next', 'dev', '-H', $settings.WebHost, '-p', $settings.WebPort)
        }
        $webProcess = Start-DevProcess -FilePath $webFilePath -Arguments $webArgs -WorkingDirectory (Join-Path $Root 'web') -Environment @{ GO_API_URL = $settings.GoApiUrl }

        [Console]::Out.WriteLine("API: $($settings.ApiUrl)")
        [Console]::Out.WriteLine("Web: $($settings.WebUrl)")

        while ($true) {
            if ($apiProcess.HasExited -or $webProcess.HasExited) {
                break
            }
            Start-Sleep -Milliseconds 200
        }

        $exitCode = 0
        if ($apiProcess.HasExited -and $apiProcess.ExitCode -ne 0) {
            $exitCode = $apiProcess.ExitCode
        }
        if ($webProcess.HasExited -and $webProcess.ExitCode -ne 0) {
            $exitCode = $webProcess.ExitCode
        }
        return $exitCode
    } finally {
        Stop-DevProcessTree -Process $webProcess
        Stop-DevProcessTree -Process $apiProcess
        Remove-DevTempDir -Path $tmpDir
    }
}

if ($MyInvocation.InvocationName -ne '.') {
    $root = Split-Path -Parent $PSScriptRoot
    $code = Invoke-Dev -Root $root
    exit $code
}
