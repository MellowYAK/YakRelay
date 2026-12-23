# Shows which step each recent client sign-in reached on the server. Changes nothing.
[CmdletBinding()]
param([ValidateRange(1, 999)][int]$Hours = 24)
. (Join-Path $PSScriptRoot 'scripts\server-deploy-common.ps1')
$exit = 1; $work = $null
try {
    Start-DeployLog 'logins'
    $config = Get-DeployConfig
    $id = [DateTime]::UtcNow.ToString('yyyyMMddTHHmmssZ') + '-logins'
    $work = New-TempDirectory "work-$id"
    Copy-RemoteScript $work 'server-logins.sh'
    $hash = Send-Bundle $config $work $id
    $exit = (Invoke-Server $config (Get-RemoteCommand $id $hash "$Hours" 'server-logins.sh')).ExitCode
} catch { Write-Step "FAILED: $($_.Exception.Message)" }
finally {
    if ($work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
    Stop-DeployLog
    exit $exit
}
