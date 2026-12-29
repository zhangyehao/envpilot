[CmdletBinding()]
param(
    [Parameter(Position=0)]
    [string]$Command = "help",

    [Parameter(Position=1)]
    [string]$Component = "all",

    [Parameter(Position=2)]
    [string]$Value,

    [Parameter(Position=3)]
    [string]$Value2,

    [ValidateSet("online","offline")]
    [string]$Mode = "online",

    [string]$Prefix = (Join-Path $HOME "software"),
    [string]$AssetPath,
    [Alias("-yes")]
    [switch]$Yes,
    [switch]$Upgrade,
    [Alias("-lang")][string]$Lang,
    [Alias("-config")][string]$Config,
    [Alias("-non-interactive")][switch]$NonInteractive,
    [Alias("v","-version")][switch]$Version,
    [Alias("h","-help")][switch]$Help,
    [Alias("-preview")][switch]$Preview,
    [Alias("-codex-preferences")][switch]$CodexPreferences,
    [Alias("-portable")][switch]$Portable,
    [Alias("-policy")][ValidateSet("check","nightly")][string]$Policy,
    [Alias("-days")][int]$Days = 30,
    [Alias("-json")][switch]$Json,
    [Alias("-component")][string]$HistoryComponent,
    [Alias("-host")][string]$HistoryHost,
    [Alias("-scope")][ValidateSet("all","current")][string]$HistoryScope,
    [Alias("-network")][ValidateSet("auto","direct","proxy")][string]$Network,
    [Alias("-file")][string]$SubscriptionFile,
    [Parameter(ValueFromRemainingArguments=$true)][string[]]$CommandArgs
)

$Script:Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$Script:ConfigDir = if ($env:ENVPILOT_CONFIG_DIR) { $env:ENVPILOT_CONFIG_DIR } else { Join-Path $HOME ".config/envpilot" }
$Script:StateFile = Join-Path $Script:ConfigDir "state.ps1.txt"
$Script:RollbackLog = Join-Path $Script:ConfigDir "rollback.ps1.tsv"
$Script:BaselineDir = Join-Path $Script:ConfigDir "baseline"
$Script:BaselineFile = Join-Path $Script:BaselineDir "baseline.tsv"
$Script:RepoRootFile = Join-Path $Script:ConfigDir "repo-root"
$Script:ReportFile = Join-Path $Script:ConfigDir "install-report.json"
$Script:RunId = Get-Date -Format "yyyyMMddHHmmss"
$Script:Upgrade = $Upgrade.IsPresent
$Script:ExplicitParameters = @{} + $PSBoundParameters
$Script:PreviousEnv = @{}
$Script:PreviousOverrides = $env:ENVPILOT_OVERRIDES
$Script:ConfigApply = $env:EP_CONFIG_APPLY -eq "1"
$Script:Events = @()
$Script:Platform = $null

function Write-Info { param([string]$Message) Write-Host "[INFO] $(Convert-EnvpilotMessage $Message)" }
function Write-Warn { param([string]$Message) Write-Warning (Convert-EnvpilotMessage $Message) }
function Stop-Envpilot { param([string]$Message) throw "[ERROR] $(Convert-EnvpilotMessage $Message)" }

function Initialize-Envpilot {
    New-Item -ItemType Directory -Force -Path $Script:ConfigDir | Out-Null
    New-Item -ItemType Directory -Force -Path (Join-Path $Script:ConfigDir "logs") | Out-Null
    [System.IO.File]::WriteAllText($Script:RepoRootFile, $Script:Root + [Environment]::NewLine, [System.Text.UTF8Encoding]::new($false))
}

function Test-Command {
    param([string]$Name)
    $null -ne (Get-Command $Name -ErrorAction SilentlyContinue)
}

function Get-EnvpilotPlatform {
    $arch = switch ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()) {
        "X64" { "amd64" }
        "Arm64" { "arm64" }
        default { $_.ToLowerInvariant() }
    }
    [pscustomobject]@{
        OS = "windows"
        Arch = $arch
        Shell = "powershell"
        IsRoot = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
        Prefix = $Prefix
    }
}

function Confirm-Step {
    param([string]$Prompt, [bool]$DefaultYes = $false)
    if ($Script:ConfigApply) { return $DefaultYes }
    if ($NonInteractive -and -not ($Yes -and $DefaultYes)) { throw "E_INPUT_REQUIRED: $Prompt" }
    if ($Yes -and $DefaultYes) { return $true }
    $Prompt = Convert-EnvpilotMessage $Prompt
    $suffix = if ($DefaultYes) { "[Y/n]" } else { "[y/N]" }
    while ($true) {
        $answer = Read-Host "$Prompt $suffix"
        if ([string]::IsNullOrWhiteSpace($answer)) { return $DefaultYes }
        switch -Regex ($answer) {
            "^(y|yes|是)$" { return $true }
            "^(n|no|否)$" { return $false }
            default { Write-Host "Please answer yes or no." }
        }
    }
}

function Backup-File {
    param([string]$Path)
    if (-not (Test-Path -LiteralPath $Path)) { return }
    $backup = "$Path.bak.$Script:RunId"
    Copy-Item -LiteralPath $Path -Destination $backup -Force
    "$Path`t$backup" | Add-Content -LiteralPath $Script:RollbackLog
    Write-Info "Backed up $Path -> $backup"
}

function Add-ReportEvent {
    param([string]$Component, [string]$Status, [string]$Message, [string]$Version = "", [string]$Source = "", [string]$Path = "")
    $Script:Events += [pscustomobject]@{
        component = $Component
        status = $Status
        message = $Message
        version = $Version
        source = $Source
        path = $Path
        time = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
    }
}

function Save-Report {
    param([string]$Action, [string]$RequestedComponent)
    $report = [pscustomobject]@{
        run_id = $Script:RunId
        action = $Action
        requested_component = $RequestedComponent
        mode = $Mode
        prefix = $Prefix
        platform = $Script:Platform
        events = $Script:Events
        finished_at = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
    }
    $temporary = "$Script:ReportFile.$([Guid]::NewGuid().ToString('N')).tmp"
    try {
        $report | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $temporary -Encoding UTF8
        if ([IO.File]::Exists($Script:ReportFile)) {
            [IO.File]::Replace($temporary, $Script:ReportFile, "$temporary.previous")
        } else { [IO.File]::Move($temporary, $Script:ReportFile) }
    } finally { Remove-Item -LiteralPath $temporary, "$temporary.previous" -ErrorAction SilentlyContinue }
}

function Mark-StateDone { param([string]$Name) "$Name=done:$(Get-Date -Format o)" | Add-Content -LiteralPath $Script:StateFile }
function Test-StateDone { param([string]$Name) (Test-Path $Script:StateFile) -and (Select-String -LiteralPath $Script:StateFile -Pattern "^$Name=done:" -Quiet) }

function Invoke-EnvpilotDownload {
    param([string]$Url, [string]$Destination)
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $Destination) | Out-Null
    Invoke-WebRequest -Uri $Url -OutFile $Destination -UseBasicParsing
}

function Find-CachedAsset {
    param([string]$Pattern)
    $downloads = Join-Path $Script:Root "downloads"
    $asset = Get-ChildItem -LiteralPath $downloads -File -Filter $Pattern -ErrorAction SilentlyContinue | Sort-Object Name -Descending | Select-Object -First 1
    if ($asset) { return $asset.FullName }
    return $null
}

function Find-OfflineAsset {
    param([string]$Pattern)
    if ($AssetPath) {
        if (-not (Test-Path -LiteralPath $AssetPath)) { Stop-Envpilot "--asset-path does not exist: $AssetPath" }
        return $AssetPath
    }
    $asset = Find-CachedAsset $Pattern
    if (-not $asset) { Stop-Envpilot "Offline asset not found in downloads/: $Pattern" }
    return $asset
}

function Get-MihomoDataUrl {
    param([string]$Name)
    switch ($Name) {
        "country.mmdb" { return "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/country.mmdb" }
        "geoip.metadb" { return "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geoip.metadb" }
        default { Stop-Envpilot "No mihomo data asset rule for $Name" }
    }
}

function Install-MihomoDataAsset {
    param([string]$Name, [string]$ConfigDir)
    New-Item -ItemType Directory -Force -Path $ConfigDir | Out-Null
    $target = Join-Path $ConfigDir $Name
    $source = $null
    if ($Mode -eq "offline") {
        # -AssetPath names the engine archive, never a geodata file.
        $source = Find-CachedAsset $Name
        if (-not $source) { Stop-Envpilot "Offline asset not found in downloads/: $Name" }
    } else {
        $source = Find-CachedAsset $Name
        if ($source) {
            Write-Info "Using bundled downloads/ mihomo data asset before network: $source"
        } else {
            $source = Get-MihomoDataUrl $Name
        }
    }
    Write-Info "Geodata asset: $Name"
    Write-Info "Source: $source"
    Write-Info "Target: $target"
    Backup-File $target
    if ($source -match "^https?://") {
        $tmp = Join-Path ([System.IO.Path]::GetTempPath()) "envpilot-mihomo-data.tmp"
        Invoke-EnvpilotDownload $source $tmp
        Move-Item -LiteralPath $tmp -Destination $target -Force
    } else {
        Copy-Item -LiteralPath $source -Destination $target -Force
    }
}

function Install-MihomoDataAssets {
    param([string]$ConfigDir)
    Install-MihomoDataAsset -Name "country.mmdb" -ConfigDir $ConfigDir
    Install-MihomoDataAsset -Name "geoip.metadb" -ConfigDir $ConfigDir
}

function Get-MihomoBin {
    return (Join-Path $HOME "software/mihomo/mihomo.exe")
}

function Test-EnvpilotPort {
    param([string]$Port)
    if ($Port -notmatch '^\d+$') { return $false }
    $number = [int]$Port
    return ($number -ge 1 -and $number -le 65535)
}

function Get-MihomoConfigPath {
    return (Join-Path $HOME ".config/mihomo/config.yaml")
}

function Get-MihomoProxyPort {
    if (Test-EnvpilotPort $env:MIHOMO_PROXY_PORT) { return [int]$env:MIHOMO_PROXY_PORT }
    $local = Join-Path $Script:ConfigDir "profile.local.ps1"
    if (Test-Path -LiteralPath $local) {
        $match = Select-String -LiteralPath $local -Pattern '^\s*\$env:MIHOMO_PROXY_PORT\s*=\s*[''"]?(\d+)' | Select-Object -Last 1
        if ($match -and (Test-EnvpilotPort $match.Matches[0].Groups[1].Value)) { return [int]$match.Matches[0].Groups[1].Value }
        $legacy = Select-String -LiteralPath $local -Pattern '^\s*\$EnvpilotProxyPort\s*=\s*(\d+)' | Select-Object -Last 1
        if ($legacy -and (Test-EnvpilotPort $legacy.Matches[0].Groups[1].Value)) { return [int]$legacy.Matches[0].Groups[1].Value }
    }
    $config = Get-MihomoConfigPath
    if (Test-Path -LiteralPath $config) {
        $match = Select-String -LiteralPath $config -Pattern '^\s*mixed-port:\s*(\d+)\s*$' | Select-Object -Last 1
        if ($match -and (Test-EnvpilotPort $match.Matches[0].Groups[1].Value)) { return [int]$match.Matches[0].Groups[1].Value }
    }
    return 42290
}

