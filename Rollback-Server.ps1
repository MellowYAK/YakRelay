# Returns the server to the previous YakRelay binary. It does not restore databases.
[CmdletBinding()]
param([switch]$Yes, [ValidatePattern('^([a-f0-9]{40})?$')][string]$Release = '')
. (Join-Path $PSScriptRoot 'scripts\server-deploy-common.ps1')
$entry = $null; $exit = 1; $work = $null
try {
    Start-DeployLog 'rollback'
    $config = Get-DeployConfig
    $time = [DateTime]::UtcNow
    Write-Step "YakRelay server rollback on $($config.host)"
    if (!$Yes) {
        Write-Host '  The previous YakRelay version replaces the current one. Accounts, databases and settings are not touched.'
        if ((Read-Host 'Roll back now? (Y/N)') -notmatch '^(y|yes)$') { Write-Step 'Cancelled. Nothing was changed.'; $exit = 0; return }
    }
    $id = $time.ToString('yyyyMMddTHHmmssZ') + '-rollback'
    $entry = [ordered]@{ time = $time.ToString('o'); action = 'rollback'; result = 'failed'; build = $null; version = $null
        components = $null; previous_build = $null; previous_version = $null; error = $null }
    $work = New-TempDirectory "work-$id"
    Copy-RemoteScript $work
    $hash = Send-Bundle $config $work $id
    $entry.result = 'unknown'
    $run = Invoke-Server $config (Get-RemoteCommand $id $hash "rollback $Release".Trim())
    if ($run.Result) {
        $entry.result = $run.Result.result; $entry.components = $run.Result.services
        $entry.build = $run.Result.build; $entry.version = $run.Result.version
        $entry.previous_build = $run.Result.previous_build; $entry.previous_version = $run.Result.previous_version
    } elseif ($run.ExitCode -ne 255) { $entry.result = 'failed' }
    switch ($entry.result) {
        'success' { Write-Step "DONE. The server runs $($entry.version)."; $exit = 0 }
        'restored' { throw 'That version failed its health check. The server stayed on the version it had.' }
        'recovery_failed' { throw 'Rollback and automatic recovery both failed. Check the server now.' }
        'unknown' { throw 'The connection was lost. Check with: Deploy-Server.cmd -Status' }
        default { throw 'The server refused the rollback. The running version was not changed.' }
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
