# Sets a new password for one existing YakRelay account. The password is typed at a hidden
# prompt that runs on the server, so it is never stored, logged or passed as an argument here.
[CmdletBinding()]
param([string]$Account)
. (Join-Path $PSScriptRoot 'scripts\server-deploy-common.ps1')
$exit = 1; $work = $null
try {
    if (!$Account) { $Account = Read-Host 'Account name' }
    $Account = $Account.Trim().ToLowerInvariant()
    if ($Account -notmatch '^[a-z0-9][a-z0-9._@-]{0,62}$') { throw 'Invalid account name. Use English letters, for example: alice' }
    Start-DeployLog 'reset-password'
    $config = Get-DeployConfig
    $id = [DateTime]::UtcNow.ToString('yyyyMMddTHHmmssZ') + '-reset'
    $work = New-TempDirectory "work-$id"
    Copy-RemoteScript $work 'server-reset-password.py'
    $hash = Send-Bundle $config $work $id
    $command = Get-RemoteCommand $id $hash $Account 'server-reset-password.py' 'python3'
    $options = Get-SshOptions $config
    # -t gives the prompt a terminal. The output is not captured, so nothing typed can reach the log.
    & $Ssh @options -t -p $config.port "$($config.user)@$($config.host)" $command
    $exit = $LASTEXITCODE
    Write-Step "Password reset for ${Account}: exit code $exit"
} catch { Write-Step "FAILED: $($_.Exception.Message)" }
finally {
    if ($work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
    Stop-DeployLog
    exit $exit
}