function Get-MihomoApiPort {
    if (Test-EnvpilotPort $env:MIHOMO_API_PORT) { return [int]$env:MIHOMO_API_PORT }
    $local = Join-Path $Script:ConfigDir "profile.local.ps1"
    if (Test-Path -LiteralPath $local) {
        $match = Select-String -LiteralPath $local -Pattern '^\s*\$env:MIHOMO_API_PORT\s*=\s*[''"]?(\d+)' | Select-Object -Last 1
        if ($match -and (Test-EnvpilotPort $match.Matches[0].Groups[1].Value)) { return [int]$match.Matches[0].Groups[1].Value }
    }
    $config = Get-MihomoConfigPath
    if (Test-Path -LiteralPath $config) {
        $match = Select-String -LiteralPath $config -Pattern '^\s*external-controller:\s*(?:127\.0\.0\.1|localhost):(\d+)\s*$' | Select-Object -Last 1
        if ($match -and (Test-EnvpilotPort $match.Matches[0].Groups[1].Value)) { return [int]$match.Matches[0].Groups[1].Value }
    }
    return 60290
}

function Assert-MihomoPorts {
    param([string]$ProxyPort, [string]$ApiPort)
    if (-not (Test-EnvpilotPort $ProxyPort)) { Stop-Envpilot "Invalid proxy port: $ProxyPort. Use an integer from 1 to 65535." }
    if (-not (Test-EnvpilotPort $ApiPort)) { Stop-Envpilot "Invalid API port: $ApiPort. Use an integer from 1 to 65535." }
    if ([int]$ProxyPort -eq [int]$ApiPort) { Stop-Envpilot "Proxy and API ports must be different." }
}
function Set-YamlScalar {
    param([string]$Path, [string]$Key, [string]$Value)
    $lines = [System.Collections.Generic.List[string]]::new()
    if (Test-Path -LiteralPath $Path) {
        foreach ($line in Get-Content -LiteralPath $Path) { [void]$lines.Add($line) }
    }
    $found = $false
    for ($i = 0; $i -lt $lines.Count; $i++) {
        if ($lines[$i] -match "^$([regex]::Escape($Key))\s*:") {
            $lines[$i] = "${Key}: $Value"
            $found = $true
        }
    }
    if (-not $found) { $lines.Insert(0, "${Key}: $Value") }
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $Path) | Out-Null
    [System.IO.File]::WriteAllLines($Path, $lines, [System.Text.UTF8Encoding]::new($false))
}

function Set-MihomoConfigPorts {
    param([int]$ProxyPort, [int]$ApiPort)
    Assert-MihomoPorts -ProxyPort $ProxyPort -ApiPort $ApiPort
    $config = Get-MihomoConfigPath
    Set-YamlScalar -Path $config -Key "allow-lan" -Value "false"
    Set-YamlScalar -Path $config -Key "mixed-port" -Value ([string]$ProxyPort)
    Set-YamlScalar -Path $config -Key "bind-address" -Value "127.0.0.1"
    Set-YamlScalar -Path $config -Key "external-controller" -Value "127.0.0.1:$ApiPort"
}

function Set-EnvpilotProfileLocalPorts {
    param([int]$ProxyPort, [int]$ApiPort)
    $local = Join-Path $Script:ConfigDir "profile.local.ps1"
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $local) | Out-Null
    Backup-File $local
    $lines = [System.Collections.Generic.List[string]]::new()
    if (Test-Path -LiteralPath $local) {
        foreach ($line in Get-Content -LiteralPath $local) {
            if ($line -notmatch '^\s*\$(?:env:MIHOMO_(?:PROXY|API)_PORT|EnvpilotProxyPort)\s*=') { [void]$lines.Add($line) }
        }
    } else {
        [void]$lines.Add("# envpilot profile.local.ps1")
    }
    [void]$lines.Add(('$env:MIHOMO_PROXY_PORT = ''{0}''' -f $ProxyPort))
    [void]$lines.Add(('$env:MIHOMO_API_PORT = ''{0}''' -f $ApiPort))
    [System.IO.File]::WriteAllLines($local, $lines, [System.Text.UTF8Encoding]::new($false))
    Write-Info "Wrote Mihomo ports to $($local): proxy=$ProxyPort API=$ApiPort"
}
function New-BaselineSlug {
    param([string]$Path)
    $slug = $Path -replace "^([A-Za-z]):", "drive_`$1"
    $slug = $slug -replace "^[\\/]+", ""
    $slug = $slug -replace "[\\/:\s]", "_"
    $slug = $slug -replace "[^A-Za-z0-9_.-]", "_"
    return $slug
}

function Add-BaselineEntry {
    param([string]$Kind, [string]$Name, [string]$Target, [bool]$Present, [string]$Snapshot = "", [string]$Detail = "")
    $presentValue = if ($Present) { "1" } else { "0" }
    [void]$Script:BaselineRows.Add("$Kind`t$Name`t$Target`t$presentValue`t$Snapshot`t$Detail")
}

function Add-BaselineFile {
    param([string]$Name, [string]$Target)
    if (Test-Path -LiteralPath $Target) {
        $snapshotRel = "files/$(New-BaselineSlug $Target)"
        $snapshotAbs = Join-Path $Script:BaselineDir $snapshotRel
        New-Item -ItemType Directory -Force -Path (Split-Path -Parent $snapshotAbs) | Out-Null
        Copy-Item -LiteralPath $Target -Destination $snapshotAbs -Force
        Add-BaselineEntry -Kind "file" -Name $Name -Target $Target -Present $true -Snapshot $snapshotRel
    } else {
        Add-BaselineEntry -Kind "file" -Name $Name -Target $Target -Present $false
    }
}

function Add-BaselineDir {
    param([string]$Name, [string]$Target)
    Add-BaselineEntry -Kind "dir" -Name $Name -Target $Target -Present (Test-Path -LiteralPath $Target -PathType Container)
}

function Add-BaselineTool {
    param([string]$Name, [string]$Path = "")
    if (-not $Path) {
        $cmd = Get-Command $Name -ErrorAction SilentlyContinue
        if ($cmd) { $Path = $cmd.Source }
    }
    Add-BaselineEntry -Kind "tool" -Name $Name -Target $Path -Present ([bool]$Path)
}

function Save-Baseline {
    Remove-Item -LiteralPath $Script:BaselineDir -Recurse -Force -ErrorAction SilentlyContinue
    New-Item -ItemType Directory -Force -Path (Join-Path $Script:BaselineDir "files") | Out-Null
    $Script:BaselineRows = [System.Collections.Generic.List[string]]::new()
    [void]$Script:BaselineRows.Add("# envpilot doctor baseline")
    [void]$Script:BaselineRows.Add("# captured_at=$((Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ"))")
    [void]$Script:BaselineRows.Add("# platform=$($Script:Platform.OS)/$($Script:Platform.Arch)")
    [void]$Script:BaselineRows.Add("# prefix=$Prefix")

    Add-BaselineFile -Name "powershell-profile" -Target $PROFILE.CurrentUserCurrentHost
    Add-BaselineFile -Name "powershell-local" -Target (Join-Path $Script:ConfigDir "profile.local.ps1")
    Add-BaselineFile -Name "repo-root" -Target $Script:RepoRootFile
    Add-BaselineFile -Name "condarc" -Target (Join-Path $HOME ".condarc")
    Add-BaselineFile -Name "mihomo-config" -Target (Join-Path $HOME ".config/mihomo/config.yaml")
    Add-BaselineFile -Name "mihomo-country" -Target (Join-Path $HOME ".config/mihomo/country.mmdb")
    Add-BaselineFile -Name "mihomo-geoip" -Target (Join-Path $HOME ".config/mihomo/geoip.metadb")
    Add-BaselineFile -Name "mihomo-bin" -Target (Get-MihomoBin)
    Add-BaselineFile -Name "mihomo-start" -Target (Join-Path $HOME "software/mihomo/start_mihomo.sh")
    Add-BaselineFile -Name "mihomo-log" -Target (Join-Path $HOME "logs/mihomo.log")
    Add-BaselineFile -Name "mihomo-state-log" -Target (Join-Path $HOME ".local/state/mihomo/start.log")
    Add-BaselineFile -Name "codex-config" -Target (Join-Path $HOME ".codex/config.toml")
    Add-BaselineFile -Name "codex-secrets" -Target (Join-Path $HOME ".config/secrets/api.env.example")
    Add-BaselineFile -Name "gh-link" -Target (Join-Path $HOME ".local/bin/gh.exe")
    Add-BaselineFile -Name "tmux-link" -Target (Join-Path $HOME ".local/bin/tmux")

    Add-BaselineDir -Name "conda-miniconda-prefix" -Target (Join-Path $Prefix "miniconda3")
    Add-BaselineDir -Name "conda-anaconda-prefix" -Target (Join-Path $Prefix "anaconda3")
    Add-BaselineDir -Name "github-prefix" -Target (Join-Path $Prefix "github-cli")
    Add-BaselineDir -Name "mihomo-prefix" -Target (Join-Path $HOME "software/mihomo")
    Add-BaselineDir -Name "nvm-dir" -Target (Join-Path $HOME ".nvm")
    Add-BaselineDir -Name "tmux-prefix" -Target (Join-Path $HOME ".local/envpilot")

    Add-BaselineTool -Name "conda"
    Add-BaselineTool -Name "mamba"
    Add-BaselineTool -Name "codex"
    Add-BaselineTool -Name "gh"
    Add-BaselineTool -Name "tmux"
    $mihomoBin = Get-MihomoBin
    Add-BaselineTool -Name "mihomo" -Path ($(if (Test-Path -LiteralPath $mihomoBin) { $mihomoBin } else { "" }))

    [System.IO.File]::WriteAllLines($Script:BaselineFile, $Script:BaselineRows, [System.Text.UTF8Encoding]::new($false))
    Write-Info "Captured doctor baseline: $Script:BaselineFile"
}

function Test-EnvpilotSafePath {
    param([string]$Path)
    if ([string]::IsNullOrWhiteSpace($Path)) { return $false }
    try {
        $full = [System.IO.Path]::GetFullPath($Path)
        foreach ($root in @($HOME, $Prefix, $Script:ConfigDir)) {
            if ([string]::IsNullOrWhiteSpace($root)) { continue }
            $rootFull = [System.IO.Path]::GetFullPath($root).TrimEnd([System.IO.Path]::DirectorySeparatorChar, [System.IO.Path]::AltDirectorySeparatorChar)
            $rootPrefix = $rootFull + [System.IO.Path]::DirectorySeparatorChar
            if ($full.StartsWith($rootPrefix, [System.StringComparison]::OrdinalIgnoreCase)) { return $true }
        }
    } catch {
        return $false
    }
    return $false
}

function Remove-EnvpilotPath {
    param([string]$Path)
    if (-not (Test-Path -LiteralPath $Path)) { return }
    if (-not (Test-EnvpilotSafePath $Path)) {
        Write-Warn "Skip unsafe restore target: $Path"
        return
    }
    Remove-Item -LiteralPath $Path -Recurse -Force
}

