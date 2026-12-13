[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Server,
    [Parameter(Mandatory)][ValidatePattern('^yakrelay-device-[a-z0-9-]{1,40}$')][string]$DeviceAccount,
    [ValidateRange(1,65535)][int]$SSHPort=22,
    [Parameter(Mandatory)][ValidateRange(20000,29999)][int]$RelayPort,
    [Parameter(Mandatory)][ValidateRange(18000,18999)][int]$AdapterPort,
    [Parameter(Mandatory)][string]$IdentityFile,
    [Parameter(Mandatory)][string]$KnownHostsFile,
    [string]$PrivateDirectory,
    [switch]$CheckConfig
)
$ErrorActionPreference='Stop'
# Operator-provisioned private pilot. No shell, arbitrary forwarding, agent,
# default identities, password or automatic host-key acceptance.
if($Server.Length -gt 253 -or $Server -notmatch '^(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$'){throw 'Expected a server DNS name'}
$ssh=Join-Path $env:WINDIR 'System32\OpenSSH\ssh.exe'
$s=Get-AuthenticodeSignature -FilePath $ssh
if($s.Status -ne 'Valid' -or !$s.SignerCertificate -or $s.SignerCertificate.Subject -notmatch '(^|,\s*)O=Microsoft Corporation(,|$)'){throw 'Official Windows OpenSSH client required'}
function PrivatePath([string]$raw){
    $i=Get-Item -LiteralPath $raw -ErrorAction Stop
    if($i.PSIsContainer -or ($i.Attributes -band [IO.FileAttributes]::ReparsePoint) -or $i.FullName -match '[%"'']|[\r\n]'){throw 'Invalid private file path'}
    $allowed=@([Security.Principal.WindowsIdentity]::GetCurrent().User.Value,'S-1-5-18')
    foreach($r in (Get-Acl -LiteralPath $i.FullName).Access){
        if($r.AccessControlType -eq 'Allow' -and $r.IdentityReference.Translate([Security.Principal.SecurityIdentifier]).Value -notin $allowed){throw 'Private file ACL is not restricted'}
    }
    return $i.FullName.Replace('\','/')
}
if($PrivateDirectory){
    $dir=Get-Item -LiteralPath $PrivateDirectory -ErrorAction Stop
    if(!$dir.PSIsContainer -or ($dir.Attributes -band [IO.FileAttributes]::ReparsePoint)){throw 'Invalid approved directory'}
    $allowed=@([Security.Principal.WindowsIdentity]::GetCurrent().User.Value,'S-1-5-18')
    foreach($r in (Get-Acl -LiteralPath $dir.FullName).Access){
        if($r.AccessControlType -eq 'Allow' -and $r.IdentityReference.Translate([Security.Principal.SecurityIdentifier]).Value -notin $allowed){throw 'Private directory ACL is not restricted'}
    }
    foreach($name in @('connection.json','device','known_hosts','adapter.crt','adapter.key','native.token','bridge.sha256')){
        $null=PrivatePath (Join-Path $dir.FullName $name)
    }
}
$key=PrivatePath $IdentityFile
$known=PrivatePath $KnownHostsFile
$forward=('127.0.0.1:{0}:127.0.0.1:{1}' -f $RelayPort,$AdapterPort)
$sshArgs=@('-F','none','-N','-T','-p',"$SSHPort",'-i',$key,
 '-o','BatchMode=yes','-o','IdentitiesOnly=yes','-o','IdentityAgent=none',
 '-o','PasswordAuthentication=no','-o','KbdInteractiveAuthentication=no',
 '-o','StrictHostKeyChecking=yes','-o',('UserKnownHostsFile="'+$known+'"'),
 '-o','GlobalKnownHostsFile=none','-o','UpdateHostKeys=no',
 '-o','ExitOnForwardFailure=yes','-o','ServerAliveInterval=20','-o','ServerAliveCountMax=3',
 '-o','ConnectTimeout=10','-o','ForwardAgent=no','-o','ForwardX11=no',
 '-o','ControlMaster=no','-o','ProxyCommand=none','-o','ProxyJump=none',
 '-R',$forward,($DeviceAccount+'@'+$Server))
if($CheckConfig){
    # No network connection is made by ssh -G.
    $lines=@(& $ssh -G @sshArgs 2>$null)
    if($LASTEXITCODE -ne 0){throw 'OpenSSH configuration rejected'}
    foreach($expected in @('exitonforwardfailure yes','batchmode yes','identitiesonly yes','forwardagent no')){
        if($lines -notcontains $expected){throw "Missing required effective option: $expected"}
    }
    if($lines -notcontains 'stricthostkeychecking true' -and $lines -notcontains 'stricthostkeychecking yes'){throw 'Strict host verification not effective'}
    if(!($lines -match '^remoteforward ')){throw 'No effective remote forward'}
    Write-Output 'SSH_PILOT_CONFIG_VERIFIED_NO_NETWORK'
    exit 0
}
# Only run after the VPS owner approves this identity and exact loopback port.
& $ssh @sshArgs
exit $LASTEXITCODE
