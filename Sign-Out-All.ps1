# Ends every user sign-in on the YakRelay server. Accounts and passwords do not change.
[CmdletBinding()]
param([switch]$Yes)
. (Join-Path $PSScriptRoot 'scripts\server-deploy-common.ps1')
$exit = 1; $work = $null
try {
    if (!$Yes -and (Read-Host 'Sign out ALL users from the server? Type Y') -ne 'y') { throw 'Cancelled. Nobody was signed out.' }
    Start-DeployLog 'sign-out-all'
    $config = Get-DeployConfig
    $id = [DateTime]::UtcNow.ToString('yyyyMMddTHHmmssZ') + '-signout'
    $work = New-TempDirectory "work-$id"
    Copy-RemoteScript $work 'server-reset-password.py'
    $hash = Send-Bundle $config $work $id
    $command = Get-RemoteCommand $id $hash '--sign-out-all' 'server-reset-password.py' 'python3'
    $options = Get-SshOptions $config
    & $Ssh @options -p $config.port "$($config.user)@$($config.host)" $command
    $exit = $LASTEXITCODE
    Write-Step "Sign out all: exit code $exit"
} catch { Write-Step "FAILED: $($_.Exception.Message)" }
finally {
    if ($work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
    Stop-DeployLog
    exit $exit
}