function Test-MihomoPort {
    param([string]$HostName = "127.0.0.1", [int]$Port = (Get-MihomoProxyPort))
    $listen = Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue | Where-Object {
        $_.LocalAddress -in @($HostName, "0.0.0.0", "::", "::1")
    } | Select-Object -First 1
    return [bool]$listen
}

function Stop-MihomoProcesses {
    param([switch]$Quiet, [switch]$SkipSelectionSave)
    $bin = Get-MihomoBin
    $resolvedBin = if (Test-Path -LiteralPath $bin) { (Resolve-Path -LiteralPath $bin).Path } else { $null }
    $stopped = 0
    Get-Process -Name "mihomo" -ErrorAction SilentlyContinue | ForEach-Object {
        try {
            if ($resolvedBin -and $_.Path -eq $resolvedBin) {
                if (-not $SkipSelectionSave) {
                    try { Invoke-EnvpilotCore mihomo --format text -- selection-save }
                    catch { Write-Warn "Could not capture Mihomo selections; the previous saved choices remain." }
                }
                Stop-Process -InputObject $_ -Force
                if (-not $_.WaitForExit(10000)) { return }
                $stopped += 1
                Write-Info "Stopped Mihomo process: $($_.Id)"
            }
        } catch {
        }
    }
    if ($stopped -eq 0 -and -not $Quiet) { Write-Info "No envpilot-managed Mihomo process found." }
}

function Test-MihomoApi {
    param([int]$Port = (Get-MihomoApiPort))
    try {
        & (Get-EnvpilotCore) mihomo --config $(if ($Script:Config) { $Script:Config } else { Join-Path $Script:ConfigDir 'config.yaml' }) -- health 2>$null
        return $LASTEXITCODE -eq 0
    } catch {
        return $false
    }
}

function Start-MihomoProcess {
    param([int]$ProxyPort = (Get-MihomoProxyPort), [int]$ApiPort = (Get-MihomoApiPort), [switch]$PreserveConfig)
    Assert-MihomoPorts -ProxyPort $ProxyPort -ApiPort $ApiPort
    $bin = Get-MihomoBin
    $configDir = Join-Path $HOME ".config/mihomo"
    $config = Join-Path $configDir "config.yaml"
    if (Test-MihomoApi -Port $ApiPort) {
        Write-Info "Mihomo is already running and healthy: proxy=$ProxyPort API=$ApiPort"
        return
    }
    if (Test-MihomoPort -Port $ProxyPort) { Stop-Envpilot "Proxy port 127.0.0.1:$ProxyPort is already in use." }
    if (Test-MihomoPort -Port $ApiPort) { Stop-Envpilot "API port 127.0.0.1:$ApiPort is already in use." }
    if (-not (Test-Path -LiteralPath $bin)) { Stop-Envpilot "Mihomo executable not found: $bin" }
    if (-not (Test-Path -LiteralPath $config)) { Stop-Envpilot "Mihomo config not found: $config" }
    if (-not $PreserveConfig) { Set-MihomoConfigPorts -ProxyPort $ProxyPort -ApiPort $ApiPort }
    $clock = [Diagnostics.Stopwatch]::StartNew()
    for ($attempt = 1; $attempt -le 2; $attempt++) {
        $started = Start-Process -WindowStyle Hidden -FilePath $bin -ArgumentList @("-d", ('"{0}"' -f $configDir)) -PassThru
        while (-not $started.HasExited -and $clock.Elapsed.TotalSeconds -lt 15 * $attempt) {
            if ((Test-MihomoPort -Port $ProxyPort) -and (Test-MihomoApi -Port $ApiPort)) {
                try { Invoke-EnvpilotCore mihomo --format text -- selection-restore }
                catch { Write-Warn "Could not restore saved Mihomo selections; run envpilot mihomo select." }
                Write-Info "Mihomo is ready: proxy=127.0.0.1:$ProxyPort API=127.0.0.1:$ApiPort"
                return
            }
            Start-Sleep -Milliseconds 500
        }
        # A failed bind can leave a process serving only one of its ports.
        # Reap only our own child so a retry or rollback can bind both ports.
        if (-not $started.HasExited) {
            $started.Kill()
            if (-not $started.WaitForExit(5000)) { Stop-Envpilot 'E_MIHOMO_STOP: Mihomo did not stop.' }
        }
        if ($attempt -eq 1) { Start-Sleep -Seconds 1 }
    }
    Stop-Envpilot "Mihomo did not become healthy within 30 seconds."
}

function Show-MihomoStatus {
    $bin = Get-MihomoBin
    $resolvedBin = if (Test-Path -LiteralPath $bin) { (Resolve-Path -LiteralPath $bin).Path } else { $null }
    $proxyPort = Get-MihomoProxyPort
    $apiPort = Get-MihomoApiPort
    Write-Host "envpilot Mihomo binary:"
    if ($resolvedBin) { Write-Host "  $resolvedBin" } else { Write-Host "  not found: $bin" }
    Write-Host ""
    Write-Host "Mihomo process:"
    $processes = @(Get-Process -Name "mihomo" -ErrorAction SilentlyContinue | Where-Object {
        try { $resolvedBin -and $_.Path -eq $resolvedBin } catch { $false }
    })
    if ($processes.Count -eq 0) { Write-Host "  not running" }
    else { foreach ($process in $processes) { Write-Host "  $($process.Id) $($process.Path)" } }
    $proxyState = if (Test-MihomoPort -Port $proxyPort) { "listening" } else { "not detected" }
    $apiState = if (Test-MihomoPort -Port $apiPort) { "listening" } else { "not detected" }
    $health = if (Test-MihomoApi -Port $apiPort) { "OK" } else { "FAILED" }
    Write-Host ""
    Write-Host "ports:"
    Write-Host "  proxy 127.0.0.1:$proxyPort $proxyState"
    Write-Host "  API   127.0.0.1:$apiPort $apiState"
    Write-Host "  API health: $health"
}

function Set-MihomoPorts {
    param([string]$ProxyPort, [string]$ApiPort)
    Assert-MihomoPorts -ProxyPort $ProxyPort -ApiPort $ApiPort
    $proxyNumber = [int]$ProxyPort
    $apiNumber = [int]$ApiPort
    $config = Get-MihomoConfigPath
    $bin = Get-MihomoBin
    if (-not (Test-Path -LiteralPath $bin)) { Stop-Envpilot "Mihomo executable not found: $bin" }
    if (-not (Test-Path -LiteralPath $config)) { Stop-Envpilot "Mihomo config not found: $config. Run: .\envpilot.ps1 install mihomo" }
    Write-Info "Plan: switch Mihomo ports to proxy=$proxyNumber API=$apiNumber"
    Stop-MihomoProcesses -Quiet
    if (Test-MihomoPort -Port $proxyNumber) { Stop-Envpilot "Target proxy port 127.0.0.1:$proxyNumber is already in use." }
    if (Test-MihomoPort -Port $apiNumber) { Stop-Envpilot "Target API port 127.0.0.1:$apiNumber is already in use." }
    Backup-File $config
    Set-MihomoConfigPorts -ProxyPort $proxyNumber -ApiPort $apiNumber
    Set-EnvpilotProfileLocalPorts -ProxyPort $proxyNumber -ApiPort $apiNumber
    $env:MIHOMO_PROXY_PORT = [string]$proxyNumber
    $env:MIHOMO_API_PORT = [string]$apiNumber
    Start-MihomoProcess -ProxyPort $proxyNumber -ApiPort $apiNumber
    Write-Info "Switched Mihomo ports: proxy=$proxyNumber API=$apiNumber"
}

function Set-MihomoPort {
    param([string]$Port)
    Set-MihomoPorts -ProxyPort $Port -ApiPort (Get-MihomoApiPort)
}

function Update-MihomoSubscription {
    param([string]$Url)
    if ($SubscriptionFile -and $Url) { Stop-Envpilot "Use a subscription URL or --file, not both." }
    if (-not $SubscriptionFile) {
    if ([string]::IsNullOrWhiteSpace($Url)) { $Url = Get-EnvpilotSubscription }
    if ([string]::IsNullOrWhiteSpace($Url)) { if ($NonInteractive -or $Script:ConfigApply -or [Console]::IsInputRedirected) { throw "E_INPUT_REQUIRED: mihomo.subscription" }; $Url = Read-Host (Convert-EnvpilotMessage "Paste Clash/Mihomo subscription URL") }
    if ($Url -notmatch '^https?://') { Stop-Envpilot "Provide a Clash/Mihomo subscription URL beginning with http:// or https://." }
    }
    $config = Get-MihomoConfigPath
    $configDir = Split-Path -Parent $config
    New-Item -ItemType Directory -Force -Path $configDir | Out-Null
    $newConfig = Join-Path $configDir ("config.yaml.new." + [guid]::NewGuid().ToString("N"))
    $backup = $null
    $managedBin = Get-MihomoBin
    $wasRunning = @(Get-Process -Name "mihomo" -ErrorAction SilentlyContinue | Where-Object { try { $_.Path -eq $managedBin } catch { $false } }).Count -gt 0
    try {
        if ($SubscriptionFile) { Invoke-EnvpilotCore subscription-import --source $SubscriptionFile --target $newConfig }
        else { $Url | Invoke-EnvpilotProtectedDownload -Destination $newConfig }
        if ((Get-Item -LiteralPath $newConfig).Length -eq 0) { Stop-Envpilot "Downloaded subscription config is empty." }
        if ((Get-Content -LiteralPath $newConfig -TotalCount 1) -match '^\s*<(?:html|!doctype)') { Stop-Envpilot "Downloaded content looks like HTML, not a Mihomo configuration." }
        Set-YamlScalar -Path $newConfig -Key "allow-lan" -Value "false"
        Set-YamlScalar -Path $newConfig -Key "mixed-port" -Value ([string](Get-MihomoProxyPort))
        Set-YamlScalar -Path $newConfig -Key "bind-address" -Value "127.0.0.1"
        Set-YamlScalar -Path $newConfig -Key "external-controller" -Value "127.0.0.1:$(Get-MihomoApiPort)"
        Invoke-EnvpilotCore mihomo-validate --target $newConfig
        if (Test-Path -LiteralPath $config) {
            if ((Get-FileHash -LiteralPath $newConfig).Hash -eq (Get-FileHash -LiteralPath $config).Hash) {
                if (-not $SubscriptionFile) {
                    [IO.File]::WriteAllText((Join-Path $configDir "subscription.url"), $Url + "`n", [Text.UTF8Encoding]::new($false))
                }
                Write-Info "Mihomo subscription unchanged."
                return
            }
            $backup = "$config.bak.$Script:RunId"
            Copy-Item -LiteralPath $config -Destination $backup -Force
            ($config + [char]9 + $backup) | Add-Content -LiteralPath $Script:RollbackLog
            Write-Info "Backed up $config -> $backup"
        }
        Stop-MihomoProcesses -Quiet
        Move-Item -LiteralPath $newConfig -Destination $config -Force
        if ($wasRunning) {
            try { Start-MihomoProcess }
            catch {
                Stop-MihomoProcesses -Quiet -SkipSelectionSave
                if ($backup) {
                    Copy-Item -LiteralPath $backup -Destination $config -Force
                    Start-MihomoProcess
                }
                throw
            }
        }
        if (-not $SubscriptionFile) {
            [IO.File]::WriteAllText((Join-Path $configDir "subscription.url"), $Url + "`n", [Text.UTF8Encoding]::new($false))
        }
        Write-Info "Mihomo subscription updated."
        Write-Info "View nodes: envpilot mihomo nodes; choose a node: envpilot mihomo select"
        if (-not $wasRunning) { Write-Info "Mihomo is stopped. Run envpilot mihomo start before selecting a node." }
    } finally {
        Remove-Item -LiteralPath $newConfig -Force -ErrorAction SilentlyContinue
    }
}

