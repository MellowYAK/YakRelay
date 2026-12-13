[CmdletBinding()]
param([switch]$InstallMissing)
$ErrorActionPreference='Stop'
function Get-SSHState {
    $dir=Join-Path $env:WINDIR 'System32\OpenSSH'
    foreach($name in @('ssh.exe','ssh-keygen.exe')){
        $path=Join-Path $dir $name
        if(!(Test-Path -LiteralPath $path -PathType Leaf)){return 'MISSING'}
        $s=Get-AuthenticodeSignature -FilePath $path
        if($s.Status -ne 'Valid' -or !$s.SignerCertificate -or $s.SignerCertificate.Subject -notmatch '(^|,\s*)O=Microsoft Corporation(,|$)'){return 'UNVERIFIED'}
    }
    return 'AVAILABLE'
}
try {
    $state=Get-SSHState
    if($state -eq 'MISSING' -and $InstallMissing){
        # Standard Windows feature installation with user-approved UAC.
        $ps=Join-Path $env:WINDIR 'System32\WindowsPowerShell\v1.0\powershell.exe'
        $args='-NoProfile -NonInteractive -Command "$ErrorActionPreference=''Stop''; Add-WindowsCapability -Online -Name OpenSSH.Client~~~~0.0.1.0 | Out-Host"'
        $p=Start-Process -FilePath $ps -ArgumentList $args -Verb RunAs -Wait -PassThru
        if($p.ExitCode -ne 0){throw 'Windows feature installation failed'}
        $state=Get-SSHState
    }
    Write-Output ('OPENSSH_CLIENT_'+$state)
    switch($state){'AVAILABLE'{exit 0};'MISSING'{exit 3};default{exit 4}}
}catch{
    Write-Output 'OPENSSH_CLIENT_REVIEW_REQUIRED'
    Write-Warning 'Windows feature setup or signature verification failed. Use Windows Optional Features or contact your administrator. No security policy was changed.'
    exit 4
}
