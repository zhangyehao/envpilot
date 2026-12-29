param([switch]$Child, [string]$Fixture)
$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent $PSScriptRoot
if (-not $Child) {
    $fixturePath = Join-Path ([IO.Path]::GetTempPath()) ('envpilot-config-' + [guid]::NewGuid().ToString('N'))
    $previousProfile = $env:USERPROFILE
    try {
        $env:USERPROFILE = $fixturePath
        $executable = (Get-Process -Id $PID).Path
        & $executable -NoProfile -File $PSCommandPath -Child -Fixture $fixturePath
        if ($LASTEXITCODE -ne 0) { throw 'Configuration integration test failed.' }
    } finally {
        $env:USERPROFILE = $previousProfile
        $resolved = [IO.Path]::GetFullPath($fixturePath)
        $temporary = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
        if (-not $resolved.StartsWith($temporary, [StringComparison]::OrdinalIgnoreCase)) { throw 'Unsafe fixture cleanup path.' }
        Remove-Item -LiteralPath $resolved -Recurse -Force -ErrorAction SilentlyContinue
    }
    return
}
if ([IO.Path]::GetFullPath($HOME) -ne [IO.Path]::GetFullPath($Fixture)) { throw 'Test did not isolate HOME.' }
$env:ENVPILOT_CONFIG_DIR = Join-Path $HOME '.config/envpilot'
$env:ENVPILOT_LANG = 'en'
$env:ENVPILOT_PROFILE = Join-Path $HOME 'Documents/PowerShell/Microsoft.PowerShell_profile.ps1'
New-Item -ItemType Directory -Force -Path (Split-Path -Parent $env:ENVPILOT_PROFILE) | Out-Null
$original = '# user profile' + "`n" + 'function Existing-CustomFunction { "original" }' + "`n"
[IO.File]::WriteAllText($env:ENVPILOT_PROFILE, $original)
& "$Root/envpilot.ps1" init -Lang en
& "$Root/envpilot.ps1" config validate
$localized = & "$Root/envpilot.ps1" plan -Lang zh-CN | Out-String
if ($localized -notmatch '配置文件') { throw 'Chinese plan is missing.' }
& "$Root/envpilot.ps1" apply -Yes -NonInteractive
$report = Get-Content -LiteralPath (Join-Path $env:ENVPILOT_CONFIG_DIR 'install-report.json') -Raw | ConvertFrom-Json
if ($report.action -ne 'apply' -or !$report.finished_at -or $report.events[0].component -ne 'apply-shell') { throw 'Shell-only apply report is incomplete.' }
$first = [IO.File]::ReadAllText($env:ENVPILOT_PROFILE)
if (-not $first.StartsWith($original)) { throw 'Original profile was changed.' }
if ($first -notmatch '# >>> envpilot >>>') { throw 'Apply did not install the managed loader.' }
& "$Root/envpilot.ps1" apply -Yes -NonInteractive
if ([IO.File]::ReadAllText($env:ENVPILOT_PROFILE) -ne $first) { throw 'Repeated apply changed the profile.' }
. $env:ENVPILOT_PROFILE
if ((Existing-CustomFunction) -ne 'original') { throw 'Original command was lost.' }
$configFile = Join-Path $env:ENVPILOT_CONFIG_DIR 'config.yaml'
$updatedYaml = [IO.File]::ReadAllText($configFile).Replace('proxy_port: 42290','proxy_port: 43000')
[IO.File]::WriteAllText($configFile,$updatedYaml)
$effective = & "$Root/envpilot.ps1" config show | ConvertFrom-Json
if ($effective.config.mihomo.proxy_port -ne 43000) { throw 'Generated environment masked an edited YAML value.' }
$editFile = Join-Path $Fixture 'alternate policy.yaml'
[IO.File]::WriteAllText($editFile, "updates: {auto_apply: true}")
$oldEditor = $env:EDITOR
try {
    $env:EDITOR = Join-Path $Fixture 'edit policy.ps1'
    [IO.File]::WriteAllText($env:EDITOR, '[IO.File]::WriteAllText($args[0], "updates: {auto_apply: true, policies: {git: {auto_apply: false}}}")')
    $edited = & "$Root/envpilot.ps1" config edit -Config $editFile | Out-String
    if ($LASTEXITCODE -ne 0 -or $edited -notmatch 'git: check only') { throw "Edit did not verify the saved Git rule: $edited" }
} finally { $env:EDITOR = $oldEditor }
$updateStatus = & "$Root/envpilot.ps1" updates status -Json | ConvertFrom-Json
if (-not $updateStatus.PSObject.Properties['next_check']) { throw 'Update status JSON is missing.' }
$history = & "$Root/envpilot.ps1" updates history -Json | Out-String
if ($history.Trim() -ne '[]') { throw 'Fresh update history is not empty.' }
$core = Join-Path $Root 'bin/envpilot-core.exe'
$historyID = & $core history-begin git --root $Root --config $configFile
& $core history-finish $historyID 1 --root $Root --config $configFile
$events = @(& "$Root/envpilot.ps1" updates history -Days 30 -HistoryComponent git -Json | ConvertFrom-Json)
if ($events.Count -ne 1 -or $events[0].status -ne 'failed') { throw 'PowerShell history filter lost a failed operation.' }
& "$Root/envpilot.ps1" shell remove
if ([IO.File]::ReadAllText($env:ENVPILOT_PROFILE) -ne $original) { throw 'Shell removal changed user content.' }
& "$Root/envpilot.ps1" snapshot
$snapshot = [IO.File]::ReadAllText((Join-Path $env:ENVPILOT_CONFIG_DIR 'latest-snapshot')).Trim()
[IO.File]::WriteAllText($configFile, 'version: [')
$preview = & "$Root/envpilot.ps1" restore $snapshot -Preview | Out-String
if (-not $preview.Contains($configFile) -or [IO.File]::ReadAllText($configFile) -ne 'version: [') { throw 'Recovery preview changed or missed the damaged configuration.' }
& "$Root/envpilot.ps1" restore $snapshot
if ([IO.File]::ReadAllText($configFile) -ne $updatedYaml) { throw 'Snapshot did not recover the selected configuration.' }
Write-Output '[TEST] configuration and shell integration passed'