function Invoke-MihomoCommand {
    $action = if ([string]::IsNullOrWhiteSpace($Component) -or $Component -eq "all") { "status" } else { $Component.ToLowerInvariant() }
    switch ($action) {
        "start" { Start-MihomoProcess }
        "stop" { Stop-MihomoProcesses }
        "restart" { Stop-MihomoProcesses; Start-MihomoProcess }
        "status" { Show-MihomoStatus }
        { $_ -in @("nodes","select","test") } {
            $arguments = @("mihomo", "--format", $(if ($Json) { "json" } else { "text" }), "--", $action)
            if ($Value) { $arguments += $Value }
            if ($Value2) { $arguments += $Value2 }
            Invoke-EnvpilotCore @arguments
        }
        "port" { Set-MihomoPort -Port $Value }
        "ports" { Set-MihomoPorts -ProxyPort $Value -ApiPort $Value2 }
        { $_ -in @("update-subscription","subscription") } { Update-MihomoSubscription -Url $Value }
        default { Stop-Envpilot "Unknown Mihomo action: $Component. Use start, stop, restart, status, nodes, select, test, port PORT, ports PROXY_PORT API_PORT, or update-subscription [URL]." }
    }
}
function Restore-BaselineTool {
    param([string]$Name)
    switch ($Name) {
        "mamba" {
            if (Test-Command conda) {
                try { conda remove -n base -y mamba | Out-Null } catch { Write-Warn "Could not remove mamba from Conda base." }
            }
        }
        "codex" {
            if (Test-Command npm) {
                try { npm uninstall -g "@openai/codex" | Out-Null } catch { Write-Warn "Could not uninstall Codex from npm global packages." }
            }
        }
        "mihomo" {
            Remove-EnvpilotPath (Get-MihomoBin)
        }
        "gh" {
            if (Test-Command winget) {
                try { winget uninstall --id GitHub.cli --silent | Out-Null } catch { Write-Warn "Could not uninstall GitHub CLI with winget." }
            }
        }
    }
}

function Restore-Baseline {
    if (-not (Test-Path -LiteralPath $Script:BaselineFile)) { Stop-Envpilot "No doctor baseline found. Run: .\envpilot.ps1 doctor" }
    Write-Info "Restoring doctor baseline from $Script:BaselineFile"
    Stop-MihomoProcesses

    foreach ($line in Get-Content -LiteralPath $Script:BaselineFile) {
        if ([string]::IsNullOrWhiteSpace($line) -or $line.StartsWith("#")) { continue }
        $parts = $line -split "`t", 6
        if ($parts.Count -lt 4) { continue }
        $kind = $parts[0]
        $name = $parts[1]
        $target = $parts[2]
        $present = $parts[3]
        $snapshot = if ($parts.Count -ge 5) { $parts[4] } else { "" }

        switch ($kind) {
            "file" {
                if ($present -eq "1") {
                    $snapshotPath = Join-Path $Script:BaselineDir $snapshot
                    if (Test-Path -LiteralPath $snapshotPath) {
                        New-Item -ItemType Directory -Force -Path (Split-Path -Parent $target) | Out-Null
                        Copy-Item -LiteralPath $snapshotPath -Destination $target -Force
                        Write-Info "Restored file: $target"
                    } else {
                        Write-Warn "Missing snapshot for ${name}: $snapshotPath"
                    }
                } else {
                    Remove-EnvpilotPath $target
                }
            }
            "dir" {
                if ($present -eq "0") { Remove-EnvpilotPath $target }
            }
            "tool" {
                if ($present -eq "0") { Restore-BaselineTool $name }
            }
        }
    }
    Remove-Item -LiteralPath $Script:StateFile -Force -ErrorAction SilentlyContinue
    Write-Info "Baseline restore complete."
}
function Show-Doctor {
    $Script:Platform = Get-EnvpilotPlatform
    Write-Info "OS: $($Script:Platform.OS)"
    Write-Info "Architecture: $($Script:Platform.Arch)"
    Write-Info "Administrator: $($Script:Platform.IsRoot)"
    Write-Info "Prefix: $Prefix"
    foreach ($cmd in "git","python","gh","ssh","conda","mamba","node","npm","codex","wsl") {
        if (Test-Command $cmd) {
            Write-Info "${cmd}: $(Get-Command $cmd | Select-Object -ExpandProperty Source)"
        } else {
            Write-Warn "${cmd}: not found"
        }
    }
    $mihomoDir = Join-Path $HOME ".config/mihomo"
    foreach ($asset in "country.mmdb", "geoip.metadb") {
        $path = Join-Path $mihomoDir $asset
        if (Test-Path -LiteralPath $path) {
            Write-Info "mihomo data: found at $path"
        } else {
            $cached = Find-CachedAsset $asset
            if ($cached) {
                Write-Info "mihomo data cache: found at $cached"
            } else {
                Write-Warn "mihomo data: $asset not found in $mihomoDir or downloads/"
            }
        }
    }
}
function Invoke-CleanConda([string]$Executable, [string]$Condarc, [string[]]$Arguments) {
    $saved = @{}
    foreach ($name in 'LD_LIBRARY_PATH','PYTHONHOME','PYTHONPATH','CONDA_CHANNELS','CONDA_DEFAULT_CHANNELS','CONDA_CUSTOM_CHANNELS','CONDA_SOLVER','CONDARC') {
        $saved[$name] = [Environment]::GetEnvironmentVariable($name)
        [Environment]::SetEnvironmentVariable($name, $null)
    }
    try {
        $env:CONDARC = $Condarc
        & $Executable @Arguments
        if ($LASTEXITCODE -ne 0) { throw "Conda command failed (exit $LASTEXITCODE)." }
    } finally {
        foreach ($name in $saved.Keys) { [Environment]::SetEnvironmentVariable($name, $saved[$name]) }
    }
}

function Install-Condarc([string]$Path, [string]$Template) {
    if (Test-Path -LiteralPath $Path) {
        if ($env:ENVPILOT_CONDA_CONDARC_POLICY -ne 'template') { return }
        if ((Get-FileHash -LiteralPath $Path).Hash -eq (Get-FileHash -LiteralPath $Template).Hash) { return }
        Backup-File $Path
    }
    $temporary = Join-Path (Split-Path -Parent $Path) ('.condarc.envpilot.' + [guid]::NewGuid())
    try {
        Copy-Item -LiteralPath $Template -Destination $temporary
        if (Test-Path -LiteralPath $Path) {
            [IO.File]::Replace($temporary, $Path, "$temporary.previous")
            Remove-Item -LiteralPath "$temporary.previous"
        } else { [IO.File]::Move($temporary, $Path) }
    } finally { Remove-Item -LiteralPath $temporary -ErrorAction SilentlyContinue }
}

function Update-BasePackage([string]$Package, [string]$CondaPath, [string]$ToolPath, [string]$Condarc, [string]$Template) {
    if ($Mode -eq 'offline') {
        Add-ReportEvent $Package 'skipped' 'offline update requires a prepared package cache' '' '' $ToolPath
        return
    }
    $previewConfig = $Condarc
    if ($Package -eq 'conda' -and ((-not (Test-Path -LiteralPath $Condarc)) -or $env:ENVPILOT_CONDA_CONDARC_POLICY -eq 'template')) {
        $previewConfig = $Template
        Invoke-EnvpilotCore conda-preview -- condarc $Template
    }
    $historyId = Invoke-EnvpilotCore history-begin $Package
    $previousHistory = $env:ENVPILOT_HISTORY_ID
    $historyExit = 1
    try {
        $env:ENVPILOT_HISTORY_ID = $historyId
        $transaction = @('conda-transaction', '--', $Package, $CondaPath, $ToolPath, $previewConfig)
        $plan = Invoke-EnvpilotCore @transaction
        $beforeVersion = $plan.Split(':')[0]
        if (-not (Confirm-Step 'Apply the previewed base package changes?' $true)) {
            Add-ReportEvent $Package 'skipped' 'user declined update' $beforeVersion '' $ToolPath
            $historyExit = 0
            return
        }
        $transaction += $plan
        $afterVersion = Invoke-EnvpilotCore @transaction
        if ($Package -eq 'conda') { Install-Condarc $Condarc $Template }
        Add-ReportEvent $Package 'updated' 'verified base package upgrade' $afterVersion $Condarc $ToolPath
        Mark-StateDone $Package
        Write-Info "${Package}: $beforeVersion -> $afterVersion"
        $historyExit = 0
    } catch {
        if ($LASTEXITCODE -lt 77 -or $LASTEXITCODE -gt 84) { throw }
        $historyExit = $LASTEXITCODE
        $blocked = $historyExit -in @(77, 82, 83)
        $status = if ($blocked) { 'blocked' } else { 'failed' }
        Add-ReportEvent $Package $status "base transaction (code $historyExit)" '' $Condarc $ToolPath
        if ($blocked -and $env:ENVPILOT_UPDATE_ORIGIN -ne 'automatic') { return }
        exit $historyExit
    } finally {
        $env:ENVPILOT_HISTORY_ID = $previousHistory
        try { Invoke-EnvpilotCore history-finish $historyId ([string]$historyExit) }
        catch { if (!$historyExit) { throw }; Write-Warn 'Could not finish update history.' }
    }
}

