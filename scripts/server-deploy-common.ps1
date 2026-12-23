# Shared by Deploy-Server.ps1, Rollback-Server.ps1 and setup-server-access.ps1.
# Uses only Windows OpenSSH, tar and the project's Go toolchain.
Set-StrictMode -Version 2
$ErrorActionPreference = 'Stop'
$Repo = Split-Path -Parent $PSScriptRoot
$DeployDir = Join-Path $Repo '.deploy'          # Local history, logs and builds; ignored by Git.
$HistoryFile = Join-Path $DeployDir 'history.jsonl'
$Ssh = Join-Path $env:WINDIR 'System32\OpenSSH\ssh.exe'
$Scp = Join-Path $env:WINDIR 'System32\OpenSSH\scp.exe'
$Utf8 = New-Object Text.UTF8Encoding($false)
$script:LogFile = $null
$script:LockStream = $null

function Write-Step([string]$Text) {
    Write-Host $Text
    if ($script:LogFile) { [IO.File]::AppendAllText($script:LogFile, "$Text`r`n", $Utf8) }
}
function Start-DeployLog([string]$Name) {
    New-Item -ItemType Directory -Force -Path (Join-Path $DeployDir 'logs') | Out-Null
    try { $script:LockStream = [IO.File]::Open((Join-Path $DeployDir 'lock'), 'OpenOrCreate', 'ReadWrite', 'None') }
    catch { throw 'Another deployment or rollback is already running on this computer.' }
    $script:LogFile = Join-Path $DeployDir ('logs\{0}-{1}.log' -f [DateTime]::UtcNow.ToString('yyyyMMddTHHmmssZ'), $Name)
}
function Stop-DeployLog { if ($script:LockStream) { $script:LockStream.Dispose(); $script:LockStream = $null } }
function Invoke-Tool([string]$Description, [scriptblock]$Command) {
    # Native tools write progress to stderr, which PowerShell 5.1 would treat as an error.
    $ErrorActionPreference = 'Continue'
    & $Command 2>&1 | ForEach-Object { Write-Step "  $_" }
    if ($LASTEXITCODE -ne 0) { throw "$Description failed." }
}
function Get-DeployConfig {
    $path = Join-Path $Repo 'deploy\server.local.json'
    if (!(Test-Path -LiteralPath $path)) { throw 'deploy\server.local.json is missing. Copy deploy\server.example.json to that name and fill it in.' }
    $c = Get-Content -LiteralPath $path -Raw | ConvertFrom-Json
    if ($c.host -notmatch '^[a-zA-Z0-9][a-zA-Z0-9.-]{0,252}$') { throw 'Invalid host in deploy\server.local.json' }
    if ($c.user -notmatch '^[a-z_][a-z0-9_-]{0,31}$') { throw 'Invalid user in deploy\server.local.json' }
    if ([int]$c.port -lt 1 -or [int]$c.port -gt 65535) { throw 'Invalid port in deploy\server.local.json' }
    if ($c.host_key -notmatch '^ssh-ed25519 [A-Za-z0-9+/]+=*$') { throw 'host_key must be the server''s ssh-ed25519 public host key' }
    $c.identity_file = [Environment]::ExpandEnvironmentVariables($c.identity_file)
    New-Item -ItemType Directory -Force -Path $DeployDir | Out-Null
    $name = $c.host; if ([int]$c.port -ne 22) { $name = '[{0}]:{1}' -f $c.host, $c.port }
    [IO.File]::WriteAllText((Join-Path $DeployDir 'known_hosts'), "$name $($c.host_key)`n", $Utf8)
    return $c
}
function Get-SshOptions($Config, [switch]$PasswordOnly) {
    # Only the pinned host key is accepted. A changed key stops the connection.
    $o = @('-F', 'none', '-o', 'StrictHostKeyChecking=yes', '-o', 'HostKeyAlgorithms=ssh-ed25519',
        '-o', ('UserKnownHostsFile=\"{0}\"' -f (Join-Path $DeployDir 'known_hosts').Replace('\', '/')),
        '-o', 'GlobalKnownHostsFile=none', '-o', 'UpdateHostKeys=no', '-o', 'ConnectTimeout=15',
        '-o', 'ServerAliveInterval=15', '-o', 'ServerAliveCountMax=4', '-o', 'ForwardAgent=no', '-o', 'ForwardX11=no')
    if ($PasswordOnly) { $o += @('-o', 'PubkeyAuthentication=no') }
    elseif (Test-Path -LiteralPath $Config.identity_file) { $o += @('-i', $Config.identity_file, '-o', 'IdentitiesOnly=yes') }
    return $o
}
function Invoke-Server($Config, [string]$Command) {
    # Streams server output to screen and log. Prompts, if any, go straight to the console.
    $options = Get-SshOptions $Config
    $result = $null
    & $Ssh @options -p $Config.port "$($Config.user)@$($Config.host)" $Command | ForEach-Object {
        if ($_ -match '^YAKRELAY_RESULT (\{.*\})$') { $result = $Matches[1] | ConvertFrom-Json } else { Write-Step "  $_" }
    }
    return [pscustomobject]@{ ExitCode = $LASTEXITCODE; Result = $result }
}
function Send-Bundle($Config, [string]$Directory, [string]$Id) {
    # One tar file, checked against its local SHA-256 before the server opens it.
    $tar = Join-Path $DeployDir "bundle-$Id.tar"
    $names = @(Get-ChildItem -LiteralPath $Directory -File | ForEach-Object { $_.Name })
    try {
        Invoke-Tool 'Packing' { & (Join-Path $env:WINDIR 'System32\tar.exe') -cf $tar -C $Directory $names }
        $hash = (Get-FileHash -LiteralPath $tar -Algorithm SHA256).Hash.ToLowerInvariant()
        $options = Get-SshOptions $Config
        & $Scp @options -P $Config.port $tar "$($Config.user)@$($Config.host):/root/.yakrelay-upload-$Id.tar"
        if ($LASTEXITCODE -ne 0) { throw 'Upload failed. The server was not changed.' }
        return $hash
    } finally { Remove-Item -LiteralPath $tar -Force -ErrorAction SilentlyContinue }
}
function Get-RemoteCommand([string]$Id, [string]$Hash, [string]$Arguments, [string]$Script = 'server-release.sh', [string]$Runner = 'bash') {
    # No double quotes here: Windows PowerShell would strip them. @DIR@ is the unpacked upload.
    $c = 'f=/root/.yakrelay-upload-@ID@.tar; d=$(mktemp -d /root/.yakrelay-deploy.XXXXXX) || exit 1; ' +
        'if printf ''%s  %s\n'' @HASH@ $f | sha256sum -c --status && tar -xf $f -C $d --no-same-owner; ' +
        'then @RUNNER@ $d/@SCRIPT@ @ARGS@; rc=$?; else echo ERROR: upload verification failed; rc=1; fi; rm -rf -- $d $f; exit $rc'
    return $c.Replace('@RUNNER@', $Runner).Replace('@SCRIPT@', $Script).Replace('@ARGS@', $Arguments).Replace('@DIR@', '$d').Replace('@HASH@', $Hash).Replace('@ID@', $Id)
}
function Copy-RemoteScript([string]$Directory, [string]$Script = 'server-release.sh') {
    $text = [IO.File]::ReadAllText((Join-Path $PSScriptRoot $Script)).Replace("`r`n", "`n")
    [IO.File]::WriteAllText((Join-Path $Directory $Script), $text, $Utf8)
}
function New-TempDirectory([string]$Name) {
    $d = Join-Path $DeployDir $Name
    New-Item -ItemType Directory -Force -Path $d | Out-Null
    return $d
}
function Add-History($Entry) {
    [IO.File]::AppendAllText($HistoryFile, (($Entry | ConvertTo-Json -Compress) + "`n"), $Utf8)
}
