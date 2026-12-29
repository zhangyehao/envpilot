param([string]$CorePath)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$fixture = Join-Path ([IO.Path]::GetTempPath()) ('envpilot-base-' + [guid]::NewGuid().ToString('N'))
$base = Join-Path $fixture 'chosen base'
$scripts = Join-Path $base 'Scripts'
$cfg = Join-Path $fixture 'cfg'
$entry = Join-Path $root 'envpilot.ps1'
$shellExe = (Get-Process -Id $PID).Path
$previous = @{}
foreach ($key in 'USERPROFILE','ENVPILOT_CONFIG_DIR','ENVPILOT_CORE','ENVPILOT_LANG','ENVPILOT_UPDATE_ORIGIN','ENVPILOT_MODE','TEST_BASE_SCENARIO') {
    $previous[$key] = [Environment]::GetEnvironmentVariable($key)
}
try {
    New-Item -Type Directory -Path $scripts, $cfg | Out-Null
    $conda = Join-Path $scripts 'conda.exe'
    & go build -o $conda (Join-Path $PSScriptRoot 'testdata/base.go')
    if ($LASTEXITCODE -ne 0) { throw 'Could not build the isolated base fixture.' }
    Copy-Item -LiteralPath $conda -Destination (Join-Path $scripts 'mamba.exe')
    $env:USERPROFILE = $fixture
    $env:ENVPILOT_CONFIG_DIR = $cfg
    $env:ENVPILOT_CORE = if ($CorePath) { $CorePath } else { Join-Path $root 'bin/envpilot-core.exe' }
    $env:ENVPILOT_LANG = 'en'
    $env:ENVPILOT_UPDATE_ORIGIN = 'manual'
    $env:ENVPILOT_MODE = 'online'
    $config = Join-Path $cfg 'config.yaml'
    [IO.File]::WriteAllText($config, "version: 1`nconda:`n  prefix: '$($base.Replace('\','/').Replace("'","''"))'`n")
    [IO.File]::WriteAllText((Join-Path $fixture '.condarc'), 'channels: [local]')
    foreach ($case in @(
        @('blocked', 'conda', 0, 'E_CONDA_CONSTRAINTS'),
        @('http', 'conda', 79, 'E_CONDA_PLAN'),
        @('error', 'mamba', 80, 'E_CONDA_APPLY'),
        @('unchanged', 'mamba', 81, 'E_CONDA_VERIFY'),
        @('ok', 'mamba', 0, '1.5.12 -> 2.10.0')
    )) {
        $env:TEST_BASE_SCENARIO = $case[0]
        $result = (& $shellExe -NoProfile -NonInteractive -File $entry update $case[1] -Yes -NonInteractive -Config $config 2>&1 | Out-String)
        if ($LASTEXITCODE -ne $case[2] -or -not $result.Contains($case[3])) {
            throw "Unexpected update for $($case[0]): $LASTEXITCODE, $result"
        }
        $raw = Get-Content -LiteralPath (Join-Path $cfg 'install-report.json') -Raw
        $report = $raw | ConvertFrom-Json
        if (!$report.finished_at -or $report.events.Count -ne 1 -or $report.events[0].component -ne $case[1] -or
            ($case[2] -ne 0 -and $report.events[0].status -ne 'failed') -or ($raw + $result).Contains('private-channel-fixture')) {
            throw "Unexpected or unsafe report: $($case[0])"
        }
    }
    $history = @(Get-ChildItem -LiteralPath (Join-Path $cfg 'updates/history') -File | ForEach-Object {
        Get-Content -LiteralPath $_.FullName -Raw | ConvertFrom-Json
    })
    if (($history.status | Sort-Object) -join ',' -ne 'blocked,failed,failed,failed,updated') { throw 'Unexpected Windows update history.' }
    $http = @($history | Where-Object { $_.error_code -eq 'E_CONDA_PLAN' })
    if ($http.Count -ne 1 -or $http[0].diagnostics[-1].stage -ne 'preview' -or $http[0].diagnostics[-1].reason -ne 'http' -or
        $http[0].diagnostics[-1].exit_code -ne 1 -or ($history | ConvertTo-Json -Depth 8).Contains('private-channel-fixture')) {
        throw 'Missing or unsafe Conda transaction diagnostics.'
    }
    Write-Output '[TEST] Windows base upgrades: blocked, failed, unchanged, verified'
} finally {
    foreach ($key in $previous.Keys) { [Environment]::SetEnvironmentVariable($key, $previous[$key]) }
    $resolved = [IO.Path]::GetFullPath($fixture)
    if ((Split-Path -Parent $resolved) -eq [IO.Path]::GetTempPath().TrimEnd('\','/') -and (Split-Path -Leaf $resolved) -match '^envpilot-base-[0-9a-f]{32}$') {
        Remove-Item -LiteralPath $resolved -Recurse -Force -ErrorAction SilentlyContinue
    }
}