function Install-Conda([string]$Package = 'conda') {
    $condarc = Join-Path $HOME ".condarc"
    $template = Join-Path $Script:Root "templates/condarc"
    $condaPath = $null
    if ($env:BASHRC_CONDA_PRIMARY_PREFIX) {
        $condaPath = Join-Path $env:BASHRC_CONDA_PRIMARY_PREFIX 'Scripts/conda.exe'
        if (-not (Test-Path -LiteralPath $condaPath -PathType Leaf)) { Stop-Envpilot "conda.prefix must contain Scripts/conda.exe." }
    } else {
        $dist = if ($env:EP_CONDA_DISTRIBUTION -eq 'anaconda') { 'anaconda3' } else { 'miniconda3' }
        $distributions = @($dist)
        if ($Script:Upgrade) { $distributions += @('miniconda3','anaconda3') | Where-Object { $_ -ne $dist } }
        foreach ($distribution in $distributions) {
            foreach ($base in $Prefix,$HOME,(Join-Path $HOME 'software')) {
                $candidate = Join-Path $base "$distribution/Scripts/conda.exe"
                if (Test-Path -LiteralPath $candidate -PathType Leaf) { $condaPath = $candidate; break }
            }
            if ($condaPath) { break }
        }
        if (-not $condaPath) {
            $exe = Get-Command conda.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
            if ($exe) { $condaPath = $exe.Source }
        }
    }
    if ($Package -eq 'mamba') {
        if ($Script:Upgrade -and $condaPath) {
            $base = Split-Path -Parent (Split-Path -Parent $condaPath)
            foreach ($relative in 'Scripts/mamba.exe','Library/bin/mamba.exe','bin/mamba.exe') {
                $mambaPath = Join-Path $base $relative
                if (Test-Path -LiteralPath $mambaPath -PathType Leaf) {
                    Update-BasePackage 'mamba' $condaPath $mambaPath $condarc $template
                    return
                }
            }
        }
        Write-Warn 'Install mamba from an initialized Conda shell using the configured channels: conda install -n base -y mamba'
        Add-ReportEvent 'mamba' 'skipped' 'requires conda shell initialization'
        return
    }
    if ($condaPath) {
        if (-not $Script:Upgrade) {
            $beforeVersion = (Invoke-CleanConda $condaPath $condarc @('--version') | Out-String).Trim()
            Add-ReportEvent "conda" "skipped" "already installed; use update conda to refresh" $beforeVersion "" $condaPath
            Mark-StateDone "conda"
            return
        }
        Update-BasePackage 'conda' $condaPath $condaPath $condarc $template
        return
    }
    if ($Script:Platform.Arch -ne "amd64") { Stop-Envpilot "Windows Conda installer rule currently supports amd64 only." }
    $url = "https://repo.anaconda.com/miniconda/Miniconda3-latest-Windows-x86_64.exe"
    $installer = Join-Path ([System.IO.Path]::GetTempPath()) "envpilot-miniconda.exe"
    $target = Join-Path $Prefix "miniconda3"
    Write-Info "Selected latest Miniconda installer for Windows amd64"
    Write-Info "Source: $url"
    Write-Info "Install target: $target"
    if (-not (Confirm-Step "Install Conda to $target?" $true)) { Add-ReportEvent "conda" "skipped" "user declined"; return }
    if ($Mode -eq "offline") {
        Copy-Item -LiteralPath (Find-OfflineAsset "Miniconda3-*.exe") -Destination $installer -Force
    } else {
        Invoke-EnvpilotDownload $url $installer
    }
    $process = Start-Process -FilePath $installer -ArgumentList @("/InstallationType=JustMe","/RegisterPython=0","/S","/D=$target") -Wait -PassThru
    if ($process.ExitCode -ne 0) { Stop-Envpilot "Miniconda installer failed with exit $($process.ExitCode)." }
    Install-Condarc $condarc $template
    $targetConda = Join-Path $target "Scripts/conda.exe"
    $version = if (Test-Path -LiteralPath $targetConda) { (& $targetConda --version 2>$null | Out-String).Trim() } else { "" }
    Add-ReportEvent "conda" "installed" "installed latest compatible Miniconda" $version $url $target
    Mark-StateDone "conda"
}

function Replace-MihomoExecutable([string]$Candidate, [string]$Destination, [string]$Backup) {
    # Windows can hold a just-exited image open briefly. Retry only sharing
    # violations, and only before the atomic replacement has taken effect.
    for ($attempt = 0; ; $attempt++) {
        try {
            [IO.File]::Replace($Candidate, $Destination, $Backup)
            return
        } catch {
            $win32 = $_.Exception.GetBaseException().HResult -band 0xffff
            if ($win32 -notin 32,33 -or $attempt -ge 20 -or [IO.File]::Exists($Backup) -or -not [IO.File]::Exists($Candidate)) { throw }
            Start-Sleep -Milliseconds 150
        }
    }
}

function Install-Mihomo {
    $ErrorActionPreference = 'Stop'
    $offlinePattern = if ($Script:Platform.Arch -eq "amd64") { "mihomo-windows-amd64-compatible-*.zip" } else { "mihomo-windows-arm64-*.zip" }
    $installDir = Join-Path $HOME "software/mihomo"
    $bin = Join-Path $installDir "mihomo.exe"
    $configDir = Join-Path $HOME ".config/mihomo"
    $config = Join-Path $configDir "config.yaml"
    $configBefore = Test-Path -LiteralPath $config
    $managedProcesses = @(Get-Process -Name "mihomo" -ErrorAction SilentlyContinue | Where-Object {
        try { $_.Path -eq $bin } catch { $false }
    })
    $wasRunning = $managedProcesses.Count -gt 0
    $reportStatus = if ($Script:Upgrade) { "updated" } else { "installed" }
    $proxyPort = Get-MihomoProxyPort
    $apiPort = Get-MihomoApiPort
    Assert-MihomoPorts -ProxyPort $proxyPort -ApiPort $apiPort

    $source = $null
    $digest = $null
    if ($Mode -eq "offline") {
        $source = Find-OfflineAsset $offlinePattern
    } elseif (-not $Script:Upgrade) {
        $source = Find-CachedAsset $offlinePattern
    }
    if ($source) {
        if ($Mode -ne 'offline' -or -not $AssetPath) {
            $digest = Invoke-EnvpilotCore mihomo-cached-digest -- $source
        }
    } else {
        $release = Invoke-EnvpilotCore mihomo-release -- windows $Script:Platform.Arch
        if ($release -notmatch '^(https://\S+) ([0-9a-f]{64})$') { Stop-Envpilot 'E_MIHOMO_RELEASE: Invalid Mihomo release metadata.' }
        $source, $digest = $Matches[1], $Matches[2]
    }

    Write-Info "Plan: install/update Mihomo"
    Write-Info "Source: $source"
    Write-Info "Target: $bin"
    Write-Info "Config: $config"
    Write-Info "Ports: proxy=127.0.0.1:$proxyPort API=127.0.0.1:$apiPort"
    if ($wasRunning) {
        Write-Info "Existing envpilot-managed Mihomo is running; it will be stopped only for replacement and restarted afterward."
    } elseif (Test-MihomoPort -Port $proxyPort) {
        Write-Warn "Proxy port 127.0.0.1:$proxyPort is currently in use by another process."
    } else {
        Write-Info "Proxy port availability: 127.0.0.1:$proxyPort is available"
    }
    if (-not $wasRunning -and (Test-MihomoPort -Port $apiPort)) {
        Write-Warn "API port 127.0.0.1:$apiPort is currently in use by another process."
    } elseif (-not $wasRunning) {
        Write-Info "API port availability: 127.0.0.1:$apiPort is available"
    }
    if (-not (Confirm-Step "Install/update Mihomo from the source above to $bin?" $true)) {
        Add-ReportEvent "mihomo" "skipped" "user declined" "" $source $bin
        return
    }

    New-Item -ItemType Directory -Force -Path $installDir, $configDir | Out-Null
    $stage = Join-Path $installDir ('.stage-' + [guid]::NewGuid().ToString('N'))
    $archive = Join-Path $stage 'mihomo.zip'
    $extract = Join-Path $stage 'extracted'
    $binaryBackup = "$stage.previous.exe"
    $hadBinary = Test-Path -LiteralPath $bin -PathType Leaf
    $replaced = $stopped = $false
    $historyId = Invoke-EnvpilotCore history-begin mihomo
    $historyExit = 1
    try {
        New-Item -ItemType Directory -Path $stage | Out-Null
        if ($source -match '^https://') {
            Invoke-EnvpilotDownload $source $archive
        } else {
            Copy-Item -LiteralPath $source -Destination $archive
        }
        if ($digest -and (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ne $digest) {
            Stop-Envpilot 'E_MIHOMO_DIGEST: Mihomo archive checksum mismatch.'
        }
        Expand-Archive -LiteralPath $archive -DestinationPath $extract
        $files = @(Get-ChildItem -LiteralPath $extract -Recurse -File -Filter 'mihomo*.exe')
        if ($files.Count -ne 1) { Stop-Envpilot 'E_MIHOMO_BINARY: Expected one Mihomo executable.' }
        $exe = $files[0].FullName
        $version = (& $exe -v 2>$null | Out-String).Trim()
        if ($LASTEXITCODE -ne 0 -or $version -notmatch '^Mihomo(?: Meta)? v?([0-9]+\.[0-9]+\.[0-9]+)\b') {
            Stop-Envpilot 'E_MIHOMO_BINARY: Mihomo version check failed.'
        }
        $candidateVersion = [version]$Matches[1]
        if ($digest -and ($source -notmatch '-v(\d+\.\d+\.\d+)\.zip$' -or [version]$Matches[1] -ne $candidateVersion)) {
            Stop-Envpilot 'E_MIHOMO_BINARY: Mihomo version check failed.'
        }
        if ($hadBinary) {
            $previousVersion = (& $bin -v 2>$null | Out-String).Trim()
            if ($LASTEXITCODE -eq 0 -and $previousVersion -match '^Mihomo(?: Meta)? v?([0-9]+\.[0-9]+\.[0-9]+)\b' -and [version]$Matches[1] -gt $candidateVersion) {
                Stop-Envpilot 'E_MIHOMO_DOWNGRADE: Refusing to replace a newer Mihomo version.'
            }
            if ($Script:Upgrade -and (Get-FileHash -LiteralPath $exe).Hash -eq (Get-FileHash -LiteralPath $bin).Hash) {
                Add-ReportEvent 'mihomo' 'unchanged' 'already installed' $candidateVersion $source $bin
                $historyExit = 0
                return
            }
        }
        if ($configBefore) { Invoke-EnvpilotCore mihomo-validate --source $exe --target $config }
        if ($wasRunning) {
            if ($managedProcesses.Count -ne 1 -or -not $configBefore -or -not (Test-MihomoApi)) {
                Stop-Envpilot 'E_MIHOMO_OWNER: Could not verify the running Mihomo instance.'
            }
            Invoke-EnvpilotCore mihomo --format text -- selection-save
            $process = $managedProcesses[0]
            if ($process.HasExited) { Stop-Envpilot 'E_MIHOMO_OWNER: Could not verify the running Mihomo instance.' }
            $process.Kill()
            $stopped = $true
            if (-not $process.WaitForExit(10000)) { Stop-Envpilot 'E_MIHOMO_STOP: Mihomo did not stop.' }
        }
        if ($hadBinary) {
            Replace-MihomoExecutable $exe $bin $binaryBackup
        } else {
            [IO.File]::Move($exe, $bin)
        }
        $replaced = $true
        if (-not $Script:Upgrade -or -not $hadBinary) {
            Set-EnvpilotProfileLocalPorts -ProxyPort $proxyPort -ApiPort $apiPort
            Install-MihomoDataAssets -ConfigDir $configDir
        }
        if ($configBefore) {
            Write-Info "Preserved the existing envpilot-managed Mihomo subscription config: $config"
        } elseif (-not $Script:Upgrade -or -not $hadBinary) {
            $subscription = Get-EnvpilotSubscription
            if ([string]::IsNullOrWhiteSpace($subscription) -and -not $Yes -and -not $NonInteractive -and -not $Script:ConfigApply) {
                $subscription = Read-Host "Paste Clash/Mihomo subscription URL (press Enter to skip)"
            }
            if ($subscription) { Update-MihomoSubscription -Url $subscription }
            else { Write-Warn 'No subscription URL provided. Later run: envpilot mihomo update-subscription' }
        }
        if ($wasRunning) { Start-MihomoProcess -ProxyPort $proxyPort -ApiPort $apiPort -PreserveConfig }
        Add-ReportEvent 'mihomo' $reportStatus 'verified Mihomo binary and preserved running state' $candidateVersion $source $bin
        Mark-StateDone "mihomo"
        $historyExit = 0
        Remove-Item -LiteralPath $binaryBackup -Force -ErrorAction SilentlyContinue
    } catch {
        if ($replaced) {
            if ($stopped) { Stop-MihomoProcesses -Quiet -SkipSelectionSave }
            if ($hadBinary) { Replace-MihomoExecutable $binaryBackup $bin (Join-Path $stage 'failed.exe') }
            else { Remove-Item -LiteralPath $bin -Force }
        }
        if ($stopped) {
            try { Start-MihomoProcess -ProxyPort $proxyPort -ApiPort $apiPort -PreserveConfig }
            catch { Write-Warn "Could not restore the previous Mihomo runtime after update failure." }
        }
        throw
    } finally {
        $resolvedStage = [IO.Path]::GetFullPath($stage)
        if ((Split-Path -Parent $resolvedStage) -eq [IO.Path]::GetFullPath($installDir) -and (Split-Path -Leaf $resolvedStage) -match '^\.stage-[a-f0-9]{32}$') {
            Remove-Item -LiteralPath $resolvedStage -Recurse -Force -ErrorAction SilentlyContinue
        }
        Invoke-EnvpilotCore history-finish $historyId ([string]$historyExit)
    }
}
function ConvertFrom-SecureStringPlain {
    param([System.Security.SecureString]$Value)
    $ptr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($Value)
    try { return [Runtime.InteropServices.Marshal]::PtrToStringBSTR($ptr) }
    finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr) }
}

