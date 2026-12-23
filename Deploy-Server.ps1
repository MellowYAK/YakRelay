# Builds the server from this folder and deploys it over SSH. See docs/DEPLOY_SERVER_HE.md.
[CmdletBinding()]
param([switch]$Yes, [switch]$Status)
. (Join-Path $PSScriptRoot 'scripts\server-deploy-common.ps1')

function Get-GoTool {
    $wanted = (Get-Content -LiteralPath (Join-Path $Repo 'build\locks\go.json') -Raw | ConvertFrom-Json).version
    $go = Join-Path $Repo ".tools\go$wanted\go\bin\go.exe"
    if (!(Test-Path -LiteralPath $go)) {
        $found = Get-Command go.exe -ErrorAction SilentlyContinue
        if (!$found) { throw "Go $wanted was not found. Extract it to .tools\go$wanted (see build\locks\go.json)." }
        $go = $found.Source
    }
    $env:GOTOOLCHAIN = 'local'
    $env:GOCACHE = Join-Path $Repo '.cache\go-build'; $env:GOMODCACHE = Join-Path $Repo '.cache\go-mod'
    $actual = (& $go version | Out-String).Trim()
    if ($actual -notmatch "^go version go$([regex]::Escape($wanted)) ") { throw "Go $wanted is required, found: $actual" }
    return $go
}
function Get-SourceFingerprint {
    # Identifies the exact local source, committed or not.
    $files = @(Get-ChildItem -LiteralPath (Join-Path $Repo 'cmd'), (Join-Path $Repo 'internal') -Recurse -File) +
        @('go.mod', 'go.sum', 'VERSION' | ForEach-Object { Get-Item -LiteralPath (Join-Path $Repo $_) })
    $lines = $files | Sort-Object FullName | ForEach-Object { '{0} {1}' -f (Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash, $_.FullName.Substring($Repo.Length) }
    $sha = [Security.Cryptography.SHA256]::Create()
    return ([BitConverter]::ToString($sha.ComputeHash($Utf8.GetBytes($lines -join "`n"))) -replace '-', '').ToLowerInvariant()
}
function Get-GitState {
    $state = @{ Commit = $null; Local = $true }
    if (!(Get-Command git.exe -ErrorAction SilentlyContinue)) { return $state }
    $ErrorActionPreference = 'Continue'
    $commit = & git.exe -C $Repo rev-parse HEAD 2>$null
    if ($LASTEXITCODE -ne 0 -or $commit -notmatch '^[a-f0-9]{40}$') { return $state }
    $changes = @(& git.exe -C $Repo status --porcelain 2>$null)
    return @{ Commit = $commit; Local = ($LASTEXITCODE -ne 0 -or $changes.Count -gt 0) }
}

$entry = $null; $exit = 1; $work = $null
try {
    if ($Status) { Start-DeployLog 'status' } else { Start-DeployLog 'deploy' }
    $config = Get-DeployConfig
    $time = [DateTime]::UtcNow
    if ($Status) {
        $id = $time.ToString('yyyyMMddTHHmmssZ') + '-status'
        $work = New-TempDirectory "work-$id"
        Copy-RemoteScript $work
        $hash = Send-Bundle $config $work $id
        $exit = (Invoke-Server $config (Get-RemoteCommand $id $hash 'status')).ExitCode
        return
    }
    $version = (Get-Content -LiteralPath (Join-Path $Repo 'VERSION') -Raw).Trim()
    $git = Get-GitState
    $short = 'nogit'; if ($git.Commit) { $short = $git.Commit.Substring(0, 7) }
    $kind = 'clean'; if ($git.Local) { $kind = 'local' }
    Write-Step "YakRelay server deployment"
    Write-Step "  Version: $version   Commit: $short   Uncommitted changes: $(if ($git.Local) { 'yes' } else { 'no' })"
    Write-Step "  Server:  $($config.user)@$($config.host)"
    if (!$Yes) {
        Write-Host '  YakRelay services on the server restart briefly. Accounts, databases and settings are not touched.'
        if ((Read-Host 'Deploy now? (Y/N)') -notmatch '^(y|yes)$') { Write-Step 'Cancelled. Nothing was changed.'; $exit = 0; return }
    }
    $go = Get-GoTool
    $source = Get-SourceFingerprint
    $build = '{0}-{1}-{2}-{3}' -f $time.ToString('yyyyMMddTHHmmssZ'), $short, $kind, $source.Substring(0, 8)
    $entry = [ordered]@{ time = $time.ToString('o'); action = 'deploy'; result = 'failed'; build = $build; version = $version
        commit = $git.Commit; local_changes = [bool]$git.Local; source_sha256 = $source; binary_sha256 = $null
        components = $null; previous_build = $null; previous_version = $null; error = $null }
    $work = New-TempDirectory "work-$build"
    $binary = Join-Path $work 'yakrelay-server'

    Push-Location $Repo
    try {
        Write-Step '1/4 Checking the source (vet and tests)...'
        Invoke-Tool 'go vet' { & $go vet ./... }
        Invoke-Tool 'Tests' { & $go test ./... }
        Write-Step '2/4 Building for Linux...'
        $saved = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
        try {
            $env:GOOS = 'linux'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
            # Without VCS stamping, identical server source gives an identical binary and no needless restart.
            Invoke-Tool 'Build' { & $go build -trimpath -buildvcs=false -o $binary ./cmd/yakrelay-server }
        } finally { $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $saved }
    } finally { Pop-Location }
    if ((Get-SourceFingerprint) -ne $source) { throw 'Source files changed during the build. Save your work and deploy again.' }

    $entry.binary_sha256 = (Get-FileHash -LiteralPath $binary -Algorithm SHA256).Hash.ToLowerInvariant()
    [IO.File]::WriteAllText((Join-Path $work 'VERSION'), "$version`n", $Utf8)
    [IO.File]::WriteAllText((Join-Path $work 'BUILD_ID'), "$build`n", $Utf8)
    $manifest = [ordered]@{ build = $build; version = $version; commit = $git.Commit; local_changes = [bool]$git.Local; source_sha256 = $source; built_at = $time.ToString('o'); target = 'linux/amd64' }
    [IO.File]::WriteAllText((Join-Path $work 'BUILD.json'), (($manifest | ConvertTo-Json) + "`n"), $Utf8)
    $sums = foreach ($f in 'yakrelay-server', 'VERSION', 'BUILD_ID', 'BUILD.json') { '{0}  {1}' -f (Get-FileHash -LiteralPath (Join-Path $work $f) -Algorithm SHA256).Hash.ToLowerInvariant(), $f }
    [IO.File]::WriteAllText((Join-Path $work 'SHA256SUMS'), (($sums -join "`n") + "`n"), $Utf8)
    Copy-RemoteScript $work

    Write-Step "3/4 Uploading build $build..."
    $hash = Send-Bundle $config $work $build
    Write-Step '4/4 Installing on the server...'
    $entry.result = 'unknown'
    $run = Invoke-Server $config (Get-RemoteCommand $build $hash 'deploy @DIR@')
    if ($run.Result) {
        $entry.result = $run.Result.result; $entry.components = $run.Result.services
        $entry.previous_build = $run.Result.previous_build; $entry.previous_version = $run.Result.previous_version
    } elseif ($run.ExitCode -ne 255) { $entry.result = 'failed' }
    switch ($entry.result) {
        'success' { Write-Step 'DONE. The new version is running.'; $exit = 0 }
        'unchanged' { Write-Step 'DONE. The server already had this version.'; $exit = 0 }
        'restored' { throw 'The new version failed its health check. The previous version was restored.' }
        'recovery_failed' { throw 'The new version failed and automatic recovery also failed. Check the server now.' }
        'unknown' { throw 'The connection was lost. The server finishes or reverts by itself. Check with: Deploy-Server.cmd -Status' }
        default { throw 'The server refused the deployment. The running version was not changed.' }
    }
} catch {
    if ($entry) { $entry.error = $_.Exception.Message }
    Write-Step "FAILED: $($_.Exception.Message)"
} finally {
    if ($entry) { Add-History $entry }
    if ($work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
    if ($script:LogFile) { Write-Host "Log: $script:LogFile" }
    Stop-DeployLog
    exit $exit
}
