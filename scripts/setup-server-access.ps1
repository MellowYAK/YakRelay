# One-time setup by the owner: creates a deployment SSH key on this computer and
# authorizes it on the server. The server password is typed only into ssh itself.
[CmdletBinding()]
param()
. (Join-Path $PSScriptRoot 'server-deploy-common.ps1')
$exit = 1
try {
    $config = Get-DeployConfig
    $key = $config.identity_file
    $keygen = Join-Path $env:WINDIR 'System32\OpenSSH\ssh-keygen.exe'
    if (!(Test-Path -LiteralPath $key)) {
        New-Item -ItemType Directory -Force -Path (Split-Path -Parent $key) | Out-Null
        # No passphrase, so that deployment is one click. Windows file permissions protect the key.
        # To add a passphrase later: ssh-keygen -p -f <key>
        & $keygen -q -t ed25519 -f $key -C 'yakrelay-deploy' -N '""'
        if ($LASTEXITCODE -ne 0) { throw 'The key was not created.' }
    } else {
        $ErrorActionPreference = 'Continue'
        $null = & $keygen -y -P '""' -f $key 2>&1
        $locked = $LASTEXITCODE -ne 0
        $ErrorActionPreference = 'Stop'
        if ($locked) {
            Write-Host 'The deployment key has a passphrase. Type it once, then press Enter twice to remove it.'
            & $keygen -p -f $key
            if ($LASTEXITCODE -ne 0) { throw 'The passphrase was not changed.' }
        }
    }
    $public = ([IO.File]::ReadAllText("$key.pub")).Trim()
    if ($public -notmatch '^ssh-ed25519 [A-Za-z0-9+/]+=*( [A-Za-z0-9._@-]+)?$') { throw 'Unexpected public key format.' }
    Write-Host "Type the server password for $($config.user)@$($config.host) when asked. Nothing appears while you type."
    $options = Get-SshOptions $config -PasswordOnly
    $command = 'umask 077; mkdir -p ~/.ssh && touch ~/.ssh/authorized_keys && { grep -qxF ''@KEY@'' ~/.ssh/authorized_keys || printf ''\n%s\n'' ''@KEY@'' >> ~/.ssh/authorized_keys; }'.Replace('@KEY@', $public)
    & $Ssh @options -p $config.port "$($config.user)@$($config.host)" $command
    if ($LASTEXITCODE -ne 0) { throw 'The server did not accept the login.' }
    $options = Get-SshOptions $config
    & $Ssh @options -o PasswordAuthentication=no -o KbdInteractiveAuthentication=no -p $config.port "$($config.user)@$($config.host)" 'echo Connected to $(hostname)'
    if ($LASTEXITCODE -ne 0) { throw 'The key was added but login with it failed.' }
    Write-Host 'DONE. Deploy-Server.cmd now works without the server password. You can change that password at any time.'
    $exit = 0
} catch { Write-Host "FAILED: $($_.Exception.Message)" }
exit $exit