function Get-CodexApiKey {
    if ($env:OPENAI_API_KEY) { return [pscustomobject]@{ Value = $env:OPENAI_API_KEY; Source = "OPENAI_API_KEY environment variable" } }
    $files = @(
        (Join-Path $HOME ".config/secrets/api.env.ps1"),
        (Join-Path $HOME ".config/secrets/api.env")
    )
    foreach ($file in $files) {
        if (-not (Test-Path -LiteralPath $file)) { continue }
        if ($file.EndsWith(".ps1")) {
            try { . $file | Out-Null } catch { continue }
            if ($env:OPENAI_API_KEY) { return [pscustomobject]@{ Value = $env:OPENAI_API_KEY; Source = $file } }
        } else {
            $line = Get-Content -LiteralPath $file -ErrorAction SilentlyContinue | Where-Object { $_ -match '^\s*(?:export\s+)?OPENAI_API_KEY\s*=' } | Select-Object -First 1
            if ($line -match '^\s*(?:export\s+)?OPENAI_API_KEY\s*=\s*["'']?([^"'']+)') {
                return [pscustomobject]@{ Value = $matches[1].Trim(); Source = $file }
            }
        }
    }
    if ($env:env_key -and (Confirm-Step "Detected lowercase env_key. Use it as OPENAI_API_KEY?" $true)) {
        return [pscustomobject]@{ Value = $env:env_key; Source = "corrected lowercase env_key" }
    }
    return $null
}

function Write-CodexAuth {
    if ($Script:ConfigApply -or $NonInteractive) { Write-Info "Codex authentication preserved; use codex login or an API-key reference."; return }
    $candidate = Get-CodexApiKey
    if (-not $candidate) {
        Write-Warn "No OPENAI_API_KEY was detected. Obtain an OpenAI-compatible key from your provider, for example YanHuoAPI."
        if (-not (Confirm-Step "Enter an API key now? (input is hidden)" $true)) {
            Write-Warn "Codex CLI was configured but auth.json was not generated."
            return
        }
        $secure = Read-Host "OpenAI-compatible API key" -AsSecureString
        $value = ConvertFrom-SecureStringPlain $secure
        if ([string]::IsNullOrWhiteSpace($value)) {
            Write-Warn "Empty API key; auth.json was not generated."
            return
        }
        $candidate = [pscustomobject]@{ Value = $value; Source = "interactive input" }
    }
    $auth = Join-Path $HOME ".codex/auth.json"
    if (-not (Confirm-Step "Write plaintext API key to $auth?" $false)) {
        Write-Warn "auth.json was not changed. Use Use-EnvpilotSecrets before running Codex."
        return
    }
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $auth) | Out-Null
    Backup-File $auth
    [pscustomobject]@{ OPENAI_API_KEY = $candidate.Value } | ConvertTo-Json | Set-Content -LiteralPath $auth -Encoding UTF8
    Write-Info "Wrote Codex auth.json without displaying the key. Source: $($candidate.Source)"
}

function Install-Codex {
    $action = "configured"
    Write-Info "Codex config will use env_key=OPENAI_API_KEY. If a key is detected, envpilot will ask before writing ~/.codex/auth.json."
    if (-not (Test-Command npm)) {
        if (Test-Command winget) {
            if (Confirm-Step "Install Node.js LTS with winget?" $true) {
                $process = Start-Process -FilePath "winget" -ArgumentList @("install","--id","OpenJS.NodeJS.LTS","--silent","--accept-package-agreements","--accept-source-agreements") -Wait -PassThru
                if ($process.ExitCode -ne 0) { Stop-Envpilot "Node.js installation failed with exit $($process.ExitCode)." }
            }
        }
    }
    if (-not (Test-Command npm)) { Stop-Envpilot "npm is required for Codex. Install Node.js and rerun." }
    if (-not (Test-Command codex)) {
        $action = "installed"
        npm install -g "@openai/codex"
        if ($LASTEXITCODE -ne 0) { Stop-Envpilot "npm failed to install @openai/codex." }
    } elseif ($Script:Upgrade) {
        $action = "updated"
        Write-Info "Updating Codex CLI from $(& codex --version 2>$null) using npm."
        npm install -g "@openai/codex"
        if ($LASTEXITCODE -ne 0) { Stop-Envpilot "npm failed to update @openai/codex." }
    }
    $codexDir = Join-Path $HOME ".codex"
    New-Item -ItemType Directory -Force -Path $codexDir | Out-Null
    $config = Join-Path $codexDir "config.toml"
    if (-not (Test-Path -LiteralPath $config)) {
    @"
model_provider = "codex"
model = "gpt-5.5"
review_model = "gpt-5.5"
model_reasoning_effort = "high"
model_context_window = $($Script:ResolvedConfig.ENVPILOT_MODEL_CONTEXT_WINDOW)
model_auto_compact_token_limit = $($Script:ResolvedConfig.ENVPILOT_MODEL_AUTO_COMPACT_TOKEN_LIMIT)
disable_response_storage = true
network_access = "enabled"

[model_providers.codex]
name = "codex"
base_url = "https://yanhuoapi.com/v1"
wire_api = "responses"
env_key = "OPENAI_API_KEY"
"@ | Set-Content -LiteralPath $config -Encoding UTF8
    }
    Write-CodexAuth
    $codexCommand = Get-Command codex -ErrorAction SilentlyContinue
    $version = if ($codexCommand) { (& codex --version 2>$null | Out-String).Trim() } else { "" }
    Add-ReportEvent "codex" $action "installed or updated Codex and configured env_key" $version "npm:@openai/codex" $(if ($codexCommand) { $codexCommand.Source } else { "" })
    if ($action -eq 'updated') {
        try { Invoke-EnvpilotCore codex-models after-update --format text }
        catch { Write-Warn 'Could not refresh Codex model information. Run envpilot codex models status.' }
    }
    Mark-StateDone "codex"
}

function Invoke-CodexCommand {
    Stop-Envpilot "Codex remote runtime management is currently Unix-only. Use envpilot.sh from Linux, macOS, WSL, or Git Bash."
}

function Get-ToolMajorVersion {
    param([string]$CommandName, [string[]]$Arguments = @("--version"))
    $command = Get-Command $CommandName -ErrorAction SilentlyContinue
    if (-not $command) { return $null }
    $output = (& $command.Source @Arguments 2>$null | Select-Object -First 1 | Out-String).Trim()
    $match = [regex]::Match($output, "(\d+\.\d+(\.\d+)?)")
    if (-not $match.Success) { return $null }
    try { return [version]$match.Groups[1].Value } catch { return $null }
}

function Install-Git {
    $git = Get-Command git -ErrorAction SilentlyContinue
    $version = if ($git) { Get-ToolMajorVersion "git" } else { $null }
    if ($git -and $version -and $version -ge [version]"2.30") {
        Write-Info "Git $version already satisfies the minimum 2.30 at $($git.Source); system Git will not be overwritten."
        Add-ReportEvent "git" "skipped" "existing compatible Git retained" $version.ToString() "system PATH" $git.Source
        Mark-StateDone "git"
        return
    }
    if ($git) { Write-Warn "Existing Git $version is below the envpilot minimum 2.30; a user-scope Git will be installed without deleting it." }
    if (-not (Test-Command winget)) { Stop-Envpilot "Git is missing or below 2.30 and winget is unavailable. Install Git for Windows manually, then rerun doctor." }
    if (-not (Confirm-Step "Install/update Git for Windows in user scope?" $true)) { Add-ReportEvent "git" "skipped" "user declined"; return }
    Write-Info "Source: winget package Git.Git; target is the user installation managed by Windows."
    $arguments = @("install","--id","Git.Git","--exact","--scope","user","--silent","--accept-package-agreements","--accept-source-agreements")
    $process = Start-Process -FilePath "winget" -ArgumentList $arguments -Wait -PassThru
    if ($process.ExitCode -ne 0) { Stop-Envpilot "Git for Windows installation failed with exit $($process.ExitCode)." }
    $candidates = @(
        (Join-Path $env:LOCALAPPDATA "Programs/Git/cmd"),
        (Join-Path $env:ProgramFiles "Git/cmd"),
        (Join-Path $env:ProgramFiles "Git/bin")
    )
    foreach ($candidate in $candidates) { if (Test-Path -LiteralPath $candidate) { Add-PathFront $candidate } }
    $git = Get-Command git -ErrorAction SilentlyContinue
    $version = if ($git) { Get-ToolMajorVersion "git" } else { $null }
    if (-not $git -or -not $version -or $version -lt [version]"2.30") { Stop-Envpilot "Git installation completed but a Git 2.30+ command was not found. Open a new PowerShell and rerun doctor." }
    Add-ReportEvent "git" "installed" "installed user-scope Git without modifying the previous system installation" $version.ToString() "winget:Git.Git" $git.Source
    Mark-StateDone "git"
}

function Install-Python {
    $python = Get-Command python -ErrorAction SilentlyContinue
    $version = if ($python) { Get-ToolMajorVersion "python" } else { $null }
    if ($python -and $version -and $version -ge [version]"3.9") {
        Write-Info "Python $version already satisfies the minimum 3.9 at $($python.Source); system Python will not be overwritten."
        Add-ReportEvent "python" "skipped" "existing compatible Python retained" $version.ToString() "system PATH" $python.Source
        Mark-StateDone "python"
        return
    }
    if ($python) { Write-Warn "Existing Python $version is below the envpilot minimum 3.9; a newer user-scope Python will be installed without deleting it." }
    if (-not (Test-Command winget)) { Stop-Envpilot "Python is missing or below 3.9 and winget is unavailable. Install a compatible Python 3.9+ build manually, then rerun doctor." }
    if (-not (Confirm-Step "Install Python 3.13 in user scope?" $true)) { Add-ReportEvent "python" "skipped" "user declined"; return }
    Write-Info "Compatibility rule: Windows architecture is detected by envpilot; Python 3.13 is selected as a stable supported line, not an unbounded latest version."
    $arguments = @("install","--id","Python.Python.3.13","--exact","--scope","user","--silent","--accept-package-agreements","--accept-source-agreements")
    $process = Start-Process -FilePath "winget" -ArgumentList $arguments -Wait -PassThru
    if ($process.ExitCode -ne 0) { Stop-Envpilot "Python installation failed with exit $($process.ExitCode)." }
    $python = Get-Command python -ErrorAction SilentlyContinue
    $version = if ($python) { Get-ToolMajorVersion "python" } else { $null }
    if (-not $python -or -not $version -or $version -lt [version]"3.9") { Stop-Envpilot "Python installation completed but a Python 3.9+ command was not found. Open a new PowerShell and rerun doctor." }
    Add-ReportEvent "python" "installed" "installed compatible user-scope Python without replacing the previous interpreter" $version.ToString() "winget:Python.Python.3.13" $python.Source
    Mark-StateDone "python"
}

function Install-GitHubCli {
    $action = "checked"
    if (-not (Test-Command gh)) {
        if (-not (Test-Command winget)) { Stop-Envpilot "GitHub CLI not found and winget is unavailable." }
        $action = "installed"
        $process = Start-Process -FilePath "winget" -ArgumentList @("install","--id","GitHub.cli","--exact","--silent","--accept-package-agreements","--accept-source-agreements") -Wait -PassThru
        if ($process.ExitCode -ne 0) { Stop-Envpilot "GitHub CLI installation failed with exit $($process.ExitCode)." }
    } elseif ($Script:Upgrade) {
        if (Test-Command winget) {
            $action = "updated"
            Write-Info "Checking GitHub CLI updates with winget."
            $process = Start-Process -FilePath "winget" -ArgumentList @("upgrade","--id","GitHub.cli","--exact","--silent","--accept-package-agreements","--accept-source-agreements") -Wait -PassThru
            if ($process.ExitCode -ne 0) { Write-Warn "winget did not apply a GitHub CLI update; the existing gh command is unchanged." }
        } else {
            Write-Warn "GitHub CLI exists, but winget is unavailable; envpilot will not overwrite a system-managed installation."
        }
    }
    $ghCommand = Get-Command gh -ErrorAction SilentlyContinue
    if ($ghCommand) {
        try {
            gh auth status | Out-String | ForEach-Object { Write-Info $_.TrimEnd() }
        } catch {
            Write-Warn "Run: gh auth login -h github.com --git-protocol ssh"
        }
    }
    $version = if ($ghCommand) { (& gh --version 2>$null | Select-Object -First 1 | Out-String).Trim() } else { "" }
    Add-ReportEvent "github" $action "GitHub CLI checked or updated; auth may require user action" $version "winget/GitHub.cli" $(if ($ghCommand) { $ghCommand.Source } else { "" })
    Mark-StateDone "github"
}

function Install-Tmux {
    if (Test-Command tmux) {
        Add-ReportEvent "tmux" "skipped" "already available" "" "" (Get-Command tmux).Source
        Mark-StateDone "tmux"
        return
    }
    if (Test-Command wsl) {
        Write-Warn "Windows native tmux is not installed by envpilot. Use WSL: wsl bash envpilot.sh install tmux"
        Add-ReportEvent "tmux" "skipped" "use WSL/MSYS2 for tmux" "" "" ""
        Mark-StateDone "tmux"
        return
    }
    Write-Warn "tmux is a Unix terminal multiplexer; install WSL/MSYS2/Git Bash for tmux support."
    Add-ReportEvent "tmux" "skipped" "Windows native tmux unsupported" "" "" ""
}

function Install-One {
    param([string]$Name)
    switch ($Name) {
        "git" { Install-Git }
        "python" { Install-Python }
        "conda" { Install-Conda }
        "mamba" { Install-Conda 'mamba' }
        "mihomo" { Install-Mihomo }
        "codex" { Install-Codex }
        "github" { Install-GitHubCli }
        "tmux" { Install-Tmux }
        default { Stop-Envpilot "Unknown component: $Name" }
    }
}

function Start-InstallProgress {
    param([string]$Action,[string[]]$Steps)
    $params = @('install-progress','--','start',$Action,("asset="+$AssetPath)) + @($Steps)
    $Script:InstallOperation = Invoke-EnvpilotCore @params
}

function Complete-InstallStage {
    param([string]$Name)
    if ($Script:InstallOperation) { Invoke-EnvpilotCore install-progress -- done $Script:InstallOperation $Name }
}

function Invoke-Install {
    $Script:Platform = Get-EnvpilotPlatform
    $names = if ($Component -eq "all") { @("git","python","mihomo","conda","mamba","codex","github","tmux") } else { @($Component) }
    $action = if ($Script:Upgrade) { "update" } else { "install" }
    Start-InstallProgress $action $names
    try {
        foreach ($name in $names) {
            if ((Test-StateDone $name) -and -not $Script:Upgrade) {
                Write-Info "Skip ${name}: already marked done. Use update or -Upgrade to re-check versions."
                Add-ReportEvent $name "skipped" "already marked done"
                Complete-InstallStage $name
                continue
            }
            if (Test-StateDone $name) { Write-Info "Re-checking installed $name for compatible updates." }
            $beforeCount = $Script:Events.Count
            try { Install-One $name }
            catch {
                if ($Script:Events.Count -eq $beforeCount) { Add-ReportEvent $name 'failed' 'installer failed' }
                throw
            }
            Complete-InstallStage $name
        }
    } finally {
        try { Save-Report $action $Component }
        catch { Write-Warn 'Could not finish install report.' }
    }
    Write-Info "Install report: $Script:ReportFile"
}

function Apply-ShellProfile {
    $profilePath = Get-EnvpilotProfileTarget
    if (-not $Script:ConfigApply) {
        if (-not $Yes -and -not (Confirm-Step "Install the envpilot shell loading block?" $false)) { return }
        Save-EnvpilotSnapshot
    }
    $configPath = if ($Config) { $Config } else { Join-Path $Script:ConfigDir 'config.yaml' }
    if (Test-Path -LiteralPath $configPath) { Invoke-EnvpilotCore config-migrate --shell-apply }
    Install-EnvpilotCommand
    Invoke-EnvpilotCore shell --shell powershell --target $profilePath
    Write-Info "Shell integration installed; original profile content preserved: $profilePath"
}

function Rollback-Latest {
    if (-not (Test-Path -LiteralPath $Script:RollbackLog)) { Stop-Envpilot "No rollback records found." }
    $line = Get-Content -LiteralPath $Script:RollbackLog | Select-Object -Last 1
    $parts = $line -split "`t", 2
    if ($parts.Count -ne 2 -or -not (Test-Path -LiteralPath $parts[1])) { Stop-Envpilot "Invalid rollback record." }
    Copy-Item -LiteralPath $parts[1] -Destination $parts[0] -Force
    Write-Info "Restored $($parts[0]) from $($parts[1])"
}

function Update-Manifests {
    $script = Join-Path $Script:Root "scripts/update-manifests.py"
    $python = Get-Command python3 -ErrorAction SilentlyContinue
    if (-not $python) { $python = Get-Command python -ErrorAction SilentlyContinue }
    if (-not $python) { Stop-Envpilot "python3 or python is required to update manifests" }
    & $python.Source $script
    if ($LASTEXITCODE -ne 0) { Stop-Envpilot "Manifest update failed." }
}

function Update-MihomoCache {
    $script = Join-Path $Script:Root "scripts/update-mihomo-cache.py"
    $python = Get-Command python3 -ErrorAction SilentlyContinue
    if (-not $python) { $python = Get-Command python -ErrorAction SilentlyContinue }
    if (-not $python) { Stop-Envpilot "python3 or python is required to refresh the mihomo cache" }
    & $python.Source $script
    if ($LASTEXITCODE -ne 0) { Stop-Envpilot "mihomo cache refresh failed." }
}

function Show-Usage {
    $language = if ($Lang) { $Lang } elseif ($env:ENVPILOT_LANG -and $env:ENVPILOT_LANG -ne 'auto') { $env:ENVPILOT_LANG } else { [Globalization.CultureInfo]::CurrentUICulture.Name }
    if ($language -like 'zh*') {
@"
envpilot — 用户态环境安装与维护

  envpilot init -Lang zh-CN               创建主配置
  envpilot version                       查看软件版本（-v、-V、--version）
  envpilot help                          查看帮助（-h、-help、--help）
  envpilot config edit|validate|show      编辑、校验或查看配置
  envpilot config migrate -Preview / -Yes 查看或补齐新增字段
  envpilot config export -Portable        导出可迁移的偏好
  envpilot preflight [git|python|network] [-Json] 检查主机、安装条件或维护网络
  envpilot codex models status|refresh    查看或刷新模型目录
  envpilot completion powershell         输出补全脚本
  envpilot plan                          查看拟议变更
  envpilot apply [-Yes -NonInteractive]   应用配置
  envpilot install|update [组件]          安装或更新组件
  envpilot doctor                        只诊断，不覆盖恢复点
  envpilot snapshot                      创建文件恢复快照
  envpilot restore [快照路径] [-Preview]   预览或恢复快照
  envpilot resume                        续跑最近一次中断安装的剩余步骤
  envpilot apply-shell                   接入 Shell，保留原 profile
  envpilot shell remove                  移除受管加载块
  envpilot run -- 命令 参数               在配置环境中运行子进程
  envpilot self-update                   更新 envpilot 和管理脚本
  envpilot updates check|run|status|history|notices|enable|disable  检查更新和管理定时任务
  envpilot mihomo nodes|select|test       查看节点、交互选择或测试连通性
  envpilot mihomo start|stop|restart|status  管理代理进程
  envpilot mihomo update-subscription [-Network auto|direct|proxy]
  envpilot mihomo update-subscription -SubscriptionFile 路径  导入本地配置

选项：-Config 路径，-Lang auto|en|zh-CN，-Mode online|offline，-Prefix 路径。
"@
        return
    }

@"
envpilot - cross-platform user-space environment bootstrapper

Configuration: envpilot init; envpilot config edit; envpilot plan; envpilot apply
Host migration: envpilot preflight; envpilot config export -Portable
Update connectivity: envpilot preflight network [-Json]
Configuration upgrades: envpilot config migrate -Preview; envpilot config migrate -Yes
Completion: envpilot completion powershell
Models: envpilot codex models status|refresh
Recovery: envpilot snapshot, envpilot restore [SNAPSHOT] [-Preview], envpilot resume
Updates: envpilot updates check|run|status|history|notices|enable|disable

Usage:
  envpilot version (-v, -V, --version)
      Show the application version without loading configuration or downloading tools.
  envpilot help (-h, -help, --help)
      Show this help.
  .\envpilot.ps1 doctor
      Show system, shell, proxy, and installed tool status.
  .\envpilot.ps1 install [all|git|python|mihomo|conda|mamba|codex|github|tmux] [-Mode online|offline] [-Prefix PATH] [-AssetPath PATH] [-Upgrade] [-Yes]
      Install selected component(s). Online is the default.
  .\envpilot.ps1 update [all|git|python|mihomo|conda|mamba|codex|github|tmux]
      Re-check compatible latest versions and update existing envpilot components.
  .\envpilot.ps1 apply-shell
      Back up changes and update only the managed profile block.
  .\envpilot.ps1 rollback
      Restore the most recent envpilot-managed backup.
  .\envpilot.ps1 restore
      Restore a managed-file snapshot, with legacy baseline support.
  .\envpilot.ps1 mihomo [start|stop|restart|status|port PORT|ports PROXY_PORT API_PORT|update-subscription [URL]]
      Manage Mihomo, its two local ports, and subscription config.
  .\envpilot.ps1 mihomo nodes|select|test [GROUP] [NODE] [-Json]
      List nodes, select interactively or test reachability; selections persist per host.
  .\envpilot.ps1 mihomo update-subscription [-Network auto|direct|proxy]
  .\envpilot.ps1 mihomo update-subscription -SubscriptionFile PATH
      Refresh online or import a complete local Clash/Mihomo configuration.
  .\envpilot.ps1 codex remote [status|enable|stage|ready|warm|stop|repair|disable]
      Codex node-local runtime management is available through the Unix entrypoint.
  .\envpilot.ps1 resume
      Continue an interrupted install using saved state.
  .\envpilot.ps1 reset
      Clear saved state so install steps can run again.
  .\envpilot.ps1 update-manifests
      Refresh manifest latest metadata from upstream.
  .\envpilot.ps1 update-mihomo-cache
      Refresh the bundled stable mihomo assets in downloads/.
"@
}
. (Join-Path $Script:Root "lib/config.ps1")

try {
    if ($Help -or $Command -in @('-h','-help','--help')) { $Command = 'help' }
    elseif ($Version -or $Command -in @('-v','-version','--version')) { $Command = 'version' }
    if ($Command -eq 'version') {
        Write-Output ('envpilot ' + (Get-Content -LiteralPath (Join-Path $Script:Root 'VERSION') -Raw).Trim())
        exit 0
    }
    if ($Command -eq 'help') { Show-Usage; exit 0 }
    if ($Command -notin @("init","completion","preflight","config","plan","apply","snapshot","shell","run","self-update","updates","setup-command","doctor","install","update","upgrade","apply-shell","rollback","restore","mihomo","codex","resume","reset","update-manifests","update-mihomo-cache","self-test","help","version","-v","-version","--version","-h","-help","--help")) {
        $core = Join-Path $Script:Root 'bin/envpilot-core.exe'
        $record = Join-Path $Script:ConfigDir 'core-path'
        if (!(Test-Path -LiteralPath $core) -and (Test-Path -LiteralPath $record)) { $core = (Get-Content -LiteralPath $record -Raw).Trim() }
        $hint = if ($Command -match '^[a-z-]{1,48}$' -and (Test-Path -LiteralPath $core)) { & $core suggest "word=$Command" | Select-Object -First 1 }
        if ($hint) { throw "Unknown command / 未知命令。 $hint ?" }
        throw 'Unknown command / 未知命令。 envpilot help'
    }
    if ($Command -eq 'completion') { Invoke-EnvpilotCore completion $Component; exit 0 }
    if ($Command -eq 'restore' -and ($Component -ne 'all' -or (Test-Path -LiteralPath (Join-Path $Script:ConfigDir 'latest-snapshot')))) {
        $restoreArgs = @('restore')
        if ($Component -ne 'all') { $restoreArgs += $Component }
        if ($Preview) { $restoreArgs += '--preview' }
        Invoke-EnvpilotCore @restoreArgs
        exit 0
    }
    if ($Command -eq 'restore' -and $Preview) { throw 'Preview requires a versioned snapshot.' }
    if ($Command -eq 'preflight') {
        $arguments = @('host-preflight', '--format', $(if ($Json) { 'json' } else { 'text' }))
        if ($Component -ne 'all') { $arguments += @('--target', $Component) }
        Invoke-EnvpilotCore @arguments
        exit 0
    }
    if ($Command -in @("updates","doctor")) { Set-EnvpilotConfigOverrides }
    elseif ($Command -notin @("help","self-test","update-manifests","update-mihomo-cache","init","config","plan")) { Import-EnvpilotConfig }
    $needsUpdateLock = $Command -in @('install','update','upgrade','self-update','apply','resume','reset') -or ($Command -eq 'mihomo' -and $Component -in @('start','stop','restart','select','port','ports','update-subscription','subscription'))
    if ($needsUpdateLock -and $env:ENVPILOT_UPDATE_LOCK_HELD -ne '1') {
        $reentry = @()
        foreach ($entry in $Script:ExplicitParameters.GetEnumerator()) {
            if ($entry.Key -eq 'CommandArgs') { continue }
            if ($entry.Value -is [System.Management.Automation.SwitchParameter]) {
                if ($entry.Value.IsPresent) { $reentry += '-' + $entry.Key }
            } else { $reentry += @('-' + $entry.Key) + @([string]$entry.Value) }
        }
        $reentry += @($CommandArgs)
        $shellExe = if ($PSVersionTable.PSEdition -eq 'Core') { Join-Path $PSHOME 'pwsh.exe' } else { Join-Path $PSHOME 'powershell.exe' }
        & (Get-EnvpilotCore) update-lock -- $shellExe -NoProfile -File (Join-Path $Script:Root 'envpilot.ps1') @reentry
        exit $LASTEXITCODE
    }
    if ($Command -notin @("help","doctor","plan","config","init","updates")) {
        Initialize-Envpilot
    }
    switch ($Command) {
        "init" {
            $path = if ($Config) { $Config } else { Join-Path $Script:ConfigDir 'config.yaml' }
            if (!$Policy -and !$Yes -and !$NonInteractive -and ![Console]::IsInputRedirected -and [Environment]::UserInteractive -and !(Test-Path -LiteralPath $path)) {
                $answer = Read-Host 'Maintenance / 维护策略 [1 check only 仅检查 / 2 install 夜间安装 03:00–05:00; 1]'
                if ($answer -eq '2') { $Policy = 'nightly' } elseif ($answer -notin @('1','')) { throw 'Choose 1 or 2 / 请输入 1 或 2' }
            }
            Invoke-EnvpilotCore init --policy $(if ($Policy) { $Policy } else { 'check' }) --lang $(if ($Lang) { $Lang } else { "auto" })
        }
        "config" {
            if ($Component -eq "edit") { Invoke-EnvpilotCore config-edit }
            elseif ($Component -in @('show','validate','all')) { Invoke-EnvpilotCore $(if ($Component -eq 'all') { 'show' } else { $Component }) }
            elseif ($Component -eq 'migrate') { Invoke-EnvpilotCore config-migrate $(if ($Yes -and !$Preview) { '--apply' } else { '--preview' }) }
            elseif ($Component -eq 'export' -and $CodexPreferences -and !$Portable) { Invoke-EnvpilotCore config-codex-preferences }
            elseif ($Component -eq 'export' -and $Portable -and !$CodexPreferences) { Invoke-EnvpilotCore config-portable }
            else { throw 'Use config edit, validate, show, migrate -Preview/-Yes or export -Portable.' }
        }
        "plan" { Invoke-EnvpilotCore plan --shell powershell --target (Get-EnvpilotProfileTarget) }
        "apply" { Apply-EnvpilotConfig }
        "snapshot" { Save-EnvpilotSnapshot }
        "setup-command" { Install-EnvpilotCommand }
        "shell" { Invoke-EnvpilotCore shell $Component --shell powershell --target (Get-EnvpilotProfileTarget) }
        "self-update" {
            $historyId = Invoke-EnvpilotCore history-begin envpilot
            $historyExit = "1"
            try { Update-EnvpilotSelf; $historyExit = "0" } finally { Invoke-EnvpilotCore history-finish $historyId $historyExit }
        }
        "updates" {
            $updateArgs = @('updates', $(if ($Component -eq 'all') { 'status' } else { $Component }), '--format', $(if ($Json) { 'json' } else { 'text' }), '--days', [string]$Days)
            if ($HistoryComponent) { $updateArgs += @('--component', $HistoryComponent) }
            if ($HistoryHost) { $updateArgs += @('--host', $HistoryHost) }
            if ($HistoryScope) { $updateArgs += @('--scope', $HistoryScope) }
            Invoke-EnvpilotCore @updateArgs
        }
        "run" {
            $runArgs = @($Component,$Value,$Value2) + @($CommandArgs) | Where-Object { $null -ne $_ -and $_ -ne '--' }
            & (Get-EnvpilotCore) run --config $(if ($Config) { $Config } else { Join-Path $Script:ConfigDir 'config.yaml' }) -- @runArgs
            exit $LASTEXITCODE
        }
        "doctor" { Invoke-EnvpilotCore updates status --format $(if ($Json) { "json" } else { "text" }); if (!$Json) { Import-EnvpilotConfig; Show-Doctor } }
        "install" { Save-EnvpilotSnapshot; Invoke-Install }
        { $_ -in @("update","upgrade") } { Save-EnvpilotSnapshot; $Script:Upgrade = $true; Invoke-Install }
        "apply-shell" { Apply-ShellProfile }
        "rollback" { Rollback-Latest }
        "restore" { if (Test-Path -LiteralPath (Join-Path $Script:ConfigDir "latest-snapshot")) { Invoke-EnvpilotCore restore } else { Restore-Baseline } }
        "mihomo" {
            if ($Component -in @('update-subscription','subscription')) {
                $historyId = Invoke-EnvpilotCore history-begin subscription
                $historyExit = "1"
                try { Invoke-MihomoCommand; $historyExit = "0" } finally { Invoke-EnvpilotCore history-finish $historyId $historyExit }
            } else { Invoke-MihomoCommand }
        }
        "codex" {
            if ($Component -eq 'models') { Invoke-EnvpilotCore codex-models $(if ($Value) { $Value } else { 'status' }) --format $(if ($Json) { 'json' } else { 'text' }); exit $LASTEXITCODE }
            else { Invoke-CodexCommand }
        }
        "resume" {
            $options = @('install-progress','--','resume')
            if ($Yes) { $options += '--yes' }
            if ($NonInteractive) { $options += '--non-interactive' }
            Invoke-EnvpilotCore @options
        }
        "reset" { Invoke-EnvpilotCore install-progress -- reset; Remove-Item -LiteralPath $Script:StateFile -Force -ErrorAction SilentlyContinue; Write-Info "State reset." }
        "update-manifests" { Update-Manifests }
        "update-mihomo-cache" { Update-MihomoCache }
        "self-test" { & (Join-Path $Script:Root "tests/test-envpilot.ps1") }
        "help" { Show-Usage }
    }
} catch {
    Write-Error $_
    exit 1
}

finally {
    foreach ($entry in $Script:PreviousEnv.GetEnumerator()) { if ($null -eq $entry.Value) { Remove-Item -LiteralPath ("Env:" + $entry.Key) -ErrorAction SilentlyContinue } else { [Environment]::SetEnvironmentVariable($entry.Key, $entry.Value) } }
    $env:ENVPILOT_OVERRIDES = $Script:PreviousOverrides
}
